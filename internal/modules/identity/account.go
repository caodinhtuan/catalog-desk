package identity

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/security"
)

// SaveUser serializes administrative changes and immediately revokes existing sessions.
func (s Accounts) SaveUser(ctx context.Context, actor, id int64, input model.UserInput) error {
	var hash string
	var err error
	if input.Password != "" {
		hash, err = security.HashPassword(input.Password)
		if err != nil {
			return err
		}
	}
	roles, err := normalizeUserRoles(input.Roles, input.Role)
	if err != nil {
		return err
	}
	return adminTransaction(
		ctx, s.DB, actor, func(tx *sql.Tx) error {
			actorUser, err := (repository.SessionRepository{DB: tx}).Authorization(ctx, actor)
			if err != nil {
				return err
			}
			intent := "identity.users:update"
			if id == 0 {
				intent = "identity.users:create"
			}
			if !actorUser.HasPermission(intent) {
				return model.ErrForbidden
			}
			roleStore := repository.RoleRepository{DB: tx}
			count, err := roleStore.CountCodes(ctx, roles)
			if err != nil {
				return err
			}
			if count != len(roles) {
				return ErrRole
			}
			users := repository.UserRepository{DB: tx}
			newAdmin, err := roleStore.CodesHavePermission(ctx, roles, "admin")
			if err != nil {
				return err
			}
			if id == 0 && (!actorUser.HasPermission("identity.users:manage_roles") ||
				(newAdmin && !actorUser.HasPermission("identity.users:manage_admins"))) {
				return model.ErrForbidden
			}
			primary := roles[0]
			var old model.Account
			if id != 0 {
				old, err = users.ForUpdate(ctx, id)
				if err != nil {
					return err
				}
				if slices.Contains(roles, old.Role) {
					primary = old.Role
				}
				if actor == id && (!slices.Equal(old.RoleCodes, roles) || !input.Active) {
					return ErrLastAdmin
				}
				oldAdmin, err := (repository.AccessRepository{DB: tx}).UserHasPermission(ctx, id, "admin")
				if err != nil {
					return err
				}
				if !slices.Equal(old.RoleCodes, roles) && !actorUser.HasPermission("identity.users:manage_roles") {
					return model.ErrForbidden
				}
				if (oldAdmin || newAdmin) && !actorUser.HasPermission("identity.users:manage_admins") {
					return model.ErrForbidden
				}
				if oldAdmin && (!newAdmin || !input.Active) {
					admins, err := users.ActiveAdminCount(ctx)
					if err != nil {
						return err
					}
					if admins <= 1 {
						return ErrLastAdmin
					}
				}
			}
			account := model.Account{
				ID:           id,
				Name:         input.Name,
				Email:        input.Email,
				Role:         primary,
				Active:       input.Active,
				PasswordHash: hash,
			}
			if id == 0 {
				if hash == "" {
					return ErrCredentials
				}
				id, err = users.CreateID(ctx, account)
				if err != nil {
					return err
				}
			} else if err = users.Update(ctx, account); err != nil {
				return err
			}
			if err = (repository.UserRoleRepository{DB: tx}).Replace(ctx, id, roles); err != nil {
				return err
			}
			if old.ID != 0 {
				return (repository.SessionRepository{DB: tx}).RevokeUser(ctx, id)
			}
			return nil
		},
	)
}

func (s Accounts) UpdateProfile(ctx context.Context, id int64, input model.ProfileInput) (bool, error) {
	sensitive := false
	err := identityTransaction(
		ctx, s.DB, func(tx *sql.Tx) error {
			var err error
			ctx, err = repository.RefreshProfileAuthorization(ctx, tx)
			if err != nil {
				return err
			}
			user, _, system := model.Authorization(ctx)
			if !system && (user == nil || user.ID != id) {
				return model.ErrForbidden
			}
			users := repository.UserRepository{DB: tx}
			account, err := users.ForUpdate(ctx, id)
			if err != nil {
				return err
			}
			sensitive = account.Email != input.Email || input.NewPassword != ""
			if sensitive && !security.CheckPassword(account.PasswordHash, input.CurrentPassword) {
				return ErrCredentials
			}
			if input.NewPassword != "" {
				account.PasswordHash, err = security.HashPassword(input.NewPassword)
				if err != nil {
					return err
				}
			}
			account.Name, account.Email, account.JobTitle = input.Name, input.Email, input.JobTitle
			if err = users.UpdateProfile(ctx, account); err != nil {
				return err
			}
			if sensitive {
				return (repository.SessionRepository{DB: tx}).RevokeUser(ctx, id)
			}
			return nil
		},
	)
	if err != nil {
		return false, err
	}
	return sensitive, nil
}

func normalizeUserRoles(input []string, legacy string) ([]string, error) {
	roles := slices.Clone(input)
	if input == nil {
		roles = []string{legacy}
	}
	if len(roles) == 0 || len(roles) > 32 {
		return nil, ErrRole
	}
	for i := range roles {
		roles[i] = strings.TrimSpace(roles[i])
		if !roleCode.MatchString(roles[i]) {
			return nil, ErrRole
		}
	}
	slices.Sort(roles)
	return slices.Compact(roles), nil
}
