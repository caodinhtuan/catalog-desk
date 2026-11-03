package server

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"catalog-desk/internal/web/shared"
)

func registerHealth(mux *http.ServeMux, db *sql.DB, timeout time.Duration) {
	mux.HandleFunc(
		"GET /healthz", func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()
			if db == nil {
				shared.RenderError(w, r, http.StatusServiceUnavailable)
				return
			}
			if err := db.PingContext(ctx); err != nil {
				shared.RenderError(w, r, http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			if r.Method != http.MethodHead {
				_, _ = w.Write([]byte("ok\n"))
			}
		},
	)
}
