package seed

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"catalog-desk/migrations"
)

// ResetAndRun recreates the application's known tables in the current schema.
// Reset, migration and seeding commit atomically. Unrelated tables are not dropped;
// external dependencies cause an error instead of being removed through CASCADE.
// This explicit reset is allowed for every APP_ENV and for bootstrapped databases.
func ResetAndRun(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	// Match the migration/seed locks so concurrent commands cannot interleave writes.
	for _, key := range []int64{723951103, 723951104} {
		if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", key); err != nil {
			return err
		}
	}
	var schema string
	if err = tx.QueryRowContext(ctx, "SELECT current_schema()").Scan(&schema); err != nil {
		return err
	}
	quote := func(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
	// Pin unqualified migration/seed queries to this schema; do not fall through
	// to another schema in search_path after dropping the tracking table.
	if _, err = tx.ExecContext(ctx, "SELECT set_config('search_path',$1,true)", quote(schema)); err != nil {
		return err
	}

	if err = dropApplicationObjects(ctx, tx, schema, quote); err != nil {
		return err
	}

	if err = migrations.ApplyTx(ctx, tx); err != nil {
		return err
	}
	if err = runTx(ctx, tx, true); err != nil {
		return err
	}
	return tx.Commit()
}

func dropApplicationObjects(ctx context.Context, tx *sql.Tx, schema string, quote func(string) string) error {
	var err error
	tables := []string{
		"cache_invalidation_outbox",
		"authorization_policy",
		"resource_permissions",
		"authorization_audit",
		"record_assignments",
		"record_access",
		"demo_seed_orders",
		"inventory_movements",
		"order_items",
		"orders",
		"inventory_balances",
		"product_tags",
		"products",
		"customer_addresses",
		"customers",
		"warehouses",
		"tags",
		"brands",
		"categories",
		"user_sessions",
		"login_attempts",
		"user_roles",
		"users",
		"role_permissions",
		"permissions",
		"roles",
		"workspace_settings",
		"schema_migrations",
	}
	qualified := make([]string, len(tables))
	for i, table := range tables {
		qualified[i] = quote(schema) + "." + quote(table)
	}
	if _, err = tx.ExecContext(ctx, "DROP TABLE IF EXISTS "+strings.Join(qualified, ",")); err != nil {
		return fmt.Errorf("reset application tables: %w", err)
	}
	// Dropping users removes it's trigger, but the app-owned trigger function remains.
	// Keep RESTRICT semantics so unrelated dependencies still prevent a reset.
	if _, err = tx.ExecContext(ctx, dropFunctionSQL+quote(schema)+".sync_legacy_user_role()"); err != nil {
		return fmt.Errorf("reset application trigger function: %w", err)
	}
	if _, err = tx.ExecContext(ctx, dropFunctionSQL+quote(schema)+".sync_record_access()"); err != nil {
		return fmt.Errorf("reset record access function: %w", err)
	}
	if _, err = tx.ExecContext(
		ctx,
		dropFunctionSQL+quote(schema)+".rbac_role_allows(TEXT,TEXT)",
	); err != nil {
		return err
	}
	for _, name := range []string{
		"enqueue_business_cache_invalidation",
		"bump_user_authorization_version",
		"bump_user_roles_version",
		"bump_all_user_authorization_versions",
		"bump_rbac_authorization_version",
		"bump_policy_authorization_version",
	} {
		if _, err = tx.ExecContext(ctx, dropFunctionSQL+quote(schema)+"."+name+"()"); err != nil {
			return err
		}
	}
	return nil
}

const dropFunctionSQL = "DROP FUNCTION IF EXISTS "
