//go:build integration

package service

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"charlotte/internal/sla"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type metricRow struct {
	Bucket, Measure                     string
	Cases, Incidents, Eligible, OnTime  int
	HandlingMinutes, Resolved, Reopened *int
}

type metricDetail struct {
	CaseID, Number, Bucket, SystemID, TeamID string
	IncidentIDs                              []string
	Reopened                                 int
	HandlingMinutes                          *int
	FirstReply, Resolution                   string
}

func pages[T any](c client, path string, limit int, filters url.Values) []T {
	c.t.Helper()
	query := maps.Clone(filters)
	if query == nil {
		query = url.Values{}
	}
	query.Set("limit", fmt.Sprint(limit))
	var all []T
	for {
		var page struct {
			Items      []T
			NextCursor string
		}
		c.caseJSON(c.caseRequest(path+"?"+query.Encode(), "", "", nil), &page, 200)
		if page.Items == nil || len(page.Items) > limit {
			c.t.Fatalf("%s: page of %d items, limit %d", path, len(page.Items), limit)
		}
		all = append(all, page.Items...)
		if page.NextCursor == "" {
			return all
		}
		query.Set("cursor", page.NextCursor)
	}
}

// recount repeats the statistics from their details, without server code.
func recount(details []metricDetail) []metricRow {
	byBucket := map[string][]metricDetail{}
	for _, d := range details {
		byBucket[d.Bucket] = append(byBucket[d.Bucket], d)
	}
	var rows []metricRow
	for _, bucket := range slices.Sorted(maps.Keys(byBucket)) {
		incidents, minutes, resolved, reopened := map[string]bool{}, 0, 0, 0
		first, resolution := metricRow{Bucket: bucket, Measure: "first_reply"}, metricRow{Bucket: bucket, Measure: "resolution"}
		for _, d := range byBucket[bucket] {
			for _, id := range d.IncidentIDs {
				incidents[id] = true
			}
			reopened += d.Reopened
			if d.HandlingMinutes != nil {
				minutes += *d.HandlingMinutes
				resolved++
			}
			for state, row := range map[*string]*metricRow{&d.FirstReply: &first, &d.Resolution: &resolution} {
				row.Cases++
				if *state == "on_time" || *state == "late" {
					row.Eligible++
				}
				if *state == "on_time" {
					row.OnTime++
				}
			}
		}
		first.Incidents, resolution.Incidents = len(incidents), len(incidents)
		resolution.HandlingMinutes, resolution.Resolved, resolution.Reopened = &minutes, &resolved, &reopened
		rows = append(rows, first, resolution)
	}
	return rows
}

func checkMetrics(t *testing.T, c client, filters url.Values) ([]metricRow, []metricDetail) {
	t.Helper()
	rows, details := pages[metricRow](c, "/metrics", 200, filters), pages[metricDetail](c, "/metrics/cases", 200, filters)
	got, _ := json.Marshal(rows)
	want, _ := json.Marshal(recount(details))
	if len(details) > 0 && string(got) != string(want) {
		t.Fatalf("details do not add up for %v:\n got %s\nwant %s", filters, got, want)
	}
	return rows, details
}

// retime moves every event of a case to base plus the given minutes and derives
// its clocks again, as if the same requests had been made at those times.
func retime(t *testing.T, db *pgxpool.Pool, id string, base time.Time, minutes ...int) {
	t.Helper()
	type event struct {
		Version          int
		Action, Old, New string
		Details          map[string]any
		Calendar         *sla.Calendar
	}
	rows, err := db.Query(t.Context(), `SELECT version,action,coalesce(old_status,''),new_status,details,details->'calendar'
 FROM case_events WHERE tenant_id=$1 AND case_id=$2 ORDER BY version`, t.Name(), id)
	must(t, err)
	events, err := pgx.CollectRows(rows, pgx.RowToStructByPos[event])
	must(t, err)
	if len(events) != len(minutes) {
		t.Fatalf("got %d events, want %d: %+v", len(events), len(minutes), events)
	}
	var calendar sla.Calendar
	var start, first, resolution time.Time
	var waiting, replied, resolved *time.Time
	for i, e := range events {
		at := base.Add(time.Duration(minutes[i]) * time.Minute)
		if e.Calendar != nil {
			calendar, start, replied, resolved = *e.Calendar, at, nil, nil
			first, resolution = calendar.Deadlines(at, e.Details["priority"].(string))
		}
		if e.Old == "waiting" && e.New != "waiting" {
			resolution = calendar.Pause(resolution, *waiting, at)
			if replied == nil {
				first = calendar.Pause(first, *waiting, at)
			}
			waiting = nil
		}
		if e.Old != "waiting" && e.New == "waiting" {
			waiting = &at
		}
		if e.Action == "reply" && replied == nil {
			replied = &at
		}
		if e.Action == "resolve" {
			resolved = &at
		}
		for key, v := range map[string]any{"periodStart": start, "firstDue": first, "resolutionDue": resolution,
			"waitingSince": waiting, "firstReplyAt": replied, "resolvedAt": resolved} {
			e.Details[key] = v
		}
		_, err = db.Exec(t.Context(), `UPDATE case_events SET at=$4,details=$5 WHERE tenant_id=$1 AND case_id=$2 AND version=$3`,
			t.Name(), id, e.Version, at, e.Details)
		must(t, err)
	}
	_, err = db.Exec(t.Context(), `UPDATE case_files SET received_at=$3,period_start=$4,first_due=$5,resolution_due=$6,
 waiting_since=$7,first_reply_at=$8,resolved_at=$9 WHERE tenant_id=$1 AND id=$2`,
		t.Name(), id, base, start, first, resolution, waiting, replied, resolved)
	must(t, err)
}

func (c client) replyTo(d caseDetail, key string) caseDetail {
	c.t.Helper()
	var next caseDetail
	c.caseJSON(c.caseRequest("/cases/"+d.Record.ID+"/replies", key, d.tag(), map[string]any{"channel": "phone",
		"body": "已電話說明處理進度", "confirmed": true, "contactedAt": time.Now().UTC().Format(time.RFC3339Nano)}), &next, 201)
	return next
}

func TestC37(t *testing.T) {
	site := chainEntry("portal")
	site.truncated.Store(true)
	base, password := setupLogAPI(t, "all", site)
	db := database(t)
	alice, dev, admin := caseBrowser(t, base, password, "alice"), caseBrowser(t, base, password, "dev"), caseBrowser(t, base, password, "admin")
	eve := caseBrowser(t, base, password, "eve")
	open := func(c client, key, priority string, clues map[string]string) caseDetail {
		t.Helper()
		body := map[string]any{"description": "送出申請時失敗", "priority": priority}
		if clues != nil {
			body["clues"], body["systemId"] = clues, "portal"
		}
		var d caseDetail
		c.caseJSON(c.caseRequest("/cases", key, "", body), &d, 201)
		return d
	}
	step := func(d caseDetail, op, status string) caseDetail {
		t.Helper()
		return incidentAction(t, alice, d, op, "合成測試", status)
	}

	// One report is searched over and over, then investigated under another revision.
	a := open(alice, "a", "P3", map[string]string{"tracePrefix": "ab12cd", "occurredAt": chainTime})
	path := "/cases/" + a.Record.ID
	settled := func() caseDetail {
		t.Helper()
		var d caseDetail
		eventually(t, func() bool { d = alice.readCase(path); return d.Record.Progress != "searching" })
		return d
	}
	for i := range 2 {
		a = settled()
		dev.caseJSON(dev.caseRequest(path+"/investigations/"+a.Record.RunID+"/retry", fmt.Sprint("retry-", i), a.tag(),
			map[string]string{"reason": "補查被截斷的來源"}), nil, 202)
	}
	alice.caseJSON(alice.caseRequest(path+"/investigations", "supplement", settled().tag(), map[string]any{
		"reason": "補充追蹤碼", "clues": map[string]string{"traceId": site.event["traceId"]}}), nil, 202)
	a = settled()
	for round := range 3 {
		_, err := db.Exec(t.Context(), `WITH j AS (INSERT INTO jobs(tenant_id,kind,status) VALUES($1,'analysis','completed') RETURNING id)
 INSERT INTO analyses(tenant_id,case_id,run_id,round,job_id,actor_id,actor_version,provider,state,finished_at)
 SELECT $1,$2,$3,$4,id,$5,1,'{}','failed',now() FROM j`, t.Name(), a.Record.ID, a.Record.RunID, round+1, t.Name()+"-alice")
		must(t, err)
	}
	a = step(step(step(a, "claim", "working"), "request_clues", "waiting"), "start", "working")
	a = step(step(alice.replyTo(a, "reply-a"), "resolve", "resolved"), "close", "closed")

	b := step(open(alice, "b", "P1", nil), "claim", "working")
	b = step(step(alice.replyTo(b, "reply-b"), "resolve", "resolved"), "close", "closed")
	c := alice.replyTo(open(alice, "c", "P4", nil), "reply-c")
	other := open(eve, "other", "P1", nil)
	incident := linkIncident(t, dev, []string{a.Record.ID, b.Record.ID, c.Record.ID})

	// The second round runs on a calendar without working hours around these days.
	at := time.Now().UTC().Truncate(time.Minute).Add(-20 * time.Hour)
	calendar := sla.Default()
	calendar.TimeZone = "Asia/Taipei"
	for day := -2; day <= 2; day++ {
		calendar.Holidays = append(calendar.Holidays, at.AddDate(0, 0, day).Format(time.DateOnly))
	}
	admin.patchSettings("calendar", `"0"`, map[string]any{"calendar": calendar}, 200)
	b = step(b, "reopen", "working")
	b = alice.replyTo(b, "reply-b-again")
	alice.caseJSON(alice.caseRequest("/cases/"+b.Record.ID+"/actions", "resolve-b-again", b.tag(), map[string]string{"action": "resolve"}), &b, 200)

	retime(t, db, a.Record.ID, at, 0, 1, 2, 3, 5, 10, 40, 50, 100, 110)
	retime(t, db, b.Record.ID, at, 0, 5, 30, 300, 310, 400, 405, 420)
	retime(t, db, c.Record.ID, at, 0, 10)
	retime(t, db, other.Record.ID, at, 0)

	rows, details := checkMetrics(t, alice, nil)
	zone, err := time.LoadLocation("Asia/Taipei")
	must(t, err)
	minutes, resolved, reopened := 70+300, 2, 1
	want := []metricRow{
		{Bucket: at.In(zone).Format(time.DateOnly), Measure: "first_reply", Cases: 3, Incidents: 1, Eligible: 3, OnTime: 2},
		{Bucket: at.In(zone).Format(time.DateOnly), Measure: "resolution", Cases: 3, Incidents: 1, Eligible: 2, OnTime: 1, HandlingMinutes: &minutes, Resolved: &resolved, Reopened: &reopened},
	}
	got, _ := json.Marshal(rows)
	expected, _ := json.Marshal(want)
	if string(got) != string(expected) {
		t.Fatalf("metrics:\n got %s\nwant %s\nfrom %+v", got, expected, details)
	}
	for _, d := range details {
		state := map[string][3]string{a.Record.ID: {"on_time", "on_time", "70"}, b.Record.ID: {"late", "late", "300"}, c.Record.ID: {"on_time", "not_due", ""}}[d.CaseID]
		spent := ""
		if d.HandlingMinutes != nil {
			spent = fmt.Sprint(*d.HandlingMinutes)
		}
		if state != [3]string{d.FirstReply, d.Resolution, spent} || !slices.Equal(d.IncidentIDs, []string{incident.ID}) || d.TeamID != "desk" {
			t.Errorf("detail %+v, want %v", d, state)
		}
	}

	// Filters narrow both answers alike.
	for query, count := range map[string]int{"systemId=portal": 1, "teamId=desk": 3, "teamId=other": 0, "bucket=week": 3, "bucket=month": 3,
		"from=" + at.Format(time.RFC3339): 3, "to=" + at.Format(time.RFC3339): 0} {
		filters, err := url.ParseQuery(query)
		must(t, err)
		rows, details := checkMetrics(t, dev, filters)
		if len(details) != count || count == 0 && len(rows) != 0 {
			t.Errorf("%s: %d cases and %d rows, want %d cases", query, len(details), len(rows), count)
		}
	}
	for _, query := range []string{"bucket=year", "from=yesterday", "from=2026-01-01T00:00:00Z&to=2027-01-02T00:00:01Z",
		"from=2026-02-01T00:00:00Z&to=2026-01-01T00:00:00Z", "cursor=invalid"} {
		alice.request("GET", "/metrics?"+query, 400, nil)
		alice.request("GET", "/metrics/cases?"+query, 400, nil)
	}
	alice.request("GET", "/metrics?from=2025-01-01T00:00:00Z&to=2026-01-02T00:00:00Z", 200, nil)
	for _, name := range []string{"bob", "eve", "admin"} {
		reader := caseBrowser(t, base, password, name)
		reader.request("GET", "/metrics", 403, nil)
		reader.request("GET", "/metrics/cases", 403, nil)
	}

	// More cases than one page holds, over several days.
	const extra = 230
	_, err = db.Exec(t.Context(), `WITH copies AS (INSERT INTO case_files(tenant_id,creator_id,team_id,intake,summary,status,priority,
  received_at,updated_at,period_start,calendar,policy_version,first_due,resolution_due)
 SELECT tenant_id,creator_id,team_id,'{}','合成案件','new',priority,s,s,s,calendar,0,s+interval '1 hour',s+interval '1 day'
 FROM case_files, generate_series(1,$3) n, LATERAL (SELECT received_at-interval '1 day'*(2+n%5) s) shifted
 WHERE tenant_id=$1 AND id=$2 RETURNING *)
 INSERT INTO case_events(tenant_id,case_id,version,actor_id,at,action,new_status,details)
 SELECT tenant_id,id,1,creator_id,received_at,'received','new','{}' FROM copies`, t.Name(), c.Record.ID, extra)
	must(t, err)
	_, details = checkMetrics(t, alice, nil)
	seen := map[string]bool{}
	for _, d := range pages[metricDetail](alice, "/metrics/cases", 33, nil) {
		seen[d.CaseID] = true
	}
	if len(details) != extra+3 || len(seen) != extra+3 {
		t.Fatalf("%d details, %d distinct in small pages, want %d", len(details), len(seen), extra+3)
	}
	if small := pages[metricRow](alice, "/metrics", 5, nil); len(small) != 12 {
		t.Fatalf("got %d rows in small pages, want 12", len(small))
	}
}

func TestAuditTrail(t *testing.T) {
	base, password := setupCaseAPI(t, "api")
	db := database(t)
	alice, admin := caseBrowser(t, base, password, "alice"), caseBrowser(t, base, password, "admin")
	d := alice.createCase()
	incidentAction(t, alice, d, "claim", "", "working")
	_, err := db.Exec(t.Context(), `INSERT INTO audit_events(tenant_id,occurred_at,action,result)
 SELECT $1,now()-interval '1 hour','synthetic:'||n,'success' FROM generate_series(1,120) n`, t.Name())
	must(t, err)
	_, err = db.Exec(t.Context(), `INSERT INTO tenants(id) VALUES ($1)`, t.Name()+"-other")
	must(t, err)
	_, err = db.Exec(t.Context(), `INSERT INTO audit_events(tenant_id,action,result) VALUES ($1,'foreign','success')`, t.Name()+"-other")
	must(t, err)
	type entry struct {
		ID, ActorID, Action, ResourceID, Result string
		At                                      time.Time
	}
	all := pages[entry](admin, "/audit", 50, nil)
	seen := map[string]bool{}
	for i, e := range all {
		if i > 0 && e.At.After(all[i-1].At) || seen[e.ID] || e.Action == "foreign" || e.Result == "" {
			t.Fatalf("entry %d: %+v", i, e)
		}
		seen[e.ID] = true
	}
	var stored int
	must(t, db.QueryRow(t.Context(), "SELECT count(*) FROM audit_events WHERE tenant_id=$1", t.Name()).Scan(&stored))
	if len(all) != stored {
		t.Fatalf("listed %d of %d entries", len(all), stored)
	}
	about := pages[entry](admin, "/audit", 50, url.Values{"resourceId": {d.Record.ID}})
	if len(about) != 1 || about[0].ActorID != t.Name()+"-alice" || !strings.HasSuffix(about[0].Action, "/actions") || about[0].Result != "success" {
		t.Fatalf("entries about the case: %+v", about)
	}
	cut := all[len(all)-1].At
	before := pages[entry](admin, "/audit", 200, url.Values{"to": {cut.Format(time.RFC3339Nano)}})
	from := pages[entry](admin, "/audit", 200, url.Values{"from": {cut.Format(time.RFC3339Nano)}})
	if len(before) != 0 || len(from) != stored {
		t.Fatalf("bounds: %d before and %d from, want 0 and %d", len(before), len(from), stored)
	}
	// Only the documented fields leave the server.
	res, err := admin.http.Do(admin.caseRequest("/audit?limit=1", "", "", nil))
	must(t, err)
	defer res.Body.Close()
	var raw struct{ Items []map[string]any }
	must(t, json.NewDecoder(res.Body).Decode(&raw))
	for key := range raw.Items[0] {
		if !slices.Contains([]string{"id", "at", "actorId", "action", "resourceId", "result"}, key) {
			t.Errorf("unexpected field %q", key)
		}
	}
	admin.request("GET", "/audit?from=yesterday", 400, nil)
	alice.request("GET", "/audit", http.StatusForbidden, nil)
}
