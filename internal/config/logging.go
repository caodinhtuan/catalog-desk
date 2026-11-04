package config

import (
	"fmt"
	"log/slog"
	"time"
)

type LogConfig struct {
	Level       string
	AccessLevel string
	Format      string
	Path        string
	Timezone    string
}

func (c LogConfig) Validate() error {
	var level slog.Level

	if err := level.UnmarshalText([]byte(c.Level)); err != nil {
		return fmt.Errorf("LOG_LEVEL must be DEBUG, INFO, WARN or ERROR")
	}

	if c.AccessLevel != "" {
		if err := level.UnmarshalText([]byte(c.AccessLevel)); err != nil {
			return fmt.Errorf("LOG_ACCESS_LEVEL must be DEBUG, INFO, WARN or ERROR")
		}
	}

	if c.Format != "text" && c.Format != "json" {
		return fmt.Errorf("LOG_FORMAT must be text or json")
	}

	if c.Timezone != "" {
		if _, err := time.LoadLocation(c.Timezone); err != nil {
			return fmt.Errorf("invalid LOG_TIMEZONE: %w", err)
		}
	}

	return nil
}
