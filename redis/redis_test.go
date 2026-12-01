package redis

import (
	"errors"
	"reflect"
	"testing"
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
