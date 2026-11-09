package identity

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"

	"catalog-desk/internal/web/shared"
)

func (c *Controller) Users(w http.ResponseWriter, r *http.Request) {
	p := shared.Page{Title: "Team & access", Kind: "users", Query: strings.TrimSpace(r.URL.Query().Get("q"))}
	shared.InitSort(&p, r, repository.UserSortColumns())
	p.RoleSorting = repository.ParseSort(
		r.URL.Query().Get("role_sort"),
		r.URL.Query().Get("role_direction"),
		repository.RoleSortColumns(),
	)
	var err error
	p.Users, err = (repository.UserRepository{DB: c.DB}).Users(r.Context(), p.Query, p.Sorting)
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	if shared.CurrentUser(r).HasPermission("identity.roles:read") {
		p.Roles, err = (repository.RoleRepository{DB: c.DB}).Roles(r.Context(), p.RoleSorting)
	}
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	c.Render(w, r, p, 200)
}
func (c *Controller) UserNew(w http.ResponseWriter, r *http.Request) {
	c.Render(
		w,
		r,
		shared.Page{
			Title:         "Add team member",
			Kind:          "user-form",
			Action:        "/users",
			Values:        map[string]string{"role": "viewer", "status": "active"},
			SelectedRoles: map[string]bool{"viewer": true},
			Errors:        map[string]string{},
		},
		200,
	)
}
func (c *Controller) UserEdit(w http.ResponseWriter, r *http.Request) {
	id, err := shared.RequestID(r)
	if err != nil {
		shared.RenderError(w, r, http.StatusNotFound)
		return
	}
	values := map[string]string{}
	u, err := (repository.UserRepository{DB: c.DB}).User(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		shared.RenderError(w, r, http.StatusNotFound)
		return
	}
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	values["full_name"] = u.Name
	values["email"] = u.Email
	values["role"] = u.Role
	values["status"] = "inactive"
	if u.Active {
		values["status"] = "active"
	}
	c.Render(
		w,
		r,
		shared.Page{
			Title:         "Edit team member",
			Kind:          "user-form",
			ID:            strconv.FormatInt(id, 10),
			Action:        "/users/" + strconv.FormatInt(id, 10),
			Values:        values,
			SelectedRoles: selectedRoleCodes(u.RoleCodes),
			Errors:        map[string]string{},
		},
		200,
	)
}
func (c *Controller) UserSave(w http.ResponseWriter, r *http.Request) {
	var id int64
	var err error
	if r.PathValue("id") != "" {
		id, err = shared.RequestID(r)
		if err != nil {
			shared.RenderError(w, r, http.StatusNotFound)
			return
		}
	}
	values := map[string]string{}
	for _, key := range []string{"full_name", "email", "role", "status"} {
		values[key] = r.PostForm.Get(key)
	}
	errs := identityErrors(values)
	roles, roleErr := normalizeUserRoles(r.PostForm["roles"], values["role"])
	if roleErr != nil {
		errs["role"] = "Choose at least one valid role (up to 32)."
	} else {
		count, err := (repository.RoleRepository{DB: c.DB}).CountCodes(r.Context(), roles)
		if err != nil {
			c.Fail(w, r, err)
			return
		}
		if count != len(roles) {
			errs["role"] = "Choose a valid role."
		}
	}

	if values["status"] != "active" && values["status"] != "inactive" {
		errs["status"] = "Choose active or inactive."
	}
	password := r.PostForm.Get("password")
	if id == 0 || password != "" {
		if message := passwordError(password); message != "" {
			errs["password"] = message
		}
	}
	selected := roles
	if roleErr != nil {
		selected = r.PostForm["roles"]
		if selected == nil {
			selected = []string{values["role"]}
		}
	}
	p := shared.Page{
		Title:         "Add team member",
		Kind:          "user-form",
		Action:        "/users",
		Values:        values,
		SelectedRoles: selectedRoleCodes(selected),
		Errors:        errs,
	}
	if id > 0 {
		p.Title = "Edit team member"
		p.ID = strconv.FormatInt(id, 10)
		p.Action += "/" + p.ID
	}
	if len(errs) > 0 {
		c.Render(w, r, p, 422)
		return
	}
	err = (Accounts{DB: c.DB}).SaveUser(
		r.Context(),
		shared.CurrentUser(r).ID,
		id,
		model.UserInput{
			Name:     values["full_name"],
			Email:    values["email"],
			Roles:    roles,
			Active:   values["status"] == "active",
			Password: password,
		},
	)
	if errors.Is(err, sql.ErrNoRows) {
		shared.RenderError(w, r, http.StatusNotFound)
		return
	}
	if err != nil {
		if errors.Is(err, ErrLastAdmin) {
			p.Error = err.Error()
			p.Errors["role"] = err.Error()
		} else if errors.Is(err, ErrForbidden) {
			c.Render(w, r, shared.Page{Title: "Access restricted", Kind: "forbidden"}, 403)
			return
		} else {
			p.Error = c.UserError(r, err)
			p.Errors["email"] = "Check that this email is available."
		}
		c.Render(w, r, p, 422)
		return
	}
	shared.Redirect(w, r, "/users", "saved")
}

func selectedRoleCodes(codes []string) map[string]bool {
	selected := make(map[string]bool, len(codes))
	for _, code := range codes {
		selected[code] = true
	}
	return selected
}
