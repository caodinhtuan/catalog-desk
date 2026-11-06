package cache_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"catalog-desk/internal/cache"
	"catalog-desk/internal/config"
	"catalog-desk/test/testutil"

	"github.com/redis/go-redis/v9"
)

func unstarted(t *testing.T, change func(*config.DBCacheConfig)) (
	*cache.Cache,
	*redis.Client,
	config.DBCacheConfig,
	config.RedisConfig,
) {
	t.Helper()
	rc, client := testutil.Redis(t)
	cfg := config.DefaultDBCache()
	cfg.Enabled = true
	cfg.Prefix = "test:db"
	cfg.InvalidationInterval = time.Minute
	if change != nil {
		change(&cfg)
	}
	c, err := cache.New(cfg, rc, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, client, cfg, rc
}

// Standalone cache tests use a controlled empty outbox. Repository tests instead
// start the real PostgreSQL drain after their fixtures have been created.
func setup(t *testing.T, change func(*config.DBCacheConfig)) (*cache.Cache, *redis.Client, config.DBCacheConfig, config.RedisConfig) {
	c, client, cfg, rc := unstarted(t, change)
	c.Start(context.Background(), func(context.Context) (bool, int64, int64, error) { return true, 0, 0, nil })
	awaitHit(t, c, func() { read(t, c, func(context.Context) (string, error) { return "ready", nil }) })
	if err := c.Invalidate(context.Background(), "workspace_settings"); err != nil {
		t.Fatal(err)
	}
	return c, client, cfg, rc
}

// Observe public behavior rather than reaching into the private readiness flag.
func awaitHit(t *testing.T, c *cache.Cache, probe func()) {
	t.Helper()
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		before := c.Stats().Hits
		probe()
		if c.Stats().Hits > before {
			return
		}
		select {
		case <-deadline.C:
			t.Fatal("cache did not become ready")
		case <-tick.C:
		}
	}
}

func read(t *testing.T, c *cache.Cache, load func(context.Context) (string, error)) string {
	t.Helper()
	v, err := cache.Read(context.Background(), c, "workspace:settings", load)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestHitTTLAndCorruption(t *testing.T) {
	c, client, cfg, _ := setup(t, nil)
	ctx := context.Background()
	var n atomic.Int64
	load := func(context.Context) (string, error) { n.Add(1); return "fresh", nil }
	key := cfg.Prefix + ":v1:workspace:settings"
	read(t, c, load)
	read(t, c, load)
	if n.Load() != 1 {
		t.Fatal("hit queried source")
	}
	if err := client.PExpire(ctx, key, time.Millisecond).Err(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	read(t, c, load)
	if n.Load() != 2 {
		t.Fatal("expired entry was reused")
	}
	for _, payload := range []string{"invalid JSON", `{"wrong":"type"}`, strings.Repeat("x", cfg.MaxBytes+1)} {
		if err := client.HSet(ctx, key, "value", payload).Err(); err != nil {
			t.Fatal(err)
		}
		if got := read(t, c, load); got != "fresh" {
			t.Fatal(got)
		}
	}
	if err := client.Set(ctx, key, "wrong Redis type", 0).Err(); err != nil {
		t.Fatal(err)
	}
	if read(t, c, load) != "fresh" {
		t.Fatal("wrong-type fallback")
	}
	before := n.Load()
	big := func(context.Context) (string, error) { n.Add(1); return strings.Repeat("x", cfg.MaxBytes+1), nil }
	if err := c.Invalidate(ctx, "workspace_settings"); err != nil {
		t.Fatal(err)
	}
	read(t, c, big)
	read(t, c, big)
	if n.Load() != before+2 {
		t.Fatal("oversized load cached")
	}
}

func TestInvalidationDoesNotResurrectOldLoadOrShareItsFlight(t *testing.T) {
	c, _, _, _ := setup(t, nil)
	ctx := context.Background()
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := cache.Read(
			ctx,
			c,
			"workspace:settings",
			func(context.Context) (string, error) { close(started); <-release; return "old", nil },
		)
		done <- err
	}()
	<-started
	if err := c.Invalidate(ctx, "workspace_settings"); err != nil {
		t.Fatal(err)
	}
	fresh := func(context.Context) (string, error) { return "new", nil }
	// This must finish before the old flight is released.
	request, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	v, err := cache.Read(request, c, "workspace:settings", fresh)
	if err != nil || v != "new" {
		t.Fatalf("post-delete flight: %q %v", v, err)
	}
	close(release)
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if read(t, c, fresh) != "new" {
		t.Fatal("old load overwrote new token")
	}
}

func TestSingleFlightCancellationAndBoundedFallback(t *testing.T) {
	c, _, _, _ := setup(t, func(c *config.DBCacheConfig) { c.MaxLoads = 1 })
	ctx := context.Background()
	started := make(chan struct{})
	release := make(chan struct{})
	var loads atomic.Int64
	load := func(context.Context) (string, error) {
		if loads.Add(1) == 1 {
			close(started)
		}
		<-release
		return "shared", nil
	}
	missesBefore := c.Stats().Misses
	leader, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { _, err := cache.Read(leader, c, "workspace:settings", load); done <- err }()
	<-started
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for range 20 {
		wg.Go(func() { _, err := cache.Read(ctx, c, "workspace:settings", load); errs <- err })
	}
	// Wait until followers have completed their Redis miss read and joined the flight.
	for deadline := time.Now().Add(time.Second); c.Stats().Misses < missesBefore+21; {
		if time.Now().After(deadline) {
			t.Fatal("followers did not arrive")
		}
		time.Sleep(time.Millisecond)
	}
	_, err := cache.Read(ctx, c, "options:brands:all", func(context.Context) (string, error) { return "unused", nil })
	if !errors.Is(err, cache.ErrBusy) {
		t.Fatalf("capacity: %v", err)
	}
	cancel()
	if err = <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	close(release)
	wg.Wait()
	close(errs)
	for err = range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if loads.Load() != 1 {
		t.Fatalf("source loads=%d", loads.Load())
	}
}

func TestRedisOutageAndDBErrors(t *testing.T) {
	c, client, _, _ := setup(t, nil)
	ctx := context.Background()
	// SHUTDOWN only targets this test's disposable Redis process.
	_ = client.Shutdown(ctx).Err()
	if read(t, c, func(context.Context) (string, error) { return "database", nil }) != "database" {
		t.Fatal("fallback")
	}
	for range 2 {
		_, err := cache.Read(
			ctx,
			c,
			"options:brands:all",
			func(context.Context) (string, error) { return "", errors.New("DB failed") },
		)
		if err == nil {
			t.Fatal("DB error hidden")
		}
	}
	if c.Stats().Errors == 0 {
		t.Fatal("Redis failure not observed")
	}
}
