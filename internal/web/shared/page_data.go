package shared

import (
	"net/http"

	"catalog-desk/internal/repository"
)

// Render coordinates data loading; renderPage only formats and writes HTML.
func (a *Base) Render(w http.ResponseWriter, r *http.Request, p Page, status int) {
	if err := a.preparePageData(r, &p); err != nil {
		a.Fail(w, r, err)
		return
	}
	a.renderPage(w, r, p, status)
}
func (a *Base) preparePageData(r *http.Request, p *Page) error {
	if p.Kind == "role-form" || len(p.Roles) > 0 {
		permissions, err := (repository.PermissionRepository{DB: a.DB}).Permissions(r.Context(), "")
		if err != nil {
			return err
		}
		p.PermissionNames = make(map[string]string, len(permissions))
		for _, permission := range permissions {
			p.PermissionNames[permission.Code] = permission.Name
		}
		if p.Kind == "role-form" {
			p.PermissionGroups = permissionGroups(permissions, p.Role)
			p.EffectiveActions = effectiveRoleActions(p.Role, CurrentUser(r))
		}
	}
	if p.Kind == "user-form" {
		roles, err := (repository.RoleRepository{DB: a.DB}).Roles(r.Context())
		if err != nil {
			return err
		}
		if p.Options == nil {
			p.Options = map[string][]Option{}
		}
		for _, role := range roles {
			p.Options["roles"] = append(p.Options["roles"], Option{Value: role.Code, Label: role.Name})
		}
	}
	p.User = CurrentUser(r)
	return nil
}
