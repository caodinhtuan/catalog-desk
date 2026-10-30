package web_test

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"sort"
	"testing"
	"time"

	"catalog-desk/internal/config"
	"catalog-desk/internal/server"
)

// BenchmarkLogin keeps a public HTML request baseline independent of a database.
func BenchmarkLogin(b *testing.B) {
	h := server.NewHandler(config.DefaultHTTP(), server.Dependencies{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	request := httptest.NewRequest("GET", "/login", nil)
	samples := make([]int64, 0, b.N)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		started := time.Now()
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		if response.Code != 200 {
			b.Fatal(response.Code)
		}
		samples = append(samples, time.Since(started).Nanoseconds())
	}
	b.StopTimer()
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	if len(samples) > 0 {
		b.ReportMetric(float64(samples[len(samples)/2]), "p50-ns")
		b.ReportMetric(float64(samples[(len(samples)-1)*95/100]), "p95-ns")
	}
}
