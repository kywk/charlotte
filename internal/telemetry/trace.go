package telemetry

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-logr/logr"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

var tracer = otel.Tracer("charlotte")

// Start sends traces when the standard OTEL_* variables name an OTLP/HTTP
// endpoint. Without one nothing leaves the process. Call the result to flush.
func Start(ctx context.Context, version, mode string) (func(context.Context), error) {
	set := func(name string) string { return strings.ToLower(strings.TrimSpace(os.Getenv(name))) }
	if set("OTEL_SDK_DISABLED") == "true" || set("OTEL_TRACES_EXPORTER") == "none" ||
		set("OTEL_EXPORTER_OTLP_ENDPOINT") == "" && set("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") == "" {
		return func(context.Context) {}, nil
	}
	protocol := set("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL")
	if protocol == "" {
		protocol = set("OTEL_EXPORTER_OTLP_PROTOCOL")
	}
	if protocol != "" && protocol != "http/protobuf" {
		return nil, errors.New("unsupported OTEL_EXPORTER_OTLP_PROTOCOL: expected http/protobuf")
	}
	// The SDK's own messages can repeat the endpoint and its credentials.
	otel.SetLogger(logr.Discard())
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(error) { slog.Warn("traces not delivered") }))
	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, errors.New("cannot initialize the OTLP exporter")
	}
	// The default resource also reports the host and command line. This one does not.
	about, err := resource.New(ctx, resource.WithAttributes(attribute.String("service.name", "charlotte"),
		attribute.String("service.version", version), attribute.String("charlotte.mode", mode)), resource.WithFromEnv())
	if err != nil {
		return nil, errors.New("invalid OTEL_RESOURCE_ATTRIBUTES")
	}
	provider := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter), sdktrace.WithResource(about))
	otel.SetTracerProvider(provider)
	return func(ctx context.Context) { _ = provider.Shutdown(ctx) }, nil
}

// Traceparent is stored with a queued job so that its work joins this trace.
// It is nil when tracing is off.
func Traceparent(ctx context.Context) *string {
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	if value := carrier["traceparent"]; value != "" {
		return &value
	}
	return nil
}

// Span is one timed operation. Its result is the only thing it can report.
type Span struct {
	span    trace.Span
	start   time.Time
	seconds *prometheus.HistogramVec
	labels  []string
}

func begin(ctx context.Context, kind trace.SpanKind, seconds *prometheus.HistogramVec, name string, labels ...string) (context.Context, *Span) {
	ctx, span := tracer.Start(ctx, name, trace.WithSpanKind(kind))
	return ctx, &Span{span, time.Now(), seconds, labels}
}

// End records the result. Values outside the fixed list become "other".
func (s *Span) End(result string) {
	result = fixed("result", result)
	if s.seconds != nil {
		s.seconds.WithLabelValues(append(s.labels, result)...).Observe(time.Since(s.start).Seconds())
	}
	s.span.SetAttributes(attribute.String("charlotte.result", result))
	switch result {
	case "failed", "lease_lost", "timeout", "unavailable", "unknown", "not_accepted":
		s.span.SetStatus(codes.Error, "")
	}
	s.span.End()
}

// Job continues the trace of whoever queued the job.
func Job(ctx context.Context, kind string, traceparent *string) (context.Context, *Span) {
	if traceparent != nil {
		ctx = propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{"traceparent": *traceparent})
	}
	kind = fixed("kind", kind)
	return begin(ctx, trace.SpanKindConsumer, jobs, "job "+kind, kind)
}

func SourceSearch(ctx context.Context) (context.Context, *Span) {
	return begin(ctx, trace.SpanKindClient, searches, "source search")
}

func VersionLookup(ctx context.Context) (context.Context, *Span) {
	return begin(ctx, trace.SpanKindClient, versions, "version lookup")
}

func ModelRequest(ctx context.Context, mode string) (context.Context, *Span) {
	mode = fixed("mode", mode)
	return begin(ctx, trace.SpanKindClient, models, "model request "+mode, mode)
}

func ApplyResult(ctx context.Context) (context.Context, *Span) {
	return begin(ctx, trace.SpanKindInternal, nil, "apply analysis")
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (w *recorder) WriteHeader(status int) {
	// Informational headers come before the real status.
	if w.status == 0 && status >= 200 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *recorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *recorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// HTTP measures every request and traces the API. A caller's own traceparent
// is ignored, because it could join unrelated traces or carry a chosen value.
func HTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		method := fixed("method", r.Method)
		ctx, span := r.Context(), trace.SpanFromContext(context.Background())
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/mcp" {
			ctx, span = tracer.Start(ctx, method, trace.WithNewRoot(), trace.WithSpanKind(trace.SpanKindServer))
		}
		// The router notes the matched pattern on this copy.
		r = r.WithContext(ctx)
		out := &recorder{ResponseWriter: w}
		done := false
		defer func() {
			if out.status == 0 {
				out.status = http.StatusOK
				if !done {
					out.status = http.StatusInternalServerError
				}
			}
			route := r.Pattern
			if _, path, ok := strings.Cut(route, " "); ok {
				route = path
			}
			if route == "" {
				route = "unmatched"
			}
			status := statusClass(out.status)
			requests.WithLabelValues(route, method, status).Observe(time.Since(start).Seconds())
			span.SetName(method + " " + route)
			span.SetAttributes(attribute.String("http.route", route), attribute.String("http.request.method", method),
				attribute.String("charlotte.status", status))
			if out.status >= 500 {
				span.SetStatus(codes.Error, "")
			}
			span.End()
		}()
		next.ServeHTTP(out, r)
		done = true
	})
}
