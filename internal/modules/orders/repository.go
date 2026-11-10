package orders

import (
	"context"
	"database/sql"
	"fmt"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
)

type Repository struct{ DB *sql.DB }

func (r Repository) List(ctx context.Context, page, pageSize int, filters ...Filters) ([]repository.Row, error) {
	pageSize = repository.PageSize(pageSize)
	page = max(1, min(page, 1000000))
	var order []repository.Sort
	if len(filters) > 0 {
		order = []repository.Sort{filters[0].Sort}
	}
	predicate, args := listPredicate(ctx, filters, []any{pageSize + 1, (page - 1) * pageSize})
	rows, err := repository.RecordQuery(
		ctx,
		r.DB,
		`SELECT o.id::text,c.full_name,w.code,o.status,o.total_vnd::text,o.created_at 
				FROM orders o 
				JOIN customers c ON c.id=o.customer_id 
				JOIN warehouses w ON w.id=o.warehouse_id
				WHERE `+
			predicate+
			" ORDER BY "+repository.OrderBy(order, SortColumns(), "o.id DESC", "o.id ASC")+
			" LIMIT $1 OFFSET $2",
		args...,
	)
	if err != nil {
		return nil, err
	}
	return repository.ScanRows(rows, 6)
}
func (r Repository) Get(ctx context.Context, id int64) (model.OrderDetail, error) {
	var o model.OrderDetail
	err := repository.RecordQueryRow(
		ctx,
		r.DB,
		`SELECT o.id,o.customer_id,o.warehouse_id,o.status,o.total_vnd,c.full_name,w.name,o.recipient_name,o.phone,
       			o.address_line,o.city,o.created_at,o.updated_at 
			FROM orders o 
			    JOIN customers c ON c.id=o.customer_id 
			    JOIN warehouses w ON w.id=o.warehouse_id 
			WHERE o.id=$1 AND `+
			repository.PermissionPredicate(ctx, repository.RecordPermission(ctx, salesOrdersResource)),
		id,
	).Scan(
		&o.ID,
		&o.CustomerID,
		&o.WarehouseID,
		&o.Status,
		&o.Total,
		&o.Customer,
		&o.Warehouse,
		&o.Recipient,
		&o.Phone,
		&o.Address,
		&o.City,
		&o.Created,
		&o.Updated,
	)
	return o, err
}
func (r Repository) Items(ctx context.Context, id int64) ([]model.OrderLine, error) {
	rows, err := repository.RecordQuery(
		ctx,
		r.DB,
		`SELECT i.product_id,i.sku_snapshot,i.name_snapshot,i.unit_price_vnd,i.quantity,p.status,i.order_id,i.created_at 
				FROM order_items i 
				JOIN products p ON p.id=i.product_id 
				WHERE i.order_id=$1 AND `+
			repository.PermissionPredicate(ctx, repository.RecordPermission(ctx, salesOrdersResource))+
			` ORDER BY i.product_id`,
		id,
	)
	if err != nil {
		return nil, err
	}
	return repository.Collect(
		rows, func(row repository.Scanner) (model.OrderLine, error) {
			var l model.OrderLine
			err := row.Scan(&l.ProductID, &l.SKU, &l.Name, &l.UnitPrice, &l.Quantity, &l.Status, &l.OrderID, &l.Created)
			return l, err
		},
	)
}

func SortColumns() map[string]string {
	return map[string]string{
		"id":        "o.id",
		"customer":  "lower(c.full_name)",
		"warehouse": "lower(w.code)",
		"status":    "o.status",
		"total":     "o.total_vnd",
		"created":   "o.created_at",
	}
}

// List and Count share the same permission and filter predicates.
func listPredicate(ctx context.Context, filters []Filters, args []any) (string, []any) {
	predicate := repository.PermissionPredicate(ctx, repository.RecordPermission(ctx, salesOrdersResource))
	add := func(clause string, value any) {
		args = append(args, value)
		predicate += fmt.Sprintf(" AND "+clause, len(args))
	}
	if len(filters) > 0 {
		f := filters[0]
		if f.Status != "" {
			add("o.status=$%d", f.Status)
		}
		if f.CustomerID > 0 {
			add("o.customer_id=$%d", f.CustomerID)
		}
		if !f.CreatedFrom.IsZero() {
			add("o.created_at >= $%d", f.CreatedFrom.UTC().Format("2006-01-02T15:04:05.000Z"))
		}
		if !f.CreatedBefore.IsZero() {
			add("o.created_at < $%d", f.CreatedBefore.UTC().Format("2006-01-02T15:04:05.000Z"))
		}
	}
	return predicate, args
}

func (r Repository) Count(ctx context.Context, filters ...Filters) (int, error) {
	predicate, args := listPredicate(ctx, filters, nil)
	var count int
	err := repository.RecordQueryRow(ctx, r.DB, "SELECT count(*) FROM orders o WHERE "+predicate, args...).Scan(&count)
	return count, err
}

const salesOrdersResource = "sales.orders"
