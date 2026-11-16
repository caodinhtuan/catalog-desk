package web_test

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"catalog-desk/internal/model"
	"catalog-desk/internal/modules/orders"
	"catalog-desk/test/testutil"
)

func TestEffectiveCatalogButtonsUsePermissionForAllRecords(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	for _, stmt := range []string{
		"INSERT INTO roles(code,name) VALUES('product_editor','Product editor')",
		`INSERT INTO role_permissions(role_code,permission_code) 
			VALUES('product_editor','catalog.products:read'),
			      ('product_editor','catalog.products:update')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := permissionBrowser(t, db, "scoped-ui@example.test", "product_editor")
	var other int64
	if err := db.QueryRow(
		`INSERT INTO products(category_id,sku,name,price_vnd,status)
				VALUES($1,'OTHER-UI','Other product',10,'active') 
				RETURNING id`,
		f.Category,
	).Scan(&other); err != nil {
		t.Fatal(err)
	}
	body := b.request("GET", "/products", nil, 200).Body.String()
	if !strings.Contains(body, fmt.Sprintf(`href="/products/%d/edit"`, f.Product)) || !strings.Contains(
		body,
		fmt.Sprintf(`href="/products/%d/edit"`, other),
	) {
		t.Fatal("read-all widened update-own UI or own edit hidden")
	}
	for _, link := range []string{
		`href="/products/new"`,
		`href="/orders"`,
		`href="/inventory"`,
		`href="/profile"`,
		`href="/users"`,
	} {
		if strings.Contains(body, link) {
			t.Fatalf("unauthorized link %s", link)
		}
	}
	b.request("GET", fmt.Sprintf("/products/%d/edit", other), nil, 200)
	detail := b.request("GET", fmt.Sprintf("/products/%d", f.Product), nil, 200).Body.String()
	if !strings.Contains(detail, fmt.Sprintf(`href="/products/%d/edit"`, f.Product)) {
		t.Fatal("own detail edit hidden without legacy manage")
	}
	b.request("GET", "/access", nil, 303)
}

func TestOrderActionsSeparateCapabilities(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	for _, stmt := range []string{
		`INSERT INTO roles(code,name) VALUES('order_reviewer','Order reviewer')`,
		`INSERT INTO role_permissions(role_code,permission_code) 
			VALUES('order_reviewer','sales.orders:read'),
				('order_reviewer','sales.orders:confirm')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := permissionBrowser(t, db, "order-review-ui@example.test", "order_reviewer")
	service := orders.Service{DB: db}
	order, err := service.CreateDraft(
		testutil.SystemContext(),
		model.Draft{CustomerID: f.Customer, WarehouseID: f.Warehouse, AddressID: f.Address},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err = service.SetItem(testutil.SystemContext(), order, f.Product, 1); err != nil {
		t.Fatal(err)
	}
	path := "/orders/" + strconv.FormatInt(order, 10)
	body := b.request("GET", path, nil, 200).Body.String()
	body = b.request("GET", path, nil, 200).Body.String()
	if !strings.Contains(body, `action="`+path+`/confirm"`) || strings.Contains(
		body,
		`action="`+path+`/cancel"`,
	) || strings.Contains(body, `data-order-quantity`) {
		t.Fatal("confirm-only UI not independent")
	}
}

func TestAuthenticatedLandingHandlesMissingDashboardAndNoGrants(t *testing.T) {
	db := testutil.Database(t)
	if _, err := db.Exec(`INSERT INTO roles(code,name) 
								VALUES('no_access','No access'),('inventory_reader','Inventory reader')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO role_permissions(role_code,permission_code) 
								VALUES('inventory_reader','inventory.stock:read')`); err != nil {
		t.Fatal(err)
	}
	reader, _ := permissionBrowser(t, db, "inventory-landing@example.test", "inventory_reader")
	w := reader.request("GET", "/access", nil, 303)
	if w.Header().Get("Location") != "/inventory" {
		t.Fatal("landing ignored accessible resource")
	}
	empty, _ := permissionBrowser(t, db, "no-access@example.test", "no_access")
	body := empty.request("GET", "/access", nil, 200).Body.String()
	if !strings.Contains(body, "Your account has no accessible pages.") || !strings.Contains(body, `action="/logout"`) {
		t.Fatal("empty access page missing explanation/logout")
	}
	empty.request("POST", "/authorization/cutover", url.Values{"confirmation": {"CUTOVER"}}, 403)
}

func TestRoleEditorExplainsWildcardEffectiveActions(t *testing.T) {
	db := testutil.Database(t)
	if _, err := db.Exec(
		`INSERT INTO permissions(code,name,group_name) 
				VALUES('catalog.products:*','All product actions','Products')
			 	ON CONFLICT DO NOTHING`,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		`INSERT INTO roles(code,name) VALUES('wildcard_preview','Wildcard preview'); 
				INSERT INTO role_permissions(role_code,permission_code) VALUES('wildcard_preview','catalog.products:*')`,
	); err != nil {
		t.Fatal(err)
	}
	admin := authenticatedBrowser(t, db, "admin")
	body := admin.request("GET", "/roles/wildcard_preview/edit", nil, 200).Body.String()
	_, projection, ok := strings.Cut(body, "data-effective-actions")
	if !ok {
		t.Fatal("effective action projection missing")
	}
	projection = strings.SplitN(projection, "</details>", 2)[0]
	for _, marker := range []string{
		"catalog.products:read",
		"catalog.products:update",
		"catalog.products:delete",
		"catalog.products:*",
	} {
		if !strings.Contains(projection, marker) {
			t.Fatalf("wildcard projection missing %s", marker)
		}
	}
	if strings.Contains(projection, "sales.orders:cancel") {
		t.Fatal("wildcard escaped its resource")
	}
}
