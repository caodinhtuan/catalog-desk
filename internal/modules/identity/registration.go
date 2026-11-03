package identity

import (
	"context"
	"strings"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/security"
)

// Register creates a viewer; administrative fields from input are never accepted.
func (s Accounts) Register(ctx context.Context, input model.UserInput, ip string) error {
	attempt, err := (repository.LoginAttemptRepository{DB: s.DB}).Record(ctx, "register-ip:"+ip)
	if err != nil {
		return err
	}
	if attempt.Attempts > 5 {
		return ErrThrottled
	}
	hash, err := security.HashPassword(input.Password)
	if err != nil {
		return err
	}
	return (repository.UserRepository{DB: s.DB}).Create(
		ctx, model.Account{
			Name: strings.TrimSpace(input.Name), Email: strings.ToLower(strings.TrimSpace(input.Email)),
			PasswordHash: hash, Role: "viewer", Active: true,
		},
	)
}
