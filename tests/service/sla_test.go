//go:build integration

package service

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"charlotte/internal/sla"
)

func TestC17(t *testing.T) {
	base, password := setupCases(t)
	admin := caseBrowser(t, base, password, "admin")
	alice := caseBrowser(t, base, password, "alice")

	res, err := admin.http.Do(admin.caseRequest("/settings", "", "", nil))
	must(t, err)
	defer res.Body.Close()
	tag := res.Header.Get("ETag")
	if res.StatusCode != 200 || tag == "" {
		t.Fatalf("GET /settings: %d, ETag %q", res.StatusCode, tag)
	}
	calendar := sla.Default()
	for i, target := range calendar.Targets {
		if target.Priority == "P2" {
			calendar.Targets[i] = sla.Target{Priority: "P2", FirstMinutes: 0, ResolveMinutes: 0}
		}
	}
	patch := admin.caseRequest("/settings", "calendar", tag, map[string]any{"calendar": calendar})
	patch.Method = http.MethodPatch
	admin.caseJSON(patch, nil, 200)

	// Hold this tenant's job from insertion so even an immediate poll cannot win the race.
	db := database(t)
	ctx := t.Context()
	_, err = db.Exec(ctx, `
		CREATE FUNCTION delay_c17_job() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			NEW.run_at := now() + interval '1 hour';
			RETURN NEW;
		END $$;
		CREATE TRIGGER delay_c17_job BEFORE INSERT ON jobs
		FOR EACH ROW WHEN (NEW.tenant_id = 'TestC17') EXECUTE FUNCTION delay_c17_job()`)
	must(t, err)
	defer func() {
		_, err := db.Exec(ctx, "DROP TRIGGER delay_c17_job ON jobs; DROP FUNCTION delay_c17_job()")
		must(t, err)
	}()

	var created caseDetail
	alice.caseJSON(alice.caseRequest("/cases", "intake", "", map[string]any{
		"description": "送出申請時失敗", "priority": "P2",
		"clues": map[string]string{"traceId": "0123456789abcdef0123456789abcdef", "occurredAt": "2026-01-02T10:15:00+08:00"},
	}), &created, 201)
	path := "/cases/" + created.Record.ID
	var replied, waiting caseDetail
	alice.caseJSON(alice.caseRequest(path+"/replies", "contact", created.tag(), map[string]any{
		"channel": "phone", "body": "已電話告知受理，請補充畫面", "confirmed": true,
		"contactedAt": time.Now().UTC().Format(time.RFC3339Nano),
	}), &replied, 201)
	alice.caseJSON(alice.caseRequest(path+"/actions", "request-clues", replied.tag(), map[string]string{
		"action": "request_clues", "reason": "等待錯誤畫面",
	}), &waiting, 200)
	if waiting.Record.Status != "waiting" || waiting.Record.Progress != "searching" {
		t.Fatalf("before worker: %+v", waiting.Record)
	}
	result, err := db.Exec(ctx, `
		UPDATE jobs j SET run_at=now() FROM investigations i
		WHERE j.tenant_id=i.tenant_id AND j.id=i.job_id AND j.status='pending'
		AND i.tenant_id=$1 AND i.case_id=$2`, t.Name(), created.Record.ID)
	must(t, err)
	if result.RowsAffected() != 1 {
		t.Fatalf("released %d investigation jobs", result.RowsAffected())
	}

	eventually(t, func() bool {
		var detail struct {
			Record struct {
				ID, Status, Progress, Priority string
				Version                        int
				FirstReplyDue                  json.RawMessage
				ResolutionDue                  time.Time
			}
		}
		alice.caseJSON(alice.caseRequest(path, "", "", nil), &detail, 200)
		r := detail.Record
		if r.ID != created.Record.ID || r.Status != "waiting" || r.Version != waiting.Record.Version {
			t.Fatalf("worker changed waiting case: %+v, expected version %d", r, waiting.Record.Version)
		}
		if r.Progress != "completed" {
			return false
		}
		if r.Priority != "P2" || r.FirstReplyDue != nil || r.ResolutionDue.IsZero() || !r.ResolutionDue.Before(time.Now()) {
			t.Fatalf("unexpected deadlines after first reply: %+v", r)
		}
		return true
	})
	list := alice.request("GET", "/cases?due=overdue", 200, nil)
	if len(list.Items) != 1 || list.Items[0].ID != created.Record.ID {
		t.Fatalf("overdue cases: %+v", list.Items)
	}
}
