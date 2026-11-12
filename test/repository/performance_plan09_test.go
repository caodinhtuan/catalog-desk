package repository_test

import (
	"context"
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
	type sample struct {
		Dataset       int
		Case, Variant string
		Run           int
		SQL           string
		Args          []any
		ClientMS      float64
		Plan          json.RawMessage
	}
	report := struct {
		At, Go, Scope string
		Samples       []sample
	}{At: time.Now().UTC().Format(time.RFC3339), Go: runtime.Version(), Scope: "single worker, no race/HTTP/Redis; pgx captures actual repository SQL; EXPLAIN ANALYZE BUFFERS, alternating 3 runs; disposable schema; existing migration indexes only"}
	previous := 0
	for _, n := range []int{1000, 10000} {
		if _, err := db.Exec(`INSERT INTO products(category_id,sku,name,price_vnd,status) SELECT $1,'SCALE-'||lpad(n::text,5,'0'),'Product '||n,100+n,CASE WHEN n%10=0 THEN 'inactive' ELSE 'active' END FROM generate_series($2::int,$3::int) n`, f.Category, previous+1, n); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO orders(customer_id,warehouse_id,status,total_vnd,recipient_name,phone,address_line,city) SELECT $1,$2,CASE WHEN n%10=0 THEN 'confirmed' ELSE 'draft' END,0,'Recipient','123','Street','HCM' FROM generate_series($3::int,$4::int) n`, f.Customer, f.Warehouse, previous+1, n); err != nil {
			t.Fatal(err)
		}
		previous = n
		for _, table := range []string{"products", "orders", "customers", "warehouses"} {
			if _, err := db.Exec("ANALYZE " + table); err != nil {
				t.Fatal(err)
			}
		}
		for _, c := range []struct {
			name, q string
			page    int
		}{{"empty-first", "", 1}, {"empty-deep", "", n/20 - 1}, {"common", "Product", 1}, {"rare", "SCALE-00001", 1}, {"status-substring", "inactive", 1}, {"numeric-category", "1", 1}} {
			probe.take()
			r := repository.ProductRepository{DB: traced}
			if _, err := r.List(ctx, c.q, c.page, 20); err != nil {
				t.Fatal(err)
			}
			if _, err := r.Count(ctx, c.q); err != nil {
				t.Fatal(err)
			}
			queries := probe.take()
			for qi, q := range queries {
				for run := 1; run <= 3; run++ {
					for _, variant := range []string{"before", "after"} {
						sql := q.SQL
						if variant == "before" {
							sql = strings.Replace(sql, "$1::text=''", "strpos(lower(concat_ws(' ',category_id::text,brand_id::text,sku::text,name::text,price_vnd::text,status::text)),lower($1))>0", 1)
						}
						var plan []byte
						start := time.Now()
						if err := db.QueryRowContext(ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+sql, q.Args...).Scan(&plan); err != nil {
							t.Fatal(err)
						}
						kind := "list"
						if qi == 1 {
							kind = "count"
						}
						report.Samples = append(report.Samples, sample{n + 2, c.name + "-" + kind, variant, run, sql, q.Args, float64(time.Since(start)) / 1e6, plan})
					}
				}
			}
		}
		for _, c := range []struct {
			name   string
			page   int
			filter orders.Filters
		}{{"orders-first", 1, orders.Filters{}}, {"orders-deep", n/20 - 1, orders.Filters{}}, {"orders-filter", 1, orders.Filters{Status: "draft", CustomerID: f.Customer}}} {
			probe.take()
			if _, err := (orders.Repository{DB: traced}).List(ctx, c.page, 20, c.filter); err != nil {
				t.Fatal(err)
			}
			for _, q := range probe.take() {
				for run := 1; run <= 3; run++ {
					var plan []byte
					start := time.Now()
					if err := db.QueryRowContext(ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+q.SQL, q.Args...).Scan(&plan); err != nil {
						t.Fatal(err)
					}
					report.Samples = append(report.Samples, sample{n, c.name, "unchanged", run, q.SQL, q.Args, float64(time.Since(start)) / 1e6, plan})
				}
			}
		}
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
