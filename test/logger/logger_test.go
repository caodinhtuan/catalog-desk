package logger_test

import (
	"bytes"
	"catalog-desk/internal/config"
	"catalog-desk/internal/logger"
	"encoding/json"
	"strings"
	"testing"
)

func TestStructuredLoggerLevelAndFormat(t *testing.T) {
	var output bytes.Buffer
	log, err := logger.New(config.LogConfig{Level: "WARN", Format: "json"}, &output)
	if err != nil {
		t.Fatal(err)
	}
	log.Info("hidden")
	log.Error("failure", "request_id", "test-request")
	var record map[string]any
	if err := json.Unmarshal(output.Bytes(), &record); err != nil {
		t.Fatal(err)
	}
	if record["level"] != "ERROR" || record["request_id"] != "test-request" || strings.Contains(output.String(), "hidden") {
		t.Fatal("wrong log record/level")
	}
}
