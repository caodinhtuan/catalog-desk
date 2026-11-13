package authorization_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"catalog-desk/internal/authorization"
	"catalog-desk/internal/config"
	"catalog-desk/internal/model"
	"catalog-desk/internal/modules/identity"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/server"
	"catalog-desk/test/testutil"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
)

type reportTracer struct{ queries atomic.Uint64 }

func (c *reportTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.queries.Add(1)
	return ctx
}
func (*reportTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

type measuredStore struct {
	authorization.Store
	mu            sync.Mutex
	key           string
	durations     []time.Duration
	read, written uint64
}

func (s *measuredStore) Get(ctx context.Context, key string) ([]byte, error) {
	start := time.Now()
	b, e := s.Store.Get(ctx, key)
	s.mu.Lock()
	s.durations = append(s.durations, time.Since(start))
	s.read += uint64(len(b))
	s.mu.Unlock()
	return b, e
}
func (s *measuredStore) Set(ctx context.Context, key string, b []byte, ttl time.Duration) error {
	start := time.Now()
	e := s.Store.Set(ctx, key, b, ttl)
	s.mu.Lock()
	s.key = key
	s.durations = append(s.durations, time.Since(start))
	if e == nil {
		s.written += uint64(len(b))
	}
	s.mu.Unlock()
	return e
}
func (s *measuredStore) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.durations = nil
	s.read = 0
	s.written = 0
}

type reportRow struct {
	Roles                                                                                             int `json:"roles"`
	Surface, Mode                                                                                     string
	Concurrency, Samples                                                                              int
	P50MS, P95MS, P99MS, ThroughputPerSecond                                                          float64
	QueriesPerRequest, AppCPUUSPerRequest, AllocBytesPerRequest, AllocationsPerRequest                float64
	AppRSSKiB, AppPeakRSSKiB                                                                          int64
	RedisReadBytesPerRequest, RedisWriteBytesPerRequest, RedisP50MS, RedisP95MS, RedisCPUUSPerRequest float64
	RedisMemoryBytes                                                                                  int64
	CacheHits, SnapshotLoads                                                                          uint64
}
type revokeResult struct {
	Roles, Instances, AllowedAfterCommit int
	DenialLatencyMS                      []float64
}
type performanceReport struct {
	GeneratedUTC, GoVersion, Platform    string
	CPUs, GOMAXPROCS, Products, PageSize int
	Rows                                 []reportRow
	Revoke                               []revokeResult
}

func percentile(v []time.Duration, p float64) float64 {
	if len(v) == 0 {
		return 0
	}
	copyOf := slices.Clone(v)
	slices.Sort(copyOf)
	return float64(copyOf[max(0, int(math.Ceil(float64(len(copyOf))*p))-1)]) / float64(time.Millisecond)
}
func cpuUsage() (float64, int64) {
	var r syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &r)
	return float64(r.Utime.Sec+r.Stime.Sec)*1e6 + float64(r.Utime.Usec+r.Stime.Usec), r.Maxrss
}
func rssKiB() int64 {
	data, e := os.ReadFile("/proc/self/statm")
	if e != nil {
		return 0
	}
	v := strings.Fields(string(data))
	if len(v) < 2 {
		return 0
	}
	pages, _ := strconv.ParseInt(v[1], 10, 64)
	return pages * int64(os.Getpagesize()) / 1024
}
func redisInfo(t *testing.T, c *redis.Client) (float64, int64) {
	t.Helper()
	s, e := c.Info(context.Background(), "cpu", "memory").Result()
	if e != nil {
		t.Fatal(e)
	}
	var cpu float64
	var memory int64
	for line := range strings.SplitSeq(s, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		if key == "used_cpu_sys" || key == "used_cpu_user" {
			n, _ := strconv.ParseFloat(value, 64)
			cpu += n
		}
		if key == "used_memory" {
			memory, _ = strconv.ParseInt(value, 10, 64)
		}
	}
	return cpu * 1e6, memory
}

// Opt-in measurement, deliberately separate from race tests and normal CI correctness runs.
// All mutations and cache eviction target an isolated schema and owned Redis subprocess.
func TestAuthorizationPerformanceReport(t *testing.T) {
	output, samples := authorizationReportOptions(t)
	run := newAuthorizationReportRun(t)
	defer run.close()

	for _, roleCount := range []int{1, 8} {
		assignBenchmarkRoles(t, run, roleCount)
		runScenarios(t, run, roleCount, samples)
		runRevocationScenario(t, run, roleCount)
	}
	writeAuthorizationReport(t, output, run.report)
}

type authorizationReportRun struct {
	db      *sql.DB
	raw     string
	actorID int64
	tracer  *reportTracer
	store   *authorization.RedisStore
	cfg     config.RedisConfig
	control *redis.Client
	logger  *slog.Logger
	report  performanceReport
}

func authorizationReportOptions(t *testing.T) (string, int) {
	t.Helper()
	output := os.Getenv("AUTHZ_BENCH_REPORT")
	if output == "" {
		t.Skip("set AUTHZ_BENCH_REPORT to write a local measurement artifact")
	}
	if err := config.LoadEnv(); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Fatal("TEST_DATABASE_URL is required for an explicit benchmark")
	}
	if _, err := exec.LookPath("redis-server"); err != nil {
		t.Fatal("redis-server is required for an explicit benchmark")
	}
	samples := 300
	if raw := os.Getenv("AUTHZ_BENCH_SAMPLES"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 50 || parsed > 5000 {
			t.Fatal("AUTHZ_BENCH_SAMPLES must be 50..5000")
		}
		samples = parsed
	}
	return output, samples
}

func newAuthorizationReportRun(t *testing.T) *authorizationReportRun {
	t.Helper()
	base := testutil.Database(t)
	testutil.Seed(t, base)
	raw, actorID := session(t, base)
	seedBenchmarkProducts(t, base)
	db, tracer := benchmarkDatabase(t, readCurrentSchema(t, base))
	store, cfg := redisStore(t)
	return &authorizationReportRun{
		db: db, raw: raw, actorID: actorID, tracer: tracer, store: store, cfg: cfg,
		control: benchmarkRedisControl(t, cfg),
		logger:  slog.New(slog.NewTextHandler(io.Discard, nil)), report: newPerformanceReport(),
	}
}

func (run *authorizationReportRun) close() {
	_ = run.db.Close()
	_ = run.control.Close()
}

func seedBenchmarkProducts(t *testing.T, db *sql.DB) {
	t.Helper()
	_, err := db.Exec(
		`INSERT INTO products(category_id,sku,name,price_vnd,status)
		SELECT (SELECT min(id) FROM categories), 'BENCH-'||g, 'Benchmark product '||g, 100000, 'active'
		FROM generate_series(1,178)g`,
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("UPDATE authorization_policy SET mode='granular'")
	if err != nil {
		t.Fatal(err)
	}
}

func readCurrentSchema(t *testing.T, db *sql.DB) string {
	t.Helper()
	var schema string
	if err := db.QueryRow("SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	return schema
}

func benchmarkDatabase(t *testing.T, schema string) (*sql.DB, *reportTracer) {
	t.Helper()
	pc, err := pgx.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	pc.RuntimeParams["search_path"] = schema
	tracer := &reportTracer{}
	pc.Tracer = tracer
	db := stdlib.OpenDB(*pc)
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(10)
	return db, tracer
}

func benchmarkRedisControl(t *testing.T, cfg config.RedisConfig) *redis.Client {
	t.Helper()
	rcfg, err := redis.ParseURL(cfg.URL)
	if err != nil {
		t.Fatal(err)
	}
	return redis.NewClient(rcfg)
}

func newPerformanceReport() performanceReport {
	return performanceReport{
		GeneratedUTC: time.Now().UTC().Format(time.RFC3339),
		GoVersion:    runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH,
		CPUs: runtime.NumCPU(), GOMAXPROCS: runtime.GOMAXPROCS(0), Products: 180, PageSize: 10,
	}
}

func assignBenchmarkRoles(t *testing.T, run *authorizationReportRun, count int) {
	t.Helper()
	for i := range count {
		code := fmt.Sprintf("bench_role_%d", i)
		insertBenchmarkRole(t, run.db, code)
		grantBenchmarkPermissions(t, run.db, code)
		assignBenchmarkRole(t, run.db, run.actorID, code, i == 0)
	}
}

func insertBenchmarkRole(t *testing.T, db *sql.DB, code string) {
	t.Helper()
	_, err := db.Exec("INSERT INTO roles(code,name) VALUES($1,$1) ON CONFLICT DO NOTHING", code)
	if err != nil {
		t.Fatal(err)
	}
}

func grantBenchmarkPermissions(t *testing.T, db *sql.DB, code string) {
	t.Helper()
	_, err := db.Exec(
		`INSERT INTO role_permissions(role_code,permission_code)
		SELECT $1,permission_code FROM resource_permissions
		ON CONFLICT(role_code,permission_code) DO NOTHING`, code,
	)
	if err != nil {
		t.Fatal(err)
	}
}

func assignBenchmarkRole(t *testing.T, db *sql.DB, actorID int64, code string, primary bool) {
	t.Helper()
	if primary {
		_, err := db.Exec("UPDATE users SET role=$2 WHERE id=$1", actorID, code)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	_, err := db.Exec("INSERT INTO user_roles(user_id,role_code) VALUES($1,$2) ON CONFLICT DO NOTHING", actorID, code)
	if err != nil {
		t.Fatal(err)
	}
}

type benchmarkScenario struct {
	roles, concurrency, samples int
	surface, mode               string
}

func runScenarios(t *testing.T, run *authorizationReportRun, roles, samples int) {
	t.Helper()
	for _, surface := range []string{"resolver", "http-products"} {
		for _, mode := range []string{"db-only", "redis-cold", "redis-miss", "redis-warm"} {
			for _, concurrency := range benchmarkConcurrency(mode) {
				scenario := benchmarkScenario{
					roles:       roles,
					surface:     surface,
					mode:        mode,
					concurrency: concurrency,
					samples:     benchmarkSampleCount(mode, samples),
				}
				row := runBenchmarkScenario(t, run, scenario)
				run.report.Rows = append(run.report.Rows, row)
				logBenchmarkRow(t, row)
			}
		}
	}
}

func benchmarkConcurrency(mode string) []int {
	levels := []int{1}
	if mode == "db-only" || mode == "redis-warm" {
		levels = append(levels, 4)
	}
	return levels
}

func benchmarkSampleCount(mode string, samples int) int {
	if mode == "redis-cold" {
		return max(50, samples/3)
	}
	return samples
}

type benchmarkRuntime struct {
	resolver *authorization.Resolver
	server   *httptest.Server
	request  func() error
}

func runBenchmarkScenario(t *testing.T, run *authorizationReportRun, scenario benchmarkScenario) reportRow {
	t.Helper()
	localCfg := run.cfg
	localCfg.Prefix = fmt.Sprintf(
		"bench:%d:%s:%s:%d",
		scenario.roles,
		scenario.surface,
		scenario.mode,
		scenario.concurrency,
	)
	measured := &measuredStore{Store: run.store}
	runtime := newBenchmarkRuntime(t, run, scenario, measured, localCfg)
	defer closeBenchmarkRuntime(runtime)
	warmBenchmark(t, runtime.request)
	beforeStats := resolverStats(runtime.resolver)
	measured.reset()
	metrics := measureBenchmark(t, run, scenario, measured, localCfg, runtime.request)
	row := buildReportRow(scenario, metrics)
	addRedisMetrics(&row, measured)
	addResolverMetrics(t, &row, runtime.resolver, beforeStats, scenario)
	validateQueryBudget(t, row, scenario)
	return row
}

func newBenchmarkRuntime(
	t *testing.T,
	run *authorizationReportRun,
	scenario benchmarkScenario,
	measured *measuredStore,
	cfg config.RedisConfig,
) benchmarkRuntime {
	var resolverInstance *authorization.Resolver
	var resolve func(context.Context, string) (*model.User, error)
	if scenario.mode == "db-only" {
		resolve = (identity.Identity{DB: run.db}).Session
	} else {
		resolverInstance = resolver(t, repository.SessionRepository{DB: run.db}, measured, cfg)
		resolve = resolverInstance.Session
	}
	runtime := benchmarkRuntime{resolver: resolverInstance}
	if scenario.surface == "http-products" {
		runtime.server = httptest.NewServer(
			server.NewHandler(
				config.DefaultHTTP(),
				server.Dependencies{DB: run.db, Logger: run.logger, Authorization: resolverInstance},
			),
		)
		runtime.request = httpBenchmarkRequest(runtime.server, runtime.server.Client(), run.raw)
		return runtime
	}
	runtime.request = resolverBenchmarkRequest(resolve, run.raw)
	return runtime
}

func resolverBenchmarkRequest(resolve func(context.Context, string) (*model.User, error), raw string) func() error {
	return func() error {
		user, err := resolve(context.Background(), raw)
		if err == nil && !user.Allows("catalog.products:read") {
			return fmt.Errorf("benchmark actor lacks read")
		}
		return err
	}
}

func httpBenchmarkRequest(server *httptest.Server, client *http.Client, raw string) func() error {
	return func() error {
		req, err := http.NewRequest("GET", server.URL+"/products?page_size=10", nil)
		if err != nil {
			return err
		}
		req.AddCookie(&http.Cookie{Name: "catalog_session", Value: raw})
		response, err := client.Do(req)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(io.Discard, response.Body)
		closeErr := response.Body.Close()
		if closeErr != nil {
			return closeErr
		}
		if response.StatusCode != http.StatusOK {
			return fmt.Errorf("HTTP benchmark status %d", response.StatusCode)
		}
		return copyErr
	}
}

func closeBenchmarkRuntime(runtime benchmarkRuntime) {
	if runtime.resolver != nil {
		runtime.resolver.Close()
	}
	if runtime.server != nil {
		runtime.server.Close()
	}
}

func warmBenchmark(t *testing.T, request func() error) {
	t.Helper()
	// Warm DB connections, SQL preparations, templates and the Redis key outside measurements.
	for range 10 {
		if err := request(); err != nil {
			t.Fatal(err)
		}
	}
}

func resolverStats(resolverInstance *authorization.Resolver) authorization.Stats {
	if resolverInstance == nil {
		return authorization.Stats{}
	}
	return resolverInstance.Stats()
}

type benchmarkMetrics struct {
	durations                 []time.Duration
	elapsed                   time.Duration
	queries                   uint64
	cpuBefore, cpuAfter       float64
	peakRSS                   int64
	memoryBefore, memoryAfter runtime.MemStats
	redisBefore, redisAfter   float64
	redisMemory               int64
}

func measureBenchmark(
	t *testing.T,
	run *authorizationReportRun,
	scenario benchmarkScenario,
	measured *measuredStore,
	cfg config.RedisConfig,
	request func() error,
) benchmarkMetrics {
	t.Helper()
	runtime.GC()
	metrics := benchmarkMetrics{durations: make([]time.Duration, scenario.samples)}
	var memoryBefore runtime.MemStats
	runtime.ReadMemStats(&memoryBefore)
	metrics.memoryBefore = memoryBefore
	metrics.cpuBefore, _ = cpuUsage()
	metrics.redisBefore, _ = redisInfo(t, run.control)
	queryBefore := run.tracer.queries.Load()
	started := time.Now()
	metrics.durations = runBenchmarkWorkers(t, run, scenario, measured, cfg, request, metrics.durations)
	metrics.elapsed = time.Since(started)
	metrics.queries = run.tracer.queries.Load() - queryBefore
	metrics.cpuAfter, metrics.peakRSS = cpuUsage()
	runtime.ReadMemStats(&metrics.memoryAfter)
	metrics.redisAfter, metrics.redisMemory = redisInfo(t, run.control)
	return metrics
}

type benchmarkWorkerInput struct {
	run       *authorizationReportRun
	scenario  benchmarkScenario
	measured  *measuredStore
	cfg       config.RedisConfig
	request   func() error
	durations []time.Duration
	failures  chan<- error
	cursor    *atomic.Int64
}

func runBenchmarkWorkers(
	t *testing.T,
	run *authorizationReportRun,
	scenario benchmarkScenario,
	measured *measuredStore,
	cfg config.RedisConfig,
	request func() error,
	durations []time.Duration,
) []time.Duration {
	t.Helper()
	failures := make(chan error, scenario.concurrency)
	var cursor atomic.Int64
	var workers sync.WaitGroup
	for range scenario.concurrency {
		workers.Go(
			func() {
				benchmarkWorker(benchmarkWorkerInput{
					run: run, scenario: scenario, measured: measured, cfg: cfg,
					request: request, durations: durations, failures: failures, cursor: &cursor,
				})
			},
		)
	}
	workers.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	return durations
}

func benchmarkWorker(input benchmarkWorkerInput) {
	for {
		i := int(input.cursor.Add(1) - 1)
		if i >= len(input.durations) {
			return
		}
		fresh, err := prepareBenchmarkRequest(input.run, input.scenario, input.measured, input.cfg)
		if err != nil {
			input.failures <- err
			return
		}
		started := time.Now()
		err = input.request()
		input.durations[i] = time.Since(started)
		if fresh != nil {
			if closeErr := fresh.Close(); closeErr != nil {
				return
			}
		}
		if err != nil {
			input.failures <- err
			return
		}
	}
}

func prepareBenchmarkRequest(
	run *authorizationReportRun,
	scenario benchmarkScenario,
	measured *measuredStore,
	cfg config.RedisConfig,
) (*authorization.RedisStore, error) {
	if !isMissMode(scenario.mode) {
		return nil, nil
	}
	if err := run.control.Del(context.Background(), measured.key).Err(); err != nil {
		return nil, err
	}
	if scenario.mode != "redis-cold" {
		return nil, nil
	}
	fresh, err := authorization.NewRedis(cfg)
	if err != nil {
		return nil, err
	}
	measured.Store = fresh
	return fresh, nil
}

func buildReportRow(scenario benchmarkScenario, metrics benchmarkMetrics) reportRow {
	n := float64(scenario.samples)
	return reportRow{
		Roles:                 scenario.roles,
		Surface:               scenario.surface,
		Mode:                  scenario.mode,
		Concurrency:           scenario.concurrency,
		Samples:               scenario.samples,
		P50MS:                 percentile(metrics.durations, .50),
		P95MS:                 percentile(metrics.durations, .95),
		P99MS:                 percentile(metrics.durations, .99),
		ThroughputPerSecond:   n / metrics.elapsed.Seconds(),
		QueriesPerRequest:     float64(metrics.queries) / n,
		AppCPUUSPerRequest:    (metrics.cpuAfter - metrics.cpuBefore) / n,
		AllocBytesPerRequest:  float64(metrics.memoryAfter.TotalAlloc-metrics.memoryBefore.TotalAlloc) / n,
		AllocationsPerRequest: float64(metrics.memoryAfter.Mallocs-metrics.memoryBefore.Mallocs) / n,
		AppRSSKiB:             rssKiB(),
		AppPeakRSSKiB:         metrics.peakRSS,
		RedisMemoryBytes:      metrics.redisMemory,
		RedisCPUUSPerRequest:  (metrics.redisAfter - metrics.redisBefore) / n,
	}
}

func addRedisMetrics(row *reportRow, measured *measuredStore) {
	measured.mu.Lock()
	defer measured.mu.Unlock()
	n := float64(row.Samples)
	row.RedisReadBytesPerRequest = float64(measured.read) / n
	row.RedisWriteBytesPerRequest = float64(measured.written) / n
	row.RedisP50MS = percentile(measured.durations, .5)
	row.RedisP95MS = percentile(measured.durations, .95)
}

func addResolverMetrics(
	t *testing.T,
	row *reportRow,
	resolverInstance *authorization.Resolver,
	before authorization.Stats,
	scenario benchmarkScenario,
) {
	if resolverInstance == nil {
		return
	}
	defer resolverInstance.Close()
	after := resolverInstance.Stats()
	row.CacheHits = after.Hits - before.Hits
	row.SnapshotLoads = after.Loads - before.Loads
	if scenario.mode == "redis-warm" && row.CacheHits != uint64(row.Samples) {
		t.Fatalf("warm workload unexpectedly missed: %+v", *row)
	}
	if isMissMode(scenario.mode) && row.SnapshotLoads != uint64(row.Samples) {
		t.Fatalf("controlled miss did not load each snapshot: %+v", *row)
	}
}

func isMissMode(mode string) bool {
	return mode == "redis-cold" || mode == "redis-miss"
}

func validateQueryBudget(t *testing.T, row reportRow, scenario benchmarkScenario) {
	expected := 1.0
	if scenario.surface == "http-products" {
		expected = 6
	}
	if isMissMode(scenario.mode) {
		expected++
	}
	if row.QueriesPerRequest != expected {
		t.Fatalf("unexpected query budget: %+v", row)
	}
}

func logBenchmarkRow(t *testing.T, row reportRow) {
	t.Logf(
		"roles=%d %-13s %-10s c=%d p50=%.3fms p95=%.3fms queries=%.2f alloc=%.0fB",
		row.Roles,
		row.Surface,
		row.Mode,
		row.Concurrency,
		row.P50MS,
		row.P95MS,
		row.QueriesPerRequest,
		row.AllocBytesPerRequest,
	)
}

func runRevocationScenario(t *testing.T, run *authorizationReportRun, roles int) {
	t.Helper()
	a := resolver(t, repository.SessionRepository{DB: run.db}, run.store, run.cfg)
	b := resolver(t, repository.SessionRepository{DB: run.db}, run.store, run.cfg)
	allowed(t, a, run.raw, "catalog.products:update", true)
	allowed(t, b, run.raw, "catalog.products:update", true)
	commitBenchmarkRevocation(t, run.db)
	result := measureRevocation(t, []*authorization.Resolver{a, b}, run.raw, roles)
	a.Close()
	b.Close()
	if result.AllowedAfterCommit != 0 {
		t.Fatal("post-commit cached grant remained active")
	}
	run.report.Revoke = append(run.report.Revoke, result)
}

func commitBenchmarkRevocation(t *testing.T, db *sql.DB) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(
		`DELETE FROM role_permissions
		WHERE role_code LIKE 'bench_role_%' AND permission_code='catalog.products:update'`,
	); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func measureRevocation(t *testing.T, instances []*authorization.Resolver, raw string, roles int) revokeResult {
	t.Helper()
	result := revokeResult{Roles: roles, Instances: len(instances)}
	committed := time.Now()
	for _, instance := range instances {
		user, err := instance.Session(context.Background(), raw)
		if err != nil {
			t.Fatal(err)
		}
		if user.Allows("catalog.products:update") {
			result.AllowedAfterCommit++
		}
		result.DenialLatencyMS = append(
			result.DenialLatencyMS,
			float64(time.Since(committed))/float64(time.Millisecond),
		)
	}
	return result
}

func writeAuthorizationReport(t *testing.T, output string, report performanceReport) {
	t.Helper()
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(output, append(data, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	t.Logf("Report written to %s", output)
}
