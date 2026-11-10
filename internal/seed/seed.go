// Package seed bootstraps production identity or creates explicit local demo fixtures.
package seed

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"catalog-desk/internal/security"
)

//go:embed catalog.sql
var catalogSQL string

// Run creates a varied catalog and 84 orders in one transaction. Existing demo
// values are preserved; missing demo associations are filled on subsequent runs.
func Run(ctx context.Context, db *sql.DB) error {
	if err := validateDemoEnvironment(); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	if err = runTx(ctx, tx, false); err != nil {
		return err
	}
	return tx.Commit()
}

func runTx(ctx context.Context, tx *sql.Tx, explicitReset bool) error {
	// Reset intentionally recreates the complete fixture dataset in every environment.
	// Ordinary demo seeding retains its environment and bootstrap checks.
	if !explicitReset {
		if err := validateDemoEnvironment(); err != nil {
			return err
		}
	}
	password := os.Getenv("DEMO_PASSWORD")
	if !utf8.ValidString(password) || utf8.RuneCountInString(password) < 12 || len(password) > 1024 ||
		strings.TrimSpace(password) == "" {
		return fmt.Errorf("DEMO_PASSWORD must contain at least 12 characters and at most 1024 bytes")
	}
	if err := lockSeedIdentity(ctx, tx); err != nil {
		return err
	}
	var production bool
	if err := tx.QueryRowContext(
		ctx,
		"SELECT EXISTS(SELECT 1 FROM authorization_audit WHERE action='seed.bootstrap')",
	).Scan(&production); err != nil {
		return err
	}
	if production {
		return fmt.Errorf("demo seed is disabled on a bootstrapped database")
	}
	var users bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM users)").Scan(&users); err != nil {
		return err
	}
	if !users {
		if err := initializeRBAC(ctx, tx); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, catalogSQL); err != nil {
		return fmt.Errorf("seed catalog: %w", err)
	}
	if err := seedDemoUsers(ctx, tx, password); err != nil {
		return err
	}
	return seedDemoOrders(ctx, tx)
}

// Demo writes require a recognized development environment. APP_ENV is scoped to
// the seed command; it does not change web runtime configuration.
func validateDemoEnvironment() error {
	switch os.Getenv("APP_ENV") {
	case "", "local", "development", "test":
		return nil
	default:
		return fmt.Errorf("demo seed is allowed only in local, development or test environments")
	}
}

func seedDemoUsers(ctx context.Context, tx *sql.Tx, password string) error {
	for _, u := range []struct{ name, email, role, title string }{
		{"Alex Morgan", "admin@catalogdesk.demo", "admin", "Workspace administrator"},
		{"Jamie Nguyen", "manager@catalogdesk.demo", "manager", "Operations manager"},
		{"Taylor Tran", "viewer@catalogdesk.demo", "auditor", "Operations auditor"},
		{"Casey Le", "catalog@catalogdesk.demo", "catalog_editor", "Catalog editor"},
		{"Morgan Pham", "sales@catalogdesk.demo", "sales_operator", "Sales operator"},
		{"Sam Vo", "inventory@catalogdesk.demo", "inventory_operator", "Inventory operator"},
		{"New Member", "member@catalogdesk.demo", "viewer", "Pending business role assignment"},
	} {
		var exists bool
		if err := tx.QueryRowContext(
			ctx,
			"SELECT EXISTS(SELECT 1 FROM users WHERE lower(email)=$1)",
			u.email,
		).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		// On older local installations, new templates are not installed over live grants.
		var roleExists bool
		if err := tx.QueryRowContext(
			ctx,
			"SELECT EXISTS(SELECT 1 FROM roles WHERE code=$1)",
			u.role,
		).Scan(&roleExists); err != nil {
			return err
		}
		if !roleExists {
			continue
		}
		hash, err := security.HashPassword(password)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(
			ctx,
			`INSERT INTO users(full_name,email,password_hash,role,job_title)
					VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`,
			u.name,
			u.email,
			hash,
			u.role,
			u.title,
		); err != nil {
			return err
		}
	}

	return nil
}

func seedDemoOrders(ctx context.Context, tx *sql.Tx) error {
	for n := 1; n <= 84; n++ {
		if err := seedDemoOrder(ctx, tx, n); err != nil {
			return err
		}
	}
	return nil
}

func seedDemoOrder(ctx context.Context, tx *sql.Tx, n int) error {
	var err error
	key := fmt.Sprintf("demo-order-%03d", n)
	var exists bool
	if err = tx.QueryRowContext(
		ctx,
		"SELECT EXISTS(SELECT 1 FROM demo_seed_orders WHERE seed_key=$1)",
		key,
	).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	var id, warehouse int64
	err = tx.QueryRowContext(
		ctx,
		`INSERT INTO orders(customer_id,warehouse_id,status,total_vnd,recipient_name,phone,address_line,city,created_at)

					SELECT c.id,w.id,'draft',0,a.recipient_name,a.phone,a.address_line,a.city,
						to_char((now()-make_interval(days=>$3)) AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.MS"Z"')
					FROM customers c
					    JOIN customer_addresses a ON a.customer_id=c.id
					    CROSS JOIN warehouses w
					WHERE c.email=$1 AND w.code=$2
					ORDER BY a.id LIMIT 1 RETURNING id,warehouse_id`,
		fmt.Sprintf("customer.%04d@example.test", n),
		fmt.Sprintf("DEMO-%03d", 1+(n-1)%24),
		n%30,
	).Scan(&id, &warehouse)
	if err != nil {
		return fmt.Errorf("seed %s: %w", key, err)
	}
	if err = seedDemoOrderItems(ctx, tx, n, id, warehouse); err != nil {
		return err
	}
	status := []string{"draft", "confirmed", "cancelled"}[n%3]
	if _, err = tx.ExecContext(
		ctx,
		`UPDATE orders
					SET status=$2,
					    total_vnd=(SELECT sum(unit_price_vnd::numeric*quantity)
					               FROM order_items
					               WHERE order_id=$1)
					WHERE id=$1`,
		id,
		status,
	); err != nil {
		return err
	}
	if _, err = tx.ExecContext(
		ctx,
		`INSERT INTO demo_seed_orders(seed_key,order_id) VALUES($1,$2)`,
		key,
		id,
	); err != nil {
		return err
	}
	return nil
}

func seedDemoOrderItems(ctx context.Context, tx *sql.Tx, n int, id, warehouse int64) error {
	var err error
	for line := range 3 {
		var product, quantity int64
		quantity = int64(1 + (n+line)%5)
		err = tx.QueryRowContext(
			ctx,
			`INSERT INTO order_items(order_id,product_id,sku_snapshot,name_snapshot,unit_price_vnd,quantity)
						SELECT $1,id,sku,name,price_vnd,$3 FROM products WHERE sku=$2 RETURNING product_id`,
			id,
			fmt.Sprintf("DEMO-%04d", 1+((n-1)*3+line)%180),
			quantity,
		).Scan(&product)
		if err != nil {
			return err
		}
		if err = seedDemoMovements(ctx, tx, n, id, warehouse, product, quantity); err != nil {
			return err
		}
	}
	return nil
}

func seedDemoMovements(ctx context.Context, tx *sql.Tx, n int, id, warehouse, product, quantity int64) error {
	var err error
	// Confirmed and canceled fixtures both retain their full movement history.
	if n%3 != 0 {
		if _, err = tx.ExecContext(
			ctx,
			`UPDATE inventory_balances
							SET quantity=quantity-$3
							WHERE warehouse_id=$1 AND product_id=$2`,
			warehouse,
			product,
			quantity,
		); err != nil {
			return err
		}
		if _, err = tx.ExecContext(
			ctx,
			`INSERT INTO inventory_movements(warehouse_id,product_id,order_id,kind,delta)
							VALUES($1,$2,$3,'order_confirm',$4)`,
			warehouse,
			product,
			id,
			-quantity,
		); err != nil {
			return err
		}
		if n%3 == 2 {
			if _, err = tx.ExecContext(
				ctx,
				`UPDATE inventory_balances
								SET quantity=quantity+$3
								WHERE warehouse_id=$1 AND product_id=$2`,
				warehouse,
				product,
				quantity,
			); err != nil {
				return err
			}
			if _, err = tx.ExecContext(
				ctx,
				`INSERT INTO inventory_movements(warehouse_id,product_id,order_id,kind,delta)
								VALUES($1,$2,$3,'order_cancel',$4)`,
				warehouse,
				product,
				id,
				quantity,
			); err != nil {
				return err
			}
		}
	}
	return nil
}
