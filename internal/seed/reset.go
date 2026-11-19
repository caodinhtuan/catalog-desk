package seed

import (
	"context"
	"database/sql"
	"fmt"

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
	if _, err = tx.ExecContext(ctx, resetApplicationSQL); err != nil {
		return fmt.Errorf("reset application objects: %w", err)
	}

	if err = migrations.ApplyTx(ctx, tx); err != nil {
		return err
	}
	if err = runTx(ctx, tx, true); err != nil {
		return err
	}
	return tx.Commit()
}

// DDL identifiers cannot be bound as parameters. PostgreSQL quotes the current
// schema and the fixed application object names with format's identifier specifier.
const resetApplicationSQL = `
DO $reset$
DECLARE
    app_schema text := current_schema();
    table_name text;
    qualified_tables text[] := ARRAY[]::text[];
BEGIN
    IF app_schema IS NULL THEN
        RAISE EXCEPTION 'no application schema selected';
    END IF;
    PERFORM set_config('search_path', format('%I', app_schema), true);
    FOREACH table_name IN ARRAY ARRAY[
        'cache_invalidation_outbox', 'authorization_policy', 'resource_permissions',
        'authorization_audit', 'record_assignments', 'record_access',
        'demo_seed_orders', 'inventory_movements', 'order_items',
        'orders', 'inventory_balances', 'product_tags',
        'products', 'customer_addresses', 'customers',
        'warehouses', 'tags', 'brands',
        'categories', 'user_sessions', 'login_attempts',
        'user_roles', 'users', 'role_permissions',
        'permissions', 'roles', 'workspace_settings',
        'schema_migrations'
    ] LOOP
        qualified_tables := array_append(qualified_tables, format('%I.%I', app_schema, table_name));
    END LOOP;
    EXECUTE 'DROP TABLE IF EXISTS ' || array_to_string(qualified_tables, ',');
    EXECUTE format('DROP FUNCTION IF EXISTS %I.sync_legacy_user_role()', app_schema);
    EXECUTE format('DROP FUNCTION IF EXISTS %I.sync_record_access()', app_schema);
    EXECUTE format('DROP FUNCTION IF EXISTS %I.rbac_role_allows(TEXT,TEXT)', app_schema);
    EXECUTE format('DROP FUNCTION IF EXISTS %I.enqueue_business_cache_invalidation()', app_schema);
    EXECUTE format('DROP FUNCTION IF EXISTS %I.bump_user_authorization_version()', app_schema);
    EXECUTE format('DROP FUNCTION IF EXISTS %I.bump_user_roles_version()', app_schema);
    EXECUTE format('DROP FUNCTION IF EXISTS %I.bump_all_user_authorization_versions()', app_schema);
    EXECUTE format('DROP FUNCTION IF EXISTS %I.bump_rbac_authorization_version()', app_schema);
    EXECUTE format('DROP FUNCTION IF EXISTS %I.bump_policy_authorization_version()', app_schema);
END;
$reset$;
`
