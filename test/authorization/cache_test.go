package authorization_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"catalog-desk/internal/server"

	"catalog-desk/internal/authorization"
	"catalog-desk/internal/config"
	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/security"
	"catalog-desk/test/testutil"
)

func redisStore(t *testing.T) (*authorization.RedisStore, config.RedisConfig) {
	t.Helper()
	path, err := exec.LookPath("redis-server")
	if err != nil {
		t.Skip("redis-server required for Redis integration tests")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	err = listener.Close()
	if err != nil {
		return nil, config.RedisConfig{}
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
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	cfg := config.DefaultRedis()
	cfg.URL = fmt.Sprintf("redis://127.0.0.1:%d/0", port)
	cfg.Timeout = 200 * time.Millisecond
	cfg.Prefix = "test:authz"
	store, err := authorization.NewRedis(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	for deadline := time.Now().Add(3 * time.Second); ; {
		ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
		err = store.Ping(ctx)
		cancel()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	return store, cfg
}
func session(t *testing.T, db *sql.DB) (string, int64) {
	t.Helper()
	raw := strings.Repeat("a", 64)
	var id int64
	if err := db.QueryRow(
		`INSERT INTO users(full_name,email,password_hash,role) 
				VALUES('Cache user','cache@example.test','unused','viewer') 
				RETURNING id`,
	).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := (repository.SessionRepository{DB: db}).Create(
		context.Background(),
		model.UserSession{TokenHash: security.Digest(raw), UserID: id, ExpiresAt: time.Now().Add(time.Hour)},
	); err != nil {
		t.Fatal(err)
	}
	return raw, id
}
func resolver(
	t *testing.T,
	source authorization.Source,
	store authorization.Store,
	cfg config.RedisConfig,
) *authorization.Resolver {
	t.Helper()
	r, e := authorization.New(source, store, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(r.Close)
	return r
}
func allowed(t *testing.T, r *authorization.Resolver, raw, intent string, want bool) {
	t.Helper()
	u, err := r.Session(context.Background(), raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.Allows(intent) != want {
		t.Fatalf("%s = %v, expected %v", intent, u.Allows(intent), want)
	}
}
func TestRedisCacheCommitRollbackRevokeAndMultipleInstances(t *testing.T) {
	db := testutil.Database(t)
	raw, id := session(t, db)
	store, cfg := redisStore(t)
	source := repository.SessionRepository{DB: db}
	a := resolver(t, source, store, cfg)
	b := resolver(t, source, store, cfg)
	allowed(t, a, raw, "catalog.products:read", true)
	allowed(t, b, raw, "catalog.products:read", true)
	if b.Stats().Hits != 1 {
		t.Fatal("second instance did not use shared snapshot")
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("DELETE FROM role_permissions WHERE role_code='viewer' AND permission_code='read'"); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	allowed(t, b, raw, "catalog.products:read", true)
	if _, err = db.Exec("DELETE FROM role_permissions WHERE role_code='viewer' AND permission_code='read'"); err != nil {
		t.Fatal(err)
	}
	allowed(t, a, raw, "catalog.products:read", false)
	allowed(t, b, raw, "catalog.products:read", false)
	if _, err = db.Exec("UPDATE users SET is_active=false WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Session(context.Background(), raw); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("disabled cached user accepted: %v", err)
	}
	if _, err = db.Exec("UPDATE users SET is_active=true WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	if err = source.Delete(context.Background(), raw); err != nil {
		t.Fatal(err)
	}
	if _, err = b.Session(context.Background(), raw); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("revoked cached session accepted: %v", err)
	}
}

type brokenStore struct{ block bool }

func (s brokenStore) Get(ctx context.Context, _ string) ([]byte, error) {
	if s.block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return []byte("corrupt-json"), nil
}
func (s brokenStore) Set(ctx context.Context, _ string, _ []byte, _ time.Duration) error {
	if s.block {
		<-ctx.Done()
		return ctx.Err()
	}
	return errors.New("redis unavailable")
}
func TestCorruptAndTimeoutFallbackRemainAuthoritative(t *testing.T) {
	db := testutil.Database(t)
	raw, _ := session(t, db)
	cfg := config.DefaultRedis()
	cfg.Timeout = 10 * time.Millisecond
	for _, block := range []bool{false, true} {
		r := resolver(t, repository.SessionRepository{DB: db}, brokenStore{block}, cfg)
		allowed(t, r, raw, "catalog.products:read", true)
		if r.Stats().Loads != 1 || r.Stats().Hits != 0 {
			t.Fatal("cache failure did not load DB")
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	r := resolver(t, repository.SessionRepository{DB: db}, brokenStore{}, cfg)
	if _, err := r.Session(context.Background(), raw); err == nil {
		t.Fatal("DB failure must fail closed")
	}
}

type controlledSource struct {
	repository.SessionRepository
	count   atomic.Int64
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (s *controlledSource) AuthorizationSnapshot(ctx context.Context, id int64) (
	*model.User,
	repository.AuthorizationVersion,
	error,
) {
	s.count.Add(1)
	u, v, e := s.SessionRepository.AuthorizationSnapshot(ctx, id)
	s.once.Do(
		func() {
			close(s.entered)
			select {
			case <-s.release:
			case <-ctx.Done():
				e = ctx.Err()
			}
		},
	)
	return u, v, e
}
func TestStaleFillCannotPoisonNewVersion(t *testing.T) {
	db := testutil.Database(t)
	raw, _ := session(t, db)
	store, cfg := redisStore(t)
	source := &controlledSource{
		SessionRepository: repository.SessionRepository{DB: db},
		entered:           make(chan struct{}),
		release:           make(chan struct{}),
	}
	a := resolver(t, source, store, cfg)
	b := resolver(t, source.SessionRepository, store, cfg)
	done := make(chan error, 1)
	go func() { _, e := a.Session(context.Background(), raw); done <- e }()
	<-source.entered
	if _, e := db.Exec(
		"DELETE FROM role_permissions WHERE role_code='viewer' AND permission_code='read'",
	); e != nil {
		t.Fatal(e)
	}
	allowed(t, b, raw, "catalog.products:read", false)
	close(source.release)
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	allowed(t, a, raw, "catalog.products:read", false)
	allowed(t, b, raw, "catalog.products:read", false)
}
func TestSingleFlightAndCanceledWaiter(t *testing.T) {
	db := testutil.Database(t)
	raw, _ := session(t, db)
	store, cfg := redisStore(t)
	source := &controlledSource{
		SessionRepository: repository.SessionRepository{DB: db},
		entered:           make(chan struct{}),
		release:           make(chan struct{}),
	}
	r := resolver(t, source, store, cfg)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, e := r.Session(ctx, raw); done <- e }()
	<-source.entered
	cancel()
	if e := <-done; !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	results := make(chan error, 20)
	for range 20 {
		wg.Go(func() { _, e := r.Session(context.Background(), raw); results <- e })
	}
	// All additional callers reach the shared wait before releasing the DB snapshot.
	time.Sleep(100 * time.Millisecond)
	close(source.release)
	wg.Wait()
	close(results)
	for e := range results {
		if e != nil {
			t.Fatal(e)
		}
	}
	if source.count.Load() != 1 {
		t.Fatalf("stampede caused %d DB snapshots", source.count.Load())
	}
}

func TestCachedWildcardProvenanceRebindAndMutationRecheck(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	raw, id := session(t, db)
	store, cfg := redisStore(t)
	for _, stmt := range []string{
		"UPDATE authorization_policy SET mode='granular'",
		`INSERT INTO permissions(code,name,group_name) 
			VALUES('catalog.products:*','All products','Products'),
			      ('custom.products:edit','Edit bound product','Products')`,
		"INSERT INTO roles(code,name) VALUES('cache_writer','Cache writer')",
		"INSERT INTO role_permissions(role_code,permission_code) VALUES('cache_writer','catalog.products:*')",
	} {
		if _, e := db.Exec(stmt); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := db.Exec("INSERT INTO user_roles(user_id,role_code) VALUES($1,'cache_writer')", id); e != nil {
		t.Fatal(e)
	}
	r := resolver(t, repository.SessionRepository{DB: db}, store, cfg)
	allowed(t, r, raw, "catalog.products:update", true)
	u, e := r.Session(context.Background(), raw)
	if e != nil {
		t.Fatal(e)
	}
	if len(u.Roles) != 2 || !u.Allows("catalog.products:update") {
		t.Fatal("cache lost multi-role grants")
	}
	if _, e = db.Exec(
		`DELETE FROM role_permissions WHERE role_code='cache_writer'; 
				INSERT INTO role_permissions(role_code,permission_code) VALUES('cache_writer','custom.products:edit'); 
				
				UPDATE resource_permissions 
				SET permission_code='custom.products:edit' 
				WHERE resource_key='catalog.products' AND action_key='update'`,
	); e != nil {
		t.Fatal(e)
	}
	allowed(t, r, raw, "catalog.products:update", true)
	if _, e = db.Exec(
		"DELETE FROM user_roles WHERE user_id=$1 AND role_code='cache_writer'", id,
	); e != nil {
		t.Fatal(e)
	}
	allowed(t, r, raw, "catalog.products:update", false)
	p, e := (repository.ProductRepository{DB: db}).Get(testutil.SystemContext(), f.Product)
	if e != nil {
		t.Fatal(e)
	}
	p.Name = "Must not persist"
	if _, e = (repository.ProductRepository{DB: db}).Save(
		model.WithAuthorization(
			context.Background(),
			u,
			"catalog.products:update",
		), p, nil,
	); e == nil {
		t.Fatal("cached stale grant allowed mutation")
	}
}

type hangingSource struct {
	repository.SessionRepository
	entered chan struct{}
	once    sync.Once
}

func (s *hangingSource) AuthorizationSnapshot(ctx context.Context, _ int64) (
	*model.User,
	repository.AuthorizationVersion,
	error,
) {
	s.once.Do(func() { close(s.entered) })
	<-ctx.Done()
	return nil, repository.AuthorizationVersion{}, ctx.Err()
}
func TestFallbackHasBoundedCapacityAndDeadline(t *testing.T) {
	db := testutil.Database(t)
	raw, id := session(t, db)
	cfg := config.DefaultRedis()
	cfg.MaxLoads = 1
	cfg.LoadTimeout = 200 * time.Millisecond
	source := &hangingSource{SessionRepository: repository.SessionRepository{DB: db}, entered: make(chan struct{})}
	r := resolver(t, source, brokenStore{}, cfg)
	done := make(chan error, 1)
	go func() { _, e := r.Session(context.Background(), raw); done <- e }()
	<-source.entered
	// A different version/key cannot bypass the global load limit.
	if _, e := db.Exec(
		"UPDATE users SET authorization_version=authorization_version+1 WHERE id=$1", id,
	); e != nil {
		t.Fatal(e)
	}
	if _, e := r.Session(context.Background(), raw); !errors.Is(e, authorization.ErrBusy) {
		t.Fatalf("unbounded fallback: %v", e)
	}
	if e := <-done; !errors.Is(e, context.DeadlineExceeded) {
		t.Fatalf("load deadline ignored: %v", e)
	}
	if r.Stats().Rejected != 1 {
		t.Fatal("rejection metric missing")
	}
}

func TestHTTPUsesVersionedResolverAndProtectsCacheStats(t *testing.T) {
	db := testutil.Database(t)
	testutil.Seed(t, db)
	raw, id := session(t, db)
	store, cfg := redisStore(t)
	r := resolver(t, repository.SessionRepository{DB: db}, store, cfg)
	h := server.NewHandler(config.DefaultHTTP(), server.Dependencies{DB: db, Authorization: r})
	request := func(path string, want int) {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(&http.Cookie{Name: "catalog_session", Value: raw})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: %d expected %d", path, w.Code, want)
		}
	}
	request("/products", 200)
	request("/products", 200)
	if r.Stats().Hits == 0 {
		t.Fatal("HTTP middleware did not use cache")
	}
	request("/authorization/cache", 403)
	if _, e := db.Exec(
		"DELETE FROM role_permissions WHERE role_code='viewer' AND permission_code='read'",
	); e != nil {
		t.Fatal(e)
	}
	request("/products", 403)
	if _, e := db.Exec("UPDATE users SET role='admin' WHERE id=$1", id); e != nil {
		t.Fatal(e)
	}
	request("/authorization/cache", 200)
}

type recordingStore struct {
	authorization.Store
	key  string
	data []byte
}

func (s *recordingStore) Set(ctx context.Context, key string, b []byte, ttl time.Duration) error {
	s.key = key
	s.data = append([]byte(nil), b...)
	return s.Store.Set(ctx, key, b, ttl)
}
func TestInvalidEnvelopeAndOversizedEntryAreRebuilt(t *testing.T) {
	db := testutil.Database(t)
	raw, _ := session(t, db)
	store, cfg := redisStore(t)
	tracked := &recordingStore{Store: store}
	r := resolver(t, repository.SessionRepository{DB: db}, tracked, cfg)
	allowed(t, r, raw, "catalog.products:read", true)
	original := append([]byte(nil), tracked.data...)
	for _, kind := range []string{"Schema", "UserID", "Digest", "oversized", "empty"} {
		var data []byte
		switch kind {
		case "oversized":
			data = []byte(strings.Repeat("x", cfg.MaxSnapshotBytes+100))
		case "empty":
			data = []byte{}
		default:
			var value map[string]any
			if e := json.Unmarshal(original, &value); e != nil {
				t.Fatal(e)
			}
			if kind == "Digest" {
				value[kind] = "wrong"
			} else {
				value[kind] = 999999
			}
			var e error
			data, e = json.Marshal(value)
			if e != nil {
				t.Fatal(e)
			}
		}
		if e := store.Set(context.Background(), tracked.key, data, time.Minute); e != nil {
			t.Fatal(e)
		}
		before := r.Stats().Loads
		allowed(t, r, raw, "catalog.products:read", true)
		if r.Stats().Loads != before+1 {
			t.Fatalf("%s envelope not rebuilt", kind)
		}
	}
}

func TestRecreatedUserIDCannotReuseDeletedUsersSnapshot(t *testing.T) {
	db := testutil.Database(t)
	raw, id := session(t, db)
	store, cfg := redisStore(t)
	r := resolver(t, repository.SessionRepository{DB: db}, store, cfg)
	if _, e := db.Exec("UPDATE users SET role='admin' WHERE id=$1", id); e != nil {
		t.Fatal(e)
	}
	allowed(t, r, raw, "identity.rbac:manage", true)
	var oldVersion int64
	if e := db.QueryRow("SELECT authorization_version FROM users WHERE id=$1", id).Scan(&oldVersion); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Exec("DELETE FROM users WHERE id=$1", id); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Exec(
		`INSERT INTO users(id,full_name,email,password_hash,role) 
    			OVERRIDING SYSTEM VALUE VALUES($1,'New account','new-cache@example.test','unused','viewer')`,
		id,
	); e != nil {
		t.Fatal(e)
	}
	// Even a reset/reused numeric version cannot resurrect another identity's grant.
	if _, e := db.Exec(
		"UPDATE users SET authorization_version=$2 WHERE id=$1", id, oldVersion,
	); e != nil {
		t.Fatal(e)
	}
	if e := (repository.SessionRepository{DB: db}).Create(
		context.Background(),
		model.UserSession{TokenHash: security.Digest(raw), UserID: id, ExpiresAt: time.Now().Add(time.Hour)},
	); e != nil {
		t.Fatal(e)
	}
	allowed(t, r, raw, "identity.rbac:manage", false)
}

func TestExpiredRedisEntryLoadsSnapshotAgain(t *testing.T) {
	db := testutil.Database(t)
	raw, _ := session(t, db)
	store, cfg := redisStore(t)
	tracked := &recordingStore{Store: store}
	r := resolver(t, repository.SessionRepository{DB: db}, tracked, cfg)
	allowed(t, r, raw, "catalog.products:read", true)
	if e := store.Set(context.Background(), tracked.key, tracked.data, time.Millisecond); e != nil {
		t.Fatal(e)
	}
	time.Sleep(20 * time.Millisecond)
	allowed(t, r, raw, "catalog.products:read", true)
	if r.Stats().Loads != 2 {
		t.Fatal("expired entry was not reloaded")
	}
	if _, e := db.Exec("UPDATE user_sessions SET expires_at=now()-interval '1 minute'"); e != nil {
		t.Fatal(e)
	}
	if _, e := r.Session(context.Background(), raw); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("expired session used warm cache", e)
	}
}
