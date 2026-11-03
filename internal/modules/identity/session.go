package identity

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"time"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/security"
)

func (s Identity) Session(ctx context.Context, raw string) (*model.User, error) {
	return (repository.SessionRepository{DB: s.DB}).Session(ctx, raw)
}

// NewSession rechecks credentials under a shared user lock before writing the cookie digest.
func (s Identity) NewSession(ctx context.Context, id int64, expectedVersion ...time.Time) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	raw := hex.EncodeToString(b)
	err := identityTransaction(
		ctx, s.DB, func(tx *sql.Tx) error {
			state, err := (repository.UserRepository{DB: tx}).CredentialState(ctx, id)
			if err != nil {
				return err
			}
			if !state.Active || len(expectedVersion) > 0 && !state.UpdatedAt.Equal(expectedVersion[0]) {
				return ErrCredentials
			}
			sessions := repository.SessionRepository{DB: tx}
			if err = sessions.DeleteExpired(ctx); err != nil {
				return err
			}
			return sessions.Create(
				ctx,
				model.UserSession{
					TokenHash: security.Digest(raw),
					UserID:    id,
					ExpiresAt: time.Now().Add(8 * time.Hour),
				},
			)
		},
	)
	if err != nil {
		return "", err
	}
	return raw, nil
}
func (s Identity) Logout(ctx context.Context, raw string) error {
	return (repository.SessionRepository{DB: s.DB}).Delete(ctx, raw)
}
