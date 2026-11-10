package config_test

import (
	"crypto/rand"
	"net/url"
	"strings"
	"testing"
	"time"

	"catalog-desk/internal/config"
)

func TestSettingsDefaultsAndValidation(t *testing.T) {
	cfg := config.Defaults()
	cfg.Database.URL = "postgresql://unused/unused"
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.Database.MaxOpenConns != 10 || cfg.Database.MaxIdleConns != 5 || cfg.HTTP.ShutdownTimeout != 10*time.Second {
		t.Fatal("changed baseline limits")
	}
	for _, test := range []struct {
		name   string
		mutate func(*config.Config)
	}{
		{"invalid address", func(c *config.Config) { c.HTTP.Addr = "invalid" }},
		{"invalid port", func(c *config.Config) { c.HTTP.Addr = "localhost:99999" }},
		{"metrics username only", func(c *config.Config) { c.HTTP.MetricsUsername = "prometheus" }},
		{"metrics password only", func(c *config.Config) { c.HTTP.MetricsPassword = "private" }},
		{
			"invalid metrics username",
			func(c *config.Config) { c.HTTP.MetricsUsername, c.HTTP.MetricsPassword = "bad:user", "private" },
		},
		{"zero startup", func(c *config.Config) { c.HTTP.StartupTimeout = 0 }},
		{"write cannot cover request", func(c *config.Config) { c.HTTP.WriteTimeout = c.HTTP.RequestTimeout }},
		{"missing database", func(c *config.Config) { c.Database.URL = "" }},
		{"unlimited pool", func(c *config.Config) { c.Database.MaxOpenConns = 0 }},
		{"idle exceeds open", func(c *config.Config) { c.Database.MaxIdleConns = 11 }},
		{"invalid lifetime", func(c *config.Config) { c.Database.ConnMaxLifetime = -time.Second }},
		{"invalid log format", func(c *config.Config) { c.Logging.Format = "yaml" }},
		{"invalid log level", func(c *config.Config) { c.Logging.Level = "invalid" }},
		{"invalid access log level", func(c *config.Config) { c.Logging.AccessLevel = "invalid" }},
	} {
		t.Run(
			test.name, func(t *testing.T) {
				value := cfg
				test.mutate(&value)
				if value.Validate() == nil {
					t.Fatal("invalid setting accepted")
				}
			},
		)
	}
}
func TestLoadTypedOverridesAndInvalidValues(t *testing.T) {
	project(t, "")
	t.Setenv("DATABASE_URL", "postgresql://unused/unused")
	t.Setenv("DB_MAX_OPEN_CONNS", "12")
	t.Setenv("DB_MAX_IDLE_CONNS", "6")
	t.Setenv("HTTP_SHUTDOWN_TIMEOUT", "3s")
	t.Setenv("METRICS_USERNAME", "prometheus")
	t.Setenv("METRICS_PASSWORD", "test-secret")
	t.Setenv("LOG_ACCESS_LEVEL", "WARN")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.MaxOpenConns != 12 || cfg.Database.MaxIdleConns != 6 || cfg.HTTP.ShutdownTimeout != 3*time.Second {
		t.Fatal("typed override not applied")
	}
	if cfg.HTTP.MetricsUsername != "prometheus" || cfg.HTTP.MetricsPassword != "test-secret" {
		t.Fatal("metrics credentials were not loaded")
	}
	if cfg.Logging.AccessLevel != "WARN" {
		t.Fatal("access log level was not loaded")
	}
	for _, test := range []struct{ key, value string }{
		{"DB_MAX_OPEN_CONNS", "NaN"},
		{"HTTP_STARTUP_TIMEOUT", "password-secret"},
		{"HTTP_SHUTDOWN_TIMEOUT", "-1s"},
	} {
		t.Run(
			test.key, func(t *testing.T) {
				t.Setenv(test.key, test.value)
				if _, err := config.Load(); err == nil {
					t.Fatal("invalid input accepted")
				}
			},
		)
	}
}

func TestRedisConfigurationRejectsUnboundedAndCredentialLeaks(t *testing.T) {
	// Ephemeral test data: never connect to Redis or use a stored credential.
	username, password := rand.Text(), rand.Text()
	invalidScheme := url.URL{
		Scheme: "https", Host: "example.test", User: url.UserPassword(username, password),
	}
	invalidQuery := url.URL{
		Scheme: "redis", Host: "example.test:6379", Path: "/0",
		User: url.UserPassword(username, password), RawQuery: "max_retries=99",
	}
	for _, change := range []func(*config.RedisConfig){
		func(c *config.RedisConfig) { c.URL = invalidScheme.String() },
		func(c *config.RedisConfig) { c.URL = invalidQuery.String() },
		func(c *config.RedisConfig) { c.PoolSize = 0 },
		func(c *config.RedisConfig) { c.MaxLoads = 0 },
		func(c *config.RedisConfig) { c.Timeout = 0 },
		func(c *config.RedisConfig) { c.TTL = 25 * time.Hour },
		func(c *config.RedisConfig) { c.Prefix = "*" },
	} {
		c := config.DefaultRedis()
		change(&c)
		if e := c.Validate(); e == nil {
			t.Fatal("invalid Redis config accepted")
		} else if strings.Contains(e.Error(), username) || strings.Contains(e.Error(), password) {
			t.Fatal("Redis validation error exposed test credentials")
		}
	}
}
