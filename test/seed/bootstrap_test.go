package seed_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"catalog-desk/internal/model"
	"catalog-desk/internal/modules/identity"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/security"
	"catalog-desk/internal/seed"
	"catalog-desk/test/testutil"
)

func bootstrapAdmin() seed.BootstrapAdmin {
	return seed.BootstrapAdmin{Name: "Tuan Administrator", Email: "Tuan.Admin@example.test", Password: "BootstrapPrivatePassword2026!"}
}

func scalar(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestBootstrapProductionRolesAndNoDemoData(t *testing.T) {
	db := testutil.Database(t)
	ctx := context.Background()
	admin := bootstrapAdmin()
	if err := seed.Bootstrap(ctx, db, admin); err != nil {
		t.Fatal(err)
	}
	assertBootstrapDatabaseIsMinimal(t, db)
	account := assertBootstrapAdminAccess(t, db, ctx, admin)
	assertBootstrapRoleMatrix(t, db, ctx, account.PasswordHash)
	assertBootstrapRegistrationAndAudit(t, db, ctx, admin, account)
}

func assertBootstrapDatabaseIsMinimal(t *testing.T, db *sql.DB) {
	t.Helper()
	if n := scalar(t, db, "SELECT count(*) FROM users"); n != 1 {
		t.Fatalf("users=%d", n)
	}
	if n := scalar(t, db, "SELECT count(*) FROM roles"); n != 7 {
		t.Fatalf("roles=%d", n)
	}
	for _, table := range []string{"categories", "products", "customers", "orders", "inventory_balances", "user_sessions"} {
		if n := scalar(t, db, "SELECT count(*) FROM "+table); n != 0 {
			t.Fatalf("unexpected %s fixtures: %d", table, n)
		}
	}
	if n := scalar(t,
		db,
		`SELECT count(*) 
				FROM permissions 
				WHERE code LIKE 'projects:%' OR code LIKE 'tasks:%' OR code LIKE 'members:%'`); n != 0 {
		t.Fatalf("unrelated permissions=%d", n)
	}
	if n := scalar(t, db, "SELECT count(*) FROM role_permissions WHERE permission_code LIKE '%*%'"); n != 0 {
		t.Fatal("unexpected wildcard grants")
	}
}

func assertBootstrapAdminAccess(t *testing.T, db *sql.DB, ctx context.Context, admin seed.BootstrapAdmin) model.Account {
	t.Helper()
	account, err := (repository.UserRepository{DB: db}).AccountByEmail(ctx, "tuan.admin@example.test")
	if err != nil || !security.CheckPassword(account.PasswordHash, admin.Password) || !account.Active {
		t.Fatalf("invalid initial administrator: %v", err)
	}
	actual, err := (repository.SessionRepository{DB: db}).Authorization(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if actual.AuthorizationMode != "granular" {
		t.Fatal("bootstrap did not select granular mode")
	}
	for _, action := range model.RegisteredActions() {
		if !actual.HasPermission(action) {
			t.Errorf("admin missing %s", action)
		}
	}
	return account
}

func assertBootstrapRoleMatrix(t *testing.T, db *sql.DB, ctx context.Context, passwordHash string) {
	t.Helper()
	matrix := []struct {
		role        string
		allow, deny []string
	}{
		{"manager", []string{
			"sales.orders:confirm",
			"inventory.stock:adjust",
			"catalog.products:update",
		},
			[]string{
				"catalog.products:delete",
				"identity.users:read",
				"identity.rbac:manage",
				"workspace.settings:update",
			},
		},
		{"viewer", []string{
			"identity.profile:read",
			"identity.profile:update",
		},
			[]string{
				"catalog.products:read",
				"sales.orders:read",
				"workspace.dashboard:read",
				"identity.users:read",
			},
		},
		{"catalog_editor", []string{
			"catalog.products:update",
			"catalog.categories:create",
			"catalog.tags:read",
		},
			[]string{
				"catalog.products:delete",
				"catalog.customers:read",
				"inventory.stock:adjust",
				"sales.orders:read",
			},
		},
		{"sales_operator", []string{
			"sales.orders:create",
			"sales.orders:confirm",
			"catalog.customer_addresses:create",
			"catalog.products:read",
			"inventory.stock:read",
		},
			[]string{
				"catalog.products:update",
				"inventory.stock:adjust",
				"catalog.customers:delete",
				"identity.users:create",
			},
		},
		{"inventory_operator", []string{
			"inventory.stock:adjust",
			"catalog.products:read",
			"catalog.warehouses:read",
		},
			[]string{
				"catalog.products:update",
				"sales.orders:create",
				"catalog.customers:read",
				"identity.roles:update",
			},
		},
		{"auditor", []string{
			"catalog.products:read",
			"catalog.customers:read",
			"sales.orders:read",
			"inventory.stock:read",
		},
			[]string{
				"sales.orders:create",
				"inventory.stock:adjust",
				"identity.users:read",
			},
		},
	}
	for _, row := range matrix {
		t.Run(row.role, func(t *testing.T) { assertBootstrapRoleGrant(t, db, ctx, passwordHash, row) })
	}
}

func assertBootstrapRoleGrant(t *testing.T, db *sql.DB, ctx context.Context, passwordHash string, row struct {
	role        string
	allow, deny []string
}) {
	t.Helper()
	id, err := (repository.UserRepository{DB: db}).
		CreateID(ctx, model.Account{Name: row.role, Email: row.role + "@example.test", PasswordHash: passwordHash, Role: row.role, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	user, err := (repository.SessionRepository{DB: db}).Authorization(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	assertPermissionSet(t, user, row.allow, true)
	assertPermissionSet(t, user, row.deny, false)
}

func assertPermissionSet(t *testing.T, user *model.User, permissions []string, expected bool) {
	t.Helper()
	for _, permission := range permissions {
		if user.HasPermission(permission) != expected {
			if expected {
				t.Errorf("missing %s", permission)
			} else {
				t.Errorf("unexpected access: %s", permission)
			}
		}
	}
}

func assertBootstrapRegistrationAndAudit(t *testing.T, db *sql.DB, ctx context.Context, admin seed.BootstrapAdmin, account model.Account) {
	t.Helper()
	// Register receives the minimal Member role, not read access to all business data.
	if err := (identity.Accounts{DB: db}).
		Register(ctx, model.UserInput{
			Name:     "New member",
			Email:    "new@example.test",
			Password: admin.Password,
		}, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	member, err := (repository.UserRepository{DB: db}).AccountByEmail(ctx, "new@example.test")
	if err != nil {
		t.Fatal(err)
	}
	u, err := (repository.SessionRepository{DB: db}).Authorization(ctx, member.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !u.HasPermission("identity.profile:update") || u.HasPermission("catalog.products:read") {
		t.Fatal("registration leaked business access")
	}
	var audit string
	if err = db.QueryRow("SELECT after_state::text FROM authorization_audit WHERE action='seed.bootstrap'").
		Scan(&audit); err != nil {
		t.Fatal(err)
	}
	if !json.Valid([]byte(audit)) || strings.Contains(audit, admin.Password) || strings.Contains(audit, "argon2") {
		t.Fatal("audit contains credentials or invalid payload")
	}
	// The existing protected-admin editor accepts the seeded exact grants.
	role, err := (repository.RoleRepository{DB: db}).Get(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if err = (identity.RBAC{DB: db}).SaveRole(testutil.SystemContext(), account.ID, role, false); err != nil {
		t.Fatalf("seeded admin cannot be edited: %v", err)
	}
}

func TestBootstrapRepeatPreservesPasswordsGrantsAndAudit(t *testing.T) {
	db := testutil.Database(t)
	ctx := context.Background()
	admin := bootstrapAdmin()
	if err := seed.Bootstrap(ctx, db, admin); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM role_permissions 
								WHERE role_code='manager' AND permission_code='sales.orders:confirm';
								 UPDATE roles SET name='Custom operations team' WHERE code='manager';
								 UPDATE users SET is_active=false WHERE email='tuan.admin@example.test'`); err != nil {
		t.Fatal(err)
	}
	// Re-running bootstrap is not an account recovery, password reset or grant sync.
	admin.Password = "AnotherPrivatePassword2026!"
	if err := seed.Bootstrap(ctx, db, admin); err != nil {
		t.Fatal(err)
	}
	a, err := (repository.UserRepository{DB: db}).AccountByEmail(ctx, "tuan.admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if a.Active || security.CheckPassword(a.PasswordHash, admin.Password) || !security.CheckPassword(a.PasswordHash, bootstrapAdmin().Password) {
		t.Fatal("replay changed account")
	}
	if n := scalar(t, db, `SELECT count(*) 
								FROM role_permissions 
								WHERE role_code='manager' AND permission_code='sales.orders:confirm'`); n != 0 {
		t.Fatal("replay restored a revoked grant")
	}
	if n := scalar(t, db, "SELECT count(*) FROM authorization_audit WHERE action='seed.bootstrap'"); n != 1 {
		t.Fatal("replay added another bootstrap audit")
	}
	admin.Email = "another@example.test"
	if err := seed.Bootstrap(ctx, db, admin); err == nil {
		t.Fatal("bootstrap created a second administrator")
	}
	t.Setenv("APP_ENV", "local")
	t.Setenv("DEMO_PASSWORD", "LocalFixturePassword2026!")
	if err := seed.Run(ctx, db); err == nil {
		t.Fatal("demo contaminated production bootstrap")
	}
	if n := scalar(t, db, "SELECT count(*) FROM users"); n != 1 {
		t.Fatal("unexpected user writes")
	}
}

func TestBootstrapRefusesExistingUsersAndChangedBindings(t *testing.T) {
	for _, setup := range []string{
		`INSERT INTO users(full_name,email,password_hash,role) VALUES('Existing user','existing@example.test','unchanged','viewer')`,
		`UPDATE resource_permissions SET permission_code='read' WHERE resource_key='catalog.products' AND action_key='read'`,
	} {
		t.Run(setup, func(t *testing.T) { assertBootstrapRefusesSetup(t, setup) })
	}
}

func assertBootstrapRefusesSetup(t *testing.T, setup string) {
	t.Helper()
	db := testutil.Database(t)
	if _, err := db.Exec(setup); err != nil {
		t.Fatal(err)
	}
	before := scalar(t, db, "SELECT count(*) FROM role_permissions")
	if err := seed.Bootstrap(context.Background(), db, bootstrapAdmin()); err == nil {
		t.Fatal("bootstrap should refuse non-fresh state")
	}
	assertBootstrapRefusalPreservesData(t, db, before)
}

func assertBootstrapRefusalPreservesData(t *testing.T, db *sql.DB, grantCount int) {
	t.Helper()
	if n := scalar(t, db, "SELECT count(*) FROM role_permissions"); n != grantCount {
		t.Fatal("failed bootstrap changed grants")
	}
	if n := scalar(t, db, "SELECT count(*) FROM roles"); n != 3 {
		t.Fatal("failed bootstrap left new roles")
	}
	if n := scalar(t, db, "SELECT count(*) FROM users WHERE email='tuan.admin@example.test'"); n != 0 {
		t.Fatal("failed bootstrap created user")
	}
}

func TestConcurrentBootstrapCreatesOneAdministrator(t *testing.T) {
	db := testutil.Database(t)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		wg.Go(func() { errs <- seed.Bootstrap(context.Background(), db, bootstrapAdmin()) })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := scalar(t, db, "SELECT count(*) FROM users"); n != 1 {
		t.Fatalf("users=%d", n)
	}
	if n := scalar(t, db, "SELECT count(*) FROM authorization_audit WHERE action='seed.bootstrap'"); n != 1 {
		t.Fatalf("audit rows=%d", n)
	}
}

func TestDemoRequiresSecretAndRefusesProduction(t *testing.T) {
	db := testutil.Database(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("DEMO_PASSWORD", "LocalFixturePassword2026!")
	if err := seed.Run(context.Background(), db); err == nil {
		t.Fatal("production demo allowed")
	}
	t.Setenv("APP_ENV", "test")
	t.Setenv("DEMO_PASSWORD", "")
	if err := seed.Run(context.Background(), db); err == nil {
		t.Fatal("demo fallback password still exists")
	}
	if n := scalar(t, db, "SELECT count(*) FROM products"); n != 0 {
		t.Fatal("failed demo left fixture data")
	}
}

func TestBootstrapRollbackAfterAccountInsertFailure(t *testing.T) {
	db := testutil.Database(t)
	if _, err := db.Exec(`ALTER TABLE users 
								ADD CONSTRAINT reject_bootstrap_fixture 
									CHECK(full_name <> 'Tuan Administrator')`); err != nil {
		t.Fatal(err)
	}
	before := scalar(t, db, "SELECT count(*) FROM role_permissions")
	if err := seed.Bootstrap(context.Background(), db, bootstrapAdmin()); err == nil {
		t.Fatal("expected account insertion failure")
	}
	if n := scalar(t, db, "SELECT count(*) FROM role_permissions"); n != before {
		t.Fatal("failed bootstrap rewrote role grants")
	}
	if n := scalar(t, db, "SELECT count(*) FROM roles"); n != 3 {
		t.Fatal("failed bootstrap left templates")
	}
	if n := scalar(t, db, "SELECT count(*) FROM permissions WHERE code='tasks:read'"); n != 1 {
		t.Fatal("failed bootstrap deleted old permissions")
	}
	if n := scalar(t, db, "SELECT count(*) FROM authorization_audit"); n != 0 {
		t.Fatal("failed bootstrap left audit")
	}
}

func TestBootstrapRequiresCurrentSchemaAndValidCredentials(t *testing.T) {
	for _, invalid := range []seed.BootstrapAdmin{
		{Name: "Admin", Email: "invalid", Password: "LongEnoughPrivatePassword!"},
		{Name: "", Email: "admin@example.test", Password: "LongEnoughPrivatePassword!"},
		{Name: "Admin", Email: "admin@example.test", Password: ""},
		{Name: "Admin", Email: "admin@example.test", Password: "too-short"},
	} {
		// Validation must happen before opening a transaction or writing anything.
		if err := seed.Bootstrap(context.Background(), nil, invalid); err == nil {
			t.Fatal("invalid bootstrap input accepted")
		}
	}
	db := testutil.Database(t)
	if _, err := db.Exec("DELETE FROM schema_migrations WHERE version='0008_business_cache_outbox.sql'"); err != nil {
		t.Fatal(err)
	}
	if err := seed.Bootstrap(context.Background(), db, bootstrapAdmin()); err == nil ||
		!strings.Contains(err.Error(), "make migrate") {
		t.Fatalf("expected migration preflight: %v", err)
	}
	if n := scalar(t, db, "SELECT count(*) FROM users"); n != 0 {
		t.Fatal("pending schema bootstrap created account")
	}
}

func TestDemoReplayPreservesDisabledAccountsAndRevokedGrants(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("DEMO_PASSWORD", "LocalFixturePassword2026!")
	db := testutil.Database(t)
	ctx := context.Background()
	if err := seed.Run(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE users 
								SET is_active=false,full_name='Edited demo identity',password_hash='preserved_hash' 
								WHERE email='manager@catalogdesk.demo';
							 	DELETE FROM role_permissions 
								WHERE role_code='manager' AND permission_code='sales.orders:confirm'`); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEMO_PASSWORD", "AChangedFixturePassword2026!")
	if err := seed.Run(ctx, db); err != nil {
		t.Fatal(err)
	}
	a, err := (repository.UserRepository{DB: db}).AccountByEmail(ctx, "manager@catalogdesk.demo")
	if err != nil {
		t.Fatal(err)
	}
	if a.Active || a.Name != "Edited demo identity" || a.PasswordHash != "preserved_hash" {
		t.Fatal("demo replay restored account defaults")
	}
	if n := scalar(t, db, `SELECT count(*) 
								FROM role_permissions 
								WHERE role_code='manager' AND permission_code='sales.orders:confirm'`); n != 0 {
		t.Fatal("demo restored revoked access")
	}
	if n := scalar(t, db, "SELECT count(*) FROM users"); n != 7 {
		t.Fatalf("demo users=%d", n)
	}
}

func TestExplicitResetRefreshesBootstrappedProductionDatabase(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("DEMO_PASSWORD", "ResetFixturePassword2026!")
	db := testutil.Database(t)
	ctx := context.Background()
	if err := seed.Bootstrap(ctx, db, bootstrapAdmin()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO roles(code,name) VALUES('custom_role','Custom role');
								 INSERT INTO categories(name) VALUES('Before reset');
								 DELETE FROM role_permissions WHERE role_code='manager' AND permission_code='sales.orders:confirm';
								 INSERT INTO user_sessions(token_hash,user_id,expires_at) 
									SELECT 'old_session',id,now()+interval '1 hour' FROM users`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := seed.ResetAndRun(ctx, db); err != nil {
			t.Fatal(err)
		}
		assertProductionResetState(t, db, ctx)
	}
}

func assertProductionResetState(t *testing.T, db *sql.DB, ctx context.Context) {
	t.Helper()
	for query, want := range map[string]int{
		"SELECT count(*) FROM roles":                                       7,
		"SELECT count(*) FROM users":                                       7,
		"SELECT count(*) FROM categories":                                  72,
		"SELECT count(*) FROM orders":                                      84,
		"SELECT count(*) FROM schema_migrations":                           8,
		"SELECT count(*) FROM authorization_audit":                         0,
		"SELECT count(*) FROM user_sessions":                               0,
		"SELECT count(*) FROM roles WHERE code='custom_role'":              0,
		"SELECT count(*) FROM users WHERE email='tuan.admin@example.test'": 0,
		"SELECT count(*) FROM role_permissions WHERE role_code='manager' AND permission_code='sales.orders:confirm'": 1,
	} {
		if n := scalar(t, db, query); n != want {
			t.Fatalf("reset: %s = %d; want %d", query, n, want)
		}
	}
	assertResetAdminState(t, db, ctx)
}

func assertResetAdminState(t *testing.T, db *sql.DB, ctx context.Context) {
	t.Helper()
	account, err := (repository.UserRepository{DB: db}).AccountByEmail(ctx, "admin@catalogdesk.demo")
	if err != nil || !security.CheckPassword(account.PasswordHash, "ResetFixturePassword2026!") {
		t.Fatalf("reset admin credentials: %v", err)
	}
	u, err := (repository.SessionRepository{DB: db}).Authorization(ctx, account.ID)
	if err != nil || u.AuthorizationMode != "granular" || !u.HasPermission("identity.rbac:manage") {
		t.Fatalf("reset admin RBAC: %v", err)
	}
}

func TestExplicitResetFailurePreservesBootstrappedProductionData(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("DEMO_PASSWORD", "too-short")
	db := testutil.Database(t)
	ctx := context.Background()
	if err := seed.Bootstrap(ctx, db, bootstrapAdmin()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO categories(name) VALUES('Production data to preserve')"); err != nil {
		t.Fatal(err)
	}
	if err := seed.ResetAndRun(ctx, db); err == nil {
		t.Fatal("invalid seed password should fail atomically")
	}
	if n := scalar(t, db, "SELECT count(*) FROM users WHERE email='tuan.admin@example.test'"); n != 1 {
		t.Fatal("failed reset removed original admin")
	}
	if n := scalar(t, db, "SELECT count(*) FROM authorization_audit WHERE action='seed.bootstrap'"); n != 1 {
		t.Fatal("failed reset removed bootstrap audit")
	}
	if n := scalar(t, db, "SELECT count(*) FROM categories WHERE name='Production data to preserve'"); n != 1 {
		t.Fatal("failed reset lost original business data")
	}
}
