//go:build integration

package service

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"charlotte/internal/sites"
)

func TestFilesWorkbench(t *testing.T) {
	if os.Getenv("CHARLOTTE_BROWSER") != "1" {
		t.Skip("requires CHARLOTTE_BROWSER=1")
	}
	lab := newAttachmentLab(t, "all", "format-only")
	// A second service of one kind has to be chosen by name.
	must(t, lab.server.Process.Kill())
	_ = lab.server.Wait()
	lab.sites = append(lab.sites, sites.Site{TenantID: t.Name(), ID: "vision-internal", Kind: sites.Multimodal, Endpoint: lab.service.url + "/v1", Model: "synthetic"})
	lab.base, lab.server = lab.start("all")
	lab.admin, lab.alice = lab.login("admin"), lab.login("alice")
	lab.settings(map[string]any{"recognitionEnabled": true})
	reviewer := t.Name() + "-rita"
	lab.exec("INSERT INTO principals(id,display_name) VALUES ($1,'rita')", reviewer)
	lab.exec(`INSERT INTO directory(tenant_id,principal_id,username,password_hash)
 SELECT tenant_id,$2,'rita',password_hash FROM directory WHERE tenant_id=$1 AND username='alice'`, t.Name(), reviewer)
	lab.exec("INSERT INTO memberships(tenant_id,id,principal_id,active) VALUES ($1,'rita',$2,true)", t.Name(), reviewer)
	lab.exec("INSERT INTO member_roles VALUES ($1,'rita','reviewer')", t.Name())

	var d caseDetail
	lab.alice.caseJSON(lab.alice.caseRequest("/cases", "solved", "", map[string]any{
		"description": "合成閘道送出失敗", "systemId": "portal", "contact": "0900-000-000"}), &d, 201)
	lab.exec("UPDATE case_files SET status='resolved' WHERE tenant_id=$1 AND id=$2", t.Name(), d.Record.ID)
	lab.exec(`INSERT INTO articles(tenant_id,case_id,author_id,title,symptoms,confirmed_cause,solution,audiences,created_at)
 VALUES($1,$2,$3,'合成自行提案','合成症狀','合成原因','合成解法',ARRAY['desk'],now())`, t.Name(), d.Record.ID, reviewer)

	lab.service.answer(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") == "image/jpeg" {
			// Outlast the worker's own limit, so the outcome is a real timeout.
			<-r.Context().Done()
			return
		}
		if r.URL.Path == "/ocr" {
			json.NewEncoder(w).Encode(map[string]string{"text": recognizedText})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"finish_reason": "stop", "message": map[string]string{"content": recognizedText}}}})
	})
	workbench(t, "http://"+address(t), lab.base, lab.password, "files.spec.ts")

	// One image, one approved PDF and one timeout. Text and refusals never leave.
	if sent := lab.service.received(); len(sent) != 3 {
		t.Fatalf("sent %d files", len(sent))
	}
}
