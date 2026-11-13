package service_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sync"
	"testing"

	"catalog-desk/internal/model"
	"catalog-desk/internal/modules/identity"
	"catalog-desk/internal/repository"
	"catalog-desk/test/testutil"
)

func TestSessionUsesAllAssignedRolesAndKeepsGrantProvenance(t *testing.T) {
	db := testutil.Database(t)
	ctx := testutil.SystemContext()
	id := createMultiRoleFixture(t, db)
	sessions := identity.Identity{DB: db}
	raw, err := sessions.NewSession(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	assertMultiRoleSessionSnapshot(t, db, ctx, sessions, raw)
	assertRoleAssignmentRevocations(t, db, ctx, id, sessions, raw)
}

func createMultiRoleFixture(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	for _, statement := range []string{
		`INSERT INTO roles(code,name) VALUES('product_reader','Product reader'),('product_editor','Product editor')`,
		`INSERT INTO role_permissions(role_code,permission_code) 
			VALUES('product_reader','catalog.products:read'),
			      ('product_reader','profile'),
			      ('product_editor','catalog.products:update'),
			      ('product_editor','profile')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	var id int64
	if err := db.QueryRow(
		`INSERT INTO users(full_name,email,password_hash,role) 
				VALUES('Multi user','multi@example.test','unused','product_reader') 
				RETURNING id`,
	).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO user_roles(user_id,role_code) VALUES($1,'product_editor')", id); err != nil {
		t.Fatal(err)
	}
	return id
}

func assertMultiRoleSessionSnapshot(t *testing.T, db *sql.DB, ctx context.Context, sessions identity.Identity, raw string) {
	t.Helper()
	u, err := sessions.Session(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	if !u.Can("catalog.products:read") || !u.Can("catalog.products:update") ||
		!u.Can("profile") || len(u.Permissions) != 3 || len(u.Roles) != 2 {
		t.Fatalf("unexpected effective snapshot: %+v", u)
	}
	if !slices.Equal(u.RoleCodes, []string{"product_editor", "product_reader"}) {
		t.Fatalf("unstable assignments: %v", u.RoleCodes)
	}
	for _, role := range u.Roles {
		if role.Code == "product_reader" && role.Can("catalog.products:update") {
			t.Fatal("flattened grants contaminated role provenance")
		}
	}
	reader, err := (repository.RoleRepository{DB: db}).Get(ctx, "product_reader")
	if err != nil || reader.Members != 1 {
		t.Fatalf("membership count: %+v %v", reader, err)
	}
}

func assertRoleAssignmentRevocations(t *testing.T, db *sql.DB, ctx context.Context, id int64, sessions identity.Identity, raw string) {
	t.Helper()
	if _, err := db.Exec("DELETE FROM user_roles WHERE user_id=$1 AND role_code='product_editor'", id); err != nil {
		t.Fatal(err)
	}
	u, err := sessions.Session(ctx, raw)
	if err != nil || u.Can("catalog.products:update") || !u.Can("profile") {
		t.Fatalf("assignment revoke not effective: %+v %v", u, err)
	}
	if _, err := db.Exec("DELETE FROM user_roles WHERE user_id=$1", id); err != nil {
		t.Fatal(err)
	}
	u, err = sessions.Session(ctx, raw)
	if err != nil || len(u.Permissions) != 0 || u.Allows("catalog.products:read") {
		t.Fatal("legacy users.role unexpectedly granted permissions without assignments")
	}
}

func TestSecondaryAdminGrantGuardsRoleMutationsAndLastAdmin(t *testing.T) {
	db := testutil.Database(t)
	ctx := testutil.SystemContext()
	for _, statement := range []string{
		"INSERT INTO roles(code,name) VALUES('access_operator','Access operator')",
		"INSERT INTO role_permissions(role_code,permission_code) VALUES('access_operator','admin')",
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	var actor int64
	if err := db.QueryRow(
		`INSERT INTO users(full_name,email,password_hash,role) 
				VALUES('Access operator','access@example.test','unused','viewer') 
				RETURNING id`,
	).
		Scan(&actor); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO user_roles(user_id,role_code) VALUES($1,'access_operator')", actor); err != nil {
		t.Fatal(err)
	}
	assertSecondaryAdminMutationGuards(t, db, ctx, actor)
}

func assertSecondaryAdminMutationGuards(t *testing.T, db *sql.DB, ctx context.Context, actor int64) {
	t.Helper()
	rbac := identity.RBAC{DB: db}
	if err := rbac.SaveRole(
		ctx,
		actor,
		model.Role{Code: "new_role", Name: "New role", Permissions: []string{"profile"}},
		true,
	); err != nil {
		t.Fatalf("secondary admin grant rejected by transaction guard: %v", err)
	}
	if err := rbac.DeleteRole(ctx, actor, "access_operator"); !errors.Is(err, identity.ErrRoleInUse) {
		t.Fatalf("secondary role considered unused: %v", err)
	}
	if err := rbac.SaveRole(
		ctx,
		actor,
		model.Role{Code: "access_operator", Name: "Demoted", Permissions: []string{"profile"}},
		false,
	); !errors.Is(err, identity.ErrRoleProtected) {
		t.Fatalf("last effective admin grant removed: %v", err)
	}
	role, err := (repository.RoleRepository{DB: db}).Get(ctx, "access_operator")
	if err != nil || !role.Can("admin") || role.Name != "Access operator" {
		t.Fatal("failed role change did not roll back")
	}
	if err := (identity.Accounts{DB: db}).SaveUser(
		ctx,
		actor,
		actor,
		model.UserInput{Name: "Access operator", Email: "access@example.test", Roles: []string{"viewer"}, Active: true},
	); !errors.Is(err, identity.ErrLastAdmin) {
		t.Fatalf("self demotion allowed: %v", err)
	}
}

func TestConcurrentSecondaryAdminChangesKeepEffectiveAdmin(t *testing.T) {
	db := testutil.Database(t)
	ctx := testutil.SystemContext()
	if _, err := db.Exec("INSERT INTO roles(code,name) VALUES('access_operator','Access operator')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO role_permissions(role_code,permission_code) VALUES('access_operator','admin')"); err != nil {
		t.Fatal(err)
	}
	emails := []string{"secondary-a@example.test", "secondary-b@example.test"}
	ids := make([]int64, 2)
	for i, email := range emails {
		if err := db.QueryRow(
			"INSERT INTO users(full_name,email,password_hash,role) VALUES('Operator',$1,'unused','viewer') RETURNING id",
			email,
		).Scan(&ids[i]); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(
			"INSERT INTO user_roles(user_id,role_code) VALUES($1,'access_operator')",
			ids[i],
		); err != nil {
			t.Fatal(err)
		}
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			other := 1 - i
			results <- (identity.Accounts{DB: db}).SaveUser(
				ctx,
				ids[i],
				ids[other],
				model.UserInput{Name: "Operator", Email: emails[other], Roles: []string{"viewer"}, Active: true},
			)
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, identity.ErrForbidden) && !errors.Is(err, identity.ErrLastAdmin) {
			t.Fatal(err)
		}
	}
	count, err := (repository.UserRepository{DB: db}).ActiveAdminCount(ctx)
	if err != nil || success != 1 || count != 1 {
		t.Fatalf("success=%d effective admins=%d err=%v", success, count, err)
	}
}
