package cache_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"catalog-desk/internal/cache"
	"catalog-desk/internal/config"
	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/seed"
	"catalog-desk/test/testutil"
)

func drain(t *testing.T, db *sql.DB, c *cache.Cache) {
	t.Helper()
	r := repository.CacheInvalidationRepository{DB: db, Cache: c}
	for range 20 {
		done, _, _, err := r.Drain(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if done {
			return
		}
	}
	t.Fatal("outbox did not drain")
}

func startRepositoryCache(t *testing.T, db *sql.DB, c *cache.Cache) {
	t.Helper()
	worker := repository.CacheInvalidationRepository{DB: db, Cache: c}
	c.Start(context.Background(), worker.Drain)
	awaitHit(t, c, func() {
		if _, err := (repository.WorkspaceRepository{DB: db, Cache: c}).Get(testutil.SystemContext()); err != nil {
			t.Fatal(err)
		}
	})
}

type repositoryMutationCase struct {
	name   string
	save   func() (int64, error)
	update func(int64) error
	del    func(int64) error
}

func TestWorkspaceHitSaveRollbackAndOtherInstance(t *testing.T) {
	db := testutil.Database(t)
	c, _, cfg, rc := unstarted(t, nil)
	ctx := testutil.SystemContext()
	other, err := cache.New(cfg, rc, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	startRepositoryCache(t, db, c)
	r := repository.WorkspaceRepository{DB: db, Cache: c}
	startRepositoryCache(t, db, other)
	second := repository.WorkspaceRepository{DB: db, Cache: other}
	initial, err := r.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Any accidental SQL on a warm hit blocks behind this exclusive table lock.
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("LOCK TABLE workspace_settings IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	request, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	hit, err := second.Get(request)
	cancel()
	_ = tx.Rollback()
	if err != nil || hit.Name != initial.Name {
		t.Fatalf("warm hit touched DB: %v", err)
	}
	changed := initial
	changed.Name = "New workspace"
	if err = r.Save(ctx, changed); err != nil {
		t.Fatal(err)
	}
	got, err := second.Get(ctx)
	if err != nil || got.Name != changed.Name {
		t.Fatalf("cross-instance stale: %+v %v", got, err)
	}
	before := c.Stats().Invalidations
	changed.Name = ""
	if err = r.Save(ctx, changed); err == nil {
		t.Fatal("invalid workspace committed")
	}
	if c.Stats().Invalidations != before {
		t.Fatal("rollback invalidated cache")
	}
	got, err = r.Get(ctx)
	if err != nil || got.Name != "New workspace" {
		t.Fatalf("rollback changed data: %+v %v", got, err)
	}
	drain(t, db, c)
}

func TestOptionsPermissionsAndEveryRepositoryMutation(t *testing.T) {
	db := testutil.Database(t)
	c, _, _, _ := unstarted(t, nil)
	ctx := testutil.SystemContext()
	f := testutil.Seed(t, db)
	startRepositoryCache(t, db, c)
	opts := repository.CatalogOptions{DB: db, Cache: c}
	assertCatalogOptionsCacheAndActiveProducts(t, db, c, ctx, f, opts)
	productRepo := repository.ProductRepository{DB: db, Cache: c}
	tests := repositoryMutationCases(db, c, ctx, f, productRepo)
	assertEveryRepositoryMutation(t, ctx, opts, tests)
	assertCustomerAddressCascadeInvalidation(t, ctx, db, f, opts, c)
}

func assertCatalogOptionsCacheAndActiveProducts(t *testing.T,
	db *sql.DB,
	c *cache.Cache,
	ctx context.Context,
	f testutil.Fixture,
	opts repository.CatalogOptions) {
	t.Helper()
	for _, name := range []string{
		"categories",
		"brands",
		"tags",
		"products",
		"customers",
		"customer_addresses",
		"warehouses",
	} {
		if _, err := opts.List(ctx, name); err != nil {
			t.Fatal(err)
		}
		hits := c.Stats().Hits
		if _, err := opts.List(ctx, name); err != nil || c.Stats().Hits != hits+1 {
			t.Fatalf("%s not cached: %v", name, err)
		}
		denied, err := opts.List(context.Background(), name)
		if err != nil || len(denied) != 0 {
			t.Fatalf("permission bypass %s: %v", name, err)
		}
	}
	assertActiveProductOptionsInvalidate(t, db, c, ctx, f, opts)
}

func assertActiveProductOptionsInvalidate(t *testing.T,
	db *sql.DB,
	c *cache.Cache,
	ctx context.Context,
	f testutil.Fixture,
	opts repository.CatalogOptions) {
	t.Helper()
	if _, err := opts.ActiveProducts(ctx); err != nil {
		t.Fatal(err)
	}
	productRepo := repository.ProductRepository{DB: db, Cache: c}
	p, err := productRepo.Get(ctx, f.Product)
	if err != nil {
		t.Fatal(err)
	}
	p.Status = "inactive"
	if _, err = productRepo.Save(ctx, p, nil); err != nil {
		t.Fatal(err)
	}
	all, err := opts.List(ctx, "products")
	if err != nil {
		t.Fatal(err)
	}
	active, err := opts.ActiveProducts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || len(active) != 1 {
		t.Fatalf("active/all invalidation: %d/%d", len(active), len(all))
	}
}

func repositoryMutationCases(db *sql.DB,
	c *cache.Cache,
	ctx context.Context,
	f testutil.Fixture,
	productRepo repository.ProductRepository) []repositoryMutationCase {
	return []repositoryMutationCase{
		{
			"brands", func() (int64, error) {
				return (repository.BrandRepository{DB: db, Cache: c}).Save(ctx, model.Brand{Name: "Created"})
			}, func(id int64) error {
				_, e := (repository.BrandRepository{DB: db, Cache: c}).Save(
					ctx,
					model.Brand{BaseModeRecord: model.BaseModeRecord{ID: id}, Name: "Updated"},
				)
				return e
			}, func(id int64) error { return (repository.BrandRepository{DB: db, Cache: c}).Delete(ctx, id) },
		},
		{
			"categories", func() (int64, error) {
				return (repository.CategoryRepository{DB: db, Cache: c}).Save(ctx, model.Category{Name: "Created"})
			}, func(id int64) error {
				_, e := (repository.CategoryRepository{DB: db, Cache: c}).Save(
					ctx,
					model.Category{BaseModeRecord: model.BaseModeRecord{ID: id}, Name: "Updated"},
				)
				return e
			}, func(id int64) error { return (repository.CategoryRepository{DB: db, Cache: c}).Delete(ctx, id) },
		},
		{
			"tags", func() (int64, error) {
				return (repository.TagRepository{DB: db, Cache: c}).Save(ctx, model.Tag{Name: "Created"})
			}, func(id int64) error {
				_, e := (repository.TagRepository{DB: db, Cache: c}).Save(
					ctx,
					model.Tag{BaseModeRecord: model.BaseModeRecord{ID: id}, Name: "Updated"},
				)
				return e
			}, func(id int64) error { return (repository.TagRepository{DB: db, Cache: c}).Delete(ctx, id) },
		},
		{
			"warehouses", func() (int64, error) {
				return (repository.WarehouseRepository{DB: db, Cache: c}).Save(
					ctx,
					model.Warehouse{Code: "NEW", Name: "Created", Status: "active"},
				)
			}, func(id int64) error {
				_, e := (repository.WarehouseRepository{DB: db, Cache: c}).Save(
					ctx,
					model.Warehouse{
						BaseModeRecord: model.BaseModeRecord{ID: id},
						Code:           "NEW",
						Name:           "Updated",
						Status:         "active",
					},
				)
				return e
			}, func(id int64) error { return (repository.WarehouseRepository{DB: db, Cache: c}).Delete(ctx, id) },
		},
		{
			"customers", func() (int64, error) {
				return (repository.CustomerRepository{DB: db, Cache: c}).Save(
					ctx,
					model.Customer{Email: "new@example.test", FullName: "Created", Status: "active"},
				)
			}, func(id int64) error {
				_, e := (repository.CustomerRepository{DB: db, Cache: c}).Save(
					ctx,
					model.Customer{
						BaseModeRecord: model.BaseModeRecord{ID: id},
						Email:          "new@example.test",
						FullName:       "Updated",
						Status:         "active",
					},
				)
				return e
			}, func(id int64) error { return (repository.CustomerRepository{DB: db, Cache: c}).Delete(ctx, id) },
		},
		{
			"customer_addresses", func() (int64, error) {
				return (repository.CustomerAddressRepository{DB: db, Cache: c}).Save(
					ctx,
					model.CustomerAddress{
						CustomerID:    f.Customer,
						RecipientName: "Created",
						Phone:         "123",
						AddressLine:   "Street",
						City:          "HCM",
					},
				)
			}, func(id int64) error {
				_, e := (repository.CustomerAddressRepository{DB: db, Cache: c}).Save(
					ctx,
					model.CustomerAddress{
						BaseModeRecord: model.BaseModeRecord{ID: id},
						CustomerID:     f.Customer,
						RecipientName:  "Updated",
						Phone:          "123",
						AddressLine:    "Street",
						City:           "HCM",
					},
				)
				return e
			}, func(id int64) error { return (repository.CustomerAddressRepository{DB: db, Cache: c}).Delete(ctx, id) },
		},
		{
			"products", func() (int64, error) {
				return productRepo.Save(
					ctx,
					model.Product{CategoryID: f.Category, SKU: "NEW", Name: "Created", PriceVND: 100, Status: "active"},
					nil,
				)
			}, func(id int64) error {
				_, e := productRepo.Save(
					ctx,
					model.Product{
						BaseModeRecord: model.BaseModeRecord{ID: id},
						CategoryID:     f.Category,
						SKU:            "NEW",
						Name:           "Updated",
						PriceVND:       100,
						Status:         "inactive",
					},
					nil,
				)
				return e
			}, func(id int64) error { return productRepo.Delete(ctx, id) },
		},
	}
}

func assertEveryRepositoryMutation(t *testing.T,
	ctx context.Context,
	opts repository.CatalogOptions,
	tests []repositoryMutationCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { assertRepositoryMutationCase(t, ctx, opts, tt) })
	}
}

func assertRepositoryMutationCase(t *testing.T,
	ctx context.Context,
	opts repository.CatalogOptions,
	tt repositoryMutationCase) {
	t.Helper()
	before, err := opts.List(ctx, tt.name)
	if err != nil {
		t.Fatal(err)
	}
	id, err := tt.save()
	if err != nil {
		t.Fatal(err)
	}
	assertMutationCreated(t, ctx, opts, tt.name, before)
	if err = tt.update(id); err != nil {
		t.Fatal(err)
	}
	assertMutationUpdated(t, ctx, opts, tt.name, id)
	if err = tt.del(id); err != nil {
		t.Fatal(err)
	}
	assertMutationDeleted(t, ctx, opts, tt.name, len(before))
}

func assertMutationCreated(t *testing.T,
	ctx context.Context,
	opts repository.CatalogOptions,
	name string,
	before []repository.Option) {
	t.Helper()
	after, err := opts.List(ctx, name)
	if err != nil || len(after) != len(before)+1 {
		t.Fatalf("create: %v", err)
	}
}

func assertMutationUpdated(t *testing.T,
	ctx context.Context,
	opts repository.CatalogOptions,
	name string,
	id int64) {
	t.Helper()
	after, err := opts.List(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	for _, option := range after {
		if option.Value != fmt.Sprint(id) {
			continue
		}
		if !strings.Contains(option.Label, "Updated") {
			t.Fatalf("stale update: %+v", option)
		}
		return
	}
	t.Fatal("updated entry missing")
}

func assertMutationDeleted(t *testing.T,
	ctx context.Context,
	opts repository.CatalogOptions,
	name string,
	beforeCount int) {
	t.Helper()
	after, err := opts.List(ctx, name)
	if err != nil || len(after) != beforeCount {
		t.Fatalf("delete: %v", err)
	}
}

func assertCustomerAddressCascadeInvalidation(t *testing.T,
	ctx context.Context,
	db *sql.DB,
	f testutil.Fixture,
	opts repository.CatalogOptions,
	c *cache.Cache) {
	t.Helper()
	if err := (repository.CustomerRepository{DB: db, Cache: c}).Delete(ctx, f.Customer); err != nil {
		t.Fatal(err)
	}
	addresses, err := opts.List(ctx, "customer_addresses")
	if err != nil || len(addresses) != 0 {
		t.Fatalf("cascade: %+v %v", addresses, err)
	}
}

func TestOutboxDirectSQLRollbackTruncateAndCrashRetry(t *testing.T) {
	db := testutil.Database(t)
	c, client, _, _ := unstarted(t, nil)
	ctx := testutil.SystemContext()
	startRepositoryCache(t, db, c)
	r := repository.WorkspaceRepository{DB: db, Cache: c}
	drain(t, db, c)
	_, _ = r.Get(ctx)
	if _, err := db.Exec("UPDATE workspace_settings SET name='SQL update' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	// Simulate crash before synchronous DEL: only the durable event remains.
	drain(t, db, c)
	got, err := r.Get(ctx)
	if err != nil || got.Name != "SQL update" {
		t.Fatalf("direct SQL retry: %+v %v", got, err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec("UPDATE workspace_settings SET name='Rolled back' WHERE id=1")
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback()
	var n int
	if err = db.QueryRow("SELECT count(*) FROM cache_invalidation_outbox").Scan(&n); err != nil || n != 0 {
		t.Fatalf("rollback event: %d %v", n, err)
	}
	if _, err = db.Exec("INSERT INTO tags(name) VALUES('Before truncate'); TRUNCATE tags CASCADE"); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow("SELECT count(*) FROM cache_invalidation_outbox WHERE resource='tags'").Scan(&n); err != nil || n < 2 {
		t.Fatalf("truncate event: %d %v", n, err)
	}
	if err = client.Do(ctx, "CLIENT", "PAUSE", 300, "ALL").Err(); err != nil {
		t.Fatal(err)
	}
	outbox := repository.CacheInvalidationRepository{DB: db, Cache: c}
	_, _, _, err = outbox.Drain(ctx)
	if err == nil {
		t.Fatal("expected Redis outage")
	}
	if err = db.QueryRow("SELECT count(*) FROM cache_invalidation_outbox").Scan(&n); err != nil || n == 0 {
		t.Fatal("failed invalidation lost event")
	}
	time.Sleep(350 * time.Millisecond)
	drain(t, db, c)
	t.Setenv("DEMO_PASSWORD", "CacheTestsPassword123!")
	if err = seed.ResetAndRun(ctx, db); err != nil {
		t.Fatal(err)
	}
	drain(t, db, c)
}

func TestWorkerStartupGateAndConcurrentAck(t *testing.T) {
	db := testutil.Database(t)
	c, _, cfg, rc := unstarted(t, nil)
	ctx := testutil.SystemContext()
	startRepositoryCache(t, db, c)
	r := repository.WorkspaceRepository{DB: db, Cache: c}
	_, _ = r.Get(ctx)
	if _, err := db.Exec("UPDATE workspace_settings SET name='New startup value' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	assertOtherCacheWaitsForStartupDrain(t, db, cfg, rc, ctx)
	assertConcurrentAckRetainsLockedEvent(t, db, c, ctx)
}

func assertOtherCacheWaitsForStartupDrain(t *testing.T,
	db *sql.DB,
	cfg config.DBCacheConfig,
	rc config.RedisConfig,
	ctx context.Context) {
	t.Helper()
	other, err := cache.New(cfg, rc, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	worker := repository.CacheInvalidationRepository{DB: db, Cache: other}
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	other.Start(
		ctx, func(ctx context.Context) (bool, int64, int64, error) {
			once.Do(func() { close(entered); <-release })
			return worker.Drain(ctx)
		},
	)
	<-entered
	got, err := (repository.WorkspaceRepository{DB: db, Cache: other}).Get(ctx)
	close(release)
	if err != nil || got.Name != "New startup value" {
		t.Fatalf("startup served stale hit: %+v %v", got, err)
	}
	for deadline := time.Now().Add(3 * time.Second); ; {
		var n int
		_ = db.QueryRow("SELECT count(*) FROM cache_invalidation_outbox").Scan(&n)
		if n == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("worker did not drain")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func assertConcurrentAckRetainsLockedEvent(t *testing.T,
	db *sql.DB,
	c *cache.Cache,
	ctx context.Context) {
	t.Helper()
	if _, err := db.Exec("INSERT INTO tags(name) VALUES('first')"); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var lockedID int64
	if err = tx.QueryRow("SELECT id FROM cache_invalidation_outbox ORDER BY id LIMIT 1 FOR UPDATE").Scan(&lockedID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO brands(name) VALUES('second')"); err != nil {
		t.Fatal(err)
	}
	done, _, _, err := (repository.CacheInvalidationRepository{DB: db, Cache: c}).Drain(ctx)
	if err != nil || done {
		t.Fatalf("locked event treated as drained: %v %v", done, err)
	}
	var survives bool
	if err = tx.QueryRow(
		"SELECT EXISTS(SELECT 1 FROM cache_invalidation_outbox WHERE id=$1)",
		lockedID,
	).Scan(&survives); err != nil || !survives {
		t.Fatal("ack removed locked event")
	}
	_ = tx.Rollback()
}
