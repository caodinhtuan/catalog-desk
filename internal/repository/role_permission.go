package repository

import (
	"context"
)

type RolePermissionRepository struct{ DB DBTX }

// Replace is called on the same transaction as the authorized role save.
func (r RolePermissionRepository) Replace(ctx context.Context, role string, grants []string) error {
	if _, err := r.DB.ExecContext(ctx, "DELETE FROM role_permissions WHERE role_code=$1", role); err != nil {
		return err
	}
	_, err := r.DB.ExecContext(
		ctx,
		"INSERT INTO role_permissions(role_code,permission_code) SELECT $1,unnest($2::text[])",
		role,
		grants,
	)
	return err
}
