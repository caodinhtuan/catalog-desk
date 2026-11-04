package i18n_test

import (
	"os"
	"path/filepath"
	"testing"

	"catalog-desk/internal/i18n"
)

func TestExternalLocalePacksAreDiscoveredWithoutCodeChanges(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(dir, "ja.json"),
		[]byte(`{"name":"日本語","direction":"ltr","messages":{"Products":"商品","Use at most {max} characters.":"{max}文字以内で入力してください。"}}`),
		0600,
	); err != nil {
		t.Fatal(err)
	}
	if err := i18n.LoadDirectory(dir); err != nil {
		t.Fatal(err)
	}
	if !i18n.Supported("ja") || i18n.Language("ja").Name != "日本語" || i18n.Translate("ja", "Products") != "商品" {
		t.Fatal("Japanese pack was not discovered")
	}
	if i18n.Translate("ja", "Use at most 120 characters.") != "120文字以内で入力してください。" {
		t.Fatal("dynamic translation template not applied")
	}
	if i18n.Translate("ja", "Unknown key") != "Unknown key" {
		t.Fatal("missing key did not fall back")
	}
	if !i18n.Supported("vi") || !i18n.Supported("en") {
		t.Fatal("external packs removed embedded defaults")
	}
	for _, test := range []struct{ name, content string }{
		{"bad_code.json", `{"name":"Bad"}`},
		{"ja.json", `{"name":"日本語","direction":"invalid"}`},
		{"ru.json", `{invalid`},
	} {
		invalidDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(invalidDir, test.name), []byte(test.content), 0600); err != nil {
			t.Fatal(err)
		}
		if err := i18n.LoadDirectory(invalidDir); err == nil {
			t.Fatalf("accepted invalid locale %s", test.name)
		}
	}
}
