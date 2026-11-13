package cache_test

import (
	"catalog-desk/internal/cache"
	"catalog-desk/internal/repository"
	"catalog-desk/test/testutil"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

type queryCounter struct{ count atomic.Int64 }

type readCacheResult struct {
	Requests, Concurrency    int
	SourceSelects            int64
	DurationMS, P50MS, P95MS float64
	PoolWaits                int64
	PoolWaitMS               float64
}

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.count.Add(1)
	return ctx
}
func (c *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// Opt-in measurement without race instrumentation; pgx traces actual SQL calls.
func TestReadCachePerformanceReport(t *testing.T) {
	path := os.Getenv("DB_CACHE_BENCH_REPORT")
	if path == "" {
		t.Skip("set DB_CACHE_BENCH_REPORT for opt-in local benchmark")
	}
	db := testutil.Database(t)
	c, _, _, _ := unstarted(t, nil)
	ctx := testutil.SystemContext()
	f := testutil.Seed(t, db)
	if _, err := db.Exec(`INSERT INTO products(category_id,sku,name,price_vnd,status) SELECT $1,'BENCH-'||n,'Benchmark product '||n,100,'active' FROM generate_series(1,500) n`, f.Category); err != nil {
		t.Fatal(err)
	}
	startRepositoryCache(t, db, c)
	var schema string
	if err := db.QueryRow("SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	pg, err := pgx.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	pg.RuntimeParams["search_path"] = schema
	counter := &queryCounter{}
	pg.Tracer = counter
	traced := stdlib.OpenDB(*pg)
	traced.SetMaxOpenConns(10)
	defer traced.Close()
	if err = traced.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	work := func(c *cache.Cache) error {
		if _, err := (repository.WorkspaceRepository{DB: traced, Cache: c}).Get(ctx); err != nil {
			return err
		}
		_, err := (repository.CatalogOptions{DB: traced, Cache: c}).List(ctx, "products")
		return err
	}
	baseline := runReadCacheSample(t, nil, traced, counter, work)
	if err := work(c); err != nil {
		t.Fatal(err)
	} // Warm both entries outside the sample.
	warm := runReadCacheSample(t, c, traced, counter, work)
	if warm.SourceSelects > baseline.SourceSelects/10 {
		t.Fatalf("query reduction below 90%%: %d/%d", warm.SourceSelects, baseline.SourceSelects)
	}
	worker := repository.CacheInvalidationRepository{DB: db, Cache: c}
	at := time.Now()
	for range 10 {
		if _, _, _, err := worker.Drain(ctx); err != nil {
			t.Fatal(err)
		}
	}
	report := struct {
		MeasuredAt                                  string
		DatasetProducts                             int
		DBOnly, WarmCache                           readCacheResult
		QueryReductionPercent, IdleWorkerPollMeanMS float64
		Scope                                       string
	}{time.Now().UTC().Format(time.RFC3339), 502, baseline, warm, 100 * (1 - float64(warm.SourceSelects)/float64(baseline.SourceSelects)), float64(time.Since(at)) / 1e6 / 10, "Local repository workload: workspace + all product options per request, 8 workers, no HTTP/session/authz queries; actual SQL calls counted by pgx tracer on production repository APIs. Idle poll includes Redis PING and two outbox SELECTs plus transaction BEGIN/COMMIT. No distributed load or production claims."}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log(string(data))
}

func runReadCacheSample(t *testing.T, c *cache.Cache, traced *sql.DB, counter *queryCounter, work func(*cache.Cache) error) readCacheResult {
	t.Helper()
	const samples = 1000
	const concurrency = 8
	counter.count.Store(0)
	before := traced.Stats()
	durations := make([]time.Duration, samples)
	errs := make(chan error, samples)
	var cursor atomic.Int64
	var wg sync.WaitGroup
	started := time.Now()
	for range concurrency {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				n := int(cursor.Add(1)) - 1
				if n >= samples {
					return
				}
				at := time.Now()
				err := work(c)
				durations[n] = time.Since(at)
				if err != nil {
					errs <- err
				}
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(started)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	after := traced.Stats()
	return readCacheResult{samples, concurrency, counter.count.Load(), float64(elapsed) / 1e6, float64(durations[samples/2]) / 1e6, float64(durations[samples*95/100]) / 1e6, after.WaitCount - before.WaitCount, float64(after.WaitDuration-before.WaitDuration) / 1e6}
}
