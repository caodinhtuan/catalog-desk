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
	if err != nil {
		return false, -1, 0, err
	}
	// Readiness needs an exact emptiness check, not an exact count on every batch.
	// EXISTS also sees events locked by other workers, so SKIP LOCKED cannot
	// incorrectly make this process ready while another batch is still pending.
	var pending bool
	if err = r.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM cache_invalidation_outbox)").Scan(&pending); err != nil {
		return false, -1, 0, err
	}
	if pending {
		return false, -1, 0, nil
	}
	return true, 0, 0, nil
}

// Observe does no Redis access and never acknowledges/deletes events.
func (r CacheInvalidationRepository) Observe(ctx context.Context) (int64, int64, error) {
	var pending, oldest int64
	err := r.DB.QueryRowContext(ctx, `SELECT count(*),COALESCE(EXTRACT(EPOCH FROM clock_timestamp()-min(created_at))::bigint,0) FROM cache_invalidation_outbox`).Scan(&pending, &oldest)
	return pending, oldest, err
}

func (r CacheInvalidationRepository) drainBatch(ctx context.Context) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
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
			_ = rows.Close()
			return err
		}

		ids = append(ids, id)
		resources[resource] = true
	}
	err = rows.Err()
	closeErr := rows.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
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
