package repository_test

import (
	"testing"

	"catalog-desk/internal/repository"
	"catalog-desk/test/testutil"
)

func TestUserRoleMappingAndLegacyWriteCompatibility(t *testing.T) {
	db := testutil.Database(t)
	var userID int64
	if err := db.QueryRow(
		`INSERT INTO users(full_name,email,password_hash,role) 
				VALUES('Assignment test','assignment@example.test','unused','viewer')
			 	RETURNING id`,
	).
		Scan(&userID); err != nil {
		t.Fatal(err)
	}
	store := repository.UserRoleRepository{DB: db}
	assignments, err := store.Roles(testutil.SystemContext(), userID)
	if err != nil || len(assignments) != 1 || assignments[0].RoleCode != "viewer" || assignments[0].UserID != userID ||
		assignments[0].AssignedAt.IsZero() {
		t.Fatalf("initial assignment mapping: %+v %v", assignments, err)
	}
	// A primary-role update must not delete unrelated secondary assignment data.
	if _, err = db.Exec("INSERT INTO user_roles(user_id,role_code) VALUES($1,'admin')", userID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("UPDATE users SET role='manager' WHERE id=$1", userID); err != nil {
		t.Fatal(err)
	}
	assignments, err = store.Roles(testutil.SystemContext(), userID)
	if err != nil || len(assignments) != 2 || assignments[0].RoleCode != "admin" || assignments[1].RoleCode != "manager" {
		t.Fatalf("updated assignment mapping: %+v %v", assignments, err)
	}
	if _, err = db.Exec("UPDATE users SET role='manager',job_title='Updated title' WHERE id=$1", userID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO user_roles(user_id,role_code) VALUES($1,'manager')", userID); err == nil {
		t.Fatal("duplicate assignment accepted")
	}
	if _, err = db.Exec("DELETE FROM roles WHERE code='admin'"); err == nil {
		t.Fatal("role with assignment was deleted")
	}
	if _, err = db.Exec("DELETE FROM users WHERE id=$1", userID); err != nil {
		t.Fatal(err)
	}
	assignments, err = store.Roles(testutil.SystemContext(), userID)
	if err != nil || len(assignments) != 0 {
		t.Fatal("user delete did not cascade assignments")
	}
}
