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
	defer l.Close()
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
		assertLimitExpiryCase(t, n)
	}
	assertInvalidRateLimitConfig(t)
}

func assertLimitExpiryCase(t *testing.T, limit int) {
	t.Helper()
	l, err := middleware.NewRateLimiter(config.RateLimitConfig{Requests: limit, Window: 20 * time.Millisecond}, config.DefaultRedis())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	h := l.Wrap(okHandler())
	requestLimit(h, "127.0.0.1")
	got := requestLimit(h, "127.0.0.1").Code
	if limit == 0 && got != 204 || limit == 1 && got != 429 {
		t.Fatalf("disabled/limit: %d", got)
	}
	if limit == 1 {
		time.Sleep(30 * time.Millisecond)
		if requestLimit(h, "127.0.0.1").Code != 204 {
			t.Fatal("expired bucket blocked")
		}
	}
}

func assertInvalidRateLimitConfig(t *testing.T) {
	t.Helper()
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
	defer l.Close()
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

type rateLimitRedisHarness struct {
	path    string
	port    int
	command *exec.Cmd
	client  *redis.Client
	config  config.RedisConfig
	running bool
}

func TestRedisIPLimitSharedAtomicAndOutage(t *testing.T) {
	harness := startRateLimitRedis(t)
	assertRedisSharedAllowance(t, harness.config)
	assertRedisOutageFallbackAndRecovery(t, harness)
}

func startRateLimitRedis(t *testing.T) *rateLimitRedisHarness {
	t.Helper()
	path, err := exec.LookPath("redis-server")
	if err != nil {
		t.Skip("redis-server required")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err = listener.Close(); err != nil {
		t.Fatal(err)
	}
	harness := &rateLimitRedisHarness{path: path, port: port}
	harness.start(t)
	harness.config = config.DefaultRedis()
	harness.config.URL = fmt.Sprintf("redis://127.0.0.1:%d/0", port)
	harness.config.Timeout = 200 * time.Millisecond
	harness.config.Prefix = "test:rate"
	harness.client = redis.NewClient(&redis.Options{Addr: fmt.Sprintf("127.0.0.1:%d", port)})
	t.Cleanup(func() {
		_ = harness.client.Close()
		harness.stop()
	})
	awaitRateLimitRedis(t, harness.client)
	return harness
}

func (h *rateLimitRedisHarness) start(t *testing.T) {
	t.Helper()
	h.command = exec.Command(h.path, "--bind", "127.0.0.1", "--port", strconv.Itoa(h.port), "--save", "", "--appendonly", "no", "--dir", t.TempDir())
	h.command.Stdout, h.command.Stderr = io.Discard, io.Discard
	if err := h.command.Start(); err != nil {
		t.Fatal(err)
	}
	h.running = true
}

func (h *rateLimitRedisHarness) stop() {
	if !h.running {
		return
	}
	_ = h.command.Process.Kill()
	_ = h.command.Wait()
	h.running = false
}

func awaitRateLimitRedis(t *testing.T, client *redis.Client) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for client.Ping(context.Background()).Err() != nil {
		if time.Now().After(deadline) {
			t.Fatal("Redis not ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func assertRedisSharedAllowance(t *testing.T, rc config.RedisConfig) {
	t.Helper()
	cfg := config.RateLimitConfig{Requests: 10, Window: time.Minute}
	first := newRedisRateLimiter(t, cfg, rc)
	second := newRedisRateLimiter(t, cfg, rc)
	handlers := []http.Handler{first.Wrap(okHandler()), second.Wrap(okHandler())}
	requestLimit(handlers[0], "192.0.2.2")
	requestLimit(handlers[1], "192.0.2.2")
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for i := range 30 {
		wg.Go(func() {
			response := requestLimit(handlers[i%2], "192.0.2.1")
			if response.Header().Get("X-RateLimit-Mode") != "redis" {
				t.Error("unexpected fallback")
			}
			if response.Code == 204 {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if allowed.Load() != 10 {
		t.Fatalf("Redis shared allowance=%d", allowed.Load())
	}
}

func newRedisRateLimiter(t *testing.T, cfg config.RateLimitConfig, rc config.RedisConfig) *middleware.RateLimiter {
	t.Helper()
	limiter, err := middleware.NewRateLimiter(cfg, rc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = limiter.Close() })
	return limiter
}

func assertRedisOutageFallbackAndRecovery(t *testing.T, h *rateLimitRedisHarness) {
	t.Helper()
	cfg := config.RateLimitConfig{Requests: 1, Window: time.Minute}
	limiter := newRedisRateLimiter(t, cfg, h.config)
	handler := limiter.Wrap(okHandler())
	if requestLimit(handler, "192.0.2.3").Code != 204 {
		t.Fatal("healthy request blocked")
	}
	h.stop()
	assertRedisFallbackQuota(t, handler)
	h.start(t)
	time.Sleep(1100 * time.Millisecond)
	response := requestLimit(handler, "192.0.2.5")
	if response.Code != 204 || response.Header().Get("X-RateLimit-Mode") != "redis" {
		t.Fatal("circuit did not recover")
	}
}

func assertRedisFallbackQuota(t *testing.T, handler http.Handler) {
	t.Helper()
	denied := requestLimit(handler, "192.0.2.3")
	if denied.Code != 429 || denied.Header().Get("X-RateLimit-Mode") != "fallback" {
		t.Fatal("outage reset quota")
	}
	started := time.Now()
	allowed := requestLimit(handler, "192.0.2.4")
	if allowed.Code != 204 || allowed.Header().Get("X-RateLimit-Mode") != "fallback" || time.Since(started) > 500*time.Millisecond {
		t.Fatal("graceful bounded fallback failed")
	}
}
