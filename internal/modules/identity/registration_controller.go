package identity

import (
	"errors"
	"net"
	"net/http"

	"catalog-desk/internal/model"

	"catalog-desk/internal/web/shared"

	"github.com/jackc/pgx/v5/pgconn"
)

func (c *Controller) RegisterForm(w http.ResponseWriter, r *http.Request) {
	if shared.CurrentUser(r) != nil {
		http.Redirect(w, r, "/", 303)
		return
	}
	c.Render(
		w,
		r,
		shared.Page{
			Title:  "Create your account",
			Kind:   "register",
			Values: map[string]string{},
			Errors: map[string]string{},
		},
		200,
	)
}

func (c *Controller) Register(w http.ResponseWriter, r *http.Request) {
	if shared.CurrentUser(r) != nil {
		http.Redirect(w, r, "/", 303)
		return
	}
	values := map[string]string{"full_name": r.PostForm.Get("full_name"), "email": r.PostForm.Get("email")}
	errs := identityErrors(values)
	password := r.PostForm.Get("new_password")
	if message := passwordError(password); message != "" {
		errs["new_password"] = message
	}
	if password != r.PostForm.Get("confirm_password") {
		errs["confirm_password"] = "Passwords do not match."
	}
	p := shared.Page{Title: "Create your account", Kind: "register", Values: values, Errors: errs}
	if len(errs) > 0 {
		c.Render(w, r, p, 422)
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	err := (Accounts{DB: c.DB}).Register(
		r.Context(),
		model.UserInput{Name: values["full_name"], Email: values["email"], Password: password},
		ip,
	)
	if err != nil {
		var pg *pgconn.PgError
		switch {
		case errors.Is(err, ErrThrottled):
			p.Error = "Too many registration attempts. Please try again in 15 minutes."
			w.Header().Set("Retry-After", "900")
			c.Render(w, r, p, 429)
		case errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "users_email_unique":
			p.Errors["email"] = "This email is already registered. Sign in or use another email."
			c.Render(w, r, p, 422)
		default:
			c.Fail(w, r, err)
		}
		return
	}
	shared.Redirect(w, r, "/login", "registered")
}
