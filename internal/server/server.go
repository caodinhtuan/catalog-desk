package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"catalog-desk/internal/config"
)

type Server struct {
	http *http.Server
	cfg  config.HTTPConfig
	log  *slog.Logger
}

func New(cfg config.HTTPConfig, handler http.Handler, log *slog.Logger) (*Server, error) {
	if handler == nil {
		return nil, fmt.Errorf("HTTP handler is required")
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if log == nil {
		log = slog.Default()
	}
	return &Server{
		cfg: cfg, log: log, http: &http.Server{
			Addr: cfg.Addr, Handler: handler,
			ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
			ReadHeaderTimeout: cfg.ReadHeaderTimeout, ReadTimeout: cfg.ReadTimeout,
			WriteTimeout: cfg.WriteTimeout, IdleTimeout: cfg.IdleTimeout,
		},
	}, nil
}

// Run binds once, notifies optional ready callbacks, then waits for shutdown.
func (s *Server) Run(ctx context.Context, ready ...func(net.Addr)) error {
	if ctx.Err() != nil {
		return nil
	}
	listener, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen HTTP: %w", err)
	}
	return s.Serve(ctx, listener, ready...)
}

// Serve takes ownership of listener. It is also usable with an ephemeral test port.
func (s *Server) Serve(ctx context.Context, listener net.Listener, ready ...func(net.Addr)) error {
	done := make(chan error, 1)
	go func() { done <- s.http.Serve(listener) }()
	s.log.Info("HTTP server listening", "address", listener.Addr().String())
	for _, callback := range ready {
		if callback != nil {
			callback(listener.Addr())
		}
	}
	select {
	case err := <-done:
		// A listener failure can occur while requests are still running.
		shutdownErr := s.shutdown()
		if errors.Is(err, http.ErrServerClosed) {
			return shutdownErr
		}
		return errors.Join(err, shutdownErr)
	case <-ctx.Done():
		err := s.shutdown()
		if err != nil {
			<-done
			return err
		}
		serveErr := <-done
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			return serveErr
		}
		s.log.Info("HTTP server stopped")
		return nil
	}
}

func (s *Server) shutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.ShutdownTimeout)
	defer cancel()
	if err := s.http.Shutdown(ctx); err != nil {
		return errors.Join(fmt.Errorf("shutdown HTTP: %w", err), s.http.Close())
	}
	return nil
}
