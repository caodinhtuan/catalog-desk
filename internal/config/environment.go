package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

// LoadEnv loads the nearest .env without overriding process environment variables.
// Search stops at the module root, so tests run from package directories use the
// same configuration as commands run from the project root. A missing file is OK.
func LoadEnv() error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	for {
		filename := filepath.Join(dir, ".env")
		data, err := os.ReadFile(filename)
		if err == nil {
			return applyEnv(filename, data)
		}
		if !os.IsNotExist(err) {
			return fmt.Errorf("read %s: %w", filename, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		dir = parent
	}
}

func applyEnv(filename string, data []byte) error {
	values, err := godotenv.Parse(bytes.NewReader(data))
	if err != nil {
		// Parser errors may include a raw line containing credentials.
		return fmt.Errorf("parse %s: invalid dotenv syntax", filename)
	}
	for key, value := range values {
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("set environment variable %s: %w", key, err)
		}
	}
	return nil
}
