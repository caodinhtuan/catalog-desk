package migrations_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/migrations"
	"catalog-desk/test/testutil"
)

func TestFreshBaselineAndRepeat(t *testing.T) {
	db := testutil.Database(t)
	var version string
	var versions, roles, permissions, grants int
	if err := db.QueryRow("SELECT count(*),min(version) FROM schema_migrations").
		Scan(&versions, &version); err != nil {
		t.Fatal(err)
	}
	if versions != 8 || version != "0001_initial_schema.sql" {
		t.Fatalf("unexpected initial history: %d %s", versions, version)
	}
	if err := db.QueryRow(
		`SELECT (SELECT count(*) FROM roles),
					   (SELECT count(*) FROM permissions),
					   (SELECT count(*) FROM role_permissions)`,
	).
		Scan(&roles, &permissions, &grants); err != nil {
		t.Fatal(err)
	}
	if roles != 3 || permissions != 78 || grants != 29 {
		t.Fatalf("incomplete RBAC baseline: roles=%d permissions=%d grants=%d", roles, permissions, grants)
	}
	if err := migrations.Apply(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		`INSERT INTO users(full_name,email,password_hash,role,locale,theme) 
				VALUES('Tester','test@example.test','unused','viewer','ja','dark')`,
	); err != nil {
		t.Fatalf("extensible preferences not included: %v", err)
	}
}
func TestUnavailableHistoryIsRejectedWithoutModifyingData(t *testing.T) {
	for _, versions := range [][]string{
		{"0001_catalog_schema.sql"},
		{"0001_initial_schema.sql", "0002_unavailable.sql"},
	} {
		t.Run(strings.Join(versions, ","), func(t *testing.T) { assertUnavailableHistoryRejected(t, versions) })
	}
}

func assertUnavailableHistoryRejected(t *testing.T, versions []string) {
	t.Helper()
	db := testutil.Database(t)
	insertMigrationFixture(t, db, versions)
	err := migrations.Apply(context.Background(), db)
	if err == nil || !strings.Contains(err.Error(), "unavailable version") {
		t.Fatalf("unavailable history was accepted: %v", err)
	}
	assertFailedMigrationPreservedData(t, db, len(versions))
}

func insertMigrationFixture(t *testing.T, db *sql.DB, versions []string) {
	t.Helper()
	if _, err := db.Exec("INSERT INTO categories(name) VALUES('Keep this record')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM schema_migrations"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO schema_migrations(version) SELECT unnest($1::text[])", versions); err != nil {
		t.Fatal(err)
	}
}

func assertFailedMigrationPreservedData(t *testing.T, db *sql.DB, expectedHistory int) {
	t.Helper()
	var history, records int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM schema_migrations), 
									(SELECT count(*) 
										FROM categories 
										WHERE name='Keep this record')`).Scan(&history, &records); err != nil {
		t.Fatal(err)
	}
	if history != expectedHistory || records != 1 {
		t.Fatalf("failed migration changed history/data: %d %d", history, records)
	}
}

func TestResourceCatalogUpgradePreservesGrantsAndLabels(t *testing.T) {
	db := testutil.Database(t)
	// Recreate the pre-0002 catalog, retaining a custom code the admin already created.
	if _, err := db.Exec("DELETE FROM resource_permissions"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE 
								FROM permissions 
								WHERE code LIKE 'catalog.%' OR code LIKE 'sales.%' OR code LIKE 'inventory.%' 
									OR code LIKE 'workspace.%'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM schema_migrations WHERE version='0002_resource_permissions.sql'"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO permissions(code,name,group_name) 
								VALUES('catalog.products:read','Custom product access','Custom group')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO role_permissions(role_code,permission_code) 
								VALUES('viewer','catalog.products:read')`); err != nil {
		t.Fatal(err)
	}
	var before int
	if err := db.QueryRow("SELECT count(*) FROM role_permissions").Scan(&before); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := migrations.Apply(context.Background(), db); err != nil {
			t.Fatal(err)
		}
	}
	var after, versions, permissions int
	var name, group string
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM role_permissions),
								(SELECT count(*) FROM schema_migrations),
								(SELECT count(*) FROM permissions)`).
		Scan(&after, &versions, &permissions); err != nil {
		t.Fatal(err)
	}
	if after != before || versions != 8 || permissions != 78 {
		t.Fatalf(
			"upgrade changed grants or duplicated data: %d/%d versions=%d catalog=%d",
			before,
			after,
			versions,
			permissions,
		)
	}
	if err := db.QueryRow("SELECT name,group_name FROM permissions WHERE code='catalog.products:read'").Scan(
		&name,
		&group,
	); err != nil {
		t.Fatal(err)
	}
	if name != "Custom product access" || group != "Custom group" {
		t.Fatal("upgrade overwrote admin metadata")
	}
}

func TestUserRolesUpgradeBackfillsExistingUsers(t *testing.T) {
	db := testutil.Database(t)
	// Simulate a database stopped at 0002, before the assignment table existed.
	for _, statement := range []string{
		"DROP TRIGGER users_sync_legacy_role ON users",
		"DROP FUNCTION sync_legacy_user_role()",
		"DROP TABLE user_roles",
		"DELETE FROM schema_migrations WHERE version='0003_user_roles.sql'",
		`INSERT INTO users(full_name,email,password_hash,role) 
			VALUES('Existing viewer','legacy-viewer@example.test','unused','viewer'),
				('Existing manager','legacy-manager@example.test','unused','manager')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := migrations.Apply(context.Background(), db); err != nil {
			t.Fatal(err)
		}
	}
	var users, assignments, missing, versions int
	if err := db.QueryRow(
		`SELECT (SELECT count(*) FROM users),(SELECT count(*) FROM user_roles),
 				(SELECT count(*) 
					FROM users u 
					WHERE NOT EXISTS(
									SELECT 1 
									FROM user_roles ur 
									WHERE ur.user_id=u.id AND ur.role_code=u.role)
								),
					(SELECT count(*) FROM schema_migrations)`,
	).Scan(&users, &assignments, &missing, &versions); err != nil {
		t.Fatal(err)
	}
	if users != 2 || assignments != 2 || missing != 0 || versions != 8 {
		t.Fatalf("backfill users=%d assignments=%d missing=%d versions=%d", users, assignments, missing, versions)
	}
}

func TestGranularExpandPreservesGrantsAndMatchesExecutableRegistry(t *testing.T) {
	db := testutil.Database(t)
	prepareGranularUpgradeFixture(t, db)
	grants, users := countGranularUpgradeFixture(t, db)
	assertGranularUpgradePreserved(t, db, grants, users)
}

func prepareGranularUpgradeFixture(t *testing.T, db *sql.DB) {
	t.Helper()
	// Remove the later cache layer before reconstructing the actual pre-0005 schema.
	for _, name := range []string{
		"bump_user_authorization_version",
		"bump_user_roles_version",
		"bump_all_user_authorization_versions",
		"bump_rbac_authorization_version",
		"bump_policy_authorization_version",
	} {
		if _, err := db.Exec("DROP FUNCTION " + name + "() CASCADE"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`ALTER TABLE users DROP COLUMN authorization_version, DROP COLUMN authorization_epoch;
								DELETE FROM schema_migrations WHERE version='0006_authorization_cache_versions.sql'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM schema_migrations WHERE version='0007_permission_only_authorization.sql'"); err != nil {
		t.Fatal(err)
	}
	recreateRecordScopeForUpgrade(t, db)
	// Recreate 0004 in an isolated schema to check a populated upgrade.
	for _, stmt := range []string{
		"DROP FUNCTION rbac_role_allows(TEXT,TEXT)",
		"DROP TABLE resource_permissions,authorization_policy",
		"DELETE FROM schema_migrations WHERE version='0005_granular_authorization.sql'",
		`INSERT INTO users(full_name,email,password_hash,role) 
			VALUES('Existing viewer','granular-upgrade@example.test','unused','viewer')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
}

func countGranularUpgradeFixture(t *testing.T, db *sql.DB) (int, int) {
	t.Helper()
	var grants, users int
	if err := db.QueryRow("SELECT (SELECT count(*) FROM role_permissions),(SELECT count(*) FROM users)").Scan(
		&grants,
		&users,
	); err != nil {
		t.Fatal(err)
	}
	return grants, users
}

func assertGranularUpgradePreserved(t *testing.T, db *sql.DB, grants, users int) {
	t.Helper()
	if err := migrations.Apply(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	bindings, err := (repository.ResourcePermissionRepository{DB: db}).Bindings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var mode string
	var gotGrants, gotUsers int
	if err := db.QueryRow(`SELECT mode,(SELECT count(*) FROM role_permissions),(SELECT count(*) FROM users) 
									FROM authorization_policy`).
		Scan(&mode, &gotGrants, &gotUsers); err != nil {
		t.Fatal(err)
	}
	if mode != "compatibility" || grants != gotGrants || users != gotUsers || len(bindings) != len(model.RegisteredActions()) {
		t.Fatal("expand changed grants/users or incomplete registry", mode, len(bindings))
	}
	for _, b := range bindings {
		if !model.RegisteredAction(b.Intent()) {
			t.Fatalf("unknown binding %s", b.Intent())
		}
	}
}

func TestAuthorizationVersionsCoverDatabaseWritePaths(t *testing.T) {
	db := testutil.Database(t)
	var id int64
	if err := db.QueryRow(`INSERT INTO users(full_name,email,password_hash,role) 
								VALUES('Version test','versions@example.test','unused','viewer') 
								RETURNING id`).
		Scan(&id); err != nil {
		t.Fatal(err)
	}
	assertGlobalAuthorizationVersionsIncrement(t, db)
	assertUserAuthorizationVersionsIncrement(t, db, id)
	assertAuthorizationVersionRollback(t, db, id)
}

func readGlobalAuthorizationVersion(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	var version int64
	if err := db.QueryRow("SELECT version FROM authorization_policy").Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func readUserAuthorizationVersion(t *testing.T, db *sql.DB, id int64) int64 {
	t.Helper()
	var version int64
	if err := db.QueryRow("SELECT authorization_version FROM users WHERE id=$1", id).Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func assertGlobalAuthorizationVersionsIncrement(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, stmt := range []string{
		"UPDATE roles SET name=name WHERE code='viewer'",
		"UPDATE permissions SET name=name WHERE code='read'",
		"UPDATE role_permissions SET permission_code=permission_code WHERE role_code='viewer' AND permission_code='read'",
		"UPDATE resource_permissions SET permission_code=permission_code WHERE resource_key='catalog.products' AND action_key='read'",
		"UPDATE authorization_policy SET mode='granular'",
		"TRUNCATE role_permissions",
	} {
		before := readGlobalAuthorizationVersion(t, db)
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
		if readGlobalAuthorizationVersion(t, db) <= before {
			t.Fatalf("global version not bumped: %s", stmt)
		}
	}
}

func assertUserAuthorizationVersionsIncrement(t *testing.T, db *sql.DB, id int64) {
	t.Helper()
	for _, stmt := range []string{
		"UPDATE users SET is_active=false WHERE id=$1",
		"UPDATE users SET password_hash='changed' WHERE id=$1",
		"INSERT INTO user_roles(user_id,role_code) VALUES($1,'manager')",
		"DELETE FROM user_roles WHERE user_id=$1 AND role_code='manager'",
	} {
		before := readUserAuthorizationVersion(t, db, id)
		if _, err := db.Exec(stmt, id); err != nil {
			t.Fatal(err)
		}
		if readUserAuthorizationVersion(t, db, id) <= before {
			t.Fatalf("user version not bumped: %s", stmt)
		}
	}
	before := readUserAuthorizationVersion(t, db, id)
	if _, err := db.Exec("TRUNCATE user_roles"); err != nil {
		t.Fatal(err)
	}
	if readUserAuthorizationVersion(t, db, id) <= before {
		t.Fatal("user roles truncate missed invalidation")
	}
}

func assertAuthorizationVersionRollback(t *testing.T, db *sql.DB, id int64) {
	t.Helper()
	beforeGlobal := readGlobalAuthorizationVersion(t, db)
	beforeUser := readUserAuthorizationVersion(t, db, id)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(`UPDATE roles SET name='Rolled back' WHERE code='viewer'; 
								UPDATE users SET is_active=true`); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if readGlobalAuthorizationVersion(t, db) != beforeGlobal || readUserAuthorizationVersion(t, db, id) != beforeUser {
		t.Fatal("version escaped rollback")
	}
}
