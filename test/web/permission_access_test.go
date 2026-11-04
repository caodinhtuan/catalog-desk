package web_test

import (
	"database/sql"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"catalog-desk/internal/modules/identity"
	"catalog-desk/internal/security"
	"catalog-desk/test/testutil"
)

func permissionBrowser(t *testing.T, db *sql.DB, email, role string) (*browser, int64) {
	t.Helper()
	var id int64
	if err := db.QueryRow(
		"INSERT INTO users(full_name,email,password_hash,role) VALUES($1,$1,'unused',$2) RETURNING id",
		email,
		role,
	).Scan(&id); err != nil {
		t.Fatal(err)
	}
	raw, err := (identity.Identity{DB: db}).NewSession(testutil.SystemContext(), id)
	if err != nil {
		t.Fatal(err)
	}
	return &browser{
		t:       t,
		h:       newHandler(db),
		session: &http.Cookie{Name: "catalog_session", Value: raw},
		cookie:  &http.Cookie{Name: "catalog_csrf", Value: security.Digest("csrf:" + raw)},
	}, id
}

func TestPermissionOnlyAccessIgnoresRoleNamesAndAppliesToAllRecords(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	for _, stmt := range []string{
		"UPDATE authorization_policy SET mode='granular'",
		"INSERT INTO roles(code,name) VALUES('director','Director'),('intern','Intern')",
		`INSERT INTO role_permissions(role_code,permission_code) 
			VALUES('director','catalog.products:read'),
			      ('intern','catalog.products:read')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := permissionBrowser(t, db, "director@example.test", "director")
	b, _ := permissionBrowser(t, db, "intern@example.test", "intern")
	path := "/products/" + strconv.FormatInt(f.Product, 10)
	for _, user := range []*browser{a, b} {
		user.request("GET", path, nil, 200)
		user.request("POST", path+"/delete", nil, 403)
	}
	if _, err := db.Exec(
		`INSERT INTO role_permissions(role_code,permission_code) 
					VALUES('intern','catalog.products:delete'),
					      ('intern','catalog.products:update')`,
	); err != nil {
		t.Fatal(err)
	}
	// A role called director gains no implicit privileges, while intern's explicit grant works.
	if strings.Contains(a.request("GET", path, nil, 200).Body.String(), `href="`+path+`/edit"`) {
		t.Fatal("role-name bypass")
	}
	if !strings.Contains(b.request("GET", path, nil, 200).Body.String(), `href="`+path+`/edit"`) {
		t.Fatal("explicit permission missing from UI")
	}
	if _, err := db.Exec(
		"DELETE FROM role_permissions WHERE role_code='intern' AND permission_code='catalog.products:delete'",
	); err != nil {
		t.Fatal(err)
	}
	b.request("POST", path+"/delete", nil, 403)
	if _, err := db.Exec(
		`INSERT INTO role_permissions(role_code,permission_code) 
				SELECT 'admin',permission_code 
				FROM resource_permissions 
				ON CONFLICT DO NOTHING`,
	); err != nil {
		t.Fatal(err)
	}
	admin := authenticatedBrowser(t, db, "admin")
	body := admin.request("GET", "/users", nil, 200).Body.String()
	if strings.Contains(body, `href="/data-access"`) {
		t.Fatal("removed menu still present")
	}
	admin.request("GET", "/data-access", nil, 404)
	admin.request("POST", "/data-access/catalog.products/"+strconv.FormatInt(f.Product, 10), url.Values{}, 404)
	body = admin.request("GET", "/roles/director/edit", nil, 200).Body.String()
	if strings.Contains(body, `name="scope[`) {
		t.Fatal("scope editor still present")
	}
}
