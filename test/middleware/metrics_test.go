package middleware_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"catalog-desk/internal/web/middleware"
)

func TestMetricsKeepRouteLabelsAcrossRequestCopies(t *testing.T) {
	m := middleware.NewMetrics("catalog_desk")
	mux := http.NewServeMux()
	mux.HandleFunc(
		"GET /products/{id}", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, "body")
		},
	)
	h := m.Wrap(mux, middleware.Observe(slog.New(slog.NewTextHandler(io.Discard, nil)), mux))
	for _, path := range []string{"/products/123?secret=hidden", "/products/456", "/missing/123", "/missing/456"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := rec.Body.String()
	for _, want := range []string{
		`catalog_desk_http_requests_total{method="GET",path="GET /products/{id}",status="201"} 2`,
		`catalog_desk_http_requests_total{method="GET",path="unmatched",status="404"} 2`,
		`catalog_desk_http_response_size_bytes_sum{method="GET",path="GET /products/{id}"} 8`,
		`catalog_desk_http_request_duration_seconds_count{method="GET",path="GET /products/{id}"} 2`,
		`catalog_desk_http_requests_in_flight 0`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing metric %s in:\n%s", want, body)
		}
	}
	for _, raw := range []string{"123", "456", "hidden", "secret"} {
		if strings.Contains(body, raw) {
			// Only labels are checked; numeric observations may contain these digits.
			for line := range strings.SplitSeq(body, "\n") {
				if start, end := strings.IndexByte(line, '{'), strings.IndexByte(
					line,
					'}',
				); start >= 0 && end > start && strings.Contains(line[start:end], raw) {
					t.Errorf("raw request data in labels: %s", line)
				}
			}
		}
	}
}

func TestMetricsIncludeEarlyRejectionsAndRecoveredPanics(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusInternalServerError} {
		m := middleware.NewMetrics("catalog_desk")
		mux := http.NewServeMux()
		mux.HandleFunc("GET /products/{id}", func(http.ResponseWriter, *http.Request) {})
		early := http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if status == http.StatusInternalServerError {
					panic("private")
				}
				w.WriteHeader(status)
			},
		)
		h := m.Wrap(mux, middleware.Observe(slog.New(slog.NewTextHandler(io.Discard, nil)), early))
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/products/123", nil))
		rec := httptest.NewRecorder()
		m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		want := `status="429"} 1`
		if status == http.StatusInternalServerError {
			want = `status="500"} 1`
		}
		if !strings.Contains(rec.Body.String(), `path="GET /products/{id}"`) || !strings.Contains(
			rec.Body.String(),
			want,
		) {
			t.Fatalf("missing route/status for early response: %s", rec.Body.String())
		}
	}
}
