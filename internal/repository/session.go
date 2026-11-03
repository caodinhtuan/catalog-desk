package repository

import (
	"context"
	"database/sql"
	"encoding/json"

	"catalog-desk/internal/model"
	"catalog-desk/internal/security"
)

type SessionRepository struct{ DB DBTX }

func (r SessionRepository) Session(ctx context.Context, raw string) (*model.User, error) {
	if len(raw) != 64 {
		return nil, sql.ErrNoRows
	}
	return scanAuthorization(
		r.DB.QueryRowContext(
			ctx,
			authorizationSelect+` FROM user_sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>now() AND u.is_active`,
			security.Digest(raw),
		),
	)
}

const authorizationSelect = `
    SELECT u.id,
        u.full_name,
        u.email,
        u.role,
        u.job_title,
        u.is_active,
        u.locale,
        u.theme,
        COALESCE(
            (
                SELECT json_agg(
                    json_build_object(
                        'Code', r.code,
                        'Name', r.name,
                        'Permissions',
                        COALESCE(
                            (
                                SELECT json_agg(
                                    rp.permission_code
                                    ORDER BY rp.permission_code
                                )
                                FROM role_permissions rp
                                WHERE rp.role_code = r.code
                            ),
                            '[]'::json
                        )
                    )
                    ORDER BY r.code
                )
                FROM user_roles ur
                JOIN roles r ON r.code = ur.role_code
                WHERE ur.user_id = u.id
            ),
            '[]'::json
        )::text,
        (
            SELECT mode
            FROM authorization_policy
            WHERE singleton
        ),
        COALESCE(
            (
                SELECT json_agg(
                    json_build_object(
                        'Resource', resource_key,
                        'Action', action_key,
                        'Permission', permission_code,
                        'Legacy', legacy_code
                    )
                )
                FROM resource_permissions
            ),
            '[]'::json
        )::text
`

func (r SessionRepository) Authorization(ctx context.Context, userID int64) (*model.User, error) {
	return scanAuthorization(
		r.DB.QueryRowContext(
			ctx,
			authorizationSelect+` FROM users u WHERE u.id=$1 AND u.is_active FOR SHARE OF u`,
			userID,
		),
	)
}

// AuthorizationForUpdate prevents shared-to-exclusive lock upgrades when editing the actor's own profile.
func (r SessionRepository) AuthorizationForUpdate(ctx context.Context, userID int64) (*model.User, error) {
	return scanAuthorization(
		r.DB.QueryRowContext(
			ctx,
			authorizationSelect+` FROM users u WHERE u.id=$1 AND u.is_active FOR UPDATE OF u`,
			userID,
		),
	)
}
func scanAuthorization(row Scanner) (*model.User, error) {
	var u model.User
	var roles, bindings string
	var bindingRows []model.ResourcePermission
	err := row.Scan(
		&u.ID,
		&u.Name,
		&u.Email,
		&u.Role,
		&u.JobTitle,
		&u.Active,
		&u.Locale,
		&u.Theme,
		&roles,
		&u.AuthorizationMode,
		&bindings,
	)
	if err == nil {
		err = json.Unmarshal([]byte(roles), &u.Roles)
	}
	if err == nil {
		err = json.Unmarshal([]byte(bindings), &bindingRows)
		u.Bindings = map[string]model.ResourcePermission{}
		for _, b := range bindingRows {
			u.Bindings[b.Intent()] = b
		}
	}
	if err == nil {
		u.RebuildAuthorization()
	}

	return &u, err
}

func (r SessionRepository) Create(ctx context.Context, v model.UserSession) error {
	_, err := r.DB.ExecContext(
		ctx,
		"INSERT INTO user_sessions(token_hash,user_id,expires_at) VALUES($1,$2,$3)",
		v.TokenHash,
		v.UserID,
		v.ExpiresAt,
	)
	return err
}
func (r SessionRepository) DeleteExpired(ctx context.Context) error {
	_, err := r.DB.ExecContext(ctx, "DELETE FROM user_sessions WHERE expires_at<=now()")
	return err
}
func (r SessionRepository) Delete(ctx context.Context, raw string) error {
	_, err := r.DB.ExecContext(ctx, "DELETE FROM user_sessions WHERE token_hash=$1", security.Digest(raw))
	return err
}
func (r SessionRepository) RevokeUser(ctx context.Context, id int64) error {
	_, err := r.DB.ExecContext(ctx, "DELETE FROM user_sessions WHERE user_id=$1", id)
	return err
}
