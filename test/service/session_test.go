package service_test

import (
	"errors"
	"testing"
	"time"

	"catalog-desk/internal/modules/identity"
	"catalog-desk/test/testutil"
)

func TestConcurrentCredentialChangeCannotCreateFreshSession(t *testing.T) {
	db := testutil.Database(t)
	var id int64
	var version time.Time
	if err := db.QueryRow(
		`INSERT INTO users(full_name,email,password_hash,role) 
				VALUES('Admin','admin@example.test','old-hash','admin') 
				RETURNING id,updated_at`,
	).Scan(&id, &version); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		"UPDATE users SET password_hash='new-hash',updated_at=updated_at+interval '1 second' WHERE id=$1",
		id,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := (identity.Identity{DB: db}).NewSession(testutil.SystemContext(), id, version); !errors.Is(
		err,
		identity.ErrCredentials,
	) {
		t.Fatalf("stale credentials created session: %v", err)
	}
}
