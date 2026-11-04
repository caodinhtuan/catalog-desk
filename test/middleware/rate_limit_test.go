package middleware_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"catalog-desk/internal/config"
	"catalog-desk/internal/web/middleware"

	"github.com/redis/go-redis/v9"
)

func requestLimit(h http.Handler, ip string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", "http://example.test/products", nil)
	r.RemoteAddr = net.JoinHostPort(ip, "1234")
	// Spoofing this header must not give a fresh bucket.
	r.Header.Set("X-Forwarded-For", fmt.Sprint(time.Now().UnixNano()))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
}

func TestIPLimitLocalConcurrencyAndIdentity(t *testing.T) {
	l, e := middleware.NewRateLimiter(config.RateLimitConfig{Requests: 10, Window: time.Minute}, config.DefaultRedis())
	if e != nil {
		t.Fatal(e)
	}
	defer func(l *middleware.RateLimiter) {
		err := l.Close()
		if err != nil {
		}
	}(l)
	h := l.Wrap(okHandler())
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(
			func() {
				if requestLimit(h, "127.0.0.1").Code == 204 {
					allowed.Add(1)
				}
			},
		)
	}
	wg.Wait()
	if allowed.Load() != 10 {
		t.Fatalf("allowed=%d", allowed.Load())
	}
	denied := requestLimit(h, "::ffff:127.0.0.1")
	if denied.Code != 429 || denied.Header().Get("Retry-After") == "" {
		t.Fatal("mapped IPv4 bypass or missing retry header")
	}
	if requestLimit(h, "127.0.0.2").Code != 204 {
		t.Fatal("IPs share bucket")
	}
	r := httptest.NewRequest("GET", "http://example.test/healthz", nil)
	r.RemoteAddr = "bad"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 204 {
		t.Fatal("health throttled")
	}
	r = httptest.NewRequest("GET", "http://example.test/products", nil)
	r.RemoteAddr = "bad"
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatal("malformed address accepted")
	}
}
func TestIPLimitDisabledAndExpiry(t *testing.T) {
	for _, n := range []int{0, 1} {
		l, e := middleware.NewRateLimiter(
			config.RateLimitConfig{Requests: n, Window: 20 * time.Millisecond},
			config.DefaultRedis(),
		)
		if e != nil {
			t.Fatal(e)
		}
		h := l.Wrap(okHandler())
		requestLimit(h, "127.0.0.1")
		got := requestLimit(h, "127.0.0.1").Code
		if n == 0 && got != 204 || n == 1 && got != 429 {
			t.Fatalf("disabled/limit: %d", got)
		}
		if n == 1 {
			time.Sleep(30 * time.Millisecond)
			if requestLimit(h, "127.0.0.1").Code != 204 {
				t.Fatal("expired bucket blocked")
			}
		}
		err := l.Close()
		if err != nil {
			return
		}
	}
	if _, e := middleware.NewRateLimiter(
		config.RateLimitConfig{Requests: -1, Window: time.Minute},
		config.DefaultRedis(),
	); e == nil {
		t.Fatal("invalid config accepted")
	}
}
func TestIPLimitFallbackCapacity(t *testing.T) {
	l, e := middleware.NewRateLimiter(config.RateLimitConfig{Requests: 1, Window: time.Minute}, config.DefaultRedis())
	if e != nil {
		t.Fatal(e)
	}
	defer func(l *middleware.RateLimiter) {
		err := l.Close()
		if err != nil {
		}
	}(l)
	h := l.Wrap(okHandler())
	for i := range 10000 {
		if requestLimit(h, fmt.Sprintf("10.%d.%d.%d", i>>16, (i>>8)&255, i&255)).Code != 204 {
			t.Fatalf("bucket %d blocked early", i)
		}
	}
	if requestLimit(h, "192.0.2.1").Code != 429 {
		t.Fatal("capacity did not bound unknown IPs")
	}
	if requestLimit(h, "10.0.0.0").Code != 429 {
		t.Fatal("active bucket evicted")
	}
}

func TestRedisIPLimitSharedAtomicAndOutage(t *testing.T) {
	path, e := exec.LookPath("redis-server")
	if e != nil {
		t.Skip("redis-server required")
	}
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	err := listener.Close()
	if err != nil {
		return
	}
	cmd := exec.Command(
		path,
		"--bind",
		"127.0.0.1",
		"--port",
		strconv.Itoa(port),
		"--save",
		"",
		"--appendonly",
		"no",
		"--dir",
		t.TempDir(),
	)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	running := true
	t.Cleanup(
		func() {
			if running {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			}
		},
	)
	rc := config.DefaultRedis()
	rc.URL = fmt.Sprintf("redis://127.0.0.1:%d/0", port)
	rc.Timeout = 200 * time.Millisecond
	rc.Prefix = "test:rate"
	client := redis.NewClient(&redis.Options{Addr: fmt.Sprintf("127.0.0.1:%d", port)})
	defer func(client *redis.Client) {
		err := client.Close()
		if err != nil {
		}
	}(client)
	for deadline := time.Now().Add(3 * time.Second); ; {
		if client.Ping(context.Background()).Err() == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Redis not ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cfg := config.RateLimitConfig{Requests: 10, Window: time.Minute}
	a, e := middleware.NewRateLimiter(cfg, rc)
	if e != nil {
		t.Fatal(e)
	}
	defer func(a *middleware.RateLimiter) {
		err := a.Close()
		if err != nil {
		}
	}(a)
	b, e := middleware.NewRateLimiter(cfg, rc)
	if e != nil {
		t.Fatal(e)
	}
	defer func(b *middleware.RateLimiter) {
		err := b.Close()
		if err != nil {
		}
	}(b)
	handlers := []http.Handler{a.Wrap(okHandler()), b.Wrap(okHandler())}
	var allowed atomic.Int32
	var wg sync.WaitGroup
	// Warm both client pools before measuring atomic quota.
	requestLimit(handlers[0], "192.0.2.2")
	requestLimit(handlers[1], "192.0.2.2")
	for i := range 30 {
		wg.Go(
			func() {
				w := requestLimit(handlers[i%2], "192.0.2.1")
				if w.Header().Get("X-RateLimit-Mode") != "redis" {
					t.Error("unexpected fallback")
				}
				if w.Code == 204 {
					allowed.Add(1)
				}
			},
		)
	}
	wg.Wait()
	if allowed.Load() != 10 {
		t.Fatalf("Redis shared allowance=%d", allowed.Load())
	}
	// A healthy request is shadow-counted locally; an outage must not reset that local budget.
	cfg.Requests = 1
	c, e := middleware.NewRateLimiter(cfg, rc)
	if e != nil {
		t.Fatal(e)
	}
	defer func(c *middleware.RateLimiter) {
		err := c.Close()
		if err != nil {
		}
	}(c)
	h := c.Wrap(okHandler())
	if requestLimit(h, "192.0.2.3").Code != 204 {
		t.Fatal("healthy request blocked")
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	running = false
	w := requestLimit(h, "192.0.2.3")
	if w.Code != 429 || w.Header().Get("X-RateLimit-Mode") != "fallback" {
		t.Fatal("outage reset quota")
	}
	started := time.Now()
	w = requestLimit(h, "192.0.2.4")
	if w.Code != 204 || w.Header().Get("X-RateLimit-Mode") != "fallback" || time.Since(started) > 500*time.Millisecond {
		t.Fatal("graceful bounded fallback failed")
	}
	// Restart an empty test Redis and verify the circuit probes/rejoins automatically.
	cmd = exec.Command(
		path,
		"--bind",
		"127.0.0.1",
		"--port",
		strconv.Itoa(port),
		"--save",
		"",
		"--appendonly",
		"no",
		"--dir",
		t.TempDir(),
	)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	running = true
	time.Sleep(1100 * time.Millisecond)
	w = requestLimit(h, "192.0.2.5")
	if w.Code != 204 || w.Header().Get("X-RateLimit-Mode") != "redis" {
		t.Fatal("circuit did not recover")
	}

}
