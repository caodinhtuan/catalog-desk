package middleware

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
)

// BasicAuth protects machine endpoints independently of browser sessions.
// Missing server credentials disable access rather than exposing the endpoint.
func BasicAuth(username, password string, next http.Handler) http.Handler {
	expectedUser := sha256.Sum256([]byte(username))
	expectedPassword := sha256.Sum256([]byte(password))
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if username == "" || password == "" {
				http.Error(w, "Metrics authentication is not configured", http.StatusServiceUnavailable)
				return
			}
			user, pass, ok := r.BasicAuth()
			userHash := sha256.Sum256([]byte(user))
			passHash := sha256.Sum256([]byte(pass))
			userMatch := subtle.ConstantTimeCompare(userHash[:], expectedUser[:])
			passMatch := subtle.ConstantTimeCompare(passHash[:], expectedPassword[:])
			if !ok || userMatch&passMatch != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="metrics", charset="UTF-8"`)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		},
	)
}
