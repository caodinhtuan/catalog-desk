package orders

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
)

var ErrInvoiceTotal = errors.New("invoice totals are inconsistent or exceed supported amounts")

// Invoice reads all document data from one PostgreSQL snapshot, without business caches.
func (r Repository) Invoice(ctx context.Context, id int64) (model.OrderInvoice, error) {
	var invoice model.OrderInvoice
	predicate := repository.PermissionPredicate(ctx, "sales.orders:read")
	if predicate == "FALSE" {
		return invoice, model.ErrForbidden
	}
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return invoice, err
	}
	defer func() { _ = tx.Rollback() }()
	o := &invoice.Order
	err = repository.RecordQueryRow(
		ctx, tx, `SELECT o.id,o.customer_id,o.warehouse_id,o.status,o.total_vnd, c.full_name,w.name,o.recipient_name,
						o.phone,o.address_line,o.city,o.created_at,o.updated_at
					FROM orders o
						JOIN customers c ON c.id=o.customer_id
						JOIN warehouses w ON w.id=o.warehouse_id
					WHERE o.id=$1 AND `+predicate, id,
	).Scan(
		&o.ID, &o.CustomerID, &o.WarehouseID, &o.Status,
		&o.Total, &o.Customer, &o.Warehouse, &o.Recipient, &o.Phone, &o.Address, &o.City, &o.Created, &o.Updated,
	)
	if err != nil {
		return invoice, err
	}
	err = repository.RecordQueryRow(
		ctx, tx,
		`SELECT name,contact_email FROM workspace_settings WHERE id=1`,
	).Scan(&invoice.Seller.Name, &invoice.Seller.ContactEmail)
	if err != nil {
		return invoice, err
	}
	rows, err := repository.RecordQuery(
		ctx,
		tx,
		`SELECT order_id,product_id,sku_snapshot,name_snapshot,unit_price_vnd,quantity,created_at
				FROM order_items
				WHERE order_id=$1 AND `+predicate+` ORDER BY product_id`,
		id,
	)
	if err != nil {
		return invoice, err
	}
	invoice.Lines, err = repository.Collect(
		rows, func(row repository.Scanner) (model.InvoiceLine, error) {
			var line model.InvoiceLine
			err := row.Scan(
				&line.OrderID,
				&line.ProductID,
				&line.SKU,
				&line.Name,
				&line.UnitPrice,
				&line.Quantity,
				&line.Created,
			)
			return line, err
		},
	)
	if err != nil {
		return invoice, err
	}
	if err = validateInvoice(&invoice); err != nil {
		return invoice, err
	}
	if err = tx.Commit(); err != nil {
		return invoice, err
	}
	invoice.Previewed = time.Now().UTC().Format(time.RFC3339)
	return invoice, nil
}

func validateInvoice(invoice *model.OrderInvoice) error {
	var sum int64
	for i := range invoice.Lines {
		line := &invoice.Lines[i]
		if line.Quantity <= 0 || line.UnitPrice < 0 || line.UnitPrice > math.MaxInt64/line.Quantity {
			return ErrInvoiceTotal
		}
		line.Number, line.Total = i+1, line.Quantity*line.UnitPrice
		if sum > math.MaxInt64-line.Total {
			return ErrInvoiceTotal
		}
		sum += line.Total
	}
	if sum != invoice.Order.Total {
		return ErrInvoiceTotal
	}
	return nil
}
