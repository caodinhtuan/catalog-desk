package config

import (
	"fmt"
	"time"
)

// RateLimitConfig enables an opt-in global IP limit. Zero requests disables it.
type RateLimitConfig struct {
	Requests int
	Window   time.Duration
}

func (c RateLimitConfig) Validate() error {
	if c.Requests < 0 || c.Requests > 1000000 || c.Window < time.Millisecond || c.Window > 24*time.Hour {
		return fmt.Errorf("RATE_LIMIT_REQUESTS must be 0..1000000 and RATE_LIMIT_WINDOW between 1ms and 24h")
	}
	return nil
}
