package identity

import (
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"catalog-desk/internal/i18n"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/web/shared"
)

func (c *Controller) PreferencesSave(w http.ResponseWriter, r *http.Request) {
	locale, theme := strings.TrimSpace(r.PostForm.Get("locale")), strings.TrimSpace(r.PostForm.Get("theme"))
	setLocale, setTheme := r.PostForm.Has("locale"), r.PostForm.Has("theme")
	if (!setLocale && !setTheme) || (setLocale && !i18n.Supported(locale)) ||
		(setTheme && theme != "light" && theme != "dark") {
		http.Error(w, "Invalid preference", 400)
		return
	}
	if u := shared.CurrentUser(r); u != nil {
		if err := (repository.UserRepository{DB: c.DB}).SavePreferences(r.Context(), u.ID, locale, theme); err != nil {
			c.Fail(w, r, err)
			return
		}
	}
	var cookies []*http.Cookie
	if setLocale {
		cookies = append(cookies, &http.Cookie{Name: "catalog_locale", Value: locale})
	}
	if setTheme {
		cookies = append(cookies, &http.Cookie{Name: "catalog_theme", Value: theme})
	}
	for _, c := range cookies {
		c.Path = "/"
		c.HttpOnly = true
		c.Secure = shared.SecureCookie(r)
		c.SameSite = http.SameSiteStrictMode
		c.MaxAge = 365 * 86400
		http.SetCookie(w, c)
	}
	http.Redirect(w, r, preferenceReturnPath(r.PostForm.Get("return_to")), 303)
}

func preferenceReturnPath(target string) string {
	if !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") ||
		strings.ContainsRune(target, '\\') || strings.ContainsFunc(target, unicode.IsControl) {
		return "/"
	}
	destination, err := url.ParseRequestURI(target)
	if err != nil || destination.IsAbs() || destination.Host != "" ||
		strings.HasPrefix(destination.Path, "//") || strings.ContainsRune(destination.Path, '\\') ||
		strings.ContainsFunc(destination.Path, unicode.IsControl) {
		return "/"
	}
	return destination.RequestURI()
}
