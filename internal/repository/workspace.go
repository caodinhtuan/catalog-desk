package repository

import (
	"context"
	"database/sql"

	"catalog-desk/internal/model"
)

type WorkspaceRepository struct{ DB *sql.DB }

func (r WorkspaceRepository) Get(ctx context.Context) (model.WorkspaceSettings, error) {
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
	defer func(tx *sql.Tx) {
		err := tx.Rollback()
		if err != nil {
		}
	}(tx)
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
	return tx.Commit()
}
