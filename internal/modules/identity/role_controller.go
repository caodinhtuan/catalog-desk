package identity

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"

	"catalog-desk/internal/web/shared"
)

var rolePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{2,31}$`)

func (c *Controller) RoleForm(w http.ResponseWriter, r *http.Request) {
	role := model.Role{Permissions: []string{"profile"}}
	if u := shared.CurrentUser(r); u != nil && u.AuthorizationMode == "granular" {
		role.Permissions = []string{"identity.profile:read", "identity.profile:update"}
	}
	kind := "Add role"
	if code := r.PathValue("code"); code != "" {
		var err error
		role, err = (repository.RoleRepository{DB: c.DB}).Get(r.Context(), code)
		if c.ReadFailed(w, r, err) {
			return
		}
		kind = "Edit role"
	}

	c.Render(
		w,
		r,
		shared.Page{
			Title:  kind,
			Kind:   "role-form",
			Role:   role,
			ID:     role.Code,
			Action: shared.AccessAction("/roles", role.Code),
			Values: map[string]string{"slug": role.Code, "name": role.Name, "description": role.Description},
		},
		200,
	)
}

func (c *Controller) RoleSave(w http.ResponseWriter, r *http.Request) {
	code, create := shared.AccessCode(r)
	role := model.Role{
		Code:        code,
		Name:        strings.TrimSpace(r.PostForm.Get("name")),
		Description: strings.TrimSpace(r.PostForm.Get("description")),
		Permissions: r.PostForm["permissions"],
	}
	errs := map[string]string{}
	if !rolePattern.MatchString(code) {
		errs["slug"] = "Use 3–32 lowercase letters, digits, hyphens or underscores, starting with a letter."
	}
	if n := utf8.RuneCountInString(role.Name); n < 1 || n > 80 {
		errs["name"] = "Enter a role name of 1–80 characters."
	}
	if utf8.RuneCountInString(role.Description) > 300 {
		errs["description"] = "Use at most 300 characters."
	}
	if len(errs) == 0 {
		err := (RBAC{DB: c.DB}).SaveRole(r.Context(), shared.CurrentUser(r).ID, role, create)
		if c.CompleteAccessMutation(w, r, err, usersPath, "saved") {
			return
		}
		message := roleError(err)
		if errors.Is(err, ErrRoleDetails) || errors.Is(err, ErrRoleProtected) {
			errs["permissions"] = message
		} else {
			errs["name"] = message
		}
	}
	title := "Edit role"
	id := code
	if create {
		title = "Add role"
		id = ""
	}
	c.Render(
		w,
		r,
		shared.Page{
			Title:  title,
			Kind:   "role-form",
			Role:   role,
			ID:     id,
			Action: shared.AccessAction("/roles", id),
			Values: map[string]string{"slug": code, "name": role.Name, "description": role.Description},
			Errors: errs,
		},
		422,
	)
}
func roleError(err error) string {
	return shared.KnownAccessError(err, ErrRoleDetails, ErrRoleProtected, ErrRoleInUse)
}

func (c *Controller) RoleDelete(w http.ResponseWriter, r *http.Request) {
	err := (RBAC{DB: c.DB}).DeleteRole(r.Context(), shared.CurrentUser(r).ID, r.PathValue("code"))
	if c.CompleteAccessMutation(w, r, err, usersPath, "deleted") {
		return
	}
	roles, e := (repository.RoleRepository{DB: c.DB}).Roles(r.Context())
	if e != nil {
		c.Fail(w, r, e)
		return
	}
	c.Render(w, r, shared.Page{Title: "Roles & permissions", Kind: "roles", Roles: roles, Error: roleError(err)}, 409)
}
