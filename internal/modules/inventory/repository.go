package inventory

import (
	"context"
	"database/sql"

	"catalog-desk/internal/repository"
)

type Repository struct{ DB *sql.DB }

func (r Repository) List(
	ctx context.Context,
	warehouse, product int64,
	page, pageSize int,
	order ...repository.Sort,
) ([]repository.Row, error) {
	page = max(1, min(page, 1000000))
	pageSize = repository.PageSize(pageSize)
	rows, err := repository.RecordQuery(
		ctx,
		r.DB,
		`SELECT b.product_id::text,w.code,p.sku,p.name,b.quantity::text 
				FROM inventory_balances b 
				JOIN products p ON p.id=b.product_id 
				JOIN warehouses w ON w.id=b.warehouse_id 
				WHERE ($1::bigint=0 OR b.warehouse_id=$1) AND ($2::bigint=0 OR b.product_id=$2) AND `+
			repository.PermissionPredicate(ctx, repository.RecordPermission(ctx, "inventory.stock"))+
			" ORDER BY "+repository.OrderBy(
			order,
			SortColumns(),
			"w.code,p.sku,b.warehouse_id,b.product_id",
			"b.warehouse_id ASC,b.product_id ASC",
		)+" LIMIT $3 OFFSET $4",
		warehouse,
		product,
		pageSize+1,
		(page-1)*pageSize,
	)
	if err != nil {
		return nil, err
	}
	return repository.ScanRows(rows, 5)
}

func SortColumns() map[string]string {
	return map[string]string{
		"warehouse": "lower(w.code)",
		"sku":       "lower(p.sku)",
		"product":   "lower(p.name)",
		"quantity":  "b.quantity",
	}
}

func (r Repository) Count(ctx context.Context, warehouse, product int64) (int, error) {
	var count int
	err := repository.RecordQueryRow(ctx, r.DB,
		`SELECT count(*) FROM inventory_balances WHERE ($1::bigint=0 OR warehouse_id=$1) AND ($2::bigint=0 OR product_id=$2) AND `+
			repository.PermissionPredicate(ctx, repository.RecordPermission(ctx, "inventory.stock")), warehouse, product).Scan(&count)
	return count, err
}
