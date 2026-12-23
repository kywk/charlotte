//go:build integration

package service

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"charlotte/internal/analysis"
	"charlotte/internal/sites"
)

// embedDouble places text on one axis per topic, so different words can be close.
type embedDouble struct {
	mu     sync.Mutex
	bodies []string
	mode   string // "", "down", "hang" or "wide"
	during func()
	site   []sites.Site
}

func (e *embedDouble) serve(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var in struct{ Model, Input string }
		if json.Unmarshal(raw, &in) != nil || r.URL.Path != "/v1/embeddings" || r.Header.Get("Authorization") != "Bearer synthetic" {
			t.Errorf("unexpected embedding request %s", r.URL.Path)
		}
		e.mu.Lock()
		e.bodies = append(e.bodies, string(raw))
		mode, during := e.mode, e.during
		e.mu.Unlock()
		if during != nil {
			during()
		}
		v := []float64{0, 0, 1}
		if strings.Contains(in.Input, "送出") || strings.Contains(in.Input, "遞交") {
			v = []float64{1, 0, 0.1}
		} else if strings.Contains(in.Input, "報表") {
			v = []float64{0, 1, 0}
		}
		if (in.Model == "large") != (mode == "wide") {
			v = append(v, 0)
		}
		switch mode {
		case "down":
			w.WriteHeader(503)
			return
		case "hang":
			<-r.Context().Done()
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"index": 0, "embedding": v}}})
	}))
	t.Cleanup(server.Close)
	for _, s := range []sites.Site{{ID: "small", Model: "small", Dimensions: 3}, {ID: "large", Model: "large", Dimensions: 4}} {
		s.TenantID, s.Kind, s.Endpoint, s.Credential = t.Name(), sites.Vectors, server.URL+"/v1", "synthetic"
		e.site = append(e.site, s)
	}
	raw, err := json.Marshal(e.site)
	must(t, err)
	t.Setenv(string(sites.Embedding), string(raw))
	t.Setenv("CHARLOTTE_RETENTION", `[{"tenantId":"`+t.Name()+`","category":"knowledge","minDays":1,"maxDays":3650}]`)
}

func (e *embedDouble) set(mode string, during func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.mode, e.during = mode, during
}

func (e *embedDouble) received() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.bodies)
}

type articleView struct {
	ID, Title, Symptoms, ConfirmedCause, Solution, Status, CaseID, ReviewReason string
	Audiences                                                                   []string
	Version                                                                     int
}

type knowledgeLab struct {
	*analysisLab
	rita, mia, eve client
}

func (lab *analysisLab) member(name, team string, roles ...string) client {
	lab.t.Helper()
	tenant, principal := lab.t.Name(), lab.t.Name()+"-"+name
	run := func(query string, args ...any) {
		lab.t.Helper()
		_, err := lab.db.Exec(lab.t.Context(), query, args...)
		must(lab.t, err)
	}
	run("INSERT INTO principals(id,display_name) VALUES ($1,$2)", principal, name)
	run(`INSERT INTO directory(tenant_id,principal_id,username,password_hash)
 SELECT tenant_id,$2,$3,password_hash FROM directory WHERE tenant_id=$1 AND username='alice'`, tenant, principal, name)
	run("INSERT INTO memberships(tenant_id,id,principal_id,active) VALUES ($1,$2,$3,true)", tenant, name, principal)
	run("INSERT INTO member_roles SELECT $1,$2,unnest($3::text[])", tenant, name, roles)
	if team != "" {
		run("INSERT INTO member_teams VALUES ($1,$2,$3)", tenant, name, team)
	}
	return lab.browser(name)
}

func newKnowledgeLab(t *testing.T, logs []*logDouble, agents ...*agentDouble) knowledgeLab {
	t.Helper()
	lab := newAnalysisLab(t, "all", logs, agents...)
	return knowledgeLab{lab, lab.member("rita", "desk", "reviewer"), lab.member("mia", "desk", "support", "reviewer"), lab.browser("eve")}
}

func (lab knowledgeLab) resolve(id string) {
	lab.t.Helper()
	path := "/cases/" + id
	act := func(action string) {
		d := lab.alice.readCase(path)
		lab.alice.caseJSON(lab.alice.caseRequest(path+"/actions", rand.Text(), d.tag(), map[string]string{"action": action}), &d, 200)
	}
	act("start")
	d := lab.alice.readCase(path)
	lab.alice.caseJSON(lab.alice.caseRequest(path+"/replies", rand.Text(), d.tag(), map[string]any{
		"channel": "phone", "body": "已回覆處理結果", "confirmed": true, "contactedAt": time.Now().UTC()}), &d, 201)
	act("resolve")
}

// solved opens and resolves a case that carries only a description.
func (lab knowledgeLab) solved(description string) string {
	lab.t.Helper()
	var d caseDetail
	lab.alice.caseJSON(lab.alice.caseRequest("/cases", rand.Text(), "", map[string]string{"description": description}), &d, 201)
	lab.resolve(d.Record.ID)
	return d.Record.ID
}

func proposal(caseID, title, symptoms string, audiences ...string) map[string]any {
	return map[string]any{"caseId": caseID, "title": title, "symptoms": symptoms, "confirmedCause": "暫存空間不足", "solution": "清理後重新啟動服務", "audiences": audiences}
}

func (c client) propose(key string, body map[string]any) (v articleView) {
	c.t.Helper()
	c.caseJSON(c.caseRequest("/knowledge", key, "", body), &v, 201)
	if v.ID == "" || v.Status != "proposed" || v.Version != 1 {
		c.t.Fatalf("proposal: %+v", v)
	}
	return v
}

func (c client) review(key string, v articleView, decision string, want int) (out articleView) {
	c.t.Helper()
	req := c.caseRequest("/knowledge/"+v.ID+"/reviews", key, fmt.Sprintf(`"%d"`, v.Version),
		map[string]any{"decision": decision, "reason": "合成審核理由", "deidentified": true})
	if want != 200 {
		c.caseJSON(req, nil, want)
		return v
	}
	c.caseJSON(req, &out, 200)
	return out
}

func (c client) refused(req *http.Request, status int, code string) {
	c.t.Helper()
	var v struct{ Code string }
	c.caseJSON(req, &v, status)
	if v.Code != code {
		c.t.Fatalf("%s: got code %q, want %q", req.URL.Path, v.Code, code)
	}
}

func (c client) articles(query string) (titles []string, items []articleView) {
	c.t.Helper()
	var page struct{ Items []articleView }
	c.caseJSON(c.caseRequest("/knowledge?"+query, "", "", nil), &page, 200)
	titles = []string{}
	for _, v := range page.Items {
		titles = append(titles, v.Title)
	}
	return titles, page.Items
}

func (c client) search(text string) []string {
	c.t.Helper()
	titles, _ := c.articles("q=" + url.QueryEscape(text))
	return titles
}

func same(t *testing.T, where string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, append([]string{}, want...)) {
		t.Errorf("%s: got %q, want %q", where, got, want)
	}
}

func (lab knowledgeLab) embedded(ref string, n int) {
	lab.t.Helper()
	eventually(lab.t, func() bool {
		var got int
		must(lab.t, lab.db.QueryRow(lab.t.Context(), `SELECT count(*) FROM articles a JOIN jobs j ON (j.tenant_id,j.id)=(a.tenant_id,a.job_id)
 WHERE a.embedding_ref=$1 AND a.embedding IS NOT NULL AND j.status='completed'`, ref).Scan(&got))
		return got == n
	})
}

// history searches as an agent, with a token of the named member.
func (lab knowledgeLab) history(member, text string) (titles []string, notice, body string) {
	lab.t.Helper()
	raw := rand.Text()
	_, err := lab.db.Exec(lab.t.Context(), `INSERT INTO access_tokens(digest,tenant_id,member_id,version,scopes,expires_at)
 SELECT sha256($1::text::bytea),tenant_id,id,version,ARRAY['mcp:read','cases:read'],now()+interval '1 hour' FROM memberships WHERE tenant_id=$2 AND id=$3`,
		raw, lab.t.Name(), member)
	must(lab.t, err)
	v, body := mcpAgent{lab.t, lab.base, raw}.call("search_cases_knowledge", 200, "query", text)
	titles = []string{}
	for _, item := range v.Result.StructuredContent.Items {
		titles = append(titles, item.(map[string]any)["title"].(string))
	}
	return titles, v.Result.StructuredContent.Notice, body
}

func TestKnowledgeC20(t *testing.T) {
	const query, notice = "送出申請失敗", "歷史案例只供查證方向，不代表本案原因相同。"
	embed := &embedDouble{}
	embed.serve(t)
	portal, gateway := failedSubmit()
	agent := &agentDouble{mode: analysis.ModeLLM}
	lab := newKnowledgeLab(t, []*logDouble{portal, gateway}, agent)
	alice, dev, rita, eve := lab.alice, lab.dev, lab.rita, lab.eve
	lab.use(agent)

	// Before any history exists: one case with a conclusion, one without evidence.
	first := lab.openFailed()
	vague := lab.open(alice, "portal", "送出申請失敗", map[string]string{"errorCode": "E-99"})
	lab.idle()
	before, unsure := lab.read(dev, first), lab.read(dev, vague)
	if len(before.causes()) == 0 || unsure.Analysis != nil {
		t.Fatalf("unexpected baseline: %q, %v", before.causes(), unsure.Analysis)
	}
	alice.refused(alice.caseRequest("/knowledge", "early", "", proposal(strings.TrimPrefix(first.path, "/cases/"), "過早", "尚未解決", "*")), 409, "case_not_resolved")

	source := lab.solved("申請送出後沒有反應")
	approved := alice.propose("approved", proposal(source, "已核准相似案例", "送出申請失敗，畫面顯示 E-17", "desk"))
	alice.propose("pending", proposal(source, "未審核提案", "送出申請失敗，畫面顯示 E-17", "*"))
	outside := alice.propose("outside", proposal(source, "外組案例", "送出申請失敗，畫面顯示 E-17", "other"))
	unrelated := alice.propose("unrelated", proposal(source, "月結案例", "報表匯出缺漏", "*"))
	east := lab.t.Name() + "-east"
	for _, q := range []string{`INSERT INTO tenants(id) VALUES ($1)`, `INSERT INTO principals(id,display_name) VALUES ($1,'east')`,
		`INSERT INTO directory(tenant_id,principal_id) VALUES ($1,$1)`,
		`INSERT INTO articles(tenant_id,author_id,title,symptoms,confirmed_cause,solution,audiences,status,created_at,reviewed_at)
 VALUES ($1,$1,'另一租戶案例','送出申請失敗','原因','解法','{*}','approved',now(),now())`} {
		_, err := lab.db.Exec(t.Context(), q, east)
		must(t, err)
	}
	same(t, "nothing approved yet", dev.search(query))
	same(t, "author searches before review", alice.search(query))
	if titles, note, _ := lab.history("dev", query); len(titles) != 0 || note == "" || note == notice {
		t.Fatalf("empty history: %q %q", titles, note)
	}
	approved = rita.review("approve", approved, "approve", 200)
	outside = rita.review("approve-outside", outside, "approve", 200)
	rita.review("approve-unrelated", unrelated, "approve", 200)

	same(t, "desk", dev.search(query), "已核准相似案例")
	same(t, "other team", eve.search(query), "外組案例")
	same(t, "conclusion of a model", dev.search(causeCore))
	titles, note, body := lab.history("dev", "請問 "+query)
	same(t, "agent", titles, "已核准相似案例")
	if note != notice || strings.Contains(body, source) || !strings.Contains(body, "暫存空間不足") {
		t.Fatalf("agent answer: %s", body)
	}
	if n := len(embed.received()); n != 0 {
		t.Fatalf("%d embedding requests without a selected endpoint", n)
	}

	// Different words find the case by meaning only, still within the audience.
	lab.settings(map[string]any{"knowledgeRef": "small"})
	lab.embedded("small:small:3", 3)
	const other = "遞交表單卡住"
	same(t, "by meaning", dev.search(other), "已核准相似案例")
	same(t, "other team by meaning", eve.search(other), "外組案例")
	titles, _, _ = lab.history("dev", other)
	same(t, "agent by meaning", titles, "已核准相似案例")
	same(t, "unrelated by meaning", dev.search("印表機卡紙"))

	// A withdrawal during the outside call already counts for that search.
	receipts := func() (out string) {
		for _, c := range []struct {
			who      client
			path, id string
			tag      string
			body     any
		}{{alice, "/knowledge", "approved", "", proposal(source, "已核准相似案例", "送出申請失敗，畫面顯示 E-17", "desk")},
			{rita, "/knowledge/" + approved.ID + "/reviews", "approve", `"1"`, map[string]any{"decision": "approve", "reason": "合成審核理由", "deidentified": true}}} {
			res, err := c.who.http.Do(c.who.caseRequest(c.path, c.id, c.tag, c.body))
			must(t, err)
			raw, _ := io.ReadAll(res.Body)
			res.Body.Close()
			out += fmt.Sprint(res.StatusCode, " ", string(raw))
		}
		return out
	}
	if got := receipts(); !strings.Contains(got, "201 {") || strings.Count(got, "暫存空間不足") != 2 {
		t.Fatalf("receipts before the withdrawal: %s", got)
	}
	var once sync.Once
	embed.set("", func() { once.Do(func() { rita.review("withdraw", approved, "withdraw", 200) }) })
	same(t, "withdrawn while searching", dev.search(other))
	for _, text := range []string{query, other} {
		same(t, "withdrawn "+text, dev.search(text))
		titles, _, _ = lab.history("dev", text)
		same(t, "withdrawn for the agent "+text, titles)
	}
	dev.request("GET", "/knowledge/"+approved.ID, 404, nil)
	excludes(t, "receipts after the withdrawal", receipts(), "暫存空間不足", "已核准相似案例", "E-17")
	rita.review("withdraw", approved, "withdraw", 200)
	var kept int
	must(t, lab.db.QueryRow(t.Context(), `SELECT count(*) FROM articles WHERE status='withdrawn' AND (embedding IS NOT NULL OR embedding_ref IS NOT NULL)`).Scan(&kept))
	if kept != 0 {
		t.Fatal("withdrawn article kept its vector")
	}

	// The same cases again, now with an approved similar case in reach.
	again := alice.propose("again", proposal(source, "再次核准案例", "送出申請失敗，畫面顯示 E-17", "*"))
	rita.review("approve-again", again, "approve", 200)
	lab.embedded("small:small:3", 3)
	same(t, "history in reach", dev.search(query), "再次核准案例")
	sent := len(agent.received())
	second := lab.openFailed()
	vagueAgain := lab.open(alice, "portal", "送出申請失敗", map[string]string{"errorCode": "E-99"})
	lab.idle()
	after, still := lab.read(dev, second), lab.read(dev, vagueAgain)
	if !slices.Equal(after.causes(), before.causes()) || !reflect.DeepEqual(after.Assessment, before.Assessment) {
		t.Errorf("history changed the assessment: %+v", after.Assessment)
	}
	if still.Analysis != nil || still.Run.Progress != unsure.Run.Progress || !reflect.DeepEqual(still.Assessment, unsure.Assessment) || still.NextStep != unsure.NextStep {
		t.Errorf("history filled a gap in the evidence: %s", still.raw)
	}
	excludes(t, "views", after.raw+still.raw, "暫存空間不足", "再次核准案例")
	for _, d := range agent.received()[sent:] {
		excludes(t, "packet", d.Body, "暫存空間不足", "再次核准案例")
	}
}

func TestKnowledgeMasking(t *testing.T) {
	embed := &embedDouble{}
	embed.serve(t)
	portal, gateway := failedSubmit()
	lab := newKnowledgeLab(t, []*logDouble{portal, gateway})
	alice, rita := lab.alice, lab.rita
	lab.settings(map[string]any{"knowledgeRef": "small"})
	var d caseDetail
	alice.caseJSON(alice.caseRequest("/cases", "intake", "", map[string]any{"description": "送出申請失敗", "systemId": "portal",
		"contact": "王小明0912-345-678", "externalRef": "Q7X", "clues": map[string]string{"traceId": traceA, "occurredAt": analysisTime}}), &d, 201)
	lab.idle()
	path := "/cases/" + d.Record.ID
	// Only the first revision finds events. The log source maps no reference.
	for _, reference := range []string{"R-9", "ORDER-5512"} {
		alice.caseJSON(alice.caseRequest(path+"/investigations", reference, alice.readCase(path).tag(), map[string]any{"reason": "更正參照編號",
			"clues": map[string]string{"reference": reference}}), nil, 202)
		lab.idle()
	}
	var recorded bool
	must(t, lab.db.QueryRow(t.Context(), `SELECT bool_or(report::text LIKE '%req-alpha%entry-1%' OR report::text LIKE '%entry-1%req-alpha%')
 FROM investigations WHERE case_id=$1`, d.Record.ID).Scan(&recorded))
	if !recorded {
		t.Fatal("no event identifiers to hide")
	}
	lab.resolve(d.Record.ID)

	// Identifiers of the case, of an earlier revision, of its events, and one found only in this text.
	secrets := []string{"王小明", "0912-345-678", "0912345678", "Q7X", traceA, "R-9", "ORDER-5512", "req-alpha", "entry-1", "someone@example.test"}
	all := strings.Join(secrets, "、")
	body := map[string]any{"caseId": d.Record.ID, "title": "王小明回報 Q7X", "symptoms": "送出失敗 " + all, "confirmedCause": "連線池耗盡 " + all,
		"solution": "調高上限 " + all, "audiences": []string{"*"}}
	v := alice.propose("masked", body)
	if !strings.Contains(v.ConfirmedCause, "連線池耗盡") || !strings.Contains(v.Title, "[遮罩]") || v.CaseID != d.Record.ID {
		t.Fatalf("masked proposal: %+v", v)
	}
	var out articleView
	rita.caseJSON(rita.caseRequest("/knowledge/"+v.ID+"/reviews", "approve", `"1"`, map[string]any{
		"decision": "approve", "reason": "已移除 " + all, "deidentified": true}), &out, 200)
	if out.CaseID != "" || !strings.HasPrefix(out.ReviewReason, "已移除") {
		t.Fatalf("a reviewer without case access: %+v", out)
	}
	lab.embedded("small:small:3", 1)
	alice.search("送出失敗 someone@example.test 0912-345-678")
	var replay articleView
	alice.caseJSON(alice.caseRequest("/knowledge", "masked", "", body), &replay, 201)
	raw, err := json.Marshal([]any{v, out, replay})
	must(t, err)
	excludes(t, "responses", string(raw), secrets...)
	sent := embed.received()
	if len(sent) != 2 {
		t.Fatalf("%d embedding requests", len(sent))
	}
	excludes(t, "embedding requests", strings.Join(sent, "\n"), secrets...)

	// Every column of every table, except where the case itself is recorded.
	rows, err := lab.db.Query(t.Context(), `SELECT table_name FROM information_schema.tables WHERE table_schema=current_schema() AND table_type='BASE TABLE'`)
	must(t, err)
	var tables []string
	for rows.Next() {
		var name string
		must(t, rows.Scan(&name))
		tables = append(tables, name)
	}
	must(t, rows.Err())
	if !slices.Contains(tables, "operation_keys") || !slices.Contains(tables, "articles") {
		t.Fatalf("tables: %v", tables)
	}
	for _, table := range tables {
		forbidden, where := secrets, ""
		switch table {
		case "case_files", "case_events", "case_replies", "investigations", "analyses", "investigation_queries":
			forbidden = []string{"someone@example.test"}
		case "operation_keys":
			where = " WHERE operation LIKE '%/knowledge%'"
		}
		var dump string
		must(t, lab.db.QueryRow(t.Context(), "SELECT coalesce(string_agg(r::text,E'\n'),'') FROM "+table+" r"+where).Scan(&dump))
		excludes(t, "table "+table, dump, forbidden...)
		if table == "operation_keys" && (dump == "" || strings.Contains(dump, "連線池耗盡")) {
			t.Error("receipts must exist without the text")
		}
	}
}

func TestKnowledgeReviewRules(t *testing.T) {
	embed := &embedDouble{}
	embed.serve(t)
	lab := newKnowledgeLab(t, nil)
	alice, dev, rita, mia, eve := lab.alice, lab.dev, lab.rita, lab.mia, lab.eve
	source := lab.solved("合成案件")
	valid := proposal(source, "標題", "症狀", "desk")
	with := func(field string, value any) map[string]any {
		body := map[string]any{}
		for k, v := range valid {
			body[k] = v
		}
		body[field] = value
		return body
	}
	for _, c := range map[string]struct {
		body   map[string]any
		status int
		code   string
	}{
		"no audience":      {with("audiences", []string{}), 422, "invalid_audience"},
		"unknown team":     {with("audiences", []string{"desk", "nowhere"}), 422, "invalid_audience"},
		"star and team":    {with("audiences", []string{"*", "desk"}), 422, "invalid_audience"},
		"long title":       {with("title", strings.Repeat("字", 201)), 400, "invalid_article"},
		"long text":        {with("solution", strings.Repeat("字", 4001)), 400, "invalid_article"},
		"no cause":         {with("confirmedCause", " "), 400, "invalid_article"},
		"unknown case":     {with("caseId", "missing"), 404, "not_found"},
		"model conclusion": {with("analysisId", "x"), 400, "invalid_json"},
	} {
		alice.refused(alice.caseRequest("/knowledge", rand.Text(), "", c.body), c.status, c.code)
	}
	eve.refused(eve.caseRequest("/knowledge", "eve", "", valid), 404, "not_found")
	rita.refused(rita.caseRequest("/knowledge", "rita", "", valid), 403, "forbidden")
	alice.propose("longest", with("title", strings.Repeat("字", 200)))

	v := alice.propose("first", valid)
	alice.refused(alice.caseRequest("/knowledge/"+v.ID+"/reviews", "x", `"1"`, map[string]any{"decision": "approve", "reason": "x", "deidentified": true}), 403, "forbidden")
	review := func(c client, v articleView, tag string, body map[string]any, status int, code string) {
		t.Helper()
		c.refused(c.caseRequest("/knowledge/"+v.ID+"/reviews", rand.Text(), tag, body), status, code)
	}
	review(rita, v, "", map[string]any{"decision": "approve", "reason": "x", "deidentified": true}, 400, "version_required")
	review(rita, v, `"2"`, map[string]any{"decision": "approve", "reason": "x", "deidentified": true}, 412, "version_conflict")
	review(rita, v, `"1"`, map[string]any{"decision": "approve", "reason": "x"}, 422, "deidentification_required")
	review(rita, v, `"1"`, map[string]any{"decision": "approve", "reason": " ", "deidentified": true}, 400, "reason_required")
	review(rita, v, `"1"`, map[string]any{"decision": "withdraw", "reason": "x"}, 409, "invalid_transition")
	own := mia.propose("own", valid)
	review(mia, own, `"1"`, map[string]any{"decision": "approve", "reason": "x", "deidentified": true}, 403, "self_review")

	// Proposals stay between the author and the reviewers.
	dev.request("GET", "/knowledge/"+v.ID, 404, nil)
	alice.request("GET", "/knowledge/"+v.ID, 200, nil)
	rita.request("GET", "/knowledge/"+v.ID, 200, nil)
	if _, items := rita.articles("status=proposed"); len(items) != 3 || items[0].ID != own.ID {
		t.Fatalf("review queue: %+v", items)
	}
	if _, items := dev.articles(""); len(items) != 0 {
		t.Fatal("proposals listed to a colleague")
	}
	rejected := rita.review("reject", own, "reject", 200)
	review(rita, rejected, `"2"`, map[string]any{"decision": "approve", "reason": "x", "deidentified": true}, 409, "invalid_transition")
	v = rita.review("approve", v, "approve", 200)
	review(rita, v, `"2"`, map[string]any{"decision": "reject", "reason": "x"}, 409, "invalid_transition")
	for _, c := range []struct {
		who    client
		caseID string
		reason string
	}{{alice, source, "合成審核理由"}, {dev, source, ""}, {rita, "", "合成審核理由"}} {
		var got articleView
		c.who.caseJSON(c.who.caseRequest("/knowledge/"+v.ID, "", "", nil), &got, 200)
		if got.CaseID != c.caseID || got.ReviewReason != c.reason {
			t.Errorf("projection: %+v", got)
		}
	}
	shared := rita.review("approve-star", alice.propose("star", with("audiences", []string{"*"})), "approve", 200)
	var seen articleView
	eve.caseJSON(eve.caseRequest("/knowledge/"+shared.ID, "", "", nil), &seen, 200)
	if seen.CaseID != "" || seen.ReviewReason != "" {
		t.Errorf("another team sees %+v", seen)
	}
	eve.request("GET", "/knowledge/"+v.ID, 404, nil)
	lab.admin.request("GET", "/knowledge", 403, nil)

	// Newest first, one page at a time.
	var order []string
	for next := "limit=1"; next != ""; {
		var page struct {
			Items      []articleView
			NextCursor string
		}
		rita.caseJSON(rita.caseRequest("/knowledge?"+next, "", "", nil), &page, 200)
		order = append(order, page.Items[0].ID)
		if next = ""; page.NextCursor != "" {
			next = "limit=1&cursor=" + url.QueryEscape(page.NextCursor)
		}
	}
	if len(order) != 4 || order[0] != shared.ID || order[1] != own.ID || order[2] != v.ID {
		t.Fatalf("pages: %v", order)
	}
	rita.refused(rita.caseRequest("/knowledge?status=other", "", "", nil), 400, "invalid_status")

	// Expiry hides an article before anything purges it, from its receipts too.
	lab.settings(map[string]any{"retentionDays": map[string]int{"knowledge": 30}})
	same(t, "within the period", dev.search("症狀"), "標題", "標題")
	_, err := lab.db.Exec(t.Context(), "UPDATE articles SET reviewed_at=now()-interval '31 days' WHERE id=$1", v.ID)
	must(t, err)
	same(t, "after the period", dev.search("症狀"), "標題")
	for _, c := range []client{alice, dev, rita} {
		c.request("GET", "/knowledge/"+v.ID, 404, nil)
	}
	alice.caseJSON(alice.caseRequest("/knowledge", "first", "", valid), nil, 404)
	review(rita, v, `"2"`, map[string]any{"decision": "withdraw", "reason": "x"}, 404, "not_found")

	var trail []string
	must(t, lab.db.QueryRow(t.Context(), `SELECT array_agg(action||':'||version ORDER BY version) FROM article_events WHERE article_id=$1`, own.ID).Scan(&trail))
	same(t, "events", trail, "propose:1", "reject:2")
	var audited int
	must(t, lab.db.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE action='POST /api/v1/knowledge/{id}/reviews' AND resource_id=$1`, own.ID).Scan(&audited))
	if audited != 1 {
		t.Errorf("%d audit entries", audited)
	}
}

func TestKnowledgeVectorLifecycle(t *testing.T) {
	embed := &embedDouble{}
	embed.serve(t)
	lab := newKnowledgeLab(t, nil)
	source := lab.solved("合成案件")
	approve := func(title, symptoms string) {
		lab.rita.review(rand.Text(), lab.alice.propose(rand.Text(), proposal(source, title, symptoms, "*")), "approve", 200)
	}
	approve("甲", "送出申請失敗")
	const other = "遞交表單卡住"
	lab.settings(map[string]any{"knowledgeRef": "small"})
	lab.embedded("small:small:3", 1)
	approve("乙", "送出後畫面空白")
	lab.embedded("small:small:3", 2)
	if got := lab.dev.search(other); len(got) != 2 {
		t.Fatalf("by meaning: %q", got)
	}
	n := len(embed.received())
	lab.settings(map[string]any{"knowledgeRef": "small"})
	lab.embedded("small:small:3", 2)
	if len(embed.received()) != n {
		t.Error("an unchanged model embedded its articles again")
	}

	// A new model replaces every vector. Until then only words are compared.
	lab.settings(map[string]any{"knowledgeRef": "large"})
	lab.embedded("large:large:4", 2)
	if got := lab.dev.search(other); len(got) != 2 {
		t.Fatalf("after the change: %q", got)
	}
	_, err := lab.db.Exec(t.Context(), `UPDATE articles SET embedding='[1,0,0.1]'::public.vector,embedding_ref='small:small:3' WHERE title='甲'`)
	must(t, err)
	same(t, "vector of the former model", lab.dev.search(other), "乙")
	lab.settings(map[string]any{"knowledgeRef": "large"})
	lab.embedded("large:large:4", 2)
	for _, mode := range []string{"down", "wide", "hang"} {
		embed.set(mode, nil)
		start := time.Now()
		same(t, mode+" by words", lab.dev.search("申請失敗"), "甲")
		if took := time.Since(start); took > 5*time.Second || mode == "hang" && took < 2*time.Second {
			t.Errorf("%s: took %v", mode, took)
		}
	}
	// An endpoint outage delays the vector and never the approval.
	embed.set("down", nil)
	approve("丙", "送出按鈕無效")
	eventually(t, func() bool {
		var waiting bool
		must(t, lab.db.QueryRow(t.Context(), `SELECT EXISTS(SELECT FROM jobs WHERE kind='embed_article' AND status='pending' AND generation=1 AND run_at>now())`).Scan(&waiting))
		return waiting
	})
	embed.set("", nil)
	_, err = lab.db.Exec(t.Context(), "UPDATE jobs SET run_at=now() WHERE kind='embed_article' AND status='pending'")
	must(t, err)
	lab.embedded("large:large:4", 3)

	lab.settings(map[string]any{"knowledgeRef": ""})
	n = len(embed.received())
	same(t, "without a model", lab.dev.search(other))
	if len(embed.received()) != n {
		t.Error("query left without a selected model")
	}
}
