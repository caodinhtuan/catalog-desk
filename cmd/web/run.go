package main

import (
	"context"
	"errors"
	"fmt"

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
	defer func(limiter *middleware.RateLimiter) {
		err := limiter.Close()
		if err != nil {
		}
	}(limiter)
	var resolver *authorization.Resolver
	if cfg.Redis.URL != "" {
		store, err := authorization.NewRedis(cfg.Redis)
		if err != nil {
			return err
		}
		defer func(store *authorization.RedisStore) {
			err := store.Close()
			if err != nil {
			}
		}(store)
		probe, stop := context.WithTimeout(ctx, cfg.Redis.Timeout)
		err = store.Ping(probe)
		stop()
		if err != nil {
			log.App.Warn("Authorization Redis unavailable; using bounded database fallback")
		}
		resolver, err = authorization.New(repository.SessionRepository{DB: db}, store, cfg.Redis)
		if err != nil {
			return err
		}
		defer resolver.Close()
	}
	businessCache, err := cache.New(cfg.DBCache, cfg.Redis, log.App)
	if err != nil {
		return err
	}
	defer businessCache.Close()
	if businessCache != nil {
		outbox := repository.CacheInvalidationRepository{DB: db, Cache: businessCache}
		businessCache.Start(ctx, outbox.Drain)
	}
	srv, err := server.New(
		cfg.HTTP,
		server.NewHandler(
			cfg.HTTP,
			server.Dependencies{
				Cache:       businessCache,
				RateLimiter: limiter, DB: db, Logger: log.App, ErrorLogger: log.Error,
				AccessLogger: log.Access, Authorization: resolver,
			},
		),
		log.App,
	)
	if err != nil {
		return err
	}
	return srv.Run(ctx)
}
