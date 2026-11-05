package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics là một tập hợp các Prometheus metrics được dùng để đo lường HTTP requests.
type Metrics struct {
	registry          *prometheus.Registry
	requestsTotal     *prometheus.CounterVec
	requestDuration   *prometheus.HistogramVec
	requestsInFlight  prometheus.Gauge
	responseSizeBytes *prometheus.HistogramVec
}

// NewMetrics khởi tạo và đăng ký Prometheus metrics vào registry riêng cho từng router.
func NewMetrics(appName string) *Metrics {
	registry := prometheus.NewRegistry()
	factory := promauto.With(registry)
	labels := []string{"method", "path", "status"}
	return &Metrics{
		registry: registry,
		requestsTotal: factory.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: appName,
				Name:      "http_requests_total",
				Help:      "Tổng số HTTP requests đã xử lý, phân loại theo method, path và status code.",
			}, labels,
		),
		requestDuration: factory.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: appName,
				Name:      "http_request_duration_seconds",
				Help:      "Thời gian xử lý HTTP request tính bằng giây.",
				Buckets:   prometheus.DefBuckets,
			}, []string{"method", "path"},
		),
		requestsInFlight: factory.NewGauge(
			prometheus.GaugeOpts{
				Namespace: appName,
				Name:      "http_requests_in_flight",
				Help:      "Số lượng HTTP requests đang được xử lý tại thời điểm hiện tại.",
			},
		),
		responseSizeBytes: factory.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: appName,
				Name:      "http_response_size_bytes",
				Help:      "Kích thước response body tính bằng bytes.",
				Buckets:   prometheus.ExponentialBuckets(100, 10, 6), // 100 B through 10 MB
			}, []string{"method", "path"},
		),
	}
}

// Handler serves this router's registry without using global collectors.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// Register adds an optional infrastructure collector to this router's private registry.
func (m *Metrics) Register(c prometheus.Collector) { m.registry.MustRegister(c) }

// Wrap measures the full middleware pipeline using bounded registered route labels.
// Resolve the pattern explicitly: downstream WithContext copies do not propagate
// ServeMux's r.Pattern back to the outer request.
func (m *Metrics) Wrap(mux *http.ServeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			_, path := mux.Handler(r)
			if path == "" {
				path = "unmatched"
			}
			m.requestsInFlight.Inc()
			defer m.requestsInFlight.Dec()

			rec := &responseRecorder{ResponseWriter: w}
			start := time.Now()

			next.ServeHTTP(rec, r)

			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}

			labelValues := []string{r.Method, path, strconv.Itoa(status)}
			m.requestsTotal.WithLabelValues(labelValues...).Inc()
			m.requestDuration.WithLabelValues(r.Method, path).Observe(time.Since(start).Seconds())
			m.responseSizeBytes.WithLabelValues(r.Method, path).Observe(float64(rec.bytes))
		},
	)
}
