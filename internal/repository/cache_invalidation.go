package repository

import (
	"context"
	"database/sql"
	"fmt"

	"catalog-desk/internal/cache"
)

type CacheInvalidationRepository struct {
	DB    *sql.DB
	Cache *cache.Cache
}

func commitAndInvalidate(ctx context.Context, tx *sql.Tx, c *cache.Cache, resource string) error {
	if err := tx.Commit(); err != nil {
		return err
	}
	c.AfterCommit(ctx, resource)
	if resource == "customers" {
		c.AfterCommit(ctx, "customer_addresses")
	}
	return nil
}

// Drain processes a bounded batch; it acknowledges events only after Redis DEL succeeds.
func (r CacheInvalidationRepository) Drain(ctx context.Context) (bool, int64, int64, error) {
	if r.Cache == nil {
		return false, -1, 0, fmt.Errorf("cache invalidation requires enabled cache")
	}
	err := r.Cache.Ping(ctx)
	if err == nil {
		err = r.drainBatch(ctx)
	}
	var pending, oldest int64
	observationErr := r.DB.QueryRowContext(
		ctx,
		`SELECT count(*),COALESCE(EXTRACT(EPOCH FROM clock_timestamp()-min(created_at))::bigint,0) 
				FROM cache_invalidation_outbox`,
	).Scan(&pending, &oldest)
	if observationErr != nil {
		return false, -1, 0, observationErr
	}
	return pending == 0, pending, oldest, err
}

func (r CacheInvalidationRepository) drainBatch(ctx context.Context) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func(tx *sql.Tx) {
		err := tx.Rollback()
		if err != nil {
		}
	}(tx)
	rows, err := tx.QueryContext(
		ctx,
		`SELECT id,resource 
				FROM cache_invalidation_outbox 
				ORDER BY id LIMIT 100 
				FOR UPDATE SKIP LOCKED`,
	)
	if err != nil {
		return err
	}
	var ids []int64
	resources := map[string]bool{}
	for rows.Next() {
		var id int64
		var resource string
		if err = rows.Scan(&id, &resource); err != nil {
			err := rows.Close()
			if err != nil {
				return err
			}
			return err
		}
		ids = append(ids, id)
		resources[resource] = true
	}
	err = rows.Err()
	err = rows.Close()
	if err != nil {
		return err
	}
	if err != nil {
		return err
	}
	for resource := range resources {
		if err = r.Cache.Invalidate(ctx, resource); err != nil {
			return err
		}
	}
	if len(ids) > 0 {
		if _, err = tx.ExecContext(
			ctx,
			`DELETE FROM cache_invalidation_outbox 
       				WHERE id=ANY($1)`, ids,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}
