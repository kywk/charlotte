//go:build integration

package service

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"charlotte/internal/analysis"

	coltrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

// collector keeps the exact bytes that would reach a monitoring system.
type collector struct {
	url  string
	lock sync.Mutex
	raw  [][]byte
}

func newCollector(t *testing.T) *collector {
	c := &collector{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body io.Reader = r.Body
		if r.Header.Get("Content-Encoding") == "gzip" {
			body, _ = gzip.NewReader(r.Body)
		}
		raw, err := io.ReadAll(body)
		if err != nil || r.URL.Path != "/v1/traces" {
			t.Errorf("unexpected export to %s: %v", r.URL.Path, err)
		}
		c.lock.Lock()
		defer c.lock.Unlock()
		c.raw = append(c.raw, raw)
	}))
	t.Cleanup(server.Close)
	c.url = server.URL
	return c
}

func (c *collector) spans(t *testing.T) (all []*trace.Span, raw string) {
	c.lock.Lock()
	defer c.lock.Unlock()
	for _, body := range c.raw {
		var export coltrace.ExportTraceServiceRequest
		must(t, proto.Unmarshal(body, &export))
		for _, r := range export.ResourceSpans {
			for _, s := range r.ScopeSpans {
				all = append(all, s.Spans...)
			}
		}
		raw += string(body)
	}
	return all, raw
}

func scrape(t *testing.T, base string) string {
	t.Helper()
	res, err := http.Get(base + "/metrics")
	must(t, err)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	must(t, err)
	return string(body)
}

func TestC38Telemetry(t *testing.T) {
	const email, contact, foreign = "demo.user@example.test", "0912-345-678", "4bf92f3577b34da6a3ce929d0e0e4736"
	traces := newCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", traces.url)
	t.Setenv("OTEL_BSP_SCHEDULE_DELAY", "100")
	portal, gateway := failedSubmit()
	portal.docs[0]["message"] = "申請送出失敗 " + email
	agent := &agentDouble{mode: analysis.ModeLLM}
	lab := newAnalysisLab(t, "api", []*logDouble{portal, gateway}, agent)
	approved, err := json.Marshal([]analysis.Site{{TenantID: t.Name(), Mode: agent.mode, Endpoint: agent.provider.Endpoint, Model: agent.provider.Model,
		CredentialRef: agent.provider.CredentialRef, Credential: agent.credential("main")}})
	must(t, err)
	// The adapter is missing, so its lookups fail without stopping the analysis.
	worker, process := start(t, "worker", 200, "CHARLOTTE_DATABASE_URL="+lab.dsn, "CHARLOTTE_LOG_SITES="+lab.logSites,
		"CHARLOTTE_ANALYSIS_SITES="+string(approved), "CHARLOTTE_KNOWLEDGE_ADAPTER=/nonexistent/adapter", "CHARLOTTE_KNOWLEDGE_CONFIG=/nonexistent/config")
	lab.use(agent)

	// A caller cannot choose the trace that its case joins.
	var filed caseDetail
	req := lab.alice.caseRequest("/cases", rand.Text(), "", map[string]any{"description": "送出申請失敗 " + email, "systemId": "portal",
		"contact": contact, "clues": map[string]string{"traceId": traceA, "occurredAt": analysisTime}})
	req.Header.Set("traceparent", "00-"+foreign+"-00f067aa0ba902b7-01")
	lab.alice.caseJSON(req, &filed, 201)
	target := analysisCase{"/cases/" + filed.Record.ID, filed.Record.RunID}
	lab.idle()
	run := lab.read(lab.dev, target)
	run.state(t, "completed")
	lab.alice.request("GET", "/cases?query="+contact, 200, nil)
	lab.alice.request("GET", "/cases/"+email, 404, nil)
	for method, path := range map[string]string{"X-" + contact: "/" + email, "GET": "/api/v1/" + email} {
		odd, err := http.NewRequest(method, lab.base+path, nil)
		must(t, err)
		res, err := http.DefaultClient.Do(odd)
		must(t, err)
		res.Body.Close()
	}

	metrics := scrape(t, lab.base) + scrape(t, worker)
	must(t, process.Process.Signal(syscall.SIGTERM))
	must(t, process.Wait())
	must(t, lab.server.Process.Signal(syscall.SIGTERM))
	must(t, lab.server.Wait())
	spans, exported := traces.spans(t)

	sensitive := []string{email, contact, foreign, traceA, traceB, filed.Record.ID, filed.Record.Number, filed.Record.RunID, t.Name(), "alice",
		"portal", "gateway", portal.url, agent.provider.Endpoint, agent.provider.Model, "申請", "127.0.0.1"}
	for _, cause := range run.causes() {
		sensitive = append(sensitive, cause)
	}
	for _, value := range sensitive {
		if value == "" {
			t.Fatal("an empty value proves nothing")
		}
		if strings.Contains(metrics, value) {
			t.Errorf("metrics contain %q", value)
		}
		if strings.Contains(exported, value) {
			t.Errorf("traces contain %q", value)
		}
	}
	labels := []string{"route", "method", "status", "kind", "result", "mode", "le"}
	for _, line := range strings.Split(metrics, "\n") {
		if !strings.HasPrefix(line, "charlotte_") {
			continue
		}
		for _, m := range regexp.MustCompile(`(\w+)="([^"]*)"`).FindAllStringSubmatch(line, -1) {
			if !slices.Contains(labels, m[1]) || m[1] != "route" && !regexp.MustCompile(`^[A-Za-z0-9_.+]+$`).MatchString(m[2]) {
				t.Errorf("unexpected label in %s", line)
			}
		}
	}
	for _, want := range []string{
		`charlotte_http_request_duration_seconds_count{method="POST",route="/api/v1/cases",status="2xx"} 1`,
		`charlotte_http_request_duration_seconds_count{method="GET",route="/api/v1/cases/{id}",status="4xx"} 1`,
		`charlotte_http_request_duration_seconds_count{method="GET",route="unmatched",status="4xx"} 1`,
		`method="other",`,
		`charlotte_job_wait_seconds_count{kind="log_investigation"} 1`,
		`charlotte_job_duration_seconds_count{kind="analysis",result="completed"} 1`,
		`charlotte_source_search_duration_seconds_count{result="complete"}`,
		`charlotte_version_lookup_duration_seconds_count{result="unavailable"}`,
		`charlotte_model_request_duration_seconds_count{mode="llm",result="completed"} 1`,
		`charlotte_analysis_rounds_total{result="completed"} 1`,
	} {
		if !strings.Contains(metrics, want) {
			t.Errorf("missing metric %s", want)
		}
	}

	// One trace runs from the intake through both jobs to the applied result.
	keys := []string{"http.route", "http.request.method", "charlotte.status", "charlotte.result"}
	byID, names := map[string]*trace.Span{}, map[string]*trace.Span{}
	for _, s := range spans {
		byID[string(s.SpanId)], names[s.Name] = s, s
		if s.Status.GetMessage() != "" || len(s.Events) > 0 || s.TraceState != "" {
			t.Errorf("span %q carries free text", s.Name)
		}
		for _, a := range s.Attributes {
			if !slices.Contains(keys, a.Key) {
				t.Errorf("span %q has attribute %q", s.Name, a.Key)
			}
		}
	}
	intake := names["POST /api/v1/cases"]
	if intake == nil {
		t.Fatalf("no intake span among %d", len(spans))
	}
	if len(intake.ParentSpanId) != 0 {
		t.Error("the intake joined a caller's trace")
	}
	for name, parent := range map[string]string{"job log_investigation": "POST /api/v1/cases", "source search": "job log_investigation",
		"job analysis": "job log_investigation", "version lookup": "job analysis", "model request llm": "job analysis", "apply analysis": "job analysis"} {
		s := names[name]
		if s == nil || !bytes.Equal(s.TraceId, intake.TraceId) || byID[string(s.ParentSpanId)].GetName() != parent {
			t.Errorf("span %q is not part of %q", name, parent)
		}
	}
}

// Without the standard variables no trace is started, but metrics still count.
func TestC38TelemetryOptional(t *testing.T) {
	lab := newNotifyLab(t, "all", "hook")
	lab.respond([]int{503}, nil)
	d := lab.assign(lab.open(lab.alice), "bob")
	item := lab.await("channel=webhook&state=pending", "unavailable")
	lab.skipDelay(item, 30*time.Second)
	lab.await("channel=webhook&state=delivered", "unavailable,delivered")
	var traced int
	must(t, lab.db.QueryRow(t.Context(), "SELECT count(traceparent) FROM jobs").Scan(&traced))
	if traced != 0 {
		t.Errorf("%d jobs carry a trace that nobody collects", traced)
	}
	metrics := scrape(t, strings.TrimSuffix(lab.admin.api, "/api/v1"))
	for _, want := range []string{`charlotte_notification_attempts_total{channel="webhook",result="retry"} 1`,
		`charlotte_notification_attempts_total{channel="webhook",result="delivered"} 1`} {
		if !strings.Contains(metrics, want) {
			t.Errorf("missing metric %s", want)
		}
	}
	if strings.Contains(metrics, d.Record.Number) {
		t.Error("metrics contain a case number")
	}
}

// A process of another version must refuse work that a proxy still sends to it.
func TestC38ForeignSchema(t *testing.T) {
	lab := newNotifyLab(t, "all")
	base := strings.TrimSuffix(lab.admin.api, "/api/v1")
	lab.open(lab.alice)
	lab.exec(`DROP VIEW flyway_schema_history; CREATE VIEW flyway_schema_history AS SELECT * FROM public.flyway_schema_history
 UNION ALL SELECT 99,'99'::varchar(50),'later','SQL','later.sql',0,'x',now(),0,true`)
	eventually(t, func() bool {
		res, err := http.Get(base + "/api/v1/me")
		must(t, err)
		res.Body.Close()
		return res.StatusCode == 503
	})
	lab.exec("INSERT INTO jobs(tenant_id,kind) VALUES($1,'cleanup_expired_sessions')", t.Name())
	res, err := lab.alice.http.Do(lab.alice.caseRequest("/cases", "late", "", map[string]string{"description": "不相容時的合成報案"}))
	must(t, err)
	res.Body.Close()
	time.Sleep(3 * time.Second)
	var cases, waiting int
	must(t, lab.db.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM case_files),
  (SELECT count(*) FROM jobs WHERE kind='cleanup_expired_sessions' AND status='pending' AND generation=0)`).Scan(&cases, &waiting))
	if res.StatusCode != 503 || cases != 1 || waiting != 1 {
		t.Errorf("status %d, %d cases, %d untouched jobs", res.StatusCode, cases, waiting)
	}
	if alive, err := http.Get(base + "/livez"); err != nil || alive.StatusCode != 200 {
		t.Error("liveness must not depend on the schema")
	}
}
