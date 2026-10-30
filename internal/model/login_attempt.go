package model

import "time"

type LoginAttempt struct {
	KeyHash         string
	Attempts        int
	WindowStartedAt time.Time
}
