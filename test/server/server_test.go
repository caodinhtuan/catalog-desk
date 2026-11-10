package server_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"catalog-desk/internal/config"
	"catalog-desk/internal/server"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
func newServer(t *testing.T, handler http.Handler, timeout time.Duration) *server.Server {
	t.Helper()
	cfg := config.DefaultHTTP()
	cfg.Addr = "127.0.0.1:0"
	cfg.ShutdownTimeout = timeout
	srv, err := server.New(cfg, handler, quiet())
	if err != nil {
		t.Fatal(err)
	}
	return srv
}
func listener(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}
func wait[T any](t *testing.T, c <-chan T) T {
	t.Helper()
	select {
	case value := <-c:
		return value
	case <-time.After(3 * time.Second):
		t.Fatal("server operation timed out")
		var zero T
		return zero
	}
}
func TestShutdownDrainsInflightRequest(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	srv := newServer(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				close(started)
				<-release
				_, _ = io.WriteString(w, "finished")
			},
		), time.Second,
	)
	l := listener(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, l) }()
	result := make(chan string, 1)
	go func() {
		client := &http.Client{Timeout: 2 * time.Second}
		response, err := client.Get("http://" + l.Addr().String())
		if err != nil {
			result <- err.Error()
			return
		}
		defer func(Body io.ReadCloser) {
			err := Body.Close()
			if err != nil {
			}
		}(response.Body)
		data, _ := io.ReadAll(response.Body)
		result <- string(data)
	}()
	wait(t, started)
	cancel()
	select {
	case err := <-done:
		t.Fatalf("returned before request drained: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	close(release)
	if got := wait(t, result); got != "finished" {
		t.Fatal(got)
	}
	if err := wait(t, done); err != nil {
		t.Fatal(err)
	}
}
func TestShutdownTimeoutClosesActiveConnection(t *testing.T) {
	started := make(chan struct{})
	canceled := make(chan struct{})
	srv := newServer(
		t,
		http.HandlerFunc(
			func(
				w http.ResponseWriter,
				r *http.Request,
			) {
				close(started)
				<-r.Context().Done()
				close(canceled)
			},
		),
		40*time.Millisecond,
	)
	l := listener(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, l) }()
	requestDone := make(chan struct{})
	go func() {
		defer close(requestDone)
		client := &http.Client{Timeout: 2 * time.Second}
		response, err := client.Get("http://" + l.Addr().String())
		if err == nil {
			_ = response.Body.Close()
		}
	}()
	wait(t, started)
	cancel()
	if err := wait(t, done); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected shutdown timeout, got %v", err)
	}
	wait(t, canceled)
	wait(t, requestDone)
}
func TestListenFailureAndCanceledStart(t *testing.T) {
	l := listener(t)
	cfg := config.DefaultHTTP()
	cfg.Addr = l.Addr().String()
	srv, err := server.New(cfg, http.NotFoundHandler(), quiet())
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Run(context.Background()); err == nil {
		t.Fatal("occupied port was accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := srv.Run(ctx); err != nil {
		t.Fatal(err)
	}
}
func TestListenerFailureStillDrainsRequests(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	srv := newServer(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				close(started)
				<-release
				_, _ = io.WriteString(w, "drained")
			},
		), time.Second,
	)
	l := listener(t)
	done := make(chan error, 1)
	go func() { done <- srv.Serve(context.Background(), l) }()
	requestDone := make(chan struct{})
	go func() {
		defer close(requestDone)
		client := &http.Client{Timeout: 2 * time.Second}
		res, err := client.Get("http://" + l.Addr().String())
		if err == nil {
			_, _ = io.Copy(io.Discard, res.Body)
			_ = res.Body.Close()
		}
	}()
	wait(t, started)
	_ = l.Close()
	select {
	case err := <-done:
		t.Fatalf("listener failure skipped drain: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	close(release)
	wait(t, requestDone)
	if err := wait(t, done); err == nil {
		t.Fatal("lost listener error")
	}
}

func TestReadyCallbackUsesActualBoundPort(t *testing.T) {
	srv := newServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "ready") }), time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ready := make(chan net.Addr, 1)
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx, func(addr net.Addr) { ready <- addr }) }()
	addr := wait(t, ready)
	_, port, err := net.SplitHostPort(addr.String())
	if err != nil || port == "0" || port == "" {
		t.Fatalf("invalid ready address: %s %v", addr, err)
	}
	response, err := (&http.Client{Timeout: time.Second}).Get("http://" + addr.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("server not ready: %d", response.StatusCode)
	}
	cancel()
	if err := wait(t, done); err != nil {
		t.Fatal(err)
	}
}

func TestFailedBindDoesNotNotifyReady(t *testing.T) {
	occupied := listener(t)
	cfg := config.DefaultHTTP()
	cfg.Addr = occupied.Addr().String()
	srv, err := server.New(cfg, http.NotFoundHandler(), quiet())
	if err != nil {
		t.Fatal(err)
	}
	called := false
	if err = srv.Run(context.Background(), func(net.Addr) { called = true }); err == nil {
		t.Fatal("expected bind failure")
	}
	if called {
		t.Fatal("ready callback ran before successful bind")
	}
}
