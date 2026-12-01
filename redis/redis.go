package redis

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/garyburd/redigo/redis"
	"github.com/spf13/viper"
)

var (
	configs = make(map[string]*Config)
	pools   = make(map[string]*redis.Pool)
	poolMu  sync.Mutex
)

func init() {
	var redisConfigs map[string]Config
	err := viper.UnmarshalKey(fmt.Sprintf("databases.redis"), &redisConfigs)
	if err != nil {
		panic(err)
	}
	for db, config := range redisConfigs {
		cfg := config
		configs[db] = &cfg
	}
}

type Config struct {
	Host     string      `mapstructure:"host"`
	Port     uint16      `mapstructure:"port"`
	Password string      `mapstructure:"password"`
	Database uint        `mapstructure:"database"`
	Pool     *PoolConfig `mapstructure:"pool"`
}

type PoolConfig struct {
	MaxIdle     int           `mapstructure:"max_idle"`
	MaxActive   int           `mapstructure:"max_active"`
	IdleTimeout time.Duration `mapstructure:"idle_timeout"`
}

func (c Config) String() string {
	var addr bytes.Buffer
	addr.WriteString(c.Host)
	addr.WriteString(":")
	addr.WriteString(strconv.Itoa(int(c.Port)))
	return addr.String()
}

type Client struct {
	Id   string
	conn redis.Conn
}

func GetConfig(conn string) (*Config, error) {
	if cfg, ok := configs[conn]; ok {
		return cfg, nil
	}
	return nil, errors.New(fmt.Sprintf("invalid connection: %s", conn))
}

// NewClient retains the historical panic-on-error behavior.
func NewClient(db string) *Client {
	c, err := NewClientWithError(db)
	if err != nil {
		panic(err)
	}
	return c
}

// NewClientWithError returns connection and configuration errors to the caller.
func NewClientWithError(db string) (*Client, error) {
	cfg, err := GetConfig(db)
	if err != nil {
		return nil, err
	}
	dial := func() (redis.Conn, error) {
		return redis.Dial("tcp", cfg.String(), redis.DialPassword(cfg.Password), redis.DialDatabase(int(cfg.Database)))
	}
	if cfg.Pool == nil {
		conn, err := dial()
		if err != nil {
			return nil, err
		}
		return &Client{Id: db, conn: conn}, nil
	}
	poolMu.Lock()
	p := pools[db]
	if p == nil {
		p = &redis.Pool{
			MaxIdle:     cfg.Pool.MaxIdle,
			MaxActive:   cfg.Pool.MaxActive,
			IdleTimeout: cfg.Pool.IdleTimeout * time.Second,
			Dial:        dial,
			TestOnBorrow: func(conn redis.Conn, _ time.Time) error {
				_, err := conn.Do("SELECT", cfg.Database)
				return err
			},
		}
		pools[db] = p
	}
	poolMu.Unlock()
	conn := p.Get()
	if err := conn.Err(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &Client{Id: db, conn: conn}, nil
}

func (c Client) Select(db uint64) error {
	_, err := c.conn.Do("SELECT", db)
	return err
}

func (c Client) GetDatabases() (map[uint64]string, error) {
	reply, err := redis.String(c.conn.Do("INFO", "Keyspace"))
	if err != nil {
		return nil, err
	}
	databases := make(map[uint64]string)
	for _, line := range strings.Split(reply, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 || !strings.HasPrefix(parts[0], "db") {
			return nil, fmt.Errorf("invalid keyspace entry: %q", line)
		}
		id, err := strconv.ParseUint(parts[0][2:], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid keyspace entry %q: %v", line, err)
		}
		databases[id] = parts[1]
	}
	return databases, nil
}

func (c Client) Scan(cursor *uint64, match string, limit uint64) ([]string, error) {
	if cursor == nil {
		return nil, errors.New("nil scan cursor")
	}
	values, err := redis.Values(c.conn.Do("SCAN", *cursor, "MATCH", match, "COUNT", limit))
	if err != nil {
		return nil, err
	}
	var next uint64
	var keys []string
	if _, err = redis.Scan(values, &next, &keys); err != nil {
		return nil, err
	}
	*cursor = next
	return keys, nil
}

func (c Client) Ttl(key string) (int64, error) {
	reply, err := c.conn.Do("TTL", key)
	ttl, err := redis.Int64(reply, err)
	return ttl, err
}

func (c Client) SerializedLength(key string) (uint64, error) {
	reply, err := c.conn.Do("DEBUG", "OBJECT", key)
	debug, err := redis.String(reply, err)

	if err != nil {
		return 0, err
	}

	for _, field := range strings.Fields(debug) {
		if strings.HasPrefix(field, "serializedlength:") {
			return strconv.ParseUint(strings.TrimPrefix(field, "serializedlength:"), 10, 64)
		}
	}
	return 0, fmt.Errorf("missing serializedlength in DEBUG OBJECT response")
}

func (c Client) HmSet(key string, kv map[string]interface{}) error {
	var args []interface{}
	args = append(args, key)
	for k, v := range kv {
		args = append(args, k, v)
	}
	_, err := c.conn.Do("HMSET", args...)
	return err
}

func (c Client) HSet(key string, field string, value interface{}) error {
	_, err := c.conn.Do("HSET", key, field, value)
	return err
}

func (c Client) Set(key string, value interface{}) error {
	_, err := c.conn.Do("SET", key, value)
	return err
}

func (c Client) Setex(key string, expire int, value interface{}) error {
	_, err := c.conn.Do("SETEX", key, expire, value)
	return err
}

func (c Client) HGetAll(key string, value interface{}) error {
	reply, err := c.conn.Do("HGETALL", key)
	v, err := redis.Values(reply, err)
	if err != nil {
		return err
	}
	return redis.ScanStruct(v, value)
}

func (c Client) Get(key string) (string, error) {
	val, err := redis.String(c.conn.Do("GET", key))
	return val, err
}

func (c Client) GetInfo(section string) (map[string]string, error) {
	reply, err := redis.String(c.conn.Do("INFO", section))
	if err != nil {
		return nil, err
	}
	info := make(map[string]string)
	for _, line := range strings.Split(reply, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid INFO entry: %q", line)
		}
		info[parts[0]] = parts[1]
	}
	return info, nil
}

type PipeLiningCmd struct {
	Cmd  string
	Args interface{}
}

type PipeLiningResult struct {
	Reply interface{}
	Error error
}

// Pipelining preserves the original API; use PipeliningWithError to inspect transport errors.
func (c Client) Pipelining(cmds []PipeLiningCmd) []PipeLiningResult {
	if len(cmds) == 0 {
		panic(errors.New("no cmds for pipelining"))
	}
	vals, err := c.PipeliningWithError(cmds)
	if err != nil {
		if vals == nil { // Send or Flush failed before reading replies.
			return []PipeLiningResult{}
		}
		for len(vals) < len(cmds) {
			vals = append(vals, PipeLiningResult{Error: err})
		}
	}
	return vals
}

// PipeliningWithError returns command errors in their respective results. On a
// receive failure it returns the replies already read and the transport error.
// Commands without replies may already have executed.
func (c Client) PipeliningWithError(cmds []PipeLiningCmd) ([]PipeLiningResult, error) {
	if len(cmds) == 0 {
		return nil, errors.New("no cmds for pipelining")
	}
	for _, cmd := range cmds {
		var err error
		if args, ok := cmd.Args.([]interface{}); ok {
			err = c.conn.Send(cmd.Cmd, args...)
		} else {
			err = c.conn.Send(cmd.Cmd, cmd.Args)
		}
		if err != nil {
			return nil, err
		}
	}
	if err := c.conn.Flush(); err != nil {
		return nil, err
	}
	vals := make([]PipeLiningResult, len(cmds))
	for i := range vals {
		reply, err := c.conn.Receive()
		if _, commandError := err.(redis.Error); err != nil && !commandError {
			return vals[:i], err
		}
		vals[i] = PipeLiningResult{Reply: reply, Error: err}
	}
	return vals, nil
}

// 自己创建的客户端一定要自己使用关闭
func (c Client) Close() error {
	return c.conn.Close()
}
