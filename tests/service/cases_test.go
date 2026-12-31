//go:build integration

package service

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"charlotte/internal/phrase"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func setupCases(t *testing.T) (base string, password string) {
	t.Helper()
	return setupCaseAPI(t, "all")
}

func setupCaseAPI(t *testing.T, mode string) (base string, password string) {
	t.Helper()
	password = seedCases(t, database(t))
	base, _ = start(t, mode, 200, "CHARLOTTE_ORIGIN=http://127.0.0.1")
	return base, password
}

func seedCases(t *testing.T, db *pgxpool.Pool) string {
	t.Helper()
	return seedTenantCases(t, db, t.Name())
}

func seedTenantCases(t *testing.T, db *pgxpool.Pool, tenant string) string {
	t.Helper()
	password := rand.Text()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	must(t, err)
	ctx := t.Context()
	tx, err := db.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	insert := func(query string, args ...any) {
		t.Helper()
		_, err := tx.Exec(ctx, query, args...)
		must(t, err)
	}
	insert("INSERT INTO tenants(id,local_enabled) VALUES ($1,true)", tenant)
	insert("INSERT INTO teams VALUES ($1,'desk','受理組'),($1,'other','外組')", tenant)
	insert("INSERT INTO systems VALUES ($1,'portal','申請系統')", tenant)
	insert("INSERT INTO team_systems VALUES ($1,'desk','portal')", tenant)
	for _, u := range []struct{ name, role, team string }{
		{"alice", "support_lead", "desk"},
		{"bob", "support", "desk"},
		{"dev", "engineering_lead", "desk"},
		{"admin", "admin", ""},
		{"eve", "support", "other"},
	} {
		principal := tenant + "-" + u.name
		insert("INSERT INTO principals(id,display_name) VALUES ($1,$2)", principal, u.name)
		insert("INSERT INTO directory(tenant_id,principal_id,username,password_hash) VALUES ($1,$2,$3,$4)", tenant, principal, u.name, string(hash))
		insert("INSERT INTO memberships(tenant_id,id,principal_id,active) VALUES ($1,$2,$3,true)", tenant, u.name, principal)
		insert("INSERT INTO member_roles VALUES ($1,$2,$3)", tenant, u.name, u.role)
		if u.team != "" {
			insert("INSERT INTO member_teams VALUES ($1,$2,$3)", tenant, u.name, u.team)
		}
	}
	must(t, tx.Commit(ctx))
	return password
}

func caseBrowser(t *testing.T, base, password, name string) client {
	t.Helper()
	c := browser(t, base)
	c.request("POST", "/auth/login", 200, map[string]string{"tenant": t.Name(), "username": name, "password": password})
	return c
}

type caseDetail struct {
	Record struct {
		ID, Number, Status, Progress, OwnerID, RunID string
		Version                                      int
	}
	Events []struct {
		Action, Reason string
		At             time.Time
	}
}

func (d caseDetail) tag() string { return fmt.Sprintf(`"%d"`, d.Record.Version) }

func (c client) caseRequest(path, key, tag string, body any) *http.Request {
	c.t.Helper()
	method := "GET"
	var buf bytes.Buffer
	if body != nil {
		method = "POST"
		must(c.t, json.NewEncoder(&buf).Encode(body))
	}
	req, err := http.NewRequestWithContext(c.t.Context(), method, c.api+path, &buf)
	must(c.t, err)
	req.Header.Set("X-Charlotte-CSRF", "1")
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	if tag != "" {
		req.Header.Set("If-Match", tag)
	}
	return req
}

func (c client) caseJSON(req *http.Request, out any, want ...int) {
	c.t.Helper()
	res, err := c.http.Do(req)
	must(c.t, err)
	defer res.Body.Close()
	if !slices.Contains(want, res.StatusCode) {
		c.t.Fatalf("%s %s (%s): got %d, want %v", req.Method, req.URL.Path, req.Header.Get("Idempotency-Key"), res.StatusCode, want)
	}
	if out != nil {
		raw, err := io.ReadAll(res.Body)
		must(c.t, err)
		must(c.t, json.Unmarshal(raw, out))
		var answer any
		must(c.t, json.Unmarshal(raw, &answer))
		coded(c.t, req.URL.Path, answer)
	}
	if d, ok := out.(*caseDetail); ok && (d.Record.ID == "" || d.Record.Number == "" || res.Header.Get("ETag") != d.tag()) {
		c.t.Fatalf("invalid case record %+v with ETag %q", d.Record, res.Header.Get("ETag"))
	}
}

// Every sentence of the service carries a code that says exactly the same.
func coded(t *testing.T, at string, value any) {
	t.Helper()
	check := func(field string, text any, code, params any) {
		p := phrase.Phrase{Code: phrase.Code(code.(string)), Params: phrase.Params{}}
		values, _ := params.(map[string]any)
		for name, v := range values {
			p.Params[name] = v.(string)
		}
		if p.Text() != text {
			t.Errorf("%s %s: code %s says %q instead of %q", at, field, p.Code, p.Text(), text)
		}
	}
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			coded(t, at, item)
		}
	case map[string]any:
		for _, field := range []string{"nextStep", "message", "role"} {
			_, page := v["validUntil"]
			_, probe := v["elapsedMs"]
			if v[field] != nil && v[field+"Code"] == nil && (field == "nextStep" || field == "role" && page || field == "message" && probe) {
				t.Errorf("%s: %s %q has no code", at, field, v[field])
			}
		}
		for field, item := range v {
			coded(t, at, item)
			if base := strings.TrimSuffix(field, "Code"); base != field && v[base] != nil {
				check(base, v[base], item, v[base+"Params"])
			}
		}
		for list, codes := range map[string]string{"gaps": "gapCodes", "nextSteps": "nextStepCodes", "basis": "basisCodes"} {
			items, ok := v[codes].([]any)
			if !ok {
				continue
			}
			texts := v[list].([]any)
			if len(texts) != len(items) {
				t.Errorf("%s: %d %s with %d codes", at, len(texts), list, len(items))
				continue
			}
			for i, item := range items {
				if p := item.(map[string]any); p["code"] != "" {
					check(list, texts[i], p["code"], p["params"])
				}
			}
		}
	}
}

func (c client) createCase() caseDetail {
	c.t.Helper()
	var d caseDetail
	c.caseJSON(c.caseRequest("/cases", "intake", "", map[string]string{"description": "送出申請時失敗"}), &d, 201)
	if d.Record.Status != "new" || d.Record.Progress != "waiting_clues" || len(d.Events) == 0 {
		c.t.Fatalf("description-only intake: %+v", d)
	}
	return d
}

func (c client) readCase(path string) caseDetail {
	c.t.Helper()
	var d caseDetail
	c.caseJSON(c.caseRequest(path, "", "", nil), &d, 200)
	return d
}

func TestC11(t *testing.T) {
	base, password := singleTraceAPI(t, "all")
	alice := caseBrowser(t, base, password, "alice")
	d := alice.createCase()
	path := "/cases/" + d.Record.ID
	type runRef struct {
		ID, CaseID, Progress string
		Revision             int
	}
	var waiting caseDetail
	alice.caseJSON(alice.caseRequest(path+"/actions", "ask", d.tag(), map[string]string{"action": "request_clues"}), &waiting, 200)
	var started runRef
	alice.caseJSON(alice.caseRequest(path+"/investigations", "supplement", waiting.tag(), map[string]any{
		"reason": "來電者補充追蹤碼與事發時間",
		"clues":  map[string]string{"traceId": "0123456789abcdef0123456789abcdef", "occurredAt": "2026-01-02T10:15:00+08:00"},
	}), &started, 202)
	if started.ID == "" || started.CaseID != d.Record.ID || started.Revision != 2 {
		t.Fatalf("supplement: %+v", started)
	}
	eventually(t, func() bool {
		var result struct{ Run runRef }
		alice.caseJSON(alice.caseRequest(path+"/investigations/"+started.ID, "", "", nil), &result, 200)
		run := result.Run
		if run.ID != started.ID || run.CaseID != started.CaseID || run.Revision != started.Revision {
			t.Fatalf("wrong revision: %+v, started %+v", run, started)
		}
		current := alice.readCase(path)
		if run.Progress != "completed" || current.Record.Progress != "completed" {
			return false
		}
		if current.Record.ID != d.Record.ID || current.Record.Number != d.Record.Number || current.Record.RunID != run.ID ||
			len(current.Events) <= len(d.Events) || !slices.Contains(current.Events, d.Events[0]) {
			t.Fatalf("missing original case or history after supplement: %+v", current)
		}
		return true
	})
	// Raising priority after a wait must carry the pause into the new deadline.
	current := alice.readCase(path)
	var changed struct {
		Record struct{ ReceivedAt, ResolutionDue time.Time }
	}
	alice.caseJSON(alice.caseRequest(path+"/actions", "urgent", current.tag(), map[string]string{"action": "reprioritize", "priority": "P2"}), &changed, 200)
	if len(current.Events) != 3 {
		t.Fatalf("history: %+v", current.Events)
	}
	pause := current.Events[2].At.Sub(current.Events[1].At)
	if got := changed.Record.ResolutionDue.Sub(changed.Record.ReceivedAt); got != 8*time.Hour+pause {
		t.Fatalf("P2 resolution duration %v lost pause %v", got, pause)
	}
}

func TestC30(t *testing.T) {
	base, password := setupCases(t)
	alice, bob := caseBrowser(t, base, password, "alice"), caseBrowser(t, base, password, "bob")
	d := alice.createCase()
	if replay := alice.createCase(); replay.Record != d.Record || !slices.Equal(replay.Events, d.Events) {
		t.Fatalf("replay changed intake: %+v vs %+v", replay, d)
	}
	alice.request("POST", "/cases", 409, map[string]string{"description": "不同內容"}, "Idempotency-Key", "intake")
	list := alice.request("GET", "/cases", 200, nil)
	if len(list.Items) != 1 || list.Items[0].ID != d.Record.ID || list.NextCursor != "" {
		t.Fatalf("expected one case: %+v", list.Items)
	}
	path := "/cases/" + d.Record.ID
	type result struct {
		name     string
		response *http.Response
		err      error
	}
	gate := make(chan struct{})
	results := make(chan result, 2)
	actors := map[string]client{"alice": alice, "bob": bob}
	for name, c := range actors {
		req := c.caseRequest(path+"/actions", "claim-"+name, d.tag(), map[string]string{"action": "claim"})
		go func() {
			<-gate
			res, err := c.http.Do(req)
			results <- result{name, res, err}
		}()
	}
	close(gate)
	first, second := <-results, <-results
	for _, r := range []result{first, second} {
		if r.response != nil {
			defer r.response.Body.Close()
		}
	}
	must(t, first.err)
	must(t, second.err)
	if first.response.StatusCode == 412 {
		first, second = second, first
	}
	if first.response.StatusCode != 200 || second.response.StatusCode != 412 {
		t.Fatalf("claim: %s got %d, %s got %d", first.name, first.response.StatusCode, second.name, second.response.StatusCode)
	}
	var won caseDetail
	must(t, json.NewDecoder(first.response.Body).Decode(&won))
	reread := actors[second.name].readCase(path)
	if won.Record.ID != d.Record.ID || won.Record.Status != "working" || won.Record.OwnerID != t.Name()+"-"+first.name || won.Record.Version <= d.Record.Version || reread.Record != won.Record {
		t.Fatalf("%s won: %+v, loser read %+v", first.name, won.Record, reread.Record)
	}
}

func TestCasePrivacy(t *testing.T) {
	base, password := setupCases(t)
	alice, bob, eve := caseBrowser(t, base, password, "alice"), caseBrowser(t, base, password, "bob"), caseBrowser(t, base, password, "eve")
	draft := alice.request("POST", "/drafts", 201, map[string]string{"description": "尚未送出的申請"}, "Idempotency-Key", "draft")
	if draft.ID == "" {
		t.Fatal("missing draft id")
	}
	alice.request("GET", "/drafts/"+draft.ID, 200, nil)
	for _, c := range []client{bob, eve} {
		c.request("GET", "/drafts/"+draft.ID, 404, nil)
		if len(c.request("GET", "/drafts", 200, nil).Items) != 0 {
			t.Fatal("private draft listed for another user")
		}
	}
	d := alice.createCase()
	path := "/cases/" + d.Record.ID
	bob.readCase(path)
	eve.request("GET", path, 404, nil)
	eve.request("POST", path+"/actions", 404, map[string]string{"action": "claim"}, "Idempotency-Key", "foreign-claim", "If-Match", d.tag())
	if len(eve.request("GET", "/cases", 200, nil).Items) != 0 {
		t.Fatal("case listed outside desk")
	}
}

func TestBatchAssignment(t *testing.T) {
	base, password := setupCases(t)
	alice := caseBrowser(t, base, password, "alice")
	first := alice.createCase()
	var second caseDetail
	alice.caseJSON(alice.caseRequest("/cases", "another", "", map[string]string{"description": "登入後沒有畫面", "systemId": "portal"}), &second, 201)
	page := alice.request("GET", "/cases?limit=1", 200, nil)
	if len(page.Items) != 1 || page.Items[0].ID != second.Record.ID || page.NextCursor == "" {
		t.Fatal("expected latest case and cursor")
	}
	next := "/cases?limit=1&cursor=" + page.NextCursor
	alice.request("GET", next+"&systemId=portal", 400, nil)
	if previous := alice.request("GET", next, 200, nil); len(previous.Items) != 1 || previous.Items[0].ID != first.Record.ID {
		t.Fatal("missing earlier case")
	}
	body := map[string]any{"assignments": []map[string]any{
		{"caseId": first.Record.ID, "version": first.Record.Version, "teamId": "desk", "ownerId": t.Name() + "-bob"},
		{"caseId": second.Record.ID, "version": 0, "teamId": "desk"},
	}}
	var results []struct{ Status int }
	alice.caseJSON(alice.caseRequest("/cases/batch-assign", "assign", "", body), &results, 200)
	if len(results) != 2 || results[0].Status != 200 || results[1].Status != 412 {
		t.Fatalf("batch: %+v", results)
	}
	if got := alice.readCase("/cases/" + first.Record.ID); got.Record.OwnerID != t.Name()+"-bob" || got.Record.Status != "queued" {
		t.Fatalf("wrong owner: %+v", got.Record)
	}
	if got := alice.readCase("/cases/" + second.Record.ID); got.Record != second.Record {
		t.Fatal("stale assignment was applied")
	}
}

func TestC31ContactPerRound(t *testing.T) {
	base, password := setupCases(t)
	alice := caseBrowser(t, base, password, "alice")
	dev := caseBrowser(t, base, password, "dev")
	d := alice.createCase()
	path := "/cases/" + d.Record.ID
	action := func(c client, key, op, reason, status string, want ...int) {
		t.Helper()
		body := map[string]string{"action": op}
		if reason != "" {
			body["reason"] = reason
		}
		req := c.caseRequest(path+"/actions", key, d.tag(), body)
		if status == "" {
			c.caseJSON(req, nil, want...)
			return
		}
		var next caseDetail
		c.caseJSON(req, &next, 200)
		if next.Record.ID != d.Record.ID || next.Record.Status != status || next.Record.Version <= d.Record.Version {
			t.Fatalf("%s: %+v", key, next.Record)
		}
		d = next
	}
	action(alice, "claim", "claim", "", "working")
	action(dev, "result", "submit_result", "已修復", "pending_reply")
	action(alice, "early-close", "close", "尚未聯絡", "", 409, 422)
	action(alice, "early-resolve", "resolve", "", "", 409, 422)
	reply := map[string]any{
		"channel": "phone", "body": "已電話確認可重新送出", "confirmed": false,
		"contactedAt": time.Now().UTC().Format(time.RFC3339Nano),
	}
	alice.caseJSON(alice.caseRequest(path+"/replies", "unconfirmed", d.tag(), reply), nil, 400, 422)
	reply["confirmed"] = true
	var replied caseDetail
	alice.caseJSON(alice.caseRequest(path+"/replies", "contact", d.tag(), reply), &replied, 201)
	if replied.Record.ID != d.Record.ID || replied.Record.Status != "pending_reply" || replied.Record.Version <= d.Record.Version {
		t.Fatalf("reply: %+v", replied.Record)
	}
	d = replied
	action(alice, "resolve", "resolve", "", "resolved")
	action(alice, "missing-close", "close", "", "", 400, 422)
	action(alice, "close", "close", "已確認恢復", "closed")
	action(alice, "missing-reopen", "reopen", "", "", 400, 422)
	action(alice, "reopen", "reopen", "問題再次發生", "working")
	action(dev, "second-result", "submit_result", "已再次修復", "pending_reply")
	action(alice, "stale-contact", "resolve", "", "", 409, 422)
	action(alice, "second-close", "close", "前輪已聯絡", "", 409, 422)
	if current := alice.readCase(path); current.Record.Status != "pending_reply" || current.Record.Version != d.Record.Version {
		t.Fatalf("unexpected second round: %+v", current.Record)
	}
}

func TestSentenceCodes(t *testing.T) {
	base, password := setupCases(t)
	alice := caseBrowser(t, base, password, "alice")
	db, err := pgxpool.New(t.Context(), os.Getenv("CHARLOTTE_DATABASE_URL"))
	must(t, err)
	defer db.Close()
	type event struct {
		Action, Reason, Note, ReasonCode, NoteCode string
		NoteParams                                 map[string]string
	}
	read := func(path string) (record struct{ Summary, SummaryCode string }, events []event) {
		var d struct {
			Record struct{ Summary, SummaryCode string }
			Events []event
		}
		alice.caseJSON(alice.caseRequest(path, "", "", nil), &d, 200)
		return d.Record, d.Events
	}
	var bare caseDetail
	alice.caseJSON(alice.caseRequest("/cases", "bare", "", map[string]any{"clues": map[string]string{"tracePrefix": "ab12cd"}}), &bare, 201)
	if record, _ := read("/cases/" + bare.Record.ID); record.Summary != "待查證的操作異常" || record.SummaryCode != "case_undescribed" {
		t.Fatalf("default summary: %+v", record)
	}
	d := alice.createCase()
	path := "/cases/" + d.Record.ID
	if record, _ := read(path); record.SummaryCode != "" {
		t.Fatalf("a caller's words got a code: %+v", record)
	}
	at := time.Now().UTC().Format(time.RFC3339Nano)
	alice.caseJSON(alice.caseRequest(path+"/replies", "told", d.tag(), map[string]any{
		"channel": "email", "body": "已說明\n第二行 · 補充", "confirmed": true, "contactedAt": at}), &d, 201)
	_, events := read(path)
	last := events[len(events)-1]
	if last.NoteCode != "reply_email" || last.NoteParams["body"] != "已說明\n第二行 · 補充" || last.Note != last.NoteParams["at"]+" · 電子郵件\n已說明\n第二行 · 補充" {
		t.Fatalf("reply: %+v", last)
	}
	// Events from before the codes keep their words.
	_, err = db.Exec(t.Context(), "UPDATE case_events SET details=details-'noteCode' WHERE tenant_id=$1 AND case_id=$2", t.Name(), d.Record.ID)
	must(t, err)
	_, events = read(path)
	if old := events[len(events)-1]; old.Note != last.Note || old.NoteCode != "" || old.NoteParams != nil {
		t.Fatalf("old reply: %+v", old)
	}
}
