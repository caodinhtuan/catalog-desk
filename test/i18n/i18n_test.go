package i18n_test

import (
	"testing"

	"catalog-desk/internal/i18n"
)

func TestTranslationAndReadableFallback(t *testing.T) {
	for _, test := range []struct{ locale, key, want string }{
		{"vi", " Products ", "Sản phẩm"},
		{"vi", "Use at most 120 characters.", "Dùng tối đa 120 ký tự."},
		{"en", "Password &amp; security", "Password & security"},
		{"vi", "unknown label", "unknown label"},
	} {
		if got := i18n.Translate(test.locale, test.key); got != test.want {
			t.Fatalf("%s %q: got %q want %q", test.locale, test.key, got, test.want)
		}
	}
}
