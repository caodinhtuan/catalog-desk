package cache_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"catalog-desk/internal/cache"
	"catalog-desk/internal/config"
)

func TestReadinessRequiresSuccessfulEmptyDrainAndRecovery(t *testing.T) {
	c, _, _, _ := unstarted(t, func(cfg *config.DBCacheConfig) { cfg.InvalidationInterval = 100 * time.Millisecond })
	var loads atomic.Int64
	load := func(context.Context) (string, error) { loads.Add(1); return "db", nil }
	// New alone must neither read nor fill Redis.
	read(t, c, load)
	read(t, c, load)
	if loads.Load() != 2 || c.Stats().Hits != 0 {
		t.Fatal("New bypassed startup gate")
	}
	type result struct {
		done bool
		err  error
	}
	steps := make(chan result)
	entered := make(chan struct{}, 1)
	c.Start(context.Background(), func(ctx context.Context) (bool, int64, int64, error) {
		select {
		case entered <- struct{}{}:
		case <-ctx.Done():
			return false, -1, 0, ctx.Err()
		}
		select {
		case r := <-steps:
			return r.done, 1, 1, r.err
		case <-ctx.Done():
			return false, -1, 0, ctx.Err()
		}
	})
	wait := func() {
		t.Helper()
		select {
		case <-entered:
		case <-time.After(3 * time.Second):
			t.Fatal("worker did not reach drain")
		}
	}
	fallback := func() {
		t.Helper()
		before := loads.Load()
		read(t, c, load)
		if loads.Load() != before+1 {
			t.Fatal("gate served a hit")
		}
	}
	wait()
	fallback()
	steps <- result{err: errors.New("Redis unavailable")}
	wait()
	fallback()
	steps <- result{done: false}
	wait()
	fallback()
	steps <- result{done: true}
	awaitHit(t, c, func() { read(t, c, load) })
	// A later drain failure must disable previously warm hits too.
	wait()
	steps <- result{err: errors.New("Redis unavailable again")}
	wait()
	fallback()
	steps <- result{done: true}
	awaitHit(t, c, func() { read(t, c, load) })
	// Close must cancel a drain blocked on its context; repeated close is safe.
	wait()
	stopped := make(chan error, 1)
	go func() { stopped <- c.Close() }()
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not stop worker")
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestSharedLoadTimeout(t *testing.T) {
	c, _, _, _ := setup(t, func(cfg *config.DBCacheConfig) { cfg.LoadTimeout = 30 * time.Millisecond })
	_, err := cache.Read(context.Background(), c, "workspace:settings", func(ctx context.Context) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("load timeout: %v", err)
	}
}
