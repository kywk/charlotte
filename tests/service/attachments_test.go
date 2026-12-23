//go:build integration

package service

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"charlotte/internal/sites"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	recognizedText = "畫面追蹤碼 a1b2c3，錯誤碼 E1024"
	sampleText     = "送出後出現錯誤\n追蹤碼 d4e5f6\n錯誤碼 E2048\n"
	samplePDF      = "%PDF-1.4\n1 0 obj<</Type/Catalog>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n"
)

func samplePNG(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	must(t, png.Encode(&b, image.NewGray(image.Rect(0, 0, 4, 4))))
	return b.String()
}

type attachmentView struct {
	ID, Name, MediaType, State string
	Bytes                      int
}

type ticketView struct {
	ID, State, Reason string
	Clues             *struct{ TracePrefix, ErrorCode, Message string }
}

type outbound struct {
	path, contentType, authorization, requestID, body string
}

// recognizerDouble stands for both protocols and records everything it receives.
type recognizerDouble struct {
	url  string
	mu   sync.Mutex
	got  []outbound
	next func(http.ResponseWriter, *http.Request)
}

func newRecognizer(t *testing.T) *recognizerDouble {
	d := &recognizerDouble{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		d.mu.Lock()
		d.got = append(d.got, outbound{r.URL.Path, r.Header.Get("Content-Type"), r.Header.Get("Authorization"), r.Header.Get("X-Charlotte-Request-ID"), string(body)})
		next := d.next
		d.mu.Unlock()
		if next != nil {
			next(w, r)
			return
		}
		if r.URL.Path == "/ocr" {
			json.NewEncoder(w).Encode(map[string]string{"text": recognizedText})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"finish_reason": "stop", "message": map[string]string{"content": recognizedText}}}})
	}))
	t.Cleanup(server.Close)
	d.url = server.URL
	return d
}

func (d *recognizerDouble) received() []outbound {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]outbound(nil), d.got...)
}

func (d *recognizerDouble) answer(next func(http.ResponseWriter, *http.Request)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.next = next
}

type attachmentLab struct {
	t                        *testing.T
	db                       *pgxpool.Pool
	dsn, password, base, dir string
	service                  *recognizerDouble
	sites                    []sites.Site
	scanner                  any
	admin, alice, bob, eve   client
	server                   *exec.Cmd
}

func newAttachmentLab(t *testing.T, mode string, scanner any) *attachmentLab {
	t.Helper()
	lab := &attachmentLab{t: t, scanner: scanner, service: newRecognizer(t)}
	lab.db, lab.dsn = isolatedSchema(t)
	lab.password = seedCases(t, lab.db)
	var err error
	lab.dir, err = filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	lab.sites = []sites.Site{
		{TenantID: t.Name(), ID: "reader", Kind: sites.OCR, Endpoint: lab.service.url + "/ocr", Credential: "synthetic-credential"},
		{TenantID: t.Name(), ID: "vision", Kind: sites.Multimodal, Endpoint: lab.service.url + "/v1", Model: "synthetic", External: true},
	}
	lab.base, lab.server = lab.start(mode)
	lab.admin, lab.alice, lab.bob, lab.eve = lab.login("admin"), lab.login("alice"), lab.login("bob"), lab.login("eve")
	return lab
}

func (lab *attachmentLab) start(mode string) (string, *exec.Cmd) {
	lab.t.Helper()
	granted, err := json.Marshal(lab.sites)
	must(lab.t, err)
	storage, err := json.Marshal(map[string]any{"store": "file", "path": lab.dir, "scanner": lab.scanner})
	must(lab.t, err)
	return start(lab.t, mode, 200, "CHARLOTTE_ORIGIN=http://127.0.0.1", "CHARLOTTE_DATABASE_URL="+lab.dsn,
		"CHARLOTTE_ATTACHMENTS="+string(storage), "CHARLOTTE_RECOGNITION_SITES="+string(granted),
		`CHARLOTTE_RETENTION=[{"tenantId":"`+lab.t.Name()+`","category":"attachment","minDays":1,"maxDays":30}]`)
}

func (lab *attachmentLab) login(name string) client {
	return caseBrowser(lab.t, lab.base, lab.password, name)
}

func (lab *attachmentLab) settings(fields map[string]any) {
	lab.t.Helper()
	res, err := lab.admin.http.Do(lab.admin.caseRequest("/settings", "", "", nil))
	must(lab.t, err)
	res.Body.Close()
	req := lab.admin.caseRequest("/settings", rand.Text(), res.Header.Get("ETag"), fields)
	req.Method = http.MethodPatch
	lab.admin.caseJSON(req, nil, 200)
}

func (lab *attachmentLab) draft(c client) string {
	lab.t.Helper()
	return c.request("POST", "/drafts", 201, map[string]string{"description": "附上畫面"}, "Idempotency-Key", rand.Text()).ID
}

// problem sends the request and requires this exact refusal.
func (lab *attachmentLab) problem(c client, req *http.Request, status int, code string) {
	lab.t.Helper()
	res, err := c.http.Do(req)
	must(lab.t, err)
	defer res.Body.Close()
	var p struct{ Code string }
	must(lab.t, json.NewDecoder(res.Body).Decode(&p))
	if res.StatusCode != status || p.Code != code {
		lab.t.Fatalf("%s %s: got %d %s, want %d %s", req.Method, req.URL.Path, res.StatusCode, p.Code, status, code)
	}
}

func uploadRequest(c client, key, owner, id, name, content string) *http.Request {
	c.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	must(c.t, form.WriteField(owner, id))
	part, err := form.CreateFormFile("file", name)
	must(c.t, err)
	_, err = io.WriteString(part, content)
	must(c.t, err)
	must(c.t, form.Close())
	req := c.caseRequest("/attachments", key, "", nil)
	req.Method, req.Body, req.ContentLength = "POST", io.NopCloser(&body), int64(body.Len())
	req.Header.Set("Content-Type", form.FormDataContentType())
	return req
}

func (lab *attachmentLab) upload(c client, owner, id, name, content string) attachmentView {
	lab.t.Helper()
	var a attachmentView
	c.caseJSON(uploadRequest(c, rand.Text(), owner, id, name, content), &a, 201)
	if a.ID == "" || a.State != "scanning" || a.Bytes != len(content) {
		lab.t.Fatalf("upload: %+v", a)
	}
	return a
}

func (lab *attachmentLab) settled(c client, id string) attachmentView {
	lab.t.Helper()
	var a attachmentView
	eventually(lab.t, func() bool {
		c.caseJSON(c.caseRequest("/attachments/"+id, "", "", nil), &a, 200)
		return a.State != "scanning"
	})
	return a
}

func (lab *attachmentLab) ready(c client, owner, id, name, content string) attachmentView {
	lab.t.Helper()
	a := lab.settled(c, lab.upload(c, owner, id, name, content).ID)
	if a.State != "available" {
		lab.t.Fatalf("not available: %+v", a)
	}
	return a
}

func recognizeRequest(c client, id, key, method string, external bool, provider string) *http.Request {
	body := map[string]any{"method": method, "allowExternal": external}
	if provider != "" {
		body["providerId"] = provider
	}
	return c.caseRequest("/attachments/"+id+"/recognitions", key, "", body)
}

func (lab *attachmentLab) recognize(c client, id, method string, external bool) string {
	lab.t.Helper()
	var ticket ticketView
	c.caseJSON(recognizeRequest(c, id, rand.Text(), method, external, ""), &ticket, 202)
	return ticket.ID
}

func (lab *attachmentLab) ticket(c client, id string) ticketView {
	lab.t.Helper()
	var ticket ticketView
	c.caseJSON(c.caseRequest("/jobs/"+id, "", "", nil), &ticket, 200)
	if ticket.ID != id {
		lab.t.Fatalf("read another ticket: %+v", ticket)
	}
	return ticket
}

func (lab *attachmentLab) finished(c client, id string) ticketView {
	lab.t.Helper()
	var ticket ticketView
	eventually(lab.t, func() bool {
		ticket = lab.ticket(c, id)
		return ticket.State != "pending" && ticket.State != "running"
	})
	return ticket
}

func (lab *attachmentLab) exec(sql string, args ...any) {
	lab.t.Helper()
	_, err := lab.db.Exec(lab.t.Context(), sql, args...)
	must(lab.t, err)
}

func (lab *attachmentLab) count(sql string, args ...any) (n int) {
	lab.t.Helper()
	must(lab.t, lab.db.QueryRow(lab.t.Context(), sql, args...).Scan(&n))
	return n
}

func (lab *attachmentLab) files() int {
	lab.t.Helper()
	entries, err := os.ReadDir(lab.dir)
	must(lab.t, err)
	return len(entries)
}

// The three formats reach a person's review, each by the way approved for it.
func TestC32Recognition(t *testing.T) {
	t.Parallel()
	lab := newAttachmentLab(t, "all", "format-only")
	alice, draft := lab.alice, lab.draft(lab.alice)
	picture := samplePNG(t)
	text := lab.ready(alice, "draftId", draft, "log.txt", sampleText)
	shot := lab.ready(alice, "draftId", draft, `C:\Users\someone\畫面.png`, picture)
	pdf := lab.ready(alice, "draftId", draft, "../../report.pdf", samplePDF)
	if text.MediaType != "text/plain" || shot.MediaType != "image/png" || pdf.MediaType != "application/pdf" ||
		shot.Name != "畫面.png" || pdf.Name != "report.pdf" {
		t.Fatalf("metadata: %+v %+v %+v", text, shot, pdf)
	}

	// Text needs no approval and never leaves.
	got := lab.finished(alice, lab.recognize(alice, text.ID, "ocr", false))
	if got.State != "completed" || got.Clues == nil || got.Clues.TracePrefix != "d4e5f6" || got.Clues.ErrorCode != "E2048" {
		t.Fatalf("text: %+v", got)
	}

	refuse := func(id, method string, external bool, provider string, status int, code string) {
		t.Helper()
		lab.problem(alice, recognizeRequest(alice, id, rand.Text(), method, external, provider), status, code)
	}
	refuse(shot.ID, "ocr", true, "", 409, "recognition_disabled")
	lab.settings(map[string]any{"recognitionEnabled": true})
	refuse(shot.ID, "ocr", true, "other", 422, "provider_not_authorized")
	refuse(shot.ID, "ocr", true, "vision", 422, "provider_not_authorized")
	refuse(shot.ID, "multimodal", false, "", 422, "external_not_allowed")
	refuse(shot.ID, "guess", true, "", 400, "invalid_recognition")
	if n := lab.count("SELECT count(*) FROM recognitions"); n != 1 || len(lab.service.received()) != 0 {
		t.Fatalf("refusals left %d recognitions and %d requests", n, len(lab.service.received()))
	}

	ocr := lab.recognize(alice, shot.ID, "ocr", false)
	got = lab.finished(alice, ocr)
	if got.State != "completed" || got.Clues == nil || got.Clues.TracePrefix != "a1b2c3" || got.Clues.ErrorCode != "E1024" {
		t.Fatalf("ocr: %+v", got)
	}
	vision := lab.recognize(alice, pdf.ID, "multimodal", true)
	if got = lab.finished(alice, vision); got.State != "completed" || got.Clues.TracePrefix != "a1b2c3" {
		t.Fatalf("multimodal: %+v", got)
	}
	sent := lab.service.received()
	if len(sent) != 2 || sent[0] != (outbound{"/ocr", "image/png", "Bearer synthetic-credential", ocr, picture}) {
		t.Fatalf("ocr request: %d sent", len(sent))
	}
	if sent[1].path != "/v1/chat/completions" || sent[1].requestID != vision || sent[1].authorization != "" ||
		!strings.Contains(sent[1].body, "data:application/pdf;base64,"+base64.StdEncoding.EncodeToString([]byte(samplePDF))) ||
		strings.Contains(sent[1].body, "report") {
		t.Fatalf("multimodal request: %+v", sent[1])
	}

	// The result is a suggestion. Neither the draft nor its input changed.
	var kept struct {
		Version     int
		Input       map[string]any
		Attachments []attachmentView
	}
	alice.caseJSON(alice.caseRequest("/drafts/"+draft, "", "", nil), &kept, 200)
	if kept.Version != 1 || len(kept.Input) != 1 || len(kept.Attachments) != 3 {
		t.Fatalf("draft: %+v", kept)
	}
}

func TestC32Privacy(t *testing.T) {
	t.Parallel()
	lab := newAttachmentLab(t, "all", "format-only")
	alice, draft := lab.alice, lab.draft(lab.alice)
	picture := samplePNG(t)
	a := lab.ready(alice, "draftId", draft, "畫面 1.png", picture)
	text := lab.ready(alice, "draftId", draft, "log.txt", sampleText)
	ticket := lab.recognize(alice, text.ID, "ocr", false)
	lab.finished(alice, ticket)

	// The other tenant reuses the same account names.
	other := t.Name() + "-other"
	lab.exec("INSERT INTO tenants(id,local_enabled) VALUES($1,true)", other)
	lab.exec("INSERT INTO teams VALUES ($1,'desk','受理組')", other)
	lab.exec("INSERT INTO principals(id,display_name) VALUES ($1,'alice')", other)
	lab.exec(`INSERT INTO directory(tenant_id,principal_id,username,password_hash)
 SELECT $1::text,$1::text,username,password_hash FROM directory WHERE tenant_id=$2 AND username='alice'`, other, t.Name())
	lab.exec("INSERT INTO memberships(tenant_id,id,principal_id,active) VALUES ($1,'alice',$1,true)", other)
	lab.exec("INSERT INTO member_roles VALUES ($1,'alice','support')", other)
	lab.exec("INSERT INTO member_teams VALUES ($1,'alice','desk')", other)
	foreign := browser(t, lab.base)
	foreign.request("POST", "/auth/login", 200, map[string]string{"tenant": other, "username": "alice", "password": lab.password})

	hidden := func(c client) {
		t.Helper()
		for _, path := range []string{"/attachments/" + text.ID, "/attachments/" + text.ID + "/content", "/jobs/" + ticket} {
			lab.problem(c, c.caseRequest(path, "", "", nil), 404, "not_found")
		}
		lab.problem(c, recognizeRequest(c, text.ID, rand.Text(), "ocr", false, ""), 404, "not_found")
		lab.problem(c, uploadRequest(c, rand.Text(), "draftId", draft, "x.txt", "x"), 404, "not_found")
	}
	for _, c := range []client{lab.bob, lab.eve, foreign} {
		hidden(c)
	}
	if lab.files() != 2 {
		t.Fatalf("refused uploads left files: %d", lab.files())
	}

	res, err := alice.http.Do(alice.caseRequest("/attachments/"+a.ID+"/content", "", "", nil))
	must(t, err)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	must(t, err)
	disposition, params, err := mime.ParseMediaType(res.Header.Get("Content-Disposition"))
	must(t, err)
	if res.StatusCode != 200 || string(body) != picture || disposition != "attachment" || params["filename"] != "畫面 1.png" ||
		res.Header.Get("Content-Type") != "application/octet-stream" || res.Header.Get("X-Content-Type-Options") != "nosniff" ||
		res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("download: %d %v", res.StatusCode, res.Header)
	}
	const downloads = "SELECT count(*) FROM audit_events WHERE action='GET /api/v1/attachments/{id}/content' AND resource_id=$1 AND principal_id=$2"
	if n := lab.count(downloads, a.ID, t.Name()+"-alice"); n != 1 {
		t.Fatalf("%d download audits", n)
	}

	// Once accepted, the case decides who can read. What was left out is gone.
	var d struct {
		caseDetail
		Attachments []attachmentView
	}
	intake := map[string]any{"description": "附上紀錄", "draftId": draft, "attachmentIds": []string{text.ID}}
	alice.caseJSON(alice.caseRequest("/cases", "accept", "", intake), &d, 201)
	if len(d.Attachments) != 1 || d.Attachments[0].ID != text.ID {
		t.Fatalf("case attachments: %+v", d.Attachments)
	}
	if got := lab.ticket(lab.bob, ticket); got.Clues == nil {
		t.Fatalf("teammate cannot read the case's recognition: %+v", got)
	}
	for _, c := range []client{lab.eve, foreign} {
		for _, path := range []string{"/attachments/" + text.ID, "/attachments/" + text.ID + "/content", "/jobs/" + ticket} {
			lab.problem(c, c.caseRequest(path, "", "", nil), 404, "not_found")
		}
	}
	lab.problem(alice, alice.caseRequest("/attachments/"+a.ID, "", "", nil), 404, "not_found")
	if n := lab.count("SELECT count(*) FROM attachments WHERE id=$1 AND state='expired' AND draft_id IS NULL AND purged_at IS NULL", a.ID); n != 1 {
		t.Fatal("unused attachment was not left to the purge")
	}
	lab.upload(lab.bob, "caseId", d.Record.ID, "more.txt", "補充紀錄")
	lab.problem(lab.eve, uploadRequest(lab.eve, rand.Text(), "caseId", d.Record.ID, "x.txt", "x"), 404, "not_found")
	lab.exec("UPDATE case_files SET status='closed' WHERE id=$1", d.Record.ID)
	lab.problem(alice, uploadRequest(alice, rand.Text(), "caseId", d.Record.ID, "x.txt", "x"), 409, "case_closed")
}

func TestC32Uploads(t *testing.T) {
	t.Parallel()
	lab := newAttachmentLab(t, "all", "format-only")
	alice, draft := lab.alice, lab.draft(lab.alice)

	// Concurrent retries of one upload leave one record and one file.
	var wg sync.WaitGroup
	ids := make([]string, 4)
	for i := range ids {
		req := uploadRequest(alice, "same", "draftId", draft, "log.txt", sampleText)
		wg.Go(func() {
			res, err := alice.http.Do(req)
			if err != nil {
				return
			}
			defer res.Body.Close()
			var a attachmentView
			if res.StatusCode == 201 && json.NewDecoder(res.Body).Decode(&a) == nil {
				ids[i] = a.ID
			}
		})
	}
	wg.Wait()
	for _, id := range ids {
		if id == "" || id != ids[0] {
			t.Fatalf("replays: %q", ids)
		}
	}
	lab.problem(alice, uploadRequest(alice, "same", "draftId", draft, "log.txt", "其他內容"), 409, "key_conflict")
	lab.problem(alice, uploadRequest(alice, "same", "draftId", draft, "renamed.txt", sampleText), 409, "key_conflict")
	if n := lab.count("SELECT count(*) FROM attachments"); n != 1 || lab.files() != 1 {
		t.Fatalf("%d records and %d files", n, lab.files())
	}
	lab.settled(alice, ids[0])

	for name, content := range map[string]string{
		"program.png": "MZ\x90\x00\x03\x00\x00\x00", "archive.pdf": "PK\x03\x04\x00\x00", "late.pdf": "\x00%PDF-1.4", "empty.txt": "",
		"latin.txt": "caf\xe9",
	} {
		lab.problem(alice, uploadRequest(alice, rand.Text(), "draftId", draft, name, content), 415, "unsupported_media")
	}
	// The file is written before its record. When recording fails, it must go again.
	lab.exec("ALTER TABLE attachments ADD CONSTRAINT refused CHECK (name<>'refused.txt')")
	lab.problem(alice, uploadRequest(alice, rand.Text(), "draftId", draft, "refused.txt", "x"), 503, "unavailable")
	if n := lab.files(); n != 1 {
		t.Fatalf("failed uploads left files: %d", n)
	}
	// A misleading extension does not decide the type.
	if a := lab.ready(alice, "draftId", draft, "really.png", "只是文字"); a.MediaType != "text/plain" {
		t.Fatalf("trusted the extension: %+v", a)
	}
	const limit = 10 << 20
	lab.problem(alice, uploadRequest(alice, rand.Text(), "draftId", draft, "big.txt", strings.Repeat("a", limit+1)), 413, "too_large")
	lab.upload(alice, "draftId", draft, "limit.txt", strings.Repeat("a", limit))
	lab.problem(alice, uploadRequest(alice, rand.Text(), "other", draft, "x.txt", "x"), 400, "invalid_upload")
	for i := range 17 {
		lab.upload(alice, "draftId", draft, fmt.Sprintf("%d.txt", i), "x")
	}
	files := lab.files()
	lab.problem(alice, uploadRequest(alice, rand.Text(), "draftId", draft, "21.txt", "x"), 409, "attachment_limit")
	if files != 20 || lab.files() != files {
		t.Fatalf("files before and after the refusal: %d, %d", files, lab.files())
	}

	// Attachments only join a case together with their own draft.
	second := lab.draft(alice)
	accept := func(draft string, ids ...string) *http.Request {
		body := map[string]any{"description": "附檔", "attachmentIds": ids}
		if draft != "" {
			body["draftId"] = draft
		}
		return alice.caseRequest("/cases", rand.Text(), "", body)
	}
	lab.problem(alice, accept("", ids[0]), 422, "unknown_attachment")
	lab.problem(alice, accept(second, ids[0]), 422, "unknown_attachment")
	req := alice.caseRequest("/drafts/"+draft, rand.Text(), `"1"`, nil)
	req.Method = "DELETE"
	alice.caseJSON(req, nil, 204)
	lab.problem(alice, alice.caseRequest("/attachments/"+ids[0], "", "", nil), 404, "not_found")
	if n := lab.count("SELECT count(*) FROM attachments WHERE state='expired' AND draft_id IS NULL"); n != 20 {
		t.Fatalf("%d attachments left to the purge", n)
	}
	lab.problem(alice, uploadRequest(alice, "same", "draftId", draft, "log.txt", sampleText), 404, "not_found")
}

func TestC32Expiry(t *testing.T) {
	t.Parallel()
	lab := newAttachmentLab(t, "all", "format-only")
	alice, draft := lab.alice, lab.draft(lab.alice)
	a := lab.ready(alice, "draftId", draft, "log.txt", sampleText)
	ticket := lab.recognize(alice, a.ID, "ocr", false)
	lab.finished(alice, ticket)
	lab.settings(map[string]any{"retentionDays": map[string]int{"attachment": 7}})
	if got := lab.settled(alice, a.ID); got.State != "available" {
		t.Fatalf("expired early: %+v", got)
	}
	lab.exec("UPDATE attachments SET created_at=now()-interval '8 days'")
	// No purge has run, yet nothing can be read any more.
	if got := lab.settled(alice, a.ID); got.State != "expired" {
		t.Fatalf("still %s", got.State)
	}
	lab.problem(alice, alice.caseRequest("/attachments/"+a.ID+"/content", "", "", nil), 410, "expired")
	lab.problem(alice, recognizeRequest(alice, a.ID, rand.Text(), "ocr", false, ""), 410, "expired")
	lab.problem(alice, alice.caseRequest("/cases", rand.Text(), "", map[string]any{
		"description": "附檔", "draftId": draft, "attachmentIds": []string{a.ID}}), 422, "unknown_attachment")
	if got := lab.ticket(alice, ticket); got.State != "completed" || got.Clues != nil {
		t.Fatalf("clues outlived the attachment: %+v", got)
	}
}

// scannerDouble speaks INSTREAM and reports content that names itself unsafe.
func scannerDouble(t *testing.T, address string) {
	t.Helper()
	listener, err := net.Listen("tcp", address)
	must(t, err)
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				command := make([]byte, len("zINSTREAM\x00"))
				io.ReadFull(conn, command)
				var body []byte
				for {
					var n uint32
					if binary.Read(conn, binary.BigEndian, &n) != nil {
						return
					}
					if n == 0 {
						break
					}
					part := make([]byte, n)
					io.ReadFull(conn, part)
					body = append(body, part...)
				}
				verdict := "stream: OK\x00"
				if bytes.Contains(body, []byte("synthetic-unsafe")) {
					verdict = "stream: Synthetic.Unsafe FOUND\x00"
				}
				io.WriteString(conn, verdict)
			}()
		}
	}()
}

func TestC32Scanning(t *testing.T) {
	t.Parallel()
	scanner := address(t)
	lab := newAttachmentLab(t, "all", map[string]string{"clamd": scanner})
	alice, draft := lab.alice, lab.draft(lab.alice)
	safe := lab.upload(alice, "draftId", draft, "safe.txt", sampleText)
	unsafe := lab.upload(alice, "draftId", draft, "unsafe.txt", "synthetic-unsafe")
	// The scanner is down, so the first attempts end with a scheduled retry.
	eventually(t, func() bool {
		return lab.count("SELECT count(*) FROM jobs WHERE kind='scan_attachment' AND status='pending' AND generation>0") == 2
	})
	for _, a := range []attachmentView{safe, unsafe} {
		lab.problem(alice, alice.caseRequest("/attachments/"+a.ID+"/content", "", "", nil), 409, "not_ready")
		lab.problem(alice, recognizeRequest(alice, a.ID, rand.Text(), "ocr", false, ""), 409, "not_ready")
	}
	scannerDouble(t, scanner)
	lab.exec("UPDATE jobs SET run_at=now() WHERE kind='scan_attachment'")
	if a := lab.settled(alice, safe.ID); a.State != "available" {
		t.Fatalf("safe file: %+v", a)
	}
	if a := lab.settled(alice, unsafe.ID); a.State != "blocked" {
		t.Fatalf("unsafe file: %+v", a)
	}
	lab.problem(alice, alice.caseRequest("/attachments/"+unsafe.ID+"/content", "", "", nil), 409, "blocked")
	lab.problem(alice, recognizeRequest(alice, unsafe.ID, rand.Text(), "ocr", false, ""), 409, "blocked")
	lab.problem(alice, alice.caseRequest("/cases", rand.Text(), "", map[string]any{
		"description": "附檔", "draftId": draft, "attachmentIds": []string{unsafe.ID}}), 422, "unknown_attachment")

	// A file that changed after the upload is not handed out either.
	entries, err := os.ReadDir(lab.dir)
	must(t, err)
	for _, e := range entries {
		must(t, os.WriteFile(filepath.Join(lab.dir, e.Name()), []byte("replaced"), 0o600))
	}
	lab.problem(alice, alice.caseRequest("/attachments/"+safe.ID+"/content", "", "", nil), 503, "attachments_unavailable")
}

func TestC32Unconfigured(t *testing.T) {
	t.Parallel()
	lab := newAttachmentLab(t, "api", "none")
	draft := lab.draft(lab.alice)
	lab.problem(lab.alice, uploadRequest(lab.alice, rand.Text(), "draftId", draft, "log.txt", sampleText), 503, "attachments_unavailable")
	lab.alice.createCase()
}

// Recognition can stay silent for its whole limit without holding up intake.
func TestC32Timeout(t *testing.T) {
	t.Parallel()
	lab := newAttachmentLab(t, "all", "format-only")
	lab.settings(map[string]any{"recognitionEnabled": true})
	alice, draft := lab.alice, lab.draft(lab.alice)
	shot := lab.ready(alice, "draftId", draft, "screen.png", samplePNG(t))
	reply := func(status int, body string) func(http.ResponseWriter, *http.Request) {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			io.WriteString(w, body)
		}
	}
	for i, c := range []struct {
		next          func(http.ResponseWriter, *http.Request)
		state, reason string
	}{
		{func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, "unknown", "connection_lost"},
		{reply(503, ""), "unknown", "provider_error"},
		{reply(400, ""), "failed", "rejected"},
		{func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/elsewhere", 307) }, "failed", "rejected"},
		{reply(200, "not json"), "failed", "invalid_response"},
		{reply(200, `{"text":"`+strings.Repeat("a", 1<<20)+`"}`), "failed", "invalid_response"},
		{reply(200, `{"text":" "}`), "failed", "no_text"},
		{reply(200, `{"text":"`+strings.Repeat("字", 8193)+`"}`), "failed", "text_too_long"},
	} {
		lab.service.answer(c.next)
		got := lab.finished(alice, lab.recognize(alice, shot.ID, "ocr", false))
		if got.State != c.state || got.Reason != c.reason || got.Clues != nil || len(lab.service.received()) != i+1 {
			t.Fatalf("case %d: %+v after %d requests", i, got, len(lab.service.received()))
		}
	}
	before := len(lab.service.received())
	lab.service.answer(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	started := time.Now()
	ticket := lab.recognize(alice, shot.ID, "ocr", false)
	eventually(t, func() bool { return len(lab.service.received()) == before+1 })
	if got := lab.ticket(alice, ticket); got.State != "running" {
		t.Fatalf("in flight: %+v", got)
	}
	for lab.ticket(alice, ticket).State == "running" && time.Since(started) < 45*time.Second {
		time.Sleep(500 * time.Millisecond)
	}
	if got := lab.ticket(alice, ticket); got.State != "unknown" || got.Reason != "timeout" || got.Clues != nil {
		t.Fatalf("timeout: %+v", got)
	}
	var d struct {
		caseDetail
		Attachments []attachmentView
	}
	alice.caseJSON(alice.caseRequest("/cases", rand.Text(), "", map[string]any{"description": "人工輸入", "draftId": draft,
		"clues": map[string]string{"tracePrefix": "a1b2c3", "errorCode": "E1024"}, "attachmentIds": []string{shot.ID}}), &d, 201)
	if d.Record.Number == "" || len(d.Attachments) != 1 || len(lab.service.received()) != before+1 {
		t.Fatalf("manual intake: %+v after %d requests", d, len(lab.service.received()))
	}
}

func TestC32Interrupted(t *testing.T) {
	t.Parallel()
	lab := newAttachmentLab(t, "api", "format-only")
	lab.settings(map[string]any{"recognitionEnabled": true})
	alice, draft := lab.alice, lab.draft(lab.alice)
	_, worker := lab.start("worker")
	shot := lab.ready(alice, "draftId", draft, "screen.png", samplePNG(t))
	lab.service.answer(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	sent := lab.recognize(alice, shot.ID, "ocr", false)
	eventually(t, func() bool { return len(lab.service.received()) == 1 })
	must(t, worker.Process.Kill())
	_ = worker.Wait()
	lab.service.answer(nil)
	lab.exec("UPDATE jobs SET lease_until=now()-interval '1 second' WHERE status='running'")

	// These wait in the queue while the grounds for sending them go away.
	revoked := lab.recognize(alice, shot.ID, "multimodal", true)
	own := lab.draft(lab.bob)
	other := lab.upload(lab.bob, "draftId", own, "screen.png", samplePNG(t))
	lab.exec("UPDATE attachments SET state='available' WHERE id=$1", other.ID)
	demoted := lab.recognize(lab.bob, other.ID, "ocr", false)
	dropped := lab.draft(alice)
	gone := lab.upload(alice, "draftId", dropped, "screen.png", samplePNG(t))
	lab.exec("UPDATE attachments SET state='available' WHERE id=$1", gone.ID)
	discarded := lab.recognize(alice, gone.ID, "ocr", false)
	req := alice.caseRequest("/drafts/"+dropped, rand.Text(), `"1"`, nil)
	req.Method = "DELETE"
	alice.caseJSON(req, nil, 204)
	lab.exec("UPDATE memberships SET version=version+1 WHERE id='bob'")
	lab.sites = lab.sites[:1]
	lab.start("worker")

	if got := lab.finished(alice, sent); got.State != "unknown" || got.Reason != "worker_interrupted" {
		t.Fatalf("interrupted: %+v", got)
	}
	if got := lab.finished(alice, revoked); got.State != "cancelled" || got.Reason != "stale" {
		t.Fatalf("revoked approval: %+v", got)
	}
	eventually(t, func() bool {
		return lab.count("SELECT count(*) FROM recognitions WHERE id=ANY($1) AND state='cancelled'", []string{demoted, discarded}) == 2
	})
	lab.settings(map[string]any{"recognitionEnabled": false})
	if got := lab.service.received(); len(got) != 1 {
		t.Fatalf("%d requests, want only the interrupted one", len(got))
	}
}
