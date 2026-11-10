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
			return saveUser(ctx, tx, actor, id, input, roles, hash)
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
			sensitive, err = updateProfileCredentials(&account, input)
			if err != nil {
				return err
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

func saveUser(
	ctx context.Context,
	tx *sql.Tx,
	actor, id int64,
	input model.UserInput,
	roles []string,
	hash string,
) error {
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
	newAdmin, err := roleStore.CodesHavePermission(ctx, roles, "admin")
	if err != nil {
		return err
	}
	if id == 0 && (!actorUser.HasPermission("identity.users:manage_roles") ||
		(newAdmin && !actorUser.HasPermission("identity.users:manage_admins"))) {
		return model.ErrForbidden
	}
	old, primary, err := existingUserForEdit(ctx, tx, id, input, roles, actorUser, newAdmin)
	if err != nil {
		return err
	}
	account := model.Account{
		ID:           id,
		Name:         input.Name,
		Email:        input.Email,
		Role:         primary,
		Active:       input.Active,
		PasswordHash: hash,
	}
	return persistUser(ctx, tx, account, roles, old.ID != 0)
}

func validateUserRoleChange(
	ctx context.Context,
	tx *sql.Tx,
	actorUser *model.User,
	roles []string,
	newAdmin, active bool,
	old model.Account,
) error {
	oldAdmin, err := (repository.AccessRepository{DB: tx}).UserHasPermission(ctx, old.ID, "admin")
	if err != nil {
		return err
	}
	if !slices.Equal(old.RoleCodes, roles) && !actorUser.HasPermission("identity.users:manage_roles") {
		return model.ErrForbidden
	}
	if (oldAdmin || newAdmin) && !actorUser.HasPermission("identity.users:manage_admins") {
		return model.ErrForbidden
	}
	if oldAdmin && (!newAdmin || !active) {
		admins, err := (repository.UserRepository{DB: tx}).ActiveAdminCount(ctx)
		if err != nil {
			return err
		}
		if admins <= 1 {
			return ErrLastAdmin
		}
	}
	return nil
}

func updateProfileCredentials(account *model.Account, input model.ProfileInput) (bool, error) {
	var err error
	sensitive := account.Email != input.Email || input.NewPassword != ""
	if sensitive && !security.CheckPassword(account.PasswordHash, input.CurrentPassword) {
		return false, ErrCredentials
	}
	if input.NewPassword != "" {
		account.PasswordHash, err = security.HashPassword(input.NewPassword)
		if err != nil {
			return false, err
		}
	}
	return sensitive, nil
}

func existingUserForEdit(
	ctx context.Context,
	tx *sql.Tx,
	id int64,
	input model.UserInput,
	roles []string,
	actorUser *model.User,
	newAdmin bool,
) (model.Account, string, error) {
	var err error
	users := repository.UserRepository{DB: tx}
	primary := roles[0]
	var old model.Account
	if id != 0 {
		old, err = users.ForUpdate(ctx, id)
		if err != nil {
			return model.Account{}, "", err
		}
		if slices.Contains(roles, old.Role) {
			primary = old.Role
		}
		if actorUser.ID == id && (!slices.Equal(old.RoleCodes, roles) || !input.Active) {
			return model.Account{}, "", ErrLastAdmin
		}
		if err := validateUserRoleChange(ctx, tx, actorUser, roles, newAdmin, input.Active, old); err != nil {
			return model.Account{}, "", err
		}
	}
	return old, primary, nil
}

func persistUser(ctx context.Context, tx *sql.Tx, account model.Account, roles []string, existing bool) error {
	users := repository.UserRepository{DB: tx}
	id := account.ID
	hash := account.PasswordHash
	var err error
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
	if existing {
		return (repository.SessionRepository{DB: tx}).RevokeUser(ctx, id)
	}
	return nil
}
