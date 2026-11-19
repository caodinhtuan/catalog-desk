package identity

import (
	"errors"
	"net"
	"net/http"
	"strings"

	"catalog-desk/internal/security"

	"catalog-desk/internal/web/shared"
)

func (c *Controller) LoginForm(w http.ResponseWriter, r *http.Request) {
	if shared.CurrentUser(r) != nil {
		http.Redirect(w, r, (shared.Page{User: shared.CurrentUser(r)}).Landing(), 303)
		return
	}
	c.Render(
		w,
		r,
		shared.Page{Title: "Welcome back", Kind: "login", Values: map[string]string{}, Errors: map[string]string{}},
		200,
	)
}
func (c *Controller) Login(w http.ResponseWriter, r *http.Request) {
	email := strings.ToLower(strings.TrimSpace(r.PostForm.Get("email")))
	password := r.PostForm.Get("password")
	errs := map[string]string{}
	if email == "" {
		errs["email"] = "Enter your email address."
	}
	if password == "" {
		errs["password"] = "Enter your password."
	}
	p := shared.Page{Title: "Welcome back", Kind: "login", Values: map[string]string{"email": email}, Errors: errs}
	if len(errs) > 0 {
		c.Render(w, r, p, 422)
		return
	}
	if len(email) > 254 || len(password) > 1024 {
		p.Error = loginErrorMessage(ErrCredentials)
		c.Render(w, r, p, 422)
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	u, err := (Identity{DB: c.DB}).Login(r.Context(), email, password, ip)
	if err != nil {
		c.loginFailure(w, r, p, err)
		return
	}
	raw, err := (Identity{DB: c.DB}).NewSession(r.Context(), u.ID, u.CredentialVersion)
	if err != nil {
		if errors.Is(err, ErrCredentials) {
			p.Error = loginErrorMessage(ErrCredentials)
			c.Render(w, r, p, 422)
			return
		}
		c.Fail(w, r, err)
		return
	}
	if old, e := r.Cookie("catalog_session"); e == nil {
		if err = (Identity{DB: c.DB}).Logout(r.Context(), old.Value); err != nil {
			c.Fail(w, r, err)
			return
		}
	}
	http.SetCookie(
		w,
		&http.Cookie{
			Name:     "catalog_session",
			Value:    raw,
			Path:     "/",
			HttpOnly: true,
			Secure:   shared.SecureCookie(r),
			SameSite: http.SameSiteStrictMode,
			MaxAge:   8 * 60 * 60,
		},
	)
	c.CSRFCookie(w, r, security.Digest("csrf:"+raw))
	http.Redirect(w, r, "/access", 303)
}
func (c *Controller) Logout(w http.ResponseWriter, r *http.Request) {
	if sessionCookie, e := r.Cookie("catalog_session"); e == nil {
		if err := (Identity{DB: c.DB}).Logout(r.Context(), sessionCookie.Value); err != nil {
			c.Fail(w, r, err)
			return
		}
	}
	c.ClearSession(w, r)
	c.CSRFCookie(w, r, shared.Token())
	shared.Redirect(w, r, "/login", "signed-out")
}

// Authentication failures concern the whole form, not syntactically invalid fields.
// Keep the message in a stable alert outside client-side validation summaries.
func loginErrorMessage(err error) string {
	if errors.Is(err, ErrThrottled) {
		return "Too many sign-in attempts. Please try again in 15 minutes."
	}
	return "Email or password is incorrect, or the account is unavailable."
}

func (c *Controller) Access(w http.ResponseWriter, r *http.Request) {
	p := shared.Page{
		User:     shared.CurrentUser(r),
		Title:    "Signed in",
		Kind:     "no-access",
		Subtitle: "Your account has no accessible pages. Contact an administrator.",
	}
	if dest := p.Landing(); dest != "/access" {
		http.Redirect(w, r, dest, 303)
		return
	}
	c.Render(w, r, p, 200)
}

func (c *Controller) loginFailure(w http.ResponseWriter, r *http.Request, p shared.Page, err error) {
	if errors.Is(err, ErrCredentials) || errors.Is(err, ErrThrottled) {
		p.Error = loginErrorMessage(err)
		code := 422
		if errors.Is(err, ErrThrottled) {
			code = 429
			w.Header().Set("Retry-After", "900")
		}
		c.Render(w, r, p, code)
	} else {
		c.Fail(w, r, err)
	}
}
