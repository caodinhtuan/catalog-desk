package web_test

import (
	"catalog-desk/test/testutil"
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestOrderNewAddressFormOwnershipAndInlineValidation(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	b := authenticatedBrowser(t, db, "manager")
	w := b.request("GET", "/orders/new", nil, 200)
	if !strings.Contains(html.UnescapeString(w.Body.String()), "+ Add a new address") ||
		!strings.Contains(w.Body.String(), `data-lookup-url="/lookups/order-create/customer_addresses"`) ||
		strings.Contains(w.Body.String(), `data-parent-value="`+fmt.Sprint(f.Customer)+`"`) {
		t.Fatalf("missing dependent options/new address action; HTML: %s", w.Body.String())
	}
	values := url.Values{
		"customer_id":    {fmt.Sprint(f.Customer)},
		"warehouse_id":   {fmt.Sprint(f.Warehouse)},
		"address_id":     {"new"},
		"recipient_name": {"New recipient"},
		"phone":          {"0901234567"},
		"address_line":   {"New street"},
		"city":           {"HCM"}}
	bad, _ := url.ParseQuery(values.Encode())
	bad.Set("address_line", "")
	w = b.request("POST", "/orders", bad, 422)
	if !strings.Contains(w.Body.String(), `id="error-address_line"`) {
		t.Fatal("new address validation not inline")
	}
	w = b.request("POST", "/orders", values, 303)
	id, err := strconv.ParseInt(strings.TrimPrefix(strings.Split(w.Header().Get("Location"), "?")[0],
		"/orders/"),
		10,
		64)
	if err != nil {
		t.Fatal(err)
	}
	var recipient string
	var n int
	if err = db.QueryRow("SELECT recipient_name FROM orders WHERE id=$1", id).Scan(&recipient); err != nil ||
		recipient != "New recipient" {
		t.Fatalf("snapshot: %s %v", recipient, err)
	}
	if err = db.QueryRow(`SELECT count(*) 
								FROM customer_addresses 
								WHERE customer_id=$1 AND address_line='New street'`, f.Customer).
		Scan(&n); err != nil || n != 1 {
		t.Fatal("address not saved to customer")
	}
	var other int64
	if err = db.QueryRow("INSERT INTO customers(email,full_name,status) VALUES('other@example.test','Other','active') RETURNING id").
		Scan(&other); err != nil {
		t.Fatal(err)
	}
	values.Set("customer_id", fmt.Sprint(other))
	values.Set("address_id", fmt.Sprint(f.Address))
	b.request("POST", "/orders", values, 422)
	b.request("POST", "/preferences", url.Values{"locale": {"vi"}, "theme": {"light"}, "return_to": {"/orders/new"}}, 303)
	w = b.request("GET", "/orders/new", nil, 200)
	if !strings.Contains(html.UnescapeString(w.Body.String()), "+ Thêm địa chỉ mới") {
		t.Fatal("new address action is not localized")
	}
}

func TestOrderFiltersStatusCustomerDateBoundaryAndPagination(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	b := authenticatedBrowser(t, db, "manager")
	insert := func(status, created string) int64 {
		t.Helper()
		var id int64
		err := db.QueryRow(
			`INSERT INTO orders(customer_id,warehouse_id,status,total_vnd,recipient_name,phone,address_line,city,created_at) 
					VALUES($1,$2,$3,0,'Recipient','123','Street','HCM',$4) RETURNING id`, f.Customer, f.Warehouse, status, created).
			Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	excluded := insert("draft", "2026-11-04T16:59:59.999Z")
	included := insert("draft", "2026-11-04T17:00:00.000Z")
	confirmed := insert("confirmed", "2026-11-05T16:59:59.999Z")
	nextDay := insert("draft", "2026-11-05T17:00:00.000Z")
	base := "/orders?status=draft&customer_id=" + fmt.Sprint(f.Customer) + "&created_from=2026-11-05&created_to=2026-11-05"
	w := b.request("GET", base, nil, 200)
	body := w.Body.String()
	if !strings.Contains(body, fmt.Sprintf(`href="/orders/%d"`, included)) {
		t.Fatal("inclusive start missing")
	}
	for _, id := range []int64{excluded, confirmed, nextDay} {
		if strings.Contains(body, fmt.Sprintf(`href="/orders/%d"`, id)) {
			t.Fatalf("filter included %d", id)
		}
	}
	for range 12 {
		insert("draft", "2026-11-05T10:00:00.000Z")
	}
	w = b.request("GET", base+"&page_size=10", nil, 200)
	body = w.Body.String()
	if !strings.Contains(body, "page=2") || !strings.Contains(body, "created_from=2026-11-05") ||
		!strings.Contains(body, `name="status" value="draft"`) {
		t.Fatal("pagination lost filter state")
	}
	b.request("GET", base+"&page_size=10&page=2", nil, 200)
	for _, query := range []string{"status=unknown", "customer_id=-1", "created_from=not-a-date", "created_from=2026-11-06&created_to=2026-11-05"} {
		b.request("GET", "/orders?"+query, nil, 422)
	}
	w = b.request("GET", "/orders?customer_id=999999", nil, 200)
	if !strings.Contains(w.Body.String(), "No orders match these filters.") {
		t.Fatal("missing filtered empty state")
	}
}
