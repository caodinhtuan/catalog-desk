package service_test

import (
	"errors"
	"sync"
	"testing"

	"catalog-desk/internal/model"
	"catalog-desk/internal/modules/identity"
	"catalog-desk/test/testutil"
)

func TestConcurrentAdminChangesKeepAnActiveAdministrator(t *testing.T) {
	db := testutil.Database(t)
	ctx := testutil.SystemContext()
	ids := make([]int64, 2)
	for i, email := range []string{"admin-a@example.test", "admin-b@example.test"} {
		if err := db.QueryRow(
			`INSERT INTO users(full_name,email,password_hash,role) 
					VALUES('Admin',$1,'unused','admin') 
					RETURNING id`,
			email,
		).Scan(&ids[i]); err != nil {
			t.Fatal(err)
		}
	}
	identityService := identity.Identity{DB: db}
	sessions := make([]string, 2)
	for i, id := range ids {
		var err error
		sessions[i], err = identityService.NewSession(ctx, id)
		if err != nil {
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
				model.UserInput{
					Name:   "Admin",
					Email:  []string{"admin-a@example.test", "admin-b@example.test"}[other],
					Role:   "viewer",
					Active: true,
				},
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
	var count int
	if err := db.QueryRow("SELECT count(*) FROM users WHERE role='admin' AND is_active").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if success != 1 || count != 1 {
		t.Fatalf("success=%d active admins=%d", success, count)
	}
	validSessions := 0
	for _, raw := range sessions {
		if _, err := identityService.Session(ctx, raw); err == nil {
			validSessions++
		}
	}
	if validSessions != 1 {
		t.Fatalf("expected changed account session to be revoked, valid=%d", validSessions)
	}
}
