package cache_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"catalog-desk/internal/cache"
	"catalog-desk/internal/config"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/server"
	"catalog-desk/test/testutil"
)

func awaitCondition(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for !condition() {
		select {
		case <-deadline.C:
			t.Fatal("condition did not become true")
		case <-tick.C:
		}
	}
}
func TestDisabledCacheObservesDurableOutboxWithoutRequestQueries(t *testing.T) {
	db := testutil.Database(t)
	if _, err := db.Exec(
		`UPDATE workspace_settings SET name='Disabled cache mutation'; 
				UPDATE cache_invalidation_outbox SET created_at=now()-interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int64
	observe := (repository.CacheInvalidationRepository{DB: db}).Observe
	o, err := cache.NewOutboxObserver(context.Background(),
		100*time.Millisecond,
		time.Second,
		func(ctx context.Context) (int64, int64, error) { calls.Add(1); return observe(ctx) },
		nil)
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	awaitCondition(t, func() bool { return o.Stats().Successful && o.Stats().Pending > 0 })
	if o.Stats().OldestSeconds < 59 {
		t.Fatal("oldest missing")
	}
	o.Close()
	assertDisabledCacheMetricsDoNotQueryDB(t, o, calls.Load)
	assertObserverDoesNotConsumeOutbox(t, observe)
}

func assertDisabledCacheMetricsDoNotQueryDB(t *testing.T, o *cache.OutboxObserver, queryCount func() int64) {
	t.Helper()
	before := queryCount()
	cfg := config.DefaultHTTP()
	cfg.MetricsUsername = "metrics"
	cfg.MetricsPassword = "secret"
	handler := server.NewHandler(cfg, server.Dependencies{OutboxObserver: o})
	for i := range 3 {
		r := httptest.NewRequest("GET", "/metrics", nil)
		if i > 0 {
			r.SetBasicAuth("metrics", "secret")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if i == 0 {
			if w.Code != 401 {
				t.Fatal("metrics auth lost")
			}
			continue
		}
		if w.Code != 200 || !strings.Contains(w.Body.String(), "catalog_desk_db_cache_outbox_pending 1") ||
			!strings.Contains(w.Body.String(), "catalog_desk_db_cache_ready 0") {
			t.Fatalf("disabled metrics missing: %s", w.Body.String())
		}
	}
	if queryCount() != before {
		t.Fatal("metrics queried DB")
	}
}

func assertObserverDoesNotConsumeOutbox(t *testing.T, observe func(context.Context) (int64, int64, error)) {
	t.Helper()
	pending, _, err := observe(context.Background())
	if err != nil || pending != 1 {
		t.Fatalf("observer consumed event: %d %v", pending, err)
	}
}

func TestObserverTimeoutRecoveryAndShutdown(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	entered := make(chan struct{}, 1)
	o, err := cache.NewOutboxObserver(context.Background(),
		100*time.Millisecond,
		20*time.Millisecond,
		func(ctx context.Context) (int64, int64, error) {
			if fail.Load() {
				select {
				case entered <- struct{}{}:
				default:
				}
				<-ctx.Done()
				return 0, 0, ctx.Err()
			}
			return 7, 60, nil
		}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	awaitCondition(t, func() bool { return o.Stats().Errors > 0 })
	fail.Store(false)
	awaitCondition(t, func() bool { return o.Stats().Successful })
	if o.Stats().Pending != 7 || o.Stats().LastSuccess.IsZero() {
		t.Fatal("recovery observation missing")
	}
	fail.Store(true)
	// Clear startup notification, then wait for the new blocked observation.
	select {
	case <-entered:
	default:
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("no subsequent observation")
	}
	done := make(chan struct{})
	go func() { o.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("observer did not cancel/join")
	}
}
