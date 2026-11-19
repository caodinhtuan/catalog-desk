package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRunUsesSelectedToolchainForReport(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	t.Setenv("EXPECTED_GO", filepath.Join(runtime.GOROOT(), "bin", "go"))
	if err := os.Mkdir("scripts", 0755); err != nil {
		t.Fatal(err)
	}
	writeSonarFixture(t, "scripts/sonar-report.sh", "test \"$(command -v go)\" = \"$EXPECTED_GO\"\n")
	if err := run([]string{"report"}); err != nil {
		t.Fatal(err)
	}
}

func TestRunUsesSystemPathForScanner(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("SONAR_HOST_URL", "http://localhost:9002")
	t.Setenv("SONAR_TOKEN", "test-token")
	if err := os.MkdirAll("tmp/sonar", 0755); err != nil {
		t.Fatal(err)
	}
	writeSonarFixture(t, "tmp/sonar/coverage.out", "mode: atomic\n")
	writeSonarFixture(t, "tmp/sonar/tests.json", "{}\n")
	scanner := filepath.Join(dir, "scanner")
	writeSonarFixture(t, scanner, "#!/bin/sh\ntest \"$PATH\" = /usr/bin:/bin && test \"$SONAR_TOKEN\" = test-token\n")
	if err := run([]string{"scan", scanner}); err != nil {
		t.Fatal(err)
	}
}

func writeSonarFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0700); err != nil {
		t.Fatal(err)
	}
}
