package web_test

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"catalog-desk/internal/model"
	"catalog-desk/internal/modules/inventory"
	"catalog-desk/internal/modules/orders"
	"catalog-desk/test/testutil"
)

func TestInlineOrderQuantityValidationAndPermissions(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	ctx := testutil.SystemContext()
	catalog := orders.Service{DB: db}
	id, err := catalog.CreateDraft(
		ctx,
		model.Draft{CustomerID: f.Customer, WarehouseID: f.Warehouse, AddressID: f.Address},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err = catalog.SetItem(ctx, id, f.Product, 2); err != nil {
		t.Fatal(err)
	}
	manager := authenticatedBrowser(t, db, "manager")
	viewer := authenticatedBrowser(t, db, "viewer")
	path := fmt.Sprintf("/orders/%d", id)
	w := manager.request("GET", path, nil, 200)
	if !strings.Contains(w.Body.String(), "data-order-quantity") || !strings.Contains(
		w.Body.String(),
		`min="1" max="10000"`,
	) {
		t.Fatal("draft does not expose the positive quantity editor")
	}
	w = viewer.request("GET", path, nil, 200)
	if strings.Contains(w.Body.String(), "data-order-quantity") {
		t.Fatal("viewer received editor")
	}
	values := func(quantity string) url.Values {
		return url.Values{"product_id": {strconv.FormatInt(f.Product, 10)}, "quantity": {quantity}}
	}
	viewer.request("POST", path+"/quantity", values("3"), 403)
	for _, quantity := range []string{"0", "-1", "1.5", "10001", ""} {
		w = manager.request("POST", path+"/quantity", values(quantity), 422)
		if quantity == "0" && !strings.Contains(w.Body.String(), "Quantity must be greater than zero.") {
			t.Fatal("zero has no inline error")
		}
		var got int64
		if err = db.QueryRow(
			"SELECT quantity FROM order_items WHERE order_id=$1 AND product_id=$2",
			id,
			f.Product,
		).Scan(&got); err != nil || got != 2 {
			t.Fatalf("invalid quantity changed/removed line: %d %v", got, err)
		}
	}
	// Editing quantity preserves the order's original unit price despite catalog updates.
	if _, err = db.Exec("UPDATE products SET price_vnd=999999 WHERE id=$1", f.Product); err != nil {
		t.Fatal(err)
	}
	manager.request("POST", path+"/quantity", values("7"), 303)
	var quantity, price, total int64
	if err = db.QueryRow(
		`SELECT i.quantity,i.unit_price_vnd,o.total_vnd 
				FROM order_items i 
				    JOIN orders o ON o.id=i.order_id 
				WHERE i.order_id=$1 AND i.product_id=$2`,
		id,
		f.Product,
	).Scan(&quantity, &price, &total); err != nil {
		t.Fatal(err)
	}
	if quantity != 7 || price != 120000 || total != 840000 {
		t.Fatalf("unexpected quantity/price/total: %d %d %d", quantity, price, total)
	}
	manager.request(
		"POST",
		path+"/quantity",
		url.Values{"product_id": {strconv.FormatInt(f.Product2, 10)}, "quantity": {"1"}},
		404,
	)
	if err = (inventory.Service{DB: db}).Adjust(
		ctx,
		f.Warehouse,
		f.Product,
		100,
		"inline-quantity-opening-stock",
	); err != nil {
		t.Fatal(err)
	}
	if err = catalog.Transition(ctx, id, "confirmed"); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"confirmed", "cancelled"} {
		if status == "cancelled" {
			if err = catalog.Transition(ctx, id, status); err != nil {
				t.Fatal(err)
			}
		}
		w = manager.request("GET", path, nil, 200)
		if strings.Contains(w.Body.String(), "data-order-quantity") {
			t.Fatal("non-draft exposes quantity editor")
		}
		w = manager.request("POST", path+"/quantity", values("8"), 422)
		if !strings.Contains(w.Body.String(), "Only draft orders can be edited.") {
			t.Fatal("non-draft edit error is not visible")
		}
	}
}

func TestOrderProductModalSavesAtomically(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	ctx := testutil.SystemContext()
	svc := orders.Service{DB: db}
	id, err := svc.CreateDraft(ctx, model.Draft{CustomerID: f.Customer, WarehouseID: f.Warehouse, AddressID: f.Address})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetItem(ctx, id, f.Product, 2); err != nil {
		t.Fatal(err)
	}
	manager := authenticatedBrowser(t, db, "manager")
	path := fmt.Sprintf("/products/%d/status", f.Product)
	values := url.Values{"order_id": {strconv.FormatInt(id, 10)}, "status": {"inactive"}, "quantity": {"0"}}
	w := manager.request("POST", path, values, 422)
	if !strings.Contains(w.Body.String(), "Quantity must be greater than zero.") || !strings.Contains(
		w.Body.String(),
		fmt.Sprintf(`data-edit-id="%d"`, f.Product),
	) {
		t.Fatal("failed modal does not preserve error/editor")
	}
	assert := func(wantStatus string, wantQuantity, wantTotal int64) {
		t.Helper()
		var status string
		var quantity, total int64
		err := db.QueryRow(
			`SELECT p.status,i.quantity,o.total_vnd 
					FROM products p 
					    JOIN order_items i ON i.product_id=p.id 
					    JOIN orders o ON o.id=i.order_id 
					WHERE o.id=$1 AND p.id=$2`,
			id,
			f.Product,
		).Scan(&status, &quantity, &total)
		if err != nil || status != wantStatus || quantity != wantQuantity || total != wantTotal {
			t.Fatalf("status=%s quantity=%d total=%d err=%v", status, quantity, total, err)
		}
	}
	assert("active", 2, 240000)
	values.Set("quantity", "3")
	manager.request("POST", path, values, 303)
	assert("inactive", 3, 360000)
	values.Set("status", "active")
	values.Set("quantity", "4")
	manager.request("POST", path, values, 303)
	assert("active", 4, 480000)
	// A missing product line must not change the catalog or existing order total.
	manager.request("POST", fmt.Sprintf("/products/%d/status", f.Product2), values, 404)
	assert("active", 4, 480000)
	if err := (inventory.Service{DB: db}).Adjust(
		ctx,
		f.Warehouse,
		f.Product,
		100,
		"modal-product-edit-opening-stock",
	); err != nil {
		t.Fatal(err)
	}
	if err := svc.Transition(ctx, id, "confirmed"); err != nil {
		t.Fatal(err)
	}
	values.Set("status", "inactive")
	values.Set("quantity", "5")
	manager.request("POST", path, values, 422)
	assert("active", 4, 480000)
	values.Del("quantity")
	manager.request("POST", path, values, 303)
	assert("inactive", 4, 480000)
}
