//go:build integration

package service

import (
	"charlotte/internal/routing"
	"fmt"
	"strings"
	"testing"
	"time"
)

func putRoute(c client, kind, key string, version int, body any, want int) {
	req := c.caseRequest("/routing/"+kind, key, fmt.Sprintf(`"%d"`, version), body)
	req.Method = "PUT"
	c.caseJSON(req, nil, want)
}
func setupDuty(t *testing.T, admin client) {
	t.Helper()
	interval := routing.Interval{Start: time.Now().UTC().Add(-time.Hour), End: time.Now().UTC().Add(24 * time.Hour)}
	r := routing.Rule{Interval: interval, Environment: "test", Kind: "operation", Key: "c:POST /apply", Team: "desk"}
	putRoute(admin, "directory", "overlap", 0, map[string]any{"rules": []routing.Rule{r, r}}, 422)
	putRoute(admin, "directory", "directory", 0, map[string]any{"rules": []routing.Rule{r}, "schedules": map[string][]int{"P1": {0, 5, 10, 15}, "P3": {0, 5, 10, 15}}}, 200)
	s := routing.Shift{Interval: interval, Zone: "UTC", Team: "desk", Member: "other-tenant"}
	putRoute(admin, "rotations", "foreign", 1, map[string]any{"shifts": []routing.Shift{s}}, 422)
	s.Member = "dev"
	putRoute(admin, "rotations", "rotations", 1, map[string]any{"shifts": []routing.Shift{s}}, 200)
}
func TestDirectoryC52(t *testing.T) {
	t.Setenv("CHARLOTTE_FAULT_TENANTS", t.Name())
	base, password := setupCases(t)
	admin := caseBrowser(t, base, password, "admin")
	setupDuty(t, admin)
	var d routing.Directory
	admin.caseJSON(admin.caseRequest("/routing/directory", "", "", nil), &d, 200)
	if d.Version != 2 || len(d.Shifts) != 1 {
		t.Fatal(d)
	}
	alice := caseBrowser(t, base, password, "alice")
	alice.caseJSON(alice.caseRequest("/routing/directory", "", "", nil), nil, 403)
}

func verifyPage(t *testing.T, c chainCase, admin client, oldToken string) {
	t.Helper()
	var d routing.Directory
	admin.caseJSON(admin.caseRequest("/routing/directory", "", "", nil), &d, 200)
	d.Shifts[0].Substitute = true
	for level := 1; level < 4; level++ {
		shift := d.Shifts[0]
		shift.Level = level
		d.Shifts = append(d.Shifts, shift)
	}
	putRoute(admin, "rotations", "change-duty", 2, map[string]any{"shifts": d.Shifts}, 200)
	var p struct {
		Token       string
		CaseVersion int
	}
	c.alice.caseJSON(c.alice.caseRequest(c.path+"/routing", "", "", nil), &p, 200)
	tag := fmt.Sprintf(`"%d"`, p.CaseVersion)
	path := c.path + "/pages"
	confirm := func(token, key string, want int) {
		c.alice.caseJSON(c.alice.caseRequest(path, key, tag, map[string]string{"token": token, "reason": "合成定位已核對"}), nil, want)
	}
	send := func(who client, target, key, tag string, body map[string]string, want int) {
		t.Helper()
		who.caseJSON(who.caseRequest(target, key, tag, body), nil, want)
	}
	send(c.dev, path, "role", tag, map[string]string{"token": p.Token, "reason": "合成"}, 403)
	send(c.alice, path, "blank", tag, map[string]string{"token": p.Token, "reason": " "}, 422)
	send(c.alice, path, "long", tag, map[string]string{"token": p.Token, "reason": strings.Repeat("a", 1001)}, 422)
	send(c.alice, path, "unknown", tag, map[string]string{"token": p.Token, "reason": "合成", "extra": "x"}, 400)
	send(c.alice, path, "version", `"999"`, map[string]string{"token": p.Token, "reason": "合成"}, 409)
	send(c.alice, path, "incident", tag, map[string]string{"token": p.Token, "reason": "合成", "incidentId": "missing"}, 404)
	confirm(oldToken, "stale", 409)
	confirm(p.Token, "confirm", 200)
	confirm(p.Token, "confirm", 200)
	confirm(p.Token, "duplicate", 409)
	type page struct {
		ID, State, ClaimedBy string
		Version              int
		Received, Sent       bool
	}
	var list []page
	read := func() { c.alice.caseJSON(c.alice.caseRequest(path, "", "", nil), &list, 200) }
	eventually(t, func() bool { read(); return len(list) == 1 && list[0].Sent })
	if list[0].Received {
		t.Fatal("unverified receipt")
	}
	var notices struct{ Items []struct{ ID, Kind string } }
	c.dev.caseJSON(c.dev.caseRequest("/notifications", "", "", nil), &notices, 200)
	if len(notices.Items) != 1 || notices.Items[0].Kind != "fault_page" {
		t.Fatal(notices)
	}
	c.dev.caseJSON(c.dev.caseRequest("/notifications/"+notices.Items[0].ID+"/read", "receipt", "", map[string]string{}), nil, 200)
	read()
	if !list[0].Received {
		t.Fatal(list)
	}
	action := path + "/" + list[0].ID
	version := fmt.Sprintf(`"%d"`, list[0].Version)
	c.alice.caseJSON(c.alice.caseRequest(action+"/claim", "wrong", version, map[string]string{}), nil, 403)
	send(c.alice, action+"/cancel", "blank-cancel", version, map[string]string{"reason": " "}, 422)
	send(c.alice, action+"/cancel", "old-cancel", `"999"`, map[string]string{"reason": "更正"}, 409)
	send(c.dev, path+"/missing/claim", "missing-claim", version, map[string]string{}, 404)
	c.alice.caseJSON(c.alice.caseRequest(action+"/cancel", "correct", version, map[string]string{"reason": "更正"}), nil, 200)
	c.dev.caseJSON(c.dev.caseRequest(action+"/claim", "cancelled", version, map[string]string{}), nil, 409)
	confirm(p.Token, "reconfirm", 200)
	eventually(t, func() bool { read(); return len(list) == 2 && list[0].Sent })
	version = fmt.Sprintf(`"%d"`, list[0].Version)
	action = path + "/" + list[0].ID + "/claim"
	responses := make(chan int, 2)
	for _, key := range []string{"claim", "race"} {
		req := c.dev.caseRequest(action, key, version, map[string]string{})
		go func() {
			res, err := c.dev.http.Do(req)
			if err != nil {
				responses <- 0
				return
			}
			res.Body.Close()
			responses <- res.StatusCode
		}()
	}
	if a, b := <-responses, <-responses; min(a, b) != 200 || max(a, b) != 409 {
		t.Fatalf("competing claims: %d %d", a, b)
	}
	read()
	if list[0].State != "claimed" || list[0].ClaimedBy == "" || list[1].State != "cancelled" {
		t.Fatal(list)
	}
	for id, last := range map[string]string{list[0].ID: "page.claimed", list[1].ID: "page.cancelled"} {
		var trail struct {
			Items []struct{ Action, Result string }
		}
		admin.caseJSON(admin.caseRequest("/audit?resourceId="+id, "", "", nil), &trail, 200)
		if len(trail.Items) < 2 || trail.Items[0].Action != last {
			t.Fatalf("trail of %s: %+v", last, trail)
		}
	}
	var detail caseDetail
	c.alice.caseJSON(c.alice.caseRequest(c.path, "", "", nil), &detail, 200)
	if detail.Record.OwnerID != "" {
		t.Fatal("claim changed case owner")
	}

	c.dev.caseJSON(c.dev.caseRequest(path+"/"+list[0].ID+"/review", "review", fmt.Sprintf(`"%d"`, list[0].Version), map[string]bool{"correct": true}), nil, 200)
	var stats struct {
		Paging struct {
			Correct, Undecided int
			P90Seconds         *float64
		}
	}
	c.dev.caseJSON(c.dev.caseRequest("/metrics", "", "", nil), &stats, 200)
	if stats.Paging.Correct != 1 || stats.Paging.Undecided != 1 || stats.Paging.P90Seconds == nil {
		t.Fatal(stats)
	}
	peer := report(c.alice, "shared-peer", "portal", "E-17")
	incident := linkIncident(t, c.dev, []string{detail.Record.ID, peer.Record.ID})
	confirm(p.Token, "omit-incident", 409)
	body := map[string]string{"token": p.Token, "reason": "共用異常", "incidentId": incident.ID}
	c.alice.caseJSON(c.alice.caseRequest(path, "common", tag, body), nil, 200)
	c.alice.caseJSON(c.alice.caseRequest(path, "repeat-common", tag, body), nil, 409)
	eventually(t, func() bool { read(); return len(list) == 3 && list[0].Sent })
	db := database(t)
	shared := list[0].ID
	var related []page
	c.alice.caseJSON(c.alice.caseRequest("/cases/"+peer.Record.ID+"/pages", "", "", nil), &related, 200)
	if len(related) != 1 || related[0].ID != shared {
		t.Fatal(related)
	}
	advance := func(minutes int) {
		_, err := db.Exec(t.Context(), `WITH due AS (UPDATE fault_pages SET confirmed_at=now()-$3::int*interval '1 minute'
 WHERE tenant_id=$1 AND id=$2 RETURNING job_id) UPDATE jobs SET run_at=now() WHERE tenant_id=$1 AND id IN(SELECT job_id FROM due)`, t.Name(), shared, minutes)
		must(t, err)
	}
	// Force a unique-key failure in the inbox and verify transaction rollback.
	collision := "page:" + shared + ":2"
	_, err := db.Exec(t.Context(), `INSERT INTO notifications(tenant_id,event_key,kind,case_id,recipient_id,title,created_at)
 SELECT tenant_id,$3,kind,case_id,recipient_id,'synthetic collision',now() FROM notifications WHERE tenant_id=$1 AND event_key=$2`,
		t.Name(), "page:"+shared+":0", collision)
	must(t, err)
	advance(11)
	eventually(t, func() bool {
		var retry bool
		must(t, db.QueryRow(t.Context(), `SELECT j.status='pending' AND j.generation>=2 AND p.level=0
 FROM jobs j JOIN fault_pages p ON p.tenant_id=j.tenant_id AND p.job_id=j.id WHERE p.tenant_id=$1 AND p.id=$2`, t.Name(), shared).Scan(&retry))
		return retry
	})
	_, err = db.Exec(t.Context(), "DELETE FROM notifications WHERE tenant_id=$1 AND event_key=$2", t.Name(), collision)
	must(t, err)
	// Simulate a crashed worker whose lease is available for takeover.
	_, err = db.Exec(t.Context(), `UPDATE jobs SET status='running',worker_id='stopped',lease_until=now()-interval '1 second'
 WHERE tenant_id=$1 AND id=(SELECT job_id FROM fault_pages WHERE tenant_id=$1 AND id=$2)`, t.Name(), shared)
	must(t, err)
	eventually(t, func() bool {
		var levels []int
		must(t, db.QueryRow(t.Context(), "SELECT array_agg(level ORDER BY level) FROM fault_dispatches WHERE tenant_id=$1 AND page_id=$2", t.Name(), shared).Scan(&levels))
		return len(levels) == 2 && levels[0] == 0 && levels[1] == 2
	})
	_, err = db.Exec(t.Context(), "UPDATE memberships SET active=false,version=version+1 WHERE tenant_id=$1 AND id='dev'", t.Name())
	must(t, err)
	advance(16)
	eventually(t, func() bool {
		read()
		for _, item := range list {
			if item.ID == shared && item.State == "manual" {
				return true
			}
		}
		return false
	})
	// Age just this tenant's closed case. Dispatches and reviews must leave
	// with the case while the purge receipt remains.
	admin.patchSettings("retention", `"0"`, map[string]any{"retentionDays": map[string]int{"case": 30}}, 200)
	_, err = db.Exec(t.Context(), `UPDATE case_files SET status='closed',updated_at=now()-interval '31 days' WHERE tenant_id=$1 AND id=$2`, t.Name(), detail.Record.ID)
	must(t, err)
	_, err = db.Exec(t.Context(), "UPDATE jobs SET run_at=now() WHERE kind='purge_expired' AND tenant_id=$1", t.Name())
	must(t, err)
	eventually(t, func() bool {
		var cleared bool
		must(t, db.QueryRow(t.Context(), `SELECT NOT EXISTS(SELECT FROM fault_pages WHERE tenant_id=$1)
 AND NOT EXISTS(SELECT FROM fault_dispatches WHERE tenant_id=$1)
 AND NOT EXISTS(SELECT FROM notifications WHERE tenant_id=$1 AND case_id=$2)
 AND EXISTS(SELECT FROM audit_events WHERE tenant_id=$1 AND resource_id=$2 AND action='retention:case')`, t.Name(), detail.Record.ID).Scan(&cleared))
		return cleared
	})
}

func TestFaultRecoveryC59(t *testing.T) {
	t.Setenv("CHARLOTTE_FAULT_TENANTS", "")
	base, password := setupCaseAPI(t, "api")
	alice := caseBrowser(t, base, password, "alice")
	old := alice.createCase()
	path := "/cases/" + old.Record.ID
	alice.caseJSON(alice.caseRequest(path+"/fault-graph", "", "", nil), nil, 404)

	enabled, _ := start(t, "api", 200, "CHARLOTTE_ORIGIN=http://127.0.0.1", "CHARLOTTE_FAULT_TENANTS="+t.Name())
	reader := caseBrowser(t, enabled, password, "alice")
	var graph struct {
		Revision int
		Nodes    []any
		Gaps     []string
	}
	reader.caseJSON(reader.caseRequest(path+"/fault-graph", "", "", nil), &graph, 200)
	if graph.Revision != 0 || len(graph.Nodes) != 0 || len(graph.Gaps) == 0 {
		t.Fatal(graph)
	}
	if alice.readCase(path).Record != old.Record {
		t.Fatal("reading an old case changed it")
	}
}
