package config

import (
	"fmt"
	"strings"
	"time"
)

type DBCacheConfig struct {
	Enabled                                                     bool
	Prefix                                                      string
	WorkspaceTTL, OptionsTTL, LoadTimeout, InvalidationInterval time.Duration
	OutboxObservationInterval, OutboxObservationTimeout         time.Duration
	MaxLoads, MaxBytes                                          int
}

func DefaultDBCache() DBCacheConfig {
	return DBCacheConfig{
		WorkspaceTTL: 5 * time.Minute, OptionsTTL: time.Minute,
		OutboxObservationInterval: 15 * time.Second, OutboxObservationTimeout: time.Second,
		LoadTimeout: 2 * time.Second, InvalidationInterval: time.Second, MaxLoads: 4, MaxBytes: 1 << 20,
	}
}

func (c DBCacheConfig) Validate(r RedisConfig) error {
	if c.Enabled && (r.URL == "" || c.Prefix == "") {
		return fmt.Errorf("DB cache requires REDIS_URL and DB_CACHE_KEY_PREFIX")
	}
	if strings.ContainsAny(c.Prefix, " \t\r\n*?[]{}") || (c.Prefix != "" && c.Prefix == r.Prefix) {
		return fmt.Errorf("DB_CACHE_KEY_PREFIX must be a separate namespace without whitespace, glob or hash-tag characters")
	}
	if c.WorkspaceTTL < time.Second || c.WorkspaceTTL > 24*time.Hour || c.OptionsTTL < time.Second || c.OptionsTTL > 24*time.Hour ||
		c.LoadTimeout <= 0 || c.LoadTimeout > time.Minute || c.InvalidationInterval < 100*time.Millisecond || c.InvalidationInterval > time.Minute ||
		c.OutboxObservationInterval < 100*time.Millisecond || c.OutboxObservationInterval > 10*time.Minute || c.OutboxObservationTimeout <= 0 || c.OutboxObservationTimeout > 30*time.Second ||
		c.MaxLoads < 1 || c.MaxLoads > 100 || c.MaxBytes < 1024 || c.MaxBytes > 16<<20 {
		return fmt.Errorf("invalid DB cache TTL, timeout, interval or resource limits")
	}
	return nil
}
