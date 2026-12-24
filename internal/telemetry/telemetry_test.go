package telemetry

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUnknownValuesBecomeOther(t *testing.T) {
	const private = "CS-000042"
	Claimed(private, 0, false)
	Claimed(private, 0, true)
	RoundEnded(private)
	Notified(private, private)
	PurgeFailed(private)
	for _, open := range []func(context.Context) (context.Context, *Span){SourceSearch, VersionLookup,
		func(ctx context.Context) (context.Context, *Span) { return ModelRequest(ctx, private) },
		func(ctx context.Context) (context.Context, *Span) { return Job(ctx, private, nil) }} {
		_, span := open(t.Context())
		span.End(private)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /cases/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") == "panic" {
			panic(http.ErrAbortHandler)
		}
	})
	for _, target := range []string{"/cases/" + private, "/" + private, "/cases/panic"} {
		func() {
			defer func() { _ = recover() }()
			HTTP(mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", target, nil))
		}()
	}
	w := httptest.NewRecorder()
	Metrics().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	body := w.Body.String()
	if strings.Contains(body, private) {
		t.Error("metrics contain a value from outside the fixed list")
	}
	for _, want := range []string{`charlotte_job_leases_expired_total{kind="other"} 1`, `charlotte_purge_failures_total{category="other"} 1`,
		`charlotte_http_request_duration_seconds_count{method="GET",route="/cases/{id}",status="2xx"} 1`,
		`charlotte_http_request_duration_seconds_count{method="GET",route="/cases/{id}",status="5xx"} 1`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
}

func TestExportFailureStaysPrivate(t *testing.T) {
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "synthetic-reply", http.StatusBadRequest)
	}))
	defer collector.Close()
	var log bytes.Buffer
	old := slog.Default()
	defer slog.SetDefault(old)
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))

	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "grpc")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL+"/synthetic-path")
	if _, err := Start(t.Context(), "test", "api"); err == nil {
		t.Error("gRPC is not supported and must not be ignored")
	}
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "")
	flush, err := Start(t.Context(), "test", "api")
	if err != nil {
		t.Fatal(err)
	}
	ctx, span := SourceSearch(t.Context())
	if Traceparent(ctx) == nil {
		t.Error("a traced operation has no traceparent")
	}
	span.End("complete")
	flush(t.Context())
	if out := log.String(); !strings.Contains(out, "traces not delivered") || strings.Contains(out, "synthetic") {
		t.Errorf("unexpected log %q", out)
	}
}
