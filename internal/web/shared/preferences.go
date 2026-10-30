package shared

import (
	"net/http"

	"catalog-desk/internal/i18n"
)

func Preferences(r *http.Request) (string, string) {
	locale, theme := "en", "light"
	if c, e := r.Cookie("catalog_locale"); e == nil && i18n.Supported(c.Value) {
		locale = c.Value
	}
	if c, e := r.Cookie("catalog_theme"); e == nil && (c.Value == "light" || c.Value == "dark") {
		theme = c.Value
	}
	if u := CurrentUser(r); u != nil {
		locale = u.Locale
		theme = u.Theme
	}
	if !i18n.Supported(locale) {
		locale = "en"
	}
	return locale, theme
}
