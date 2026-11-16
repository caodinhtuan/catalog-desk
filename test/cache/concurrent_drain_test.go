package cache_test

import (
	"context"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"catalog-desk/internal/cache"
	"catalog-desk/internal/repository"
	"catalog-desk/test/testutil"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

type drainBarrierKey struct{}
type drainBarrier struct {
	armed            atomic.Bool
	entered, release chan struct{}
}

func (b *drainBarrier) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if strings.Contains(q.SQL, "SELECT id,resource") && b.armed.CompareAndSwap(true, false) {
		return context.WithValue(ctx, drainBarrierKey{}, true)
	}
	return ctx
}
func (b *drainBarrier) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
	if ctx.Value(drainBarrierKey{}) == true {
		close(b.entered)
		select {
		case <-b.release:
		case <-ctx.Done():
		}
	}
}

func TestTwoWorkersKeepEventsCreatedAfterTheirSnapshot(t *testing.T) {
	db := testutil.Database(t)
	c, _, cfg, rc := unstarted(t, nil)
	startRepositoryCache(t, db, c)
	other, err := cache.New(cfg, rc, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	startRepositoryCache(t, db, other)
	var schema string
	if err := db.QueryRow("SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	pg, err := pgx.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	pg.RuntimeParams["search_path"] = schema
	barrier := &drainBarrier{entered: make(chan struct{}), release: make(chan struct{})}
	barrier.armed.Store(true)
	pg.Tracer = barrier
	traced := stdlib.OpenDB(*pg)
	defer traced.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Cleanup unblocks the tracer even when an assertion fails.
	defer func() {
		select {
		case <-barrier.release:
		default:
			close(barrier.release)
		}
	}()
	if _, err := db.Exec("INSERT INTO tags(name) VALUES('locked batch')"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, _, _, err := (repository.CacheInvalidationRepository{DB: traced, Cache: c}).Drain(ctx)
		done <- err
	}()
	select {
	case <-barrier.entered:
	case <-ctx.Done():
		t.Fatal("worker did not acquire snapshot")
	}
	if _, err := db.Exec("INSERT INTO brands(name) VALUES('second worker event')"); err != nil {
		t.Fatal(err)
	}
	second := repository.CacheInvalidationRepository{DB: db, Cache: other}
	empty, _, _, err := second.Drain(ctx)
	if err != nil || empty {
		t.Fatalf("worker ignored other worker's locked event: %t %v", empty, err)
	}
	var pending int
	if err := db.QueryRow("SELECT count(*) FROM cache_invalidation_outbox").Scan(&pending); err != nil || pending != 1 {
		t.Fatalf("second worker ack: %d %v", pending, err)
	}
	if _, err := db.Exec(
		`INSERT INTO customers(email,full_name,status) 
				VALUES('during-drain@example.test','During drain','active')`); err != nil {
		t.Fatal(err)
	}
	var newest int64
	if err := db.QueryRow("SELECT max(id) FROM cache_invalidation_outbox").Scan(&newest); err != nil {
		t.Fatal(err)
	}
	close(barrier.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var survives bool
	if err := db.QueryRow(
		"SELECT EXISTS(SELECT 1 FROM cache_invalidation_outbox WHERE id=$1)", newest).
		Scan(&survives); err != nil || !survives {
		t.Fatal("worker acknowledged event newer than its snapshot")
	}
	empty, _, _, err = second.Drain(ctx)
	if err != nil || !empty {
		t.Fatalf("final drain: %t %v", empty, err)
	}
}
