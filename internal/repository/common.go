// Package repository owns database queries and typed row mappings.
package repository

import (
	"database/sql"
)

// Scanner lets module repositories reuse typed row collection for Rows and Row.
type Scanner interface{ Scan(...any) error }

// TimestampSQL preserves the existing textual UTC timestamp format across repositories.
const TimestampSQL = `to_char(now() AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.MS"Z"')`

// Collect closes the cursor and propagates row/scan errors.
func Collect[T any](rows *sql.Rows, scan func(Scanner) (T, error)) ([]T, error) {
	defer func(rows *sql.Rows) {
		err := rows.Close()
		if err != nil {
		}
	}(rows)
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Affected treats a missing mutation target as sql.ErrNoRows.
func Affected(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
func PageSize(size int) int {
	switch size {
	case 10, 20, 50, 100:
		return size
	default:
		return 10
	}
}

// Row and Option are read projections, not table entities.
type Row struct {
	ID    string
	Cells []string
}
type Option struct {
	Value, Label, Status string
	ParentValue          string `json:",omitempty"`
}

// ScanRows builds the shared table projection without feature-specific SQL.
func ScanRows(rows *sql.Rows, count int) ([]Row, error) {
	defer func(rows *sql.Rows) {
		err := rows.Close()
		if err != nil {
		}
	}(rows)
	var out []Row
	for rows.Next() {
		v := make([]string, count)
		dest := make([]any, count)
		for i := range v {
			dest[i] = &v[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		out = append(out, Row{ID: v[0], Cells: v[1:]})
	}
	return out, rows.Err()
}
