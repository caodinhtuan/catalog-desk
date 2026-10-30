package model

import (
	"context"
	"strings"
)

type authorizationKey struct{}
type authorization struct {
	User   *User
	Intent string
	System bool
	Trace  string
}

func WithAuthorization(ctx context.Context, user *User, intent string, trace ...string) context.Context {
	value, _ := ctx.Value(authorizationKey{}).(authorization)
	value.User = user
	value.Intent = intent
	value.System = false
	if len(trace) > 0 {
		value.Trace = trace[0]
	}
	return context.WithValue(ctx, authorizationKey{}, value)
}
func AuthorizationTrace(ctx context.Context) string {
	value, _ := ctx.Value(authorizationKey{}).(authorization)
	return value.Trace
}

// SystemContext is explicit for trusted seed/maintenance/test callers, never HTTP.
func SystemContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, authorizationKey{}, authorization{System: true})
}
func Authorization(ctx context.Context) (*User, string, bool) {
	value, _ := ctx.Value(authorizationKey{}).(authorization)
	return value.User, value.Intent, value.System
}
func ResourceOf(code string) string { resource, _, _ := strings.Cut(code, ":"); return resource }
