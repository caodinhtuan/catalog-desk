package shared

import (
	"net/http"

	"catalog-desk/internal/model"
)

type UserKey struct{}
type WorkspaceKey struct{}

func CurrentUser(r *http.Request) *model.User {
	u, _ := r.Context().Value(UserKey{}).(*model.User)
	return u
}
