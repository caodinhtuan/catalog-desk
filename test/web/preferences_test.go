package web_test

import (
	"net/url"
	"strings"
	"testing"

	"catalog-desk/test/testutil"
)

func TestThemeAndLocalePersistForGuestsAndAccounts(t *testing.T) {
	db := testutil.Database(t)
	b := &browser{t: t, h: newHandler(db)}
	b.request("GET", "/login", nil, 200)
	b.request("POST", "/preferences", url.Values{"locale": {"vi"}, "theme": {"dark"}, "return_to": {"/login"}}, 303)
	w := b.request("GET", "/login", nil, 200)
	for _, text := range []string{`lang="vi"`, `data-theme="dark"`, "Chào mừng trở lại", "Đăng nhập"} {
		if !strings.Contains(w.Body.String(), text) {
			t.Fatalf("missing %s", text)
		}
	}
	w = b.request("POST", "/login", nil, 422)
	if !strings.Contains(w.Body.String(), "validation-summary") || !strings.Contains(
		w.Body.String(),
		"Vui lòng nhập địa chỉ email.",
	) {
		t.Fatal("localized server validation missing")
	}
	account := authenticatedBrowser(t, db, "viewer")
	account.request(
		"POST",
		"/preferences",
		url.Values{"locale": {"vi"}, "theme": {"dark"}, "return_to": {"/products"}},
		303,
	)
	var locale, theme string
	if err := db.QueryRow("SELECT locale,theme FROM users WHERE role='viewer'").Scan(
		&locale,
		&theme,
	); err != nil || locale != "vi" || theme != "dark" {
		t.Fatalf("preferences not saved: %s %s %v", locale, theme, err)
	}
	// A session on another browser must load the account's stored preferences.
	account.preferences = nil
	w = account.request("GET", "/products", nil, 200)
	if !strings.Contains(w.Body.String(), `data-theme="dark"`) || !strings.Contains(w.Body.String(), "Sản phẩm") {
		t.Fatal("account preferences not applied")
	}
	account.request("POST", "/preferences", url.Values{"locale": {"unsupported"}, "theme": {"dark"}}, 400)
	w = account.request(
		"POST",
		"/preferences",
		url.Values{"locale": {"en"}, "theme": {"light"}, "return_to": {"//outside.example"}},
		303,
	)
	if w.Header().Get("Location") != "/" {
		t.Fatal("unsafe preference redirect accepted")
	}
}

func TestBusinessFormsUseSharedInlineValidation(t *testing.T) {
	db := testutil.Database(t)
	testutil.Seed(t, db)
	b := authenticatedBrowser(t, db, "manager")
	for _, path := range []string{"/orders", "/inventory"} {
		w := b.request("POST", path, nil, 422)
		if !strings.Contains(w.Body.String(), `aria-invalid="true"`) || !strings.Contains(
			w.Body.String(),
			"validation-summary",
		) {
			t.Fatalf("missing validation on %s", path)
		}
	}
}

func TestPreferenceFormThemeValuesAreNormalized(t *testing.T) {
	b := &browser{t: t, h: newHandler(nil)}
	w := b.request("GET", "/login", nil, 200)
	if !strings.Contains(w.Body.String(), `value="dark"`) {
		t.Fatal("theme button must submit a plain value")
	}
	for _, text := range []string{
		`data-theme-toggle`,
		`data-theme-icon="dark"`,
		`data-theme-icon="light"`,
		`data-dark-label=`,
		`data-light-label=`,
	} {
		if !strings.Contains(w.Body.String(), text) {
			t.Fatalf("theme toggle is missing %s", text)
		}
	}
	b.request(
		"POST",
		"/preferences",
		url.Values{"locale": {" en\n"}, "theme": {"\n dark \n"}, "return_to": {"/login"}},
		303,
	)
	if b.preferences["catalog_theme"].Value != "dark" {
		t.Fatal("theme whitespace was not normalized")
	}
	b.request("POST", "/preferences", url.Values{"locale": {"en"}, "theme": {"unknown"}}, 400)
}

func TestLocaleAndThemeChangesDoNotOverwriteEachOther(t *testing.T) {
	db := testutil.Database(t)
	guest := &browser{t: t, h: newHandler(db)}
	account := authenticatedBrowser(t, db, "viewer")
	for name, b := range map[string]*browser{"guest": guest, "account": account} {
		t.Run(name, func(t *testing.T) {
			page := "/login"
			if name == "account" {
				page = "/products"
			}
			initialBody := b.request("GET", page, nil, 200).Body.String()
			for marker, forbidden := range map[string]string{"data-language-menu": `name="theme"`, "data-theme-toggle": `name="locale"`} {
				start := strings.Index(initialBody, marker)
				if start < 0 {
					t.Fatalf("missing preference control %s", marker)
				}
				fragment := strings.SplitN(initialBody[start:], "</form>", 2)[0]
				if strings.Contains(fragment, forbidden) {
					t.Fatalf("%s submits an unrelated preference", marker)
				}
			}
			for _, initial := range []string{"light", "dark"} {
				b.request("POST", "/preferences", url.Values{"locale": {"en"}, "theme": {initial}}, 303)
				next := "light"
				if initial == "light" {
					next = "dark"
				}
				// Optimistic theme changes do not re-render the language menu first.
				response := b.request("POST", "/preferences", url.Values{"theme": {next}}, 303)
				for _, cookie := range response.Result().Cookies() {
					if cookie.Name == "catalog_locale" {
						t.Fatal("theme-only save rewrote locale cookie")
					}
				}
				response = b.request("POST", "/preferences", url.Values{"locale": {"vi"}}, 303)
				for _, cookie := range response.Result().Cookies() {
					if cookie.Name == "catalog_theme" {
						t.Fatal("locale-only save rewrote theme cookie")
					}
				}
				if b.preferences["catalog_theme"].Value != next || b.preferences["catalog_locale"].Value != "vi" {
					t.Fatal("partial update changed the other preference")
				}
				page := "/login"
				if name == "account" {
					page = "/products"
				}
				body := b.request("GET", page, nil, 200).Body.String()
				if !strings.Contains(body, `lang="vi"`) || !strings.Contains(body, `data-theme="`+next+`"`) {
					t.Fatalf("locale switch reset %s theme", next)
				}
				if name == "account" {
					var locale, theme string
					if err := db.QueryRow("SELECT locale,theme FROM users WHERE role='viewer'").Scan(&locale, &theme); err != nil || locale != "vi" || theme != next {
						t.Fatalf("stored preferences: %s %s %v", locale, theme, err)
					}
				}
				for _, values := range []url.Values{{"locale": {""}}, {"theme": {""}}, {"locale": {"unsupported"}}, {"theme": {"unknown"}}, {}} {
					b.request("POST", "/preferences", values, 400)
				}
			}
		})
	}
}
