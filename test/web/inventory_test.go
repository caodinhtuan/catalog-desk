package web_test

import (
	"database/sql"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"catalog-desk/test/testutil"
)

func TestInventoryModuleAdjustmentHTTP(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	manager := authenticatedBrowser(t, db, "manager")
	viewer := authenticatedBrowser(t, db, "viewer")
	values := url.Values{
		"warehouse_id": {strconv.FormatInt(f.Warehouse, 10)},
		"product_id":   {strconv.FormatInt(f.Product, 10)},
		"delta":        {"5"}, "key": {"inventory-http-initial-key"}, "page_size": {"50"},
	}
	viewer.request("POST", "/inventory", values, 403)
	assert := func(quantity, movements int) {
		t.Helper()
		var gotQuantity, gotMovements int
		err := db.QueryRow(
			`SELECT COALESCE((SELECT quantity FROM inventory_balances WHERE warehouse_id=$1 AND product_id=$2),0),
       				(SELECT count(*) FROM inventory_movements WHERE warehouse_id=$1 AND product_id=$2)`,
			f.Warehouse,
			f.Product,
		).Scan(&gotQuantity, &gotMovements)
		if err != nil || gotQuantity != quantity || gotMovements != movements {
			t.Fatalf("stock=%d movements=%d; want %d/%d; err=%v", gotQuantity, gotMovements, quantity, movements, err)
		}
	}
	assert(0, 0)
	for range 2 {
		w := manager.request("POST", "/inventory", values, 303)
		target, parseErr := url.Parse(w.Header().Get("Location"))
		if parseErr != nil || target.Path != "/inventory" || target.Query().Get("notice") != "adjusted" ||
			target.Query().Get("page") != "" || target.Query().Get("page_size") != "50" ||
			target.Query().Get("warehouse_id") != values.Get("warehouse_id") ||
			target.Query().Get("product_id") != values.Get("product_id") {
			t.Fatal("adjustment redirect changed")
		}
		assert(5, 1)
	}
	values.Set("delta", "6")
	w := manager.request("POST", "/inventory", values, 422)
	if !strings.Contains(w.Body.String(), "This request key was already used for a different adjustment.") {
		t.Fatal("retry conflict not visible")
	}
	assert(5, 1)
	values.Set("key", "inventory-http-negative-key")
	values.Set("delta", "-6")
	manager.request("POST", "/inventory", values, 422)
	assert(5, 1)
	values.Set("delta", "-2")
	manager.request("POST", "/inventory", values, 303)
	assert(3, 2)
	w = manager.request("GET", "/inventory", nil, 200)
	if !strings.Contains(w.Body.String(), "COF-001") {
		t.Fatal("inventory page lost balance row")
	}
}

func TestInventoryFiltersAndAdjustmentScope(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	manager := authenticatedBrowser(t, db, "manager")
	viewer := authenticatedBrowser(t, db, "viewer")
	var secondWarehouse, secondProduct int64
	if err := db.QueryRow(
		"INSERT INTO warehouses(code,name,status) VALUES('FILTER-WH','Filter warehouse','active') RETURNING id",
	).
		Scan(&secondWarehouse); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(
		`INSERT INTO products(sku,name,price_vnd,status,category_id) 
				SELECT 'FILTER-SKU','Filter product',100,'active',category_id 
				FROM products
				WHERE id=$1 RETURNING id`,
		f.Product,
	).Scan(&secondProduct); err != nil {
		t.Fatal(err)
	}
	for _, ids := range [][2]int64{
		{f.Warehouse, f.Product},
		{secondWarehouse, f.Product},
		{f.Warehouse, secondProduct},
	} {
		if _, err := db.Exec(
			"INSERT INTO inventory_balances(warehouse_id,product_id,quantity) VALUES($1,$2,7)",
			ids[0],
			ids[1],
		); err != nil {
			t.Fatal(err)
		}
	}
	scope := url.Values{
		"warehouse_id": {strconv.FormatInt(f.Warehouse, 10)},
		"product_id":   {strconv.FormatInt(f.Product, 10)},
	}
	assertInventoryFilterResults(t, viewer, scope, secondWarehouse, secondProduct)
	assertInvalidInventoryFilters(t, viewer)
	assertFailedAdjustmentKeepsInventoryScope(t, manager, scope)
}

func inventoryResultsTable(t *testing.T, body string) string {
	t.Helper()
	_, result, ok := strings.Cut(body, "data-inventory-results")
	if !ok {
		t.Fatal("missing results region")
	}
	return strings.Split(result, "</table>")[0]
}

func assertInventoryFilterResults(t *testing.T, viewer *browser, scope url.Values, secondWarehouse, secondProduct int64) {
	t.Helper()
	body := viewer.request("GET", "/inventory?"+scope.Encode(), nil, 200).Body.String()
	assertInventoryTableFilter(t, inventoryResultsTable(t, body), "COF-001", "FILTER-SKU", "FILTER-WH", "combined filter")
	if strings.Contains(body, "data-inventory-adjust") {
		t.Fatal("viewer received adjustment form")
	}
	warehouse := viewer.request("GET", "/inventory?warehouse_id="+scope.Get("warehouse_id"), nil, 200)
	assertInventoryTableFilter(t, inventoryResultsTable(t, warehouse.Body.String()), "FILTER-SKU", "FILTER-WH", "", "warehouse filter")
	product := viewer.request("GET", "/inventory?product_id="+scope.Get("product_id"), nil, 200)
	assertInventoryTableFilter(t, inventoryResultsTable(t, product.Body.String()), "FILTER-WH", "FILTER-SKU", "", "product filter")
	empty := viewer.request(
		"GET",
		"/inventory?warehouse_id="+strconv.FormatInt(secondWarehouse, 10)+"&product_id="+strconv.FormatInt(secondProduct, 10),
		nil,
		200,
	)
	if !strings.Contains(inventoryResultsTable(t, empty.Body.String()), "No inventory balances match these filters.") {
		t.Fatal("missing filtered empty state")
	}
}

func assertInventoryTableFilter(t *testing.T, body, included, excludedA, excludedB, label string) {
	t.Helper()
	if !strings.Contains(body, included) || strings.Contains(body, excludedA) ||
		(excludedB != "" && strings.Contains(body, excludedB)) {
		t.Fatalf("%s returned unrelated balances", label)
	}
}

func assertInvalidInventoryFilters(t *testing.T, viewer *browser) {
	t.Helper()
	for _, query := range []string{
		"warehouse_id=-1", "product_id=oops", "warehouse_id=0", "product_id=9223372036854775808",
	} {
		viewer.request("GET", "/inventory?"+query, nil, 400)
	}
}

func assertFailedAdjustmentKeepsInventoryScope(t *testing.T, manager *browser, scope url.Values) {
	t.Helper()
	invalid := url.Values{
		"warehouse_id": scope["warehouse_id"],
		"product_id":   scope["product_id"],
		"delta":        {"-99"},
		"key":          {"inventory-filter-failed-adjustment"},
	}
	failed := manager.request("POST", "/inventory", invalid, 422)
	assertInventoryTableFilter(t, inventoryResultsTable(t, failed.Body.String()), "COF-001", "FILTER-SKU", "FILTER-WH", "failed adjustment")
}

func TestInventoryPaginationBeyond200Balances(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	insertPagedInventoryFixture(t, db, f)
	viewer := authenticatedBrowser(t, db, "viewer")
	seen := collectPagedInventorySKUs(t, viewer, f.Warehouse)
	if len(seen) != 239 {
		t.Fatalf("saw %d balances; want 239", len(seen))
	}
	assertOutOfRangeInventoryPage(t, viewer)
	assertInventoryProductFilterBeyondFirstPage(t, viewer, f.Product)
}

func insertPagedInventoryFixture(t *testing.T, db *sql.DB, f testutil.Fixture) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO products(category_id,sku,name,price_vnd,status)
 SELECT $1,'PAGE-'||lpad(n::text,4,'0'),'Page product '||n,100,'active' FROM generate_series(1,237) n`, f.Category,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		`INSERT INTO inventory_balances(warehouse_id,product_id,quantity)
 SELECT $1,id,7 FROM products`, f.Warehouse,
	); err != nil {
		t.Fatal(err)
	}
}

var inventoryNextPageLink = regexp.MustCompile(`class="pagination-number pagination-secondary"[^>]*href="([^"]+)"[^>]*>([0-9]+)</a>`)
var inventorySKUCell = regexp.MustCompile(`<td class="text-xs text-slate-400">([^<]+)</td>`)

func collectPagedInventorySKUs(t *testing.T, viewer *browser, warehouseID int64) map[string]bool {
	t.Helper()
	seen := map[string]bool{}
	path := "/inventory?page_size=50&warehouse_id=" + strconv.FormatInt(warehouseID, 10)
	for page := 1; page <= 10; page++ {
		next := readInventoryPage(t, viewer, path, page, seen)
		if next == "" {
			break
		}
		path = "/inventory" + html.UnescapeString(next)
		if !strings.Contains(path, "warehouse_id=") || !strings.Contains(path, "page_size=50") {
			t.Fatal("pagination lost filters")
		}
	}
	return seen
}

func readInventoryPage(
	t *testing.T,
	viewer *browser,
	path string,
	page int,
	seen map[string]bool,
) string {
	t.Helper()
	body := viewer.request("GET", path, nil, 200).Body.String()
	_, table, _ := strings.Cut(body, "data-inventory-results")
	rows := inventorySKUCell.FindAllStringSubmatch(table, -1)
	if len(rows) > 50 {
		t.Fatal("page exceeds size")
	}
	for _, row := range rows {
		if seen[row[1]] {
			t.Fatal("duplicate balance: " + row[1])
		}
		seen[row[1]] = true
	}
	return nextInventoryPage(inventoryNextPageLink, table, page)
}

func nextInventoryPage(nextLink *regexp.Regexp, table string, page int) string {
	for _, link := range nextLink.FindAllStringSubmatch(table, -1) {
		if link[2] == strconv.Itoa(page+1) {
			return link[1]
		}
	}
	return ""
}

func assertOutOfRangeInventoryPage(t *testing.T, viewer *browser) {
	t.Helper()
	empty := viewer.request("GET", "/inventory?page=999&page_size=50", nil, 200).Body.String()
	if !strings.Contains(empty, "No inventory balances match these filters.") {
		t.Fatal("out of range not empty")
	}
	if inventoryNextPageLink.MatchString(empty) {
		t.Fatal("empty page has next")
	}
}

func assertInventoryProductFilterBeyondFirstPage(t *testing.T, viewer *browser, productID int64) {
	t.Helper()
	// Repository filters must also apply outside the first page.
	filtered := viewer.request(
		"GET",
		"/inventory?page=2&page_size=10&product_id="+strconv.FormatInt(productID, 10),
		nil,
		200,
	).Body.String()
	_, table, _ := strings.Cut(filtered, "data-inventory-results")
	if len(inventorySKUCell.FindAllStringSubmatch(table, -1)) != 0 {
		t.Fatal("product filter broadened on page 2")
	}
}
