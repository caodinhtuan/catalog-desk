package repository

import (
	"context"
	"database/sql"

	"catalog-desk/internal/cache"
	"catalog-desk/internal/model"
)

type WorkspaceRepository struct {
	DB    *sql.DB
	Cache *cache.Cache
}

func (r WorkspaceRepository) Get(ctx context.Context) (model.WorkspaceSettings, error) {
	return cache.Read(ctx, r.Cache, "workspace:settings", r.load)
}
func (r WorkspaceRepository) load(ctx context.Context) (model.WorkspaceSettings, error) {
	var v model.WorkspaceSettings
	err := r.DB.QueryRowContext(
		ctx,
		"SELECT id,name,contact_email,low_stock_threshold,updated_at FROM workspace_settings WHERE id=1",
	).Scan(&v.ID, &v.Name, &v.ContactEmail, &v.LowStock, &v.UpdatedAt)
	return v, err
}
func (r WorkspaceRepository) Save(ctx context.Context, v model.WorkspaceSettings) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	ctx, err = RefreshBusinessAuthorization(ctx, tx, "workspace.settings:update")
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(
		ctx,
		`UPDATE workspace_settings 
			SET name=$1,
			    contact_email=$2,
			    low_stock_threshold=$3,
			    updated_at=now() 
			WHERE id=1`,
		v.Name,
		v.ContactEmail,
		v.LowStock,
	)
	if err = Affected(result, err); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	r.Cache.AfterCommit(ctx, "workspace_settings")
	return nil
}
