package repository

import (
	"context"
	"database/sql"
	"encoding/json"

	"catalog-desk/internal/model"
)

type UserRepository struct{ DB DBTX }

// Users is the team-list projection. Credentials are never exposed to the web layer.
func (r UserRepository) Users(ctx context.Context, q string) ([]model.User, error) {
	rows, err := r.DB.QueryContext(
		ctx,
		`SELECT id,
       			full_name,
       			email,
       			role,
       			job_title,
       			is_active,
       			COALESCE(to_char(last_login_at,'DD Mon YYYY · HH24:MI'),'Never signed in'),
       			COALESCE((SELECT string_agg(r.name,', ' ORDER BY r.code) 
       			          FROM user_roles ur 
                              JOIN roles r ON r.code=ur.role_code
       			          WHERE ur.user_id=users.id),'') 
			FROM users 
			WHERE strpos(lower(full_name||' '||email||' '||role||' '||
			                   COALESCE((SELECT string_agg(r.name||' '||r.code,' ') 
			                             FROM user_roles ur 
			                             JOIN roles r ON r.code=ur.role_code 
			                             WHERE ur.user_id=users.id),'')
			             ),lower($1)
			      )>0 
			ORDER BY id`,
		q,
	)
	if err != nil {
		return nil, err
	}
	defer func(rows *sql.Rows) {
		err := rows.Close()
		if err != nil {
		}
	}(rows)
	var out []model.User
	for rows.Next() {
		var u model.User
		if err := rows.Scan(
			&u.ID,
			&u.Name,
			&u.Email,
			&u.Role,
			&u.JobTitle,
			&u.Active,
			&u.LastLogin,
			&u.RoleName,
		); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
func (r UserRepository) User(ctx context.Context, id int64) (model.User, error) {
	var u model.User
	var roles string
	err := r.DB.QueryRowContext(
		ctx,
		`SELECT id,
       			full_name,
       			email,
       			role,
       			is_active,
       			COALESCE((
					SELECT json_agg(role_code ORDER BY role_code) 
					FROM user_roles 
					WHERE user_id=users.id),
				'[]'::json)::text 
			FROM users 
			WHERE id=$1`,
		id,
	).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.Active, &roles)
	if err == nil {
		err = json.Unmarshal([]byte(roles), &u.RoleCodes)
	}
	return u, err
}

// SavePreferences changes only supplied fields. Empty means omitted, allowing
// locale and theme requests to save independently without overwriting each other.
func (r UserRepository) SavePreferences(ctx context.Context, id int64, locale, theme string) error {
	_, err := r.DB.ExecContext(
		ctx,
		"UPDATE users SET locale=COALESCE(NULLIF($2,''),locale),theme=COALESCE(NULLIF($3,''),theme),updated_at=now() WHERE id=$1",
		id,
		locale,
		theme,
	)
	return err
}

const accountColumns = `id,
						full_name,
						email,
						password_hash,
						role,
						is_active,
						job_title,
						locale,
						theme,
						created_at,
						updated_at,
						last_login_at,
						COALESCE(
							(SELECT json_agg(role_code ORDER BY role_code) 
							FROM user_roles 
							WHERE user_id=users.id),
						'[]'::json)::text`

func scanAccount(row Scanner) (model.Account, error) {
	var a model.Account
	var roles string
	err := row.Scan(
		&a.ID,
		&a.Name,
		&a.Email,
		&a.PasswordHash,
		&a.Role,
		&a.Active,
		&a.JobTitle,
		&a.Locale,
		&a.Theme,
		&a.CreatedAt,
		&a.UpdatedAt,
		&a.LastLoginAt,
		&roles,
	)
	if err == nil {
		err = json.Unmarshal([]byte(roles), &a.RoleCodes)
	}
	return a, err
}
func (r UserRepository) AccountByEmail(ctx context.Context, email string) (model.Account, error) {
	return scanAccount(r.DB.QueryRowContext(ctx, "SELECT "+accountColumns+" FROM users WHERE lower(email)=$1", email))
}
func (r UserRepository) ForUpdate(ctx context.Context, id int64) (model.Account, error) {
	return scanAccount(r.DB.QueryRowContext(ctx, "SELECT "+accountColumns+" FROM users WHERE id=$1 FOR UPDATE", id))
}
func (r UserRepository) CredentialState(ctx context.Context, id int64) (model.Account, error) {
	var a model.Account
	err := r.DB.QueryRowContext(ctx, "SELECT is_active,updated_at FROM users WHERE id=$1 FOR SHARE", id).Scan(
		&a.Active,
		&a.UpdatedAt,
	)
	return a, err
}
func (r UserRepository) ActiveAdminCount(ctx context.Context) (int, error) {
	var n int
	err := r.DB.QueryRowContext(
		ctx,
		`SELECT count(*)
			FROM users u 
			WHERE u.is_active AND EXISTS(
											SELECT 1 
											FROM user_roles ur 
											WHERE ur.user_id=u.id AND 
												  rbac_role_allows(ur.role_code,'identity.rbac:manage')
										)`,
	).Scan(&n)
	return n, err
}
func (r UserRepository) Create(ctx context.Context, a model.Account) error {
	_, err := r.CreateID(ctx, a)
	return err
}
func (r UserRepository) Update(ctx context.Context, a model.Account) error {
	result, err := r.DB.ExecContext(
		ctx,
		`UPDATE users 
			SET full_name=$2,
			    email=$3,
			    role=$4,
			    is_active=$5,
			    password_hash=CASE WHEN $6='' THEN password_hash ELSE $6 END,
			    updated_at=now() 
			WHERE id=$1`,
		a.ID,
		a.Name,
		a.Email,
		a.Role,
		a.Active,
		a.PasswordHash,
	)
	return Affected(result, err)
}
func (r UserRepository) UpdateProfile(ctx context.Context, a model.Account) error {
	result, err := r.DB.ExecContext(
		ctx,
		"UPDATE users SET full_name=$2,email=$3,job_title=$4,password_hash=$5,updated_at=now() WHERE id=$1",
		a.ID,
		a.Name,
		a.Email,
		a.JobTitle,
		a.PasswordHash,
	)
	return Affected(result, err)
}
func (r UserRepository) MarkLogin(ctx context.Context, id int64) error {
	_, err := r.DB.ExecContext(ctx, "UPDATE users SET last_login_at=now() WHERE id=$1", id)
	return err
}

// CreateID lets the account transaction assign all roles to the new account atomically.
func (r UserRepository) CreateID(ctx context.Context, a model.Account) (int64, error) {
	var id int64
	err := r.DB.QueryRowContext(
		ctx,
		"INSERT INTO users(full_name,email,password_hash,role,is_active) VALUES($1,$2,$3,$4,$5) RETURNING id",
		a.Name,
		a.Email,
		a.PasswordHash,
		a.Role,
		a.Active,
	).Scan(&id)
	return id, err
}
