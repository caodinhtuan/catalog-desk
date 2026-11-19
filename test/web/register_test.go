package web_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"catalog-desk/internal/security"
	"catalog-desk/test/testutil"
)

func TestRegisterValidationAndViewerLogin(t *testing.T) {
	db := testutil.Database(t)
	b := browser{t: t, h: newHandler(db)}
	assertPublicRegistrationForm(t, &b)
	values := url.Values{
		"full_name":        {"  New Viewer  "},
		"email":            {"  NEW@example.test  "},
		"new_password":     {"safe-password-123"},
		"confirm_password": {"different"},
		"role":             {"admin"},
		"status":           {"inactive"},
	}
	w := b.request("POST", "/register", values, 422)
	if !strings.Contains(w.Body.String(), "Passwords do not match.") || strings.Contains(
		w.Body.String(),
		"safe-password-123",
	) {
		t.Fatal("confirmation error missing or password reflected")
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM users").Scan(&count); err != nil || count != 0 {
		t.Fatalf("invalid registration inserted user: %d %v", count, err)
	}
	values.Set("confirm_password", "safe-password-123")
	w = b.request("POST", "/register", values, 303)
	if w.Header().Get("Location") != "/login?notice=registered" {
		t.Fatal("missing success redirect")
	}
	if b.session != nil {
		t.Fatal("registration unexpectedly authenticated")
	}
	var name, email, role, hash string
	var active bool
	if err := db.QueryRow("SELECT full_name,email,role,is_active,password_hash FROM users").Scan(
		&name,
		&email,
		&role,
		&active,
		&hash,
	); err != nil {
		t.Fatal(err)
	}
	if name != "New Viewer" || email != "new@example.test" || role != "viewer" || !active || !security.CheckPassword(
		hash,
		"safe-password-123",
	) {
		t.Fatalf("invalid registration account: %s %s %s %v", name, email, role, active)
	}
	w = b.request("GET", "/login?notice=registered", nil, 200)
	if !strings.Contains(w.Body.String(), "Your account is ready. Sign in to continue.") {
		t.Fatal("success notice missing")
	}
	w = b.request("POST", "/register", values, 422)
	if !strings.Contains(w.Body.String(), "This email is already registered.") {
		t.Fatal("duplicate email error missing")
	}
	b.request("POST", "/login", url.Values{"email": {"new@example.test"}, "password": {"safe-password-123"}}, 303)
	b.request("GET", "/", nil, 200)
	b.request("GET", "/users", nil, 403)
	b.request("GET", "/register", nil, 303)
	b.request("POST", "/register", values, 303)
}

func assertPublicRegistrationForm(t *testing.T, b *browser) {
	t.Helper()
	w := b.request("GET", "/register", nil, 200)
	for _, text := range []string{
		`action="/register"`,
		`name="full_name"`,
		`name="new_password"`,
		`name="confirm_password"`,
		"Viewer access",
		`href="/login"`,
	} {
		if !strings.Contains(w.Body.String(), text) {
			t.Fatalf("register missing %s", text)
		}
	}
	// Public registration still requires CSRF.
	r := httptest.NewRequest("POST", "/register", strings.NewReader("email=bad"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	b.h.ServeHTTP(rec, r)
	if rec.Code != 403 {
		t.Fatalf("register without csrf=%d", rec.Code)
	}
}

func TestAuthCookiesAreSecureOnLoopback(t *testing.T) {
	handler := newHandler(testutil.Database(t))
	b := browser{t: t, h: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = "127.0.0.1:8080"
		r.RemoteAddr = "127.0.0.1:12345"
		handler.ServeHTTP(w, r)
	})}
	b.request("GET", "/register", nil, 200)
	if b.cookie == nil || !b.cookie.Secure {
		t.Fatal("expected a Secure CSRF cookie on loopback")
	}
	const email = "cookie-test@example.test"
	b.request("POST", "/register", url.Values{
		"full_name": {"Cookie Test"}, "email": {email},
		"new_password": {testPassword}, "confirm_password": {testPassword},
	}, 303)
	b.request("POST", "/login", url.Values{"email": {email}, "password": {testPassword}}, 303)
	if b.session == nil || !b.session.Secure || !b.cookie.Secure {
		t.Fatal("expected Secure session and CSRF cookies after login")
	}
	w := b.request("POST", "/logout", nil, 303)
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == "catalog_session" && cookie.Secure && cookie.MaxAge < 0 {
			return
		}
	}
	t.Fatal("expected a Secure session deletion cookie after logout")
}

func TestRegisterInvalidFieldsAndThrottle(t *testing.T) {
	db := testutil.Database(t)
	b := browser{t: t, h: newHandler(db)}
	b.request("GET", "/register", nil, 200)
	for _, values := range []url.Values{
		{},
		{
			"full_name":        {"Someone"},
			"email":            {"bad-email"},
			"new_password":     {"short"},
			"confirm_password": {"short"},
		},
		{
			"full_name":        {strings.Repeat("a", 121)},
			"email":            {"valid@example.test"},
			"new_password":     {strings.Repeat("x", 1025)},
			"confirm_password": {strings.Repeat("x", 1025)},
		},
	} {
		b.request("POST", "/register", values, 422)
	}
	// Pre-fill the persistent throttle without spending time hashing passwords.
	if _, err := db.Exec(
		"INSERT INTO login_attempts(key_hash,attempts) VALUES($1,5)",
		security.Digest("register-ip:192.0.2.1"),
	); err != nil {
		t.Fatal(err)
	}
	values := url.Values{
		"full_name":        {"Someone"},
		"email":            {"valid@example.test"},
		"new_password":     {"safe-password-123"},
		"confirm_password": {"safe-password-123"},
	}
	w := b.request("POST", "/register", values, 429)
	if w.Header().Get("Retry-After") != "900" || !strings.Contains(w.Body.String(), "Too many registration attempts.") {
		t.Fatal("registration throttle feedback missing")
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM users").Scan(&count); err != nil || count != 0 {
		t.Fatalf("invalid/throttled registration created user: %d %v", count, err)
	}
}
