// Package server composes HTTP dependencies and owns the server lifecycle.
package server

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"

	"catalog-desk/internal/authorization"
	"catalog-desk/internal/cache"
	"catalog-desk/internal/modules/catalog"
	"catalog-desk/internal/modules/inventory"
	"catalog-desk/internal/modules/orders"
	"catalog-desk/internal/web/workspace"

	"catalog-desk/internal/config"
	"catalog-desk/internal/modules/identity"
	"catalog-desk/internal/web/middleware"
	"catalog-desk/internal/web/shared"
)

type Dependencies struct {
	OutboxObserver *cache.OutboxObserver
	Cache          *cache.Cache
	RateLimiter    *middleware.RateLimiter
	Authorization  *authorization.Resolver
	DB             *sql.DB
	Logger         *slog.Logger
	ErrorLogger    *slog.Logger
	AccessLogger   *slog.Logger
}

// NewHandler creates routes without opening listeners or installing signal handlers.
func NewHandler(cfg config.HTTPConfig, deps Dependencies) http.Handler {
	log := deps.Logger
	if log == nil {
		log = slog.Default()
	}
	errorLog := deps.ErrorLogger
	if errorLog == nil {
		errorLog = log
	}
	accessLog := deps.AccessLogger
	if accessLog == nil {
		accessLog = log
	}
	base := &shared.Base{DB: deps.DB, Cache: deps.Cache, Logger: log, ErrorLogger: errorLog}
	identityController := &identity.Controller{Base: base}
	auth := middleware.Controller{
		Base:           base,
		RequestTimeout: cfg.RequestTimeout,
		Sessions:       identity.Identity{DB: deps.DB},
	}
	if deps.Authorization != nil {
		auth.Sessions = deps.Authorization
	}
	mux := http.NewServeMux()
	registerAssets(mux)
	registerHealth(mux, deps.DB, cfg.HealthTimeout)

	// Metrics uses dedicated Basic Auth credentials, without a role permission gate.
	metrics := middleware.NewMetrics("catalog_desk")
	if deps.OutboxObserver != nil {
		metrics.Register(cache.BusinessMetrics(deps.Cache, deps.OutboxObserver))
	} else if deps.Cache != nil {
		metrics.Register(deps.Cache)
	}
	mux.Handle("GET /metrics", middleware.BasicAuth(cfg.MetricsUsername, cfg.MetricsPassword, metrics.Handler()))

	routes := shared.NewRoutes(mux, auth.Require)
	if deps.Authorization != nil {
		routes.Protected(
			"GET /authorization/cache", "identity.rbac:manage", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				_ = json.NewEncoder(w).Encode(deps.Authorization.Stats())
			},
		)
	}
	base.RegisterLookups(routes)
	identityController.RegisterRoutes(routes)
	(&catalog.Controller{Base: base}).RegisterRoutes(routes)
	(&orders.Controller{Base: base}).RegisterRoutes(routes)
	(&inventory.Controller{Base: base}).RegisterRoutes(routes)
	(&workspace.Controller{Base: base}).RegisterRoutes(routes)
	var handler = auth.Identify(shared.RouteErrors(mux))
	if deps.RateLimiter != nil {
		handler = deps.RateLimiter.Wrap(handler)
	}
	// ! metrics.Wrap đứng ngoài cùng để đo toàn bộ pipeline (kể cả rate limit và auth).
	return metrics.Wrap(mux, middleware.ObserveWithErrorLogger(accessLog, errorLog, auth.Protect(handler)))
}
