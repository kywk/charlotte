//go:build integration

package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"charlotte/internal/analysis"
	"charlotte/internal/investigation"

	"github.com/jackc/pgx/v5/pgxpool"
)

// analysisLab is one deployment with its own schema. A worker claims jobs of
// every tenant, so parallel cases must not share a queue.
type analysisLab struct {
	t                    *testing.T
	db                   *pgxpool.Pool
	dsn, password, base  string
	logs                 []*logDouble
	agents               []*agentDouble
	admin, alice, dev    client
	server               *exec.Cmd
	logSites, agentSites string
}

type analysisCase struct{ path, runID string }

type analysisRun struct {
	chainRun
	ProviderState string
	NextStep      string
	Analysis      *analysis.Analysis
	Assessment    struct {
		Preliminary                             bool
		Summary, PossibleSystem, SuggestedReply string
	}
	raw string
}

func isolatedSchema(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	root := database(t)
	schema := "analysis_" + strings.ToLower(rand.Text())
	_, err := root.Exec(t.Context(), "CREATE SCHEMA "+schema)
	must(t, err)
	dsn, err := url.Parse(os.Getenv("CHARLOTTE_DATABASE_URL"))
	must(t, err)
	query := dsn.Query()
	query.Set("search_path", schema)
	query.Set("pool_max_conns", "6")
	dsn.RawQuery = query.Encode()
	db, err := pgxpool.New(t.Context(), dsn.String())
	must(t, err)
	t.Cleanup(func() {
		db.Close()
		_, err := root.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		must(t, err)
	})
	// By number, because V10 sorts before V2 as text.
	for n := 1; ; n++ {
		files, err := filepath.Glob(fmt.Sprintf("../../db/migration/V%d__*.sql", n))
		must(t, err)
		if len(files) == 0 {
			break
		}
		sql, err := os.ReadFile(files[0])
		must(t, err)
		_, err = db.Exec(t.Context(), string(sql))
		must(t, err)
	}
	_, err = db.Exec(t.Context(), "CREATE VIEW flyway_schema_history AS SELECT * FROM public.flyway_schema_history")
	must(t, err)
	return db, dsn.String()
}

func newAnalysisLab(t *testing.T, mode string, logs []*logDouble, agents ...*agentDouble) *analysisLab {
	t.Helper()
	lab := &analysisLab{t: t, logs: logs, agents: agents}
	lab.db, lab.dsn = isolatedSchema(t)
	lab.password = seedCases(t, lab.db)
	_, err := lab.db.Exec(t.Context(), "INSERT INTO systems VALUES ($1,'ledger','對帳系統')", t.Name())
	must(t, err)
	_, err = lab.db.Exec(t.Context(), "INSERT INTO team_systems VALUES ($1,'other','ledger')", t.Name())
	must(t, err)
	var sites []investigation.Site
	for _, s := range logs {
		s.serve(t)
		sites = append(sites, investigation.Site{TenantID: t.Name(), Endpoint: s.url, Environment: "test", Indices: []string{s.name}, AuthMode: "none"})
	}
	raw, err := json.Marshal(sites)
	must(t, err)
	lab.logSites = string(raw)
	for _, a := range agents {
		a.serve(t)
	}
	lab.base, lab.server = lab.start(mode, "main")
	lab.admin, lab.alice, lab.dev = lab.browser("admin"), lab.browser("alice"), lab.browser("dev")
	for _, s := range logs {
		input := investigation.SourceInput{Name: s.name, Endpoint: s.url, Environment: "test", Indices: []string{s.name}, AuthMode: "none",
			Enabled: true, SystemIDs: []string{s.system}, Entry: s.entry, TraceScope: s.name, TimeZone: "UTC", TimeoutMs: 300, MaxHits: 50,
			CorrelationFields: []string{"requestId", "messageId"}, Fields: map[string]string{}}
		for _, field := range []string{"timestamp", "service", "eventId", "traceId", "requestId", "messageId", "errorCode", "outcome", "message"} {
			input.Fields[field] = field
		}
		lab.admin.caseJSON(lab.admin.caseRequest("/log-sources", "register-"+s.name, "", input), nil, 201)
	}
	return lab
}

// start gives each process its own credential, so a destination can tell them apart.
func (lab *analysisLab) start(mode, process string) (string, *exec.Cmd) {
	lab.t.Helper()
	var sites []analysis.Site
	for _, a := range lab.agents {
		p := a.provider
		sites = append(sites, analysis.Site{TenantID: lab.t.Name(), Mode: p.Mode, Endpoint: p.Endpoint, Model: p.Model, Project: p.Project,
			Alias: p.Alias, CredentialRef: p.CredentialRef, Credential: a.credential(process)})
	}
	raw, err := json.Marshal(sites)
	must(lab.t, err)
	return start(lab.t, mode, 200, "CHARLOTTE_ORIGIN=http://127.0.0.1", "CHARLOTTE_DATABASE_URL="+lab.dsn,
		"CHARLOTTE_LOG_SITES="+lab.logSites, "CHARLOTTE_ANALYSIS_SITES="+string(raw),
		"CHARLOTTE_KNOWLEDGE_ADAPTER=", "CHARLOTTE_KNOWLEDGE_CONFIG=")
}

func (lab *analysisLab) browser(name string) client {
	lab.t.Helper()
	return caseBrowser(lab.t, lab.base, lab.password, name)
}

func (lab *analysisLab) settings(fields map[string]any) {
	lab.t.Helper()
	res, err := lab.admin.http.Do(lab.admin.caseRequest("/settings", "", "", nil))
	must(lab.t, err)
	res.Body.Close()
	req := lab.admin.caseRequest("/settings", rand.Text(), res.Header.Get("ETag"), fields)
	req.Method = http.MethodPatch
	lab.admin.caseJSON(req, nil, 200)
}

func (lab *analysisLab) use(a *agentDouble) {
	lab.t.Helper()
	lab.settings(map[string]any{"provider": a.provider})
}

func (lab *analysisLab) open(c client, system, description string, clues map[string]string) analysisCase {
	lab.t.Helper()
	clues["occurredAt"] = analysisTime
	var d caseDetail
	c.caseJSON(c.caseRequest("/cases", rand.Text(), "", map[string]any{
		"description": description, "systemId": system, "clues": clues}), &d, 201)
	return analysisCase{"/cases/" + d.Record.ID, d.Record.RunID}
}

func (lab *analysisLab) openFailed() analysisCase {
	lab.t.Helper()
	return lab.open(lab.alice, "portal", "送出申請後畫面顯示錯誤", map[string]string{"traceId": traceA})
}

// revise starts a new revision, optionally with other clues.
func (lab *analysisLab) revise(c analysisCase, clues map[string]string) analysisCase {
	lab.t.Helper()
	body := map[string]any{"reason": "重新核對這次操作", "previousRunId": c.runID}
	if clues != nil {
		body["clues"] = clues
	}
	var next chainRef
	lab.alice.caseJSON(lab.alice.caseRequest(c.path+"/investigations", rand.Text(), lab.alice.readCase(c.path).tag(), body), &next, 202)
	if next.ID == "" || next.ID == c.runID {
		lab.t.Fatalf("missing new revision: %+v", next)
	}
	return analysisCase{c.path, next.ID}
}

func (lab *analysisLab) read(c client, target analysisCase) analysisRun {
	lab.t.Helper()
	var raw json.RawMessage
	c.caseJSON(c.caseRequest(target.path+"/investigations/"+target.runID, "", "", nil), &raw, 200)
	r := analysisRun{raw: string(raw)}
	must(lab.t, json.Unmarshal(raw, &r))
	if r.Run.ID != target.runID {
		lab.t.Fatalf("read another revision: %+v", r.Run)
	}
	return r
}

// idle waits until every queued investigation and analysis has settled.
func (lab *analysisLab) idle() {
	lab.t.Helper()
	eventually(lab.t, func() bool {
		var open int
		must(lab.t, lab.db.QueryRow(lab.t.Context(), `SELECT count(*) FROM jobs WHERE status IN ('pending','running')
   AND kind IN ('log_investigation','analysis')`).Scan(&open))
		return open == 0
	})
}

func (lab *analysisLab) delivered(a *agentDouble, n int) {
	lab.t.Helper()
	eventually(lab.t, func() bool { return len(a.received()) >= n })
}

// kill ends a worker without cleanup and lets the leases of these deliveries run out.
func (lab *analysisLab) kill(worker *exec.Cmd, messageIDs ...string) {
	lab.t.Helper()
	must(lab.t, worker.Process.Kill())
	_ = worker.Wait()
	_, err := lab.db.Exec(lab.t.Context(), `UPDATE jobs j SET lease_until=now()-interval '1 second' FROM analyses a
  WHERE (a.tenant_id,a.job_id)=(j.tenant_id,j.id) AND j.status='running' AND (coalesce(cardinality($1::text[]),0)=0 OR a.message_id=ANY($1))`, messageIDs)
	must(lab.t, err)
}

func (lab *analysisLab) searches() int {
	total := 0
	for _, s := range lab.logs {
		total += int(s.calls.Load())
	}
	return total
}

// timeline requires a settled revision with exactly these events.
func (r analysisRun) timeline(t *testing.T, events int) {
	t.Helper()
	count := 0
	for _, e := range r.Evidence {
		if e.Kind == "event" {
			count++
		}
	}
	if r.Run.Progress != "completed" || r.SelectedID == "" || count != events {
		t.Fatalf("timeline: progress %q, selected %q, %d events, want %d", r.Run.Progress, r.SelectedID, count, events)
	}
}

func (r analysisRun) state(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Contains(want, r.ProviderState) {
		t.Fatalf("provider state %q, want %v", r.ProviderState, want)
	}
}

func (r analysisRun) causes() []string {
	var causes []string
	if r.Analysis != nil {
		for _, h := range r.Analysis.Hypotheses {
			causes = append(causes, h.Cause)
		}
	}
	return causes
}

func excludes(t *testing.T, where, text string, forbidden ...string) {
	t.Helper()
	for _, s := range forbidden {
		if strings.Contains(strings.ToLower(text), strings.ToLower(s)) {
			t.Errorf("%s contains %q", where, s)
		}
	}
}
