package config_test

import (
	"catalog-desk/internal/config"
	"testing"
	"time"
)

func TestDBCacheConfiguration(t *testing.T) {
	project(t, "")
	t.Setenv("DATABASE_URL", "postgresql://unused/unused")
	t.Setenv("REDIS_URL", "redis://127.0.0.1:6379/0")
	t.Setenv("DB_CACHE_ENABLED", "true")
	t.Setenv("DB_CACHE_KEY_PREFIX", "test:database:cache")
	t.Setenv("DB_CACHE_OPTIONS_TTL", "30s")
	t.Setenv("DB_CACHE_MAX_LOADS", "3")
	t.Setenv("DB_CACHE_OUTBOX_OBSERVATION_INTERVAL", "20s")
	t.Setenv("DB_CACHE_OUTBOX_OBSERVATION_TIMEOUT", "500ms")
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !c.DBCache.Enabled || c.DBCache.OptionsTTL != 30*time.Second || c.DBCache.MaxLoads != 3 ||
		c.DBCache.OutboxObservationInterval != 20*time.Second ||
		c.DBCache.OutboxObservationTimeout != 500*time.Millisecond {
		t.Fatal("overrides not applied")
	}
	for _, tt := range []struct{ key, value string }{
		{"DB_CACHE_OUTBOX_OBSERVATION_INTERVAL", "0s"},
		{"DB_CACHE_OUTBOX_OBSERVATION_TIMEOUT", "0s"},
		{"DB_CACHE_ENABLED", "not-bool"},
		{"DB_CACHE_KEY_PREFIX", ""},
		{"DB_CACHE_KEY_PREFIX", "bad:*"},
		{"DB_CACHE_KEY_PREFIX", c.Redis.Prefix},
		{"REDIS_URL", ""},
		{"DB_CACHE_MAX_LOADS", "0"},
		{"DB_CACHE_MAX_BYTES", "1"},
		{"DB_CACHE_OPTIONS_TTL", "0s"},
		{"DB_CACHE_LOAD_TIMEOUT", "5m"},
		{"DB_CACHE_INVALIDATION_INTERVAL", "1ns"},
	} {
		t.Run(tt.key+"/"+tt.value, func(t *testing.T) {
			t.Setenv(tt.key, tt.value)
			if _, err := config.Load(); err == nil {
				t.Fatal("invalid cache config accepted")
			}
		})
	}
}
