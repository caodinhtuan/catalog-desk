package middleware

import (
	"context"
	"time"

	"catalog-desk/internal/model"
	"catalog-desk/internal/web/shared"
)

type SessionResolver interface {
	Session(context.Context, string) (*model.User, error)
}

// Controller handles the middleware HTTP routes.
type Controller struct {
	*shared.Base
	RequestTimeout time.Duration
	Sessions       SessionResolver
}
