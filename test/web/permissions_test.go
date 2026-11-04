package web_test

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"catalog-desk/internal/model"
	"catalog-desk/internal/modules/identity"
	"catalog-desk/test/testutil"
)

func TestPermissionCRUDAndRBACAssignments(t *testing.T) {
	db := testutil.Database(t)
	admin := authenticatedBrowser(t, db, "admin")
	viewer := authenticatedBrowser(t, db, "viewer")
	for _, path := range []string{"/permissions", "/permissions/new", "/permissions/read/edit"} {
		viewer.request("GET", path, nil, 403)
	}
	for _, path := range []string{"/permissions", "/permissions/read", "/permissions/read/delete"} {
		viewer.request("POST", path, nil, 403)
	}
	admin.request("GET", "/permissions", nil, 200)
	admin.request("GET", "/permissions/new", nil, 200)
	admin.request(
		"POST",
		"/permissions",
		url.Values{"slug": {"bad code"}, "name": {"Bad"}, "group_name": {"Reports"}},
		422,
	)
	values := url.Values{
		"slug":        {"reports:export"},
		"name":        {"Export reports"},
		"group_name":  {"Reports"},
		"description": {"Export workspace reports"},
	}
	admin.request("POST", "/permissions", values, 303)
	admin.request("POST", "/permissions", values, 422)
	admin.request("GET", "/permissions/reports:export/edit", nil, 200)
	values.Set("name", "Download reports")
	admin.request("POST", "/permissions/reports:export", values, 303)
	w := admin.request("GET", "/permissions?q=Download", nil, 200)
	if !strings.Contains(w.Body.String(), "Download reports") {
		t.Fatal("permission update/search failed")
	}
	w = admin.request("GET", "/roles/new", nil, 200)
	if !strings.Contains(w.Body.String(), `value="reports:export"`) {
		t.Fatal("custom permission missing from role form")
	}
	roleValues := url.Values{
		"slug":        {"reporter"},
		"name":        {"Reporter"},
		"permissions": {"read", "profile", "reports:export"},
	}
	admin.request("POST", "/roles", roleValues, 303)
	var id int64
	if err := db.QueryRow(
		`INSERT INTO users(full_name,email,password_hash,role) 
				VALUES('Reporter','reporter@example.test','unused','reporter')
				RETURNING id`,
	).
		Scan(&id); err != nil {
		t.Fatal(err)
	}
	store := identity.Identity{DB: db}
	raw, err := store.NewSession(testutil.SystemContext(), id)
	if err != nil {
		t.Fatal(err)
	}
	u, err := store.Session(testutil.SystemContext(), raw)
	if err != nil {
		t.Fatal(err)
	}
	if !u.Can("reports:export") || u.Can("admin") || u.Can("unregistered") {
		t.Fatal("RBAC grants did not match role assignments")
	}
	if err = (identity.RBAC{DB: db}).SavePermission(
		testutil.SystemContext(),
		id,
		model.Permission{Code: "tests:forbidden", Name: "Forbidden", Group: "Tests"},
		true,
	); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("non-admin permission mutation allowed: %v", err)
	}
	admin.request("POST", "/permissions/reports:export/delete", nil, 409)
	admin.request("POST", "/permissions/read/delete", nil, 409)
	roleValues["permissions"] = []string{"read", "profile"}
	admin.request("POST", "/roles/reporter", roleValues, 303)
	u, err = store.Session(testutil.SystemContext(), raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.Can("reports:export") {
		t.Fatal("removed permission retained on existing session")
	}
	admin.request("POST", "/permissions/reports:export/delete", nil, 303)
	admin.request("GET", "/permissions/reports:export/edit", nil, 404)
	admin.request("POST", "/permissions/reports:export/delete", nil, 404)
	roleValues["permissions"] = []string{"read", "profile", "reports:export"}
	admin.request("POST", "/roles/reporter", roleValues, 422)
}

func TestNamespacedPoliciesAndDisplayNames(t *testing.T) {
	db := testutil.Database(t)
	b := authenticatedBrowser(t, db, "admin")
	codes := []string{
		"workspace:read", "workspace:update",
		"members:read", "members:create", "members:manage_admins", "members:manage_roles", "members:delete",
		"projects:create", "projects:read", "projects:update", "projects:archive",
		"tasks:create", "tasks:read", "tasks:update", "tasks:archive",
		"comments:read", "comments:create", "activities:read",
		"notifications:read", "notifications:mark_read",
	}
	store := identity.Identity{DB: db}
	u, err := store.Session(testutil.SystemContext(), b.session.Value)
	if err != nil {
		t.Fatal(err)
	}
	w := b.request("GET", "/roles/new", nil, 200)
	for _, code := range codes {
		if !u.Can(code) || !strings.Contains(w.Body.String(), `value="`+code+`"`) {
			t.Fatalf("policy missing from admin grants or role form: %s", code)
		}
	}
	viewer := authenticatedBrowser(t, db, "viewer")
	u, err = store.Session(testutil.SystemContext(), viewer.session.Value)
	if err != nil {
		t.Fatal(err)
	}
	if u.Can("tasks:create") {
		t.Fatal("migration escalated viewer's permissions")
	}
	// Rename a display label without changing the code used for grants and checks.
	b.request(
		"POST",
		"/permissions/tasks:create",
		url.Values{"name": {"Create a work item"}, "group_name": {"Tasks"}},
		303,
	)
	w = b.request("GET", "/users", nil, 200)
	if !regexp.MustCompile(`title="tasks:create">\s*Create a work item\s*</span>`).MatchString(w.Body.String()) {
		t.Fatal("role badges did not map code to catalog name")
	}
	u, err = store.Session(testutil.SystemContext(), b.session.Value)
	if err != nil || !u.Can("tasks:create") {
		t.Fatalf("renaming permission changed access: %v", err)
	}
	// Preserve editing of the four legacy permissions while new codes use resource:action.
	b.request("POST", "/permissions/read", url.Values{"name": {"Read catalog"}, "group_name": {"Operations"}}, 303)
	b.request(
		"POST",
		"/permissions",
		url.Values{"slug": {"missing_namespace"}, "name": {"Invalid"}, "group_name": {"Tests"}},
		422,
	)
}
