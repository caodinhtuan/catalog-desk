package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"catalog-desk/internal/cache"
)

// CatalogOptions supplies autocomplete read projections from an explicit whitelist.
type CatalogOptions struct {
	DB    *sql.DB
	Cache *cache.Cache
}

func (r CatalogOptions) List(ctx context.Context, name string) ([]Option, error) {
	return r.list(ctx, name, false)
}

// ActiveProducts supplies order-entry choices after checking lookup permissions.
func (r CatalogOptions) ActiveProducts(ctx context.Context) ([]Option, error) {
	return r.list(ctx, "products", true)
}

func (r CatalogOptions) list(ctx context.Context, name string, activeOnly bool) ([]Option, error) {
	queries := map[string]string{
		"categories": `SELECT id::text,name,'' FROM categories ORDER BY id`,
		"brands":     `SELECT id::text,name,'' FROM brands ORDER BY id`,
		"tags":       `SELECT id::text,name,'' FROM tags ORDER BY id`,
		"products":   `SELECT id::text,sku || ' · ' || name,status FROM products ORDER BY id`,
		"customers":  `SELECT id::text,full_name || ' (' || email || ')','' FROM customers ORDER BY id`,
		"warehouses": `SELECT id::text,code || ' · ' || name,'' FROM warehouses ORDER BY id`,
		"customer_addresses": `SELECT id::text,recipient_name || ' · ' || address_line || ', ' || city,'',customer_id::text
								FROM customer_addresses ORDER BY id DESC`,
	}
	query, ok := queries[name]
	if !ok {
		return nil, fmt.Errorf("unknown option resource %q", name)
	}
	predicate := ResourcePredicate(ctx, RecordResource(name), true)
	if predicate != "TRUE" {
		return []Option{}, nil
	}
	variant := "all"
	if activeOnly {
		variant = "active"
		predicate += " AND products.status='active'"
	}
	query = strings.Replace(query, " ORDER BY id", " WHERE "+predicate+" ORDER BY id", 1)
	entry := "options:" + name + ":" + variant
	if name == "customer_addresses" {
		entry = "options:customer_addresses:v2:all"
	}
	return cache.Read(
		ctx, r.Cache, entry, func(ctx context.Context) ([]Option, error) {
			rows, err := RecordQuery(ctx, r.DB, query)
			if err != nil {
				return nil, err
			}
			return Collect(
				rows, func(row Scanner) (Option, error) {
					var v Option
					var err error
					if name == "customer_addresses" {
						err = row.Scan(&v.Value, &v.Label, &v.Status, &v.ParentValue)
					} else {
						err = row.Scan(&v.Value, &v.Label, &v.Status)
					}
					return v, err
				},
			)
		},
	)
}
