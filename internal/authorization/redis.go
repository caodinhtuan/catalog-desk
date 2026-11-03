// Package authorization caches immutable authorization projections, never business records.
package authorization

import (
	"context"
	"fmt"
	"time"

	"catalog-desk/internal/config"

	"github.com/redis/go-redis/v9"
)

type Store interface {
	Get(context.Context, string) ([]byte, error)
	Set(context.Context, string, []byte, time.Duration) error
}
type RedisStore struct {
	client   *redis.Client
	maxBytes int
}

func NewRedis(c config.RedisConfig) (*RedisStore, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	opt, err := redis.ParseURL(c.URL)
	if err != nil {
		return nil, fmt.Errorf("invalid Redis connection configuration")
	}
	opt.DialTimeout = c.Timeout
	opt.ReadTimeout = c.Timeout
	opt.WriteTimeout = c.Timeout
	opt.PoolTimeout = c.Timeout
	opt.PoolSize = c.PoolSize
	opt.MaxActiveConns = c.PoolSize
	opt.MaxRetries = -1
	opt.ContextTimeoutEnabled = true
	opt.Protocol = 2
	opt.DisableIdentity = true
	return &RedisStore{redis.NewClient(opt), c.MaxSnapshotBytes}, nil
}
func (s *RedisStore) Ping(ctx context.Context) error { return s.client.Ping(ctx).Err() }
func (s *RedisStore) Close() error                   { return s.client.Close() }
func (s *RedisStore) Get(ctx context.Context, key string) ([]byte, error) {
	// Bound retrieval/allocation even for a corrupt or oversized cache entry.
	data, err := s.client.GetRange(ctx, key, 0, int64(s.maxBytes)).Bytes()
	if err != nil {
		return nil, err
	}
	if len(data) > s.maxBytes {
		return nil, fmt.Errorf("authorization snapshot too large")
	}
	return data, nil
}
func (s *RedisStore) Set(ctx context.Context, key string, data []byte, ttl time.Duration) error {
	return s.client.Set(ctx, key, data, ttl).Err()
}
