package config

import (
	"fmt"
	"log/slog"
)

type LogConfig struct{ Level, Format string }

func (c LogConfig) Validate() error {
	var level slog.Level
	if err := level.UnmarshalText([]byte(c.Level)); err != nil {
		return fmt.Errorf("LOG_LEVEL must be DEBUG, INFO, WARN or ERROR")
	}
	if c.Format != "text" && c.Format != "json" {
		return fmt.Errorf("LOG_FORMAT must be text or json")
	}
	return nil
}
