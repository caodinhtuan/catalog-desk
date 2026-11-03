package shared

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"catalog-desk/internal/model"
)

func AccessAction(base, code string) string {
	if code == "" {
		return base
	}
	return base + "/" + code
}
func AccessCode(r *http.Request) (string, bool) {
	code := r.PathValue("code")
	if code != "" {
		return code, false
	}
	return strings.TrimSpace(r.PostForm.Get("slug")), true
}

// CompleteAccessMutation handles common success/not-found/authorization responses.
// Domain conflicts are left to the controller for field-specific feedback.
func (a *Base) CompleteAccessMutation(
	w http.ResponseWriter,
	r *http.Request,
	err error,
	destination, notice string,
) bool {
	if err == nil {
		Redirect(w, r, destination, notice)
		return true
	}
	if errors.Is(err, sql.ErrNoRows) {
		RenderError(w, r, http.StatusNotFound)
		return true
	}
	if errors.Is(err, model.ErrForbidden) {
		a.Render(w, r, Page{Title: "Access restricted", Kind: "forbidden"}, http.StatusForbidden)
		return true
	}
	if UserError(err) == "Unable to save changes. Please try again." {
		a.logError(r, "access mutation failed", err)
	}
	return false
}
func KnownAccessError(err error, known ...error) string {
	for _, candidate := range known {
		if errors.Is(err, candidate) {
			return candidate.Error()
		}
	}
	return UserError(err)
}

// ReadFailed centralizes the 404/500 behavior of entity lookups.
func (a *Base) ReadFailed(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, sql.ErrNoRows) {
		RenderError(w, r, http.StatusNotFound)
	} else {
		a.Fail(w, r, err)
	}
	return true
}
