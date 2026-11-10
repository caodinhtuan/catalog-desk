package repository

import (
	"context"
	"database/sql"
)

// Dashboard is a cross-table read model, separate from persistent entities.
type Dashboard struct {
	Products, Customers, DraftOrders, Units, Low int64
	Recent, LowStock                             []Row
}
type DashboardRepository struct{ DB *sql.DB }

func (r DashboardRepository) Get(ctx context.Context) (Dashboard, error) {
	var d Dashboard
	for _, q := range []struct {
		sql string
		out *int64
	}{
		{"SELECT count(*) FROM products WHERE " + PermissionPredicate(ctx, "catalog.products:read"), &d.Products},
		{"SELECT count(*) FROM customers WHERE " + PermissionPredicate(ctx, "catalog.customers:read"), &d.Customers},
		{
			"SELECT count(*) FROM orders WHERE status='draft' AND " + PermissionPredicate(ctx, "sales.orders:read"),
			&d.DraftOrders,
		},
		{
			"SELECT COALESCE(sum(quantity),0) FROM inventory_balances WHERE " +
				PermissionPredicate(ctx, inventoryReadPermission),
			&d.Units,
		},
		{
			`SELECT count(*) 
				FROM inventory_balances 
                WHERE quantity<=(SELECT low_stock_threshold FROM workspace_settings WHERE id=1) AND ` +
				PermissionPredicate(ctx, inventoryReadPermission),
			&d.Low,
		},
	} {
		if err := RecordQueryRow(ctx, r.DB, q.sql).Scan(q.out); err != nil {
			return d, err
		}
	}
	rows, err := RecordQuery(
		ctx,
		r.DB,
		`SELECT o.id::text,c.full_name,o.status,o.total_vnd::text 
				FROM orders o 
					JOIN customers c ON c.id=o.customer_id
				WHERE `+
			PermissionPredicate(ctx, "sales.orders:read")+
			` ORDER BY o.id DESC LIMIT 6`,
	)
	if err != nil {
		return d, err
	}
	d.Recent, err = ScanRows(rows, 4)
	if err != nil {
		return d, err
	}
	rows, err = RecordQuery(
		ctx,
		r.DB,
		`SELECT p.id::text,p.name,p.sku,w.code,b.quantity::text 
				FROM inventory_balances b 
					JOIN products p ON p.id=b.product_id 
					JOIN warehouses w ON w.id=b.warehouse_id 
				WHERE `+
			PermissionPredicate(ctx, inventoryReadPermission)+
			` ORDER BY b.quantity,p.id LIMIT 5`,
	)
	if err != nil {
		return d, err
	}
	d.LowStock, err = ScanRows(rows, 5)
	return d, err
}

const inventoryReadPermission = "inventory.stock:read"
