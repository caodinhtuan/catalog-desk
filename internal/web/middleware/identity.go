package middleware

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"catalog-desk/internal/authorization"
	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/web/shared"
)

func (a *Controller) Identify(next http.Handler) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			// Resolve session and attach the authenticated user to context.
			if c, err := r.Cookie("catalog_session"); err == nil &&
				!strings.HasPrefix(r.URL.Path, "/static/") &&
				r.URL.Path != "/healthz" {

				if a.Sessions == nil {
					a.Fail(w, r, errors.New("session resolver is not configured"))
					return
				}

				u, err := a.Sessions.Session(r.Context(), c.Value)

				switch {
				case err == nil:
					r = r.WithContext(
						context.WithValue(r.Context(), shared.UserKey{}, u),
					)

				case errors.Is(err, sql.ErrNoRows):
					a.ClearSession(w, r)

				case errors.Is(err, authorization.ErrBusy):
					shared.RenderError(w, r, http.StatusServiceUnavailable)
					return

				default:
					a.Fail(w, r, err)
					return
				}
			}

			// Load workspace settings for authenticated users.
			if shared.CurrentUser(r) != nil {
				settings, err := (repository.WorkspaceRepository{
					DB:    a.DB,
					Cache: a.Cache,
				}).Get(r.Context())

				if err != nil {
					a.Fail(w, r, err)
					return
				}

				r = r.WithContext(
					context.WithValue(r.Context(), shared.WorkspaceKey{}, settings),
				)
			}

			next.ServeHTTP(w, r)
		},
	)
}
func (a *Controller) Require(permission string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := shared.CurrentUser(r)
		if u == nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if permission != "" && !u.HasPermission(permission) {
			a.Render(
				w,
				r,
				shared.Page{
					Title:    "Access restricted",
					Kind:     "forbidden",
					Subtitle: "Your role does not allow access to this page.",
				},
				403,
			)
			return
		}
		r = r.WithContext(model.WithAuthorization(r.Context(), u, permission, shared.RequestIDFromContext(r.Context())))
		next(w, r)
	}
}
