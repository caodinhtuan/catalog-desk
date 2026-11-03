package config

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

type HTTPConfig struct {
	Addr                                                                      string
	MetricsUsername, MetricsPassword                                          string
	StartupTimeout, ReadHeaderTimeout, ReadTimeout, WriteTimeout, IdleTimeout time.Duration
	ShutdownTimeout, RequestTimeout, HealthTimeout                            time.Duration
}

func DefaultHTTP() HTTPConfig {
	return HTTPConfig{
		Addr:              "127.0.0.1:8080",
		StartupTimeout:    30 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		ShutdownTimeout:   10 * time.Second,
		RequestTimeout:    20 * time.Second,
		HealthTimeout:     2 * time.Second,
	}
}
func (c HTTPConfig) Validate() error {
	if (c.MetricsUsername == "") != (c.MetricsPassword == "") {
		return fmt.Errorf("METRICS_USERNAME and METRICS_PASSWORD must be configured together")
	}
	if strings.ContainsAny(c.MetricsUsername, ":\r\n") {
		return fmt.Errorf("METRICS_USERNAME must not contain colons or newlines")
	}
	_, port, err := net.SplitHostPort(c.Addr)
	if err != nil {
		return fmt.Errorf("HTTP_ADDR must be a host:port address")
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 0 || number > 65535 {
		return fmt.Errorf("HTTP_ADDR must have a port between 0 and 65535")
	}
	for _, setting := range []struct {
		key   string
		value time.Duration
	}{
		{"HTTP_STARTUP_TIMEOUT", c.StartupTimeout}, {"HTTP_READ_HEADER_TIMEOUT", c.ReadHeaderTimeout},
		{"HTTP_READ_TIMEOUT", c.ReadTimeout}, {"HTTP_WRITE_TIMEOUT", c.WriteTimeout},
		{"HTTP_IDLE_TIMEOUT", c.IdleTimeout}, {"HTTP_SHUTDOWN_TIMEOUT", c.ShutdownTimeout},
		{"HTTP_REQUEST_TIMEOUT", c.RequestTimeout}, {"HTTP_HEALTH_TIMEOUT", c.HealthTimeout},
	} {
		if setting.value <= 0 {
			return fmt.Errorf("%s must be greater than zero", setting.key)
		}
	}
	if c.WriteTimeout <= c.RequestTimeout {
		return fmt.Errorf("HTTP_WRITE_TIMEOUT must exceed HTTP_REQUEST_TIMEOUT")
	}
	return nil
}
