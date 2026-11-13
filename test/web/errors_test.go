package web_test

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"catalog-desk/internal/web/shared"
)

func TestErrorPagesKeepStatusAndAvoidDatabase(t *testing.T) {
	assertLocalizedErrorStatuses(t)
	assertHeadErrorHasNoBody(t)
	assertClosedDatabaseErrors(t)
}

func assertLocalizedErrorStatuses(t *testing.T) {
	t.Helper()
	for _, status := range []int{404, 405, 500, 502, 503, 504} {
		r := httptest.NewRequest("GET", "/unavailable?q=one", nil)
		r.AddCookie(&http.Cookie{Name: "catalog_locale", Value: "vi"})
		r.AddCookie(&http.Cookie{Name: "catalog_theme", Value: "dark"})
		w := httptest.NewRecorder()
		shared.RenderError(w, r, status)
		if w.Code != status || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("status/content type: %d %v", w.Code, w.Header())
		}
		for _, part := range []string{`lang="vi"`, `data-theme="dark"`, `id="error-title"`, `data-error-status`} {
			if !strings.Contains(w.Body.String(), part) {
				t.Fatalf("%d missing %s", status, part)
			}
		}
		if status == 503 && w.Header().Get("Retry-After") == "" {
			t.Fatal("503 needs retry guidance")
		}
	}
}

func assertHeadErrorHasNoBody(t *testing.T) {
	t.Helper()
	w := httptest.NewRecorder()
	shared.RenderError(w, httptest.NewRequest("HEAD", "/missing", nil), 404)
	if w.Code != 404 || w.Body.Len() != 0 {
		t.Fatal("HEAD error returned a body")
	}
}

func assertClosedDatabaseErrors(t *testing.T) {
	t.Helper()
	// A closed pool proves the health page can render without a working database.
	db, err := sql.Open("pgx", "postgresql://unused/unused")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	h := newHandler(db)
	failedRequest := httptest.NewRequest("GET", "/profile", nil)
	failedRequest.AddCookie(&http.Cookie{Name: "catalog_session", Value: strings.Repeat("a", 64)})
	failure := httptest.NewRecorder()
	h.ServeHTTP(failure, failedRequest)
	if failure.Code != 500 || strings.Contains(failure.Body.String(), "database is closed") {
		t.Fatal("500 leaked internal error")
	}

	for _, test := range []struct {
		method, path string
		status       int
	}{{"GET", "/missing", 404}, {"DELETE", "/login", 405}, {"GET", "/healthz", 503}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(test.method, test.path, nil))
		if w.Code != test.status || !strings.Contains(w.Body.String(), `id="error-title"`) {
			t.Fatalf("%s %s: %d %s", test.method, test.path, w.Code, w.Body.String())
		}
		if test.status == 405 && !strings.Contains(w.Header().Get("Allow"), "GET") {
			t.Fatal("lost ServeMux Allow header")
		}
	}
}
