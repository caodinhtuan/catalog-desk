package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"catalog-desk/internal/config"

	"github.com/redis/go-redis/v9"
)

// INCR and expiry are atomic. The window starts with the first request per IP.
const ipLimitScript = `
local n = redis.call('INCR', KEYS[1])
if n == 1 or redis.call('PTTL', KEYS[1]) < 0 then
 redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return {n, redis.call('PTTL', KEYS[1])}
`

const localIPCapacity = 10000

type ipWindow struct {
	count   int
	expires time.Time
}

// RateLimiter uses Redis across processes, with bounded per-process fallback.
// It never trusts client-supplied forwarding headers. Construct once per process.
type RateLimiter struct {
	cfg         config.RateLimitConfig
	client      *redis.Client
	prefix      string
	timeout     time.Duration
	mu          sync.Mutex
	windows     map[string]ipWindow
	nextCleanup time.Time
	retryAt     time.Time
	probing     bool
}

func NewRateLimiter(cfg config.RateLimitConfig, rc config.RedisConfig) (*RateLimiter, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	l := &RateLimiter{
		cfg:     cfg,
		prefix:  rc.Prefix + ":ip-rate:v1:",
		timeout: rc.Timeout,
		windows: make(map[string]ipWindow),
	}
	if cfg.Requests == 0 || rc.URL == "" {
		return l, nil
	}
	if err := rc.Validate(); err != nil {
		return nil, err
	}
	opt, err := redis.ParseURL(rc.URL)
	if err != nil {
		return nil, fmt.Errorf("invalid rate limiter Redis configuration")
	}
	opt.DialTimeout = rc.Timeout
	opt.ReadTimeout = rc.Timeout
	opt.WriteTimeout = rc.Timeout
	opt.PoolTimeout = rc.Timeout
	opt.PoolSize = rc.PoolSize
	opt.MaxActiveConns = rc.PoolSize
	opt.MaxRetries = -1
	opt.ContextTimeoutEnabled = true
	opt.Protocol = 2
	opt.DisableIdentity = true
	l.client = redis.NewClient(opt)
	return l, nil
}
func (l *RateLimiter) Close() error {
	if l.client != nil {
		return l.client.Close()
	}
	return nil
}

// shadow tracks healthy traffic too, so an outage does not start a fresh local allowance.
// Unknown IPs are denied when the bounded fallback table is full; active buckets are never evicted.
func (l *RateLimiter) shadow(key string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.windows) >= localIPCapacity && !now.Before(l.nextCleanup) {
		for k, v := range l.windows {
			if !now.Before(v.expires) {
				delete(l.windows, k)
			}
		}
		l.nextCleanup = now.Add(time.Second)
	}
	v, ok := l.windows[key]
	if !ok || !now.Before(v.expires) {
		if !ok && len(l.windows) >= localIPCapacity {
			return false, time.Second
		}
		v = ipWindow{expires: now.Add(l.cfg.Window)}
	}
	// Saturate: rejected traffic cannot overflow the counter.
	if v.count <= l.cfg.Requests {
		v.count++
	}
	l.windows[key] = v
	return v.count <= l.cfg.Requests, v.expires.Sub(now)
}
func (l *RateLimiter) redisPermit(now time.Time) (bool, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.retryAt.IsZero() {
		if now.Before(l.retryAt) || l.probing {
			return false, false
		}
		l.probing = true
		return true, true
	}
	return true, false
}
func (l *RateLimiter) redisResult(failed, probe bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if failed {
		l.retryAt = time.Now().Add(time.Second)
	} else if probe {
		l.retryAt = time.Time{}
	}
	if probe {
		l.probing = false
	}
}

// Wrap limits dynamic requests before session/DB lookup. Static assets and health are exempt.
func (l *RateLimiter) Wrap(next http.Handler) http.Handler {
	if l.cfg.Requests == 0 {
		return next
	}
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" || r.URL.Path == "/favicon.ico" || strings.HasPrefix(r.URL.Path, "/static/") {
				next.ServeHTTP(w, r)
				return
			}
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				http.Error(w, "Invalid client address", http.StatusBadRequest)
				return
			}
			ip, err := netip.ParseAddr(host)
			if err != nil {
				http.Error(w, "Invalid client address", http.StatusBadRequest)
				return
			}
			sum := sha256.Sum256([]byte(ip.Unmap().String()))
			key := hex.EncodeToString(sum[:])
			allowed, retry := l.shadow(key, time.Now())
			allowed, retry, mode := l.redisLimit(r.Context(), key, allowed, retry)
			if r.Context().Err() != nil {
				return
			}
			w.Header().Set("X-RateLimit-Mode", mode)
			if !allowed {
				w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(retry.Seconds())))))
				w.Header().Set("Cache-Control", "no-store")
				http.Error(w, "Too many requests. Please try again later.", http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		},
	)
}

func (l *RateLimiter) redisLimit(ctx context.Context, key string, allowed bool, retry time.Duration) (bool, time.Duration, string) {
	mode := "local"
	if l.client != nil {
		mode = "fallback"
		if use, probe := l.redisPermit(time.Now()); use {
			ctx, cancel := context.WithTimeout(ctx, l.timeout)
			values, e := l.client.Eval(
				ctx,
				ipLimitScript,
				[]string{l.prefix + key},
				l.cfg.Window.Milliseconds(),
			).Int64Slice()
			cancel()
			valid := e == nil && len(values) == 2 && values[0] > 0 && values[1] >= 0
			l.redisResult(!valid, probe)
			if valid {
				allowed = values[0] <= int64(l.cfg.Requests)
				retry = time.Duration(values[1]) * time.Millisecond
				mode = "redis"
			}
		}
	}
	return allowed, retry, mode
}
