package repository

import (
	"context"
	"database/sql"

	"catalog-desk/internal/model"
	"catalog-desk/internal/security"
)

type AuthorizationVersion struct {
	UserVersion, RBACVersion int64
	Epoch, UserEpoch         string
}
type SessionState struct {
	User    model.User
	Version AuthorizationVersion
}

// SessionState always verifies session expiry/revocation and active status in PostgreSQL.
// No role/grant JOINs are needed on a Redis hit.
func (r SessionRepository) SessionState(ctx context.Context, raw string) (SessionState, error) {
	var s SessionState
	if len(raw) != 64 {
		return s, sql.ErrNoRows
	}
	err := r.DB.QueryRowContext(
		ctx, `SELECT u.id,u.full_name,u.email,u.role,u.job_title,u.is_active,u.locale,u.theme,
 					u.authorization_version,p.version,p.cache_epoch::text,u.authorization_epoch::text 
				FROM user_sessions s 
				    JOIN users u ON u.id=s.user_id
 					CROSS JOIN authorization_policy p 
                WHERE s.token_hash=$1 AND s.expires_at>now() AND u.is_active`, security.Digest(raw),
	).Scan(
		&s.User.ID,
		&s.User.Name,
		&s.User.Email,
		&s.User.Role,
		&s.User.JobTitle,
		&s.User.Active,
		&s.User.Locale,
		&s.User.Theme,
		&s.Version.UserVersion,
		&s.Version.RBACVersion,
		&s.Version.Epoch,
		&s.Version.UserEpoch,
	)
	return s, err
}

type versionScanner struct {
	row     Scanner
	version *AuthorizationVersion
}

func (s versionScanner) Scan(dest ...any) error {
	return s.row.Scan(
		append(
			dest,
			&s.version.UserVersion,
			&s.version.RBACVersion,
			&s.version.Epoch,
			&s.version.UserEpoch,
		)...,
	)
}

// AuthorizationSnapshot One MVCC statement reads grants and versions together, preventing stale-fill races.
func (r SessionRepository) AuthorizationSnapshot(ctx context.Context, id int64) (
	*model.User,
	AuthorizationVersion,
	error,
) {
	var v AuthorizationVersion
	u, err := scanAuthorization(
		versionScanner{
			r.DB.QueryRowContext(
				ctx,
				authorizationSelect+`,u.authorization_version,p.version,p.cache_epoch::text,u.authorization_epoch::text
 					FROM users u 
						CROSS JOIN authorization_policy p 
					WHERE u.id=$1 AND u.is_active`,
				id,
			), &v,
		},
	)
	return u, v, err
}
