package cache

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

type OutboxObservation struct {
	Pending, OldestSeconds int64
	LastSuccess            time.Time
	Successful             bool
	Errors                 uint64
}
type OutboxObserver struct {
	snapshot atomic.Pointer[OutboxObservation]
	cancel   context.CancelFunc
	done     chan struct{}
	once     sync.Once
}

// NewOutboxObserver runs DB-only observations independently of cache/Redis state.
// observe must honor its context. Close cancels and joins the owned goroutine.
func NewOutboxObserver(
	ctx context.Context,
	interval, timeout time.Duration,
	observe func(context.Context) (int64, int64, error),
	log *slog.Logger,
) (*OutboxObserver, error) {
	if ctx == nil || observe == nil || interval < 100*time.Millisecond || interval > 10*time.Minute || timeout <= 0 || timeout > 30*time.Second {
		return nil, fmt.Errorf("invalid outbox observer configuration")
	}
	if log == nil {
		log = slog.Default()
	}
	ctx, cancel := context.WithCancel(ctx)
	o := &OutboxObserver{cancel: cancel, done: make(chan struct{})}
	o.snapshot.Store(&OutboxObservation{})
	go o.run(ctx, interval, timeout, observe, log)
	return o, nil
}
func (o *OutboxObserver) Stats() OutboxObservation {
	if o == nil {
		return OutboxObservation{}
	}
	return *o.snapshot.Load()
}
func (o *OutboxObserver) Close() {
	if o == nil {
		return
	}
	o.once.Do(func() { o.cancel(); <-o.done })
}

func (o *OutboxObserver) run(ctx context.Context, interval, timeout time.Duration, observe func(context.Context) (int64, int64, error), log *slog.Logger) {
	defer close(o.done)
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		probe, stop := context.WithTimeout(ctx, timeout)
		pending, oldest, err := observe(probe)
		stop()
		if ctx.Err() != nil {
			return
		}
		next := o.Stats()
		if err != nil {
			if next.Successful || next.Errors == 0 {
				log.Warn("Outbox observation unavailable", "error", err)
			}
			next.Successful = false
			next.Errors++
		} else {
			next.Pending = pending
			next.OldestSeconds = oldest
			next.LastSuccess = time.Now()
			next.Successful = true
		}
		o.snapshot.Store(&next)
		timer.Reset(interval)
	}
}
