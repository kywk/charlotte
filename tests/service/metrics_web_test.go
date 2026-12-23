//go:build integration

package service

import (
	"os"
	"testing"
	"time"
)

func TestMetricsWorkbench(t *testing.T) {
	if os.Getenv("CHARLOTTE_BROWSER") != "1" {
		t.Skip("requires CHARLOTTE_BROWSER=1")
	}
	db, dsn := isolatedSchema(t)
	password := seedCases(t, db)
	base, _ := start(t, "api", 200, "CHARLOTTE_ORIGIN=http://127.0.0.1", "CHARLOTTE_DATABASE_URL="+dsn)
	alice, dev, eve := caseBrowser(t, base, password, "alice"), caseBrowser(t, base, password, "dev"), caseBrowser(t, base, password, "eve")
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := db.Exec(t.Context(), sql, args...)
		must(t, err)
	}
	open := func(c client, key string) caseDetail {
		var d caseDetail
		c.caseJSON(c.caseRequest("/cases", key, "", map[string]any{"description": "合成統計案件 " + key}), &d, 201)
		return d
	}
	act := func(d caseDetail, key, path string, body map[string]any) caseDetail {
		var next caseDetail
		alice.caseJSON(alice.caseRequest("/cases/"+d.Record.ID+path, key, d.tag(), body), &next, 200, 201)
		return next
	}
	reply := func() map[string]any {
		return map[string]any{"channel": "phone", "body": "已說明處理結果", "confirmed": true, "contactedAt": time.Now().UTC().Format(time.RFC3339Nano)}
	}
	done, late, fresh := open(alice, "done"), open(alice, "late"), open(alice, "fresh")
	open(eve, "other-team")
	done = act(done, "claim", "/actions", map[string]any{"action": "claim"})
	done = act(done, "reply", "/replies", reply())
	done = act(done, "resolve", "/actions", map[string]any{"action": "resolve", "reason": "合成"})
	done = act(done, "close", "/actions", map[string]any{"action": "close", "reason": "合成"})
	done = act(done, "reopen", "/actions", map[string]any{"action": "reopen", "reason": "合成"})
	done = act(done, "reply-again", "/replies", reply())
	done = act(done, "resolve-again", "/actions", map[string]any{"action": "resolve", "reason": "合成"})

	var incident struct{ ID string }
	dev.caseJSON(dev.caseRequest("/incidents", "incident", "", map[string]any{"title": "合成異常"}), &incident, 201)
	dev.caseJSON(dev.caseRequest("/incidents/"+incident.ID+"/cases", "link", `"1"`,
		map[string]any{"caseIds": []string{done.Record.ID, late.Record.ID, fresh.Record.ID}, "reason": "同一錯誤"}), nil, 200)

	// The second round took 90 minutes. Noon keeps each group inside one day, and the first two days are adjacent.
	exec("UPDATE case_files SET period_start=resolved_at-interval '90 minutes' WHERE id=$1", done.Record.ID)
	exec("UPDATE case_files SET received_at=date_trunc('day',now(),'UTC')-interval '12 hours' WHERE id=ANY($1)", []string{done.Record.ID, fresh.Record.ID})
	exec(`UPDATE case_files SET received_at=date_trunc('day',now(),'UTC')-interval '36 hours',
  first_due=now()-interval '2 days',resolution_due=now()-interval '1 day' WHERE id=$1`, late.Record.ID)
	// More cases on one day than a page holds, all answered in time and still open.
	exec(`INSERT INTO case_files(tenant_id,creator_id,team_id,intake,summary,status,priority,received_at,updated_at,period_start,calendar,
  policy_version,first_due,first_reply_at,resolution_due)
 SELECT tenant_id,creator_id,team_id,'{}','合成案件','working',priority,s,s,s,calendar,0,s+interval '1 hour',s+interval '10 minutes',now()+interval '1 day'
 FROM case_files, generate_series(1,220), LATERAL (SELECT date_trunc('day',now(),'UTC')-interval '228 hours' s) moved WHERE id=$1`, fresh.Record.ID)
	workbench(t, "http://"+address(t), base, password, "metrics.spec.ts")
}
