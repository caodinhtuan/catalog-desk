package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"catalog-desk/internal/config"
)

func unset(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "")
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
}
func project(t *testing.T, dotenv string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module config-fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if dotenv != "" {
		if err := os.WriteFile(filepath.Join(root, ".env"), []byte(dotenv), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	return root
}
func TestDotEnvLiteralPasswordAndPackageDirectory(t *testing.T) {
	root := project(
		t,
		`DEMO_PASSWORD='P@ssWord@!@#$'
				DATABASE_URL='postgresql://example/test'
				TEST_DATABASE_URL='postgresql://example/integration'
				HTTP_ADDR=127.0.0.1:8088`,
	)
	for _, key := range []string{"DEMO_PASSWORD", "DATABASE_URL", "TEST_DATABASE_URL", "HTTP_ADDR"} {
		unset(t, key)
	}
	nested := filepath.Join(root, "test", "web")
	if err := os.MkdirAll(nested, 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(nested)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("DEMO_PASSWORD"); got != "P@ssWord@!@#$" || len(got) != 13 {
		t.Fatal("literal password changed during dotenv load")
	}
	if cfg.Database.URL != "postgresql://example/test" || cfg.HTTP.Addr != "127.0.0.1:8088" ||
		os.Getenv("TEST_DATABASE_URL") != "postgresql://example/integration" {
		t.Fatal("package directory did not load root configuration")
	}
}
func TestDotEnvPreservesProcessOverridesIncludingEmpty(t *testing.T) {
	project(
		t, `DATABASE_URL=from-file
						HTTP_ADDR=127.0.0.1:8088
						DEMO_PASSWORD='from-file-password'`,
	)
	t.Setenv("DATABASE_URL", "from-process")
	t.Setenv("HTTP_ADDR", "127.0.0.1:9090")
	t.Setenv("DEMO_PASSWORD", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.URL != "from-process" || cfg.HTTP.Addr != "127.0.0.1:9090" || os.Getenv("DEMO_PASSWORD") != "" {
		t.Fatal("dotenv replaced an explicit process variable")
	}
}
func TestMissingDotEnvUsesProcessAndStopsAtModuleRoot(t *testing.T) {
	root := project(t, "")
	t.Setenv("DATABASE_URL", "process-only")
	unset(t, "HTTP_ADDR")
	nested := filepath.Join(root, "internal")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(nested)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.URL != "process-only" || cfg.HTTP.Addr != "127.0.0.1:8080" {
		t.Fatal("missing dotenv changed environment/defaults")
	}
}
func TestInvalidDotEnvDoesNotLeakValuesOrApplyPartialConfig(t *testing.T) {
	project(
		t, `CONFIG_TEST_FIRST=value
					DEMO_PASSWORD='never-print-this-secret`,
	)
	unset(t, "CONFIG_TEST_FIRST")
	err := config.LoadEnv()
	if err == nil || !strings.Contains(err.Error(), "invalid dotenv syntax") || strings.Contains(
		err.Error(),
		"never-print-this-secret",
	) {
		t.Fatal("expected a sanitized dotenv syntax error")
	}
	if _, exists := os.LookupEnv("CONFIG_TEST_FIRST"); exists {
		t.Fatal("malformed dotenv partially changed environment")
	}
}
