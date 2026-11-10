package identity

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/security"

	"catalog-desk/internal/web/shared"
)

func (c *Controller) PermissionsList(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	p := shared.Page{Title: "Permissions", Kind: "permissions", Query: query}
	shared.InitSort(&p, r, repository.PermissionSortColumns())
	permissions, err := (repository.PermissionRepository{DB: c.DB}).Permissions(r.Context(), query, p.Sorting)
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	p.Permissions = permissions
	c.Render(w, r, p, 200)
}

func (c *Controller) PermissionForm(w http.ResponseWriter, r *http.Request) {
	p := model.Permission{Group: "Workspace"}
	title := "Add permission"
	if code := r.PathValue("code"); code != "" {
		var err error
		p, err = (repository.PermissionRepository{DB: c.DB}).Get(r.Context(), code)
		if c.ReadFailed(w, r, err) {
			return
		}
		title = "Edit permission"
	}

	c.Render(
		w,
		r,
		shared.Page{
			Title:      title,
			Kind:       "permission-form",
			Permission: p,
			ID:         p.Code,
			Action:     shared.AccessAction(permissionsPath, p.Code),
			Values: map[string]string{
				"slug":        p.Code,
				"name":        p.Name,
				"description": p.Description,
				"group_name":  p.Group,
			},
		},
		200,
	)
}
func (c *Controller) PermissionSave(w http.ResponseWriter, r *http.Request) {
	code, create := shared.AccessCode(r)
	p := model.Permission{
		Code:        code,
		Name:        strings.TrimSpace(r.PostForm.Get("name")),
		Description: strings.TrimSpace(r.PostForm.Get("description")),
		Group:       strings.TrimSpace(r.PostForm.Get("group_name")),
	}
	errs := map[string]string{}
	if create && !security.ValidPolicyCode(code) {
		errs["slug"] = "Use capacity.resource:action with lowercase letters, digits or underscores, up to 64 characters."
	}
	if n := utf8.RuneCountInString(p.Name); n < 1 || n > 120 {
		errs["name"] = "Enter a permission name of 1–120 characters."
	}
	if n := utf8.RuneCountInString(p.Group); n < 1 || n > 80 {
		errs["group_name"] = "Enter a group name of 1–80 characters."
	}
	if utf8.RuneCountInString(p.Description) > 300 {
		errs["description"] = "Use at most 300 characters."
	}
	if len(errs) == 0 {
		err := (RBAC{DB: c.DB}).SavePermission(r.Context(), shared.CurrentUser(r).ID, p, create)
		if c.CompleteAccessMutation(w, r, err, permissionsPath, "saved") {
			return
		}
		field := "name"
		if create {
			field = "slug"
		}
		errs[field] = permissionError(err)
	}
	title := "Edit permission"
	id := code
	if create {
		title = "Add permission"
		id = ""
	}
	c.Render(
		w,
		r,
		shared.Page{
			Title:      title,
			Kind:       "permission-form",
			Permission: p,
			ID:         id,
			Action:     shared.AccessAction(permissionsPath, id),
			Values: map[string]string{
				"slug":        code,
				"name":        p.Name,
				"description": p.Description,
				"group_name":  p.Group,
			},
			Errors: errs,
		},
		422,
	)
}
func permissionError(err error) string {
	return shared.KnownAccessError(err, ErrPermissionDetails, ErrPermissionProtected, ErrPermissionInUse)
}

func (c *Controller) PermissionDelete(w http.ResponseWriter, r *http.Request) {
	err := (RBAC{DB: c.DB}).DeletePermission(r.Context(), shared.CurrentUser(r).ID, r.PathValue("code"))
	if c.CompleteAccessMutation(w, r, err, permissionsPath, "deleted") {
		return
	}
	permissions, e := (repository.PermissionRepository{DB: c.DB}).Permissions(r.Context(), "")
	if e != nil {
		c.Fail(w, r, e)
		return
	}
	c.Render(
		w,
		r,
		shared.Page{Title: "Permissions", Kind: "permissions", Permissions: permissions, Error: permissionError(err)},
		409,
	)
}

const permissionsPath = "/permissions"
