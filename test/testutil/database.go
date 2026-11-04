// Package testutil provisions isolated schemas inside an explicitly configured test database.
package testutil

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"catalog-desk/internal/config"
	"catalog-desk/internal/model"
	"catalog-desk/migrations"
)

func Database(t *testing.T) *sql.DB {
	t.Helper()
	if err := config.LoadEnv(); err != nil {
		t.Fatal(err)
	}
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to a disposable PostgreSQL database to run integration tests")
	}
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	admin := stdlib.OpenDB(*cfg)
	ctx := context.Background()
	schema := fmt.Sprintf("catalog_test_%d", time.Now().UnixNano())
	if _, err = admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		_ = admin.Close()
		t.Fatal(err)
	}
	cfg.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(10)
	t.Cleanup(
		func() {
			err := db.Close()
			if err != nil {
				return
			}
			if _, err := admin.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
				t.Error(err)
			}
			err = admin.Close()
			if err != nil {
				return
			}
		},
	)
	if err = migrations.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err = migrations.Apply(ctx, db); err != nil {
		t.Fatal("migration must be repeatable: ", err)
	}
	return db
}

type Fixture struct{ Category, Product, Product2, Customer, Address, Warehouse int64 }

func Seed(t *testing.T, db *sql.DB) Fixture {
	t.Helper()
	var f Fixture
	insert := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := db.QueryRow(query, args...).Scan(dest); err != nil {
			t.Fatal(err)
		}
	}
	insert(&f.Category, "INSERT INTO categories(name) VALUES('Coffee') RETURNING id")
	insert(
		&f.Product,
		`INSERT INTO products(category_id,sku,name,price_vnd,status) 
				VALUES($1,'COF-001','Coffee beans',120000,'active') 
				RETURNING id`,
		f.Category,
	)
	insert(
		&f.Product2,
		`INSERT INTO products(category_id,sku,name,price_vnd,status) 
				VALUES($1,'COF-002','Ground coffee',80000,'active') 
				RETURNING id`,
		f.Category,
	)
	insert(
		&f.Customer,
		"INSERT INTO customers(email,full_name,status) VALUES('tuan@example.com','Tuan','active') RETURNING id",
	)
	insert(
		&f.Address,
		`INSERT INTO customer_addresses(customer_id,recipient_name,phone,address_line,city)
				VALUES($1,'Tuan','0901234567','12 Nguyen Hue','Ho Chi Minh City')
			 	RETURNING id`,
		f.Customer,
	)
	insert(
		&f.Warehouse,
		"INSERT INTO warehouses(code,name,status) VALUES('HCM','Main warehouse','active') RETURNING id",
	)
	return f
}

// SystemContext is reserved for trusted internal fixtures, never HTTP requests.
func SystemContext() context.Context { return model.SystemContext(context.Background()) }
