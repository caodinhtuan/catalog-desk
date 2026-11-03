package orders

import (
	"context"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
)

func (r orderTx) DeleteOrderItem(ctx context.Context, order, product int64) error {
	_, err := r.Tx.ExecContext(ctx, "DELETE FROM order_items WHERE order_id=$1 AND product_id=$2", order, product)
	return err
}
func (r orderTx) SetOrderItem(ctx context.Context, v model.OrderItem) error {
	_, err := r.Tx.ExecContext(
		ctx,
		`INSERT INTO order_items(order_id,product_id,sku_snapshot,name_snapshot,unit_price_vnd,quantity) 
				VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(order_id,product_id) 
				DO UPDATE SET quantity=EXCLUDED.quantity`,
		v.OrderID,
		v.ProductID,
		v.SKU,
		v.Name,
		v.UnitPrice,
		v.Quantity,
	)
	return err
}

// OrderItems preserves product order for consistent balance lock ordering.
func (r orderTx) OrderItems(ctx context.Context, id int64) ([]model.OrderItem, error) {
	rows, err := r.Tx.QueryContext(
		ctx,
		`SELECT order_id,product_id,sku_snapshot,name_snapshot,unit_price_vnd,quantity,created_at 
				FROM order_items
				WHERE order_id=$1
				ORDER BY product_id`,
		id,
	)
	if err != nil {
		return nil, err
	}
	return repository.Collect(
		rows, func(row repository.Scanner) (model.OrderItem, error) {
			var v model.OrderItem
			err := row.Scan(&v.OrderID, &v.ProductID, &v.SKU, &v.Name, &v.UnitPrice, &v.Quantity, &v.Created)
			return v, err
		},
	)
}

// UpdateOrderItemQuantity changes an existing line only, preserving frozen snapshots.
func (r orderTx) UpdateOrderItemQuantity(ctx context.Context, order, product, quantity int64) error {
	result, err := r.Tx.ExecContext(
		ctx,
		"UPDATE order_items SET quantity=$3 WHERE order_id=$1 AND product_id=$2",
		order,
		product,
		quantity,
	)
	return repository.Affected(result, err)
}
