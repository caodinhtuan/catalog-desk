package inventory

import (
	"context"
	"strconv"

	"catalog-desk/internal/model"
)

func (r Transaction) LockAdjustment(ctx context.Context, warehouse int64, key string) error {
	_, err := r.Tx.ExecContext(
		ctx,
		"SELECT pg_advisory_xact_lock(hashtextextended($1,0))",
		key+":"+strconv.FormatInt(warehouse, 10),
	)
	return err
}
func (r Transaction) Adjustment(ctx context.Context, warehouse int64, key string) (model.InventoryMovement, error) {
	var v model.InventoryMovement
	err := r.Tx.QueryRowContext(
		ctx,
		`SELECT id,warehouse_id,product_id,order_id,kind,delta,idempotency_key,created_at 
				FROM inventory_movements 
				WHERE warehouse_id=$1 AND idempotency_key=$2`,
		warehouse,
		key,
	).Scan(&v.ID, &v.WarehouseID, &v.ProductID, &v.OrderID, &v.Kind, &v.Delta, &v.IdempotencyKey, &v.CreatedAt)
	return v, err
}
func (r Transaction) AddMovement(ctx context.Context, v model.InventoryMovement) error {
	_, err := r.Tx.ExecContext(
		ctx,
		`INSERT INTO inventory_movements(warehouse_id,product_id,order_id,kind,delta,idempotency_key)
				VALUES($1,$2,$3,$4,$5,$6)`,
		v.WarehouseID,
		v.ProductID,
		v.OrderID,
		v.Kind,
		v.Delta,
		v.IdempotencyKey,
	)
	return err
}
