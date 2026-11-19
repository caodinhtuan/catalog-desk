package shared

import (
	"net"
	"net/http"
	"strings"
)

// SecureCookie permits HTTP cookies only for direct loopback development.
func SecureCookie(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(peer).IsLoopback() {
		return true
	}
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return !strings.EqualFold(host, "localhost") && !net.ParseIP(strings.Trim(host, "[]")).IsLoopback()
}

func (a *Base) CSRFCookie(w http.ResponseWriter, r *http.Request, value string) {
	http.SetCookie(
		w,
		&http.Cookie{
			Name:     "catalog_csrf",
			Value:    value,
			Path:     "/",
			HttpOnly: true,
			Secure:   SecureCookie(r),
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
			Secure:   SecureCookie(r),
			SameSite: http.SameSiteStrictMode,
			MaxAge:   -1,
		},
	)
}
