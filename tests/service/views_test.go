//go:build integration

package service

import (
	"testing"
)

func TestCaseViews(t *testing.T) {
	base, password := setupCases(t)
	db := database(t)
	alice := caseBrowser(t, base, password, "alice")
	// Every case starts with distant deadlines, and each one then differs in one way.
	open := func(name, change string) string {
		t.Helper()
		var d caseDetail
		alice.caseJSON(alice.caseRequest("/cases", name, "", map[string]any{"description": name, "systemId": "portal", "priority": "P3"}), &d, 201)
		if _, err := db.Exec(t.Context(), `UPDATE case_files SET first_due=now()+interval '9 days',resolution_due=now()+interval '9 days'
 WHERE tenant_id=$1 AND id=$2`, t.Name(), d.Record.ID); err != nil {
			t.Fatal(err)
		}
		if change != "" {
			if _, err := db.Exec(t.Context(), "UPDATE case_files SET "+change+" WHERE tenant_id=$1 AND id=$2", t.Name(), d.Record.ID); err != nil {
				t.Fatal(err)
			}
		}
		return d.Record.ID
	}
	const near, past = "first_due=now()+interval '30 minutes'", "resolution_due=now()-interval '1 minute'"
	const owned = "status='working',owner_id=tenant_id||'-bob',"
	const pause = "status='waiting',owner_id=tenant_id||'-bob',waiting_since=now()-interval '5 minutes',calendar=jsonb_set(calendar,'{pauseOnWaiting}',"
	mine := open("mine", "status='working',owner_id=tenant_id||'-alice'")
	unclaimed := open("unclaimed", "")
	urgent := open("urgent", owned+"priority='P1'")
	soon := open("soon", owned+near)
	open("replied", owned+"first_reply_at=now(),"+near)
	both := open("both", owned+near+","+past)
	overdue := open("overdue", owned+past)
	reply := open("reply", "status='pending_reply',owner_id=tenant_id||'-bob'")
	open("paused", pause+"'true'),"+near)
	running := open("running", pause+"'false'),"+near)
	late := open("late", pause+"'true'),first_due=now()-interval '10 minutes'")
	open("frozen", pause+"'true'),first_due=now()-interval '1 minute'")
	open("resolved", owned+"priority='P1',"+past)
	if _, err := db.Exec(t.Context(), `UPDATE case_files SET status='resolved',resolved_at=now(),first_due=now()-interval '1 minute'
 WHERE tenant_id=$1 AND summary='resolved'`, t.Name()); err != nil {
		t.Fatal(err)
	}

	var counts map[string]int
	alice.caseJSON(alice.caseRequest("/cases/summary", "", "", nil), &counts, 200)
	want := map[string][]string{"mine": {mine}, "unclaimed": {unclaimed}, "urgent": {urgent}, "soon": {running, soon},
		"overdue": {late, overdue, both}, "reply": {reply}}
	if len(counts) != len(want)+1 || counts["all"] != 13 {
		t.Fatalf("counts: %v", counts)
	}
	for view, ids := range want {
		var got []string
		for _, item := range alice.request("GET", "/cases?view="+view, 200, nil).Items {
			got = append(got, item.ID)
		}
		same(t, view, got, ids...)
		if counts[view] != len(ids) {
			t.Errorf("%s: counted %d, listed %d", view, counts[view], len(ids))
		}
	}

	var narrow map[string]int
	alice.caseJSON(alice.caseRequest("/cases/summary?q=overdue&view=mine", "", "", nil), &narrow, 200)
	if narrow["all"] != 1 || narrow["overdue"] != 1 || narrow["mine"] != 0 {
		t.Errorf("filtered counts: %v", narrow)
	}
	eve := caseBrowser(t, base, password, "eve")
	var other map[string]int
	eve.caseJSON(eve.caseRequest("/cases/summary", "", "", nil), &other, 200)
	if other["all"] != 0 || other["overdue"] != 0 {
		t.Errorf("another team counted %v", other)
	}
	alice.request("GET", "/cases?view=unknown", 400, nil)
	alice.request("GET", "/cases/summary?due=unknown", 400, nil)
	caseBrowser(t, base, password, "admin").request("GET", "/cases/summary", 403, nil)
}
