package repository_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/test/testutil"
)

func permissionWriter(t *testing.T, db *sql.DB) *model.User {
	t.Helper()
	for _, stmt := range []string{
		"UPDATE authorization_policy SET mode='granular'",
		"INSERT INTO roles(code,name) VALUES('intern','Intern')",
		"INSERT INTO role_permissions(role_code,permission_code) VALUES('intern','catalog.products:update')",
		"INSERT INTO users(full_name,email,password_hash,role) VALUES('Writer','writer@example.test','unused','intern')",
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	var id int64
	if err := db.QueryRow("SELECT id FROM users WHERE email='writer@example.test'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	u, err := (repository.SessionRepository{DB: db}).Authorization(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
func TestMissingPrincipalDeniesAndPermissionPredicate(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	if _, err := (repository.ProductRepository{DB: db}).Get(context.Background(), f.Product); !errors.Is(
		err,
		sql.ErrNoRows,
	) {
		t.Fatal("missing actor read allowed", err)
	}
	u := permissionWriter(t, db)
	ctx := model.WithAuthorization(context.Background(), u, "catalog.products:update")
	if repository.ResourcePredicate(ctx, "catalog.products", false) != "TRUE" ||
		repository.ResourcePredicate(ctx, "catalog.unknown", false) != "FALSE" {
		t.Fatal("permission predicate incorrect")
	}
	if _, _, system := model.Authorization(
		model.WithAuthorization(
			testutil.SystemContext(),
			u,
			"catalog.products:update",
		),
	); system {
		t.Fatal("HTTP actor retained system bypass")
	}
}
func TestBusinessWriteRefreshesRevokedPermission(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	u := permissionWriter(t, db)
	p, err := (repository.ProductRepository{DB: db}).Get(testutil.SystemContext(), f.Product)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("DELETE FROM role_permissions WHERE role_code='intern'"); err != nil {
		t.Fatal(err)
	}
	p.Name = "Must not persist"
	if _, err = (repository.ProductRepository{DB: db}).Save(
		model.WithAuthorization(
			context.Background(),
			u,
			"catalog.products:update",
		), p, nil,
	); !errors.Is(err, model.ErrForbidden) {
		t.Fatal("stale grant used for write", err)
	}
	current, err := (repository.ProductRepository{DB: db}).Get(testutil.SystemContext(), f.Product)
	if err != nil || current.Name == p.Name {
		t.Fatal("denied write changed data", err)
	}
}
func TestGranularMutationRechecksCurrentBinding(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	u := permissionWriter(t, db)
	p, err := (repository.ProductRepository{DB: db}).Get(testutil.SystemContext(), f.Product)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(
		`UPDATE resource_permissions 
				SET permission_code='identity.rbac:manage' 
				WHERE resource_key='catalog.products' AND action_key='update'`,
	); err != nil {
		t.Fatal(err)
	}
	if _, err = (repository.ProductRepository{DB: db}).Save(
		model.WithAuthorization(
			context.Background(),
			u,
			"catalog.products:update",
		), p, nil,
	); !errors.Is(err, model.ErrForbidden) {
		t.Fatal("stale binding allowed write", err)
	}
}
func TestPolicyChangeSerializesBeforeBusinessWrite(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	u := permissionWriter(t, db)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p, err := (repository.ProductRepository{DB: db}).Get(testutil.SystemContext(), f.Product)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func(tx *sql.Tx) {
		err := tx.Rollback()
		if err != nil {
		}
	}(tx)
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(723951105)"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		p.Name = "Must not cross policy change"
		_, err := (repository.ProductRepository{DB: db}).Save(
			model.WithAuthorization(
				ctx,
				u,
				"catalog.products:update",
			), p, nil,
		)
		done <- err
	}()
	for {
		var waiting bool
		if err = db.QueryRowContext(
			ctx,
			"SELECT EXISTS(SELECT 1 FROM pg_locks WHERE locktype='advisory' AND objid=723951105 AND NOT granted)",
		).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case err := <-done:
			t.Fatal("write did not wait for policy lock", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM role_permissions WHERE role_code='intern'"); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-done:
		if !errors.Is(err, model.ErrForbidden) {
			t.Fatal("concurrent revoke ignored", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
