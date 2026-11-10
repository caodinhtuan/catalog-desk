package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
)

var roleCode = regexp.MustCompile(`^[a-z][a-z0-9_-]{2,31}$`)
var requiredAdminPermissions = []string{"read", "profile", "manage", "admin"}

func (s RBAC) SaveRole(ctx context.Context, actor int64, role model.Role, create bool) error {
	role.Name = strings.TrimSpace(role.Name)
	role.Description = strings.TrimSpace(role.Description)
	if !roleCode.MatchString(role.Code) || utf8.RuneCountInString(role.Name) < 1 ||
		utf8.RuneCountInString(role.Name) > 80 || utf8.RuneCountInString(role.Description) > 300 {
		return ErrRoleDetails
	}
	if role.Code == "admin" {
		for _, p := range requiredAdminPermissions {
			if !role.Can(p) {
				return ErrRoleProtected
			}
		}
	}
	return adminTransaction(
		ctx, s.DB, actor, func(tx *sql.Tx) error {
			return saveRole(ctx, tx, actor, role, create)
		},
	)
}
func (s RBAC) DeleteRole(ctx context.Context, actor int64, code string) error {
	return adminTransaction(
		ctx, s.DB, actor, func(tx *sql.Tx) error {
			return deleteAccessRecord(ctx, repository.RoleRepository{DB: tx}, code, ErrRoleProtected, ErrRoleInUse)
		},
	)
}

func saveRole(ctx context.Context, tx *sql.Tx, actor int64, role model.Role, create bool) error {
	var before any
	if !create {
		old, err := (repository.RoleRepository{DB: tx}).Get(ctx, role.Code)
		if err != nil {
			return err
		}
		before = old.Permissions
	}
	grants := slices.Clone(role.Permissions)
	slices.Sort(grants)
	grants = slices.Compact(grants)
	count, err := (repository.PermissionRepository{DB: tx}).CountCodes(ctx, grants)
	if err != nil {
		return err
	}
	if count != len(grants) {
		return ErrRoleDetails
	}
	if err = (repository.RoleRepository{DB: tx}).Save(ctx, role, create); err != nil {
		return err
	}
	if err = (repository.RolePermissionRepository{DB: tx}).Replace(ctx, role.Code, grants); err != nil {
		return err
	}
	admins, err := (repository.UserRepository{DB: tx}).ActiveAdminCount(ctx)
	if err != nil {
		return err
	}
	if admins == 0 {
		return ErrRoleProtected
	}
	old, _ := json.Marshal(before)
	updated, err := (repository.RoleRepository{DB: tx}).Get(ctx, role.Code)
	if err != nil {
		return err
	}
	after, _ := json.Marshal(updated.Permissions)
	return (repository.AuthorizationAuditRepository{DB: tx}).Append(
		ctx,
		model.AuthorizationAudit{
			ActorID:   &actor,
			Action:    "role.grants.update",
			Resource:  "identity.roles",
			Target:    role.Code,
			Before:    old,
			After:     after,
			RequestID: model.AuthorizationTrace(ctx),
		},
	)
}
