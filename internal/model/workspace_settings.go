package model

import "time"

// WorkspaceSettings maps the singleton workspace_settings row.
type WorkspaceSettings struct {
	ID                 int16
	Name, ContactEmail string
	LowStock           int64
	UpdatedAt          time.Time
}
