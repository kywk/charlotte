//go:build integration

package service

import "testing"

func report(c client, key, system, code string) caseDetail {
	c.t.Helper()
	var d caseDetail
	c.caseJSON(c.caseRequest("/cases", key, "", map[string]any{"description": "送出申請失敗", "systemId": system, "clues": map[string]string{"errorCode": code}}), &d, 201)
	return d
}

func TestSimilarReports(t *testing.T) {
	db, dsn := isolatedSchema(t)
	password := seedCases(t, db)
	base, _ := start(t, "api", 200, "CHARLOTTE_ORIGIN=http://127.0.0.1", "CHARLOTTE_DATABASE_URL="+dsn)
	alice := caseBrowser(t, base, password, "alice")
	eve := caseBrowser(t, base, password, "eve")
	_, err := db.Exec(t.Context(), "INSERT INTO team_systems VALUES ($1,'other','portal')", t.Name())
	must(t, err)
	target := report(alice, "target", "portal", "E-17")
	path := "/cases/" + target.Record.ID + "/similar"
	check := func(want int) {
		var got struct{ Count int }
		alice.caseJSON(alice.caseRequest(path, "", "", nil), &got, 200)
		if got.Count != want {
			t.Fatalf("similar %+v want %d", got, want)
		}
	}
	report(eve, "hidden", "portal", "E-17")
	eve.caseJSON(eve.caseRequest(path, "", "", nil), nil, 404)
	report(alice, "different", "portal", "E-18")
	check(0)
	peer := report(alice, "peer", "portal", "e-17")
	check(1)
	_, err = db.Exec(t.Context(), "UPDATE case_files SET received_at=now()-interval '16 minutes' WHERE tenant_id=$1 AND id=$2", t.Name(), peer.Record.ID)
	must(t, err)
	check(0)
}
