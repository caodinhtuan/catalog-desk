package web_test

import (
	"fmt"
	"html"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"

	"catalog-desk/internal/repository"
	"catalog-desk/internal/web/shared"
	"catalog-desk/test/testutil"
)

func TestSortCyclePreservesFiltersAndIndependentRoleSorting(t *testing.T) {
	request := httptest.NewRequest("GET", "/brands?page=4&page_size=20&q=Coffee&sort=name&direction=desc", nil)
	p := shared.Page{PageSize: 20, Locale: "en"}
	shared.InitSort(&p, request, repository.CatalogSortColumns("brands"))
	for _, expected := range []string{"", "asc", "desc", ""} {
		header := p.SortHeader("name", "Name")
		next, err := url.Parse(header.URL)
		if err != nil {
			t.Fatal(err)
		}
		values := next.Query()
		if values.Get("direction") != expected || values.Get("page") != "" ||
			values.Get("page_size") != "20" || values.Get("q") != "Coffee" {
			t.Fatalf("cycle %s: %s", expected, header.URL)
		}
		shared.InitSort(
			&p,
			httptest.NewRequest("GET", "/brands"+header.URL, nil),
			repository.CatalogSortColumns("brands"),
		)
	}
	p.SortQuery = url.Values{
		"q":              {"Coffee"},
		"sort":           {"name"},
		"direction":      {"asc"},
		"role_sort":      {"name"},
		"role_direction": {"desc"},
	}
	p.Sorting = repository.Sort{Column: "name", Direction: "asc"}
	p.RoleSorting = repository.Sort{Column: "name", Direction: "desc"}
	roleURL, _ := url.Parse(p.RoleSortHeader("name", "Role").URL)
	if roleURL.Query().Get("role_sort") != "" || roleURL.Query().Get("sort") != "name" ||
		roleURL.Query().Get("direction") != "asc" {
		t.Fatal("role sort clear changed user sort")
	}
}

func TestCatalogSortLinksPaginationAndAccess(t *testing.T) {
	db := testutil.Database(t)
	for n := 31; n > 0; n-- {
		if _, err := db.Exec(
			"INSERT INTO brands(name) VALUES($1)", fmt.Sprintf("Sort brand %03d", n),
		); err != nil {
			t.Fatal(err)
		}
	}
	b := authenticatedBrowser(t, db, "admin")
	body := b.request(
		"GET",
		"/brands?q=Sort+brand&sort=name&direction=asc&page_size=10", nil, 200,
	).Body.String()
	if strings.Index(body, "Sort brand 001") < 0 || strings.Index(body, "Sort brand 001") > strings.Index(
		body,
		"Sort brand 010",
	) {
		t.Fatal("catalog rows are not sorted globally")
	}
	decoded := html.UnescapeString(body)
	if !strings.Contains(decoded, `aria-sort="ascending"`) || !strings.Contains(
		decoded,
		`direction=desc`,
	) || !strings.Contains(decoded, "direction=asc&page=2&page_size=10&q=Sort+brand&sort=name") {
		t.Fatal("sort state missing from headers/pagination")
	}
	for _, path := range []string{
		"/brands?sort=name&direction=desc",
		"/brands?sort=id&direction=asc",
		"/brands?sort=name%3BDROP+TABLE+users&direction=desc",
	} {
		b.request("GET", path, nil, 200)
	}
	none := b.request("GET", "/brands?q=Sort+brand&page_size=10", nil, 200).Body.String()
	if strings.Contains(none, `aria-sort="ascending"`) || strings.Contains(none, `aria-sort="descending"`) {
		t.Fatal("none state still shows an active sort")
	}
	// A filter form must retain sorting while resetting page.
	if !strings.Contains(body, `name="sort" value="name"`) ||
		!strings.Contains(body, `name="direction" value="asc"`) {
		t.Fatal("filter form drops sort")
	}
	if _, err := db.Exec(`INSERT INTO roles(code,name) VALUES('no_read','No catalog access')`); err != nil {
		t.Fatal(err)
	}
	restricted := authenticatedBrowser(t, db, "no_read")
	restricted.request("GET", "/brands?sort=name&direction=asc", nil, 403)
}

func TestOtherListSortHeadersAndFilters(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	b := authenticatedBrowser(t, db, "admin")
	for _, path := range []string{
		"/orders?status=draft&sort=total&direction=asc&page_size=20",
		fmt.Sprintf("/inventory?warehouse_id=%d&sort=quantity&direction=desc&page_size=20", f.Warehouse),
		"/users?q=Admin&sort=name&direction=asc&role_sort=members&role_direction=desc",
		"/permissions?q=catalog&sort=roles&direction=desc",
	} {
		body := b.request("GET", path, nil, 200).Body.String()
		if !strings.Contains(body, `data-sort-link`) || !strings.Contains(body, `aria-sort=`) {
			t.Fatalf("sort headers missing: %s", path)
		}
		if !strings.Contains(body, `name="direction"`) {
			t.Fatalf("filter/adjustment form drops sorting: %s", path)
		}
	}
	body := b.request(
		"GET",
		"/orders?status=draft&sort=total&direction=asc&page=3&page_size=20",
		nil,
		200,
	).Body.String()
	if !strings.Contains(html.UnescapeString(body), "direction=desc&page_size=20&sort=total&status=draft") {
		t.Fatal("order header drops filter or keeps old page")
	}
	// A validation response keeps sort metadata and current stock filters.
	response := b.request(
		"POST",
		"/inventory",
		url.Values{
			"warehouse_id": {fmt.Sprint(f.Warehouse)},
			"product_id":   {fmt.Sprint(f.Product)},
			"delta":        {"0"},
			"key":          {"sort-invalid"},
			"sort":         {"quantity"},
			"direction":    {"desc"},
			"page_size":    {"20"},
		},
		422,
	)
	if !strings.Contains(response.Body.String(), `aria-sort="descending"`) || !strings.Contains(
		response.Body.String(),
		`name="sort" value="quantity"`,
	) {
		t.Fatal("422 dropped inventory sorting")
	}
}

func TestSortableTablesBrowser(t *testing.T) {
	if os.Getenv("TABLE_SORT_BROWSER") != "1" {
		t.Skip("set TABLE_SORT_BROWSER=1 for Chrome table sorting acceptance")
	}
	db := testutil.Database(t)
	testutil.Seed(t, db)
	if _, err := db.Exec(
		`INSERT INTO brands(name)
				SELECT 'Sort brand '||lpad(n::text,3,'0')
				FROM generate_series(41,1,-1) n;
                INSERT INTO brands(name) SELECT 'Jump brand '||lpad(n::text,4,'0') FROM generate_series(1,1001) n;
                INSERT INTO products(category_id,sku,name,price_vnd,status)
                SELECT (SELECT category_id FROM products ORDER BY id LIMIT 1),'PAGER-'||n,'Pager product '||n,n*10,'active' 
						FROM generate_series(1,28) n;
				INSERT INTO inventory_balances(warehouse_id,product_id,quantity)
				SELECT w.id,p.id,p.id*10
				FROM warehouses w
				CROSS JOIN products p`,
	); err != nil {
		t.Fatal(err)
	}
	b := authenticatedBrowser(t, db, "admin")
	server := httptest.NewServer(b.h)
	defer server.Close()
	cmd := exec.Command("node", "../browser/sorting.mjs")
	cmd.Env = append(
		os.Environ(),
		"SORT_BASE="+server.URL,
		"SORT_SESSION="+b.session.Value,
		"SORT_CSRF="+b.cookie.Value,
		"SORT_CHROME_PROFILE="+t.TempDir(),
	)
	output, err := cmd.CombinedOutput()
	t.Log(string(output))
	if err != nil {
		t.Fatal(err)
	}
}

func TestPaginationPagesAreBoundedAndKeepQueryState(t *testing.T) {
	p := shared.Page{
		Total:      1000000,
		PageNumber: 500,
		PageSize:   10,
		Query:      "Coffee",
		PaginationFilters: map[string]string{
			"sort":      "name",
			"direction": "desc"},
	}
	pages := p.PaginationPages()
	if len(pages) > 7 {
		t.Fatal("page control expands with dataset size")
	}
	assertPaginationLinksKeepQueryState(t, pages)
	p.Total = 0
	unknown := p.PaginationPages()
	if len(unknown) != 1 || unknown[0].Number != 500 || !unknown[0].Current {
		t.Fatal("unknown total invented page counts")
	}
}

func assertPaginationLinksKeepQueryState(t *testing.T, pages []shared.PaginationPage) {
	t.Helper()
	current := 0
	gaps := 0
	for _, page := range pages {
		if page.Gap {
			gaps++
			continue
		}
		if page.Current {
			current++
			if page.Number != 500 {
				t.Fatal("wrong active page")
			}
		}
		link, err := url.Parse(page.URL)
		if err != nil {
			t.Fatal(err)
		}
		query := link.Query()
		if query.Get("sort") != "name" || query.Get("direction") != "desc" || query.Get("q") != "Coffee" ||
			query.Get("page_size") != "10" {
			t.Fatal("numbered page link lost query state")
		}
	}
	if current != 1 || gaps != 2 {
		t.Fatal("page window lacks active page or bounded gaps")
	}
}
