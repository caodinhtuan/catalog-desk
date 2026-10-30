package model

import "time"

type UserSession struct {
	TokenHash            string
	UserID               int64
	CreatedAt, ExpiresAt time.Time
}
