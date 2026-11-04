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
		var e error
		samples, e = strconv.Atoi(raw)
		if e != nil || samples < 50 || samples > 5000 {
			t.Fatal("AUTHZ_BENCH_SAMPLES must be 50..5000")
		}
	}
	base := testutil.Database(t)
	testutil.Seed(t, base)
	raw, id := session(t, base)
	if _, e := base.Exec(
		`INSERT INTO products(category_id,sku,name,price_vnd,status)
 				SELECT (SELECT min(id) FROM categories),
 				       'BENCH-'||g,'Benchmark product '||g,
 				       100000,
 				       'active' 
 				FROM generate_series(1,178)g`,
	); e != nil {
		t.Fatal(e)
	}
	if _, e := base.Exec("UPDATE authorization_policy SET mode='granular'"); e != nil {
		t.Fatal(e)
	}
	var schema string
	if e := base.QueryRow("SELECT current_schema()").Scan(&schema); e != nil {
		t.Fatal(e)
	}
	pc, e := pgx.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	pc.RuntimeParams["search_path"] = schema
	tracer := &reportTracer{}
	pc.Tracer = tracer
	db := stdlib.OpenDB(*pc)
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(10)
	defer func(db *sql.DB) {
		err := db.Close()
		if err != nil {
		}
	}(db)
	store, cfg := redisStore(t)
	rcfg, e := redis.ParseURL(cfg.URL)
	if e != nil {
		t.Fatal(e)
	}
	control := redis.NewClient(rcfg)
	defer func(control *redis.Client) {
		err := control.Close()
		if err != nil {
		}
	}(control)
	report := performanceReport{
		GeneratedUTC: time.Now().UTC().Format(time.RFC3339),
		GoVersion:    runtime.Version(),
		Platform:     runtime.GOOS + "/" + runtime.GOARCH,
		CPUs:         runtime.NumCPU(),
		GOMAXPROCS:   runtime.GOMAXPROCS(0),
		Products:     180,
		PageSize:     10,
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, roles := range []int{1, 8} {
		for i := range roles {
			code := fmt.Sprintf("bench_role_%d", i)
			if _, e = db.Exec("INSERT INTO roles(code,name) VALUES($1,$1) ON CONFLICT DO NOTHING", code); e != nil {
				t.Fatal(e)
			}
			if _, e = db.Exec(
				`INSERT INTO role_permissions(role_code,permission_code) 
						SELECT $1,permission_code
						FROM resource_permissions 
						ON CONFLICT(role_code,permission_code) DO NOTHING`,
				code,
			); e != nil {
				t.Fatal(e)
			}
			if i == 0 {
				_, e = db.Exec("UPDATE users SET role=$2 WHERE id=$1", id, code)
			} else {
				_, e = db.Exec(
					"INSERT INTO user_roles(user_id,role_code) VALUES($1,$2) ON CONFLICT DO NOTHING",
					id,
					code,
				)
			}
			if e != nil {
				t.Fatal(e)
			}
		}
		for _, surface := range []string{"resolver", "http-products"} {
			for _, mode := range []string{"db-only", "redis-cold", "redis-miss", "redis-warm"} {
				concurrencyLevels := []int{1}
				if mode == "db-only" || mode == "redis-warm" {
					concurrencyLevels = append(concurrencyLevels, 4)
				}
				for _, concurrency := range concurrencyLevels {
					n := samples
					if mode == "redis-cold" {
						n = max(50, samples/3)
					}
					localCfg := cfg
					localCfg.Prefix = fmt.Sprintf("bench:%d:%s:%s:%d", roles, surface, mode, concurrency)
					measured := &measuredStore{Store: store}
					var r *authorization.Resolver
					var resolve func(context.Context, string) (*model.User, error)
					if mode == "db-only" {
						resolve = (identity.Identity{DB: db}).Session
					} else {
						r = resolver(t, repository.SessionRepository{DB: db}, measured, localCfg)
						resolve = r.Session
					}
					var hclient *http.Client
					var httpServer *httptest.Server
					if surface == "http-products" {
						httpServer = httptest.NewServer(
							server.NewHandler(
								config.DefaultHTTP(),
								server.Dependencies{DB: db, Logger: log, Authorization: r},
							),
						)
						hclient = httpServer.Client()
					}
					request := func() error {
						if httpServer == nil {
							u, e := resolve(context.Background(), raw)
							if e == nil && !u.Allows("catalog.products:read") {
								return fmt.Errorf("benchmark actor lacks read")
							}
							return e
						}
						req, e := http.NewRequest("GET", httpServer.URL+"/products?page_size=10", nil)
						if e != nil {
							return e
						}
						req.AddCookie(&http.Cookie{Name: "catalog_session", Value: raw})
						response, e := hclient.Do(req)
						if e != nil {
							return e
						}
						_, copyErr := io.Copy(io.Discard, response.Body)
						err := response.Body.Close()
						if err != nil {
							return err
						}
						if response.StatusCode != 200 {
							return fmt.Errorf("HTTP benchmark status %d", response.StatusCode)
						}
						return copyErr
					}
					// Warm DB connections, SQL preparations, templates and the Redis key outside measurements.
					for range 10 {
						if e := request(); e != nil {
							t.Fatal(e)
						}
					}
					var beforeStats authorization.Stats
					if r != nil {
						beforeStats = r.Stats()
					}
					measured.reset()
					runtime.GC()
					durations := make([]time.Duration, n)
					failures := make(chan error, concurrency)
					var cursor atomic.Int64
					var wg sync.WaitGroup
					redisBefore, _ := redisInfo(t, control)
					var memoryBefore runtime.MemStats
					runtime.ReadMemStats(&memoryBefore)
					cpuBefore, _ := cpuUsage()
					queryBefore := tracer.queries.Load()
					wall := time.Now()
					for range concurrency {
						wg.Go(
							func() {
								for {
									i := int(cursor.Add(1) - 1)
									if i >= n {
										return
									}
									var fresh *authorization.RedisStore
									if mode == "redis-cold" || mode == "redis-miss" {
										if e := control.Del(context.Background(), measured.key).Err(); e != nil {
											failures <- e
											return
										}
										if mode == "redis-cold" {
											var e error
											fresh, e = authorization.NewRedis(localCfg)
											if e != nil {
												failures <- e
												return
											}
											measured.Store = fresh
										}
									}
									start := time.Now()
									e := request()
									durations[i] = time.Since(start)
									if fresh != nil {
										err := fresh.Close()
										if err != nil {
											return
										}
									}
									if e != nil {
										failures <- e
										return
									}
								}
							},
						)
					}
					wg.Wait()
					elapsed := time.Since(wall)
					queryCount := tracer.queries.Load() - queryBefore
					cpuAfter, peak := cpuUsage()
					var memoryAfter runtime.MemStats
					runtime.ReadMemStats(&memoryAfter)
					redisAfter, redisMemory := redisInfo(t, control)
					close(failures)
					for e := range failures {
						if e != nil {
							t.Fatal(e)
						}
					}
					row := reportRow{
						Roles:                 roles,
						Surface:               surface,
						Mode:                  mode,
						Concurrency:           concurrency,
						Samples:               n,
						P50MS:                 percentile(durations, .50),
						P95MS:                 percentile(durations, .95),
						P99MS:                 percentile(durations, .99),
						ThroughputPerSecond:   float64(n) / elapsed.Seconds(),
						QueriesPerRequest:     float64(queryCount) / float64(n),
						AppCPUUSPerRequest:    (cpuAfter - cpuBefore) / float64(n),
						AllocBytesPerRequest:  float64(memoryAfter.TotalAlloc-memoryBefore.TotalAlloc) / float64(n),
						AllocationsPerRequest: float64(memoryAfter.Mallocs-memoryBefore.Mallocs) / float64(n),
						AppRSSKiB:             rssKiB(),
						AppPeakRSSKiB:         peak,
						RedisMemoryBytes:      redisMemory,
						RedisCPUUSPerRequest:  (redisAfter - redisBefore) / float64(n),
					}
					measured.mu.Lock()
					row.RedisReadBytesPerRequest = float64(measured.read) / float64(n)
					row.RedisWriteBytesPerRequest = float64(measured.written) / float64(n)
					row.RedisP50MS = percentile(measured.durations, .5)
					row.RedisP95MS = percentile(measured.durations, .95)
					measured.mu.Unlock()
					if r != nil {
						after := r.Stats()
						row.CacheHits = after.Hits - beforeStats.Hits
						row.SnapshotLoads = after.Loads - beforeStats.Loads
						if mode == "redis-warm" && row.CacheHits != uint64(n) {
							t.Fatalf("warm workload unexpectedly missed: %+v", row)
						}
						if (mode == "redis-cold" || mode == "redis-miss") && row.SnapshotLoads != uint64(n) {
							t.Fatalf("controlled miss did not load each snapshot: %+v", row)
						}
						r.Close()
					}
					if httpServer != nil {
						httpServer.Close()
					}
					expectedQueries := 1.0
					if surface == "http-products" {
						expectedQueries = 6
					}
					if mode == "redis-cold" || mode == "redis-miss" {
						expectedQueries++
					}
					if row.QueriesPerRequest != expectedQueries {
						t.Fatalf("unexpected query budget: %+v", row)
					}
					report.Rows = append(report.Rows, row)
					t.Logf(
						"roles=%d %-13s %-10s c=%d p50=%.3fms p95=%.3fms queries=%.2f alloc=%.0fB",
						roles,
						surface,
						mode,
						concurrency,
						row.P50MS,
						row.P95MS,
						row.QueriesPerRequest,
						row.AllocBytesPerRequest,
					)
				}
			}
		}
		// Two independent resolver objects sharing Redis; measure the first requests after COMMIT.
		a := resolver(t, repository.SessionRepository{DB: db}, store, cfg)
		b := resolver(t, repository.SessionRepository{DB: db}, store, cfg)
		allowed(t, a, raw, "catalog.products:update", true)
		allowed(t, b, raw, "catalog.products:update", true)
		tx, e := db.Begin()
		if e != nil {
			t.Fatal(e)
		}
		if _, e = tx.Exec(
			`DELETE FROM role_permissions 
       				WHERE role_code LIKE 'bench_role_%' AND permission_code='catalog.products:update'`,
		); e != nil {
			err := tx.Rollback()
			if err != nil {
				return
			}
			t.Fatal(e)
		}
		if e = tx.Commit(); e != nil {
			t.Fatal(e)
		}
		rev := revokeResult{Roles: roles, Instances: 2}
		committed := time.Now()
		for _, instance := range []*authorization.Resolver{a, b} {
			u, e := instance.Session(context.Background(), raw)
			if e != nil {
				t.Fatal(e)
			}
			if u.Allows("catalog.products:update") {
				rev.AllowedAfterCommit++
			}
			rev.DenialLatencyMS = append(rev.DenialLatencyMS, float64(time.Since(committed))/float64(time.Millisecond))
		}
		if rev.AllowedAfterCommit != 0 {
			t.Fatal("post-commit cached grant remained active")
		}
		report.Revoke = append(report.Revoke, rev)
	}
	data, e := json.MarshalIndent(report, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(output, append(data, '\n'), 0644); e != nil {
		t.Fatal(e)
	}
	t.Logf("Report written to %s", output)
}
