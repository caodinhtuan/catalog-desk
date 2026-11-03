package identity

import (
	"context"
	"database/sql"
	"strings"
	"unicode/utf8"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/security"
)

func (s RBAC) SavePermission(ctx context.Context, actor int64, p model.Permission, create bool) error {
	p.Name = strings.TrimSpace(p.Name)
	p.Description = strings.TrimSpace(p.Description)
	p.Group = strings.TrimSpace(p.Group)
	if (create && !security.ValidPolicyCode(p.Code)) || utf8.RuneCountInString(p.Name) < 1 ||
		utf8.RuneCountInString(p.Name) > 120 || utf8.RuneCountInString(p.Description) > 300 ||
		utf8.RuneCountInString(p.Group) < 1 || utf8.RuneCountInString(p.Group) > 80 {
		return ErrPermissionDetails
	}
	if strings.HasSuffix(p.Code, ":*") && !model.RegisteredResource(strings.TrimSuffix(p.Code, ":*")) {
		return ErrPermissionDetails
	}
	return adminTransaction(
		ctx, s.DB, actor, func(tx *sql.Tx) error {
			return (repository.PermissionRepository{DB: tx}).Save(ctx, p, create)
		},
	)
}
func (s RBAC) DeletePermission(ctx context.Context, actor int64, code string) error {
	return adminTransaction(
		ctx, s.DB, actor, func(tx *sql.Tx) error {
			return deleteAccessRecord(
				ctx,
				repository.PermissionRepository{DB: tx},
				code,
				ErrPermissionProtected,
				ErrPermissionInUse,
			)
		},
	)
}
