package web_test

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"catalog-desk/internal/web/shared"
	"catalog-desk/test/testutil"
)

func TestPageChooserIsBounded(t *testing.T) {
	for _, tc := range []struct{ total, size, last, choices int }{
		{0, 10, 1, 1},
		{41, 10, 5, 5},
		{1000, 10, 100, 100},
		{1001, 10, 101, 0},
	} {
		p := shared.Page{Total: tc.total, PageSize: tc.size}
		if p.TotalPages() != tc.last || len(p.PageChoices()) != tc.choices {
			t.Fatalf("%+v: last=%d choices=%d", tc, p.TotalPages(), len(p.PageChoices()))
		}
	}
}

func TestFirstLastAndJumpPageKeepFiltersAndSort(t *testing.T) {
	db := testutil.Database(t)
	if _, err := db.Exec(`INSERT INTO brands(name) SELECT 'Jump brand '||lpad(n::text,3,'0') FROM generate_series(1,41) n`); err != nil {
		t.Fatal(err)
	}
	b := authenticatedBrowser(t, db, "admin")
	body := b.request("GET", "/brands?q=Jump+brand&sort=name&direction=asc&page_size=10", nil, 200).Body.String()
	last := regexp.MustCompile(`href="([^"]+)"[^>]*aria-label=['"]Last page['"]`).FindStringSubmatch(body)
	if last == nil {
		t.Fatal("Last link missing")
	}
	target, err := url.Parse(html.UnescapeString(last[1]))
	if err != nil {
		t.Fatal(err)
	}
	q := target.Query()
	if q.Get("page") != "5" || q.Get("q") != "Jump brand" || q.Get("sort") != "name" ||
		q.Get("direction") != "asc" || q.Get("page_size") != "10" {
		t.Fatalf("wrong last page: %s", target)
	}
	if !strings.Contains(body, `data-page-number`) || !strings.Contains(body, `aria-label='First page'`) {
		t.Fatal("page chooser or First control missing")
	}
	lastBody := b.request("GET", "/brands"+target.String(), nil, 200).Body.String()
	if !strings.Contains(lastBody, "Jump brand 041") || !strings.Contains(lastBody, `aria-disabled="true" aria-label='Last page'`) {
		t.Fatal("last page did not end at final row")
	}
	middle := b.request("GET", "/brands?q=Jump+brand&sort=name&direction=asc&page_size=10&page=3", nil, 200).Body.String()
	if !strings.Contains(middle, "Jump brand 021") {
		t.Fatal("direct page selection failed")
	}
	// Large page sets render a bounded number input, not thousands of options.
	if _, err := db.Exec(`INSERT INTO brands(name) SELECT 'Large brand '||lpad(n::text,4,'0') FROM generate_series(1,1001) n`); err != nil {
		t.Fatal(err)
	}
	large := b.request("GET", "/brands?q=Large+brand&page_size=10", nil, 200).Body.String()
	if !strings.Contains(large, `data-page-jump-form`) || !strings.Contains(large, `max="101"`) ||
		strings.Contains(large, `data-page-number`) {
		t.Fatal("large chooser is not bounded")
	}
	f := testutil.Seed(t, db)
	if _, err := db.Exec(
		`INSERT INTO inventory_balances(warehouse_id,product_id,quantity) 
				VALUES($1,$2,10),($1,$3,20)`, f.Warehouse, f.Product, f.Product2); err != nil {
		t.Fatal(err)
	}
	stock := b.request("GET",
		fmt.Sprintf("/inventory?warehouse_id=%d&product_id=%d&page_size=10", f.Warehouse, f.Product), nil, 200).
		Body.String()
	if !strings.Contains(stock, "1–1") || !strings.Contains(stock, `aria-disabled="true" aria-label='Last page'`) {
		t.Fatal("inventory count did not apply both filters")
	}
}

func TestPageSizeOptionsAndSearchLinks(t *testing.T) {
	db := testutil.Database(t)
	if _, err := db.Exec("INSERT INTO categories(name) SELECT 'Coffee '||n FROM generate_series(1,125) n"); err != nil {
		t.Fatal(err)
	}
	b := authenticatedBrowser(t, db, "admin")
	for _, test := range []struct {
		size string
		want int
	}{
		{"", 10},
		{"10", 10},
		{"20", 20},
		{"50", 50},
		{"100", 100},
		{"10000", 10},
		{"-1", 10},
		{"oops", 10},
	} {
		path := "/categories?q=Coffee&page_size=" + url.QueryEscape(test.size)
		w := b.request("GET", path, nil, 200)
		body := w.Body.String()
		if count := strings.Count(body, `<tr class=`); count != test.want {
			t.Fatalf("size %q: got %d rows, want %d", test.size, count, test.want)
		}
		if !strings.Contains(body, "page=2&amp;page_size="+strconv.Itoa(test.want)+"&amp;q=Coffee") {
			t.Fatalf("page link lost size/search: %q", test.size)
		}
	}
	w := b.request("GET", "/categories?q=Coffee&page=2&page_size=20", nil, 200)
	if !strings.Contains(w.Body.String(), ">#105</td>") || !strings.Contains(
		w.Body.String(),
		"page=1&amp;page_size=20&amp;q=Coffee",
	) {
		t.Fatal("offset or previous/search link incorrect")
	}
	w = b.request("GET", "/orders?page_size=50", nil, 200)
	if !strings.Contains(w.Body.String(), `value="50" selected`) {
		t.Fatal("orders did not retain page size")
	}
}
