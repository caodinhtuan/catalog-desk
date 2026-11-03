package inventory

import (
	"context"
	"database/sql"

	"catalog-desk/internal/repository"
)

type Repository struct{ DB *sql.DB }

func (r Repository) List(ctx context.Context, warehouse, product int64) ([]repository.Row, error) {
	rows, err := repository.RecordQuery(
		ctx,
		r.DB,
		`SELECT b.product_id::text,w.code,p.sku,p.name,b.quantity::text 
				FROM inventory_balances b 
				JOIN products p ON p.id=b.product_id 
				JOIN warehouses w ON w.id=b.warehouse_id 
				WHERE ($1::bigint=0 OR b.warehouse_id=$1) AND ($2::bigint=0 OR b.product_id=$2) AND `+
			repository.PermissionPredicate(
				ctx,
				repository.RecordPermission(ctx, "inventory.stock"),
			)+
			` ORDER BY w.code,p.sku LIMIT 200`,
		warehouse,
		product,
	)
	if err != nil {
		return nil, err
	}
	return repository.ScanRows(rows, 5)
}
