package inventory

import (
	"context"
	"database/sql"

	"catalog-desk/internal/model"
)

// Transaction uses a caller-owned SQL transaction; it never begins or commits one.
type Transaction struct{ Tx *sql.Tx }

func (r Transaction) EnsureBalance(ctx context.Context, warehouse, product int64) error {
	_, err := r.Tx.ExecContext(
		ctx,
		`INSERT INTO inventory_balances(warehouse_id,product_id,quantity) 
				VALUES($1,$2,0) ON CONFLICT DO NOTHING`,
		warehouse,
		product,
	)
	return err
}
func (r Transaction) BalanceForUpdate(ctx context.Context, warehouse, product int64) (model.InventoryBalance, error) {
	var v model.InventoryBalance
	err := r.Tx.QueryRowContext(
		ctx,
		`SELECT warehouse_id,product_id,quantity,updated_at 
				FROM inventory_balances 
				WHERE warehouse_id=$1 AND product_id=$2 
				FOR UPDATE`,
		warehouse,
		product,
	).Scan(&v.WarehouseID, &v.ProductID, &v.Quantity, &v.UpdatedAt)
	return v, err
}
func (r Transaction) ChangeBalance(ctx context.Context, warehouse, product, delta int64) error {
	_, err := r.Tx.ExecContext(
		ctx,
		`UPDATE inventory_balances 
				SET quantity=quantity+$3,updated_at=to_char(now() AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.MS"Z"')
				WHERE warehouse_id=$1 AND product_id=$2`,
		warehouse,
		product,
		delta,
	)
	return err
}
