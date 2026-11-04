package service_test

import (
	"database/sql"
	"sync"
	"testing"

	"catalog-desk/internal/model"
	"catalog-desk/internal/modules/inventory"
	"catalog-desk/internal/modules/orders"
	"catalog-desk/test/testutil"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func balance(t *testing.T, db *sql.DB, f testutil.Fixture) int64 {
	t.Helper()
	var n int64
	must(
		t,
		db.QueryRow(
			"SELECT quantity FROM inventory_balances WHERE warehouse_id=$1 AND product_id=$2",
			f.Warehouse,
			f.Product,
		).Scan(&n),
	)
	return n
}
func draft(t *testing.T, s orders.Service, f testutil.Fixture) int64 {
	t.Helper()
	id, err := s.CreateDraft(
		testutil.SystemContext(),
		model.Draft{CustomerID: f.Customer, WarehouseID: f.Warehouse, AddressID: f.Address},
	)
	must(t, err)
	return id
}
func TestOrderLifecycle(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	s := orders.Service{DB: db}
	ctx := testutil.SystemContext()
	must(t, (inventory.Service{DB: db}).Adjust(ctx, f.Warehouse, f.Product, 10, "initial-stock-key"))
	must(t, (inventory.Service{DB: db}).Adjust(ctx, f.Warehouse, f.Product, 10, "initial-stock-key"))
	if got := balance(t, db, f); got != 10 {
		t.Fatalf("retry duplicated stock: %d", got)
	}
	if err := (inventory.Service{DB: db}).Adjust(ctx, f.Warehouse, f.Product, 11, "initial-stock-key"); err == nil {
		t.Fatal("reused key accepted different payload")
	}
	if err := (inventory.Service{DB: db}).Adjust(ctx, f.Warehouse, f.Product, -11, "negative-stock-key"); err == nil {
		t.Fatal("negative balance accepted")
	}
	id := draft(t, s, f)
	if err := s.Transition(ctx, id, "confirmed"); err == nil {
		t.Fatal("empty order confirmed")
	}
	must(t, s.SetItem(ctx, id, f.Product, 2))
	_, err := db.Exec("UPDATE products SET name='Renamed coffee',price_vnd=999999 WHERE id=$1", f.Product)
	must(t, err)
	must(t, s.SetItem(ctx, id, f.Product, 3))
	var total, price int64
	var name string
	must(t, db.QueryRow("SELECT total_vnd FROM orders WHERE id=$1", id).Scan(&total))
	must(
		t,
		db.QueryRow("SELECT unit_price_vnd,name_snapshot FROM order_items WHERE order_id=$1", id).Scan(&price, &name),
	)
	if total != 360000 || price != 120000 || name != "Coffee beans" {
		t.Fatalf("snapshot changed: %d %d %s", total, price, name)
	}
	must(t, s.Transition(ctx, id, "confirmed"))
	must(t, s.Transition(ctx, id, "confirmed"))
	if got := balance(t, db, f); got != 7 {
		t.Fatalf("stock = %d", got)
	}
	if err := s.SetItem(ctx, id, f.Product, 4); err == nil {
		t.Fatal("confirmed order editable")
	}
	must(t, s.Transition(ctx, id, "cancelled"))
	must(t, s.Transition(ctx, id, "cancelled"))
	if got := balance(t, db, f); got != 10 {
		t.Fatalf("restored stock = %d", got)
	}
	if err := s.Transition(ctx, id, "confirmed"); err == nil {
		t.Fatal("cancelled order re-confirmed")
	}
	var movements int
	must(t, db.QueryRow("SELECT count(*) FROM inventory_movements WHERE order_id=$1", id).Scan(&movements))
	if movements != 2 {
		t.Fatalf("order movements = %d", movements)
	}
}

func TestInactiveProductCannotBeAddedToOrder(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	s := orders.Service{DB: db}
	id := draft(t, s, f)
	if _, err := db.Exec("UPDATE products SET status='inactive' WHERE id=$1", f.Product); err != nil {
		t.Fatal(err)
	}
	if err := s.SetItem(testutil.SystemContext(), id, f.Product, 1); err == nil {
		t.Fatal("inactive product was added to order")
	}
	var count int
	must(t, db.QueryRow("SELECT count(*) FROM order_items WHERE order_id=$1", id).Scan(&count))
	if count != 0 {
		t.Fatalf("inactive product created %d order items", count)
	}
}

func TestConcurrentOrdersCannotOversell(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	s := orders.Service{DB: db}
	ctx := testutil.SystemContext()
	must(t, (inventory.Service{DB: db}).Adjust(ctx, f.Warehouse, f.Product, 1, "last-unit-stock-key"))
	ids := []int64{draft(t, s, f), draft(t, s, f)}
	for _, id := range ids {
		must(t, s.SetItem(ctx, id, f.Product, 1))
	}
	var wg sync.WaitGroup
	result := make(chan error, 2)
	for _, id := range ids {
		wg.Add(1)
		go func(id int64) { defer wg.Done(); result <- s.Transition(ctx, id, "confirmed") }(id)
	}
	wg.Wait()
	close(result)
	successes := 0
	for err := range result {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("confirmed %d orders for one unit", successes)
	}
	if got := balance(t, db, f); got != 0 {
		t.Fatalf("stock = %d", got)
	}
}
func TestInsufficientStockRollsBackAllItems(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	s := orders.Service{DB: db}
	ctx := testutil.SystemContext()
	must(t, (inventory.Service{DB: db}).Adjust(ctx, f.Warehouse, f.Product, 10, "rollback-stock-key"))
	id := draft(t, s, f)
	must(t, s.SetItem(ctx, id, f.Product, 3))
	must(t, s.SetItem(ctx, id, f.Product2, 1))
	if err := s.Transition(ctx, id, "confirmed"); err == nil {
		t.Fatal("order confirmed without second product stock")
	}
	if got := balance(t, db, f); got != 10 {
		t.Fatalf("partial deduction: %d", got)
	}
	var status string
	must(t, db.QueryRow("SELECT status FROM orders WHERE id=$1", id).Scan(&status))
	if status != "draft" {
		t.Fatalf("status = %s", status)
	}
}
func TestAddressOwnershipAndDraftCancellation(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	s := orders.Service{DB: db}
	ctx := testutil.SystemContext()
	var other int64
	must(
		t,
		db.QueryRow(
			`INSERT INTO customers(email,full_name,status) 
					VALUES('other@example.com','Other','active') 
					RETURNING id`,
		).
			Scan(&other),
	)
	if _, err := s.CreateDraft(
		ctx,
		model.Draft{CustomerID: other, WarehouseID: f.Warehouse, AddressID: f.Address},
	); err == nil {
		t.Fatal("foreign address accepted")
	}
	id := draft(t, s, f)
	must(t, s.SetItem(ctx, id, f.Product, 2))
	must(t, s.Transition(ctx, id, "cancelled"))
	var n int
	must(t, db.QueryRow("SELECT count(*) FROM inventory_movements WHERE order_id=$1", id).Scan(&n))
	if n != 0 {
		t.Fatal("draft cancellation moved stock")
	}
}
func TestConcurrentAdjustmentRetry(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(
			func() {
				errs <- (inventory.Service{DB: db}).Adjust(
					testutil.SystemContext(),
					f.Warehouse,
					f.Product,
					10,
					"concurrent-retry-key",
				)
			},
		)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		must(t, err)
	}
	if got := balance(t, db, f); got != 10 {
		t.Fatalf("duplicate retry stock = %d", got)
	}
}
