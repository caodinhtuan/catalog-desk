package model

import (
	"encoding/json"
	"time"
)

type AuthorizationAudit struct {
	ID                                  int64
	ActorID                             *int64
	Action, Resource, Target, RequestID string
	Before, After                       json.RawMessage
	CreatedAt                           time.Time
}
