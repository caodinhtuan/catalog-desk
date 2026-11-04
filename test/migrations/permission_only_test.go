package migrations_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"catalog-desk/migrations"
	"catalog-desk/test/testutil"
)

// Reconstruct only the removed 0004 metadata in an isolated test schema. Audit is retained.
func recreateRecordScopeForUpgrade(t *testing.T, db *sql.DB) {
	t.Helper()
	body, err := os.ReadFile("../../migrations/0004_record_data_scopes.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql, _, ok := strings.Cut(string(body), "CREATE TABLE authorization_audit")
	if !ok {
		t.Fatal("missing legacy fixture boundary")
	}
	if _, err = db.Exec(sql); err != nil {
		t.Fatal(err)
	}
}
func TestPermissionOnlyUpgradeRemovesMetadataAndPreservesGrantsAndBusinessData(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	recreateRecordScopeForUpgrade(t, db)
	for _, stmt := range []string{
		`DELETE FROM schema_migrations WHERE version='0007_permission_only_authorization.sql'`,
		`INSERT INTO users(full_name,email,password_hash,role) VALUES('Kept user','keep@example.test','unused','viewer')`,
		`UPDATE role_permissions SET data_scope='assigned' WHERE role_code='viewer'`,
		`INSERT INTO record_assignments(resource_key,record_id,user_id) 
			SELECT 'catalog.products',p.id,u.id 
			FROM products p 
			    CROSS JOIN users u`,
		`INSERT INTO authorization_audit(action,resource_key,target_key,before_state,after_state) 
		VALUES('record.access.update','catalog.products','kept','null','{}')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	var beforeGrants, afterGrants, oldEpoch, newEpoch string
	if err := db.QueryRow(
		`SELECT string_agg(role_code||'/'||permission_code,',' ORDER BY role_code,permission_code) 
				FROM role_permissions`,
	).
		Scan(&beforeGrants); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT cache_epoch::text FROM authorization_policy").Scan(&oldEpoch); err != nil {
		t.Fatal(err)
	}
	if err := migrations.Apply(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if err := migrations.Apply(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(
		`SELECT string_agg(role_code||'/'||permission_code,',' ORDER BY role_code,permission_code) 
				FROM role_permissions`,
	).
		Scan(&afterGrants); err != nil {
		t.Fatal(err)
	}
	var access, assignments, scope, ownerTriggers, audits, products, users int
	if err := db.QueryRow(
		`SELECT
				 (SELECT count(*) 
				  FROM information_schema.tables 
				  WHERE table_schema=current_schema() AND table_name='record_access'),
				 (SELECT count(*) 
				  FROM information_schema.tables 
				  WHERE table_schema=current_schema() AND table_name='record_assignments'),
				 (SELECT count(*) 
				  FROM information_schema.columns 
				  WHERE table_schema=current_schema() AND table_name='role_permissions' AND column_name='data_scope'),
				 (SELECT count(*) 
				  FROM information_schema.triggers 
				  WHERE trigger_schema=current_schema() AND trigger_name LIKE '%_record_access'),
				 (SELECT count(*) 
				  FROM authorization_audit 
				  WHERE target_key='kept'),
				 (SELECT count(*) FROM products),
				 (SELECT count(*) FROM users)`,
	).Scan(&access, &assignments, &scope, &ownerTriggers, &audits, &products, &users); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT cache_epoch::text FROM authorization_policy").Scan(&newEpoch); err != nil {
		t.Fatal(err)
	}
	if access+assignments+scope+ownerTriggers != 0 || audits != 1 || products != 2 || users != 1 ||
		beforeGrants != afterGrants || oldEpoch == newEpoch {
		t.Fatal("upgrade changed retained data or left record policy metadata")
	}
	// New records no longer require per-row access entries or synchronization triggers.
	if _, err := db.Exec(
		`INSERT INTO products(category_id,sku,name,price_vnd,status) 
				VALUES($1,'AFTER-REMOVE','Still works',1,'active')`,
		f.Category,
	); err != nil {
		t.Fatal(err)
	}
}
