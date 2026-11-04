package repository

import (
	"context"

	"catalog-desk/internal/model"
	"catalog-desk/internal/security"
)

type LoginAttemptRepository struct{ DB DBTX }

func (s LoginAttemptRepository) Record(
	ctx context.Context,
	key string,
) (model.LoginAttempt, error) {
	var v model.LoginAttempt

	err := s.DB.QueryRowContext(
		ctx,
		`
            INSERT INTO login_attempts (
                key_hash
            )
            VALUES ($1)
            ON CONFLICT (key_hash)
            DO UPDATE SET
                attempts = CASE
                    WHEN login_attempts.window_started_at < NOW() - INTERVAL '15 minutes'
                        THEN 1
                    ELSE login_attempts.attempts + 1
                END,
                window_started_at = CASE
                    WHEN login_attempts.window_started_at < NOW() - INTERVAL '15 minutes'
                        THEN NOW()
                    ELSE login_attempts.window_started_at
                END
            RETURNING
                key_hash,
                attempts,
                window_started_at
        `,
		security.Digest(key),
	).Scan(
		&v.KeyHash,
		&v.Attempts,
		&v.WindowStartedAt,
	)

	return v, err
}

func (s LoginAttemptRepository) ClearEmail(ctx context.Context, email string) error {
	_, err := s.DB.ExecContext(ctx, "DELETE FROM login_attempts WHERE key_hash=$1", security.Digest("email:"+email))
	return err
}
