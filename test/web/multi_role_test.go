package web_test

import (
	"database/sql"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"catalog-desk/internal/modules/identity"
	"catalog-desk/internal/repository"
	"catalog-desk/test/testutil"
)

func TestMultiRoleAccountFormPersistsAssignmentsAndRevokesSessions(t *testing.T) {
	db := testutil.Database(t)
	admin := authenticatedBrowser(t, db, "admin")
	seedMultiRolePermissions(t, db)
	id, values, raw := createMultiRoleAccount(t, db, admin)
	values.Set("full_name", "Multi user")
	values.Del("password")
	values["roles"] = []string{"product_reader"}
	admin.request("POST", "/users/"+strconv.FormatInt(id, 10), values, 303)
	assertSessionRevoked(t, db, raw)
	assertAssignedRoles(t, db, id, []string{"product_reader"})
	assertInvalidRoleAssignmentsAreAtomic(t, db, admin, id, values)
	authenticatedBrowser(t, db, "viewer").request(
		"POST", "/users/"+strconv.FormatInt(id, 10), url.Values{"roles": {"admin"}}, 403,
	)
}

func seedMultiRolePermissions(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, statement := range []string{
		`INSERT INTO roles(code,name) 
			VALUES('product_reader','Product reader'),
			      ('product_editor','Product editor')`,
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
}

func createMultiRoleAccount(t *testing.T, db *sql.DB, admin *browser) (int64, url.Values, string) {
	t.Helper()
	body := admin.request("GET", "/users/new", nil, 200).Body.String()
	if !strings.Contains(body, `name="roles"`) || strings.Contains(body, `<select id="role"`) {
		t.Fatal("multi-role controls missing")
	}
	values := url.Values{
		"full_name": {"Multi user"},
		"email":     {"multi-ui@example.test"},
		"roles":     {"product_reader", "product_editor", "product_reader"},
		"status":    {"active"},
		"password":  {testPassword},
	}
	admin.request("POST", "/users", values, 303)
	var id int64
	if err := db.QueryRow("SELECT id FROM users WHERE email='multi-ui@example.test'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	assertAssignedRoles(t, db, id, []string{"product_reader", "product_editor"})
	raw, err := (identity.Identity{DB: db}).NewSession(testutil.SystemContext(), id)
	if err != nil {
		t.Fatal(err)
	}
	body = admin.request("GET", "/users/"+strconv.FormatInt(id, 10), nil, 200).Body.String()
	assertMultiRoleEditorValues(t, body)
	assertMultiRoleValidationSelection(t, admin, id, values)
	return id, values, raw
}

func assertMultiRoleEditorValues(t *testing.T, body string) {
	t.Helper()
	for _, code := range []string{"product_reader", "product_editor"} {
		if !regexp.MustCompile(`name="roles" value="` + code + `"\s+checked`).MatchString(body) {
			t.Fatal("edit form lost selected roles")
		}
	}
}

func assertSessionRevoked(t *testing.T, db *sql.DB, raw string) {
	t.Helper()
	if _, err := (identity.Identity{DB: db}).Session(testutil.SystemContext(), raw); err == nil {
		t.Fatal("changed role assignments retained session")
	}
}

func assertAssignedRoles(t *testing.T, db *sql.DB, id int64, expected []string) {
	t.Helper()
	assignments, err := (repository.UserRoleRepository{DB: db}).Roles(testutil.SystemContext(), id)
	if err != nil || len(assignments) != len(expected) {
		t.Fatalf("role assignments: %+v %v", assignments, err)
	}
	want := make(map[string]bool, len(expected))
	for _, role := range expected {
		want[role] = true
	}
	for _, assignment := range assignments {
		if !want[assignment.RoleCode] {
			t.Fatalf("role assignments: %+v; want %v", assignments, expected)
		}
	}
}

func assertInvalidRoleAssignmentsAreAtomic(t *testing.T, db *sql.DB, admin *browser, id int64, values url.Values) {
	t.Helper()
	path := "/users/" + strconv.FormatInt(id, 10)
	values.Del("roles")
	admin.request("POST", path, values, 422)
	values["roles"] = []string{"admin", "unknown_role"}
	admin.request("POST", path, values, 422)
	assertAssignedRoles(t, db, id, []string{"product_reader"})
}

func assertMultiRoleValidationSelection(t *testing.T, admin *browser, id int64, values url.Values) {
	t.Helper()
	values.Set("full_name", "")
	body := admin.request("POST", "/users/"+strconv.FormatInt(id, 10), values, 422).Body.String()
	if !regexp.MustCompile(`name="roles" value="product_editor"\s+checked`).MatchString(body) {
		t.Fatal("422 lost selected roles")
	}
}

func TestCustomRoleFormDoesNotInjectLegacyReadGrants(t *testing.T) {
	db := testutil.Database(t)
	admin := authenticatedBrowser(t, db, "admin")
	body := admin.request("GET", "/roles/new", nil, 200).Body.String()
	if regexp.MustCompile(`type="hidden" name="permissions" value="(?:read|profile)"`).MatchString(body) {
		t.Fatal("new role form silently grants global read/profile")
	}
	admin.request(
		"POST",
		"/roles",
		url.Values{"slug": {"narrow_products"}, "name": {"Products only"}, "permissions": {"catalog.products:read"}},
		303,
	)
	role, err := (repository.RoleRepository{DB: db}).Get(testutil.SystemContext(), "narrow_products")
	if err != nil || len(role.Permissions) != 1 || !role.Can("catalog.products:read") {
		t.Fatalf("narrow role changed: %+v %v", role, err)
	}
	body = admin.request("GET", "/roles/narrow_products/edit", nil, 200).Body.String()
	if regexp.MustCompile(`type="hidden" name="permissions" value="(?:read|profile)"`).MatchString(body) {
		t.Fatal("edit role form reintroduced global grants")
	}
}
