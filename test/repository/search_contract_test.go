package repository_test

import (
	"context"
	"testing"

	"catalog-desk/internal/repository"
	"catalog-desk/test/testutil"
)

func TestCatalogSearchContract(t *testing.T) {
	db := testutil.Database(t)
	testutil.Seed(t, db)
	ctx := testutil.SystemContext()
	product := repository.ProductRepository{DB: db}
	for _, c := range []struct {
		q string
		n int
	}{
		{"", 2},
		{"COF-001", 1},
		{"cof-001", 1},
		{"coffee", 2},
		{"120000", 1},
		{"active", 2},
		{"inactive", 0},
		{"1", 2},
		{"%", 0},
		{"_", 0},
		{"' OR TRUE --", 0},
	} {
		count, err := product.Count(ctx, c.q)
		if err != nil || count != c.n {
			t.Fatalf("product count %q=%d want %d: %v", c.q, count, c.n, err)
		}
		rows, err := product.List(ctx, c.q, 1, 10)
		if err != nil || len(rows) != c.n {
			t.Fatalf("product list %q=%d: %v", c.q, len(rows), err)
		}
	}
	type counter interface {
		Count(context.Context, string) (int, error)
	}
	for _, c := range []struct {
		repo counter
		q    string
		want int
	}{
		{repository.CategoryRepository{DB: db}, "COFFEE", 1},
		{repository.CustomerRepository{DB: db}, "TUAN@", 1},
		{repository.CustomerAddressRepository{DB: db}, "nguyen hue", 1},
		{repository.WarehouseRepository{DB: db}, "hcm", 1},
		{repository.BrandRepository{DB: db}, "", 0},
		{repository.TagRepository{DB: db}, "", 0},
	} {
		n, err := c.repo.Count(ctx, c.q)
		if err != nil || n != c.want {
			t.Fatalf("%T %q: %d want %d: %v", c.repo, c.q, n, c.want, err)
		}
	}
}
