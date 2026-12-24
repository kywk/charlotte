// Package telemetry is the only place that names metrics, spans and labels.
// Every label value comes from a fixed list, so a case number, trace code,
// address or error text cannot reach a monitoring system.
package telemetry

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const other = "other"

var known = map[string][]string{
	"method": {"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE"},
	"kind": {"log_investigation", "analysis", "scan_attachment", "recognition", "embed_article", "delivery",
		"fault_page", "scan_deadlines", "purge_expired", "cleanup_expired_sessions", "synthetic_investigation"},
	"result": {
		// jobs
		"completed", "failed", "lease_lost",
		// log sources
		"complete", "partial", "truncated", "timeout", "unavailable", "unsupported",
		// versions, where gaps means an answer that is not complete
		"gaps",
		// models and analysis rounds
		"pending", "running", "unknown", "cancelled", "not_accepted",
		// notifications
		"delivered", "retry"},
	"mode":     {"llm", "a2a", "corgi", "ocr", "multimodal", "embedding"},
	"channel":  {"email", "webhook"},
	"category": {"draft", "attachment", "file", "case", "contact", "evidence", "analysis", "knowledge", "audit"},
}

func fixed(label, value string) string {
	if slices.Contains(known[label], value) {
		return value
	}
	return other
}

var (
	registry = prometheus.NewRegistry()
	quick    = []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30}
	slow     = []float64{.05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60, 120, 300, 600}
	waits    = []float64{.5, 1, 2.5, 5, 10, 30, 60, 300, 900, 3600}

	requests  = histogram("http_request_duration_seconds", "HTTP requests by route template.", quick, "route", "method", "status")
	wait      = histogram("job_wait_seconds", "Time from when a job was due until a worker took it.", waits, "kind")
	jobs      = histogram("job_duration_seconds", "Job runs. A failed run is retried.", slow, "kind", "result")
	expired   = counter("job_leases_expired_total", "Jobs taken over because the previous worker's lease ran out.", "kind")
	searches  = histogram("source_search_duration_seconds", "Searches of one log source. Any result but complete is a gap.", quick, "result")
	versions  = histogram("version_lookup_duration_seconds", "Lookups of the deployed version.", quick, "result")
	models    = histogram("model_request_duration_seconds", "Requests to an approved model or agent.", slow, "mode", "result")
	rounds    = counter("analysis_rounds_total", "Finished analysis rounds.", "result")
	notices   = counter("notification_attempts_total", "Attempts to send a notification.", "channel", "result")
	purgeFail = counter("purge_failures_total", "Failed attempts to clear expired data.", "category")
)

func histogram(name, help string, buckets []float64, labels ...string) *prometheus.HistogramVec {
	v := prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "charlotte_" + name, Help: help, Buckets: buckets}, labels)
	registry.MustRegister(v)
	return v
}

func counter(name, help string, labels ...string) *prometheus.CounterVec {
	v := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "charlotte_" + name, Help: help}, labels)
	registry.MustRegister(v)
	return v
}

func init() {
	registry.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
}

// Count exposes a counter that its owner keeps.
func Count(name, help string, read func() uint64) {
	registry.MustRegister(prometheus.NewCounterFunc(prometheus.CounterOpts{Name: "charlotte_" + name, Help: help},
		func() float64 { return float64(read()) }))
}

// Metrics serves the Prometheus format.
func Metrics() http.Handler { return promhttp.HandlerFor(registry, promhttp.HandlerOpts{}) }

// Claimed records how long a job waited, or that its previous worker lost it.
func Claimed(kind string, waited time.Duration, takenOver bool) {
	kind = fixed("kind", kind)
	if takenOver {
		expired.WithLabelValues(kind).Inc()
		return
	}
	wait.WithLabelValues(kind).Observe(max(waited, 0).Seconds())
}

func RoundEnded(state string) { rounds.WithLabelValues(fixed("result", state)).Inc() }

func Notified(channel, result string) {
	notices.WithLabelValues(fixed("channel", channel), fixed("result", result)).Inc()
}

func PurgeFailed(category string) { purgeFail.WithLabelValues(fixed("category", category)).Inc() }

func statusClass(status int) string {
	if status < 100 || status > 599 {
		return other
	}
	return strconv.Itoa(status/100) + "xx"
}

var (
	faultCandidates = counter("fault_candidates_total", "Rule candidates by confidence.", "confidence")
	pageElapsed     = histogram("page_elapsed_seconds", "Seconds since human confirmation.", waits, "stage")
)

func FaultConfidence(confidence string) {
	switch confidence {
	case "high", "medium", "low":
	default:
		confidence = other
	}
	faultCandidates.WithLabelValues(confidence).Inc()
}
func PageElapsed(stage string, elapsed time.Duration) {
	if stage != "sent" && stage != "claimed" {
		stage = other
	}
	pageElapsed.WithLabelValues(stage).Observe(max(0, elapsed.Seconds()))
}
