//go:build integration

package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charlotte/internal/sla"
)

// A full batch must finish well within the worker's lease, however many answers
// a tenant has stored. Matching each one as text took over five seconds here.
func TestReceiptsAtVolume(t *testing.T) {
	lab := newRetentionLab(t)
	const stored, drafts = 20000, 200
	principal := t.Name() + "-alice"
	receipt := `jsonb_build_object('Status',200,'Data',jsonb_build_object('record',jsonb_build_object('id',%),'intake',jsonb_build_object('description',repeat('合成內容',300))))`
	insert := func(prefix, id string, n int) {
		lab.exec(`INSERT INTO operation_keys(tenant_id,principal_id,operation,key,request_hash,result)
 SELECT $1,$2,'POST /api/v1/cases',$3||n,'\x00',`+strings.Replace(receipt, "%", id, 1)+` FROM generate_series(1,$4) n`, t.Name(), principal, prefix, n)
	}
	insert("other-", "'case-'||n", stored)
	// A dot is part of the identifier, and a longer one is another resource.
	insert("old-", "'old.'||n", drafts)
	insert("dash-", "'old-'||n", drafts)
	insert("long-", "'old.'||n||'.x'", drafts)
	lab.exec(`INSERT INTO drafts(tenant_id,principal_id,id,input,updated_at) SELECT $1,$2,'old.'||n,'{}',now()-interval '100 days' FROM generate_series(1,$3) n`,
		t.Name(), principal, drafts)
	lab.exec("ANALYZE operation_keys")
	lab.keep("draft")
	started := time.Now()
	lab.purge()
	if took := time.Since(started); took > 10*time.Second {
		t.Errorf("purge took %s", took)
	}
	for prefix, want := range map[string]int{"old-": 0, "dash-": drafts, "long-": drafts, "other-": stored} {
		if n := lab.count("SELECT count(*) FROM operation_keys WHERE starts_with(key,$1)", prefix); n != want {
			t.Errorf("%d receipts left for %s, want %d", n, prefix, want)
		}
	}
	rows, err := lab.db.Query(t.Context(), "EXPLAIN DELETE FROM operation_keys WHERE tenant_id=$1 AND receipt_strings(result) && $2", t.Name(), []string{"old.1", "old.2"})
	must(t, err)
	var plan strings.Builder
	for rows.Next() {
		var line string
		must(t, rows.Scan(&line))
		plan.WriteString(line + "\n")
	}
	must(t, rows.Err())
	if !strings.Contains(plan.String(), "operation_keys_strings") {
		t.Errorf("receipts are not found by index:\n%s", plan.String())
	}
}

func TestProposalExpiry(t *testing.T) {
	lab := newRetentionLab(t)
	id := lab.solved("合成待審")
	old := lab.alice.propose("old", proposal(id, "過期提案標記", "合成症狀", "desk"))
	fresh := lab.alice.propose("fresh", proposal(id, "待審提案", "合成症狀", "desk"))
	reviewed := lab.alice.propose("reviewed", proposal(id, "已審提案", "合成症狀", "desk"))
	lab.rita.review("approve", reviewed, "approve", 200)
	lab.exec("UPDATE articles SET created_at=now()-interval '100 days' WHERE id=ANY($1)", []string{old.ID, reviewed.ID})
	expiry := func(id string) *time.Time {
		t.Helper()
		var v struct{ ExpiresAt *time.Time }
		lab.rita.caseJSON(lab.rita.caseRequest("/knowledge/"+id, "", "", nil), &v, 200)
		return v.ExpiresAt
	}

	// The period for reviewed articles says nothing about proposals.
	lab.keep("knowledge")
	lab.purge()
	if expiry(old.ID) != nil {
		t.Error("a proposal expires without a period")
	}

	lab.keep("proposal")
	lab.rita.request("GET", "/knowledge/"+old.ID, 404, nil)
	lab.rita.review("late", old, "approve", 404)
	if at := expiry(fresh.ID); at == nil || time.Until(*at).Round(24*time.Hour) != 30*24*time.Hour {
		t.Errorf("fresh proposal expires at %v", at)
	}
	if expiry(reviewed.ID) != nil {
		t.Error("a reviewed article has a review deadline")
	}
	lab.purge()
	lab.gone("過期提案標記")
	if lab.cleared("proposal", old.ID) != 1 || lab.count("SELECT count(*) FROM articles") != 2 {
		t.Error("purge did not remove exactly the expired proposal")
	}
}

func TestAttachmentRemoval(t *testing.T) {
	t.Parallel()
	lab := newAttachmentLab(t, "all", "format-only")
	remove := func(c client, id, key string) *http.Request {
		req := c.caseRequest("/attachments/"+id, key, "", nil)
		req.Method = http.MethodDelete
		return req
	}
	draft := lab.draft(lab.alice)
	a := lab.ready(lab.alice, "draftId", draft, "mistake.txt", sampleText)
	kept := lab.ready(lab.alice, "draftId", draft, "kept.txt", sampleText+"\n")

	// Results stay available, newest first, to those who may read the file.
	var listed struct {
		Items []struct {
			ticketView
			Method    string
			CreatedAt time.Time
		}
	}
	first := lab.recognize(lab.alice, a.ID, "ocr", false)
	lab.finished(lab.alice, first)
	second := lab.recognize(lab.alice, a.ID, "ocr", false)
	lab.finished(lab.alice, second)
	path := "/attachments/" + a.ID + "/recognitions"
	lab.alice.caseJSON(lab.alice.caseRequest(path, "", "", nil), &listed, 200)
	if len(listed.Items) != 2 || listed.Items[0].ID != second || listed.Items[1].ID != first || listed.Items[0].Clues == nil ||
		listed.Items[0].Clues.TracePrefix != "d4e5f6" || listed.Items[0].Method != "ocr" || listed.Items[0].CreatedAt.IsZero() {
		t.Fatalf("results: %+v", listed.Items)
	}
	lab.problem(lab.bob, lab.bob.caseRequest(path, "", "", nil), 404, "not_found")
	lab.problem(lab.bob, remove(lab.bob, a.ID, "bob"), 404, "not_found")

	lab.alice.caseJSON(remove(lab.alice, a.ID, "gone"), nil, 204)
	lab.alice.caseJSON(remove(lab.alice, a.ID, "gone"), nil, 204)
	lab.problem(lab.alice, remove(lab.alice, a.ID, "again"), 404, "not_found")
	for _, p := range []string{"/attachments/" + a.ID, path, "/attachments/" + a.ID + "/content", "/jobs/" + first} {
		lab.problem(lab.alice, lab.alice.caseRequest(p, "", "", nil), 404, "not_found")
	}
	lab.problem(lab.alice, lab.alice.caseRequest("/cases", rand.Text(), "", map[string]any{
		"description": "附檔", "draftId": draft, "attachmentIds": []string{a.ID}}), 422, "unknown_attachment")
	var d caseDetail
	lab.alice.caseJSON(lab.alice.caseRequest("/cases", rand.Text(), "", map[string]any{
		"description": "附檔", "draftId": draft, "attachmentIds": []string{kept.ID}}), &d, 201)

	// On a case others may read it, but only its uploader or a lead may delete it.
	id := d.Record.ID
	lab.problem(lab.bob, remove(lab.bob, kept.ID, "bob"), 403, "forbidden")
	lab.problem(lab.eve, remove(lab.eve, kept.ID, "eve"), 404, "not_found")
	mine := lab.ready(lab.bob, "caseId", id, "bob.txt", sampleText+"\n\n")
	other := lab.ready(lab.bob, "caseId", id, "lead.txt", sampleText+"\n\n\n")
	lab.bob.caseJSON(remove(lab.bob, mine.ID, "own"), nil, 204)
	lab.alice.caseJSON(remove(lab.alice, other.ID, "lead"), nil, 204)
	lab.exec("UPDATE case_files SET status='closed' WHERE id=$1", id)
	lab.problem(lab.alice, remove(lab.alice, kept.ID, "closed"), 409, "case_closed")
	if n := lab.count("SELECT count(*) FROM audit_events WHERE action='DELETE /api/v1/attachments/{id}' AND result='success'"); n != 3 {
		t.Errorf("%d deletions on record, want 3", n)
	}

	// The next purge removes the files and what was read from them.
	lab.exec("UPDATE jobs SET run_at=now() WHERE kind='purge_expired' AND tenant_id=$1", t.Name())
	eventually(t, func() bool { return lab.count("SELECT count(*) FROM attachments WHERE purged_at IS NOT NULL") == 3 })
	if lab.files() != 1 || lab.count("SELECT count(*) FROM recognitions WHERE clues IS NOT NULL") != 0 ||
		lab.count("SELECT count(*) FROM operation_keys WHERE result::text LIKE '%mistake.txt%'") != 0 {
		t.Error("the deleted attachments left content behind")
	}
}

// The site's calendar decides where a day starts, not the reader's.
// A process killed between storing a file and recording it leaves the file
// behind. The purge follows the row committed beforehand.
func TestInterruptedUpload(t *testing.T) {
	t.Parallel()
	lab := newAttachmentLab(t, "all", "format-only")
	draft := lab.draft(lab.alice)
	kept := lab.ready(lab.alice, "draftId", draft, "kept.txt", sampleText)
	pending := func() int { return lab.count("SELECT count(*) FROM pending_uploads") }
	if n := pending(); n != 0 {
		t.Fatalf("%d finished uploads still pending", n)
	}
	upload := func(key, name string) {
		t.Helper()
		// A temporary file has another name and is only cleared by its age.
		stored := func() int {
			names, err := filepath.Glob(filepath.Join(lab.dir, "[0-9a-f]*"))
			must(t, err)
			return len(names)
		}
		before := stored()
		tx, err := lab.db.Begin(t.Context())
		must(t, err)
		defer tx.Rollback(context.Background())
		_, err = tx.Exec(t.Context(), "LOCK TABLE attachments IN SHARE ROW EXCLUSIVE MODE")
		must(t, err)
		done := make(chan struct{})
		req := uploadRequest(lab.alice, key, "draftId", draft, name, name)
		go func() {
			defer close(done)
			if res, err := lab.alice.http.Do(req); err == nil {
				res.Body.Close()
			}
		}()
		eventually(t, func() bool { return stored() == before+1 })
		must(t, lab.server.Process.Kill())
		_ = lab.server.Wait()
		<-done
		must(t, tx.Rollback(t.Context()))
		lab.exec("UPDATE jobs SET lease_until=now()-interval '1 second' WHERE status='running'")
		lab.base, lab.server = lab.start("all")
		lab.alice = lab.login("alice")
	}
	upload("lost", "lost.txt")
	upload("retried", "retried.txt")
	if pending() != 2 || lab.files() != 3 || lab.count("SELECT count(*) FROM attachments") != 1 {
		t.Fatalf("%d pending and %d files", pending(), lab.files())
	}
	purge := func() {
		t.Helper()
		var generation int
		eventually(t, func() bool {
			return lab.db.QueryRow(t.Context(), `UPDATE jobs SET run_at=now() WHERE kind='purge_expired' AND tenant_id=$1 AND status='pending'
 RETURNING generation`, t.Name()).Scan(&generation) == nil
		})
		eventually(t, func() bool {
			return lab.count("SELECT count(*) FROM jobs WHERE kind='purge_expired' AND tenant_id=$1 AND status='pending' AND generation>$2", t.Name(), generation) == 1
		})
	}
	// An upload may still be running, so a recent one stays.
	purge()
	if pending() != 2 || lab.files() != 3 {
		t.Fatalf("purged a recent upload: %d pending, %d files", pending(), lab.files())
	}
	lab.alice.caseJSON(uploadRequest(lab.alice, "retried", "draftId", draft, "retried.txt", "retried.txt"), nil, 201)
	// A row may also outlive a file that is in use.
	lab.exec("INSERT INTO pending_uploads(tenant_id,store_key) SELECT tenant_id,store_key FROM attachments WHERE id=$1", kept.ID)
	lab.exec("UPDATE pending_uploads SET started_at=now()-interval '2 hours'")
	purge()
	if pending() != 0 || lab.files() != 2 {
		t.Fatalf("%d pending and %d files after the purge", pending(), lab.files())
	}
	if body(t, lab.alice, "/attachments/"+kept.ID+"/content") != sampleText {
		t.Error("the purge touched a recorded file")
	}
}

func TestRecognitionProviders(t *testing.T) {
	t.Parallel()
	lab := newAttachmentLab(t, "all", "format-only")
	draft := lab.draft(lab.alice)
	list := func(name, content string) string {
		a := lab.ready(lab.alice, "draftId", draft, name, content)
		return body(t, lab.alice, "/attachments/"+a.ID+"/recognitions")
	}
	if got := list("screen.png", samplePNG(t)); !strings.Contains(got,
		`"providers":[{"id":"reader","method":"ocr","external":false},{"id":"vision","method":"multimodal","external":true}]`) {
		t.Errorf("image: %s", got)
	}
	if got := list("log.txt", sampleText); !strings.Contains(got, `"providers":[]`) {
		t.Errorf("text is read here: %s", got)
	}
}

func TestMetricDates(t *testing.T) {
	base, password := setupCases(t)
	db := database(t)
	alice, admin := caseBrowser(t, base, password, "alice"), caseBrowser(t, base, password, "admin")
	calendar := sla.Default()
	calendar.TimeZone = "Pacific/Kiritimati" // Fourteen hours ahead of UTC.
	admin.patchSettings("calendar", `"0"`, map[string]any{"calendar": calendar}, 200)
	zone, err := time.LoadLocation(calendar.TimeZone)
	must(t, err)
	y, m, d := time.Now().In(zone).Date()
	midnight := func(offset int) time.Time { return time.Date(y, m, d+offset, 0, 0, 0, 0, zone) }
	for key, at := range map[string]time.Time{"before": midnight(-1).Add(-time.Second), "first": midnight(-1), "last": midnight(0).Add(-time.Second), "today": midnight(0)} {
		var c caseDetail
		alice.caseJSON(alice.caseRequest("/cases", key, "", map[string]string{"description": key}), &c, 201)
		_, err := db.Exec(t.Context(), "UPDATE case_files SET received_at=$2 WHERE id=$1", c.Record.ID, at)
		must(t, err)
	}
	date := func(offset int) string { return midnight(offset).Format(time.DateOnly) }
	for query, want := range map[string]int{"from=" + date(-1) + "&to=" + date(0): 2, "days=1": 1, "days=2": 3, "days=3": 4, "from=" + date(0): 1} {
		filters, err := url.ParseQuery(query)
		must(t, err)
		if _, details := checkMetrics(t, alice, filters); len(details) != want {
			t.Errorf("%s: %d cases, want %d", query, len(details), want)
		}
	}
	var page struct {
		From, To time.Time
		TimeZone string
	}
	must(t, json.Unmarshal([]byte(body(t, alice, "/metrics?days=2")), &page))
	if page.TimeZone != calendar.TimeZone || !page.From.Equal(midnight(-1)) || time.Since(page.To).Abs() > time.Minute {
		t.Errorf("range: %+v", page)
	}
	for _, query := range []string{"days=0", "days=367", "days=x", "days=2&from=" + date(-1), "from=2026-02-30", "from=" + date(0) + "&to=" + date(0)} {
		alice.request("GET", "/metrics?"+query, 400, nil)
	}
	alice.request("GET", "/metrics?from=2024-01-01&to=2025-01-01", 200, nil)
	alice.request("GET", "/metrics?from=2024-01-01&to=2025-01-02", 400, nil)
}

func TestCaseSearch(t *testing.T) {
	base, password := setupCases(t)
	alice, eve := caseBrowser(t, base, password, "alice"), caseBrowser(t, base, password, "eve")
	open := func(key string, body map[string]any) string {
		var d caseDetail
		alice.caseJSON(alice.caseRequest("/cases", key, "", body), &d, 201)
		return d.Record.ID
	}
	full := open("full", map[string]any{"description": "完整", "clues": map[string]string{"traceId": "ab12cd34ef567890", "errorCode": "E-4711"}})
	prefix := open("prefix", map[string]any{"description": "前綴", "clues": map[string]string{"tracePrefix": "ab12cd"}})
	portal := open("portal", map[string]any{"description": "僅系統", "systemId": "portal", "contact": "synthetic-contact"})
	later := open("later", map[string]any{"description": "後補"})
	d := alice.readCase("/cases/" + later)
	alice.caseJSON(alice.caseRequest("/cases/"+later+"/investigations", "supplement", d.tag(), map[string]any{
		"reason": "補充", "clues": map[string]string{"errorCode": "E-9000"}}), nil, 202)
	for query, want := range map[string][]string{
		"AB12CD": {prefix, full}, "ab12cd34ef567890": {prefix, full}, "ab12cd99": {prefix}, "e-4711": {full},
		"申請系統": {portal}, "e-9000": {later}, "synthetic-contact": nil, "查無": nil,
	} {
		var ids []string
		for _, item := range alice.request("GET", "/cases?q="+url.QueryEscape(query), 200, nil).Items {
			ids = append(ids, item.ID)
		}
		same(t, query, append([]string{}, ids...), want...)
		if other := eve.request("GET", "/cases?q="+url.QueryEscape(query), 200, nil); len(other.Items) != 0 {
			t.Errorf("%s: another team found %+v", query, other.Items)
		}
	}
}
