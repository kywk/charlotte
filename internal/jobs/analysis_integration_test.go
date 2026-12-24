//go:build integration

package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"charlotte/internal/analysis"
	"charlotte/internal/investigation"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	testTrace = "ab12cd00112233445566778899aabbcc"
	testTime  = "2026-01-02T02:15:00Z"
	conclude  = `{"summary":"入口回報錯誤","facts":[{"statement":"入口失敗","evidenceIds":["E1"]}],"hypotheses":[],"gaps":[],"nextSteps":[],"suggestedReply":"正在確認"}`
	askMore   = `{"lookups":[{"kind":"request","evidenceId":"E1","question":"下游是否收到 secret-question"}]}`
)

// fakeAgent counts dispatches. Its replies are synthetic.
type fakeAgent struct {
	mu            sync.Mutex
	sent, resumed []string
	packets       []analysis.Packet
	send          func(context.Context, int) (analysis.Receipt, error)
	resume        func(context.Context, int) (analysis.Receipt, error)
}

func (f *fakeAgent) Send(ctx context.Context, r analysis.Request) (analysis.Receipt, error) {
	f.mu.Lock()
	f.sent = append(f.sent, r.MessageID)
	f.packets = append(f.packets, r.Packet)
	n := len(f.sent)
	f.mu.Unlock()
	return f.send(ctx, n)
}

func (f *fakeAgent) Resume(ctx context.Context, message, task string) (analysis.Receipt, error) {
	f.mu.Lock()
	f.resumed = append(f.resumed, message)
	n := len(f.resumed)
	f.mu.Unlock()
	return f.resume(ctx, n)
}

func (f *fakeAgent) sends() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent)
}

func reply(state analysis.State, raw string) func(context.Context, int) (analysis.Receipt, error) {
	return func(context.Context, int) (analysis.Receipt, error) {
		return analysis.Receipt{State: state, TaskID: "task-1", Raw: json.RawMessage(raw)}, nil
	}
}

type bench struct {
	*testing.T
	db       *pgxpool.Pool
	agent    *fakeAgent
	slow     atomic.Bool // the downstream source times out
	searches atomic.Int32
}

func setMode(t *testing.T, mode string) analysis.Provider {
	p := analysis.Provider{Mode: mode, Endpoint: "http://127.0.0.1:1", TimeoutMs: 60000}
	if mode == analysis.ModeLLM {
		p.Model = "synthetic"
	}
	grant, _ := json.Marshal([]analysis.Site{{TenantID: "a", Mode: p.Mode, Endpoint: p.Endpoint, Model: p.Model}})
	t.Setenv("CHARLOTTE_ANALYSIS_SITES", string(grant))
	return p
}

// newBench stops before the log search, with one entry and one downstream source.
func newBench(t *testing.T, mode string) *bench {
	t.Helper()
	var setup strings.Builder
	// By number, because V10 sorts before V2 as text.
	for n := 1; ; n++ {
		files, _ := filepath.Glob(fmt.Sprintf("../../db/migration/V%d__*.sql", n))
		if len(files) == 0 {
			break
		}
		data, err := os.ReadFile(files[0])
		if err != nil {
			t.Fatal(err)
		}
		setup.Write(data)
	}
	b := &bench{T: t, db: schemaPool(t, setup.String()), agent: &fakeAgent{send: reply(analysis.Completed, conclude), resume: reply(analysis.Unknown, "")}}
	old := openClient
	openClient = func(string, analysis.Provider) (analysis.Client, error) { return b.agent, nil }
	t.Cleanup(func() { openClient = old })
	t.Setenv("CHARLOTTE_KNOWLEDGE_ADAPTER", "")
	t.Setenv("CHARLOTTE_KNOWLEDGE_CONFIG", "")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		index := strings.Split(r.URL.Path, "/")[1]
		if index == "down" {
			b.searches.Add(1)
			if b.slow.Load() {
				w.WriteHeader(504)
				return
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"_shards": map[string]int{"failed": 0}, "hits": map[string]any{"total": 1, "hits": []any{
			map[string]any{"_index": index, "_id": index, "_source": map[string]string{"timestamp": testTime, "traceId": testTrace, "service": index, "requestId": "req-a"}}}}})
	}))
	t.Cleanup(server.Close)
	sites, _ := json.Marshal([]investigation.Site{{TenantID: "a", Endpoint: server.URL, Environment: "test", Indices: []string{"entry", "down"}, AuthMode: "none"}})
	t.Setenv("CHARLOTTE_LOG_SITES", string(sites))

	execSQL(t, b.db, `INSERT INTO tenants(id) VALUES('a');
 INSERT INTO principals(id,display_name) VALUES('p','p');
 INSERT INTO directory(tenant_id,principal_id) VALUES('a','p');
 INSERT INTO memberships(tenant_id,id,principal_id,active) VALUES('a','m','p',true);
 INSERT INTO member_roles VALUES('a','m','engineer');
 INSERT INTO teams VALUES('a','desk','desk');
 INSERT INTO member_teams VALUES('a','m','desk');
 INSERT INTO systems VALUES('a','portal','portal');
 INSERT INTO team_systems VALUES('a','desk','portal');
 INSERT INTO case_files(tenant_id,id,creator_id,team_id,system_id,intake,summary,status,priority,received_at,updated_at,period_start,calendar,policy_version,first_due,resolution_due)
 VALUES('a','c','p','desk','portal','{"description":"送出失敗"}','送出失敗','new','P3',now(),now(),now(),'{}',0,now(),now())`)
	b.exec(`INSERT INTO case_policies VALUES('a',1,jsonb_build_object('provider',$1::jsonb))`, setMode(t, mode))
	fields := map[string]string{"timestamp": "timestamp", "traceId": "traceId", "service": "service", "requestId": "requestId"}
	for _, name := range []string{"entry", "down"} {
		b.exec(`INSERT INTO log_sources(tenant_id,id,config) VALUES('a',$1,$2)`, name, investigation.SourceInput{Name: name, Endpoint: server.URL, AuthMode: "none",
			Enabled: true, Indices: []string{name}, SystemIDs: []string{"portal"}, Environment: "test", Entry: name == "entry", Fields: fields,
			TimeZone: "UTC", TimeoutMs: 2000, MaxHits: 10, CorrelationFields: []string{"requestId"}})
	}
	b.revise(1, investigation.Defaults(), 0)
	return b
}

func (b *bench) exec(sql string, args ...any) {
	b.Helper()
	if _, err := b.db.Exec(b.Context(), sql, args...); err != nil {
		b.Fatal(err)
	}
}

// revise queues a search revision that carries over the calls already spent.
func (b *bench) revise(revision int, limits investigation.Limits, calls int) {
	b.Helper()
	scope := investigation.Scope{TeamID: "desk", SystemID: "portal", Versions: map[string]int64{"entry": 1, "down": 1}, Limits: limits}
	at, _ := time.Parse(time.RFC3339, testTime)
	b.exec(`WITH j AS (INSERT INTO jobs(tenant_id,kind) VALUES('a','log_investigation') RETURNING id)
 INSERT INTO investigations(tenant_id,id,case_id,revision,progress,clues,job_id,actor_id,actor_version,scope,report)
 SELECT 'a',$1,'c',$2,'searching',$3,id,'p',1,$4,$5 FROM j`, "r"+strconv.Itoa(revision), revision,
		investigation.Clues{TraceID: testTrace, OccurredAt: at}, scope, investigation.Report{Calls: calls})
}

func (b *bench) work(worker string, lease time.Duration) {
	b.Helper()
	if claimed, err := RunOnce(b.Context(), b.db, worker, lease); !claimed || err != nil {
		b.Fatalf("%s: %v %v", worker, claimed, err)
	}
}

func (b *bench) check(sql string) { b.Helper(); requireTrue(b.T, b.db, sql) }

func (b *bench) idle() {
	b.Helper()
	b.check(`SELECT NOT EXISTS(SELECT FROM jobs WHERE status<>'completed')`)
}

func TestAnalysisSentOnceByCompetingWorkers(t *testing.T) {
	b := newBench(t, analysis.ModeLLM)
	b.work("w", time.Minute)
	b.check(`SELECT i.progress='verifying' AND a.state='pending' AND a.round=1 AND a.actor_id='p' FROM investigations i, analyses a`)
	var workers sync.WaitGroup
	for _, id := range []string{"one", "two"} {
		workers.Go(func() {
			if _, err := RunOnce(t.Context(), b.db, id, time.Minute); err != nil {
				t.Error(err)
			}
		})
	}
	workers.Wait()
	if n := b.agent.sends(); n != 1 {
		t.Fatalf("sent %d times", n)
	}
	b.check(`SELECT a.state='completed' AND a.result->>'summary'='入口回報錯誤' AND a.reason IS NULL AND i.progress='completed'
 FROM analyses a, investigations i`)
	b.check(`SELECT packet::text NOT LIKE '%` + testTrace + `%' FROM analyses`)
	b.idle()
}

func TestInterruptedDispatchIsOnlyResumed(t *testing.T) {
	b := newBench(t, analysis.ModeA2A)
	b.work("w", time.Minute)
	started := make(chan struct{})
	b.agent.send = func(ctx context.Context, _ int) (analysis.Receipt, error) {
		close(started)
		<-ctx.Done()
		return analysis.Receipt{State: analysis.Completed, Raw: json.RawMessage(conclude)}, nil
	}
	b.agent.resume = reply(analysis.Running, "")
	first := make(chan error, 1)
	go func() {
		_, err := RunOnce(t.Context(), b.db, "first", 900*time.Millisecond)
		first <- err
	}()
	<-started
	b.check(`SELECT state='unknown' AND sent_at IS NOT NULL FROM analyses`)
	execSQL(t, b.db, `UPDATE jobs SET lease_until=now()-interval '1 second' WHERE kind='analysis'`)
	b.work("second", time.Minute)
	if err := <-first; !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("stale worker: %v", err)
	}
	// Still running, so the job waits instead of keeping a worker busy.
	b.check(`SELECT a.state='running' AND a.task_id='task-1' AND a.result IS NULL AND j.status='pending'
   AND j.run_at BETWEEN now()+interval '0.5 seconds' AND now()+interval '11 seconds'
 FROM analyses a JOIN jobs j ON j.id=a.job_id`)
	execSQL(t, b.db, `UPDATE jobs SET run_at=now() WHERE kind='analysis'`)
	b.agent.resume = reply(analysis.Completed, conclude)
	b.work("third", time.Minute)
	if b.agent.sends() != 1 || len(b.agent.resumed) != 2 || b.agent.resumed[0] != b.agent.sent[0] || b.agent.resumed[1] != b.agent.sent[0] {
		t.Fatalf("sent %v resumed %v", b.agent.sent, b.agent.resumed)
	}
	b.check(`SELECT state='completed' AND result IS NOT NULL FROM analyses`)
	b.idle()
}

func TestExpiredGenerationCannotWriteAnalysis(t *testing.T) {
	b := newBench(t, analysis.ModeA2A)
	b.work("w", time.Minute)
	old, err := claim(t.Context(), b.db, "same", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	execSQL(t, b.db, `UPDATE jobs SET lease_until=now()-interval '1 second' WHERE kind='analysis'`)
	if _, err = claim(t.Context(), b.db, "same", time.Minute); err != nil {
		t.Fatal(err)
	}
	if err = old.execute(t.Context(), b.db); !errors.Is(err, ErrLeaseLost) {
		t.Fatal(err)
	}
	b.check(`SELECT a.state='pending' AND a.packet IS NULL AND i.progress='verifying' FROM analyses a, investigations i`)
	if b.agent.sends() != 0 {
		t.Fatal("expired worker dispatched")
	}
}

func TestLeaseRenewedDuringSend(t *testing.T) {
	b := newBench(t, analysis.ModeLLM)
	b.work("w", time.Minute)
	b.agent.send = func(ctx context.Context, _ int) (analysis.Receipt, error) {
		select {
		case <-ctx.Done():
			return analysis.Receipt{State: analysis.Unknown}, nil
		case <-time.After(2 * time.Second):
			return analysis.Receipt{State: analysis.Completed, Raw: json.RawMessage(conclude)}, nil
		}
	}
	b.work("slow", 900*time.Millisecond)
	b.check(`SELECT a.state='completed' AND j.generation=1 FROM analyses a JOIN jobs j ON j.id=a.job_id`)
}

func TestShutdownGivesAnalysisOneMoreLease(t *testing.T) {
	b := newBench(t, analysis.ModeLLM)
	b.work("w", time.Minute)
	ctx, stop := context.WithCancel(t.Context())
	b.agent.send = func(ctx context.Context, _ int) (analysis.Receipt, error) {
		stop()
		<-ctx.Done()
		return analysis.Receipt{State: analysis.Unknown}, nil
	}
	begin := time.Now()
	if _, err := RunOnce(ctx, b.db, "stopping", 900*time.Millisecond); err == nil {
		t.Fatal("interrupted job reported success")
	}
	if spent := time.Since(begin); spent < 800*time.Millisecond || spent > 5*time.Second {
		t.Fatalf("stopped after %v", spent)
	}
	b.check(`SELECT state='unknown' AND finished_at IS NULL FROM analyses`)
}

func TestLostChatReplyStaysUnknown(t *testing.T) {
	b := newBench(t, analysis.ModeLLM)
	b.work("w", time.Minute)
	b.agent.send = reply(analysis.Unknown, "")
	b.work("w", time.Minute)
	b.check(`SELECT a.state='unknown' AND a.finished_at IS NOT NULL AND a.result IS NULL AND i.progress='completed' FROM analyses a, investigations i`)
	b.idle()
}

func TestDispatchFailuresAndDeadline(t *testing.T) {
	for name, c := range map[string]struct {
		send          func(context.Context, int) (analysis.Receipt, error)
		state, reason string
	}{
		"refused": {func(context.Context, int) (analysis.Receipt, error) {
			return analysis.Receipt{}, analysis.ErrNotAccepted
		}, "failed", "not_accepted"},
		"malformed": {reply(analysis.Completed, `{"summary":""}`), "failed", "invalid_response"},
		"running":   {reply(analysis.Running, ""), "failed", "timeout"},
		"unknown":   {reply(analysis.Unknown, ""), "unknown", ""},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t, analysis.ModeA2A)
			b.agent.send = c.send
			b.work("w", time.Minute)
			b.work("w", time.Minute)
			if name == "running" || name == "unknown" {
				b.check(`SELECT finished_at IS NULL FROM analyses`)
				execSQL(t, b.db, `UPDATE analyses SET deadline=now(); UPDATE jobs SET run_at=now() WHERE status='pending'`)
				b.work("w", time.Minute)
			}
			b.check(`SELECT a.state='` + c.state + `' AND coalesce(a.reason,'')='` + c.reason + `' AND a.finished_at IS NOT NULL
   AND i.progress='completed' FROM analyses a, investigations i`)
			b.idle()
			if b.agent.sends() != 1 {
				t.Fatal("dispatched again")
			}
		})
	}
}

func TestLateReplyIsNotApplied(t *testing.T) {
	for name, change := range map[string]string{
		"revoked":   `UPDATE memberships SET version=version+1,active=false`,
		"role":      `DELETE FROM member_roles`,
		"source":    `UPDATE log_sources SET version=2 WHERE id='down'`,
		"candidate": `UPDATE investigations SET report=jsonb_set(report,'{SelectedID}','"other"')`,
		"disabled":  `UPDATE case_policies SET settings='{"provider":null}'`,
		"revision": `INSERT INTO investigations(tenant_id,id,case_id,revision,progress,clues)
   VALUES('a','newer','c',2,'verifying','{}')`,
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t, analysis.ModeLLM)
			b.work("w", time.Minute)
			b.agent.send = func(ctx context.Context, n int) (analysis.Receipt, error) {
				b.exec(change)
				return analysis.Receipt{State: analysis.Completed, Raw: json.RawMessage(conclude)}, nil
			}
			b.work("w", time.Minute)
			b.check(`SELECT a.state='completed' AND a.reason='stale' AND a.result IS NULL AND i.progress='completed'
 FROM analyses a JOIN investigations i ON i.id=a.run_id`)
			b.check(`SELECT NOT EXISTS(SELECT FROM investigations WHERE id='newer' AND progress<>'verifying')`)
			b.idle()
		})
	}
}

func TestDisabledOrUnapprovedProviderReceivesNothing(t *testing.T) {
	t.Run("disabled after queueing", func(t *testing.T) {
		b := newBench(t, analysis.ModeLLM)
		b.work("w", time.Minute)
		execSQL(t, b.db, `UPDATE case_policies SET settings='{}'`)
		b.work("w", time.Minute)
		b.check(`SELECT a.state='cancelled' AND a.sent_at IS NULL AND i.progress='completed' FROM analyses a, investigations i`)
		b.idle()
		if b.agent.sends() != 0 {
			t.Fatal("dispatched while disabled")
		}
	})
	t.Run("never enabled", func(t *testing.T) {
		b := newBench(t, analysis.ModeLLM)
		execSQL(t, b.db, `DELETE FROM case_policies`)
		b.work("w", time.Minute)
		b.check(`SELECT progress='completed' AND NOT EXISTS(SELECT FROM analyses) FROM investigations`)
		b.idle()
	})
	t.Run("not approved", func(t *testing.T) {
		b := newBench(t, analysis.ModeLLM)
		t.Setenv("CHARLOTTE_ANALYSIS_SITES", "[]")
		b.work("w", time.Minute)
		b.check(`SELECT a.state='failed' AND a.reason='not_authorized' AND i.progress='completed' FROM analyses a, investigations i`)
		b.idle()
	})
}

func TestProviderSwitchKeepsRoundInFlight(t *testing.T) {
	b := newBench(t, analysis.ModeA2A)
	b.work("w", time.Minute)
	b.agent.send = reply(analysis.Running, "")
	b.work("w", time.Minute)
	execSQL(t, b.db, `UPDATE case_policies SET settings=jsonb_set(settings,'{provider,endpoint}','"http://127.0.0.1:2"');
 UPDATE jobs SET run_at=now() WHERE status='pending'`)
	b.agent.resume = reply(analysis.Completed, conclude)
	b.work("w", time.Minute)
	b.check(`SELECT state='completed' AND result IS NOT NULL FROM analyses`)
}

func TestFollowupQueriesOnceAndStartsNextRound(t *testing.T) {
	b := newBench(t, analysis.ModeLLM)
	b.slow.Store(true)
	b.work("w", time.Minute)
	b.slow.Store(false)
	b.agent.send = func(ctx context.Context, n int) (analysis.Receipt, error) {
		if n == 1 {
			return reply(analysis.Completed, askMore)(ctx, n)
		}
		return reply(analysis.Completed, conclude)(ctx, n)
	}
	before := b.searches.Load()
	b.work("w", time.Minute)
	if got := b.searches.Load() - before; got != 1 {
		t.Fatalf("follow-up searched %d times", got)
	}
	if !slices.Contains(b.agent.packets[0].AllowedLookups, "request") {
		t.Fatalf("allowed %v", b.agent.packets[0].AllowedLookups)
	}
	b.check(`SELECT lookups='[{"kind":"request","evidenceId":"E1","outcome":"executed"}]' AND state='completed' AND result IS NULL FROM analyses WHERE round=1`)
	b.check(`SELECT (report->>'Calls')::int=3 AND progress='verifying' FROM investigations`)
	b.check(`SELECT count(*)=1 AND bool_and(outcome->>'status'='complete') FROM investigation_queries WHERE phase='followup'`)
	b.work("w", time.Minute)
	if len(b.agent.packets[1].Events) != 2 {
		t.Fatalf("second round has %d events", len(b.agent.packets[1].Events))
	}
	b.check(`SELECT state='completed' AND result IS NOT NULL FROM analyses WHERE round=2`)
	b.check(`SELECT NOT EXISTS(SELECT FROM analyses WHERE row_to_json(analyses)::text LIKE '%secret-question%')`)
	b.idle()
}

func TestInterruptedFollowupIsNotRepeated(t *testing.T) {
	b := newBench(t, analysis.ModeLLM)
	b.slow.Store(true)
	b.work("w", time.Minute)
	b.agent.send = reply(analysis.Completed, askMore)
	b.work("w", time.Minute)
	// Rewind to the moment right after the reservation was committed.
	execSQL(t, b.db, `DELETE FROM analyses WHERE round=2; DELETE FROM jobs WHERE kind='analysis' AND status='pending';
 UPDATE analyses SET finished_at=NULL; UPDATE investigations SET progress='analyzing';
 UPDATE investigation_queries SET outcome=jsonb_set(outcome,'{status}','"reserved"') WHERE phase='followup';
 UPDATE jobs SET status='pending',run_at=now() WHERE kind='analysis'`)
	before := b.searches.Load()
	b.work("other", time.Minute)
	if b.searches.Load() != before || b.agent.sends() != 1 {
		t.Fatal("interrupted follow-up was repeated")
	}
	b.check(`SELECT count(*)=2 AND count(*) FILTER (WHERE round=2 AND state='pending')=1 FROM analyses`)
	b.check(`SELECT outcome->>'status'='reserved' FROM investigation_queries WHERE phase='followup'`)
}

// The spent calls and queries belong to the case, not to one revision.
func TestRepeatedAndExcessFollowupsSendNothing(t *testing.T) {
	t.Run("repeated across revisions", func(t *testing.T) {
		b := newBench(t, analysis.ModeLLM)
		b.slow.Store(true)
		b.work("w", time.Minute)
		b.agent.send = func(ctx context.Context, n int) (analysis.Receipt, error) {
			if n == 1 {
				return reply(analysis.Completed, askMore)(ctx, n)
			}
			return reply(analysis.Completed, conclude)(ctx, n)
		}
		b.work("w", time.Minute)
		b.work("w", time.Minute)
		b.revise(2, investigation.Defaults(), 3)
		b.work("w", time.Minute)
		b.agent.send = reply(analysis.Completed, askMore)
		before := b.searches.Load()
		// The same query was reserved by revision 1, so request is not offered again.
		b.work("w", time.Minute)
		if b.searches.Load() != before {
			t.Fatal("repeated query left the service")
		}
		if got := b.agent.packets[2].AllowedLookups; slices.Contains(got, "request") {
			t.Fatalf("offered %v", got)
		}
		b.check(`SELECT count(*)=1 FROM investigation_queries WHERE phase='followup'`)
		b.check(`SELECT state='failed' AND reason='lookup_not_allowed' FROM analyses WHERE run_id='r2'`)
		b.check(`SELECT (report->>'Calls')::int=5 FROM investigations WHERE id='r2'`)
		b.idle()
	})
	t.Run("spent while the agent was working", func(t *testing.T) {
		for outcome, change := range map[string]string{
			"exhausted": `UPDATE investigations SET report=jsonb_set(report,'{Calls}','32')`,
			"duplicate": `INSERT INTO investigation_queries SELECT tenant_id,run_id,job_id,99,0,'followup',source_id,source_version,query_hash,outcome,'c'
   FROM investigation_queries WHERE source_id='down'`,
		} {
			b := newBench(t, analysis.ModeA2A)
			b.slow.Store(true)
			b.work("w", time.Minute)
			b.agent.send = reply(analysis.Running, "")
			b.work("w", time.Minute)
			b.exec(change)
			execSQL(t, b.db, `UPDATE jobs SET run_at=now() WHERE status='pending'`)
			b.agent.resume = reply(analysis.Completed, askMore)
			before := b.searches.Load()
			b.work("w", time.Minute)
			if b.searches.Load() != before {
				t.Fatalf("%s: query left the service", outcome)
			}
			b.check(`SELECT lookups->0->>'outcome'='` + outcome + `' FROM analyses WHERE round=1`)
			b.agent.send = reply(analysis.Completed, askMore)
			b.work("w", time.Minute)
			if got := b.agent.packets[1].AllowedLookups; got == nil || len(got) != 0 {
				t.Fatalf("%s: next round allows %v", outcome, got)
			}
			b.check(`SELECT state='failed' AND reason='lookup_not_allowed' FROM analyses WHERE round=2`)
			b.idle()
		}
	})
}

func TestWithdrawnLocationIsRemovedFromResult(t *testing.T) {
	b := newBench(t, analysis.ModeLLM)
	dir := t.TempDir()
	adapter := filepath.Join(dir, "adapter")
	commit := strings.Repeat("a", 40)
	script := `#!/bin/sh
input=$(cat)
if [ -e "$1" ]; then echo '{"references":[],"gaps":[]}'; exit; fi
id=$(printf %s "$input" | sed 's/.*"id":"\([^"]*\)".*/\1/')
service=$(printf %s "$input" | sed 's/.*"service":"\([^"]*\)".*/\1/')
cat <<END
{"references":[
 {"event":"$id","summary":"版本","basis":"部署","deployment":{"status":"complete","commit":"` + commit + `","startedAt":"2026-01-01T00:00:00Z"}},
 {"event":"$id","summary":"位置","basis":"堆疊符號","location":{"service":"$service","commit":"` + commit + `","snapshotRef":"dogstack:$service:` + commit + `","digest":"sha256:` + strings.Repeat("b", 64) + `","file":"a.go","line":1,"symbol":"Run"}}],"gaps":[]}
END
`
	if err := os.WriteFile(adapter, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	withdrawn := filepath.Join(dir, "withdrawn")
	t.Setenv("CHARLOTTE_KNOWLEDGE_ADAPTER", adapter)
	t.Setenv("CHARLOTTE_KNOWLEDGE_CONFIG", withdrawn)
	b.work("w", time.Minute)
	b.agent.send = func(context.Context, int) (analysis.Receipt, error) {
		if err := os.WriteFile(withdrawn, nil, 0o600); err != nil {
			t.Error(err)
		}
		raw := strings.Replace(conclude, `"hypotheses":[]`, `"hypotheses":[{"cause":"程式拋錯","suspectedSystem":"SVC-A","confidence":"高","basis":"位置","support":["E1","L1"],"against":[]}]`, 1)
		return analysis.Receipt{State: analysis.Completed, Raw: json.RawMessage(raw)}, nil
	}
	b.work("w", time.Minute)
	if len(b.agent.packets[0].Locations) != 1 {
		t.Fatal("location missing from packet")
	}
	b.check(`SELECT state='completed' AND jsonb_array_length(result->'facts')=1 AND jsonb_array_length(result->'hypotheses')=0 FROM analyses`)
}
