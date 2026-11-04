package database_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"catalog-desk/internal/config"
	"catalog-desk/internal/database"
	"catalog-desk/test/testutil"
)

func TestPostgresPingFailureKeepsOriginalError(t *testing.T) {
	cfg := config.DefaultDatabase()
	cfg.URL = "postgresql://unused:unused@127.0.0.1:1/unused?sslmode=disable"
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	db, err := database.NewPostgres(ctx, cfg)
	if db != nil || err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("lost ping error: db=%v err=%v", db, err)
	}
}
func TestPostgresConfiguredPool(t *testing.T) {
	// Require the explicitly configured test DB; never connect to DATABASE_URL.
	isolated := testutil.Database(t)
	if err := isolated.Ping(); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultDatabase()
	cfg.URL = os.Getenv("TEST_DATABASE_URL")
	cfg.MaxOpenConns = 3
	cfg.MaxIdleConns = 1
	db, err := database.NewPostgres(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func(db *sql.DB) {
		err := db.Close()
		if err != nil {
		}
	}(db)
	if db.Stats().MaxOpenConnections != 3 {
		t.Fatal("pool config not applied")
	}
}
