package middleware_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"catalog-desk/internal/web/middleware"
	"catalog-desk/internal/web/shared"
)

func TestRequestLogStatusIDAndFlush(t *testing.T) {
	var output bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&output, nil))
	var id string
	h := middleware.Observe(
		log, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				id = shared.RequestIDFromContext(r.Context())
				w.WriteHeader(202)
				if err := http.NewResponseController(w).Flush(); err != nil {
					t.Fatal(err)
				}
				if _, err := w.(io.ReaderFrom).ReadFrom(struct{ io.Reader }{strings.NewReader("body")}); err != nil {
					t.Fatal(err)
				}
			},
		),
	)
	request := httptest.NewRequest("GET", "/sample?password=do-not-log-secret", nil)
	request.Header.Set("Authorization", "Bearer secret-token")
	request.Header.Set("X-Request-ID", "client-untrusted")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, request)
	var record map[string]any
	if err := json.Unmarshal(output.Bytes(), &record); err != nil {
		t.Fatal(err)
	}
	if record["status"] != float64(202) || record["bytes"] != float64(4) || record["path"] != "/sample" ||
		record["request_id"] != id || id == "client-untrusted" || id == "" ||
		rec.Header().Get("X-Request-ID") != id || !rec.Flushed {
		t.Fatalf("bad request record: %s", output.String())
	}
	if strings.Contains(output.String(), "secret") {
		t.Fatal("request log leaked credentials")
	}
}
func TestRecoveryDoesNotLeakPanicPayload(t *testing.T) {
	var output bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&output, nil))
	h := middleware.Observe(
		log,
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("private-password") }),
	)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/panic", nil))
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "private-password") || strings.Contains(
		output.String(),
		"private-password",
	) || !strings.Contains(output.String(), `"status":500`) {
		t.Fatal("panic recovery/status failed")
	}
}
func TestAbortAndCommittedResponseAreNotRewritten(t *testing.T) {
	for _, test := range []struct {
		name    string
		handler http.HandlerFunc
		status  int
	}{
		{"abort", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, 200},
		{
			"committed", func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(201)
				_, _ = w.Write([]byte("partial"))
				panic("private")
			}, 201,
		},
	} {
		t.Run(
			test.name, func(t *testing.T) {
				var output bytes.Buffer
				h := middleware.Observe(slog.New(slog.NewTextHandler(&output, nil)), test.handler)
				rec := httptest.NewRecorder()
				func() {
					defer func() {
						if recover() != http.ErrAbortHandler {
							t.Error("expected transport abort")
						}
					}()
					h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
				}()
				if rec.Code != test.status || strings.Contains(rec.Body.String(), "error-title") {
					t.Fatal("committed response was overwritten")
				}
			},
		)
	}
}
