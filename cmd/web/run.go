package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"os"

	"catalog-desk/internal/authorization"
	"catalog-desk/internal/cache"
	"catalog-desk/internal/config"
	"catalog-desk/internal/database"
	"catalog-desk/internal/i18n"
	"catalog-desk/internal/logger"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/server"
	"catalog-desk/internal/web/middleware"
	"catalog-desk/migrations"
)

func run(ctx context.Context, migrate bool) (result error) {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log, err := logger.New(cfg.Logging)
	if err != nil {
		return err
	}
	defer func() {
		if err := log.Close(); err != nil {
			result = errors.Join(result, fmt.Errorf("close log files: %w", err))
		}
	}()
	if cfg.LocalesDir != "" {
		if err := i18n.LoadDirectory(cfg.LocalesDir); err != nil {
			return fmt.Errorf("locale configuration: %w", err)
		}
	}
	startup, cancel := context.WithTimeout(ctx, cfg.HTTP.StartupTimeout)
	db, err := database.NewPostgres(startup, cfg.Database)
	cancel()
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Error.Error("database close failed")
			if result == nil {
				result = err
			}
		}
	}()
	return runDatabase(ctx, cfg, db, log, migrate)
}

func runAuthorized(ctx context.Context, cfg config.Config, db *sql.DB, log *logger.Logger, limiter *middleware.RateLimiter) error {
	var resolver *authorization.Resolver
	// Authorization Redis
	if cfg.Redis.URL != "" {
		store, err := authorization.NewRedis(cfg.Redis)
		if err != nil {
			return fmt.Errorf("initialize authorization Redis: %w", err)
		}

		defer func() {
			if err := store.Close(); err != nil {
				log.App.Error(
					"Failed to close authorization Redis",
					"error", err,
				)
			}
		}()

		probe, stop := context.WithTimeout(ctx, cfg.Redis.Timeout)
		err = store.Ping(probe)
		stop()

		if err != nil {
			log.App.Warn(
				"Authorization Redis unavailable; using bounded database fallback",
				"error", err,
			)
		}

		resolver, err = authorization.New(
			repository.SessionRepository{
				DB: db,
			},
			store,
			cfg.Redis,
		)
		if err != nil {
			return fmt.Errorf("initialize authorization resolver: %w", err)
		}

		defer resolver.Close()
	}

	return serve(ctx, cfg, db, log, limiter, resolver)
}

func serve(ctx context.Context, cfg config.Config, db *sql.DB, log *logger.Logger, limiter *middleware.RateLimiter, resolver *authorization.Resolver) error {
	// Business cache
	businessCache, err := cache.New(
		cfg.DBCache,
		cfg.Redis,
		log.App,
	)
	if err != nil {
		return fmt.Errorf("initialize business cache: %w", err)
	}

	if businessCache != nil {
		defer func() {
			if err := businessCache.Close(); err != nil {
				log.App.Error(
					"Failed to close business cache",
					"error", err,
				)
			}
		}()

		outbox := repository.CacheInvalidationRepository{
			DB:    db,
			Cache: businessCache,
		}

		businessCache.Start(ctx, outbox.Drain)
	}

	// Backlog visibility is independent of Redis and DB_CACHE_ENABLED. The observer
	// owns one cancellable goroutine, and closes before the shared DB pool.
	outboxObserver, err := cache.NewOutboxObserver(ctx, cfg.DBCache.OutboxObservationInterval, cfg.DBCache.OutboxObservationTimeout, (repository.CacheInvalidationRepository{DB: db}).Observe, log.App)
	if err != nil {
		return err
	}
	defer outboxObserver.Close()

	// HTTP server
	srv, err := server.New(
		cfg.HTTP,
		server.NewHandler(
			cfg.HTTP,
			server.Dependencies{
				Cache:          businessCache,
				OutboxObserver: outboxObserver,
				RateLimiter:    limiter,
				DB:             db,
				Logger:         log.App,
				ErrorLogger:    log.Error,
				AccessLogger:   log.Access,
				Authorization:  resolver,
			},
		),
		log.App,
	)
	if err != nil {
		return fmt.Errorf("initialize HTTP server: %w", err)
	}

	return srv.Run(ctx, func(address net.Addr) {
		if err := server.PrintStartup(os.Stdout, address); err != nil {
			log.App.Warn("Unable to print startup information", "error", err)
		}
	})
}

func runDatabase(ctx context.Context, cfg config.Config, db *sql.DB, log *logger.Logger, migrate bool) error {
	if migrate {
		migrationCtx, cancel := context.WithTimeout(ctx, cfg.HTTP.StartupTimeout)
		defer cancel()
		if err := migrations.Apply(migrationCtx, db); err != nil {
			return err
		}
		log.App.Info("Database migrations applied")
		return nil
	}
	limiter, err := middleware.NewRateLimiter(cfg.RateLimit, cfg.Redis)
	if err != nil {
		return err
	}
	defer func() {
		if err := limiter.Close(); err != nil {
			log.App.Error("Failed to close rate limiter", "error", err)
		}
	}()
	return runAuthorized(ctx, cfg, db, log, limiter)

}
