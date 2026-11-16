package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"catalog-desk/internal/config"
	"catalog-desk/internal/server"
)

func TestMetricsBasicAuth(t *testing.T) {
	for _, test := range []struct {
		name, configuredUser, configuredPassword, user, password string
		sendAuth                                                 bool
		status                                                   int
	}{
		{
			"missing header",
			"prometheus",
			"test-secret",
			"",
			"",
			false,
			401,
		},
		{
			"wrong password",
			"prometheus",
			"test-secret",
			"prometheus",
			"wrong",
			true,
			401,
		},
		{
			"wrong username",
			"prometheus",
			"test-secret",
			"other",
			"test-secret",
			true,
			401,
		},
		{
			"valid credentials",
			"prometheus",
			"test-secret",
			"prometheus",
			"test-secret",
			true,
			200,
		},
		{
			"unconfigured",
			"",
			"",
			"",
			"",
			true,
			503,
		},
	} {
		t.Run(test.name, func(t *testing.T) { assertMetricsAuthCase(t, test) })
	}
}

func assertMetricsAuthCase(t *testing.T, test struct {
	name, configuredUser, configuredPassword, user, password string
	sendAuth                                                 bool
	status                                                   int
}) {
	t.Helper()
	cfg := config.DefaultHTTP()
	cfg.MetricsUsername, cfg.MetricsPassword = test.configuredUser, test.configuredPassword
	h := server.NewHandler(cfg, server.Dependencies{})
	r := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	if test.sendAuth {
		r.SetBasicAuth(test.user, test.password)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != test.status {
		t.Fatalf("got status %d, want %d: %s", w.Code, test.status, w.Body.String())
	}
	assertMetricsAuthHeaders(t, w, test.status)
	assertMetricsAuthDoesNotProtectLogin(t, h)
}

func assertMetricsAuthHeaders(t *testing.T, w *httptest.ResponseRecorder, status int) {
	t.Helper()
	if status == http.StatusUnauthorized &&
		w.Header().Get("WWW-Authenticate") != `Basic realm="metrics", charset="UTF-8"` {
		t.Fatal("missing Basic Auth challenge")
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("metrics credentials/response must not be cached")
	}
}

func assertMetricsAuthDoesNotProtectLogin(t *testing.T, h http.Handler) {
	t.Helper()
	page := httptest.NewRecorder()
	h.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/login", nil))
	if page.Code != http.StatusOK || page.Header().Get("WWW-Authenticate") != "" {
		t.Fatal("metrics auth affected login")
	}
}
