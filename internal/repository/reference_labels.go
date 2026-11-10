package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
)

// ReferenceLabels is a read projection for a single rendered page, independent
// of entity repositories and of autocomplete search/cache entries.
type ReferenceLabels struct{ DB *sql.DB }

func (r ReferenceLabels) ForIDs(ctx context.Context, name string, values []string) (map[string]string, error) {
	out := map[string]string{}
	p, ok := lookupProjectionFor(name)
	if !ok {
		return nil, fmt.Errorf("unknown reference resource")
	}
	if ResourcePredicate(ctx, RecordResource(name), true) != "TRUE" {
		return out, nil
	}
	if len(values) > 100 {
		return nil, fmt.Errorf("reference labels require a bounded page")
	}
	seen := map[int64]bool{}
	var ids []int64
	for _, value := range values {
		if id, err := strconv.ParseInt(value, 10, 64); err == nil && id > 0 && !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.DB.QueryContext(ctx, "SELECT id::text,"+p.label+" FROM "+p.table+" WHERE id=ANY($1::bigint[])", ids)
	if err != nil {
		return nil, err
	}
	// Closing after reading is best effort; iteration errors are returned by Rows.Err.
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, label string
		if err := rows.Scan(&id, &label); err != nil {
			return nil, err
		}
		out[id] = label
	}
	return out, rows.Err()
}
