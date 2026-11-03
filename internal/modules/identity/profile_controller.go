package identity

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"catalog-desk/internal/model"

	"catalog-desk/internal/web/shared"
)

func (c *Controller) Profile(w http.ResponseWriter, r *http.Request) {
	u := shared.CurrentUser(r)
	c.Render(
		w,
		r,
		shared.Page{
			Title:  "My profile",
			Kind:   "profile",
			Values: map[string]string{"full_name": u.Name, "email": u.Email, "job_title": u.JobTitle},
			Errors: map[string]string{},
		},
		200,
	)
}
func (c *Controller) ProfileSave(w http.ResponseWriter, r *http.Request) {
	values := map[string]string{
		"full_name": r.PostForm.Get("full_name"),
		"email":     r.PostForm.Get("email"),
		"job_title": strings.TrimSpace(r.PostForm.Get("job_title")),
	}
	errs := identityErrors(values)
	if utf8.RuneCountInString(values["job_title"]) > 120 {
		errs["job_title"] = "Use at most 120 characters."
	}
	password := r.PostForm.Get("new_password")
	if password != "" {
		if message := passwordError(password); message != "" {
			errs["new_password"] = message
		}
		if password != r.PostForm.Get("confirm_password") {
			errs["confirm_password"] = "Passwords do not match."
		}
	}
	p := shared.Page{Title: "My profile", Kind: "profile", Values: values, Errors: errs}
	if len(errs) > 0 {
		c.Render(w, r, p, 422)
		return
	}
	sensitive, err := (Accounts{DB: c.DB}).UpdateProfile(
		r.Context(),
		shared.CurrentUser(r).ID,
		model.ProfileInput{
			Name:            values["full_name"],
			Email:           values["email"],
			JobTitle:        values["job_title"],
			CurrentPassword: r.PostForm.Get("current_password"),
			NewPassword:     password,
		},
	)
	if shared.ScopedFailure(w, r, err) {
		return
	}
	if err != nil {
		if errors.Is(err, ErrCredentials) {
			p.Errors["current_password"] = "Enter your current password to change your email or password."
		} else {
			p.Errors["email"] = "This email address could not be saved."
		}
		p.Error = c.UserError(r, err)
		c.Render(w, r, p, 422)
		return
	}
	if sensitive {
		c.ClearSession(w, r)
		c.CSRFCookie(w, r, shared.Token())
		shared.Redirect(w, r, "/login", "credentials-updated")
		return
	}
	shared.Redirect(w, r, "/profile", "saved")
}
