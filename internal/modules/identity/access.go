package identity

import (
	"context"
	"database/sql"
)

// adminTransaction checks the actor's current grant under the same lock and
// transaction as every administrative mutation.
func adminTransaction(ctx context.Context, db *sql.DB, actor int64, change func(*sql.Tx) error) error {
	return identityTransaction(
		ctx, db, func(tx *sql.Tx) error {
			if err := authorizeIdentityChange(ctx, tx, actor); err != nil {
				return err
			}
			return change(tx)
		},
	)
}

// protectedAccessRecord is the common deletion contract for roles and permissions.
// Repositories keep their own SQL and the caller supplies domain-specific errors.
type protectedAccessRecord interface {
	SystemForUpdate(context.Context, string) (bool, error)
	InUse(context.Context, string) (bool, error)
	Delete(context.Context, string) error
}

func deleteAccessRecord(ctx context.Context, repo protectedAccessRecord, code string, protected, inUse error) error {
	system, err := repo.SystemForUpdate(ctx, code)
	if err != nil {
		return err
	}
	if system {
		return protected
	}
	used, err := repo.InUse(ctx, code)
	if err != nil {
		return err
	}
	if used {
		return inUse
	}
	return repo.Delete(ctx, code)
}
