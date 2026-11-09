package repository

import (
	"context"
	"encoding/json"

	"catalog-desk/internal/model"
)

type RoleRepository struct{ DB DBTX }

const roleSelect = `SELECT r.code,r.name,r.description,
						COALESCE((SELECT json_agg(permission_code ORDER BY permission_code) 
								  FROM role_permissions rp 
								  WHERE rp.role_code=r.code),'[]'::json)::text,
						r.system,(SELECT count(*) FROM user_roles ur WHERE ur.role_code=r.code) 
					FROM roles r`

func scanRole(row Scanner) (model.Role, error) {
	var v model.Role
	var raw string
	err := row.Scan(&v.Code, &v.Name, &v.Description, &raw, &v.System, &v.Members)
	if err == nil {
		err = json.Unmarshal([]byte(raw), &v.Permissions)
	}
	if err == nil {
		v.SetPermissions(v.Permissions)
	}
	return v, err
}
func (r RoleRepository) Roles(ctx context.Context, order ...Sort) ([]model.Role, error) {
	rows, err := r.DB.QueryContext(
		ctx,
		roleSelect+" ORDER BY "+OrderBy(order, RoleSortColumns(), "r.system DESC,r.code", "r.code ASC"),
	)
	if err != nil {
		return nil, err
	}
	return Collect(rows, scanRole)
}
func (r RoleRepository) Get(ctx context.Context, code string) (model.Role, error) {
	return scanRole(r.DB.QueryRowContext(ctx, roleSelect+" WHERE r.code=$1", code))
}

func (r RoleRepository) RoleExists(ctx context.Context, code string) (bool, error) {
	var exists bool
	err := r.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM roles WHERE code=$1)", code).Scan(&exists)
	return exists, err
}

func (r RoleRepository) Save(ctx context.Context, v model.Role, create bool) error {
	if create {
		_, err := r.DB.ExecContext(
			ctx,
			"INSERT INTO roles(code,name,description) VALUES($1,$2,$3)",
			v.Code,
			v.Name,
			v.Description,
		)
		return err
	}
	result, err := r.DB.ExecContext(
		ctx,
		"UPDATE roles SET name=$2,description=$3 WHERE code=$1",
		v.Code,
		v.Name,
		v.Description,
	)
	return Affected(result, err)
}
func (r RoleRepository) SystemForUpdate(ctx context.Context, code string) (bool, error) {
	var system bool
	err := r.DB.QueryRowContext(ctx, "SELECT system FROM roles WHERE code=$1 FOR UPDATE", code).Scan(&system)
	return system, err
}
func (r RoleRepository) InUse(ctx context.Context, code string) (bool, error) {
	var used bool
	err := r.DB.QueryRowContext(
		ctx,
		"SELECT EXISTS(SELECT 1 FROM user_roles WHERE role_code=$1) OR EXISTS(SELECT 1 FROM users WHERE role=$1)",
		code,
	).Scan(&used)
	return used, err
}
func (r RoleRepository) Delete(ctx context.Context, code string) error {
	result, err := r.DB.ExecContext(ctx, "DELETE FROM roles WHERE code=$1", code)
	return Affected(result, err)
}

func (r RoleRepository) CountCodes(ctx context.Context, codes []string) (int, error) {
	var count int
	err := r.DB.QueryRowContext(ctx, "SELECT count(*) FROM roles WHERE code=ANY($1::text[])", codes).Scan(&count)
	return count, err
}
func (r RoleRepository) CodesHavePermission(ctx context.Context, codes []string, permission string) (bool, error) {
	var allowed bool
	err := r.DB.QueryRowContext(
		ctx,
		"SELECT EXISTS(SELECT 1 FROM roles WHERE code=ANY($1::text[]) AND rbac_role_allows(code,$2))",
		codes,
		governanceIntent(permission),
	).Scan(&allowed)
	return allowed, err
}
