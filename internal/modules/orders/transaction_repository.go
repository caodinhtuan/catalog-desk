package orders

import (
	"context"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
)

type orderTx struct{ repository.Transaction }

func (r orderTx) CreateDeliveryAddress(ctx context.Context, a model.CustomerAddress) (int64, error) {
	var id int64
	err := r.Tx.QueryRowContext(
		ctx,
		`INSERT INTO customer_addresses(customer_id,recipient_name,phone,address_line,city) VALUES($1,$2,$3,$4,$5) RETURNING id`,
		a.CustomerID,
		a.RecipientName,
		a.Phone,
		a.AddressLine,
		a.City,
	).Scan(&id)
	return id, err
}

func (r orderTx) OrderForUpdate(ctx context.Context, id int64) (model.Order, error) {
	var o model.Order
	err := repository.RecordQueryRow(
		ctx,
		r.Tx,
		`SELECT id,customer_id,warehouse_id,status,total_vnd,recipient_name,phone,address_line,city,created_at,updated_at 
				FROM orders 
				WHERE id=$1 AND `+
			repository.ResourcePredicate(ctx, salesOrdersResource, false)+
			" FOR UPDATE",
		id,
	).Scan(
		&o.ID,
		&o.CustomerID,
		&o.WarehouseID,
		&o.Status,
		&o.Total,
		&o.Recipient,
		&o.Phone,
		&o.Address,
		&o.City,
		&o.Created,
		&o.Updated,
	)
	return o, err
}
func (r orderTx) CreateOrder(ctx context.Context, d model.Draft) (int64, error) {
	var id int64
	err := repository.RecordQueryRow(
		ctx,
		r.Tx,
		`INSERT INTO orders(customer_id,warehouse_id,status,total_vnd,recipient_name,phone,address_line,city) 
				SELECT $1,$2,'draft',0,recipient_name,phone,address_line,city 
				FROM customer_addresses 
				WHERE id=$3 AND customer_id=$1 AND `+
			repository.ResourcePredicate(ctx, "catalog.customer_addresses", true)+
			` RETURNING id`,
		d.CustomerID,
		d.WarehouseID,
		d.AddressID,
	).Scan(&id)
	return id, err
}
func (r orderTx) OrderTotalText(ctx context.Context, id int64) (string, error) {
	var sum string
	err := repository.RecordQueryRow(
		ctx,
		r.Tx,
		`SELECT COALESCE(sum(unit_price_vnd::numeric*quantity),0)::text 
				FROM order_items
				WHERE order_id=$1`,
		id,
	).Scan(&sum)
	return sum, err
}
func (r orderTx) SetOrderTotal(ctx context.Context, id, total int64) error {
	_, err := r.Tx.ExecContext(
		ctx,
		`UPDATE orders 
					SET total_vnd=$2,updated_at=to_char(now() AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.MS"Z"') WHERE id=$1`,
		id,
		total,
	)
	return err
}
func (r orderTx) SetOrderStatus(ctx context.Context, id int64, status string) error {
	_, err := r.Tx.ExecContext(
		ctx,
		`UPDATE orders SET status=$2,updated_at=to_char(now() AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.MS"Z"') WHERE id=$1`,
		id,
		status,
	)
	return err
}
