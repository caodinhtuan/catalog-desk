package repository

import (
	"context"

	"catalog-desk/internal/model"
)

type ResourcePermissionRepository struct{ DB DBTX }

func (r ResourcePermissionRepository) Bindings(ctx context.Context) ([]model.ResourcePermission, error) {
	rows, err := r.DB.QueryContext(
		ctx,
		"SELECT resource_key,action_key,permission_code,legacy_code FROM resource_permissions ORDER BY resource_key,action_key",
	)
	if err != nil {
		return nil, err
	}
	return Collect(
		rows, func(row Scanner) (model.ResourcePermission, error) {
			var v model.ResourcePermission
			err := row.Scan(&v.Resource, &v.Action, &v.Permission, &v.Legacy)
			return v, err
		},
	)
}
func (r ResourcePermissionRepository) Mode(ctx context.Context) (string, error) {
	var mode string
	err := r.DB.QueryRowContext(ctx, "SELECT mode FROM authorization_policy WHERE singleton").Scan(&mode)
	return mode, err
}
func (r ResourcePermissionRepository) Bind(ctx context.Context, b model.ResourcePermission) error {
	result, err := r.DB.ExecContext(
		ctx,
		"UPDATE resource_permissions SET permission_code=$3,updated_at=now() WHERE resource_key=$1 AND action_key=$2",
		b.Resource,
		b.Action,
		b.Permission,
	)
	return Affected(result, err)
}

func (r ResourcePermissionRepository) Cutover(ctx context.Context) error {
	_, err := r.DB.ExecContext(ctx, "UPDATE authorization_policy SET mode='granular',updated_at=now() WHERE singleton")
	return err
}
