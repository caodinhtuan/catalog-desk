package web_test

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"catalog-desk/internal/security"
	"catalog-desk/test/testutil"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

type queryCounter struct{ count atomic.Int64 }

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.count.Add(1)
	return ctx
}
func (c *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// Protect the documented product list query budget when infrastructure changes.
func TestProductsRequestQueryBudget(t *testing.T) {
	db := testutil.Database(t)
	testutil.Seed(t, db)
	var schema string
	if err := db.QueryRow("SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgx.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.RuntimeParams["search_path"] = schema
	counter := &queryCounter{}
	cfg.Tracer = counter
	traced := stdlib.OpenDB(*cfg)
	traced.SetMaxOpenConns(10)
	defer func(traced *sql.DB) {
		err := traced.Close()
		if err != nil {
		}
	}(traced)
	browser := authenticatedBrowser(t, traced, "manager")
	counter.count.Store(0)
	before := traced.Stats()
	browser.request("GET", "/products?page_size=10", nil, 200)
	after := traced.Stats()
	queries := counter.count.Load()
	t.Logf(
		"products queries=%d; max connections=%d; in use after=%d; waits=%d; wait duration=%s",
		queries,
		after.MaxOpenConnections,
		after.InUse,
		after.WaitCount-before.WaitCount,
		after.WaitDuration-before.WaitDuration,
	)
	if queries < 1 || queries > 6 {
		t.Fatalf("product request exceeded query budget: %d", queries)
	}
	if after.InUse != 0 {
		t.Fatal("request leaked a database connection")
	}
}

func TestIdentityRequestQueryBudgets(t *testing.T) {
	setup := testutil.Database(t)
	var schema string
	if err := setup.QueryRow("SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	hash, err := security.HashPassword("Query-budget-identity-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := setup.Exec(
		"INSERT INTO users(full_name,email,password_hash,role) VALUES('Budget Admin','budget-admin@example.test',$1,'admin')",
		hash,
	); err != nil {
		t.Fatal(err)
	}

	cfg, err := pgx.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.RuntimeParams["search_path"] = schema
	counter := &queryCounter{}
	cfg.Tracer = counter
	traced := stdlib.OpenDB(*cfg)
	traced.SetMaxOpenConns(10)
	defer func(traced *sql.DB) {
		err := traced.Close()
		if err != nil {
		}
	}(traced)

	b := &browser{t: t, h: newHandler(traced)}
	b.request("GET", "/login", nil, 200)
	counter.count.Store(0)
	b.request(
		"POST", "/login", url.Values{
			"email":    {"budget-admin@example.test"},
			"password": {"Query-budget-identity-password"},
		}, 303,
	)
	if got := counter.count.Load(); got != 10 {
		t.Fatalf("login queries=%d, want 10", got)
	}

	counter.count.Store(0)
	b.request("GET", "/users", nil, 200)
	if got := counter.count.Load(); got != 5 {
		t.Fatalf("users page queries=%d, want 5", got)
	}

	counter.count.Store(0)
	b.request("GET", "/roles/new", nil, 200)
	if got := counter.count.Load(); got != 3 {
		t.Fatalf("new role page queries=%d, want 3", got)
	}
	if strings.TrimSpace(b.session.Value) == "" {
		t.Fatal("login did not issue an identity session")
	}
}

func TestMultiRoleRequestDoesNotAddQueriesPerRole(t *testing.T) {
	db := testutil.Database(t)
	testutil.Seed(t, db)
	var schema string
	if err := db.QueryRow("SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgx.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.RuntimeParams["search_path"] = schema
	counter := &queryCounter{}
	cfg.Tracer = counter
	traced := stdlib.OpenDB(*cfg)
	defer func(traced *sql.DB) {
		err := traced.Close()
		if err != nil {
		}
	}(traced)
	browser := authenticatedBrowser(t, traced, "manager")
	for _, statement := range []string{
		"INSERT INTO roles(code,name) SELECT 'budget_role_'||n,'Budget role '||n FROM generate_series(1,16) n",
		`INSERT INTO role_permissions(role_code,permission_code) 
			SELECT code,'catalog.products:read' 
			FROM roles 
			WHERE code LIKE 'budget_role_%'`,
		`INSERT INTO user_roles(user_id,role_code) 
			SELECT u.id,r.code 
			FROM users u 
			    CROSS JOIN roles r 
			WHERE u.email='manager@example.test' AND r.code LIKE 'budget_role_%'`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	counter.count.Store(0)
	browser.request("GET", "/products?page_size=10", nil, 200)
	if count := counter.count.Load(); count != 6 {
		t.Fatalf("17-role product request queries=%d, want 6", count)
	}
	t.Log("17 assigned roles: Products still uses 6 queries")
}

func TestPermissionButtonsHaveConstantQueryBudget(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	var schema string
	if err := db.QueryRow("SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgx.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.RuntimeParams["search_path"] = schema
	counter := &queryCounter{}
	cfg.Tracer = counter
	traced := stdlib.OpenDB(*cfg)
	defer func(traced *sql.DB) {
		err := traced.Close()
		if err != nil {
		}
	}(traced)
	browser := authenticatedBrowser(t, traced, "manager")
	if _, err := db.Exec(
		`INSERT INTO products(category_id,sku,name,price_vnd,status) 
				SELECT $1,'BUDGET-'||n,'Budget product '||n,100,'active' 
				FROM generate_series(1,110) n`,
		f.Category,
	); err != nil {
		t.Fatal(err)
	}
	var previous int64
	for _, size := range []string{"10", "100"} {
		counter.count.Store(0)
		browser.request("GET", "/products?page_size="+size, nil, 200)
		got := counter.count.Load()
		t.Logf("permission buttons page_size=%s queries=%d", size, got)
		if got > 6 || got < 1 {
			t.Fatalf("permission UI exceeded budget: %d", got)
		}
		if previous != 0 && got != previous {
			t.Fatal("query count grows with rendered rows", previous, got)
		}
		previous = got
	}
}
