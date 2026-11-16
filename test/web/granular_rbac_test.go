package web_test

import (
	"context"
	"database/sql"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"catalog-desk/internal/modules/identity"

	"catalog-desk/internal/model"

	"catalog-desk/internal/repository"
	"catalog-desk/test/testutil"
)

func TestGranularCutoverRevocationAndBindings(t *testing.T) {
	db := testutil.Database(t)
	admin := authenticatedBrowser(t, db, "admin")
	w := admin.request("GET", "/authorization?resource=catalog.products&action=update", nil, 200)
	if !strings.Contains(w.Body.String(), "binding-code") || !strings.Contains(w.Body.String(), "compatibility") {
		t.Fatal("authorization UI not rendered")
	}
	admin.request("POST", "/authorization/cutover", url.Values{"confirmation": {"wrong"}}, 422)
	admin.request("POST", "/authorization/cutover", url.Values{"confirmation": {"CUTOVER"}}, 303)
	admin.request("GET", "/authorization", nil, 200)
	admin.request("POST", "/authorization/cutover", url.Values{"confirmation": {"CUTOVER"}}, 422)
	var mode string
	if err := db.QueryRow("SELECT mode FROM authorization_policy").Scan(&mode); err != nil || mode != "granular" {
		t.Fatal("not cut over", err)
	}
	manager := authenticatedBrowser(t, db, "manager")
	f := testutil.Seed(t, db)
	if _, err := db.Exec(
		"DELETE FROM role_permissions WHERE role_code='manager' AND permission_code='catalog.products:delete'",
	); err != nil {
		t.Fatal(err)
	}
	manager.request("GET", "/products", nil, 200)
	manager.request(
		"POST",
		"/products/"+strconv.FormatInt(f.Product, 10)+"/delete?authorization_mode=compatibility",
		url.Values{},
		403,
	)
	// A custom permission is effective only through its registered action binding.
	admin.request(
		"POST",
		"/permissions",
		url.Values{"slug": {"business.stock:edit_product"}, "name": {"Edit stock product"}, "group_name": {"Stock"}},
		303,
	)
	admin.request(
		"POST",
		"/authorization/bindings",
		url.Values{
			"confirm_binding": {"true"},
			"resource":        {"catalog.products"},
			"action":          {"update"},
			"permission":      {"business.stock:edit_product"},
		},
		303,
	)
	if _, err := db.Exec(
		"INSERT INTO role_permissions(role_code,permission_code) VALUES('manager','business.stock:edit_product')",
	); err != nil {
		t.Fatal(err)
	}
	u, err := (repository.SessionRepository{DB: db}).Authorization(
		context.Background(),
		browserUserID(t, db, "manager"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if !u.Allows("catalog.products:update") || u.Allows("business.stock:edit_product") ||
		u.Allows("catalog.products:invented") {
		t.Fatal("binding did not constrain registered actions")
	}
	admin.request(
		"POST",
		"/permissions",
		url.Values{
			"slug":       {"governance.custom:manage"},
			"name":       {"Unassigned governance"},
			"group_name": {"Governance"},
		},
		303,
	)
	// Last effective governance administrator must survive a rebind.
	admin.request(
		"POST",
		"/authorization/bindings",
		url.Values{
			"confirm_binding": {"true"},
			"resource":        {"identity.rbac"},
			"action":          {"manage"},
			"permission":      {"governance.custom:manage"},
		},
		422,
	)
	// Wildcards cannot be targets or cross resource boundaries.
	admin.request(
		"POST",
		"/permissions",
		url.Values{
			"slug":       {"catalog.products:*"},
			"name":       {"All product actions"},
			"group_name": {"Products"},
		},
		303,
	)
	admin.request(
		"POST",
		"/permissions",
		url.Values{
			"slug":       {"catalog.products_archive:*"},
			"name":       {"Unknown wildcard"},
			"group_name": {"Products"},
		},
		422,
	)
	admin.request(
		"POST",
		"/authorization/bindings",
		url.Values{
			"confirm_binding": {"true"},
			"resource":        {"catalog.products"},
			"action":          {"read"},
			"permission":      {"catalog.products:*"},
		},
		422,
	)
	viewer := authenticatedBrowser(t, db, "viewer")
	viewer.request("GET", "/authorization", nil, 403)
	viewer.request("POST", "/authorization/cutover", url.Values{"confirmation": {"CUTOVER"}}, 403)
	var audits int
	if err := db.QueryRow(
		"SELECT count(*) FROM authorization_audit WHERE action IN ('policy.cutover','policy.binding.update')",
	).Scan(&audits); err != nil || audits != 2 {
		t.Fatalf("audit=%d err=%v", audits, err)
	}
}

func TestWildcardAndMissingBindingFailClosed(t *testing.T) {
	db := testutil.Database(t)
	admin := authenticatedBrowser(t, db, "admin")
	admin.request("POST", "/authorization/cutover", url.Values{"confirmation": {"CUTOVER"}}, 303)
	for _, stmt := range []string{
		"INSERT INTO permissions(code,name,group_name) VALUES('catalog.products:*','Full products','Products')",
		"INSERT INTO roles(code,name) VALUES('product_wild','Product wildcard')",
		"INSERT INTO role_permissions(role_code,permission_code) VALUES('product_wild','catalog.products:*')",
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	a, aid := permissionBrowser(t, db, "wild-a@example.test", "product_wild")
	b, _ := permissionBrowser(t, db, "wild-b@example.test", "product_wild")
	f := testutil.Seed(t, db)
	a.request("GET", "/products/"+strconv.FormatInt(f.Product, 10), nil, 200)
	b.request("GET", "/products/"+strconv.FormatInt(f.Product, 10), nil, 200)
	u, err := (repository.SessionRepository{DB: db}).Authorization(context.Background(), aid)
	if err != nil {
		t.Fatal(err)
	}
	if !u.Allows("catalog.products:update") || u.Allows("catalog.categories:update") {
		t.Fatal("wildcard namespace leak")
	}
	if _, err := db.Exec(`DELETE FROM resource_permissions 
								WHERE resource_key='catalog.products' AND action_key='read'`); err != nil {
		t.Fatal(err)
	}
	a.request("GET", "/products", nil, 403)
	// A stale request snapshot is rechecked before a write after binding revoke.
	if _, err := db.Exec(
		`UPDATE resource_permissions 
				SET permission_code='identity.rbac:manage'
				WHERE resource_key='catalog.products' AND action_key='update'`,
	); err != nil {
		t.Fatal(err)
	}
	// Wildcard remains valid for every product after an action rebind.
	p, err := (repository.ProductRepository{DB: db}).Get(testutil.SystemContext(), f.Product)
	if err != nil {
		t.Fatal(err)
	}
	_, err = (repository.ProductRepository{DB: db}).Save(
		model.WithAuthorization(
			context.Background(),
			u,
			"catalog.products:update",
		), p, nil,
	)
	if err != nil {
		t.Fatal("wildcard permission unexpectedly denied record", err)
	}

}

func browserUserID(t *testing.T, db *sql.DB, role string) int64 {
	t.Helper()
	var id int64
	if err := db.QueryRow("SELECT id FROM users WHERE role=$1 ORDER BY id LIMIT 1", role).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestConcurrentProfileWritesDoNotUpgradeSharedUserLocks(t *testing.T) {
	db := testutil.Database(t)
	_, id := permissionBrowser(t, db, "profile-concurrent@example.test", "viewer")
	u, err := (repository.SessionRepository{DB: db}).Authorization(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ctx = model.WithAuthorization(ctx, u, "identity.profile:update")
	results := make(chan error, 2)
	start := make(chan struct{})
	for range 2 {
		go func() {
			<-start
			_, err := (identity.Accounts{DB: db}).UpdateProfile(
				ctx,
				id,
				model.ProfileInput{Name: "Concurrent profile", Email: u.Email},
			)
			results <- err
		}()
	}
	close(start)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal("concurrent profile failed", err)
		}
	}
}

func TestCutoverPreflightReportsMissingBindingWithoutChangingGrants(t *testing.T) {
	db := testutil.Database(t)
	admin := authenticatedBrowser(t, db, "admin")
	if _, err := db.Exec(
		"DELETE FROM resource_permissions WHERE resource_key='catalog.products' AND action_key='update'",
	); err != nil {
		t.Fatal(err)
	}
	var before int
	if err := db.QueryRow("SELECT count(*) FROM role_permissions").Scan(&before); err != nil {
		t.Fatal(err)
	}
	w := admin.request("GET", "/authorization", nil, 200)
	if !strings.Contains(w.Body.String(), "Missing action bindings") || !strings.Contains(
		w.Body.String(),
		"catalog.products:update",
	) || !strings.Contains(w.Body.String(), `class="btn" disabled`) {
		t.Fatal("missing binding not shown or cutover still enabled")
	}
	admin.request("POST", "/authorization/cutover", url.Values{"confirmation": {"CUTOVER"}}, 422)
	var after, audits int
	var mode string
	if err := db.QueryRow(
		`SELECT mode,
					(SELECT count(*) FROM role_permissions),
					(SELECT count(*) FROM authorization_audit WHERE action='policy.cutover') 
				FROM authorization_policy`,
	).Scan(
		&mode,
		&after,
		&audits,
	); err != nil {
		t.Fatal(err)
	}
	if mode != "compatibility" || before != after || audits != 0 {
		t.Fatal("missing binding caused partial cutover", mode, before, after, audits)
	}
}
