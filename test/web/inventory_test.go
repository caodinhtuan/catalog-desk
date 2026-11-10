package web_test

import (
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
	table := func(body string) string {
		t.Helper()
		_, result, ok := strings.Cut(body, "data-inventory-results")
		if !ok {
			t.Fatal("missing results region")
		}
		return strings.Split(result, "</table>")[0]
	}
	body := viewer.request("GET", "/inventory?"+scope.Encode(), nil, 200).Body.String()
	stock := table(body)
	if !strings.Contains(stock, "COF-001") || strings.Contains(stock, "FILTER-SKU") || strings.Contains(
		stock,
		"FILTER-WH",
	) {
		t.Fatal("combined filter leaked unrelated balances")
	}
	if strings.Contains(body, "data-inventory-adjust") {
		t.Fatal("viewer received adjustment form")
	}
	onlyWarehouse := viewer.request("GET", "/inventory?warehouse_id="+scope.Get("warehouse_id"), nil, 200)
	if stock = table(onlyWarehouse.Body.String()); !strings.Contains(stock, "FILTER-SKU") || strings.Contains(
		stock,
		"FILTER-WH",
	) {
		t.Fatal("warehouse filter incorrect")
	}
	onlyProduct := viewer.request("GET", "/inventory?product_id="+scope.Get("product_id"), nil, 200)
	if stock = table(onlyProduct.Body.String()); !strings.Contains(stock, "FILTER-WH") || strings.Contains(
		stock,
		"FILTER-SKU",
	) {
		t.Fatal("product filter incorrect")
	}
	empty := viewer.request(
		"GET",
		"/inventory?warehouse_id="+strconv.FormatInt(
			secondWarehouse,
			10,
		)+"&product_id="+strconv.FormatInt(secondProduct, 10),
		nil,
		200,
	)
	if !strings.Contains(table(empty.Body.String()), "No inventory balances match these filters.") {
		t.Fatal("missing filtered empty state")
	}
	for _, query := range []string{
		"warehouse_id=-1",
		"product_id=oops",
		"warehouse_id=0",
		"product_id=9223372036854775808",
	} {
		viewer.request("GET", "/inventory?"+query, nil, 400)
	}
	invalid := url.Values{
		"warehouse_id": scope["warehouse_id"],
		"product_id":   scope["product_id"],
		"delta":        {"-99"},
		"key":          {"inventory-filter-failed-adjustment"},
	}
	failed := manager.request("POST", "/inventory", invalid, 422)
	if stock = table(failed.Body.String()); !strings.Contains(stock, "COF-001") || strings.Contains(
		stock,
		"FILTER-SKU",
	) || strings.Contains(stock, "FILTER-WH") {
		t.Fatal("failed adjustment lost scope")
	}
}

func TestInventoryPaginationBeyond200Balances(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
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
	viewer := authenticatedBrowser(t, db, "viewer")
	seen := map[string]bool{}
	path := "/inventory?page_size=50&warehouse_id=" + strconv.FormatInt(f.Warehouse, 10)
	nextLink := regexp.MustCompile(`class="pagination-number pagination-secondary"[^>]*href="([^"]+)"[^>]*>([0-9]+)</a>`)
	sku := regexp.MustCompile(`<td class="text-xs text-slate-400">([^<]+)</td>`)
	for page := 1; page <= 10; page++ {
		body := viewer.request("GET", path, nil, 200).Body.String()
		_, table, _ := strings.Cut(body, "data-inventory-results")
		rows := sku.FindAllStringSubmatch(table, -1)
		if len(rows) > 50 {
			t.Fatal("page exceeds size")
		}
		for _, row := range rows {
			if seen[row[1]] {
				t.Fatal("duplicate balance: " + row[1])
			}
			seen[row[1]] = true
		}
		next := ""
		for _, link := range nextLink.FindAllStringSubmatch(table, -1) {
			if link[2] == strconv.Itoa(page+1) {
				next = link[1]
				break
			}
		}
		if next == "" {
			break
		}
		path = "/inventory" + html.UnescapeString(next)
		if !strings.Contains(path, "warehouse_id=") || !strings.Contains(path, "page_size=50") {
			t.Fatal("pagination lost filters")
		}
	}
	if len(seen) != 239 {
		t.Fatalf("saw %d balances; want 239", len(seen))
	}
	empty := viewer.request("GET", "/inventory?page=999&page_size=50", nil, 200).Body.String()
	if !strings.Contains(empty, "No inventory balances match these filters.") {
		t.Fatal("out of range not empty")
	}
	if nextLink.MatchString(empty) {
		t.Fatal("empty page has next")
	}
	// Repository filters must also apply outside the first page.
	filtered := viewer.request(
		"GET",
		"/inventory?page=2&page_size=10&product_id="+strconv.FormatInt(f.Product, 10),
		nil,
		200,
	).Body.String()
	_, table, _ := strings.Cut(filtered, "data-inventory-results")
	if len(sku.FindAllStringSubmatch(table, -1)) != 0 {
		t.Fatal("product filter broadened on page 2")
	}
}
