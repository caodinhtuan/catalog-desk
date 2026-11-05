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
	s := c.Stats()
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
	if c.ready.Load() {
		ready = 1
	}
	out <- prometheus.MustNewConstMetric(readyDesc, prometheus.GaugeValue, ready)
}
