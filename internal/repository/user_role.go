package repository

import (
	"context"

	"catalog-desk/internal/model"
)

type UserRoleRepository struct{ DB DBTX }

// Roles reads assignments in stable order.
func (r UserRoleRepository) Roles(ctx context.Context, userID int64) ([]model.UserRole, error) {
	rows, err := r.DB.QueryContext(
		ctx,
		"SELECT user_id,role_code,assigned_at FROM user_roles WHERE user_id=$1 ORDER BY role_code",
		userID,
	)
	if err != nil {
		return nil, err
	}
	return Collect(
		rows, func(row Scanner) (model.UserRole, error) {
			var value model.UserRole
			err := row.Scan(&value.UserID, &value.RoleCode, &value.AssignedAt)
			return value, err
		},
	)
}

// Replace must share the authorized account transaction and follow its users.role
// update, so the compatibility trigger cannot reintroduce removed assignments.
func (r UserRoleRepository) Replace(ctx context.Context, userID int64, codes []string) error {
	if _, err := r.DB.ExecContext(ctx, "DELETE FROM user_roles WHERE user_id=$1", userID); err != nil {
		return err
	}
	_, err := r.DB.ExecContext(
		ctx,
		"INSERT INTO user_roles(user_id,role_code) SELECT $1,unnest($2::text[])",
		userID,
		codes,
	)
	return err
}
