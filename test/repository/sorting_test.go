package repository_test

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"catalog-desk/internal/modules/inventory"
	"catalog-desk/internal/modules/orders"
	"catalog-desk/internal/repository"
	"catalog-desk/test/testutil"
)

func TestSortSQLUsesOnlyAllowedColumnsAndDirections(t *testing.T) {
	columns := repository.CatalogSortColumns("brands")
	for _, bad := range []string{"name; DROP TABLE users", "(SELECT password_hash FROM users)", "not_a_column"} {
		got := repository.OrderBy([]repository.Sort{{Column: bad, Direction: "desc"}}, columns, "id DESC", "id ASC")
		if got != "id DESC" {
			t.Fatalf("untrusted sort accepted: %s", got)
		}
	}
	got := repository.OrderBy(
		[]repository.Sort{{Column: "name", Direction: "desc; SELECT 1"}},
		columns,
		"id DESC",
		"id ASC",
	)
	if got != "lower(name) ASC NULLS LAST, id ASC" {
		t.Fatalf("unexpected direction: %s", got)
	}
}

func TestCatalogSortIsAppliedBeforePaginationAndUsesNumericTypes(t *testing.T) {
	db := testutil.Database(t)
	ctx := testutil.SystemContext()
	for n := 31; n > 0; n-- {
		if _, err := db.Exec(
			"INSERT INTO brands(name) VALUES($1)", fmt.Sprintf("Sort brand %03d", n),
		); err != nil {
			t.Fatal(err)
		}
	}
	repo := repository.BrandRepository{DB: db}
	order := repository.Sort{Column: "name", Direction: "asc"}
	first, err := repo.List(ctx, "Sort brand", 1, 10, order)
	if err != nil {
		t.Fatal(err)
	}
	next, err := repo.List(ctx, "Sort brand", 2, 10, order)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 11 || first[0].Name != "Sort brand 001" || first[10].Name != "Sort brand 011" ||
		next[0].Name != "Sort brand 011" {
		t.Fatal("sorting was applied after pagination or skipped lookahead")
	}
	order.Direction = "desc"
	last, err := repo.List(ctx, "Sort brand", 1, 10, order)
	if err != nil || last[0].Name != "Sort brand 031" {
		t.Fatalf("descending sort: %v", err)
	}
	f := testutil.Seed(t, db)
	for n, price := range []int{100, 20, 3} {
		if _, err := db.Exec(
			`INSERT INTO products(category_id,sku,name,price_vnd,status) VALUES($1,$2,$3,$4,'active')`,
			f.Category,
			fmt.Sprintf("SORT-%d", n),
			fmt.Sprintf("Sort price %d", n),
			price,
		); err != nil {
			t.Fatal(err)
		}
	}
	products, err := (repository.ProductRepository{DB: db}).List(
		ctx,
		"Sort price",
		1,
		10,
		repository.Sort{Column: "price_vnd", Direction: "asc"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 3 || products[0].PriceVND != 3 || products[1].PriceVND != 20 || products[2].PriceVND != 100 {
		t.Fatal("prices sorted as display strings")
	}
}

func TestEveryAdvertisedSortColumnExecutes(t *testing.T) {
	db := testutil.Database(t)
	ctx := testutil.SystemContext()
	f := testutil.Seed(t, db)
	assertAdvertisedCatalogSorts(t, db, ctx)
	assertAdvertisedIdentitySorts(t, db, ctx)
	assertNumericSortOrdering(t, db, ctx, f)
}

func assertAdvertisedCatalogSorts(t *testing.T, db *sql.DB, ctx context.Context) {
	t.Helper()
	// Column expressions, correlated label projections and aggregate fields all
	// execute against real PostgreSQL, including repositories with an empty list.
	for _, resource := range []string{
		"categories",
		"brands",
		"tags",
		"products",
		"customers",
		"customer_addresses",
		"warehouses",
	} {
		for key := range repository.CatalogSortColumns(resource) {
			assertCatalogSortColumnExecutes(t, db, ctx, resource, key)
		}
	}
}

func assertCatalogSortColumnExecutes(t *testing.T, db *sql.DB, ctx context.Context, resource, key string) {
	t.Helper()
	sort := repository.Sort{Column: key, Direction: "asc"}
	var err error
	switch resource {
	case "categories":
		_, err = (repository.CategoryRepository{DB: db}).List(ctx, "", 1, 10, sort)
	case "brands":
		_, err = (repository.BrandRepository{DB: db}).List(ctx, "", 1, 10, sort)
	case "tags":
		_, err = (repository.TagRepository{DB: db}).List(ctx, "", 1, 10, sort)
	case "products":
		_, err = (repository.ProductRepository{DB: db}).List(ctx, "", 1, 10, sort)
	case "customers":
		_, err = (repository.CustomerRepository{DB: db}).List(ctx, "", 1, 10, sort)
	case "customer_addresses":
		_, err = (repository.CustomerAddressRepository{DB: db}).List(ctx, "", 1, 10, sort)
	case "warehouses":
		_, err = (repository.WarehouseRepository{DB: db}).List(ctx, "", 1, 10, sort)
	}
	if err != nil {
		t.Fatalf("%s/%s: %v", resource, key, err)
	}
}

func assertAdvertisedIdentitySorts(t *testing.T, db *sql.DB, ctx context.Context) {
	t.Helper()
	for key := range repository.UserSortColumns() {
		if _, err := (repository.UserRepository{DB: db}).Users(ctx, "", repository.Sort{Column: key}); err != nil {
			t.Fatalf("users/%s: %v", key, err)
		}
	}
	for key := range repository.RoleSortColumns() {
		if _, err := (repository.RoleRepository{DB: db}).Roles(ctx, repository.Sort{Column: key}); err != nil {
			t.Fatalf("roles/%s: %v", key, err)
		}
	}
	for key := range repository.PermissionSortColumns() {
		if _, err := (repository.PermissionRepository{DB: db}).Permissions(
			ctx,
			"",
			repository.Sort{Column: key},
		); err != nil {
			t.Fatalf("permissions/%s: %v", key, err)
		}
	}
	for key := range orders.SortColumns() {
		if _, err := (orders.Repository{DB: db}).List(
			ctx,
			1,
			10,
			orders.Filters{Sort: repository.Sort{Column: key}},
		); err != nil {
			t.Fatalf("orders/%s: %v", key, err)
		}
	}
	for key := range inventory.SortColumns() {
		if _, err := (inventory.Repository{DB: db}).List(
			ctx,
			0,
			0,
			1,
			10,
			repository.Sort{Column: key},
		); err != nil {
			t.Fatalf("inventory/%s: %v", key, err)
		}
	}
}

func assertNumericSortOrdering(t *testing.T, db *sql.DB, ctx context.Context, f testutil.Fixture) {
	t.Helper()
	// Currency and stock quantities must order by numbers, not formatted strings.
	for _, total := range []int{100, 2, 50} {
		if _, err := db.Exec(
			`INSERT INTO orders(customer_id,warehouse_id,status,total_vnd,recipient_name,phone,address_line,city) 
					VALUES($1,$2,'draft',$3,'Recipient','123','Address','City')`,
			f.Customer,
			f.Warehouse,
			total,
		); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := (orders.Repository{DB: db}).List(
		ctx,
		1,
		10,
		orders.Filters{Sort: repository.Sort{Column: "total", Direction: "asc"}},
	)
	if err != nil || len(rows) != 3 || rows[0].Cells[3] != "2" || rows[2].Cells[3] != "100" {
		t.Fatalf("numeric orders: %#v %v", rows, err)
	}
	if _, err := db.Exec(
		`INSERT INTO inventory_balances(warehouse_id,product_id,quantity) VALUES($1,$2,100),($1,$3,2)`,
		f.Warehouse,
		f.Product,
		f.Product2,
	); err != nil {
		t.Fatal(err)
	}
	stock, err := (inventory.Repository{DB: db}).List(
		ctx,
		0,
		0,
		1,
		10,
		repository.Sort{Column: "quantity", Direction: "asc"},
	)
	if err != nil || stock[0].Cells[3] != "2" {
		t.Fatalf("numeric inventory: %#v %v", stock, err)
	}
}

func TestReferenceSortingUsesLabelsAndStableTies(t *testing.T) {
	db := testutil.Database(t)
	ctx := testutil.SystemContext()
	f := testutil.Seed(t, db)
	var zulu, alpha int64
	for name, dest := range map[string]*int64{"Zulu": &zulu, "Alpha": &alpha} {
		if err := db.QueryRow("INSERT INTO brands(name) VALUES($1) RETURNING id", name).Scan(dest); err != nil {
			t.Fatal(err)
		}
	}
	for _, value := range []struct {
		sku   string
		brand *int64
	}{
		{"SORT-Z", &zulu},
		{"SORT-A2", &alpha},
		{"SORT-A1", &alpha},
		{"SORT-NULL", nil},
	} {
		if _, err := db.Exec(
			`INSERT INTO products(category_id,brand_id,sku,name,price_vnd,status) 
					VALUES($1,$2,$3,'Sort reference',1,'active')`,
			f.Category,
			value.brand,
			value.sku,
		); err != nil {
			t.Fatal(err)
		}
	}
	for _, direction := range []string{"asc", "desc"} {
		products, err := (repository.ProductRepository{DB: db}).List(
			ctx,
			"Sort reference",
			1,
			10,
			repository.Sort{Column: "brand_id", Direction: direction},
		)
		if err != nil {
			t.Fatal(err)
		}
		expected := "SORT-A2"
		if direction == "desc" {
			expected = "SORT-Z"
		}
		if products[0].SKU != expected || products[len(products)-1].SKU != "SORT-NULL" {
			t.Fatalf("reference sort %s: %#v", direction, products)
		}
	}
}
