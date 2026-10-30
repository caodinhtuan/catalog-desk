package shared

import (
	"catalog-desk/internal/model"
	"database/sql"
	"errors"
	"net/http"
)

// ScopedFailure maps authorization denial and missing business records to HTTP responses.
func ScopedFailure(w http.ResponseWriter, r *http.Request, err error) bool {
	if errors.Is(err, model.ErrForbidden) {
		RenderError(w, r, http.StatusForbidden)
		return true
	}
	if errors.Is(err, sql.ErrNoRows) {
		RenderError(w, r, http.StatusNotFound)
		return true
	}
	return false
}
