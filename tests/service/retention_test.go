//go:build integration

package service

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"charlotte/internal/analysis"
	"charlotte/internal/retention"

	"github.com/jackc/pgx/v5"
)

type retentionLab struct {
	knowledgeLab
	dir string
}

func newRetentionLab(t *testing.T) retentionLab {
	t.Helper()
	embed := &embedDouble{}
	embed.serve(t)
	var grants []retention.Grant
	for _, category := range retention.Categories {
		grants = append(grants, retention.Grant{TenantID: t.Name(), Category: category, MinDays: 1, MaxDays: 365})
	}
	raw, err := json.Marshal(grants)
	must(t, err)
	t.Setenv("CHARLOTTE_RETENTION", string(raw))
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	raw, err = json.Marshal(map[string]string{"store": "file", "path": dir, "scanner": "format-only"})
	must(t, err)
	t.Setenv("CHARLOTTE_ATTACHMENTS", string(raw))
	portal, gateway := failedSubmit()
	portal.docs[0]["message"] = logText
	agent := &agentDouble{mode: analysis.ModeLLM}
	lab := retentionLab{newKnowledgeLab(t, []*logDouble{portal, gateway}, agent), dir}
	lab.use(agent)
	return lab
}

func (lab retentionLab) exec(sql string, args ...any) {
	lab.t.Helper()
	_, err := lab.db.Exec(lab.t.Context(), sql, args...)
	must(lab.t, err)
}

func (lab retentionLab) count(sql string, args ...any) (n int) {
	lab.t.Helper()
	must(lab.t, lab.db.QueryRow(lab.t.Context(), sql, args...).Scan(&n))
	return n
}

// purge makes the hourly job due and waits until it has no batch left.
func (lab retentionLab) purge() {
	lab.t.Helper()
	var generation int
	eventually(lab.t, func() bool {
		err := lab.db.QueryRow(lab.t.Context(), `UPDATE jobs SET run_at=now() WHERE kind='purge_expired' AND tenant_id=$1 AND status='pending'
 RETURNING generation`, lab.t.Name()).Scan(&generation)
		return err == nil
	})
	eventually(lab.t, func() bool {
		return lab.count(`SELECT count(*) FROM jobs WHERE kind='purge_expired' AND tenant_id=$1 AND status='pending'
 AND generation>$2 AND run_at>now()+interval '10 seconds'`, lab.t.Name(), generation) == 1
	})
}

// keep replaces every period. Days are set apart from the 100 that age applies.
func (lab retentionLab) keep(categories ...string) {
	lab.t.Helper()
	days := map[string]int{}
	for _, c := range categories {
		days[c] = 30
	}
	lab.settings(map[string]any{"retentionDays": days})
}

func (lab retentionLab) age() {
	lab.t.Helper()
	for table, column := range map[string]string{"drafts": "updated_at", "attachments": "created_at", "case_files": "updated_at",
		"operation_keys": "created_at", "audit_events": "occurred_at"} {
		lab.exec(fmt.Sprintf("UPDATE %s SET %s=now()-interval '100 days'", table, column))
	}
}

// found searches every column that can hold text, in any table of this schema.
func (lab retentionLab) found(needle string) []string {
	lab.t.Helper()
	rows, err := lab.db.Query(lab.t.Context(), `SELECT table_name,column_name FROM information_schema.columns
 JOIN information_schema.tables USING(table_schema,table_name)
 WHERE table_schema=current_schema() AND table_type='BASE TABLE' AND data_type IN ('text','jsonb','json','ARRAY','character varying','USER-DEFINED')
 ORDER BY 1,2`)
	must(lab.t, err)
	columns, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ Table, Column string }])
	must(lab.t, err)
	if len(columns) < 80 {
		lab.t.Fatalf("searched only %d columns", len(columns))
	}
	places := []string{}
	for _, c := range columns {
		name := pgx.Identifier{c.Table, c.Column}.Sanitize()
		if lab.count(fmt.Sprintf("SELECT count(*) FROM %s WHERE strpos(%s::text,$1)>0", pgx.Identifier{c.Table}.Sanitize(), name), needle) > 0 {
			places = append(places, c.Table+"."+c.Column)
		}
	}
	return places
}

func (lab retentionLab) gone(needles ...string) {
	lab.t.Helper()
	for _, needle := range needles {
		if places := lab.found(needle); len(places) > 0 {
			lab.t.Errorf("%q is still in %v", needle, places)
		}
	}
}

func (lab retentionLab) stored() int {
	lab.t.Helper()
	entries, err := os.ReadDir(lab.dir)
	must(lab.t, err)
	return len(entries)
}

func (lab retentionLab) cleared(category, resource string) int {
	lab.t.Helper()
	return lab.count(`SELECT count(*) FROM audit_events WHERE tenant_id=$1 AND action=$2 AND result='success' AND resource_id=$3
 AND principal_id IS NULL`, lab.t.Name(), "retention:"+category, resource)
}

// timeline reads a revision the way an agent does.
func (lab retentionLab) agentTimeline(c analysisCase) (mcpReply, string) {
	lab.t.Helper()
	raw := rand.Text()
	lab.exec(`INSERT INTO access_tokens(digest,tenant_id,member_id,version,scopes,expires_at)
 SELECT sha256($1::text::bytea),tenant_id,id,version,ARRAY['mcp:read','cases:read','evidence:read'],now()+interval '1 hour'
 FROM memberships WHERE tenant_id=$2 AND id='dev'`, raw, lab.t.Name())
	v, body := mcpAgent{lab.t, lab.base, raw}.call("case_timeline", 200, "caseId", strings.TrimPrefix(c.path, "/cases/"), "runId", c.runID)
	if v.Result.IsError {
		lab.t.Fatalf("agent timeline: %s", body)
	}
	return v, body
}

const (
	logText     = "日誌原文標記"
	draftText   = "草稿原文標記"
	reportText  = "報案原文標記"
	contactText = "reporter@example.test"
	replyText   = "已回覆處理結果"
	fileText    = "附件原文標記"
	fileTitle   = "檔名原文標記.txt"
)

func TestC35(t *testing.T) {
	lab := newRetentionLab(t)
	alice, dev, rita := lab.alice, lab.dev, lab.rita
	lab.settings(map[string]any{"knowledgeRef": "small"})

	// One case that carries every kind of content, from a draft to a shared article.
	draft := alice.request("POST", "/drafts", 201, map[string]string{"description": draftText, "contact": contactText}, "Idempotency-Key", "draft").ID
	var file attachmentView
	alice.caseJSON(uploadRequest(alice, "upload", "draftId", draft, fileTitle, fileText+"\n錯誤碼 E7788\n"), &file, 201)
	eventually(t, func() bool {
		alice.caseJSON(alice.caseRequest("/attachments/"+file.ID, "", "", nil), &file, 200)
		return file.State == "available"
	})
	var ticket ticketView
	alice.caseJSON(recognizeRequest(alice, file.ID, "recognize", "ocr", false, ""), &ticket, 202)
	eventually(t, func() bool {
		alice.caseJSON(alice.caseRequest("/jobs/"+ticket.ID, "", "", nil), &ticket, 200)
		return ticket.State == "completed"
	})
	var d caseDetail
	alice.caseJSON(alice.caseRequest("/cases", "intake", "", map[string]any{"description": reportText, "systemId": "portal", "contact": contactText,
		"draftId": draft, "attachmentIds": []string{file.ID}, "clues": map[string]string{"traceId": traceA, "occurredAt": analysisTime}}), &d, 201)
	target, id := analysisCase{"/cases/" + d.Record.ID, d.Record.RunID}, d.Record.ID
	lab.idle()
	lab.resolve(id)
	shared := alice.propose("shared", proposal(id, "核准案例", "送出申請失敗", "*"))
	shared = rita.review("approve-shared", shared, "approve", 200)
	recalled := alice.propose("recalled", proposal(id, "撤回案例標記", "送出申請失敗", "*"))
	recalled = rita.review("approve-recalled", recalled, "approve", 200)
	lab.embedded(embedRef(t, lab), 2)
	incident := linkIncident(t, dev, []string{id})
	repair := dev.caseRequest("/incidents/"+incident.ID, "repair", incident.tag(), map[string]string{"status": "fixed", "progress": "已修復"})
	repair.Method = http.MethodPatch
	dev.caseJSON(repair, nil, 200)
	incidentAction(t, alice, alice.readCase(target.path), "close", "已確認恢復", "closed")
	before := lab.read(dev, target)
	before.timeline(t, 3)
	if before.Analysis == nil || lab.stored() != 1 {
		t.Fatalf("incomplete start: analysis %v, %d files", before.Analysis, lab.stored())
	}
	lab.age()

	// Old as everything is, nothing goes while no period is set.
	needles := []string{logText, draftText, reportText, contactText, replyText, fileText, fileTitle, "E7788", causeEntry, "撤回案例標記", traceA}
	places := map[string][]string{}
	for _, needle := range needles {
		if places[needle] = lab.found(needle); len(places[needle]) == 0 && needle != fileText {
			t.Fatalf("%q was never stored", needle)
		}
	}
	lab.purge()
	for _, needle := range needles {
		if got := lab.found(needle); !slices.Equal(got, places[needle]) {
			t.Errorf("without a period %q moved from %v to %v", needle, places[needle], got)
		}
	}
	if n := lab.count("SELECT count(*) FROM audit_events WHERE action LIKE 'retention:%'"); n != 0 || lab.stored() != 1 {
		t.Fatalf("without a period: %d purges, %d files", n, lab.stored())
	}

	// The attachment goes first. A failing store delays only the file itself.
	must(t, os.Chmod(lab.dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(lab.dir, 0o700) })
	lab.keep("attachment", "contact")
	alice.refused(alice.caseRequest("/attachments/"+file.ID+"/content", "", "", nil), 410, "expired")
	if res := body(t, alice, target.path); strings.Contains(res, contactText) {
		t.Error("expired contact shown before the purge")
	}
	lab.purge()
	lab.gone(contactText)
	if n := lab.count("SELECT count(*) FROM attachments WHERE state='expired' AND purged_at IS NULL"); n != 1 || lab.stored() != 1 || lab.cleared("attachment", file.ID) != 0 {
		t.Fatalf("failed deletion: %d waiting, %d files", n, lab.stored())
	}
	must(t, os.Chmod(lab.dir, 0o700))
	lab.purge()
	lab.gone(fileText, fileTitle, "E7788")
	if n := lab.count("SELECT count(*) FROM attachments WHERE purged_at IS NOT NULL"); n != 1 || lab.stored() != 0 || lab.cleared("attachment", file.ID) != 1 {
		t.Fatalf("retried deletion: %d purged, %d files", n, lab.stored())
	}
	if raw := body(t, alice, target.path); !strings.Contains(raw, `"name":"已清除","nameCode":"file_purged"`) {
		t.Fatalf("purged name: %s", raw)
	}
	lab.read(dev, target).timeline(t, 3)
	if r := lab.read(dev, target); len(r.causes()) == 0 || !strings.Contains(body(t, alice, target.path), reportText) {
		t.Fatal("the case or its analysis went with the attachment")
	}

	// Without the analysis the timeline remains, before and after the purge.
	withoutAnalysis := func(when string) {
		t.Helper()
		r := lab.read(dev, target)
		r.timeline(t, 3)
		r.state(t, "completed")
		v, _ := lab.agentTimeline(target)
		if r.Analysis != nil || strings.Contains(r.raw, causeEntry) || !strings.Contains(r.NextStep, "已過保存期限") ||
			!strings.Contains(r.Assessment.Summary, "已確認符合線索的操作") || len(v.evidence(t)) != len(r.Evidence) {
			t.Errorf("%s: %s", when, r.raw)
		}
	}
	lab.keep("analysis")
	withoutAnalysis("analysis expired")
	if len(lab.found(causeEntry)) == 0 {
		t.Fatal("purged before the job ran")
	}
	lab.purge()
	withoutAnalysis("analysis purged")
	lab.gone(causeEntry)

	withoutEvidence := func(when string) {
		t.Helper()
		for _, c := range []client{dev, alice} {
			r := lab.read(c, target)
			if len(r.Evidence)+len(r.Candidates)+len(r.Coverage) != 0 || r.Run.Progress != "completed" || !strings.Contains(r.NextStep, "已過保存期限") {
				t.Errorf("%s: %s", when, r.raw)
			}
			excludes(t, when, r.raw, logText, traceA)
		}
		v, raw := lab.agentTimeline(target)
		if len(v.evidence(t)) != 0 || !strings.Contains(raw, "已過保存期限") {
			t.Errorf("%s, agent: %s", when, raw)
		}
	}
	lab.keep("evidence")
	withoutEvidence("evidence expired")
	lab.purge()
	withoutEvidence("evidence purged")
	lab.gone(logText, "req-alpha", "call-1")
	if got := lab.found(traceA); slices.ContainsFunc(got, func(p string) bool {
		return !strings.HasPrefix(p, "case_files.") && !strings.HasPrefix(p, "operation_keys.")
	}) {
		t.Errorf("trace outside the case itself: %v", got)
	}

	// A withdrawn article is hidden at once and purged later, with its vector.
	recalled = rita.review("withdraw", recalled, "withdraw", 200)
	same(t, "after withdrawal", alice.search("送出申請失敗"), "核准案例")
	lab.exec("UPDATE articles SET reviewed_at=now()-interval '100 days' WHERE id=$1", recalled.ID)
	lab.keep("knowledge")
	lab.purge()
	lab.gone("撤回案例標記")
	if lab.cleared("knowledge", recalled.ID) != 1 || lab.count("SELECT count(*) FROM article_events WHERE article_id=$1", recalled.ID) != 0 {
		t.Error("withdrawn article left traces")
	}

	// The whole case goes. What was shared from it stays searchable.
	lab.keep("case")
	for _, path := range []string{target.path, target.path + "/investigations", target.path + "/investigations/" + target.runID, "/attachments/" + file.ID} {
		alice.request("GET", path, 404, nil)
	}
	if list := alice.request("GET", "/cases", 200, nil); len(list.Items) != 0 {
		t.Fatalf("expired case listed: %+v", list.Items)
	}
	lab.purge()
	lab.gone(needles...)
	for _, table := range []string{"case_files", "case_events", "case_replies", "investigations", "investigation_queries", "analyses",
		"attachments", "recognitions", "notifications", "deliveries", "incident_cases"} {
		if n := lab.count("SELECT count(*) FROM " + table); n != 0 {
			t.Errorf("%d rows left in %s", n, table)
		}
	}
	same(t, "literal", alice.search("送出申請失敗"), "核准案例")
	same(t, "by meaning", alice.search("遞交"), "核准案例")
	titles, _, _ := lab.history("alice", "送出申請失敗")
	same(t, "agent", titles, "核准案例")
	if _, items := alice.articles("status=approved"); len(items) != 1 || items[0].ID != shared.ID || items[0].CaseID != "" {
		t.Errorf("shared article: %+v", items)
	}

	// The trail names what was cleared and by which rule.
	trail := pages[struct{ Action, ResourceID, ActorID, Result string }](lab.admin, "/audit", 200, url.Values{"resourceId": {id}})
	var actions []string
	for _, e := range trail {
		if strings.HasPrefix(e.Action, "retention:") && e.ActorID == "" && e.Result == "success" {
			actions = append(actions, e.Action)
		}
	}
	slices.Sort(actions)
	same(t, "audit trail", actions, "retention:analysis", "retention:case", "retention:contact", "retention:evidence")
	lab.age()
	lab.keep("audit")
	lab.exec("UPDATE audit_events SET occurred_at=now() WHERE action='PATCH /api/v1/settings'")
	lab.purge()
	lab.purge()
	if n := lab.count("SELECT count(*) FROM audit_events WHERE action<>'PATCH /api/v1/settings'"); n != 1 {
		t.Errorf("%d audit entries left, want only the purge itself", n)
	}
}

func embedRef(t *testing.T, lab retentionLab) string {
	t.Helper()
	var ref string
	eventually(t, func() bool {
		return lab.db.QueryRow(t.Context(), "SELECT embedding_ref FROM articles WHERE embedding_ref IS NOT NULL LIMIT 1").Scan(&ref) == nil
	})
	return ref
}

func body(t *testing.T, c client, path string) string {
	t.Helper()
	res, err := c.http.Do(c.caseRequest(path, "", "", nil))
	must(t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	must(t, err)
	if res.StatusCode != 200 {
		t.Fatalf("GET %s: %d", path, res.StatusCode)
	}
	return string(raw)
}

func TestRetentionBatchesAndApproval(t *testing.T) {
	lab := newRetentionLab(t)
	alice := lab.alice
	// Discarding a draft leaves only its receipt, which repeats the text.
	discarded := alice.request("POST", "/drafts", 201, map[string]string{"description": draftText}, "Idempotency-Key", "discarded")
	alice.request("DELETE", "/drafts/"+discarded.ID, 204, nil, "Idempotency-Key", "discard", "If-Match", `"1"`)
	const drafts = 450
	lab.exec(`INSERT INTO drafts(tenant_id,principal_id,input) SELECT $1,$2,'{}' FROM generate_series(1,$3)`, t.Name(), t.Name()+"-alice", drafts)
	lab.age()
	recent := alice.request("POST", "/drafts", 201, map[string]string{"description": "仍在填寫"}, "Idempotency-Key", "recent")

	// Settings saved under an approval that the deployment has since withdrawn.
	lab.exec(`UPDATE case_policies SET settings=jsonb_set(settings,'{retentionDays}','{"draft":3000}')`)
	lab.exec("UPDATE drafts SET updated_at=now()-interval '4000 days' WHERE input='{}'")
	lab.purge()
	lab.purge()
	if n := lab.count("SELECT count(*) FROM drafts"); n != drafts+1 {
		t.Fatalf("%d drafts left without approval", n)
	}
	if n := lab.count("SELECT count(*) FROM audit_events WHERE action='retention:draft' AND result='denied'"); n != 1 {
		t.Errorf("withdrawn approval recorded %d times", n)
	}

	// Several batches finish in one go, each deletion on record.
	lab.keep("draft")
	lab.purge()
	lab.gone(draftText)
	if n := lab.count("SELECT count(*) FROM drafts"); n != 1 {
		t.Errorf("%d drafts left", n)
	}
	alice.request("GET", "/drafts/"+recent.ID, 200, nil)
	if n := lab.count("SELECT count(DISTINCT resource_id) FROM audit_events WHERE action='retention:draft' AND result='success'"); n != drafts+1 {
		t.Errorf("%d drafts on record, want %d", n, drafts+1)
	}
}

// Reopening after the purge must neither lose the clues of the case nor refill
// its query budget. Unfinished rounds end with the content they worked on.
func TestRetentionThenReopen(t *testing.T) {
	lab := newRetentionLab(t)
	alice := lab.alice
	target := lab.openFailed()
	open := lab.openFailed()
	lab.idle()
	id := strings.TrimPrefix(target.path, "/cases/")
	calls := func() int {
		return lab.count("SELECT (report->>'Calls')::int FROM investigations WHERE id=$1", target.runID)
	}
	spent := calls()
	lab.resolve(id)
	incidentAction(t, alice, alice.readCase(target.path), "close", "已確認恢復", "closed")
	lab.exec("UPDATE investigations SET progress='verifying' WHERE id=$1", target.runID)
	lab.exec("UPDATE analyses SET state='running',finished_at=NULL WHERE run_id=$1", target.runID)
	lab.age()
	lab.settings(map[string]any{"retentionDays": map[string]int{"evidence": 30, "analysis": 30, "case": 200}})
	lab.purge()
	if r := lab.read(lab.dev, open); r.Analysis == nil || len(r.Evidence) == 0 {
		t.Fatal("an open case lost its evidence")
	}
	if r := lab.read(lab.dev, target); r.Run.Progress != "completed" || r.ProviderState != "cancelled" || calls() != spent || spent == 0 {
		t.Fatalf("after the purge: %+v, calls %d of %d", r.Run, calls(), spent)
	}
	d := incidentAction(t, alice, alice.readCase(target.path), "reopen", "再次發生", "working")
	var next chainRef
	alice.caseJSON(alice.caseRequest(target.path+"/investigations", "again", d.tag(), map[string]any{
		"reason": "重新調查", "previousRunId": target.runID}), &next, 202)
	target.runID = next.ID
	eventually(t, func() bool { return lab.read(lab.dev, target).Run.Progress == "completed" })
	lab.read(lab.dev, target).timeline(t, 3)
	if calls() <= spent {
		t.Errorf("budget was refilled: %d calls after %d", calls(), spent)
	}
}
