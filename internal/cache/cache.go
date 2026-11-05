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

var ErrBusy = errors.New("database cache load capacity exhausted")

// An opaque token prevents a pre-invalidation load from resurrecting an entry,
// including when the hash is evicted and recreated while the SQL is running.
var readScript = redis.NewScript(
	`
local kind = redis.call('TYPE', KEYS[1]).ok
if kind ~= 'none' and kind ~= 'hash' then redis.call('DEL', KEYS[1]) end
if redis.call('HSTRLEN', KEYS[1], 'value') > tonumber(ARGV[3]) or redis.call('HSTRLEN', KEYS[1], 'token') > 64 then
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
if redis.call('TYPE', KEYS[1]).ok == 'hash' and redis.call('HGET', KEYS[1], 'token') == ARGV[1] then
 redis.call('HSET', KEYS[1], 'value', ARGV[2])
 redis.call('PEXPIRE', KEYS[1], ARGV[3])
 return 1
end
return 0
`,
)
var discardScript = redis.NewScript(
	`
if redis.call('TYPE', KEYS[1]).ok == 'hash' and redis.call('HGET', KEYS[1], 'token') == ARGV[1] then
 redis.call('DEL', KEYS[1])
end
return 1
`,
)

type Cache struct {
	client        *redis.Client
	cfg           config.DBCacheConfig
	timeout       time.Duration
	log           *slog.Logger
	loads         chan struct{}
	group         singleflight.Group
	retryAfter    atomic.Int64
	ready         atomic.Bool
	workerStarted atomic.Bool
	stats         counters
	cancel        context.CancelFunc
	wg            sync.WaitGroup
}
type counters struct {
	hits, misses, failures, loads, shared, rejected, invalidations, invalidationFailures atomic.Uint64
	backlog, oldest                                                                      atomic.Int64
}
type Stats struct {
	Hits, Misses, Errors, Loads, Shared, Rejected, Invalidations, InvalidationErrors uint64
	Backlog, OldestSeconds                                                           int64
}

func (c *Cache) Stats() Stats {
	return Stats{
		c.stats.hits.Load(),
		c.stats.misses.Load(),
		c.stats.failures.Load(),
		c.stats.loads.Load(),
		c.stats.shared.Load(),
		c.stats.rejected.Load(),
		c.stats.invalidations.Load(),
		c.stats.invalidationFailures.Load(),
		c.stats.backlog.Load(),
		c.stats.oldest.Load(),
	}
}

// New returns nil when disabled. The cache owns one bounded Redis pool.
func New(cfg config.DBCacheConfig, rc config.RedisConfig, log *slog.Logger) (*Cache, error) {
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
	opt.DialTimeout, opt.ReadTimeout, opt.WriteTimeout, opt.PoolTimeout = rc.Timeout, rc.Timeout, rc.Timeout, rc.Timeout
	opt.PoolSize, opt.MaxActiveConns, opt.MaxRetries = rc.PoolSize, rc.PoolSize, -1
	opt.ContextTimeoutEnabled, opt.DisableIdentity, opt.Protocol = true, true, 2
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
	c.ready.Store(true)
	return c, nil
}
func (c *Cache) Close() error {
	if c == nil {
		return nil
	}
	if c.cancel != nil {
		c.cancel()
	}
	c.wg.Wait()
	return c.client.Close()
}

// Entries Entry names are code-owned. Callers must never derive these from user input.
func Entries(resource string) []string {
	switch resource {
	case "workspace_settings":
		return []string{"workspace:settings"}
	case "products":
		return []string{"options:products:all", "options:products:active"}
	case "customer_addresses":
		return []string{"options:customer_addresses:all", "options:customer_addresses:v2:all"}
	case "categories", "brands", "tags", "customers", "warehouses":
		return []string{"options:" + resource + ":all"}
	default:
		return nil
	}
}
func (c *Cache) key(entry string) string { return c.cfg.Prefix + ":v1:" + entry }
func (c *Cache) ttl(entry string) time.Duration {
	if entry == "workspace:settings" {
		return c.cfg.WorkspaceTTL
	}
	return c.cfg.OptionsTTL
}
func (c *Cache) redisFailure() {
	c.stats.failures.Add(1)
	c.retryAfter.Store(time.Now().Add(time.Second).UnixNano())
	if c.workerStarted.Load() {
		c.ready.Store(false)
	}
}

func (c *Cache) Ping(ctx context.Context) error {
	probe, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.client.Ping(probe).Err()
}

// Read returns independent decoded values; cache consumers never share mutable models.
func Read[T any](ctx context.Context, c *Cache, entry string, load func(context.Context) (T, error)) (T, error) {
	if c == nil {
		return load(ctx)
	}
	loader := func(ctx context.Context) ([]byte, error) {
		v, err := load(ctx)
		if err != nil {
			return nil, err
		}
		return json.Marshal(v)
	}
	data, token, err := c.read(ctx, entry, loader)
	var v T
	if err != nil {
		return v, err
	}
	if err = json.Unmarshal(data, &v); err == nil {
		return v, nil
	}
	// Wrong JSON shape is a miss, never an application error or stale fallback.
	c.discard(ctx, entry, token)
	data, _, err = c.read(ctx, entry, loader)
	if err != nil {
		return v, err
	}
	err = json.Unmarshal(data, &v)
	return v, err
}

func (c *Cache) read(ctx context.Context, entry string, load func(context.Context) ([]byte, error)) (
	[]byte,
	string,
	error,
) {
	var token, payload string
	if c.ready.Load() && time.Now().UnixNano() >= c.retryAfter.Load() {
		var random [16]byte
		if _, err := rand.Read(random[:]); err != nil {
			return nil, "", err
		}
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
	if payload != "" && json.Valid([]byte(payload)) {
		c.stats.hits.Add(1)
		return []byte(payload), token, nil
	}
	if payload != "" {
		c.discard(ctx, entry, token)
		token = ""
	}
	c.stats.misses.Add(1)
	// A canceled waiter leaves a bounded shared load running until LoadTimeout.
	// DoChan allocates one waiter channel, no goroutine per waiter.
	result := c.group.DoChan(
		c.key(entry)+":"+token, func() (any, error) {
			select {
			case c.loads <- struct{}{}:
				defer func() { <-c.loads }()
			default:
				c.stats.rejected.Add(1)
				return nil, ErrBusy
			}
			loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.cfg.LoadTimeout)
			defer cancel()
			c.stats.loads.Add(1)
			data, err := load(loadCtx)
			if err != nil {
				return nil, err
			}
			if token != "" && len(data) <= c.cfg.MaxBytes && c.ready.Load() {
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
		return result.Val.([]byte), token, nil
	}
}
func (c *Cache) discard(ctx context.Context, entry, token string) {
	probe, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	if err := discardScript.Run(probe, c.client, []string{c.key(entry)}, token).Err(); err != nil {
		c.redisFailure()
	}
}

// Invalidate is also used by the durable outbox; it intentionally bypasses the read breaker.
func (c *Cache) Invalidate(ctx context.Context, resource string) error {
	if c == nil {
		return nil
	}
	entries := Entries(resource)
	if len(entries) == 0 {
		return fmt.Errorf("unknown cache invalidation resource")
	}
	keys := make([]string, len(entries))
	for i, e := range entries {
		keys[i] = c.key(e)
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
func (c *Cache) AfterCommit(ctx context.Context, resource string) {
	if c == nil {
		return
	}
	if err := c.Invalidate(context.WithoutCancel(ctx), resource); err != nil {
		// Worker warnings are rate limited by its backoff; mutation details stay at debug level.
		c.log.Debug("Business cache invalidation pending durable retry", "resource", resource)
	}
}

// Start gates hits until the initial backlog has drained. Call exactly once before serving requests.
// drain reports whether no events remain, plus backlog observations for metrics.
func (c *Cache) Start(ctx context.Context, drain func(context.Context) (bool, int64, int64, error)) {
	if c == nil {
		return
	}
	ctx, c.cancel = context.WithCancel(ctx)
	c.workerStarted.Store(true)
	c.ready.Store(false)
	c.wg.Add(1)
	go func() {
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
			batchCtx, cancel := context.WithTimeout(ctx, c.cfg.LoadTimeout)
			done, backlog, oldest, err := drain(batchCtx)
			cancel()
			if backlog >= 0 {
				c.stats.backlog.Store(backlog)
				c.stats.oldest.Store(oldest)
			}
			if err != nil {
				c.ready.Store(false)
				if !wasFailed && ctx.Err() == nil {
					c.log.Warn("Business cache worker unavailable; reads use database fallback")
				}
				wasFailed = true
				delay = min(max(delay*2, time.Second), 30*time.Second)
				continue
			}
			if wasFailed {
				c.log.Info("Business cache worker recovered")
			}
			wasFailed = false
			c.stats.backlog.Store(backlog)
			c.stats.oldest.Store(oldest)
			if done {
				c.ready.Store(true)
				delay = c.cfg.InvalidationInterval
			} else {
				delay = 10 * time.Millisecond
			}
		}
	}()
}
