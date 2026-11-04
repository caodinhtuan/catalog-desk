package web_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"catalog-desk/internal/security"
	"catalog-desk/test/testutil"
)

func TestLoginAfterLogoutShowsCredentialAndRateLimitErrors(t *testing.T) {
	for _, locale := range []string{"en", "vi"} {
		t.Run(
			locale, func(t *testing.T) {
				db := testutil.Database(t)
				b := &browser{
					t:           t,
					h:           newHandler(db),
					preferences: map[string]*http.Cookie{"catalog_locale": {Name: "catalog_locale", Value: locale}},
				}
				b.request("GET", "/login?notice=signed-out", nil, 200)
				credentials := "Email or password is incorrect, or the account is unavailable."
				throttled := "Too many sign-in attempts. Please try again in 15 minutes."
				signedOut := "You have been signed out."
				if locale == "vi" {
					credentials = "Email hoặc mật khẩu không đúng, hoặc tài khoản không khả dụng."
					throttled = "Bạn đã thử đăng nhập quá nhiều lần. Vui lòng thử lại sau 15 phút."
					signedOut = "Bạn đã được đăng xuất."
				}
				// Include the stale notice on POST as well, as a native or manually retried request might.
				for range 8 {
					w := b.request(
						"POST",
						"/login?notice=signed-out",
						url.Values{"email": {"unknown@example.test"}, "password": {"BadPassword2026!"}},
						422,
					)
					if !strings.Contains(w.Body.String(), credentials) || !strings.Contains(
						w.Body.String(),
						`class="notice notice-error" role="alert"`,
					) {
						t.Fatal("credential error is not a visible alert")
					}
					if strings.Contains(w.Body.String(), signedOut) || strings.Contains(
						w.Body.String(),
						`notice-success`,
					) {
						t.Fatal("stale logout success masks the failure")
					}
				}
				w := b.request(
					"POST",
					"/login?notice=signed-out",
					url.Values{"email": {"unknown@example.test"}, "password": {"BadPassword2026!"}},
					429,
				)
				if w.Header().Get("Retry-After") != "900" || !strings.Contains(w.Body.String(), throttled) {
					t.Fatal("429 missing retry guidance")
				}
				if strings.Contains(w.Body.String(), `aria-invalid="true"`) || strings.Contains(
					w.Body.String(),
					`notice-success`,
				) {
					t.Fatal("429 was treated as invalid credentials or logout success")
				}
				if strings.Contains(w.Body.String(), "BadPassword2026!") {
					t.Fatal("response echoed password")
				}
				if b.session != nil {
					t.Fatal("failed login created a session")
				}
				// Expire the persisted throttle window without waiting; sign-in must work again.
				hash, err := security.HashPassword(testPassword)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = db.Exec(
					`INSERT INTO users(full_name,email,password_hash,role)
							VALUES('Admin','admin@example.test',$1,'admin');`,
					hash,
				); err != nil {
					t.Fatal(err)
				}
				if _, err = db.Exec(
					"UPDATE login_attempts SET window_started_at=now()-interval '16 minutes'",
				); err != nil {
					t.Fatal(err)
				}
				b.request(
					"POST",
					"/login",
					url.Values{"email": {"admin@example.test"}, "password": {testPassword}},
					303,
				)
				if b.session == nil {
					t.Fatal("login did not recover after the throttle window")
				}
			},
		)
	}
}
