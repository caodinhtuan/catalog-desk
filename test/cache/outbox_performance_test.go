package cache_test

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

	"catalog-desk/internal/cache"
	"catalog-desk/internal/repository"
	"catalog-desk/test/testutil"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

type outboxTimer struct {
	mu    sync.Mutex
	start time.Time
	locks []float64
}

func (p *outboxTimer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	p.mu.Lock()
	defer p.mu.Unlock()
	if strings.Contains(q.SQL, "SELECT id,resource") {
		p.start = time.Now()
	}
	return context.WithValue(ctx, outboxTimerKey{}, q.SQL)
}

type outboxTimerKey struct{}

type outboxReportSample struct {
	TableBytes                                          int64
	Events, Run, Batches                                int
	Distribution                                        string
	ObserveMS, DrainMS, MaxTransactionMS, Invalidations float64
	ObservePlan                                         json.RawMessage
}

type outboxReport struct {
	At, Go, Scope string
	Samples       []outboxReportSample
}

type outboxReportDependencies struct {
	db     *sql.DB
	repo   repository.CacheInvalidationRepository
	cache  *cache.Cache
	timing *outboxTimer
}

type outboxReportCase struct {
	events       int
	distribution string
	run          int
}

func (p *outboxTimer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
	if sql, _ := ctx.Value(outboxTimerKey{}).(string); strings.EqualFold(strings.TrimSpace(sql), "commit") {
		p.mu.Lock()
		defer p.mu.Unlock()
		if !p.start.IsZero() {
			p.locks = append(p.locks, float64(time.Since(p.start))/1e6)
			p.start = time.Time{}
		}
	}
}
func TestPlan09OutboxReport(t *testing.T) {
	path := os.Getenv("PLAN09_OUTBOX_REPORT")
	if path == "" {
		t.Skip("set PLAN09_OUTBOX_REPORT for opt-in disposable backlog measurement")
	}
	db := testutil.Database(t)
	c, _, _, _ := unstarted(t, nil)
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
	timing := &outboxTimer{}
	pg.Tracer = timing
	traced := stdlib.OpenDB(*pg)
	defer traced.Close()
	r := repository.CacheInvalidationRepository{DB: traced, Cache: c}
	report := outboxReport{
		At:    time.Now().UTC().Format(time.RFC3339),
		Go:    runtime.Version(),
		Scope: "one direct drainer, batch=100, real isolated Redis and disposable PostgreSQL schema; startup lifecycle completed; no race/load parallel; transaction span SELECT start to COMMIT end is upper bound on row lock hold; worker scheduling delay excluded"}
	dependencies := outboxReportDependencies{db: db, repo: r, cache: c, timing: timing}
	for _, n := range []int{1000, 10000} {
		for _, distribution := range []string{"same-resource", "mixed-eight"} {
			for run := 1; run <= 3; run++ {
				report.Samples = append(report.Samples, runOutboxReportSample(t, dependencies, outboxReportCase{events: n, distribution: distribution, run: run}))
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
	t.Logf("wrote %d samples", len(report.Samples))
}

func runOutboxReportSample(t *testing.T, dependencies outboxReportDependencies, sampleCase outboxReportCase) outboxReportSample {
	t.Helper()
	db, r, c, timing := dependencies.db, dependencies.repo, dependencies.cache, dependencies.timing
	events, distribution, run := sampleCase.events, sampleCase.distribution, sampleCase.run
	ctx := context.Background()
	if _, err := db.Exec(`INSERT INTO cache_invalidation_outbox(resource,created_at) 
									SELECT CASE WHEN $2='same-resource' THEN 'tags' 
											ELSE (ARRAY['workspace_settings','categories','brands','tags',
												'products','customers','customer_addresses','warehouses'])[1+n%8] 
											END,
											now()-interval '1 hour' 
									FROM generate_series(1,$1::int) n`,
		events,
		distribution); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("ANALYZE cache_invalidation_outbox"); err != nil {
		t.Fatal(err)
	}
	var tableBytes int64
	if err := db.QueryRow("SELECT pg_total_relation_size('cache_invalidation_outbox')").
		Scan(&tableBytes); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	pending, _, err := r.Observe(ctx)
	observeMS := float64(time.Since(started)) / 1e6
	if err != nil || pending != int64(events) {
		t.Fatalf("observation=%d err=%v", pending, err)
	}
	plan := explainOutboxObservation(t, db)
	before := c.Stats().Invalidations
	timing.mu.Lock()
	timing.locks = nil
	timing.mu.Unlock()
	drainStarted := time.Now()
	batches := drainOutboxReportBacklog(t, ctx, r, events)
	drainMS := float64(time.Since(drainStarted)) / 1e6
	return outboxReportSample{
		tableBytes,
		events,
		run,
		batches,
		distribution,
		observeMS,
		drainMS,
		maxOutboxTransactionMS(timing),
		float64(c.Stats().Invalidations - before),
		plan}
}

func explainOutboxObservation(t *testing.T, db *sql.DB) json.RawMessage {
	t.Helper()
	var plan []byte
	if err := db.QueryRow(
		`EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) 
				SELECT count(*),COALESCE(EXTRACT(EPOCH FROM clock_timestamp()-min(created_at))::bigint,0) 
				FROM cache_invalidation_outbox`).
		Scan(&plan); err != nil {
		t.Fatal(err)
	}
	return plan
}

func drainOutboxReportBacklog(t *testing.T,
	ctx context.Context,
	r repository.CacheInvalidationRepository,
	events int) int {
	t.Helper()
	batches := 0
	for {
		done, _, _, err := r.Drain(ctx)
		if err != nil {
			t.Fatal(err)
		}
		batches++
		if done {
			return batches
		}
		if batches > events/100+1 {
			t.Fatal("unbounded drain")
		}
	}
}

func maxOutboxTransactionMS(timing *outboxTimer) float64 {
	timing.mu.Lock()
	defer timing.mu.Unlock()
	maxLock := float64(0)
	for _, duration := range timing.locks {
		maxLock = max(maxLock, duration)
	}
	return maxLock
}
