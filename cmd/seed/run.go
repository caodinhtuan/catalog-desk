package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"catalog-desk/internal/config"
	"catalog-desk/internal/database"
	"catalog-desk/internal/logger"
	"catalog-desk/internal/seed"
)

func run(ctx context.Context, mode string, reset bool) (result error) {
	if mode != "bootstrap" && mode != "demo" {
		return fmt.Errorf("seed mode must be bootstrap or demo")
	}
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
	seedCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return executeSeed(seedCtx, db, log, mode, reset)
}

func executeSeed(seedCtx context.Context, db *sql.DB, log *logger.Logger, mode string, reset bool) error {
	if reset {
		if err := seed.ResetAndRun(seedCtx, db); err != nil {
			return err
		}
		log.App.Info("Application tables reset, migrations applied and complete demo data recreated.")
	} else if mode == "bootstrap" {
		if err := seed.Bootstrap(seedCtx, db, seed.BootstrapAdmin{
			Name: os.Getenv("BOOTSTRAP_ADMIN_NAME"), Email: os.Getenv("BOOTSTRAP_ADMIN_EMAIL"), Password: os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"),
		}); err != nil {
			return err
		}
		log.App.Info("RBAC bootstrap complete. Existing bootstrap is a no-op; no demo business data created.")
	} else {
		if err := seed.Run(seedCtx, db); err != nil {
			return err
		}
		log.App.Info("Demo data ready: 72 categories, 32 brands, 36 tags, 180 products, 84 customers, 168 addresses, 24 warehouses and 84 orders. Existing demo records preserved.")
	}
	return nil
}
