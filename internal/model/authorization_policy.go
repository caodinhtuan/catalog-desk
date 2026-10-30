package model

import "time"

// AuthorizationPolicy maps the singleton server-owned cutover state.
type AuthorizationPolicy struct {
	Mode      string
	UpdatedAt time.Time
}
