package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/security"
)

// PolicyPreview is computed from current DB grants, never from browser input.
type PolicyPreview struct {
	Mode            string
	MissingGrants   int
	MissingBindings []string
}

func PreviewPolicy(ctx context.Context, db repository.DBTX) (PolicyPreview, error) {
	mode, err := (repository.ResourcePermissionRepository{DB: db}).Mode(ctx)
	if err != nil {
		return PolicyPreview{}, err
	}
	_, preview, err := policyBackfill(ctx, db, mode)
	return preview, err
}
func policyBackfill(ctx context.Context, db repository.DBTX, mode string) (map[string][]string, PolicyPreview, error) {
	preview := PolicyPreview{Mode: mode}
	bindings, err := (repository.ResourcePermissionRepository{DB: db}).Bindings(ctx)
	if err != nil {
		return nil, preview, err
	}
	preview.MissingBindings = missingActionBindings(bindings)
	roles, err := (repository.RoleRepository{DB: db}).Roles(ctx)
	if err != nil {
		return nil, preview, err
	}
	changes := map[string][]string{}
	for _, role := range roles {
		codes := slices.Clone(role.Permissions)
		if mode == "compatibility" {
			for _, b := range bindings {
				if role.Can(b.Legacy) && !slices.Contains(codes, b.Permission) {
					codes = append(codes, b.Permission)
					preview.MissingGrants++
				}
			}
		}
		slices.Sort(codes)
		changes[role.Code] = slices.Compact(codes)
	}
	return changes, preview, nil
}
func (s RBAC) CutoverPolicy(ctx context.Context, actor int64) error {
	return adminTransaction(
		ctx, s.DB, actor, func(tx *sql.Tx) error {
			return cutoverPolicy(ctx, tx, actor)
		},
	)
}
func policyDecisions(roles []model.Role, bindings []model.ResourcePermission, mode string) []string {
	var out []string
	for _, role := range roles {
		u := model.User{
			ID:                1,
			Active:            true,
			Permissions:       role.Permissions,
			Roles:             []model.Role{role},
			AuthorizationMode: mode,
			Bindings:          map[string]model.ResourcePermission{},
		}
		for _, b := range bindings {
			u.Bindings[b.Intent()] = b
		}
		for _, intent := range model.RegisteredActions() {
			if u.HasPermission(intent) {
				out = append(out, role.Code+"/"+intent)
			}
		}
	}
	slices.Sort(out)
	return out
}
func (s RBAC) BindPermission(ctx context.Context, actor int64, b model.ResourcePermission) error {
	if !model.RegisteredAction(b.Intent()) || !security.ValidPolicyCode(b.Permission) || strings.Contains(
		b.Permission,
		"*",
	) {
		return ErrPermissionDetails
	}
	return adminTransaction(
		ctx, s.DB, actor, func(tx *sql.Tx) error {
			return bindPermission(ctx, tx, actor, b)
		},
	)
}
func appendPolicyAudit(ctx context.Context, tx *sql.Tx, actor int64, action, target string, before, after any) error {
	old, err := json.Marshal(before)
	if err != nil {
		return err
	}
	next, err := json.Marshal(after)
	if err != nil {
		return err
	}
	return (repository.AuthorizationAuditRepository{DB: tx}).Append(
		ctx,
		model.AuthorizationAudit{
			ActorID:   &actor,
			Action:    action,
			Resource:  "identity.rbac",
			Target:    target,
			Before:    old,
			After:     next,
			RequestID: model.AuthorizationTrace(ctx),
		},
	)
}

func missingActionBindings(bindings []model.ResourcePermission) []string {
	bound := make(map[string]bool, len(bindings))
	for _, b := range bindings {
		bound[b.Intent()] = b.Permission != "" && !strings.Contains(b.Permission, "*")
	}
	var missing []string
	for _, intent := range model.RegisteredActions() {
		if !bound[intent] {
			missing = append(missing, intent)
		}
	}
	return missing
}

func cutoverPolicy(ctx context.Context, tx *sql.Tx, actor int64) error {
	mode, err := (repository.ResourcePermissionRepository{DB: tx}).Mode(ctx)
	if err != nil {
		return err
	}
	if mode != "compatibility" {
		return &model.RuleError{Message: "Authorization is already granular."}
	}
	changes, preview, err := policyBackfill(ctx, tx, mode)
	if err != nil {
		return err
	}
	bindings, err := (repository.ResourcePermissionRepository{DB: tx}).Bindings(ctx)
	if err != nil {
		return err
	}
	if len(preview.MissingBindings) > 0 {
		return &model.RuleError{Message: "Restore missing action bindings before cutover."}
	}

	roles, err := (repository.RoleRepository{DB: tx}).Roles(ctx)
	if err != nil {
		return err
	}
	beforeRoles := roles
	before := policyDecisions(roles, bindings, "compatibility")
	for role, codes := range changes {
		if err = (repository.RolePermissionRepository{DB: tx}).Replace(ctx, role, codes); err != nil {
			return err
		}
	}

	if err = (repository.ResourcePermissionRepository{DB: tx}).Cutover(ctx); err != nil {
		return err
	}
	roles, err = (repository.RoleRepository{DB: tx}).Roles(ctx)
	if err != nil {
		return err
	}
	after := policyDecisions(roles, bindings, "granular")
	if !slices.Equal(before, after) {
		return &model.RuleError{Message: "Effective access changed; cutover was rolled back."}
	}
	return appendPolicyAudit(
		ctx, tx, actor, "policy.cutover", "authorization", struct {
			Mode      string
			Roles     []model.Role
			Decisions []string
		}{"compatibility", beforeRoles, before}, struct {
			Mode      string
			Roles     []model.Role
			Decisions []string
		}{"granular", roles, after},
	)
}

func bindPermission(ctx context.Context, tx *sql.Tx, actor int64, b model.ResourcePermission) error {
	store := repository.ResourcePermissionRepository{DB: tx}
	bindings, err := store.Bindings(ctx)
	if err != nil {
		return err
	}
	var old model.ResourcePermission
	for _, value := range bindings {
		if value.Intent() == b.Intent() {
			old = value
			break
		}
	}
	if old.Permission == "" {
		return ErrPermissionDetails
	}
	b.Legacy = old.Legacy
	if err = store.Bind(ctx, b); err != nil {
		return err
	}
	n, err := (repository.UserRepository{DB: tx}).ActiveAdminCount(ctx)
	if err != nil {
		return err
	}
	if n < 1 {
		return ErrRoleProtected
	}
	return appendPolicyAudit(ctx, tx, actor, "policy.binding.update", b.Intent(), old, b)
}
