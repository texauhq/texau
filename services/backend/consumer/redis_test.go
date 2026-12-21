package consumer

import (
	"github.com/redis/go-redis/v9"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
)

// rawRedis exposes a go-redis client through clients.RedisClient (only GetRawClient is used).
type rawRedis struct {
	clients.RedisClient
	c *redis.Client
}

func (r rawRedis) GetRawClient() *redis.Client { return r.c }
