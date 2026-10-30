package model

import "time"

// UserRole maps effective role assignments. users.role is retained only as a
// compatibility/display primary role; authorization reads all assignments.
type UserRole struct {
	UserID     int64
	RoleCode   string
	AssignedAt time.Time
}
