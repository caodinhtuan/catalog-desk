package identity

import (
	"context"
	"database/sql"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
)

// Identity handles sign-in/session lifecycle. Accounts and RBAC own their mutations.
type Identity struct{ DB *sql.DB }
type Accounts struct{ DB *sql.DB }
type RBAC struct{ DB *sql.DB }

// identityTransaction keeps every authorization check and mutation on one transaction.
func identityTransaction(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
func authorizeIdentityChange(ctx context.Context, tx *sql.Tx, actor int64) error {
	allowed, err := (repository.AccessRepository{DB: tx}).LockActor(ctx, actor)
	if err != nil {
		return err
	}
	if !allowed {
		return model.ErrForbidden
	}
	return nil
}
