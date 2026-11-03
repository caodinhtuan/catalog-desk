package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// CatalogOptions supplies autocomplete read projections from an explicit whitelist.
type CatalogOptions struct{ DB *sql.DB }

func (r CatalogOptions) List(ctx context.Context, name string) ([]Option, error) {
	return r.list(ctx, name, false)
}

// ActiveProducts supplies order-entry choices while retaining the actor's record scope.
func (r CatalogOptions) ActiveProducts(ctx context.Context) ([]Option, error) {
	return r.list(ctx, "products", true)
}

func (r CatalogOptions) list(ctx context.Context, name string, activeOnly bool) ([]Option, error) {
	queries := map[string]string{
		"categories":         "SELECT id::text,name,'' FROM categories ORDER BY id",
		"brands":             "SELECT id::text,name,'' FROM brands ORDER BY id",
		"tags":               "SELECT id::text,name,'' FROM tags ORDER BY id",
		"products":           "SELECT id::text,sku || ' · ' || name,status FROM products ORDER BY id",
		"customers":          "SELECT id::text,full_name || ' (' || email || ')','' FROM customers ORDER BY id",
		"warehouses":         "SELECT id::text,code || ' · ' || name,'' FROM warehouses ORDER BY id",
		"customer_addresses": "SELECT id::text,recipient_name || ' · ' || address_line || ', ' || city,'' FROM customer_addresses ORDER BY id",
	}
	query, ok := queries[name]
	if !ok {
		return nil, fmt.Errorf("unknown option resource %q", name)
	}
	predicate := ResourcePredicate(ctx, RecordResource(name), true)
	if activeOnly {
		predicate += " AND products.status='active'"
	}
	query = strings.Replace(query, " ORDER BY id", " WHERE "+predicate+" ORDER BY id", 1)
	rows, err := RecordQuery(ctx, r.DB, query)
	if err != nil {
		return nil, err
	}
	return Collect(
		rows, func(row Scanner) (Option, error) {
			var v Option
			err := row.Scan(&v.Value, &v.Label, &v.Status)
			return v, err
		},
	)
}
