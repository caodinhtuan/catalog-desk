package repository

import (
	"context"
	"strings"

	"catalog-desk/internal/model"
)

type PermissionRepository struct{ DB DBTX }

const permissionSelect = `SELECT p.code,
								p.name,
								p.description,
								p.group_name,
								p.system,
								(SELECT count(*) 
								 FROM role_permissions rp 
								 WHERE rp.permission_code=p.code) 
						FROM permissions p`

func scanPermission(row Scanner) (model.Permission, error) {
	var v model.Permission
	err := row.Scan(&v.Code, &v.Name, &v.Description, &v.Group, &v.System, &v.Roles)
	return v, err
}
func (r PermissionRepository) Permissions(ctx context.Context, query string, order ...Sort) (
	[]model.Permission,
	error,
) {
	rows, err := r.DB.QueryContext(
		ctx,
		permissionSelect+" WHERE strpos(lower(p.code||' '||p.name||' '||p.group_name),lower($1))>0 ORDER BY "+
			OrderBy(
				order,
				PermissionSortColumns(),
				"p.group_name,p.code",
				"p.code ASC",
			),
		strings.TrimSpace(query),
	)
	if err != nil {
		return nil, err
	}
	return Collect(rows, scanPermission)
}
func (r PermissionRepository) Get(ctx context.Context, code string) (model.Permission, error) {
	return scanPermission(r.DB.QueryRowContext(ctx, permissionSelect+" WHERE p.code=$1", code))
}

func (r PermissionRepository) CountCodes(ctx context.Context, codes []string) (int, error) {
	var n int
	err := r.DB.QueryRowContext(ctx, "SELECT count(*) FROM permissions WHERE code=ANY($1)", codes).Scan(&n)
	return n, err
}
func (r PermissionRepository) Save(ctx context.Context, v model.Permission, create bool) error {
	if create {
		_, err := r.DB.ExecContext(
			ctx,
			"INSERT INTO permissions(code,name,description,group_name) VALUES($1,$2,$3,$4)",
			v.Code,
			v.Name,
			v.Description,
			v.Group,
		)
		return err
	}
	result, err := r.DB.ExecContext(
		ctx,
		"UPDATE permissions SET name=$2,description=$3,group_name=$4 WHERE code=$1",
		v.Code,
		v.Name,
		v.Description,
		v.Group,
	)
	return Affected(result, err)
}
func (r PermissionRepository) SystemForUpdate(ctx context.Context, code string) (bool, error) {
	var system bool
	err := r.DB.QueryRowContext(ctx, "SELECT system FROM permissions WHERE code=$1 FOR UPDATE", code).Scan(&system)
	return system, err
}
func (r PermissionRepository) InUse(ctx context.Context, code string) (bool, error) {
	var used bool
	err := r.DB.QueryRowContext(
		ctx,
		`SELECT EXISTS(SELECT 1 FROM role_permissions WHERE permission_code=$1) OR
       			EXISTS(SELECT 1 FROM resource_permissions WHERE permission_code=$1)`,
		code,
	).Scan(&used)
	return used, err
}
func (r PermissionRepository) Delete(ctx context.Context, code string) error {
	result, err := r.DB.ExecContext(ctx, "DELETE FROM permissions WHERE code=$1", code)
	return Affected(result, err)
}
