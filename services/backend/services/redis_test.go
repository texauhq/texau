package services

import (
	"context"
	"github.com/redis/go-redis/v9"
	"sync"
	"time"
)

// inMemRedis is an in-memory RedisClient supporting counters, Get/Set, SetNX, and Del for tests.
type inMemRedis struct {
	mu       sync.Mutex
	kv       map[string]string
	counters map[string]int64
	// onSet, when set, runs after a key is stored. Tests use it to wait for
	// background work that finishes by writing a Redis key.
	onSet func(key string)
}

func newInMemRedis() *inMemRedis {
	return &inMemRedis{
		kv:       make(map[string]string),
		counters: make(map[string]int64),
	}
}

func (r *inMemRedis) Get(_ context.Context, key string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if v, ok := r.kv[key]; ok {
		return v, nil
	}
	return "", redis.Nil
}

func (r *inMemRedis) Set(_ context.Context, key string, value string, _ time.Duration) error {
	r.mu.Lock()
	r.kv[key] = value
	hook := r.onSet
	r.mu.Unlock()
	if hook != nil {
		hook(key)
	}
	return nil
}

func (r *inMemRedis) SetNX(_ context.Context, key string, value string, _ time.Duration) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.kv[key]; ok {
		return false, nil
	}
	r.kv[key] = value
	return true, nil
}

func (r *inMemRedis) Del(_ context.Context, keys ...string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, k := range keys {
		delete(r.kv, k)
		delete(r.counters, k)
	}
	return nil
}

func (r *inMemRedis) GetDel(_ context.Context, key string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v := r.kv[key]
	delete(r.kv, key)
	return v, nil
}

func (r *inMemRedis) Exists(_ context.Context, keys ...string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var n int64
	for _, k := range keys {
		if _, ok := r.kv[k]; ok {
			n++
		}
	}
	return n, nil
}

func (r *inMemRedis) Publish(_ context.Context, _, _ string) error { return nil }
func (r *inMemRedis) Close() error                                 { return nil }
func (r *inMemRedis) GetRawClient() *redis.Client                  { return nil }
func (r *inMemRedis) DeleteByPattern(_ context.Context, _ string) error {
	return nil
}

func (r *inMemRedis) IncrExpire(_ context.Context, key string, _ time.Duration) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.counters[key]++
	return r.counters[key], nil
}
func intPtr(v int) *int { return &v }
