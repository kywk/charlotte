//go:build integration

package service

import (
	"charlotte/internal/analysis"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestSharedIncidentWorkbench(t *testing.T) {
	if os.Getenv("CHARLOTTE_BROWSER") != "1" {
		t.Skip("requires CHARLOTTE_BROWSER=1")
	}
	_, dsn := isolatedSchema(t)
	t.Setenv("CHARLOTTE_DATABASE_URL", dsn)
	t.Setenv("CHARLOTTE_FAULT_TENANTS", t.Name())
	t.Setenv("CHARLOTTE_FAULT_LABELS", `{"`+t.Name()+`":{"a":"受理","b":"申請","c":"驗證"}}`)
	agent := threeAgents()[0]
	agent.serve(t)
	agent.answer(func(_ int, p analysis.Packet) turn {
		a := verdict(p)
		a.NextSteps = []string{"請驗證團隊核對規則版本，並確認申請是否已入件。"}
		a.Hypotheses[0].Cause = "申請流程的驗證步驟可能異常"
		if os.Getenv("CHARLOTTE_FILM") != "" {
			time.Sleep(7 * time.Second)
		}
		return turn{reply: a}
	})
	p := agent.provider
	raw, err := json.Marshal([]analysis.Site{{TenantID: t.Name(), Mode: p.Mode, Endpoint: p.Endpoint, Model: p.Model, CredentialRef: p.CredentialRef, Credential: agent.credential("demo")}})
	must(t, err)
	t.Setenv("CHARLOTTE_ANALYSIS_SITES", string(raw))
	sites := sharedFaultSites()
	for _, s := range sites {
		s.event["errorCode"] = "E-17"
	}
	base, password := setupLogAPI(t, "all", sites...)
	admin := caseBrowser(t, base, password, "admin")
	lab := analysisLab{t: t, admin: admin}
	lab.use(agent)
	setupDuty(t, admin)
	bob := caseBrowser(t, base, password, "bob")
	one := report(bob, "one", "portal", "E-17")
	two := report(bob, "two", "portal", "E-17")
	linkIncident(t, caseBrowser(t, base, password, "dev"), []string{one.Record.ID, two.Record.ID})
	workbench(t, "http://"+address(t), base, password, "shared.spec.ts")
	if len(agent.received()) == 0 {
		t.Fatal("no analysis request")
	}
}
