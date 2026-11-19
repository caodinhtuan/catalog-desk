package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"catalog-desk/internal/model"
)

type LookupRequest struct {
	Query, Cursor string
	Limit         int
	IDs           []int64
	CustomerID    int64
	ActiveOnly    bool
}
type LookupItem struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Status   string `json:"status,omitempty"`
	ParentID string `json:"parent_id,omitempty"`
}
type LookupPage struct {
	Items      []LookupItem `json:"items"`
	HasMore    bool         `json:"has_more"`
	NextCursor string       `json:"next_cursor,omitempty"`
}
type LookupRepository struct{ DB *sql.DB }

type lookupProjection struct{ table, label, status, parent string }

func lookupProjectionFor(name string) (lookupProjection, bool) {
	projections := map[string]lookupProjection{
		"categories": {"categories", "name", "''", "''"},
		"brands":     {"brands", "name", "''", "''"},
		"tags":       {"tags", "name", "''", "''"},
		"products":   {"products", "sku || ' · ' || name", "status", "''"},
		"customers":  {"customers", "full_name || ' (' || email || ')'", "''", "''"},
		"warehouses": {"warehouses", "code || ' · ' || name", "''", "''"},
		"customer_addresses": {
			"customer_addresses",
			"recipient_name || ' · ' || address_line || ', ' || city",
			"''",
			"customer_id::text",
		},
	}
	p, ok := projections[name]
	return p, ok
}

type lookupCursor struct {
	ID    int64
	Scope string
}

func lookupScope(name string, r LookupRequest) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d\x00%t", name, r.Query, r.CustomerID, r.ActiveOnly)))
	return fmt.Sprintf("%x", sum[:16])
}

const lookupSearchSQL = `
	WITH choices (id, label, status, parent) AS (
		SELECT id, name, '', '' FROM categories WHERE $1 = 'categories'
		UNION ALL SELECT id, name, '', '' FROM brands WHERE $1 = 'brands'
		UNION ALL SELECT id, name, '', '' FROM tags WHERE $1 = 'tags'
		UNION ALL SELECT id, sku || ' · ' || name, status, '' FROM products
			WHERE $1 = 'products' AND (NOT $5::boolean OR status = 'active')
		UNION ALL SELECT id, full_name || ' (' || email || ')', '', '' FROM customers WHERE $1 = 'customers'
		UNION ALL SELECT id, code || ' · ' || name, '', '' FROM warehouses WHERE $1 = 'warehouses'
		UNION ALL SELECT id, recipient_name || ' · ' || address_line || ', ' || city, '', customer_id::text
			FROM customer_addresses WHERE $1 = 'customer_addresses' AND customer_id = $4
	)
	SELECT id::text, label, status, parent FROM choices
	WHERE id > $2 AND ($3 = '' OR strpos(lower(label), lower($3)) > 0)
		AND (COALESCE(cardinality($6::bigint[]), 0) = 0 OR id = ANY($6))
	ORDER BY choices.id LIMIT $7`

// Search uses only code-owned SQL identifiers; all input values are parameters.
func (r LookupRepository) Search(ctx context.Context, name string, request LookupRequest) (LookupPage, error) {
	out := LookupPage{Items: []LookupItem{}}
	_, ok := lookupProjectionFor(name)
	if !ok {
		return out, fmt.Errorf("unknown lookup resource")
	}
	if ResourcePredicate(ctx, RecordResource(name), true) != "TRUE" {
		return out, model.ErrForbidden
	}
	if err := ValidateLookup(name, request); err != nil {
		return out, err
	}
	if request.Limit == 0 {
		request.Limit = 20
	}
	var after int64
	scope := lookupScope(name, request)
	if request.Cursor != "" {
		data, _ := base64.RawURLEncoding.DecodeString(request.Cursor)
		var cursor lookupCursor
		_ = json.Unmarshal(data, &cursor)
		after = cursor.ID
	}
	limit := request.Limit
	if len(request.IDs) > 0 {
		limit = 50
	}
	rows, err := r.DB.QueryContext(ctx, lookupSearchSQL,
		name, after, request.Query, request.CustomerID, request.ActiveOnly, request.IDs, limit+1,
	)
	if err != nil {
		return out, err
	}
	items, err := Collect(
		rows, func(row Scanner) (LookupItem, error) {
			var item LookupItem
			err := row.Scan(&item.ID, &item.Label, &item.Status, &item.ParentID)
			return item, err
		},
	)
	if err != nil {
		return out, err
	}
	if items == nil {
		items = []LookupItem{}
	}
	out.Items = items
	if len(items) > limit {
		out.Items = items[:limit]
		out.HasMore = true
		id, _ := strconv.ParseInt(out.Items[len(out.Items)-1].ID, 10, 64)
		data, _ := json.Marshal(lookupCursor{ID: id, Scope: scope})
		out.NextCursor = base64.RawURLEncoding.EncodeToString(data)
	}
	return out, nil
}

// Initial renders a bounded first page plus independently hydrated selections.
func (r LookupRepository) Initial(
	ctx context.Context,
	name string,
	ids []string,
	customer int64,
	active bool,
) ([]Option, error) {
	if name == "customer_addresses" && customer < 1 {
		return []Option{}, nil
	}
	req := LookupRequest{CustomerID: customer, ActiveOnly: active}
	first, err := r.Search(ctx, name, req)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []Option

	out = appendLookupOptions(out, seen, first.Items)
	if len(ids) > 50 {
		return nil, fmt.Errorf("at most 50 selected IDs")
	}
	for _, raw := range ids {
		if id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && id > 0 {
			req.IDs = append(req.IDs, id)
		}
	}
	if len(req.IDs) > 0 {
		selected, err := r.Search(ctx, name, req)
		if err != nil {
			return nil, err
		}
		out = appendLookupOptions(out, seen, selected.Items)
	}
	return out, nil
}

func ValidateLookup(name string, request LookupRequest) error {
	if utf8.RuneCountInString(request.Query) > 200 || len(request.IDs) > 50 || request.Limit < 0 || request.Limit > 50 {
		return fmt.Errorf("invalid lookup limits")
	}
	if request.Limit == 0 {
		request.Limit = 20
	}
	if name == "customer_addresses" && request.CustomerID < 1 {
		return fmt.Errorf("customer required")
	}
	if name != "customer_addresses" && request.CustomerID != 0 {
		return fmt.Errorf("unexpected customer filter")
	}
	if request.ActiveOnly && name != "products" {
		return fmt.Errorf("unexpected status filter")
	}
	for _, id := range request.IDs {
		if id < 1 {
			return fmt.Errorf("invalid lookup ID")
		}
	}
	if len(request.IDs) > 0 && (request.Cursor != "" || request.Query != "") {
		return fmt.Errorf("hydrate is independent of search")
	}
	return validateLookupCursor(name, request)
}

func appendLookupOptions(out []Option, seen map[string]bool, items []LookupItem) []Option {
	for _, i := range items {
		if !seen[i.ID] {
			seen[i.ID] = true
			out = append(out, Option{Value: i.ID, Label: i.Label, Status: i.Status, ParentValue: i.ParentID})
		}
	}
	return out
}

func validateLookupCursor(name string, request LookupRequest) error {
	scope := lookupScope(name, request)
	if request.Cursor != "" {
		data, err := base64.RawURLEncoding.DecodeString(request.Cursor)
		var cursor lookupCursor
		if err != nil || len(data) > 256 || json.Unmarshal(
			data,
			&cursor,
		) != nil || cursor.ID < 1 || cursor.Scope != scope {
			return fmt.Errorf("invalid lookup cursor")
		}
	}
	return nil
}
