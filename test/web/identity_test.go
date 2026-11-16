package web_test

import (
	"database/sql"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"catalog-desk/internal/modules/identity"
	"catalog-desk/internal/security"
	"catalog-desk/test/testutil"
)

const testPassword = "Correct@Password2026"

func TestLoginProfileSessionAndLogout(t *testing.T) {
	db := testutil.Database(t)
	hash, err := security.HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	if err = db.QueryRow(
		`INSERT INTO users(full_name,email,password_hash,role) 
				VALUES('Test Admin','admin@example.test',$1,'admin') 
				RETURNING id`,
		hash,
	).Scan(&id); err != nil {
		t.Fatal(err)
	}
	b := &browser{t: t, h: newHandler(db)}
	b.request("GET", "/", nil, 303)
	b.request("GET", "/login", nil, 200)
	b.request("POST", "/login", url.Values{
		"email":    {"admin@example.test"},
		"password": {"wrong-password"},
	}, 422)
	b.request("POST", "/login", url.Values{
		"email":    {"ADMIN@example.test"},
		"password": {testPassword},
	}, 303)
	if b.session == nil || !b.session.HttpOnly {
		t.Fatal("no protected session cookie")
	}
	var stored string
	if err = db.QueryRow("SELECT token_hash FROM user_sessions WHERE user_id=$1", id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == b.session.Value || stored != security.Digest(b.session.Value) {
		t.Fatal("raw session persisted")
	}
	for _, path := range []string{
		"/",
		"/profile",
		"/settings",
		"/users",
		"/users/new",
		"/users/" + strconv.FormatInt(id, 10),
	} {
		b.request("GET", path, nil, 200)
	}
	b.request(
		"POST",
		"/profile",
		url.Values{
			"full_name": {"Updated Admin"},
			"email":     {"admin@example.test"},
			"job_title": {"Director"},
			"role":      {"viewer"},
		},
		303,
	)
	var role string
	if err = db.QueryRow("SELECT role FROM users WHERE id=$1", id).Scan(&role); err != nil || role != "admin" {
		t.Fatal("profile allowed role change")
	}
	b.request("POST", "/profile", url.Values{
		"full_name": {"Updated Admin"},
		"email":     {"new@example.test"},
	}, 422)
	raw := b.session.Value
	b.request(
		"POST",
		"/profile",
		url.Values{
			"full_name":        {"Updated Admin"},
			"email":            {"new@example.test"},
			"current_password": {testPassword},
			"new_password":     {"New@Password2026!"},
			"confirm_password": {"New@Password2026!"},
		},
		303,
	)
	if _, err = (identity.Identity{DB: db}).Session(testutil.SystemContext(), raw); err == nil {
		t.Fatal("password change left session usable")
	}
	b.request("GET", "/profile", nil, 303)
	b.request("GET", "/login", nil, 200)
	b.request("POST", "/login", url.Values{
		"email":    {"new@example.test"},
		"password": {"New@Password2026!"},
	}, 303)
	raw = b.session.Value
	b.request("POST", "/logout", nil, 303)
	if _, err = (identity.Identity{DB: db}).Session(testutil.SystemContext(), raw); err == nil {
		t.Fatal("logout did not revoke session")
	}
}

func TestRBACRoutesAndReadOnlyUI(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	viewer := authenticatedBrowser(t, db, "viewer")
	assertViewerRBACRoutes(t, viewer, f.Product)
	assertManagerRBACRoutes(t, db)
	assertAdminRBACOperations(t, db)
}

func assertViewerRBACRoutes(t *testing.T, viewer *browser, productID int64) {
	t.Helper()
	for _, path := range []string{
		"/",
		"/products",
		"/products/" + strconv.FormatInt(productID, 10),
		"/inventory",
		"/orders",
		"/profile",
	} {
		w := viewer.request("GET", path, nil, 200)
		if path != "/profile" && (strings.Contains(
			w.Body.String(),
			`data-inventory-adjust`,
		) || strings.Contains(w.Body.String(), `href="/products/new"`)) {
			t.Fatalf("viewer sees write controls on %s", path)
		}
	}
	for _, path := range []string{
		"/products/new",
		"/products/1/edit",
		"/orders/new",
		"/settings",
		"/users",
		"/users/new",
	} {
		viewer.request("GET", path, nil, 403)
	}
	for _, path := range []string{
		"/products",
		"/products/1",
		"/products/1/delete",
		"/inventory",
		"/orders",
		"/orders/1/confirm",
		"/settings",
		"/users",
	} {
		viewer.request("POST", path, nil, 403)
	}
}

func assertManagerRBACRoutes(t *testing.T, db *sql.DB) {
	t.Helper()
	manager := authenticatedBrowser(t, db, "manager")
	manager.request("GET", "/products/new", nil, 200)
	manager.request("POST", "/categories", url.Values{"name": {"Manager-created"}}, 303)
	for _, path := range []string{"/settings", "/users", "/users/new"} {
		manager.request("GET", path, nil, 403)
	}
	manager.request("POST", "/users", nil, 403)
}

func assertAdminRBACOperations(t *testing.T, db *sql.DB) {
	t.Helper()
	admin := authenticatedBrowser(t, db, "admin")
	admin.request(
		"POST",
		"/settings",
		url.Values{
			"name":                {"Northstar Supply"},
			"contact_email":       {"support@example.test"},
			"low_stock_threshold": {"10"},
		},
		303,
	)
	w := admin.request("GET", "/", nil, 200)
	for _, component := range []string{
		`<aside`,
		`<header`,
		`<details`,
		`<main`,
		`<h1>`,
		`<footer`,
		`aria-label='Main navigation'`,
		`aria-label='Mobile navigation'`,
		`href="/users"`,
		`action="/logout"`,
	} {
		if !strings.Contains(w.Body.String(), component) {
			t.Fatalf("workspace shell missing %s", component)
		}
	}
	if !strings.Contains(w.Body.String(), "Northstar Supply") {
		t.Fatal("settings not reflected in shell")
	}
	admin.request(
		"POST",
		"/users",
		url.Values{
			"full_name": {"New Teammate"},
			"email":     {"new@example.test"},
			"role":      {"manager"},
			"status":    {"active"},
			"password":  {testPassword},
		},
		303,
	)
	var id int64
	if err := db.QueryRow("SELECT id FROM users WHERE email='new@example.test'").
		Scan(&id); err != nil {
		t.Fatal(err)
	}
	raw, err := (identity.Identity{DB: db}).NewSession(testutil.SystemContext(), id)
	if err != nil {
		t.Fatal(err)
	}
	admin.request(
		"POST",
		"/users/"+strconv.FormatInt(id, 10),
		url.Values{
			"full_name": {"New Teammate"},
			"email":     {"new@example.test"},
			"role":      {"viewer"},
			"status":    {"inactive"},
		},
		303,
	)
	if _, err = (identity.Identity{DB: db}).Session(testutil.SystemContext(), raw); err == nil {
		t.Fatal("disabled user retained session")
	}
	var adminID int64
	if err = db.QueryRow("SELECT id FROM users WHERE email='admin@example.test'").Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	admin.request(
		"POST",
		"/users/"+strconv.FormatInt(adminID, 10),
		url.Values{
			"full_name": {"Admin"},
			"email":     {"admin@example.test"},
			"role":      {"viewer"},
			"status":    {"active"},
		},
		422,
	)
}

func TestExpiredSessionsAndLoginThrottle(t *testing.T) {
	db := testutil.Database(t)
	b := authenticatedBrowser(t, db, "admin")
	if _, err := db.Exec("UPDATE user_sessions SET expires_at=now()-interval '1 second'"); err != nil {
		t.Fatal(err)
	}
	b.request("GET", "/", nil, 303)
	b.request("GET", "/login", nil, 200)
	for range 8 {
		b.request("POST", "/login", url.Values{
			"email":    {"unknown@example.test"},
			"password": {"bad-password"},
		}, 422)
	}
	b.request("POST", "/login", url.Values{
		"email":    {"unknown@example.test"},
		"password": {"bad-password"},
	}, 429)
}
