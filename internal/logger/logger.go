// Package logger constructs structured loggers without background goroutines.
package logger

import (
	"io"
	"log/slog"

	"catalog-desk/internal/config"
)

func New(cfg config.LogConfig, output io.Writer) (*slog.Logger, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	var level slog.Level
	_ = level.UnmarshalText([]byte(cfg.Level))
	options := &slog.HandlerOptions{Level: level}
	if cfg.Format == "json" {
		return slog.New(slog.NewJSONHandler(output, options)), nil
	}
	return slog.New(slog.NewTextHandler(output, options)), nil
}
