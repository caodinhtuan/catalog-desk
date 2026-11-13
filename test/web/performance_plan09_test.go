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

type plan09HTTPSample struct {
	Dataset, Run, Requests, PageSize, Bytes, NativeOptions                       int
	Path                                                                         string
	P50MS, P95MS, SQLPerRequest, AllocatedBytesPerRequest, AllocationsPerRequest float64
}

type plan09HTTPReport struct {
	At, Go, Scope string
	Samples       []plan09HTTPSample
}

type httpReportMeasurement struct {
	dataset, run, requests, responseBytes, options int
	path                                           string
	durations                                      []time.Duration
	counter                                        *queryCounter
	before, after                                  runtime.MemStats
}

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
	defer traced.Close()
	b := authenticatedBrowser(t, traced, "manager")
	report := plan09HTTPReport{
		At:    time.Now().UTC().Format(time.RFC3339),
		Go:    runtime.Version(),
		Scope: "production HTTP handler via httptest, no TCP/browser; one worker, no race, Redis disabled; cold business reads, warm DB after one warmup; 3 runs x 30 requests; pgx SQL calls and runtime MemStats; disposable schema",
	}
	previous := 0
	for _, n := range []int{1000, 10000} {
		insertHTTPReportDataset(t, db, previous+1, n)
		previous = n
		for _, path := range []string{
			"/products?page_size=10",
			"/products?page_size=100",
			"/products/1",
			"/inventory",
			"/lookups/inventory-read/products",
		} {
			b.request("GET", path, nil, 200)
			report.Samples = append(report.Samples, measureHTTPReportPath(t, b, counter, n, path)...)
		}
	}
	writeHTTPReport(t, path, report)
}

func insertHTTPReportDataset(t *testing.T, db *sql.DB, start, end int) {
	t.Helper()
	queries := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO categories(name) SELECT 'Ref category '||n FROM generate_series($1::int,$2::int) n`, []any{start, end}},
		{`INSERT INTO brands(name) SELECT 'Ref brand '||n FROM generate_series($1::int,$2::int) n`, []any{start, end}},
		{`INSERT INTO products(category_id,brand_id,sku,name,price_vnd,status)
			SELECT c.id,CASE WHEN c.id%10=0 THEN NULL ELSE b.id END,'HTTP-'||c.id,'HTTP product '||c.id,100,'active'
			FROM categories c JOIN brands b ON b.name=replace(c.name,'category','brand') WHERE c.id>$1 AND c.id<=$2`, []any{start, end + 1}},
	}
	for _, item := range queries {
		if _, err := db.Exec(item.query, item.args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"categories", "brands", "products"} {
		if _, err := db.Exec("ANALYZE " + table); err != nil {
			t.Fatal(err)
		}
	}
}

func measureHTTPReportPath(t *testing.T, b *browser, counter *queryCounter, dataset int, path string) []plan09HTTPSample {
	t.Helper()
	samples := make([]plan09HTTPSample, 0, 3)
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
		samples = append(samples, makeHTTPReportSample(httpReportMeasurement{
			dataset: dataset, run: run, requests: requests, responseBytes: responseBytes,
			options: options, path: path, durations: durations, counter: counter,
			before: before, after: after,
		}))
	}
	return samples
}

func makeHTTPReportSample(measurement httpReportMeasurement) plan09HTTPSample {
	pageSize := 0
	if measurement.path == "/products?page_size=10" {
		pageSize = 10
	}
	if measurement.path == "/products?page_size=100" {
		pageSize = 100
	}
	return plan09HTTPSample{
		Dataset: measurement.dataset, Run: measurement.run, Requests: measurement.requests, PageSize: pageSize,
		Bytes: measurement.responseBytes, NativeOptions: measurement.options, Path: measurement.path,
		P50MS:                    float64(measurement.durations[measurement.requests/2]) / 1e6,
		P95MS:                    float64(measurement.durations[measurement.requests*95/100]) / 1e6,
		SQLPerRequest:            float64(measurement.counter.count.Load()) / float64(measurement.requests),
		AllocatedBytesPerRequest: float64(measurement.after.TotalAlloc-measurement.before.TotalAlloc) / float64(measurement.requests),
		AllocationsPerRequest:    float64(measurement.after.Mallocs-measurement.before.Mallocs) / float64(measurement.requests),
	}
}

func writeHTTPReport(t *testing.T, path string, report plan09HTTPReport) {
	t.Helper()
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, append(data, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	t.Log(fmt.Sprintf("wrote %d samples", len(report.Samples)))
}
