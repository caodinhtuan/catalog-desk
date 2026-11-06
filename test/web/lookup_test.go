package web_test

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"catalog-desk/internal/repository"
	"catalog-desk/test/testutil"
)

func TestBoundedLookupContractAndActionPermissions(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	if _, err := db.Exec(
		`INSERT INTO products(category_id,sku,name,price_vnd,status)
 				SELECT $1,
 				       'LOOKUP-'||lpad(n::text,5,'0'),
 				       'Lookup product '||n,
 				       100,
 				       CASE WHEN n=99 THEN 'inactive' ELSE 'active' END 
 				FROM generate_series(1,100) n`,
		f.Category,
	); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"UPDATE authorization_policy SET mode='granular'",
		"INSERT INTO role_permissions(role_code,permission_code) SELECT 'admin',permission_code FROM resource_permissions ON CONFLICT DO NOTHING",
		"INSERT INTO permissions(code,name,group_name) VALUES('sales.orders:*','All order actions','Sales')",
		"INSERT INTO roles(code,name) VALUES('lookup','Lookup'),('wildlookup','Wildcard lookup')",
		"INSERT INTO role_permissions(role_code,permission_code) VALUES('lookup','sales.orders:update'),('wildlookup','sales.orders:*')",
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := permissionBrowser(t, db, "lookup@example.test", "lookup")
	wild, _ := permissionBrowser(t, db, "wildlookup@example.test", "wildlookup")
	admin := authenticatedBrowser(t, db, "admin")
	const endpoint = "/lookups/order-update/products"
	parse := func(b *browser, path string) repository.LookupPage {
		t.Helper()
		w := b.request("GET", path, nil, 200)
		var p repository.LookupPage
		if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("lookup is cacheable")
		}
		return p
	}
	first := parse(b, endpoint)
	if len(first.Items) != 20 || !first.HasMore || first.NextCursor == "" {
		t.Fatalf("unbounded/broken first page: %+v", first)
	}
	seen := map[string]bool{}
	p := first
	for {
		if len(p.Items) > 20 {
			t.Fatal("page too large")
		}
		for _, i := range p.Items {
			if seen[i.ID] || i.Status != "active" {
				t.Fatal("duplicate/inactive item")
			}
			seen[i.ID] = true
		}
		if !p.HasMore {
			break
		}
		p = parse(b, endpoint+"?cursor="+url.QueryEscape(p.NextCursor))
	}
	if len(seen) != 101 {
		t.Fatalf("saw %d active products", len(seen))
	}
	last := parse(b, endpoint+"?q=LOOKUP-00100")
	if len(last.Items) != 1 {
		t.Fatal("cannot search beyond first page")
	}
	hydrated := parse(b, endpoint+"?ids="+last.Items[0].ID)
	if len(hydrated.Items) != 1 || hydrated.Items[0].ID != last.Items[0].ID {
		t.Fatal("hydrate failed")
	}
	if len(parse(b, endpoint+"?q=LOOKUP-00099").Items) != 0 {
		t.Fatal("inactive order choice leaked")
	}
	parse(wild, endpoint)
	b.request("GET", "/products", nil, 403)
	b.request("GET", "/lookups/inventory-read/products", nil, 403)
	b.request("GET", "/lookups/order-create/customers", nil, 403)
	b.request("GET", "/lookups/order-update/customers", nil, 404)
	for _, query := range []string{
		"limit=51",
		"limit=0",
		"cursor=broken",
		"q=" + strings.Repeat("x", 201),
		"ids=0",
		"ids=" + strings.Repeat("1,", 50) + "1",
		"permission=catalog.products:read",
		"q=x&cursor=" + first.NextCursor,
		"customer_id=1",
		"q=x&ids=1",
		"limit=20&limit=10",
	} {
		b.request("GET", endpoint+"?"+query, nil, 400)
	}
	empty := parse(b, endpoint+"?q=%25")
	if len(empty.Items) != 0 {
		t.Fatal("percent treated as wildcard")
	}
	// ID hydration always enforces customer ownership, independently of search.
	var otherCustomer int64
	if err := db.QueryRow(
		"INSERT INTO customers(email,full_name,status) VALUES('other@example.test','Other','active') RETURNING id",
	).
		Scan(&otherCustomer); err != nil {
		t.Fatal(err)
	}
	addressURL := "/lookups/order-create/customer_addresses?ids=" + strconv.FormatInt(f.Address, 10) + "&customer_id="
	if len(parse(admin, addressURL+strconv.FormatInt(otherCustomer, 10)).Items) != 0 {
		t.Fatal("cross-customer hydration")
	}
	if len(parse(admin, addressURL+strconv.FormatInt(f.Customer, 10)).Items) != 1 {
		t.Fatal("matching address missing")
	}
	admin.request("GET", "/lookups/order-create/customer_addresses", nil, 400)
	// Action rebinding is honored by Require, and revocation takes effect next request.
	if _, err := db.Exec(
		`UPDATE resource_permissions 
				SET permission_code='catalog.products:read' 
				WHERE resource_key='sales.orders' AND action_key='update'`,
	); err != nil {
		t.Fatal(err)
	}
	b.request("GET", endpoint, nil, 403)
	if _, err := db.Exec(
		"INSERT INTO role_permissions(role_code,permission_code) VALUES('lookup','catalog.products:read')",
	); err != nil {
		t.Fatal(err)
	}
	parse(b, endpoint)
	if _, err := db.Exec("UPDATE users SET is_active=false WHERE email='lookup@example.test'"); err != nil {
		t.Fatal(err)
	}
	b.request("GET", endpoint, nil, 303)
}

func TestCatalogReadLabelsPreserveLookupDependencies(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	for _, stmt := range []string{
		"UPDATE authorization_policy SET mode='granular'",
		"INSERT INTO roles(code,name) VALUES('product_reader','Product reader')",
		"INSERT INTO role_permissions(role_code,permission_code) VALUES('product_reader','catalog.products:read')",
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := permissionBrowser(t, db, "product-reader@example.test", "product_reader")
	for _, path := range []string{"/products", "/products/" + strconv.FormatInt(f.Product, 10)} {
		body := b.request("GET", path, nil, 200).Body.String()
		if !strings.Contains(body, "Coffee") {
			t.Fatal("business lookup dependency lost its label")
		}
	}
	b.request("GET", "/categories", nil, 403)
	b.request("GET", "/lookups/product-create/categories", nil, 403)
}
