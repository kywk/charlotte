//go:build integration

package service

import (
	"os"
	"testing"
)

func TestUpkeepWorkbench(t *testing.T) {
	if os.Getenv("CHARLOTTE_BROWSER") != "1" {
		t.Skip("requires CHARLOTTE_BROWSER=1")
	}
	db, dsn := isolatedSchema(t)
	password := seedCases(t, db)
	base, _ := start(t, "api", 200, "CHARLOTTE_ORIGIN=http://127.0.0.1", "CHARLOTTE_DATABASE_URL="+dsn)
	alice, dev := caseBrowser(t, base, password, "alice"), caseBrowser(t, base, password, "dev")
	var d caseDetail
	alice.caseJSON(alice.caseRequest("/cases", "case", "", map[string]any{"description": "合成閘道逾時", "systemId": "portal",
		"clues": map[string]string{"traceId": "ab12cd34ef567890"}}), &d, 201)
	dev.caseJSON(dev.caseRequest("/incidents", "incident", "", map[string]any{"title": "合成閘道中斷"}), nil, 201)
	_, err := db.Exec(t.Context(), `INSERT INTO articles(tenant_id,author_id,title,symptoms,confirmed_cause,solution,audiences,status,created_at,reviewed_at)
 VALUES($1,$2,'合成閘道案例','合成症狀','合成原因','合成解法',ARRAY['desk'],'approved',now(),now())`, t.Name(), t.Name()+"-alice")
	must(t, err)
	workbench(t, "http://"+address(t), base, password, "upkeep.spec.ts")
}
