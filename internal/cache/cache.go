// Package cache implements optional, bounded cache-aside for business read projections.
package cache

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"catalog-desk/internal/config"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

var (
	ErrBusy         = errors.New("database cache load capacity exhausted")
	ErrInvalidEntry = errors.New("unknown business cache entry")
)

// An opaque token prevents a pre-invalidation load from resurrecting an entry,
// including when the hash is evicted and recreated while the SQL is running.
var readScript = redis.NewScript(
	`
local kind = redis.call('TYPE', KEYS[1]).ok

if kind ~= 'none' and kind ~= 'hash' then
redis.call('DEL', KEYS[1])
end

if redis.call('HSTRLEN', KEYS[1], 'value') > tonumber(ARGV[3])
or redis.call('HSTRLEN', KEYS[1], 'token') > 64 then
redis.call('DEL', KEYS[1])
end

local token = redis.call('HGET', KEYS[1], 'token')

if not token then
redis.call('DEL', KEYS[1])
token = ARGV[1]
redis.call('HSET', KEYS[1], 'token', token)
redis.call('PEXPIRE', KEYS[1], ARGV[2])
end

return {token, redis.call('HGET', KEYS[1], 'value') or ''}
`,
)

var fillScript = redis.NewScript(
	`
if redis.call('TYPE', KEYS[1]).ok == 'hash'
and redis.call('HGET', KEYS[1], 'token') == ARGV[1] then
redis.call('HSET', KEYS[1], 'value', ARGV[2])
redis.call('PEXPIRE', KEYS[1], ARGV[3])
return 1
end

return 0
`,
)

var discardScript = redis.NewScript(
	`
if redis.call('TYPE', KEYS[1]).ok == 'hash'
and redis.call('HGET', KEYS[1], 'token') == ARGV[1] then
redis.call('DEL', KEYS[1])
end

return 1
`,
)

type Cache struct {
	client  *redis.Client
	cfg     config.DBCacheConfig
	timeout time.Duration
	log     *slog.Logger

	loads chan struct{}
	group singleflight.Group

	retryAfter atomic.Int64
	ready      atomic.Bool

	workerStarted atomic.Bool
	stats         counters

	// lifecycleMu protects Start/Close and WaitGroup lifecycle.
	lifecycleMu sync.Mutex
	cancel      context.CancelFunc
	closed      bool
	wg          sync.WaitGroup

	closeOnce sync.Once
	closeErr  error
}

type counters struct {
	hits, misses, failures, loads, shared, rejected atomic.Uint64
	invalidations, invalidationFailures             atomic.Uint64

	backlog, oldest atomic.Int64
}

type Stats struct {
	Hits               uint64
	Misses             uint64
	Errors             uint64
	Loads              uint64
	Shared             uint64
	Rejected           uint64
	Invalidations      uint64
	InvalidationErrors uint64
	Backlog            int64
	OldestSeconds      int64
}

func (c *Cache) Stats() Stats {
	if c == nil {
		return Stats{}
	}

	return Stats{
		Hits:               c.stats.hits.Load(),
		Misses:             c.stats.misses.Load(),
		Errors:             c.stats.failures.Load(),
		Loads:              c.stats.loads.Load(),
		Shared:             c.stats.shared.Load(),
		Rejected:           c.stats.rejected.Load(),
		Invalidations:      c.stats.invalidations.Load(),
		InvalidationErrors: c.stats.invalidationFailures.Load(),
		Backlog:            c.stats.backlog.Load(),
		OldestSeconds:      c.stats.oldest.Load(),
	}
}

// New returns nil when disabled.
// The cache owns one bounded Redis pool.
//
// The cache starts as not-ready. Start() must be called before serving
// requests so that the initial invalidation backlog is processed first.
func New(
	cfg config.DBCacheConfig,
	rc config.RedisConfig,
	log *slog.Logger,
) (*Cache, error) {
	if err := cfg.Validate(rc); err != nil {
		return nil, err
	}

	if !cfg.Enabled {
		return nil, nil
	}

	if err := rc.Validate(); err != nil {
		return nil, err
	}

	opt, err := redis.ParseURL(rc.URL)
	if err != nil {
		return nil, fmt.Errorf("invalid business cache Redis configuration")
	}

	opt.DialTimeout = rc.Timeout
	opt.ReadTimeout = rc.Timeout
	opt.WriteTimeout = rc.Timeout
	opt.PoolTimeout = rc.Timeout

	opt.PoolSize = rc.PoolSize
	opt.MaxActiveConns = rc.PoolSize
	opt.MaxRetries = -1

	opt.ContextTimeoutEnabled = true
	opt.DisableIdentity = true
	opt.Protocol = 2

	if log == nil {
		log = slog.Default()
	}

	c := &Cache{
		client:  redis.NewClient(opt),
		cfg:     cfg,
		timeout: rc.Timeout,
		log:     log,
		loads:   make(chan struct{}, cfg.MaxLoads),
	}

	// Do not serve cache hits until the initial invalidation backlog is drained.
	c.ready.Store(false)

	return c, nil
}

// Close is idempotent and safe to call concurrently with Start.
func (c *Cache) Close() error {
	if c == nil {
		return nil
	}

	c.closeOnce.Do(
		func() {
			c.lifecycleMu.Lock()

			c.closed = true

			if c.cancel != nil {
				c.cancel()
			}

			c.lifecycleMu.Unlock()

			// Start adds to the WaitGroup while holding lifecycleMu.
			// Therefore no Add can race with this Wait.
			c.wg.Wait()

			if c.client != nil {
				c.closeErr = c.client.Close()
			}
		},
	)

	return c.closeErr
}

// Entries returns code-owned cache entry names.
// Never derive these values from user input.
func Entries(resource string) []string {
	switch resource {
	case "workspace_settings":
		return []string{
			workspaceSettingsKey,
		}

	case "products":
		return []string{
			"options:products:all",
			"options:products:active",
		}

	case "customer_addresses":
		return []string{
			"options:customer_addresses:all",
			"options:customer_addresses:v2:all",
		}

	case "categories", "brands", "tags", "customers", "warehouses":
		return []string{
			"options:" + resource + ":all",
		}

	default:
		return nil
	}
}

// isKnownEntry prevents arbitrary cache keys from being passed to Read.
func isKnownEntry(entry string) bool {
	switch entry {
	case workspaceSettingsKey,
		"options:products:all",
		"options:products:active",
		"options:customer_addresses:all",
		"options:customer_addresses:v2:all",
		"options:categories:all",
		"options:brands:all",
		"options:tags:all",
		"options:customers:all",
		"options:warehouses:all":
		return true

	default:
		return false
	}
}

func (c *Cache) key(entry string) string {
	return c.cfg.Prefix + ":v1:" + entry
}

func (c *Cache) ttl(entry string) time.Duration {
	if entry == workspaceSettingsKey {
		return c.cfg.WorkspaceTTL
	}

	return c.cfg.OptionsTTL
}

func (c *Cache) redisFailure() {
	c.stats.failures.Add(1)

	// Avoid repeatedly hitting an unavailable Redis instance.
	c.retryAfter.Store(time.Now().Add(time.Second).UnixNano())

	// When the worker is active, cache reads remain disabled until
	// the worker confirms that the invalidation backlog is drained.
	if c.workerStarted.Load() {
		c.ready.Store(false)
	}
}

func (c *Cache) Ping(ctx context.Context) error {
	probe, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	return c.client.Ping(probe).Err()
}

// Read returns independent decoded values.
// Cache consumers never share mutable models.
//
// On Redis failure, the loader is used as a database fallback.
// ErrBusy means the configured database load capacity is exhausted.
func Read[T any](
	ctx context.Context,
	c *Cache,
	entry string,
	load func(context.Context) (T, error),
) (T, error) {
	var zero T

	if load == nil {
		return zero, errors.New("cache loader must not be nil")
	}

	if c == nil {
		return load(ctx)
	}

	if !isKnownEntry(entry) {
		return zero, fmt.Errorf("%w: %s", ErrInvalidEntry, entry)
	}

	loader := func(ctx context.Context) ([]byte, error) {
		value, err := load(ctx)
		if err != nil {
			return nil, err
		}

		return json.Marshal(value)
	}

	data, token, err := c.read(ctx, entry, loader)
	if err != nil {
		return zero, err
	}

	var value T

	if err := json.Unmarshal(data, &value); err == nil {
		return value, nil
	}

	// Wrong JSON shape is a cache miss, never an application error
	// or a reason to return stale cached data.
	c.discard(ctx, entry, token)

	data, _, err = c.read(ctx, entry, loader)
	if err != nil {
		return zero, err
	}

	if err := json.Unmarshal(data, &value); err != nil {
		return zero, fmt.Errorf("decode business cache value: %w", err)
	}

	return value, nil
}

func (c *Cache) read(
	ctx context.Context,
	entry string,
	load func(context.Context) ([]byte, error),
) (
	[]byte,
	string,
	error,
) {
	token, payload := c.readRedis(ctx, entry)
	if payload != "" && json.Valid([]byte(payload)) {
		c.stats.hits.Add(1)
		return []byte(payload), token, nil
	}

	if payload != "" {
		c.discard(ctx, entry, token)
		token = ""
	}

	c.stats.misses.Add(1)

	// A canceled waiter leaves a bounded shared load running until
	// LoadTimeout. DoChan avoids creating one goroutine per waiter.
	result := c.group.DoChan(
		c.key(entry)+":"+token,
		func() (any, error) {
			return c.loadShared(ctx, entry, token, load)
		},
	)

	select {
	case <-ctx.Done():
		return nil, token, ctx.Err()

	case result := <-result:
		if result.Shared {
			c.stats.shared.Add(1)
		}

		if result.Err != nil {
			return nil, token, result.Err
		}

		data, ok := result.Val.([]byte)
		if !ok {
			return nil, token, errors.New("unexpected business cache loader result")
		}

		return data, token, nil
	}
}

func (c *Cache) discard(
	ctx context.Context,
	entry string,
	token string,
) {
	if token == "" {
		return
	}

	probe, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	if err := discardScript.Run(
		probe,
		c.client,
		[]string{c.key(entry)},
		token,
	).Err(); err != nil {
		c.redisFailure()
	}
}

// Invalidate is also used by the durable outbox.
// It intentionally bypasses the read breaker.
func (c *Cache) Invalidate(
	ctx context.Context,
	resource string,
) error {
	if c == nil {
		return nil
	}

	entries := Entries(resource)
	if len(entries) == 0 {
		return fmt.Errorf("unknown cache invalidation resource: %s", resource)
	}

	keys := make([]string, len(entries))

	for i, entry := range entries {
		keys[i] = c.key(entry)
	}

	probe, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	if err := c.client.Del(probe, keys...).Err(); err != nil {
		c.stats.invalidationFailures.Add(1)
		c.redisFailure()

		return err
	}

	c.stats.invalidations.Add(1)

	return nil
}

// AfterCommit should be called only after the database transaction commits.
// Failed invalidations are expected to be retried by the durable outbox.
func (c *Cache) AfterCommit(
	ctx context.Context,
	resource string,
) {
	if c == nil {
		return
	}

	if err := c.Invalidate(context.WithoutCancel(ctx), resource); err != nil {
		// Worker warnings are rate limited by its backoff.
		// Mutation details stay at debug level.
		c.log.Debug(
			"Business cache invalidation pending durable retry",
			"resource", resource,
		)
	}
}

// Start gates cache hits until the initial invalidation backlog is drained.
//
// Call exactly once before serving requests.
//
// drain reports:
//   - done: whether no events remain;
//   - backlog: number of pending events, or -1 when not counted;
//   - oldest: age of the oldest pending event in seconds;
//   - err: whether draining failed.
func (c *Cache) Start(
	ctx context.Context,
	drain func(context.Context) (bool, int64, int64, error),
) {
	if c == nil {
		return
	}

	if ctx == nil {
		c.log.Error("Cannot start business cache worker: context is nil")
		return
	}

	if drain == nil {
		c.log.Error("Cannot start business cache worker: drain function is nil")
		return
	}

	c.lifecycleMu.Lock()

	if c.closed {
		c.lifecycleMu.Unlock()

		c.log.Warn("Cannot start business cache worker after close")
		return
	}

	if !c.workerStarted.CompareAndSwap(false, true) {
		c.lifecycleMu.Unlock()

		c.log.Warn("Business cache worker already started")
		return
	}

	ctx, c.cancel = context.WithCancel(ctx)

	c.ready.Store(false)

	// Add while holding lifecycleMu so Close cannot race with Wait.
	c.wg.Add(1)

	c.lifecycleMu.Unlock()

	go c.runWorker(ctx, drain)
}

func (c *Cache) readRedis(ctx context.Context, entry string) (string, string) {
	var token string
	var payload string

	// Only access Redis when the cache is ready and the retry window passed.
	if c.ready.Load() && time.Now().UnixNano() >= c.retryAfter.Load() {
		var random [16]byte

		if _, err := rand.Read(random[:]); err != nil {
			// Random token generation is not a reason to fail the request.
			// Skip Redis and fall back to the bounded database loader.
			c.stats.failures.Add(1)

			c.log.Error(
				"Failed to generate business cache token; using database fallback",
				"error", err,
			)
		} else {
			probe, cancel := context.WithTimeout(ctx, c.timeout)

			values, err := readScript.Run(
				probe,
				c.client,
				[]string{c.key(entry)},
				hex.EncodeToString(random[:]),
				c.ttl(entry).Milliseconds(),
				c.cfg.MaxBytes,
			).Slice()

			cancel()

			if err == nil && len(values) == 2 {
				token, _ = values[0].(string)
				payload, _ = values[1].(string)
			} else {
				c.redisFailure()
			}
		}
	}

	return token, payload
}

func (c *Cache) loadShared(ctx context.Context, entry, token string, load func(context.Context) ([]byte, error)) (any, error) {
	// Bound concurrent database loads.
	select {
	case c.loads <- struct{}{}:
		defer func() {
			<-c.loads
		}()

	default:
		c.stats.rejected.Add(1)
		return nil, ErrBusy
	}

	// A canceled HTTP request must not cancel a shared load
	// needed by other waiters. LoadTimeout still bounds it.
	loadCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		c.cfg.LoadTimeout,
	)
	defer cancel()

	c.stats.loads.Add(1)

	data, err := load(loadCtx)
	if err != nil {
		return nil, err
	}

	// Only fill the cache if:
	// - a Redis token was obtained;
	// - the value is within the configured size limit;
	// - the cache is still ready.
	//
	// fillScript verifies the token so an old database load
	// cannot overwrite data after invalidation.
	if token != "" &&
		len(data) <= c.cfg.MaxBytes &&
		c.ready.Load() {

		writeCtx, stop := context.WithTimeout(loadCtx, c.timeout)

		_, err = fillScript.Run(
			writeCtx,
			c.client,
			[]string{c.key(entry)},
			token,
			data,
			c.ttl(entry).Milliseconds(),
		).Result()

		stop()

		if err != nil {
			c.redisFailure()
		}
	}

	return data, nil
}

func (c *Cache) runWorker(ctx context.Context, drain func(context.Context) (bool, int64, int64, error)) {
	defer c.wg.Done()

	delay := time.Duration(0)
	wasFailed := false

	for {
		timer := time.NewTimer(delay)

		select {
		case <-ctx.Done():
			timer.Stop()
			return

		case <-timer.C:
		}

		batchCtx, cancel := context.WithTimeout(
			ctx,
			c.cfg.LoadTimeout,
		)

		done, backlog, oldest, err := drain(batchCtx)

		cancel()

		if backlog >= 0 {
			c.stats.backlog.Store(backlog)
			c.stats.oldest.Store(oldest)
		}

		if err != nil {
			c.ready.Store(false)

			if !wasFailed && ctx.Err() == nil {
				c.log.Warn(
					"Business cache worker unavailable; reads use database fallback",
					"error", err,
				)
			}

			wasFailed = true

			delay = min(
				max(delay*2, time.Second),
				30*time.Second,
			)

			continue
		}

		if wasFailed {
			c.log.Info("Business cache worker recovered")
		}

		wasFailed = false

		if done {
			c.ready.Store(true)
			delay = c.cfg.InvalidationInterval
		} else {
			// Do not serve cache hits while invalidation events remain.
			c.ready.Store(false)

			// Avoid excessive polling while the backlog is being processed.
			delay = 100 * time.Millisecond
		}
	}
}

const workspaceSettingsKey = "workspace:settings"
