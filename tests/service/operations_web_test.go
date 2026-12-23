//go:build integration

package service

import (
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestOperationsWorkbench(t *testing.T) {
	if os.Getenv("CHARLOTTE_BROWSER") != "1" {
		t.Skip("requires CHARLOTTE_BROWSER=1")
	}
	t.Setenv("CHARLOTTE_RETENTION", strings.ReplaceAll(`[{"tenantId":"T","category":"case","minDays":30,"maxDays":730},
  {"tenantId":"T","category":"draft","minDays":7,"maxDays":90}]`, `"T"`, `"`+t.Name()+`"`))
	lab := newNotifyLab(t, "all", "hook")
	base := strings.TrimSuffix(lab.admin.api, "/api/v1")
	// The receiver refuses the first notice, so only a person can send it again.
	lab.respond([]int{400}, nil)
	d := lab.assign(lab.open(lab.alice), "bob")
	lab.await("channel=webhook&state=failed", "rejected")
	var incident struct {
		ID      string
		Version int
	}
	lab.dev.caseJSON(lab.dev.caseRequest("/incidents", "incident", "", map[string]any{"title": "合成異常"}), &incident, 201)
	lab.dev.caseJSON(lab.dev.caseRequest("/incidents/"+incident.ID+"/cases", "link", `"1"`, map[string]any{"caseIds": []string{d.Record.ID}, "reason": "同一錯誤"}), nil, 200)
	fixed := lab.dev.caseRequest("/incidents/"+incident.ID, "fixed", `"2"`, map[string]any{"status": "fixed", "progress": "合成修復完成"})
	fixed.Method = http.MethodPatch
	lab.dev.caseJSON(fixed, nil, 200)
	lab.await("channel=webhook&state=delivered", "delivered")
	// A grant that was withdrawn after it had been chosen.
	lab.exec(`UPDATE case_policies SET settings=jsonb_set(settings,'{destinationRefs}','["hook","retired"]') WHERE tenant_id=$1`, t.Name())
	t.Setenv("CASE_NUMBER", d.Record.Number)
	workbench(t, "http://"+address(t), base, lab.password, "operations.spec.ts")
	hooks, _ := lab.received()
	if !slices.ContainsFunc(hooks[1:], func(h received) bool { return h.id == hooks[0].id }) {
		t.Fatalf("a manual retry must repeat the same event: %+v", hooks)
	}
}
