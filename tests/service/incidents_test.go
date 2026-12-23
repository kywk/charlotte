//go:build integration

package service

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"
)

type incidentDetail struct {
	ID, Status, Progress string
	Version              int
	CaseIDs              []string
}

func (i incidentDetail) tag() string { return fmt.Sprintf(`"%d"`, i.Version) }

func (i incidentDetail) checkLinks(t *testing.T, ids []string) {
	t.Helper()
	got, want := slices.Clone(i.CaseIDs), slices.Clone(ids)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("incident %s links: got %v, want %v", i.ID, got, want)
	}
}

func linkIncident(t *testing.T, dev client, ids []string) incidentDetail {
	t.Helper()
	var created, linked incidentDetail
	dev.caseJSON(dev.caseRequest("/incidents", "incident", "", map[string]string{
		"title": "申請送出失敗",
	}), &created, 201)
	if created.ID == "" || len(created.CaseIDs) != 0 {
		t.Fatalf("unexpected new incident: %+v", created)
	}
	dev.caseJSON(dev.caseRequest("/incidents/"+created.ID+"/cases", "link", created.tag(), map[string]any{
		"caseIds": ids, "reason": "工程主管確認同一故障",
	}), &linked, 200)
	if linked.ID != created.ID || linked.Version <= created.Version {
		t.Fatalf("unexpected link response: %+v", linked)
	}
	linked.checkLinks(t, ids)
	return linked
}

func incidentAction(t *testing.T, c client, d caseDetail, op, reason, status string) caseDetail {
	t.Helper()
	body := map[string]string{"action": op}
	if reason != "" {
		body["reason"] = reason
	}
	var next caseDetail
	c.caseJSON(c.caseRequest("/cases/"+d.Record.ID+"/actions", op+"-"+d.Record.ID, d.tag(), body), &next, 200)
	if next.Record.ID != d.Record.ID || next.Record.Status != status || next.Record.Version <= d.Record.Version {
		t.Fatalf("%s: %+v", op, next.Record)
	}
	return next
}

func replyAndClose(t *testing.T, c client, d caseDetail, message string) caseDetail {
	t.Helper()
	var replied caseDetail
	c.caseJSON(c.caseRequest("/cases/"+d.Record.ID+"/replies", "reply-"+d.Record.ID, d.tag(), map[string]any{
		"channel": "phone", "body": message, "confirmed": true, "contactedAt": time.Now().UTC().Format(time.RFC3339Nano),
	}), &replied, 201)
	if replied.Record.ID != d.Record.ID || replied.Record.Version <= d.Record.Version {
		t.Fatalf("unexpected reply: %+v", replied.Record)
	}
	resolved := incidentAction(t, c, replied, "resolve", "", "resolved")
	return incidentAction(t, c, resolved, "close", "已確認恢復", "closed")
}

func checkCaseUnchanged(t *testing.T, c client, before caseDetail) {
	t.Helper()
	got := c.readCase("/cases/" + before.Record.ID)
	if got.Record != before.Record || !slices.Equal(got.Events, before.Events) {
		t.Fatalf("case changed: before %+v, after %+v", before, got)
	}
}

func TestC12(t *testing.T) {
	base, password := setupCases(t)
	alice := caseBrowser(t, base, password, "alice")
	bob := caseBrowser(t, base, password, "bob")
	dev := caseBrowser(t, base, password, "dev")
	a := alice.createCase()
	var b caseDetail
	alice.caseJSON(alice.caseRequest("/cases", "second", "", map[string]string{"description": "再次送出申請失敗"}), &b, 201)
	if a.Record.Number == b.Record.Number || a.Record.ID == b.Record.ID {
		t.Fatal("reports must have separate case numbers and IDs")
	}
	linkIncident(t, dev, []string{a.Record.ID, b.Record.ID})
	a = incidentAction(t, alice, alice.readCase("/cases/"+a.Record.ID), "claim", "", "working")
	b = incidentAction(t, bob, bob.readCase("/cases/"+b.Record.ID), "claim", "", "working")
	if a.Record.OwnerID != t.Name()+"-alice" || b.Record.OwnerID != t.Name()+"-bob" {
		t.Fatalf("unexpected owners: %q, %q", a.Record.OwnerID, b.Record.OwnerID)
	}
	a = incidentAction(t, dev, a, "submit_result", "已重新送出", "pending_reply")
	b = incidentAction(t, dev, b, "submit_result", "已補登申請", "pending_reply")
	a = replyAndClose(t, alice, a, "已確認重新送出成功")
	checkCaseUnchanged(t, bob, b)
	bob.caseJSON(bob.caseRequest("/cases/"+b.Record.ID+"/actions", "before-contact", b.tag(), map[string]string{"action": "resolve"}), nil, 409, 422)
	b = replyAndClose(t, bob, b, "已確認補登成功")
	checkCaseUnchanged(t, alice, a)
	a = incidentAction(t, alice, a, "reopen", "再次送出失敗", "working")
	checkCaseUnchanged(t, bob, b)
	b = incidentAction(t, bob, b, "reopen", "補登資料需更正", "working")
	checkCaseUnchanged(t, alice, a)
	checkCaseUnchanged(t, bob, b)
}

func TestC18(t *testing.T) {
	const total, confirmed = 300, 280
	base, password := setupCases(t)
	alice := caseBrowser(t, base, password, "alice")
	bob := caseBrowser(t, base, password, "bob")
	dev := caseBrowser(t, base, password, "dev")
	ids := make([]string, total)
	recipients := make(map[string]string, confirmed)
	seen := make(map[string]bool, total)
	for n := range total {
		creator, name := alice, "alice"
		if n%2 == 1 {
			creator, name = bob, "bob"
		}
		var d caseDetail
		creator.caseJSON(creator.caseRequest("/cases", fmt.Sprintf("intake-%d", n), "", map[string]string{
			"description": "送出申請時失敗",
		}), &d, 201)
		id := d.Record.ID
		if seen[id] || d.Record.OwnerID != "" {
			t.Fatalf("expected distinct unassigned case %d: %+v", n, d.Record)
		}
		seen[id], ids[n] = true, id
		if n < confirmed {
			recipients[id] = t.Name() + "-" + name
		}
	}
	linked := linkIncident(t, dev, ids[:confirmed])
	// 保留一件已回覆結案、一件待聯絡，其餘未指派。
	first := incidentAction(t, bob, bob.readCase("/cases/"+ids[0]), "claim", "", "working")
	first = incidentAction(t, dev, first, "submit_result", "已個別補登", "pending_reply")
	closed := replyAndClose(t, bob, first, "確認補登成功")
	second := incidentAction(t, alice, alice.readCase("/cases/"+ids[1]), "claim", "", "working")
	pending := incidentAction(t, dev, second, "submit_result", "已重新送出", "pending_reply")
	recipients[ids[0]], recipients[ids[1]] = t.Name()+"-bob", t.Name()+"-alice"
	before := []caseDetail{closed, pending}
	for _, id := range []string{ids[2], ids[confirmed-1], ids[confirmed], ids[total-1]} {
		before = append(before, alice.readCase("/cases/"+id))
	}

	ctx, db := t.Context(), database(t)
	const query = "SELECT case_id, recipient_id FROM notification_outbox WHERE tenant_id=$1 AND incident_id=$2"
	var count int
	must(t, db.QueryRow(ctx, "SELECT count(*) FROM ("+query+") AS notices", t.Name(), linked.ID).Scan(&count))
	if count != 0 {
		t.Fatalf("got %d notifications before repair", count)
	}
	path := "/incidents/" + linked.ID
	const progress = "已修復送出功能"
	req := dev.caseRequest(path, "repair", linked.tag(), map[string]string{"status": "fixed", "progress": progress})
	req.Method = http.MethodPatch
	var updated, current incidentDetail
	dev.caseJSON(req, &updated, 200)
	dev.caseJSON(dev.caseRequest(path, "", "", nil), &current, 200)
	if updated.Version <= linked.Version || current.Version != updated.Version || current.ID != linked.ID || current.Status != "fixed" || current.Progress != progress {
		t.Fatalf("repair not persisted: %+v", current)
	}
	current.checkLinks(t, ids[:confirmed])
	rows, err := db.Query(ctx, query, t.Name(), linked.ID)
	must(t, err)
	defer rows.Close()
	for rows.Next() {
		var id, recipient string
		must(t, rows.Scan(&id, &recipient))
		if want, ok := recipients[id]; !ok || recipient != want {
			t.Fatalf("unexpected or duplicate notification for %s: got %q, want %q", id, recipient, want)
		}
		delete(recipients, id)
	}
	must(t, rows.Err())
	if len(recipients) != 0 {
		t.Fatalf("missing %d notifications", len(recipients))
	}
	for _, d := range before {
		checkCaseUnchanged(t, alice, d)
	}
}
