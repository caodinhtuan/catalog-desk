package repository

import (
	"context"
	"database/sql"

	"catalog-desk/internal/cache"
	"catalog-desk/internal/model"
)

// WarehouseRepository owns persistence for warehouses.
type WarehouseRepository struct {
	DB    *sql.DB
	Cache *cache.Cache
}

func scanWarehouse(row Scanner) (model.Warehouse, error) {
	var v model.Warehouse
	err := row.Scan(&v.ID, &v.Code, &v.Name, &v.Status, &v.CreatedAt, &v.UpdatedAt)
	return v, err
}
func (r WarehouseRepository) Get(ctx context.Context, id int64) (model.Warehouse, error) {
	return scanWarehouse(
		RecordQueryRow(
			ctx,
			r.DB,
			"SELECT id,code,name,status,created_at,updated_at FROM warehouses WHERE id=$1 AND "+
				ResourcePredicate(ctx, catalogWarehousesResource, false),
			id,
		),
	)
}
func (r WarehouseRepository) List(ctx context.Context, q string, page, size int, order ...Sort) (
	[]model.Warehouse,
	error,
) {
	size = PageSize(size)
	page = max(1, min(page, 1000000))
	rows, err := RecordQuery(
		ctx,
		r.DB,
		`SELECT id,code,name,status,created_at,updated_at 
				FROM warehouses 
				WHERE `+catalogSearch(q, `code::text,name::text,status::text`)+` AND `+
			ResourcePredicate(ctx, catalogWarehousesResource, false)+
			" ORDER BY "+OrderBy(order, CatalogSortColumns("warehouses"), "id DESC", "id ASC")+
			" LIMIT $2 OFFSET $3",
		q,
		size+1,
		(page-1)*size,
	)
	if err != nil {
		return nil, err
	}
	return Collect(rows, scanWarehouse)
}
func (r WarehouseRepository) Count(ctx context.Context, q string) (int, error) {
	var n int
	err := RecordQueryRow(
		ctx,
		r.DB,
		`SELECT count(*) 
		FROM warehouses 
		WHERE `+catalogSearch(q, `code::text,name::text,status::text`)+` AND `+
			ResourcePredicate(ctx, catalogWarehousesResource, false),
		q,
	).Scan(&n)
	return n, err
}
func (r WarehouseRepository) Save(ctx context.Context, v model.Warehouse) (int64, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	permission := "catalog.warehouses:create"
	if v.ID > 0 {
		permission = "catalog.warehouses:update"
	}
	ctx, err = RefreshBusinessAuthorization(ctx, tx, permission)
	if err != nil {
		return 0, err
	}

	var id int64
	if v.ID == 0 {
		err = RecordQueryRow(
			ctx,
			tx,
			"INSERT INTO warehouses (code,name,status) VALUES ($1,$2,$3) RETURNING id",
			v.Code,
			v.Name,
			v.Status,
		).Scan(&id)
	} else {
		err = RecordQueryRow(
			ctx,
			tx,
			"UPDATE warehouses SET code=$1,name=$2,status=$3,updated_at="+TimestampSQL+" WHERE id=$4 AND "+
				ResourcePredicate(ctx, catalogWarehousesResource, false)+
				" RETURNING id",
			v.Code,
			v.Name,
			v.Status,
			v.ID,
		).Scan(&id)
	}
	if err != nil {
		return 0, err
	}

	return id, commitAndInvalidate(ctx, tx, r.Cache, "warehouses")
}

func (r WarehouseRepository) Delete(ctx context.Context, id int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	ctx, err = RefreshBusinessAuthorization(ctx, tx, "catalog.warehouses:delete")
	if err != nil {
		return err
	}
	result, err := RecordExec(
		ctx,
		tx,
		"DELETE FROM warehouses WHERE id=$1 AND "+ResourcePredicate(ctx, catalogWarehousesResource, false),
		id,
	)
	if err = Affected(result, err); err != nil {
		return err
	}
	return commitAndInvalidate(ctx, tx, r.Cache, "warehouses")
}

func (r Transaction) WarehouseForShare(ctx context.Context, id int64) (model.Warehouse, error) {
	return scanWarehouse(
		RecordQueryRow(
			ctx,
			r.Tx,
			"SELECT id,code,name,status,created_at,updated_at FROM warehouses WHERE id=$1 AND "+
				ResourcePredicate(ctx, catalogWarehousesResource, true)+
				" FOR SHARE",
			id,
		),
	)
}
