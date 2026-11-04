package logger_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"catalog-desk/internal/config"
	"catalog-desk/internal/logger"
)

func TestStructuredLoggerLevelAndFormat(t *testing.T) {
	var output bytes.Buffer

	log, err := logger.NewWithWriter(
		config.LogConfig{
			Level:       "WARN",
			AccessLevel: "DEBUG",
			Format:      "json",
		},
		&output,
	)
	if err != nil {
		t.Fatal(err)
	}

	log.App.Info("app-info-hidden")
	log.App.Warn("app-warn")
	log.Error.Warn("error-warn-hidden")
	log.Error.Error("error", "request_id", "test-request")
	log.Access.Debug("access-debug")
	log.Access.Info("access-info")

	records := decodeRecords(t, output.Bytes())
	want := map[string]string{
		"app-warn":     "WARN",
		"error":        "ERROR",
		"access-debug": "DEBUG",
		"access-info":  "INFO",
	}
	if len(records) != len(want) {
		t.Fatalf("expected %d records, got %d: %s", len(want), len(records), output.String())
	}
	for _, record := range records {
		message, _ := record["msg"].(string)
		level, _ := record["level"].(string)
		if want[message] != level {
			t.Errorf("message %q has level %q, want %q", message, level, want[message])
		}
		delete(want, message)
		if message == "error" && record["request_id"] != "test-request" {
			t.Errorf("expected request_id test-request, got %v", record["request_id"])
		}
	}
	if len(want) != 0 {
		t.Errorf("missing records: %v", want)
	}
}

func TestAccessLevelDefaultsToAppLevel(t *testing.T) {
	var output bytes.Buffer
	log, err := logger.NewWithWriter(
		config.LogConfig{Level: "WARN", Format: "json"},
		&output,
	)
	if err != nil {
		t.Fatal(err)
	}

	log.Access.Info("access-info-hidden")
	log.Access.Warn("access-warn")
	records := decodeRecords(t, output.Bytes())
	if len(records) != 1 || records[0]["msg"] != "access-warn" {
		t.Fatalf("access logger did not use LOG_LEVEL fallback: %s", output.String())
	}
}

func TestNewWritesFilteredChannelsToSeparateDailyFiles(t *testing.T) {
	dir := t.TempDir()
	log, err := logger.New(
		config.LogConfig{
			Level:       "DEBUG",
			AccessLevel: "WARN",
			Format:      "text",
			Path:        dir,
			Timezone:    "UTC",
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	log.App.Debug("app-debug")
	log.Error.Warn("error-warn-hidden")
	log.Error.Error("error-only")
	log.Access.Info("access-info-hidden")
	log.Access.Warn("access-warn")
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}

	files, err := filepath.Glob(filepath.Join(dir, "*", "*", "*", "*.log"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 {
		t.Fatalf("expected three daily log files, got %v", files)
	}
	got := make(map[string]string, len(files))
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		got[filepath.Base(path)] = string(data)
	}
	for file, want := range map[string]string{
		"app.log":    "app-debug",
		"error.log":  "error-only",
		"access.log": "access-warn",
	} {
		if !strings.Contains(got[file], want) {
			t.Errorf("%s missing %q: %s", file, want, got[file])
		}
	}
	for file, hidden := range map[string]string{
		"error.log":  "error-warn-hidden",
		"access.log": "access-info-hidden",
	} {
		if strings.Contains(got[file], hidden) {
			t.Errorf("%s contains filtered log %q", file, hidden)
		}
	}
}

func decodeRecords(t *testing.T, data []byte) []map[string]any {
	t.Helper()
	var records []map[string]any
	for line := range bytes.SplitSeq(bytes.TrimSpace(data), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatalf("invalid JSON log record: %v", err)
		}
		records = append(records, record)
	}
	return records
}
