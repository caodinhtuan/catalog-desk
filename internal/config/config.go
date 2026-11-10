// Package config reads and validates process configuration.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	DBCache    DBCacheConfig
	RateLimit  RateLimitConfig
	Redis      RedisConfig
	HTTP       HTTPConfig
	Database   DatabaseConfig
	Logging    LogConfig
	LocalesDir string
}

func Load() (Config, error) {
	if err := LoadEnv(); err != nil {
		return Config{}, err
	}
	c := Defaults()
	if raw, ok := os.LookupEnv("DB_CACHE_ENABLED"); ok {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("DB_CACHE_ENABLED must be a boolean")
		}
		c.DBCache.Enabled = value
	}
	c.DBCache.Prefix = os.Getenv("DB_CACHE_KEY_PREFIX")
	c.Redis.URL = os.Getenv("REDIS_URL")
	c.Redis.Prefix = env("REDIS_KEY_PREFIX", c.Redis.Prefix)
	c.HTTP.Addr = env("HTTP_ADDR", c.HTTP.Addr)
	c.HTTP.MetricsUsername = os.Getenv("METRICS_USERNAME")
	c.HTTP.MetricsPassword = os.Getenv("METRICS_PASSWORD")
	c.Database.URL = os.Getenv("DATABASE_URL")
	c.LocalesDir = os.Getenv("LOCALES_DIR")
	c.Logging.Level = env("LOG_LEVEL", c.Logging.Level)
	c.Logging.AccessLevel = os.Getenv("LOG_ACCESS_LEVEL")
	c.Logging.Format = env("LOG_FORMAT", c.Logging.Format)
	c.Logging.Path = env("LOG_PATH", c.Logging.Path)
	c.Logging.Timezone = env("LOG_TIMEZONE", c.Logging.Timezone)
	if err := c.loadDurations(); err != nil {
		return Config{}, err
	}
	if err := c.loadIntegers(); err != nil {
		return Config{}, err
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

// Defaults preserves existing resource limits; deployments can tune them explicitly.
func Defaults() Config {
	return Config{
		DBCache:   DefaultDBCache(),
		RateLimit: RateLimitConfig{Window: time.Minute},
		Redis:     DefaultRedis(),
		HTTP:      DefaultHTTP(),
		Database:  DefaultDatabase(),
		Logging: LogConfig{
			Level:    "INFO",
			Format:   "text",
			Path:     "./logs",
			Timezone: "Asia/Ho_Chi_Minh",
		},
	}
}
func (c Config) Validate() error {
	if err := c.RateLimit.Validate(); err != nil {
		return err
	}
	if err := c.HTTP.Validate(); err != nil {
		return err
	}
	if err := c.Database.Validate(); err != nil {
		return err
	}
	if err := c.Redis.Validate(); err != nil {
		return err
	}
	if err := c.DBCache.Validate(c.Redis); err != nil {
		return err
	}
	return c.Logging.Validate()
}
func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func (c *Config) loadDurations() error {
	durations := []struct {
		key   string
		value *time.Duration
	}{
		{"RATE_LIMIT_WINDOW", &c.RateLimit.Window},
		{"HTTP_STARTUP_TIMEOUT", &c.HTTP.StartupTimeout},
		{"HTTP_READ_HEADER_TIMEOUT", &c.HTTP.ReadHeaderTimeout},
		{"HTTP_READ_TIMEOUT", &c.HTTP.ReadTimeout},
		{"HTTP_WRITE_TIMEOUT", &c.HTTP.WriteTimeout},
		{"HTTP_IDLE_TIMEOUT", &c.HTTP.IdleTimeout},
		{"HTTP_SHUTDOWN_TIMEOUT", &c.HTTP.ShutdownTimeout},
		{"HTTP_REQUEST_TIMEOUT", &c.HTTP.RequestTimeout},
		{"HTTP_HEALTH_TIMEOUT", &c.HTTP.HealthTimeout},
		{"REDIS_TIMEOUT", &c.Redis.Timeout},
		{"DB_CACHE_WORKSPACE_TTL", &c.DBCache.WorkspaceTTL},
		{"DB_CACHE_OPTIONS_TTL", &c.DBCache.OptionsTTL},
		{"DB_CACHE_LOAD_TIMEOUT", &c.DBCache.LoadTimeout},
		{"DB_CACHE_INVALIDATION_INTERVAL", &c.DBCache.InvalidationInterval},
		{"DB_CACHE_OUTBOX_OBSERVATION_INTERVAL", &c.DBCache.OutboxObservationInterval},
		{"DB_CACHE_OUTBOX_OBSERVATION_TIMEOUT", &c.DBCache.OutboxObservationTimeout},
		{"AUTHZ_LOAD_TIMEOUT", &c.Redis.LoadTimeout},
		{"AUTHZ_CACHE_TTL", &c.Redis.TTL},
		{"DB_CONN_MAX_LIFETIME", &c.Database.ConnMaxLifetime},
		{"DB_CONN_MAX_IDLE_TIME", &c.Database.ConnMaxIdleTime},
	}
	for _, setting := range durations {
		if raw, ok := os.LookupEnv(setting.key); ok {
			value, err := time.ParseDuration(raw)
			if err != nil {
				return fmt.Errorf("%s must be a duration with a unit (for example 5s)", setting.key)
			}
			*setting.value = value
		}
	}
	return nil
}

func (c *Config) loadIntegers() error {
	for _, setting := range []struct {
		key   string
		value *int
	}{
		{"RATE_LIMIT_REQUESTS", &c.RateLimit.Requests},
		{"REDIS_POOL_SIZE", &c.Redis.PoolSize},
		{"DB_CACHE_MAX_LOADS", &c.DBCache.MaxLoads},
		{"DB_CACHE_MAX_BYTES", &c.DBCache.MaxBytes},
		{"AUTHZ_MAX_LOADS", &c.Redis.MaxLoads},
		{"AUTHZ_MAX_SNAPSHOT_BYTES", &c.Redis.MaxSnapshotBytes},
		{"DB_MAX_OPEN_CONNS", &c.Database.MaxOpenConns},
		{"DB_MAX_IDLE_CONNS", &c.Database.MaxIdleConns},
	} {
		if raw, ok := os.LookupEnv(setting.key); ok {
			value, err := strconv.Atoi(raw)
			if err != nil {
				return fmt.Errorf("%s must be an integer", setting.key)
			}
			*setting.value = value
		}
	}

	return nil
}
