package identity

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/security"
)

// Login enforces persistent email/IP throttling and checks credentials.
func (s Identity) Login(ctx context.Context, email, password, ip string) (*model.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	attempts := repository.LoginAttemptRepository{DB: s.DB}
	for _, limit := range []struct {
		key string
		max int
	}{{"ip:" + ip, 30}, {"email:" + email, 8}} {
		attempt, err := attempts.Record(ctx, limit.key)
		if err != nil {
			return nil, err
		}
		if attempt.Attempts > limit.max {
			return nil, ErrThrottled
		}
	}
	users := repository.UserRepository{DB: s.DB}
	account, err := users.AccountByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) {
		_, _ = security.HashPassword(password)
		return nil, ErrCredentials
	}
	if err != nil {
		return nil, err
	}
	if !security.CheckPassword(account.PasswordHash, password) || !account.Active {
		return nil, ErrCredentials
	}
	if err = users.MarkLogin(ctx, account.ID); err != nil {
		return nil, err
	}
	if err = attempts.ClearEmail(ctx, email); err != nil {
		return nil, err
	}
	u := account.User()
	return &u, nil
}
