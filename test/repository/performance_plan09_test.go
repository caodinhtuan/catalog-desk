package repository_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"catalog-desk/internal/modules/orders"
	"catalog-desk/internal/repository"
	"catalog-desk/test/testutil"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

type capturedQuery struct {
	SQL  string
	Args []any
}
type planProbe struct {
	mu      sync.Mutex
	queries []capturedQuery
}

type planSample struct {
	Dataset       int
	Case, Variant string
	Run           int
	SQL           string
	Args          []any
	ClientMS      float64
	Plan          json.RawMessage
}

type planReport struct {
	At, Go, Scope string
	Samples       []planSample
}

func (p *planProbe) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.queries = append(p.queries, capturedQuery{q.SQL, append([]any(nil), q.Args...)})
	return ctx
}
func (p *planProbe) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}
func (p *planProbe) take() []capturedQuery {
	p.mu.Lock()
	defer p.mu.Unlock()
	v := p.queries
	p.queries = nil
	return v
}

func TestPlan09QueryReport(t *testing.T) {
	path := os.Getenv("PLAN09_QUERY_REPORT")
	if path == "" {
		t.Skip("set PLAN09_QUERY_REPORT for opt-in disposable DB plans")
	}
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	ctx := testutil.SystemContext()
	var schema string
	if err := db.QueryRow("SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgx.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	probe := &planProbe{}
	cfg.Tracer = probe
	cfg.RuntimeParams["search_path"] = schema
	traced := stdlib.OpenDB(*cfg)
	defer traced.Close()
	report := planReport{
		At:    time.Now().UTC().Format(time.RFC3339),
		Go:    runtime.Version(),
		Scope: "single worker, no race/HTTP/Redis; pgx captures actual repository SQL; EXPLAIN ANALYZE BUFFERS, alternating 3 runs; disposable schema; existing migration indexes only"}
	previous := 0
	for _, n := range []int{1000, 10000} {
		insertPlanDataset(t, db, f, previous+1, n)
		previous = n
		analyzePlanTables(t, db)
		report.Samples = append(report.Samples, collectProductPlanSamples(t, db, traced, probe, ctx, n)...)
		report.Samples = append(report.Samples, collectOrderPlanSamples(t, db, traced, probe, ctx, f, n)...)
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, append(data, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %d plan samples to %s", len(report.Samples), path)
}

func insertPlanDataset(t *testing.T, db *sql.DB, fixture testutil.Fixture, from, to int) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO products(category_id,sku,name,price_vnd,status) 
								SELECT $1,'SCALE-'||lpad(n::text,5,'0'),'Product '||n,100+n,
										CASE WHEN n%10=0 THEN 'inactive' ELSE 'active' END 
								FROM generate_series($2::int,$3::int) n`, fixture.Category, from, to); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO orders(customer_id,warehouse_id,status,total_vnd,recipient_name,phone,address_line,city) 
									SELECT $1,$2,
									CASE WHEN n%10=0 THEN 'confirmed' ELSE 'draft' END,0,'Recipient','123','Street','HCM'
									FROM generate_series($3::int,$4::int) n`,
		fixture.Customer,
		fixture.Warehouse,
		from,
		to); err != nil {
		t.Fatal(err)
	}
}

func analyzePlanTables(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, table := range []string{"products", "orders", "customers", "warehouses"} {
		if _, err := db.Exec("ANALYZE " + table); err != nil {
			t.Fatal(err)
		}
	}
}

func collectProductPlanSamples(t *testing.T,
	db *sql.DB,
	traced *sql.DB,
	probe *planProbe,
	ctx context.Context,
	dataset int) []planSample {
	t.Helper()
	cases := []struct {
		name, query string
		page        int
	}{
		{"empty-first", "", 1},
		{"empty-deep", "", dataset/20 - 1},
		{"common", "Product", 1},
		{"rare", "SCALE-00001", 1},
		{"status-substring", "inactive", 1},
		{"numeric-category", "1", 1},
	}
	var samples []planSample
	repo := repository.ProductRepository{DB: traced}
	for _, testCase := range cases {
		probe.take()
		if _, err := repo.List(ctx, testCase.query, testCase.page, 20); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.Count(ctx, testCase.query); err != nil {
			t.Fatal(err)
		}
		for queryIndex, query := range probe.take() {
			samples = append(samples, productQueryPlans(t, db, ctx, dataset, testCase.name, queryIndex, query)...)
		}
	}
	return samples
}

func productQueryPlans(t *testing.T,
	db *sql.DB,
	ctx context.Context,
	dataset int,
	name string,
	queryIndex int,
	query capturedQuery) []planSample {
	t.Helper()
	kind := "list"
	if queryIndex == 1 {
		kind = "count"
	}
	var samples []planSample
	for run := 1; run <= 3; run++ {
		for _, variant := range []string{"before", "after"} {
			sql := query.SQL
			if variant == "before" {
				sql = strings.Replace(sql,
					"$1::text=''",
					"strpos(lower(concat_ws(' ',category_id::text,brand_id::text,sku::text,name::text,price_vnd::text,status::text)),lower($1))>0", 1)
			}
			plan, elapsed := explainPlan(t, db, ctx, sql, query.Args)
			samples = append(samples, planSample{
				dataset + 2,
				name + "-" + kind,
				variant,
				run,
				sql,
				query.Args,
				elapsed,
				plan})
		}
	}
	return samples
}

func collectOrderPlanSamples(t *testing.T,
	db,
	traced *sql.DB,
	probe *planProbe,
	ctx context.Context,
	fixture testutil.Fixture,
	dataset int) []planSample {
	t.Helper()
	cases := []struct {
		name   string
		page   int
		filter orders.Filters
	}{
		{"orders-first", 1, orders.Filters{}},
		{"orders-deep", dataset/20 - 1, orders.Filters{}},
		{"orders-filter", 1, orders.Filters{Status: "draft", CustomerID: fixture.Customer}},
	}
	var samples []planSample
	repo := orders.Repository{DB: traced}
	for _, testCase := range cases {
		probe.take()
		if _, err := repo.List(ctx, testCase.page, 20, testCase.filter); err != nil {
			t.Fatal(err)
		}
		for _, query := range probe.take() {
			for run := 1; run <= 3; run++ {
				plan, elapsed := explainPlan(t, db, ctx, query.SQL, query.Args)
				samples = append(samples,
					planSample{
						dataset,
						testCase.name,
						"unchanged",
						run,
						query.SQL,
						query.Args,
						elapsed,
						plan})
			}
		}
	}
	return samples
}

func explainPlan(t *testing.T, db *sql.DB, ctx context.Context, sql string, args []any) (json.RawMessage, float64) {
	t.Helper()
	var plan []byte
	start := time.Now()
	if err := db.QueryRowContext(ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+sql, args...).Scan(&plan); err != nil {
		t.Fatal(err)
	}
	return plan, float64(time.Since(start)) / 1e6
}
