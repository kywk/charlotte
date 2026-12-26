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
	_, err = db.Exec(t.Context(), "INSERT INTO systems VALUES ($1,'mobile','行動申請')", t.Name())
	must(t, err)
	_, err = db.Exec(t.Context(), "INSERT INTO team_systems VALUES ($1,'desk','mobile')", t.Name())
	must(t, err)
	mobile := report(alice, "mobile", "mobile", "E-17")
	dev := caseBrowser(t, base, password, "dev")
	inc := linkIncident(t, dev, []string{peer.Record.ID, mobile.Record.ID})
	var got struct {
		Count   int
		Impacts []struct {
			ID             string
			Linked         bool
			Cases, Systems int
		}
	}
	alice.caseJSON(alice.caseRequest(path, "", "", nil), &got, 200)
	if got.Count != 1 || len(got.Impacts) != 1 || got.Impacts[0].ID != inc.ID || got.Impacts[0].Linked || got.Impacts[0].Cases != 2 || got.Impacts[0].Systems != 2 {
		t.Fatal(got)
	}
	alice.caseJSON(alice.caseRequest("/cases/"+mobile.Record.ID+"/similar", "", "", nil), &got, 200)
	if got.Count != 0 || len(got.Impacts) != 1 || !got.Impacts[0].Linked {
		t.Fatal(got)
	}
	_, err = db.Exec(t.Context(), "UPDATE case_files SET received_at=now()-interval '16 minutes' WHERE tenant_id=$1 AND id=$2", t.Name(), peer.Record.ID)
	must(t, err)
	check(0)
}
