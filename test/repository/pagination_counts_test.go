package repository_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"catalog-desk/internal/modules/inventory"
	"catalog-desk/internal/modules/orders"
	"catalog-desk/test/testutil"
)

func TestPagingCountsMatchFiltersAndPermissionGates(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	ctx := testutil.SystemContext()
	for _, row := range []struct{ status, date string }{
		{"draft", "2026-11-01T00:00:00.000Z"},
		{"confirmed", "2026-11-02T00:00:00.000Z"},
		{"draft", "2026-11-03T00:00:00.000Z"},
	} {
		if _, err := db.Exec(
			`INSERT INTO orders(customer_id,warehouse_id,status,total_vnd,recipient_name,phone,address_line,city,created_at)
					VALUES($1,$2,$3,1,'Name','123','Address','City',$4)`,
			f.Customer,
			f.Warehouse,
			row.status,
			row.date); err != nil {
			t.Fatal(err)
		}
	}
	from := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	before := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	assertOrderCountMatchesRows(t, db, ctx, f, from, before)
	assertInventoryCountMatchesRows(t, db, ctx, f)
}

func assertOrderCountMatchesRows(t *testing.T, db *sql.DB, ctx context.Context, f testutil.Fixture, from, before time.Time) {
	t.Helper()
	for _, filter := range []orders.Filters{
		{},
		{Status: "draft"},
		{CustomerID: f.Customer},
		{CustomerID: f.Customer + 999},
		{CreatedFrom: from, CreatedBefore: before},
	} {
		count, err := (orders.Repository{DB: db}).Count(ctx, filter)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := (orders.Repository{DB: db}).List(ctx, 1, 100, filter)
		if err != nil || count != len(rows) {
			t.Fatalf("order count=%d rows=%d err=%v", count, len(rows), err)
		}
	}
	if n, err := (orders.Repository{DB: db}).Count(context.Background()); err != nil || n != 0 {
		t.Fatalf("order count leaked denied data: %d %v", n, err)
	}
}

func assertInventoryCountMatchesRows(t *testing.T, db *sql.DB, ctx context.Context, f testutil.Fixture) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO inventory_balances(warehouse_id,product_id,quantity)
				VALUES($1,$2,10),($1,$3,20)`,
		f.Warehouse,
		f.Product,
		f.Product2); err != nil {
		t.Fatal(err)
	}
	for _, filter := range [][2]int64{{0, 0}, {f.Warehouse, 0}, {f.Warehouse, f.Product}, {0, -1}} {
		count, err := (inventory.Repository{DB: db}).Count(ctx, filter[0], filter[1])
		if err != nil {
			t.Fatal(err)
		}
		rows, err := (inventory.Repository{DB: db}).List(ctx, filter[0], filter[1], 1, 100)
		if err != nil || count != len(rows) {
			t.Fatalf("inventory count=%d rows=%d err=%v", count, len(rows), err)
		}
	}
	if n, err := (inventory.Repository{DB: db}).Count(context.Background(), 0, 0); err != nil || n != 0 {
		t.Fatalf("inventory count leaked denied data: %d %v", n, err)
	}
}
