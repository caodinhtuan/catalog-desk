package repository

import (
	"context"
	"database/sql"

	"catalog-desk/internal/model"
)

// DBTX allows account and RBAC repositories to share the service's transaction.
type DBTX interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// AccessRepository serializes all account/role/permission administrative mutations.
type AccessRepository struct{ DB DBTX }

func (r AccessRepository) LockActor(ctx context.Context, actor int64) (bool, error) {
	if _, err := r.DB.ExecContext(ctx, "SELECT pg_advisory_xact_lock(723951105)"); err != nil {
		return false, err
	}
	user, err := (SessionRepository{DB: r.DB}).Authorization(ctx, actor)
	if err != nil {
		return false, err
	}
	_, intent, _ := model.Authorization(ctx)
	return user.HasPermission("identity.rbac:manage") && (intent == "" || user.HasPermission(intent)), nil
}

func (r AccessRepository) UserHasPermission(ctx context.Context, userID int64, code string) (bool, error) {
	var allowed bool
	err := r.DB.QueryRowContext(
		ctx,
		`SELECT EXISTS(SELECT 1 
						FROM users u 
						    JOIN user_roles ur ON ur.user_id=u.id 
						WHERE u.id=$1 AND u.is_active AND rbac_role_allows(ur.role_code,$2))`,
		userID,
		governanceIntent(code),
	).Scan(&allowed)
	return allowed, err
}

func governanceIntent(code string) string {
	if code == "admin" {
		return "identity.rbac:manage"
	}
	return code
}
