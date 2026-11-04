// Package logger constructs structured loggers without background goroutines.
package logger

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"catalog-desk/internal/config"
)

type Logger struct {
	App    *slog.Logger
	Error  *slog.Logger
	Access *slog.Logger

	files []*os.File
}

func New(cfg config.LogConfig) (*Logger, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.Path == "" {
		return nil, fmt.Errorf("LOG_PATH is required")
	}
	timezone := cfg.Timezone
	if timezone == "" {
		timezone = "UTC"
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, fmt.Errorf("load log timezone: %w", err)
	}
	logDir := filepath.Join(cfg.Path, time.Now().In(loc).Format("2006/01/02"))
	if err := os.MkdirAll(logDir, 0750); err != nil {
		return nil, fmt.Errorf("create log directory: %w", err)
	}

	files := make([]*os.File, 0, 3)
	openLog := func(name string) (*os.File, error) {
		file, err := os.OpenFile(
			filepath.Join(logDir, name),
			os.O_CREATE|os.O_APPEND|os.O_WRONLY,
			0640,
		)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", name, err)
		}
		files = append(files, file)
		return file, nil
	}
	appFile, err := openLog("app.log")
	if err != nil {
		return nil, err
	}
	errorFile, err := openLog("error.log")
	if err != nil {
		return nil, errors.Join(err, closeFiles(files))
	}
	accessFile, err := openLog("access.log")
	if err != nil {
		return nil, errors.Join(err, closeFiles(files))
	}

	log, err := newLogger(
		cfg,
		appFile,
		errorFile,
		accessFile,
	)
	if err != nil {
		return nil, errors.Join(err, closeFiles(files))
	}
	log.files = files
	return log, nil
}

func (l *Logger) Close() error {
	var firstErr error
	for _, file := range l.files {
		if err := file.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// NewWithWriter builds the three loggers over one writer for tests and embedding.
func NewWithWriter(cfg config.LogConfig, output io.Writer) (*Logger, error) {
	return newLogger(cfg, output, output, output)
}

func newLogger(cfg config.LogConfig, appOutput, errorOutput, accessOutput io.Writer) (*Logger, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	appLevel, err := parseLevel(cfg.Level)
	if err != nil {
		return nil, err
	}
	accessLevel := appLevel
	if cfg.AccessLevel != "" {
		accessLevel, err = parseLevel(cfg.AccessLevel)
		if err != nil {
			return nil, err
		}
	}

	return &Logger{
		App:    slog.New(newHandler(cfg.Format, appOutput, appLevel)),
		Error:  slog.New(newHandler(cfg.Format, errorOutput, slog.LevelError)),
		Access: slog.New(newHandler(cfg.Format, accessOutput, accessLevel)),
	}, nil
}

func parseLevel(value string) (slog.Level, error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(value)); err != nil {
		return 0, err
	}
	return level, nil
}

func newHandler(format string, output io.Writer, level slog.Level) slog.Handler {
	options := &slog.HandlerOptions{Level: level, AddSource: true}
	if format == "json" {
		return slog.NewJSONHandler(output, options)
	}
	return slog.NewTextHandler(output, options)
}

func closeFiles(files []*os.File) error {
	var firstErr error
	for _, file := range files {
		if err := file.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
