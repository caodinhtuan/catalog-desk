// Command sonar loads project dotenv settings before running QA tools.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"catalog-desk/internal/config"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		_, err := fmt.Fprintln(os.Stderr, err)
		if err != nil {
			return
		}
		os.Exit(1)
	}
}

func run(args []string) error {
	if err := config.LoadEnv(); err != nil {
		return err
	}
	if len(args) == 0 {
		return fmt.Errorf("usage: sonar report | scan [absolute-scanner-path]")
	}
	var command *exec.Cmd
	switch args[0] {
	case "report":
		command = exec.Command("/bin/bash", "scripts/sonar-report.sh")
	case "scan":
		if err := validateScan(); err != nil {
			return err
		}
		if len(args) != 2 || !filepath.IsAbs(args[1]) {
			return fmt.Errorf("provide an absolute SonarScanner executable path")
		}
		scanner := args[1]
		// Credentials are inherited through the environment, never CLI arguments.
		command = exec.Command(scanner)
	default:
		return fmt.Errorf("unknown sonar operation: use report or scan")
	}
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("sonar %s failed: %w", args[0], err)
	}
	return nil
}

func validateScan() error {
	for _, key := range []string{"SONAR_HOST_URL", "SONAR_TOKEN"} {
		if os.Getenv(key) == "" {
			return fmt.Errorf("set %s in .env or the process environment", key)
		}
	}
	for _, path := range []string{"tmp/sonar/coverage.out", "tmp/sonar/tests.json"} {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("missing report %s: run make sonar-report first", path)
		}
	}
	return nil
}
