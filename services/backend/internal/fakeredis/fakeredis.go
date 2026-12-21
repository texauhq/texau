// Package fakeredis is an in-memory clients.RedisClient for tests. It is imported only by
// test files, so it is not linked into the server binary.
package fakeredis

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// ErrDown is returned by every call while the client is marked down.
var ErrDown = errors.New("fakeredis: connection refused")

// Client is a goroutine-safe in-memory Redis. TTLs are recorded but expire only through Expire.
type Client struct {
	mu   sync.Mutex
	data map[string]string
	ttl  map[string]time.Duration
	down bool
	Ops  []string // "GET key", "SET key", ... in call order
}

// New returns an empty client.
func New() *Client {
	return &Client{data: map[string]string{}, ttl: map[string]time.Duration{}}
}

// SetDown makes every later call fail (true) or succeed again (false).
func (c *Client) SetDown(down bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.down = down
}

// Expire drops a key as if its TTL had run out.
func (c *Client) Expire(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.data, key)
	delete(c.ttl, key)
}

// Has reports whether key is present.
func (c *Client) Has(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.data[key]
	return ok
}

// TTL returns the expiration the key was last written with.
func (c *Client) TTL(key string) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ttl[key]
}

// Keys returns every key with the prefix.
func (c *Client) Keys(prefix string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for k := range c.data {
		if strings.HasPrefix(k, prefix) {
			out = append(out, k)
		}
	}
	return out
}

func (c *Client) op(name, key string) error {
	c.Ops = append(c.Ops, name+" "+key)
	if c.down {
		return ErrDown
	}
	return nil
}

func (c *Client) Get(_ context.Context, key string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.op("GET", key); err != nil {
		return "", err
	}
	return c.data[key], nil
}

func (c *Client) Set(_ context.Context, key, value string, expiration time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.op("SET", key); err != nil {
		return err
	}
	c.data[key] = value
	c.ttl[key] = expiration
	return nil
}

func (c *Client) SetNX(_ context.Context, key, value string, expiration time.Duration) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.op("SETNX", key); err != nil {
		return false, err
	}
	if _, ok := c.data[key]; ok {
		return false, nil
	}
	c.data[key] = value
	c.ttl[key] = expiration
	return true, nil
}

func (c *Client) Del(_ context.Context, keys ...string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.op("DEL", strings.Join(keys, ",")); err != nil {
		return err
	}
	for _, k := range keys {
		delete(c.data, k)
		delete(c.ttl, k)
	}
	return nil
}

func (c *Client) GetDel(_ context.Context, key string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.op("GETDEL", key); err != nil {
		return "", err
	}
	v := c.data[key]
	delete(c.data, key)
	delete(c.ttl, key)
	return v, nil
}

func (c *Client) Exists(_ context.Context, keys ...string) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.op("EXISTS", strings.Join(keys, ",")); err != nil {
		return 0, err
	}
	var n int64
	for _, k := range keys {
		if _, ok := c.data[k]; ok {
			n++
		}
	}
	return n, nil
}

func (c *Client) Publish(_ context.Context, channel, _ string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.op("PUBLISH", channel)
}

func (c *Client) Close() error { return nil }

// GetRawClient has no real connection behind it.
func (c *Client) GetRawClient() *redis.Client { return nil }

func (c *Client) DeleteByPattern(_ context.Context, pattern string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.op("DELPATTERN", pattern); err != nil {
		return err
	}
	prefix := strings.TrimSuffix(pattern, "*")
	for k := range c.data {
		if strings.HasPrefix(k, prefix) {
			delete(c.data, k)
			delete(c.ttl, k)
		}
	}
	return nil
}

func (c *Client) IncrExpire(_ context.Context, key string, expiration time.Duration) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.op("INCR", key); err != nil {
		return 0, err
	}
	n, _ := strconv.ParseInt(c.data[key], 10, 64)
	n++
	c.data[key] = strconv.FormatInt(n, 10)
	if _, ok := c.ttl[key]; !ok {
		c.ttl[key] = expiration
	}
	return n, nil
}
