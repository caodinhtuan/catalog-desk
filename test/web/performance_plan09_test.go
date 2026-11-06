package web_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"catalog-desk/test/testutil"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

func TestPlan09HTTPReport(t *testing.T) {
	path := os.Getenv("PLAN09_HTTP_REPORT")
	if path == "" {
		t.Skip("set PLAN09_HTTP_REPORT for opt-in local HTTP handler measurement")
	}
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
	b := authenticatedBrowser(t, traced, "manager")
	type sample struct {
		Dataset, Run, Requests, PageSize, Bytes, NativeOptions                       int
		Path                                                                         string
		P50MS, P95MS, SQLPerRequest, AllocatedBytesPerRequest, AllocationsPerRequest float64
	}
	report := struct {
		At, Go, Scope string
		Samples       []sample
	}{
		At:    time.Now().UTC().Format(time.RFC3339),
		Go:    runtime.Version(),
		Scope: "production HTTP handler via httptest, no TCP/browser; one worker, no race, Redis disabled; cold business reads, warm DB after one warmup; 3 runs x 30 requests; pgx SQL calls and runtime MemStats; disposable schema",
	}
	previous := 0
	for _, n := range []int{1000, 10000} {
		if _, err := db.Exec(
			`INSERT INTO categories(name) SELECT 'Ref category '||n FROM generate_series($1::int,$2::int) n`,
			previous+1,
			n,
		); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(
			`INSERT INTO brands(name) SELECT 'Ref brand '||n FROM generate_series($1::int,$2::int) n`,
			previous+1,
			n,
		); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(
			`INSERT INTO products(category_id,brand_id,sku,name,price_vnd,status)
					SELECT c.id,
					       CASE WHEN c.id%10=0 THEN NULL ELSE b.id END,
					       'HTTP-'||c.id,
					       'HTTP product '||c.id,
					       100,
					       'active'
					FROM categories c 
					    JOIN brands b ON b.name=replace(c.name,'category','brand')
					WHERE c.id>$1 AND c.id<=$2`,
			previous+1,
			n+1,
		); err != nil {
			t.Fatal(err)
		}
		previous = n
		for _, table := range []string{"categories", "brands", "products"} {
			if _, err := db.Exec("ANALYZE " + table); err != nil {
				t.Fatal(err)
			}
		}
		for _, path := range []string{
			"/products?page_size=10",
			"/products?page_size=100",
			"/products/1",
			"/inventory",
			"/lookups/inventory-read/products",
		} {
			b.request("GET", path, nil, 200)
			for run := 1; run <= 3; run++ {
				runtime.GC()
				counter.count.Store(0)
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				const requests = 30
				durations := make([]time.Duration, requests)
				responseBytes, options := 0, 0
				for i := range durations {
					at := time.Now()
					w := b.request("GET", path, nil, 200)
					durations[i] = time.Since(at)
					responseBytes = w.Body.Len()
					options = bytes.Count(w.Body.Bytes(), []byte("<option"))
				}
				runtime.ReadMemStats(&after)
				slices.Sort(durations)
				size := 0
				if path == "/products?page_size=10" {
					size = 10
				}
				if path == "/products?page_size=100" {
					size = 100
				}
				report.Samples = append(
					report.Samples,
					sample{
						n,
						run,
						requests,
						size,
						responseBytes,
						options,
						path,
						float64(durations[requests/2]) / 1e6,
						float64(durations[requests*95/100]) / 1e6,
						float64(counter.count.Load()) / requests,
						float64(after.TotalAlloc-before.TotalAlloc) / requests,
						float64(after.Mallocs-before.Mallocs) / requests,
					},
				)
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
	t.Log(fmt.Sprintf("wrote %d samples", len(report.Samples)))
}
