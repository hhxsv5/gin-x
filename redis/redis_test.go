package redis

import (
	"bufio"
	"errors"
	"io"
	"net"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	redigo "github.com/garyburd/redigo/redis"
)

type call struct {
	cmd  string
	args []interface{}
}
type fakeConn struct {
	calls   []call
	reply   interface{}
	err     error
	sent    []call
	replies []interface{}
	closed  bool
}

func (f *fakeConn) Close() error { f.closed = true; return nil }
func (f *fakeConn) Err() error   { return f.err }
func (f *fakeConn) Do(cmd string, args ...interface{}) (interface{}, error) {
	f.calls = append(f.calls, call{cmd, args})
	return f.reply, f.err
}
func (f *fakeConn) Send(cmd string, args ...interface{}) error {
	f.sent = append(f.sent, call{cmd, args})
	return f.err
}
func (f *fakeConn) Flush() error { return f.err }
func (f *fakeConn) Receive() (interface{}, error) {
	if len(f.replies) == 0 {
		return nil, f.err
	}
	v := f.replies[0]
	f.replies = f.replies[1:]
	if err, ok := v.(error); ok {
		return nil, err
	}
	return v, nil
}
func TestConfig(t *testing.T) {
	c := Config{Host: "localhost", Port: 6379}
	if c.String() != "localhost:6379" {
		t.Fatal(c.String())
	}
	configs["test"] = &c
	defer delete(configs, "test")
	if got, err := GetConfig("test"); err != nil || got != &c {
		t.Fatal(got, err)
	}
	if _, err := GetConfig("missing"); err == nil {
		t.Fatal("expected error")
	}
}
func TestCommands(t *testing.T) {
	f := &fakeConn{}
	c := Client{conn: f}
	if err := c.Select(2); err != nil {
		t.Fatal(err)
	}
	_ = c.Set("k", "v")
	_ = c.Setex("k", 10, "v")
	_ = c.HSet("h", "field", "v")
	_ = c.HmSet("h", map[string]interface{}{"field": "v"})
	want := []call{{"SELECT", []interface{}{uint64(2)}}, {"SET", []interface{}{"k", "v"}}, {"SETEX", []interface{}{"k", 10, "v"}}, {"HSET", []interface{}{"h", "field", "v"}}, {"HMSET", []interface{}{"h", "field", "v"}}}
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("%#v", f.calls)
	}
	f.reply = []byte("value")
	if v, err := c.Get("k"); err != nil || v != "value" {
		t.Fatal(v, err)
	}
	f.reply = int64(30)
	if v, err := c.Ttl("k"); err != nil || v != 30 {
		t.Fatal(v, err)
	}
	f.reply = []interface{}{[]byte("4"), []interface{}{[]byte("a"), []byte("b")}}
	var cursor uint64
	keys, err := c.Scan(&cursor, "*", 10)
	if err != nil || cursor != 4 || !reflect.DeepEqual(keys, []string{"a", "b"}) {
		t.Fatal(cursor, keys, err)
	}
	f.reply = []byte("Value at:0 refcount:1 encoding:raw serializedlength:12")
	if n, err := c.SerializedLength("k"); err != nil || n != 12 {
		t.Fatal(n, err)
	}
	if err := c.Close(); err != nil || !f.closed {
		t.Fatal(err)
	}
}
func TestPipeline(t *testing.T) {
	f := &fakeConn{replies: []interface{}{int64(1), []byte("v")}}
	c := Client{conn: f}
	got := c.Pipelining([]PipeLiningCmd{{"SET", []interface{}{"k", "v"}}, {"GET", "k"}})
	if len(got) != 2 || got[0].Reply != int64(1) || string(got[1].Reply.([]byte)) != "v" || len(f.sent) != 2 {
		t.Fatal(got, f.sent)
	}
	f.err = errors.New("send")
	if len(c.Pipelining([]PipeLiningCmd{{"GET", "k"}})) != 0 {
		t.Fatal("expected no results")
	}
	defer func() {
		if recover() == nil {
			t.Error("expected panic")
		}
	}()
	c.Pipelining(nil)
}

func TestPipelineReceiveErrors(t *testing.T) {
	cmds := []PipeLiningCmd{{"GET", "a"}, {"GET", "b"}, {"GET", "c"}, {"GET", "d"}}
	commandErr := redigo.Error("WRONGTYPE")
	replies := []interface{}{commandErr, "ok", io.ErrUnexpectedEOF, "unread"}
	c := Client{conn: &fakeConn{replies: replies}}
	got, err := c.PipeliningWithError(cmds)
	if err != io.ErrUnexpectedEOF || len(got) != 2 || got[0].Error != commandErr || got[1].Reply != "ok" {
		t.Fatalf("results = %v, batch error = %v", got, err)
	}
	c.conn = &fakeConn{replies: replies}
	legacy := c.Pipelining(cmds)
	if len(legacy) != 4 || !reflect.DeepEqual(legacy[:2], got) || legacy[2].Error != err || legacy[3].Error != err {
		t.Fatalf("legacy results = %v", legacy)
	}
}

func TestReadCommands(t *testing.T) {
	f := &fakeConn{reply: []byte("# Keyspace\r\ndb0:keys=2,expires=0\r\ndb2:keys=1,expires=1\r\n")}
	c := Client{conn: f}
	dbs, err := c.GetDatabases()
	if err != nil || dbs[0] != "keys=2,expires=0" || dbs[2] != "keys=1,expires=1" {
		t.Fatal(dbs, err)
	}
	f.reply = []byte("# Server\r\nredis_version:7.0\r\nos:Linux\r\n")
	info, err := c.GetInfo("server")
	if err != nil || info["redis_version"] != "7.0" || info["os"] != "Linux" {
		t.Fatal(info, err)
	}
	f.reply = []interface{}{[]byte("Name"), []byte("Ada")}
	var value struct{ Name string }
	if err := c.HGetAll("h", &value); err != nil || value.Name != "Ada" {
		t.Fatal(value, err)
	}
	f.err = errors.New("connection failed")
	if _, err := c.GetInfo("server"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := c.Get("k"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := c.Ttl("k"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := c.SerializedLength("k"); err == nil {
		t.Fatal("expected error")
	}
}

func TestMalformedRepliesAndCommandErrors(t *testing.T) {
	f := &fakeConn{err: errors.New("disconnected")}
	c := Client{conn: f}
	var dest struct{ Name string }
	if _, err := c.GetDatabases(); err == nil {
		t.Error("expected INFO error")
	}
	if err := c.HGetAll("h", &dest); err == nil {
		t.Error("expected HGETALL error")
	}
	if _, err := c.PipeliningWithError([]PipeLiningCmd{{"GET", "x"}}); err == nil {
		t.Error("expected pipeline send error")
	}
	if _, err := c.PipeliningWithError(nil); err == nil {
		t.Error("expected empty pipeline error")
	}
	f.err = nil
	for _, reply := range []string{"dbbroken", "dbx:keys=1"} {
		f.reply = []byte(reply)
		if _, err := c.GetDatabases(); err == nil {
			t.Errorf("expected invalid keyspace error for %q", reply)
		}
	}
	f.reply = []byte("missing fields")
	if _, err := c.SerializedLength("k"); err == nil {
		t.Error("expected missing serialized length error")
	}
	if _, err := c.GetInfo("server"); err == nil {
		t.Error("expected invalid info error")
	}
	f.reply = []byte("# Server\r\nvalue:a:b\r\n")
	info, err := c.GetInfo("server")
	if err != nil || info["value"] != "a:b" {
		t.Fatal(info, err)
	}
	cursor := uint64(42)
	f.reply = []interface{}{[]byte("bad"), []interface{}{}}
	if _, err := c.Scan(&cursor, "*", 1); err == nil || cursor != 42 {
		t.Fatal(cursor, err)
	}
	if _, err := c.Scan(nil, "*", 1); err == nil {
		t.Fatal("expected nil cursor error")
	}
}

func TestConcurrentPoolAuthentication(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	commands := make(chan []string, 100)
	var servers sync.WaitGroup
	var connections int32
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			atomic.AddInt32(&connections, 1)
			servers.Add(1)
			go func() {
				defer servers.Done()
				defer conn.Close()
				reader := bufio.NewReader(conn)
				database := "0"
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					count, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "*")))
					if err != nil {
						return
					}
					var args []string
					for i := 0; i < count; i++ {
						line, err = reader.ReadString('\n')
						if err != nil {
							return
						}
						size, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "$")))
						if err != nil {
							return
						}
						b := make([]byte, size+2)
						if _, err = io.ReadFull(reader, b); err != nil {
							return
						}
						args = append(args, string(b[:size]))
					}
					commands <- args
					response := "+OK\r\n"
					switch args[0] {
					case "SELECT":
						database = args[1]
					case "GET":
						// Each database has its own value for the same fixture key.
						response = "+value-in-db-" + database + "\r\n"
					}
					if _, err = io.WriteString(conn, response); err != nil {
						return
					}
				}
			}()
		}
	}()
	host, portText, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Host: host, Port: uint16(port), Password: "secret", Database: 2, Pool: &PoolConfig{MaxIdle: 32}}
	configs["parallel-test"] = cfg
	t.Run("reuse after switching databases", func(t *testing.T) {
		first, err := NewClientWithError("parallel-test")
		if err != nil {
			t.Fatal(err)
		}
		if err := first.Select(7); err != nil {
			t.Fatal(err)
		}
		if value, err := first.Get("marker"); value != "value-in-db-7" || err != nil {
			t.Fatalf("first read: %q, %v", value, err)
		}
		if err := first.Close(); err != nil {
			t.Fatal(err)
		}
		next, err := NewClientWithError("parallel-test")
		if err != nil {
			t.Fatal(err)
		}
		defer next.Close()
		if value, err := next.Get("marker"); value != "value-in-db-2" || err != nil {
			t.Fatalf("second read: %q, %v", value, err)
		}
		if count := atomic.LoadInt32(&connections); count != 1 {
			t.Fatalf("expected connection reuse, opened %d connections", count)
		}
	})
	var clients sync.WaitGroup
	failures := make(chan error, 24)
	for i := 0; i < 24; i++ {
		clients.Add(1)
		go func() {
			defer clients.Done()
			c, err := NewClientWithError("parallel-test")
			if err != nil {
				failures <- err
				return
			}
			if c.Id != "parallel-test" {
				failures <- errors.New("wrong client ID")
			}
			_ = c.Close()
		}()
	}
	clients.Wait()
	close(failures)
	for err := range failures {
		t.Error(err)
	}
	poolMu.Lock()
	p := pools["parallel-test"]
	delete(pools, "parallel-test")
	poolMu.Unlock()
	delete(configs, "parallel-test")
	if p == nil {
		t.Fatal("missing pool")
	}
	_ = p.Close()
	_ = listener.Close()
	servers.Wait()
	close(commands)
	auth, selects := 0, 0
	for cmd := range commands {
		if len(cmd) == 2 && cmd[0] == "AUTH" && cmd[1] == "secret" {
			auth++
		}
		if len(cmd) == 2 && cmd[0] == "SELECT" && cmd[1] == "2" {
			selects++
		}
	}
	if auth == 0 || auth != int(connections) || selects != 26 {
		t.Fatalf("AUTH=%d SELECT=%d", auth, selects)
	}
}
