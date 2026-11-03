package identity

import (
	"net/http"
	"strings"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/security"
	"catalog-desk/internal/web/shared"
)

func (c *Controller) Authorization(w http.ResponseWriter, r *http.Request) {
	c.authorizationPage(w, r, "", 200)
}
func (c *Controller) authorizationPage(w http.ResponseWriter, r *http.Request, message string, status int) {
	preview, err := PreviewPolicy(r.Context(), c.DB)
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	bindings, err := (repository.ResourcePermissionRepository{DB: c.DB}).Bindings(r.Context())
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	permissions, err := (repository.PermissionRepository{DB: c.DB}).Permissions(r.Context(), "")
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	exact := permissions[:0]
	for _, p := range permissions {
		if security.ValidPolicyCode(p.Code) && !strings.Contains(p.Code, "*") {
			exact = append(exact, p)
		}
	}
	permissions = exact
	var selected *model.ResourcePermission
	resource, action := r.URL.Query().Get("resource"), r.URL.Query().Get("action")
	if r.Method == "POST" && r.PostForm.Get("resource") != "" {
		resource, action = r.PostForm.Get("resource"), r.PostForm.Get("action")
	}
	for i := range bindings {
		if bindings[i].Resource == resource && bindings[i].Action == action {
			selected = &bindings[i]
			break
		}
	}
	c.Render(
		w,
		r,
		shared.Page{
			SelectedBinding:       selected,
			Title:                 "Authorization",
			Kind:                  "authorization",
			Error:                 message,
			PolicyMode:            preview.Mode,
			PolicyBindings:        bindings,
			PolicyMissingGrants:   preview.MissingGrants,
			PolicyMissingBindings: preview.MissingBindings,
			Permissions:           permissions,
		},
		status,
	)
}
func (c *Controller) SaveBinding(w http.ResponseWriter, r *http.Request) {
	if r.PostForm.Get("confirm_binding") != "true" {
		c.authorizationPage(w, r, "Confirm the binding change and its effect on assigned roles.", 422)
		return
	}
	b := model.ResourcePermission{
		Resource:   r.PostForm.Get("resource"),
		Action:     r.PostForm.Get("action"),
		Permission: r.PostForm.Get("permission"),
	}
	err := (RBAC{DB: c.DB}).BindPermission(r.Context(), shared.CurrentUser(r).ID, b)
	if shared.ScopedFailure(w, r, err) {
		return
	}
	if err != nil {
		c.authorizationPage(w, r, c.UserError(r, err), 422)
		return
	}
	shared.Redirect(w, r, "/authorization", "saved")
}
func (c *Controller) Cutover(w http.ResponseWriter, r *http.Request) {
	if r.PostForm.Get("confirmation") != "CUTOVER" {
		c.authorizationPage(w, r, "Type CUTOVER to confirm the authorization transition.", 422)
		return
	}
	err := (RBAC{DB: c.DB}).CutoverPolicy(r.Context(), shared.CurrentUser(r).ID)
	if shared.ScopedFailure(w, r, err) {
		return
	}
	if err != nil {
		c.authorizationPage(w, r, c.UserError(r, err), 422)
		return
	}
	shared.Redirect(w, r, "/authorization", "saved")
}
