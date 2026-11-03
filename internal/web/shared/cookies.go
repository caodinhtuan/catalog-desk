package shared

import (
	"net/http"
)

func (a *Base) CSRFCookie(w http.ResponseWriter, r *http.Request, value string) {
	http.SetCookie(
		w,
		&http.Cookie{
			Name:     "catalog_csrf",
			Value:    value,
			Path:     "/",
			HttpOnly: true,
			Secure:   r.TLS != nil,
			SameSite: http.SameSiteStrictMode,
			MaxAge:   86400,
		},
	)
}
func (a *Base) ClearSession(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(
		w,
		&http.Cookie{
			Name:     "catalog_session",
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			Secure:   r.TLS != nil,
			SameSite: http.SameSiteStrictMode,
			MaxAge:   -1,
		},
	)
}
