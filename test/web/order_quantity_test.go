package web_test

import (
	"context"
	"database/sql"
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
	id := createQuantityTestOrder(t, catalog, ctx, f)
	manager := authenticatedBrowser(t, db, "manager")
	viewer := authenticatedBrowser(t, db, "viewer")
	path := fmt.Sprintf("/orders/%d", id)
	assertQuantityEditors(t, manager, viewer, path)
	values := func(quantity string) url.Values { return orderQuantityValues(f.Product, quantity) }
	viewer.request("POST", path+"/quantity", values("3"), 403)
	assertInvalidOrderQuantities(t, db, manager, path, id, f.Product, values)
	assertQuantityUpdatePreservesPrice(t, db, manager, path, id, f.Product, values)
	assertMissingQuantityLine(t, manager, path, f.Product2)
	assertNonDraftQuantityIsRejected(
		t, orderQuantityScenario{
			ctx: ctx, catalog: catalog, manager: manager, path: path, orderID: id, fixture: f, values: values,
		},
	)
}

type orderQuantityScenario struct {
	ctx     context.Context
	catalog orders.Service
	manager *browser
	path    string
	orderID int64
	fixture testutil.Fixture
	values  func(string) url.Values
}

func createQuantityTestOrder(t *testing.T, catalog orders.Service, ctx context.Context, f testutil.Fixture) int64 {
	t.Helper()
	id, err := catalog.CreateDraft(
		ctx,
		model.Draft{CustomerID: f.Customer, WarehouseID: f.Warehouse, AddressID: f.Address},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.SetItem(ctx, id, f.Product, 2); err != nil {
		t.Fatal(err)
	}
	return id
}

func orderQuantityValues(productID int64, quantity string) url.Values {
	return url.Values{"product_id": {strconv.FormatInt(productID, 10)}, "quantity": {quantity}}
}

func assertQuantityEditors(t *testing.T, manager, viewer *browser, path string) {
	t.Helper()
	managerBody := manager.request("GET", path, nil, 200).Body.String()
	if !strings.Contains(managerBody, "data-order-quantity") || !strings.Contains(managerBody, `min="1" max="10000"`) {
		t.Fatal("draft does not expose the positive quantity editor")
	}
	viewerBody := viewer.request("GET", path, nil, 200).Body.String()
	if strings.Contains(viewerBody, "data-order-quantity") {
		t.Fatal("viewer received editor")
	}
}

func assertInvalidOrderQuantities(
	t *testing.T,
	db *sql.DB,
	manager *browser,
	path string,
	id, productID int64,
	values func(string) url.Values,
) {
	t.Helper()
	for _, quantity := range []string{"0", "-1", "1.5", "10001", ""} {
		w := manager.request("POST", path+"/quantity", values(quantity), 422)
		if quantity == "0" && !strings.Contains(w.Body.String(), "Quantity must be greater than zero.") {
			t.Fatal("zero has no inline error")
		}
		var got int64
		err := db.QueryRow(
			"SELECT quantity FROM order_items WHERE order_id=$1 AND product_id=$2",
			id,
			productID,
		).Scan(&got)
		if err != nil || got != 2 {
			t.Fatalf("invalid quantity changed/removed line: %d %v", got, err)
		}
	}
}

func assertQuantityUpdatePreservesPrice(
	t *testing.T,
	db *sql.DB,
	manager *browser,
	path string,
	id, productID int64,
	values func(string) url.Values,
) {
	t.Helper()
	if _, err := db.Exec("UPDATE products SET price_vnd=999999 WHERE id=$1", productID); err != nil {
		t.Fatal(err)
	}
	manager.request("POST", path+"/quantity", values("7"), 303)
	var quantity, price, total int64
	err := db.QueryRow(
		`SELECT i.quantity,i.unit_price_vnd,o.total_vnd
				FROM order_items i
				    JOIN orders o ON o.id=i.order_id
				WHERE i.order_id=$1 AND i.product_id=$2`,
		id,
		productID,
	).Scan(&quantity, &price, &total)
	if err != nil || quantity != 7 || price != 120000 || total != 840000 {
		t.Fatalf("unexpected quantity/price/total: %d %d %d %v", quantity, price, total, err)
	}
}

func assertMissingQuantityLine(t *testing.T, manager *browser, path string, productID int64) {
	t.Helper()
	manager.request("POST", path+"/quantity", orderQuantityValues(productID, "1"), 404)
}

func assertNonDraftQuantityIsRejected(t *testing.T, scenario orderQuantityScenario) {
	t.Helper()
	if err := (inventory.Service{DB: scenario.catalog.DB}).Adjust(
		scenario.ctx,
		scenario.fixture.Warehouse,
		scenario.fixture.Product,
		100,
		"inline-quantity-opening-stock",
	); err != nil {
		t.Fatal(err)
	}
	if err := scenario.catalog.Transition(scenario.ctx, scenario.orderID, "confirmed"); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"confirmed", "cancelled"} {
		assertQuantityRejectedForStatus(t, scenario, status)
	}
}

func assertQuantityRejectedForStatus(t *testing.T, scenario orderQuantityScenario, status string) {
	t.Helper()
	if status == "cancelled" {
		if err := scenario.catalog.Transition(scenario.ctx, scenario.orderID, status); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Contains(scenario.manager.request("GET", scenario.path, nil, 200).Body.String(), "data-order-quantity") {
		t.Fatal("non-draft exposes quantity editor")
	}
	if !strings.Contains(
		scenario.manager.request("POST", scenario.path+"/quantity", scenario.values("8"), 422).Body.String(),
		"Only draft orders can be edited.",
	) {
		t.Fatal("non-draft edit error is not visible")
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
