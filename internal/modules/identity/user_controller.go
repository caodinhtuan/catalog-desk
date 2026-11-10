package identity

import (
	"context"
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
			Kind:          userFormKind,
			Action:        usersPath,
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
			Kind:          userFormKind,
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
	if err := c.validateSubmittedRoles(r.Context(), roles, roleErr, errs); err != nil {
		c.Fail(w, r, err)
		return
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
	selected := userFormRoleSelection(r, roles, roleErr, values["role"])
	p := shared.Page{
		Title:         "Add team member",
		Kind:          userFormKind,
		Action:        usersPath,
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
	if c.userSaveFailure(w, r, &p, err) {
		return
	}
	shared.Redirect(w, r, usersPath, "saved")
}

func selectedRoleCodes(codes []string) map[string]bool {
	selected := make(map[string]bool, len(codes))
	for _, code := range codes {
		selected[code] = true
	}
	return selected
}

func (c *Controller) userSaveFailure(w http.ResponseWriter, r *http.Request, p *shared.Page, err error) bool {
	if errors.Is(err, sql.ErrNoRows) {
		shared.RenderError(w, r, http.StatusNotFound)
		return true
	}
	if err != nil {
		if errors.Is(err, ErrLastAdmin) {
			p.Error = err.Error()
			p.Errors["role"] = err.Error()
		} else if errors.Is(err, ErrForbidden) {
			c.Render(w, r, shared.Page{Title: "Access restricted", Kind: "forbidden"}, 403)
			return true
		} else {
			p.Error = c.UserError(r, err)
			p.Errors["email"] = "Check that this email is available."
		}
		c.Render(w, r, *p, 422)
		return true
	}
	return false
}

func (c *Controller) validateUserRoleCodes(ctx context.Context, roles []string) (string, error) {
	count, err := (repository.RoleRepository{DB: c.DB}).CountCodes(ctx, roles)
	if err != nil {
		return "", err
	}
	if count != len(roles) {
		return "Choose a valid role.", nil
	}
	return "", nil
}

func userFormRoleSelection(r *http.Request, roles []string, roleErr error, legacy string) []string {
	selected := roles
	if roleErr != nil {
		selected = r.PostForm["roles"]
		if selected == nil {
			selected = []string{legacy}
		}
	}
	return selected
}

const userFormKind = "user-form"

const usersPath = "/users"

func (c *Controller) validateSubmittedRoles(ctx context.Context, roles []string, roleErr error, errs map[string]string) error {
	if roleErr != nil {
		errs["role"] = "Choose at least one valid role (up to 32)."
		return nil
	}
	message, err := c.validateUserRoleCodes(ctx, roles)
	if err != nil {
		return err
	}
	if message != "" {
		errs["role"] = message
	}
	return nil
}
