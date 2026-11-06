package repository

// columns is a code-owned projection, never HTTP input. Keep the existing
// literal, case-insensitive substring contract for nonempty searches. The empty
// branch binds $1 as text but performs no per-row concat/lower/strpos work.
func catalogSearch(query, columns string) string {
	if query == "" {
		return "$1::text=''"
	}
	return "strpos(lower(concat_ws(' '," + columns + ")),lower($1))>0"
}
