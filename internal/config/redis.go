package config

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// RedisConfig An empty URL leaves Redis optional and preserves the existing DB-only path.
type RedisConfig struct {
	URL, Prefix                          string
	Timeout, LoadTimeout, TTL            time.Duration
	PoolSize, MaxLoads, MaxSnapshotBytes int
}

func DefaultRedis() RedisConfig {
	return RedisConfig{
		Prefix:           "catalog-desk:authz",
		Timeout:          100 * time.Millisecond,
		LoadTimeout:      2 * time.Second,
		TTL:              10 * time.Minute,
		PoolSize:         10,
		MaxLoads:         4,
		MaxSnapshotBytes: 1 << 20,
	}
}
func (c RedisConfig) Validate() error {
	if c.Timeout <= 0 || c.LoadTimeout <= 0 || c.TTL < time.Second || c.TTL > 24*time.Hour {
		return fmt.Errorf("redis timeouts must be positive and TTL between 1s and 24h")
	}
	if c.PoolSize < 1 || c.PoolSize > 100 || c.MaxLoads < 1 || c.MaxLoads > 100 || c.MaxSnapshotBytes < 1024 ||
		c.MaxSnapshotBytes > 16<<20 {
		return fmt.Errorf("invalid Redis pool/load/snapshot limits")
	}
	if c.Prefix == "" || strings.ContainsAny(c.Prefix, " \t\r\n*?[]") {
		return fmt.Errorf("REDIS_KEY_PREFIX must be nonempty without whitespace or glob characters")
	}
	if c.URL != "" {
		u, e := url.Parse(c.URL)
		if e != nil || (u.Scheme != "redis" && u.Scheme != "rediss") || u.Host == "" || u.RawQuery != "" ||
			u.Fragment != "" {
			return fmt.Errorf("REDIS_URL must be a redis:// or rediss:// URL without query parameters")
		}
	}
	return nil
}
