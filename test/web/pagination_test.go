package web_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"catalog-desk/test/testutil"
)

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
