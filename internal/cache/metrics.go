package cache

import "github.com/prometheus/client_golang/prometheus"

var countDesc = prometheus.NewDesc(
	"catalog_desk_db_cache_operations_total",
	"Business cache operations, per process.",
	[]string{"operation"},
	nil,
)
var backlogDesc = prometheus.NewDesc(
	"catalog_desk_db_cache_outbox_pending",
	"Pending events at last successful database observation; shared across instances.",
	nil,
	nil,
)
var ageDesc = prometheus.NewDesc(
	"catalog_desk_db_cache_outbox_oldest_seconds",
	"Oldest event age at last successful database observation.",
	nil,
	nil,
)
var readyDesc = prometheus.NewDesc(
	"catalog_desk_db_cache_ready",
	"Whether this process permits business cache hits after draining startup/recovery backlog.",
	nil,
	nil,
)

func (c *Cache) Describe(out chan<- *prometheus.Desc) {
	out <- countDesc
	out <- backlogDesc
	out <- ageDesc
	out <- readyDesc
}
func (c *Cache) Collect(out chan<- prometheus.Metric) {
	collectBusinessMetrics(out, c.Stats(), c != nil && c.ready.Load())
}

func collectBusinessMetrics(out chan<- prometheus.Metric, s Stats, isReady bool) {
	for _, v := range []struct {
		name  string
		value uint64
	}{
		{"hit", s.Hits},
		{"miss", s.Misses},
		{"error", s.Errors},
		{"load", s.Loads},
		{"shared", s.Shared},
		{"rejected", s.Rejected},
		{"invalidation", s.Invalidations},
		{"invalidation_error", s.InvalidationErrors},
	} {
		out <- prometheus.MustNewConstMetric(countDesc, prometheus.CounterValue, float64(v.value), v.name)
	}
	out <- prometheus.MustNewConstMetric(backlogDesc, prometheus.GaugeValue, float64(s.Backlog))
	out <- prometheus.MustNewConstMetric(ageDesc, prometheus.GaugeValue, float64(s.OldestSeconds))
	var ready float64
	if isReady {
		ready = 1
	}
	out <- prometheus.MustNewConstMetric(readyDesc, prometheus.GaugeValue, ready)
}

var observedDesc = prometheus.NewDesc(
	"catalog_desk_db_cache_outbox_last_success_timestamp_seconds",
	"Timestamp of last successful DB-only outbox observation.",
	nil,
	nil,
)
var observerSuccessDesc = prometheus.NewDesc(
	"catalog_desk_db_cache_outbox_observation_success",
	"Whether the latest DB-only outbox observation succeeded.",
	nil,
	nil,
)
var observerErrorsDesc = prometheus.NewDesc(
	"catalog_desk_db_cache_outbox_observation_errors_total",
	"Failed DB-only outbox observations in this process.",
	nil,
	nil,
)

type businessMetrics struct {
	cache    *Cache
	observer *OutboxObserver
}

// BusinessMetrics preserves existing metric names and uses independent DB-only
// observations for backlog, including when the business cache is disabled.
func BusinessMetrics(c *Cache, o *OutboxObserver) prometheus.Collector { return businessMetrics{c, o} }
func (m businessMetrics) Describe(out chan<- *prometheus.Desc) {
	m.cache.Describe(out)
	out <- observedDesc
	out <- observerSuccessDesc
	out <- observerErrorsDesc
}
func (m businessMetrics) Collect(out chan<- prometheus.Metric) {
	s := m.cache.Stats()
	observed := m.observer.Stats()
	s.Backlog = observed.Pending
	s.OldestSeconds = observed.OldestSeconds
	collectBusinessMetrics(out, s, m.cache != nil && m.cache.ready.Load())
	timestamp := float64(0)
	if !observed.LastSuccess.IsZero() {
		timestamp = float64(observed.LastSuccess.Unix())
	}
	success := float64(0)
	if observed.Successful {
		success = 1
	}
	out <- prometheus.MustNewConstMetric(observedDesc, prometheus.GaugeValue, timestamp)
	out <- prometheus.MustNewConstMetric(observerSuccessDesc, prometheus.GaugeValue, success)
	out <- prometheus.MustNewConstMetric(observerErrorsDesc, prometheus.CounterValue, float64(observed.Errors))
}
