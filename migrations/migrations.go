// Package migrations embeds and applies the project's versioned PostgreSQL schema.
package migrations

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"strings"
)

//go:embed *.sql
var files embed.FS

func Apply(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	if err = ApplyTx(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// ApplyTx applies migrations on a caller-owned transaction without committing it.
func ApplyTx(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(723951103)`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(
		ctx,
		`CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`,
	); err != nil {
		return err
	}
	entries, err := files.ReadDir(".")
	if err != nil {
		return err
	}
	applied, err := appliedVersions(ctx, tx)
	if err != nil {
		return err
	}
	for version := range applied {
		if _, err := files.ReadFile(version); err != nil {
			return fmt.Errorf(
				"migration history contains unavailable version %q; use a fresh database or restore the matching migration files",
				version,
			)
		}
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		if applied[entry.Name()] {
			continue
		}
		if err := applyMigration(ctx, tx, entry.Name()); err != nil {
			return err
		}
	}
	return nil
}

// appliedVersions reads tracking once instead of querying for each SQL file.
func appliedVersions(ctx context.Context, tx *sql.Tx) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return nil, err
	}
	// Iteration errors are returned by Rows.Err; deferred cleanup is best effort.
	defer func() { _ = rows.Close() }()
	applied := make(map[string]bool)
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		applied[version] = true
	}
	return applied, rows.Err()
}

// RequireCurrentTx verifies schema history without applying SQL. Bootstrap and
// demo seed must not initialize access on a partially migrated database.
func RequireCurrentTx(ctx context.Context, tx *sql.Tx) error {
	applied, err := appliedVersions(ctx, tx)
	if err != nil {
		return fmt.Errorf("read migration history; run make migrate before seeding: %w", err)
	}
	entries, err := files.ReadDir(".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") && !applied[entry.Name()] {
			return fmt.Errorf("pending migration %s; run make migrate before seeding", entry.Name())
		}
	}
	for version := range applied {
		if _, err = files.ReadFile(version); err != nil {
			return fmt.Errorf("unavailable migration %q; use the matching binary before seeding", version)
		}
	}
	return nil
}

func applyMigration(ctx context.Context, tx *sql.Tx, version string) error {
	body, err := files.ReadFile(version)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, string(body)); err != nil {
		return fmt.Errorf("migration %s: %w", version, err)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO schema_migrations(version) VALUES($1)`, version); err != nil {
		return err
	}
	return nil
}
