package web_test

import (
	"database/sql"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"catalog-desk/test/testutil"
)

func TestLookupHTMLStaysBoundedAsDatasetGrows(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	b := authenticatedBrowser(t, db, "manager")
	var previous int
	bytesByPath, optionsByPath := map[string]int{}, map[string]int{}
	for _, size := range []int{1000, 10000} {
		insertLookupSizeDataset(t, db, f.Category, previous+1, size)
		previous = size
		assertLookupPagesStayBounded(t, b, size, bytesByPath, optionsByPath)
		assertLookupSelectionsSurviveValidation(t, db, b, f, size)
	}
}

func insertLookupSizeDataset(t *testing.T, db *sql.DB, categoryID int64, start, end int) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO products(category_id,sku,name,price_vnd,status)
				SELECT $1,'SIZE-'||n,'Size product '||n,100,'active'
				FROM generate_series($2::int,$3::int) n`,
		categoryID,
		start,
		end,
	); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO customers(email,full_name,status) SELECT 'size-customer-'||n||'@example.test','Size customer '||n,'active' FROM generate_series($1::int,$2::int) n`,
		`INSERT INTO customer_addresses(customer_id,recipient_name,phone,address_line,city) SELECT c.id,'Size recipient '||n,'123','Size address '||n,'HCM' FROM generate_series($1::int,$2::int) n JOIN customers c ON c.email='size-customer-'||n||'@example.test'`,
		`INSERT INTO categories(name) SELECT 'Size category '||n FROM generate_series($1::int,$2::int) n`,
		`INSERT INTO brands(name) SELECT 'Size brand '||n FROM generate_series($1::int,$2::int) n`,
		`INSERT INTO tags(name) SELECT 'Size tag '||n FROM generate_series($1::int,$2::int) n`,
		`INSERT INTO warehouses(code,name,status) SELECT 'SIZE-'||n,'Size warehouse '||n,'active' FROM generate_series($1::int,$2::int) n`,
	} {
		if _, err := db.Exec(statement, start, end); err != nil {
			t.Fatal(err)
		}
	}
}

func assertLookupPagesStayBounded(
	t *testing.T,
	b *browser,
	size int,
	bytesByPath, optionsByPath map[string]int,
) {
	t.Helper()
	for _, path := range []string{"/inventory", "/orders/new", "/orders", "/products/new", "/customer_addresses/new"} {
		body := b.request("GET", path, nil, 200).Body.String()
		options := strings.Count(body, "<option")
		if options > 90 || strings.Count(body, "data-tag-option") > 20 {
			t.Fatalf("%s unbounded initial options: %d", path, options)
		}
		assertLookupPageDoesNotGrow(t, path, body, options, bytesByPath, optionsByPath)
		bytesByPath[path], optionsByPath[path] = len(body), options
		t.Logf("generated rows/resource=%d path=%s HTML bytes=%d native options=%d", size, path, len(body), options)
	}
}

func assertLookupPageDoesNotGrow(t *testing.T, path, body string, options int, bytesByPath, optionsByPath map[string]int) {
	t.Helper()
	if before := optionsByPath[path]; before > 0 && options != before {
		t.Fatal("initial options grew with dataset", path)
	}
	if before := bytesByPath[path]; before > 0 && len(body) > before+200 {
		t.Fatal("initial HTML grew with dataset", path)
	}
}

func assertLookupSelectionsSurviveValidation(t *testing.T, db *sql.DB, b *browser, f testutil.Fixture, size int) {
	t.Helper()
	var productID int64
	if err := db.QueryRow("SELECT id FROM products WHERE sku=$1", fmt.Sprint("SIZE-", size)).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	w := b.request("GET", "/lookups/inventory-read/products?q=SIZE-"+strconv.Itoa(size), nil, 200)
	if len(w.Body.Bytes()) > 1000 {
		t.Fatal("oversized lookup response")
	}
	failed := b.request(
		"POST", "/inventory",
		url.Values{
			"warehouse_id": {strconv.FormatInt(f.Warehouse, 10)},
			"product_id":   {strconv.FormatInt(productID, 10)},
			"delta":        {"0"},
			"key":          {"size-check"},
		},
		422,
	).Body.String()
	if !strings.Contains(failed, fmt.Sprintf(`value="%d"`, productID)) || !strings.Contains(failed, fmt.Sprint("SIZE-", size)) {
		t.Fatal("422 lost remote selection")
	}
	assertOrderAddressSelectionSurvivesValidation(t, db, b, size)
}

func assertOrderAddressSelectionSurvivesValidation(t *testing.T, db *sql.DB, b *browser, size int) {
	t.Helper()
	var customer, address int64
	if err := db.QueryRow("SELECT id FROM customers WHERE email=$1", fmt.Sprintf("size-customer-%d@example.test", size)).Scan(&customer); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT id FROM customer_addresses WHERE customer_id=$1", customer).Scan(&address); err != nil {
		t.Fatal(err)
	}
	orderFailed := b.request("POST", "/orders", url.Values{
		"customer_id": {strconv.FormatInt(customer, 10)},
		"address_id":  {strconv.FormatInt(address, 10)},
	}, 422).Body.String()
	if !strings.Contains(orderFailed, fmt.Sprint("Size customer ", size)) || !strings.Contains(orderFailed, fmt.Sprint("Size address ", size)) {
		t.Fatal("order 422 lost selected remote customer/address")
	}
}
