package web_test

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"catalog-desk/internal/model"
	"catalog-desk/internal/modules/identity"
	"catalog-desk/internal/security"
	"catalog-desk/test/testutil"
)

func TestRoleCRUDAndLivePermissions(t *testing.T) {
	db := testutil.Database(t)
	admin := authenticatedBrowser(t, db, "admin")
	viewer := authenticatedBrowser(t, db, "viewer")
	for _, path := range []string{"/roles/new", "/roles/admin/edit"} {
		viewer.request("GET", path, nil, 403)
	}
	for _, path := range []string{"/roles", "/roles/manager", "/roles/viewer/delete"} {
		viewer.request("POST", path, nil, 403)
	}
	admin.request("GET", "/roles/new", nil, 200)
	admin.request("POST", "/roles", url.Values{"slug": {"bad role"}, "name": {"Bad"}}, 422)
	values := url.Values{
		"slug":        {"operator"},
		"name":        {"Stock operator"},
		"description": {"Daily stock operations"},
		"permissions": {"read", "profile", "manage"},
	}
	admin.request("POST", "/roles", values, 303)
	admin.request("POST", "/roles", values, 422)
	w := admin.request("GET", "/users", nil, 200)
	if !strings.Contains(w.Body.String(), "Stock operator") {
		t.Fatal("created role missing from role list")
	}
	admin.request("GET", "/roles/operator/edit", nil, 200)
	w = admin.request("GET", "/users/new", nil, 200)
	if !strings.Contains(w.Body.String(), `value="operator"`) {
		t.Fatal("custom role missing from account options")
	}
	admin.request(
		"POST",
		"/users",
		url.Values{
			"full_name": {"Operator"},
			"email":     {"operator@example.test"},
			"role":      {"operator"},
			"status":    {"active"},
			"password":  {testPassword},
		},
		303,
	)
	var id int64
	if err := db.QueryRow("SELECT id FROM users WHERE email='operator@example.test'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	raw, err := (identity.Identity{DB: db}).NewSession(testutil.SystemContext(), id)
	if err != nil {
		t.Fatal(err)
	}
	operator := &browser{
		t:       t,
		h:       newHandler(db),
		session: &http.Cookie{Name: "catalog_session", Value: raw},
		cookie:  &http.Cookie{Name: "catalog_csrf", Value: security.Digest("csrf:" + raw)},
	}
	operator.request("GET", "/products/new", nil, 200)
	operator.request("GET", "/users", nil, 403)
	values.Set("name", "Read-only operator")
	values["permissions"] = []string{"read", "profile"}
	admin.request("POST", "/roles/operator", values, 303)
	operator.request("GET", "/products/new", nil, 403)
	operator.request("GET", "/products", nil, 200)
	// Permission changes also apply to mutation authorization inside the transaction.
	if err := (identity.RBAC{DB: db}).SaveRole(
		testutil.SystemContext(),
		id,
		model.Role{Code: "other", Name: "Other", Permissions: []string{"read", "profile"}},
		true,
	); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("stale/non-admin role change allowed: %v", err)
	}
	admin.request("POST", "/roles/operator/delete", nil, 409)
	admin.request("POST", "/roles/admin/delete", nil, 409)
	admin.request(
		"POST",
		"/roles/admin",
		url.Values{"name": {"Administrator"}, "permissions": {"read", "profile"}},
		422,
	)
	values["permissions"] = []string{"read", "profile", "invented"}
	admin.request("POST", "/roles/operator", values, 422)
	values["permissions"] = []string{"read", "profile", "admin"}
	admin.request("POST", "/roles/operator", values, 303)
	operator.request("GET", "/users", nil, 200)
	// A custom role with admin permission can use the existing account service.
	operator.request(
		"POST",
		"/users",
		url.Values{
			"full_name": {"Other viewer"},
			"email":     {"other@example.test"},
			"role":      {"viewer"},
			"status":    {"active"},
			"password":  {testPassword},
		},
		303,
	)
	admin.request(
		"POST",
		"/users/"+strconv.FormatInt(id, 10),
		url.Values{
			"full_name": {"Operator"},
			"email":     {"operator@example.test"},
			"role":      {"viewer"},
			"status":    {"active"},
		},
		303,
	)
	admin.request("POST", "/roles/operator/delete", nil, 303)
	admin.request("GET", "/roles/operator/edit", nil, 404)
	admin.request("POST", "/roles/operator/delete", nil, 404)
	var count int
	if err := db.QueryRow("SELECT count(*) FROM roles WHERE code='operator'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("role was not deleted: %d %v", count, err)
	}
}

func TestRoleFormGroupsPermissionsByResource(t *testing.T) {
	db := testutil.Database(t)
	admin := authenticatedBrowser(t, db, "admin")
	// A custom resource is grouped without changing application code.
	if _, err := db.Exec(
		`INSERT INTO permissions(code,name,group_name) 
								VALUES('custom.records:read','View custom records','Custom records'),
								      ('custom.records:export','Export custom records','Custom records')`,
	); err != nil {
		t.Fatal(err)
	}
	w := admin.request("GET", "/roles/admin/edit", nil, 200)
	body := w.Body.String()
	for _, marker := range []string{
		"data-permission-group",
		"data-permission-select-all",
		"data-permission-count",
		"catalog.products",
		"custom.records",
		"max-h-[60vh]",
	} {
		if !strings.Contains(body, marker) {
			t.Fatalf("missing grouped UI: %s", marker)
		}
	}
	if strings.Count(body, `value="custom.records:read"`) != 1 || strings.Count(
		body,
		`value="custom.records:export"`,
	) != 1 {
		t.Fatal("permission choices missing/duplicated")
	}
	if !strings.Contains(body, `type="hidden" name="permissions" value="admin"`) {
		t.Fatal("protected admin grant not submitted")
	}
	// An invalid save retains the submitted selection in the grouped form.
	w = admin.request(
		"POST",
		"/roles",
		url.Values{"slug": {"bad role"}, "name": {"Example"}, "permissions": {"custom.records:export"}},
		422,
	)
	if !strings.Contains(w.Body.String(), `value="custom.records:export" data-permission-item`) {
		t.Fatal("validation response lost custom grant")
	}
}
