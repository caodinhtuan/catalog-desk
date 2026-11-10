package middleware

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"net/http"

	"catalog-desk/internal/security"
	"catalog-desk/internal/web/shared"
)

func (a *Controller) Protect(next http.Handler) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Referrer-Policy", "same-origin")
			w.Header().Set(
				"Content-Security-Policy",
				"default-src 'self'; style-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'",
			)
			w.Header().Set("Cache-Control", "no-store")
			csrf := a.csrfToken(w, r)
			if r.Method == http.MethodPost {
				r.Body = http.MaxBytesReader(w, r.Body, 65536)
				if err := r.ParseForm(); err != nil {
					http.Error(w, "Invalid or oversized form", 400)
					return
				}
				if subtle.ConstantTimeCompare([]byte(r.PostForm.Get("csrf")), []byte(csrf)) != 1 {
					http.Error(w, "Invalid form token. Reload the page and try again.", 403)
					return
				}
			}
			ctx, cancel := context.WithTimeout(context.WithValue(r.Context(), shared.CSRFKey{}, csrf), a.RequestTimeout)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		},
	)
}

func (a *Controller) csrfToken(w http.ResponseWriter, r *http.Request) string {
	cookie, err := r.Cookie("catalog_csrf")
	csrf := ""
	if err == nil {
		decoded, e := hex.DecodeString(cookie.Value)
		if e == nil && len(decoded) == 32 {
			csrf = cookie.Value
		}
	}
	if session, e := r.Cookie("catalog_session"); e == nil && len(session.Value) == 64 {
		csrf = security.Digest("csrf:" + session.Value)
	}
	if csrf == "" {
		csrf = shared.Token()
	}
	if cookie == nil || cookie.Value != csrf {
		a.CSRFCookie(w, r, csrf)
	}
	return csrf
}
