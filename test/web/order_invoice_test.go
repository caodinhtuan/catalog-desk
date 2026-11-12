package web_test

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"catalog-desk/internal/model"
	"catalog-desk/internal/modules/orders"
	"catalog-desk/test/testutil"
)

func invoiceOrder(t *testing.T, db *sql.DB, f testutil.Fixture, quantity int64) int64 {
	t.Helper()
	svc := orders.Service{DB: db}
	id, err := svc.CreateDraft(
		testutil.SystemContext(),
		model.Draft{CustomerID: f.Customer, WarehouseID: f.Warehouse, AddressID: f.Address},
	)
	if err != nil {
		t.Fatal(err)
	}
	if quantity > 0 {
		if err := svc.SetItem(testutil.SystemContext(), id, f.Product, quantity); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func TestOrderInvoiceSnapshotsStatesAndAccess(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	id := invoiceOrder(t, db, f, 2)
	viewer := authenticatedBrowser(t, db, "viewer")
	path := fmt.Sprintf("/orders/%d/invoice", id)
	// Change live catalog/address data; the invoice must keep the order snapshots.
	for _, q := range []string{
		fmt.Sprintf(`UPDATE products SET name='NEW LIVE NAME',price_vnd=999,status='inactive' WHERE id=%d`, f.Product),
		fmt.Sprintf(`UPDATE customer_addresses SET address_line='NEW LIVE ADDRESS' WHERE id=%d`, f.Address),
		fmt.Sprintf(`UPDATE order_items SET name_snapshot='Cà phê <script>alert(1)</script>' WHERE order_id=%d`, id),
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for _, state := range []struct{ status, label string }{
		{"draft", "DRAFT"},
		{"confirmed", "Confirmed"},
		{"cancelled", "CANCELLED"},
	} {
		if _, err := db.Exec("UPDATE orders SET status=$1 WHERE id=$2", state.status, id); err != nil {
			t.Fatal(err)
		}
		w := viewer.request("GET", path, nil, http.StatusOK)
		body := w.Body.String()
		for _, want := range []string{
			`data-invoice-status="` + state.status + `"`,
			state.label,
			"240,000",
			"120,000",
			"12 Nguyen Hue",
			"Cà phê &lt;script&gt;",
			"ORD-" + strconv.FormatInt(id, 10),
			`scope="col"`,
			"/static/invoice.js",
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("invoice missing %q", want)
			}
		}
		for _, forbidden := range []string{
			"NEW LIVE NAME",
			"NEW LIVE ADDRESS",
			"<script>alert(1)</script>",
			"app-shell",
			"/static/app.js",
			"data-order-quantity",
		} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("invoice leaked %q", forbidden)
			}
		}
		if w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("invoice may be cached")
		}
		list := viewer.request("GET", "/orders", nil, 200).Body.String()
		for _, want := range []string{
			`data-order-status="` + state.status + `"`,
			`href="` + path + `" data-native-navigation`,
			"View order",
			"View invoice",
		} {
			if !strings.Contains(list, want) {
				t.Fatalf("list missing %s", want)
			}
		}
	}
	viewer.request("GET", "/orders/abc/invoice", nil, 404)
	viewer.request("GET", "/orders/0/invoice", nil, 404)
	viewer.request("GET", "/orders/9223372036854775807/invoice", nil, 404)
	guest := browser{t: t, h: viewer.h}
	guest.request("GET", path, nil, 303)
	if _, err := db.Exec(`INSERT INTO roles(code,name) VALUES('invoice-denied','No invoice access')`); err != nil {
		t.Fatal(err)
	}
	denied, _ := permissionBrowser(t, db, "invoice-denied@example.test", "invoice-denied")
	denied.request("GET", path, nil, 403)
	viewer.request("POST", "/preferences", url.Values{"locale": {"vi"}, "theme": {"dark"}, "return_to": {path}}, 303)
	body := viewer.request("GET", path, nil, 200).Body.String()
	for _, want := range []string{`lang="vi"`, `data-theme="light"`, "240.000", "ĐÃ HỦY", "In / Lưu PDF"} {
		if !strings.Contains(body, want) {
			t.Fatalf("localized invoice missing %q", want)
		}
	}
	// Invalid/expired sessions cannot retrieve the document.
	viewer.session = &http.Cookie{Name: "catalog_session", Value: strings.Repeat("z", 64)}
	viewer.request("GET", path, nil, 303)
}

func TestOrderInvoiceEmptyMismatchOverflowAndNoWrites(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	id := invoiceOrder(t, db, f, 0)
	b := authenticatedBrowser(t, db, "viewer")
	path := fmt.Sprintf("/orders/%d/invoice", id)
	if body := b.request("GET", path, nil, 200).Body.String(); !strings.Contains(body, "This order has no items.") {
		t.Fatal("missing empty state")
	}
	if err := (orders.Service{DB: db}).SetItem(testutil.SystemContext(), id, f.Product, 2); err != nil {
		t.Fatal(err)
	}
	var before string
	if err := db.QueryRow(`SELECT row_to_json(o)::text FROM orders o WHERE id=$1`, id).Scan(&before); err != nil {
		t.Fatal(err)
	}
	b.request("GET", path, nil, 200)
	var after string
	if err := db.QueryRow(`SELECT row_to_json(o)::text FROM orders o WHERE id=$1`, id).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatal("GET changed the order")
	}
	if _, err := db.Exec(`UPDATE orders SET total_vnd=1 WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	w := b.request("GET", path, nil, 409)
	if !strings.Contains(
		w.Body.String(),
		"The order total does not match its items.",
	) || strings.Contains(w.Body.String(), "data-print-invoice") {
		t.Fatal("invalid invoice can be printed")
	}
	if _, err := db.Exec(
		`UPDATE order_items SET unit_price_vnd=$1 WHERE order_id=$2`,
		int64(math.MaxInt64),
		id,
	); err != nil {
		t.Fatal(err)
	}
	b.request("GET", path, nil, 409) // multiplication overflow
	if _, err := db.Exec(`UPDATE order_items SET quantity=1 WHERE order_id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE orders SET total_vnd=$1 WHERE id=$2`, int64(math.MaxInt64), id); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.request("GET", path, nil, 200).Body.String(), "9,223,372,036,854,775,807") {
		t.Fatal("large amount lost precision")
	}
	if _, err := db.Exec(
		`INSERT INTO order_items(order_id,product_id,sku_snapshot,name_snapshot,unit_price_vnd,quantity) VALUES($1,$2,'EXTRA','Extra',1,1)`,
		id,
		f.Product2,
	); err != nil {
		t.Fatal(err)
	}
	b.request("GET", path, nil, 409) // addition overflow
	if _, err := (orders.Repository{DB: db}).Invoice(context.Background(), id); err != model.ErrForbidden {
		t.Fatalf("repository bypassed permission: %v", err)
	}
	// A broken database must render an error, never an empty invoice.
	closed, err := sql.Open("pgx", "postgresql://unused/unused")
	if err != nil {
		t.Fatal(err)
	}
	_ = closed.Close()
	h := newHandler(closed)
	r := httptest.NewRequest("GET", path, nil)
	r.AddCookie(b.session)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 500 || strings.Contains(w.Body.String(), "invoice-sheet") {
		t.Fatal("database failure became a document")
	}
}

func TestOrderInvoiceUsesOneSnapshotDuringConcurrentEdit(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	id := invoiceOrder(t, db, f, 2)
	ctx, cancel := context.WithTimeout(testutil.SystemContext(), 10*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `LOCK TABLE order_items IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	type result struct {
		invoice model.OrderInvoice
		err     error
	}
	done := make(chan result, 1)
	go func() { invoice, err := (orders.Repository{DB: db}).Invoice(ctx, id); done <- result{invoice, err} }()
	// The reader has read its header and is now waiting for the item table lock.
	deadline := time.Now().Add(5 * time.Second)
	for {
		var waiting bool
		if err := db.QueryRowContext(
			ctx,
			`SELECT EXISTS(SELECT 1 FROM pg_locks WHERE relation='order_items'::regclass AND NOT granted)`,
		).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("invoice never reached item read")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE order_items SET quantity=3 WHERE order_id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE orders SET total_vnd=360000 WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	got := <-done
	if got.err != nil || got.invoice.Order.Total != 240000 || len(got.invoice.Lines) != 1 || got.invoice.Lines[0].Quantity != 2 {
		t.Fatalf("mixed snapshots: %+v %v", got.invoice, got.err)
	}
	next, err := (orders.Repository{DB: db}).Invoice(ctx, id)
	if err != nil || next.Order.Total != 360000 || next.Lines[0].Quantity != 3 {
		t.Fatalf("reload did not see committed edit: %+v %v", next, err)
	}
}
