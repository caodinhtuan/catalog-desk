package cache_test

import (
	"catalog-desk/internal/cache"
	"catalog-desk/internal/config"
	"catalog-desk/internal/model"
	"catalog-desk/internal/server"
	"catalog-desk/internal/web/shared"
	"catalog-desk/internal/web/workspace"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSettingsUsesRequestWorkspaceAndMetricsRemainProtected(t *testing.T) {
	// No DB dependency: a second workspace load after middleware would panic here.
	settings := &workspace.Controller{Base: &shared.Base{}}
	r := httptest.NewRequest("GET", "/settings", nil)
	r = r.WithContext(context.WithValue(r.Context(), shared.WorkspaceKey{}, model.WorkspaceSettings{Name: "From middleware"}))
	r = r.WithContext(context.WithValue(r.Context(), shared.UserKey{}, &model.User{ID: 1, Name: "Test user", Active: true}))
	w := httptest.NewRecorder()
	settings.Settings(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "From middleware") {
		t.Fatalf("settings: %d", w.Code)
	}
	c, _, _, _ := setup(t, nil)
	cfg := config.DefaultHTTP()
	cfg.MetricsUsername = "metrics"
	cfg.MetricsPassword = "test-secret"
	h := server.NewHandler(cfg, server.Dependencies{Cache: c})
	r = httptest.NewRequest("GET", "/metrics", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("metrics public: %d", w.Code)
	}
	r = httptest.NewRequest("GET", "/metrics", nil)
	r.SetBasicAuth("metrics", "test-secret")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "catalog_desk_db_cache_outbox_pending") {
		t.Fatalf("metrics missing: %d", w.Code)
	}
	w = httptest.NewRecorder()
	(&shared.Base{}).Fail(w, httptest.NewRequest("GET", "/settings", nil), cache.ErrBusy)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("capacity mapped to %d", w.Code)
	}
}
