package seed_test

import (
	"context"
	"database/sql"
	"testing"

	"catalog-desk/internal/seed"
	"catalog-desk/test/testutil"
)

func TestSeedIsRepeatableAndBalancesMatchMovements(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("DEMO_PASSWORD", "DemoFixturePassword2026!")
	db := testutil.Database(t)
	// Ordinary application data must survive both seed runs.
	if _, err := db.Exec("INSERT INTO categories(name) VALUES('My own category')"); err != nil {
		t.Fatal(err)
	}
	assertRepeatableSeedCounts(t, db)
	assertSeedBalancesAndOrderTotals(t, db)
	assertSeedStatusDistribution(t, db)
}

func assertRepeatableSeedCounts(t *testing.T, db *sql.DB) {
	t.Helper()
	for run := range 2 {
		if err := seed.Run(context.Background(), db); err != nil {
			t.Fatal(err)
		}
		for table, want := range map[string]int{
			"categories":          73,
			"brands":              32,
			"tags":                36,
			"products":            180,
			"customers":           84,
			"customer_addresses":  168,
			"warehouses":          24,
			"orders":              84,
			"order_items":         252,
			"inventory_balances":  4320,
			"inventory_movements": 4572,
		} {
			var got int
			if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Fatalf("run %d %s count=%d want=%d", run, table, got, want)
			}
		}
	}
}

func assertSeedBalancesAndOrderTotals(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, query := range []string{
		`SELECT count(*) 
			FROM inventory_balances b 
			WHERE b.quantity <> (
								SELECT sum(m.delta) 
								FROM inventory_movements m 
								WHERE m.warehouse_id=b.warehouse_id AND m.product_id=b.product_id)`,
		`SELECT count(*) 
			FROM orders o 
			WHERE o.total_vnd <> (
								SELECT sum(i.unit_price_vnd::numeric*i.quantity) 
								FROM order_items i 
								WHERE i.order_id=o.id)`,
	} {
		var bad int
		if err := db.QueryRow(query).Scan(&bad); err != nil {
			t.Fatal(err)
		}
		if bad != 0 {
			t.Fatalf("%d inconsistent seeded records", bad)
		}
	}
}

func assertSeedStatusDistribution(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, status := range []string{"draft", "confirmed", "cancelled"} {
		var got int
		if err := db.QueryRow("SELECT count(*) FROM orders WHERE status=$1", status).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != 28 {
			t.Fatalf("%s orders=%d want=28", status, got)
		}
	}
}

func TestResetRecreatesSchemaAndSeedAndPreservesOtherTables(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("DEMO_PASSWORD", "DemoFixturePassword2026!")
	db := testutil.Database(t)
	ctx := context.Background()
	if err := seed.Run(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		`INSERT INTO categories(name) VALUES('Custom category'); 
				CREATE TABLE unrelated_notes(id integer); 
				INSERT INTO unrelated_notes VALUES(42); 
				UPDATE workspace_settings SET name='Custom workspace'; 
				INSERT INTO roles(code,name) VALUES('custom','Custom role')`,
	); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := seed.ResetAndRun(ctx, db); err != nil {
			t.Fatal(err)
		}
		var categories, custom, roles, orders, notes int
		var firstID int64
		var name string
		if err := db.QueryRow(
			`SELECT (SELECT count(*) FROM categories),
				   (SELECT count(*) FROM categories WHERE name='Custom category'),
				   (SELECT count(*) FROM roles),
				   (SELECT count(*) FROM orders),
				   (SELECT id FROM unrelated_notes),
				   (SELECT min(id) FROM categories),
				   (SELECT name FROM workspace_settings WHERE id=1)`,
		).Scan(&categories, &custom, &roles, &orders, &notes, &firstID, &name); err != nil {
			t.Fatal(err)
		}
		if categories != 72 || custom != 0 || roles != 7 || orders != 84 || notes != 42 || firstID != 1 ||
			name != "Catalog Desk" {
			t.Fatalf("unexpected reset: %d %d %d %d %d %d %q", categories, custom, roles, orders, notes, firstID, name)
		}
	}
}

func TestResetFailureRollsBackExistingData(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("DEMO_PASSWORD", "DemoFixturePassword2026!")
	db := testutil.Database(t)
	if _, err := db.Exec("INSERT INTO categories(name) VALUES('Keep on failure')"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEMO_PASSWORD", "short")
	if err := seed.ResetAndRun(
		context.Background(),
		db,
	); err == nil || err.Error() != "DEMO_PASSWORD must contain at least 12 characters and at most 1024 bytes" {
		t.Fatalf("expected a validation error without the password, got: %v", err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM categories WHERE name='Keep on failure'").
		Scan(&count); err != nil || count != 1 {
		t.Fatalf("reset failure lost original data: count=%d err=%v", count, err)
	}
}
