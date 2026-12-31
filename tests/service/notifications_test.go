//go:build integration

package service

import (
	"bufio"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"charlotte/internal/sites"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	hookSecret     = "synthetic-webhook-secret"
	caseText       = "合成報案原文：送出申請後看不到結果"
	suggestedReply = "合成建議回覆草稿：請重新登入後再試"
	callback       = "contact-synthetic-0000"
)

// notifyDouble stands in for the webhook and the mail server. Each keeps what
// it received, including attempts that it refused.
type notifyDouble struct {
	sync.Mutex
	t                  *testing.T
	hookURL, mailURL   string
	hooks, mails       []received
	hookCode, mailCode []int // answers to the next attempts, then success
	hang               chan struct{}
}

type received struct {
	id, to, text string
	raw          string
}

func (d *notifyDouble) answer(codes *[]int, success int) int {
	if len(*codes) == 0 {
		return success
	}
	code := (*codes)[0]
	*codes = (*codes)[1:]
	return code
}

func newNotifyDouble(t *testing.T) *notifyDouble {
	d := &notifyDouble{t: t}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte(hookSecret))
		mac.Write([]byte(r.Header.Get("X-Charlotte-Timestamp") + "."))
		mac.Write(body)
		if r.Method != "POST" || r.Header.Get("X-Charlotte-Signature") != "v1="+hex.EncodeToString(mac.Sum(nil)) {
			t.Errorf("unsigned webhook: %s %v", r.Method, r.Header)
		}
		var m struct{ ID, RecipientID, Title string }
		if json.Unmarshal(body, &m) != nil || m.ID != r.Header.Get("X-Charlotte-Event-ID") {
			t.Errorf("event ID differs from the body: %s", body)
		}
		d.Lock()
		d.hooks = append(d.hooks, received{m.ID, m.RecipientID, m.Title, string(body)})
		code, hang := d.answer(&d.hookCode, 204), d.hang
		d.Unlock()
		if hang != nil {
			select {
			case <-hang:
			case <-r.Context().Done():
			}
		}
		w.WriteHeader(code)
	}))
	t.Cleanup(server.Close)
	d.hookURL = server.URL
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	t.Cleanup(func() { listener.Close() })
	d.mailURL = "smtp://" + listener.Addr().String()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go d.smtp(conn)
		}
	}()
	return d
}

func (d *notifyDouble) smtp(conn net.Conn) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	in := bufio.NewScanner(conn)
	fmt.Fprint(conn, "220 synthetic\r\n")
	var to string
	for in.Scan() {
		verb, _, _ := strings.Cut(strings.ToUpper(in.Text()), " ")
		switch verb {
		case "EHLO", "HELO", "MAIL":
			fmt.Fprint(conn, "250 ok\r\n")
		case "RCPT":
			to = in.Text()
			fmt.Fprint(conn, "250 ok\r\n")
		case "DATA":
			fmt.Fprint(conn, "354 go\r\n")
			var raw strings.Builder
			for in.Scan() && in.Text() != "." {
				raw.WriteString(in.Text() + "\r\n")
			}
			m, err := mail.ReadMessage(strings.NewReader(raw.String()))
			if err != nil {
				d.t.Errorf("malformed mail: %v", err)
				return
			}
			subject, _ := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
			text, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, m.Body))
			if err != nil || !strings.Contains(string(text), subject) || !strings.Contains(to, m.Header.Get("To")) {
				d.t.Errorf("mail body %q for %q, to %q: %v", text, subject, to, err)
			}
			d.Lock()
			d.mails = append(d.mails, received{m.Header.Get("Message-ID"), to, subject, raw.String() + string(text)})
			code := d.answer(&d.mailCode, 250)
			d.Unlock()
			fmt.Fprintf(conn, "%d done\r\n", code)
		case "QUIT":
			fmt.Fprint(conn, "221 bye\r\n")
			return
		default:
			fmt.Fprint(conn, "500 unknown\r\n")
		}
	}
}

func (d *notifyDouble) received() (hooks, mails []received) {
	d.Lock()
	defer d.Unlock()
	return slices.Clone(d.hooks), slices.Clone(d.mails)
}

func (d *notifyDouble) respond(hook, mail []int) {
	d.Lock()
	defer d.Unlock()
	d.hookCode, d.mailCode = hook, mail
}

type noticeItem struct {
	ID, Kind, Title, TitleCode, CaseID, IncidentID string
	Read                                           bool
}

type deliveryItem struct {
	ID, NotificationID, Kind, RecipientID, Channel, Destination, State string
	Attempts                                                           []struct {
		At         time.Time
		FinishedAt *time.Time
		Outcome    string
	}
}

func (d deliveryItem) outcomes() string {
	var all []string
	for _, a := range d.Attempts {
		all = append(all, a.Outcome)
	}
	return strings.Join(all, ",")
}

type notifyLab struct {
	*notifyDouble
	db                   *pgxpool.Pool
	dsn, password, sites string
	server               *exec.Cmd
	admin, alice         client
	bob, dev, eve        client
}

func newNotifyLab(t *testing.T, mode string, refs ...string) *notifyLab {
	t.Helper()
	lab := &notifyLab{notifyDouble: newNotifyDouble(t)}
	lab.db, lab.dsn = isolatedSchema(t)
	lab.password = seedCases(t, lab.db)
	_, err := lab.db.Exec(t.Context(), "UPDATE directory SET email=split_part(principal_id,'-',2)||'@example.test' WHERE tenant_id=$1", t.Name())
	must(t, err)
	raw, err := json.Marshal([]sites.Site{
		{TenantID: t.Name(), ID: "hook", Kind: sites.Webhook, Endpoint: lab.hookURL, Credential: hookSecret},
		{TenantID: t.Name(), ID: "mail", Kind: sites.Email, Endpoint: lab.mailURL, From: "desk@example.test"},
	})
	must(t, err)
	lab.sites = string(raw)
	var base string
	base, lab.server = lab.start(mode, lab.sites)
	for name, c := range map[string]*client{"admin": &lab.admin, "alice": &lab.alice, "bob": &lab.bob, "dev": &lab.dev, "eve": &lab.eve} {
		*c = caseBrowser(t, base, lab.password, name)
	}
	if len(refs) > 0 {
		lab.choose(refs...)
	}
	return lab
}

func (lab *notifyLab) start(mode, approved string) (string, *exec.Cmd) {
	lab.t.Helper()
	return start(lab.t, mode, 200, "CHARLOTTE_ORIGIN=http://127.0.0.1", "CHARLOTTE_DATABASE_URL="+lab.dsn, "CHARLOTTE_NOTIFY_SITES="+approved)
}

func (lab *notifyLab) choose(refs ...string) {
	lab.t.Helper()
	res, err := lab.admin.http.Do(lab.admin.caseRequest("/settings", "", "", nil))
	must(lab.t, err)
	res.Body.Close()
	req := lab.admin.caseRequest("/settings", rand.Text(), res.Header.Get("ETag"), map[string]any{"destinationRefs": append([]string{}, refs...)})
	req.Method = http.MethodPatch
	lab.admin.caseJSON(req, nil, 200)
}

func (lab *notifyLab) exec(sql string, args ...any) {
	lab.t.Helper()
	_, err := lab.db.Exec(lab.t.Context(), sql, args...)
	must(lab.t, err)
}

func (lab *notifyLab) open(c client) caseDetail {
	lab.t.Helper()
	var d caseDetail
	c.caseJSON(c.caseRequest("/cases", rand.Text(), "", map[string]any{"description": caseText, "contact": callback}), &d, 201)
	return d
}

func (lab *notifyLab) act(c client, d caseDetail, body map[string]string) caseDetail {
	lab.t.Helper()
	var next caseDetail
	c.caseJSON(c.caseRequest("/cases/"+d.Record.ID+"/actions", rand.Text(), d.tag(), body), &next, 200)
	return next
}

func (lab *notifyLab) assign(d caseDetail, name string) caseDetail {
	lab.t.Helper()
	return lab.act(lab.alice, d, map[string]string{"action": "assign", "teamId": "desk", "ownerId": lab.t.Name() + "-" + name})
}

func (lab *notifyLab) due(d caseDetail, first, resolution time.Duration) {
	lab.t.Helper()
	lab.exec(`UPDATE case_files SET first_due=now()+$2::bigint*interval '1 microsecond',resolution_due=now()+$3::bigint*interval '1 microsecond'
  WHERE id=$1`, d.Record.ID, first.Microseconds(), resolution.Microseconds())
}

// scan runs one complete deadline scan that begins after this call.
func (lab *notifyLab) scan() {
	lab.t.Helper()
	const job = " FROM jobs WHERE tenant_id=$1 AND kind='scan_deadlines'"
	settled := func(after int) (generation int) {
		eventually(lab.t, func() bool {
			var idle bool
			err := lab.db.QueryRow(lab.t.Context(), "SELECT generation,status='pending' AND generation>$2"+job, lab.t.Name(), after).Scan(&generation, &idle)
			return err == nil && idle
		})
		return
	}
	before := settled(0)
	lab.exec("UPDATE jobs SET run_at=now() WHERE tenant_id=$1 AND kind='scan_deadlines'", lab.t.Name())
	settled(before)
}

func (lab *notifyLab) titles(c client) []string {
	lab.t.Helper()
	var titles []string
	for _, n := range lab.inbox(c) {
		titles = append(titles, n.Title)
		if n.TitleCode == "" && n.Kind != "fault_page" {
			lab.t.Errorf("%q has no code", n.Title)
		}
	}
	return titles
}

func (lab *notifyLab) inbox(c client) []noticeItem {
	lab.t.Helper()
	var page struct{ Items []noticeItem }
	c.caseJSON(c.caseRequest("/notifications", "", "", nil), &page, 200)
	return page.Items
}

func (lab *notifyLab) expect(c client, d caseDetail, want ...string) {
	lab.t.Helper()
	got := lab.titles(c)
	slices.Sort(got)
	for i := range want {
		want[i] = d.Record.Number + " " + want[i]
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		lab.t.Fatalf("notices %q, want %q", got, want)
	}
}

func (lab *notifyLab) deliveries(query string) []deliveryItem {
	lab.t.Helper()
	var page struct{ Items []deliveryItem }
	lab.admin.caseJSON(lab.admin.caseRequest("/deliveries?"+query, "", "", nil), &page, 200)
	return page.Items
}

func (lab *notifyLab) await(query, outcomes string) deliveryItem {
	lab.t.Helper()
	var last []deliveryItem
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if last = lab.deliveries(query); len(last) == 1 && last[0].outcomes() == outcomes {
			return last[0]
		}
	}
	lab.t.Fatalf("deliveries %s: %+v, want outcomes %q", query, last, outcomes)
	return deliveryItem{}
}

// skipDelay makes a waiting retry due, once its delay has been recorded.
func (lab *notifyLab) skipDelay(d deliveryItem, delay time.Duration) {
	lab.t.Helper()
	eventually(lab.t, func() bool {
		tag, err := lab.db.Exec(lab.t.Context(), `UPDATE jobs j SET run_at=now() FROM deliveries d
   WHERE (d.tenant_id,d.job_id)=(j.tenant_id,j.id) AND d.id=$1 AND j.status='pending'
   AND j.run_at-now() BETWEEN ($2-15)*interval '1 second' AND $2*interval '1 second'`, d.ID, int(delay.Seconds()))
		must(lab.t, err)
		return tag.RowsAffected() == 1
	})
}

func (lab *notifyLab) retry(d deliveryItem, want int) {
	lab.t.Helper()
	lab.admin.caseJSON(lab.admin.caseRequest("/deliveries/"+d.ID+"/retry", rand.Text(), "", map[string]any{}), nil, want)
}

func (lab *notifyLab) fix(i incidentDetail, key, status string) incidentDetail {
	lab.t.Helper()
	req := lab.dev.caseRequest("/incidents/"+i.ID, key, i.tag(), map[string]string{"status": status, "progress": "合成進度", "suggestedReply": suggestedReply})
	req.Method = http.MethodPatch
	var next incidentDetail
	lab.dev.caseJSON(req, &next, 200)
	return next
}

func TestC33Reminders(t *testing.T) {
	t.Parallel()
	lab := newNotifyLab(t, "all")
	d := lab.open(lab.alice)
	lab.due(d, 45*time.Minute, 24*time.Hour)
	lab.scan()
	lab.expect(lab.alice, d)
	lab.due(d, 20*time.Minute, 24*time.Hour)
	lab.scan()
	lab.scan()
	lab.expect(lab.alice, d, "首次回應即將到期")
	d = lab.assign(d, "bob")
	lab.expect(lab.bob, d, "已指派給您")
	lab.scan()
	lab.scan()
	lab.expect(lab.bob, d, "已指派給您", "首次回應即將到期")
	lab.expect(lab.alice, d, "首次回應即將到期")
	lab.due(d, -240*time.Hour, 20*time.Minute)
	lab.scan()
	lab.scan()
	bob := []string{"已指派給您", "首次回應即將到期", "首次回應已逾期", "處理期限即將到期"}
	lab.expect(lab.bob, d, slices.Clone(bob)...)
	lab.expect(lab.alice, d, "首次回應即將到期")

	// A paused clock adds nothing new, but one that was already due stays overdue.
	paused := lab.open(lab.alice)
	paused = lab.act(lab.alice, paused, map[string]string{"action": "request_clues"})
	lab.due(paused, 20*time.Minute, 20*time.Minute)
	lab.scan()
	lab.expect(lab.alice, d, "首次回應即將到期")
	lab.exec("UPDATE case_files SET first_due=waiting_since-interval '1 minute' WHERE id=$1", paused.Record.ID)
	lab.scan()
	if got := lab.titles(lab.alice); len(got) != 2 || got[0] != paused.Record.Number+" 首次回應已逾期" {
		t.Fatalf("paused overdue: %q", got)
	}

	// Claiming one's own case is not news. A reply ends the first clock, and resolving ends both.
	d = lab.act(lab.bob, d, map[string]string{"action": "claim"})
	var replied caseDetail
	lab.bob.caseJSON(lab.bob.caseRequest("/cases/"+d.Record.ID+"/replies", "contact", d.tag(), map[string]any{
		"channel": "phone", "body": "已電話告知", "confirmed": true, "contactedAt": time.Now().UTC().Format(time.RFC3339Nano)}), &replied, 201)
	lab.due(d, 10*time.Minute, 24*time.Hour)
	lab.scan()
	lab.expect(lab.bob, d, slices.Clone(bob)...)
	lab.act(lab.bob, replied, map[string]string{"action": "resolve"})
	lab.due(d, -time.Minute, -time.Minute)
	lab.scan()
	lab.expect(lab.bob, d, slices.Clone(bob)...)
}

func TestC33Channels(t *testing.T) {
	t.Parallel()
	lab := newNotifyLab(t, "all", "hook", "mail")
	d := lab.open(lab.alice)
	i := linkIncident(t, lab.dev, []string{d.Record.ID})
	lab.respond([]int{503}, []int{451})
	fixed := lab.fix(i, "repair", "fixed")
	if again := lab.fix(i, "repair", "fixed"); again.Version != fixed.Version {
		t.Fatalf("replayed repair: %+v", again)
	}
	lab.fix(fixed, "note", "fixed")
	hook, mail := lab.await("channel=webhook", "unavailable"), lab.await("channel=email", "unavailable")
	lab.skipDelay(hook, 30*time.Second)
	lab.skipDelay(mail, 30*time.Second)
	hook, mail = lab.await("channel=webhook&state=delivered", "unavailable,delivered"), lab.await("channel=email&state=delivered", "unavailable,delivered")
	notices := lab.inbox(lab.alice)
	if len(notices) != 1 || notices[0].Kind != "incident_fixed" || notices[0].CaseID != d.Record.ID || notices[0].IncidentID != i.ID {
		t.Fatalf("one repair must give one notice: %+v", notices)
	}
	inbox := lab.deliveries("channel=inbox")
	if len(inbox) != 1 || inbox[0].State != "delivered" || len(inbox[0].Attempts) != 0 {
		t.Fatalf("inbox delivery: %+v", inbox)
	}
	for _, x := range []deliveryItem{hook, mail, inbox[0]} {
		if x.NotificationID != notices[0].ID || x.RecipientID != t.Name()+"-alice" {
			t.Fatalf("delivery of another notice: %+v", x)
		}
	}
	hooks, mails := lab.received()
	if len(hooks) != 2 || len(mails) != 2 || hooks[0].id != notices[0].ID || hooks[0].raw != hooks[1].raw || mails[0] != mails[1] {
		t.Fatalf("a retry must repeat the same event: %+v %+v", hooks, mails)
	}
	title := d.Record.Number + " 關聯的系統異常已修復"
	if hooks[0].text != title || mails[0].text != title || !strings.Contains(mails[0].to, "<alice@example.test>") ||
		!strings.Contains(mails[0].raw, "http://127.0.0.1/cases/"+d.Record.ID) {
		t.Fatalf("content: %+v %+v", hooks[0], mails[0])
	}
	// A later repair is another event.
	fixed = lab.fix(lab.fix(incidentDetail{ID: i.ID, Version: fixed.Version + 1}, "reopen", "investigating"), "repair-again", "fixed")
	eventually(t, func() bool { hooks, mails = lab.received(); return len(hooks) == 3 && len(mails) == 3 })
	if hooks[2].id == hooks[0].id || mails[2].id == mails[0].id || len(lab.inbox(lab.alice)) != 2 {
		t.Fatal("second repair reused the first event")
	}
	for _, r := range append(hooks, mails...) {
		excludes(t, "outbound content", r.raw, suggestedReply, caseText, callback, "合成進度")
	}
}

func TestC33Exhausted(t *testing.T) {
	t.Parallel()
	lab := newNotifyLab(t, "all", "hook")
	lab.respond([]int{503, 429, 408, 425, 500, 502, 400}, nil)
	lab.assign(lab.open(lab.alice), "bob")
	const failed = "unavailable,unavailable,unavailable,unavailable,unavailable"
	for n, delay := range []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute} {
		x := lab.await("channel=webhook&state=pending", strings.Repeat("unavailable,", n)+"unavailable")
		if n == 0 {
			lab.retry(x, 409)
		}
		lab.skipDelay(x, delay)
	}
	x := lab.await("channel=webhook&state=failed", failed)
	lab.retry(lab.deliveries("channel=inbox")[0], 409)
	lab.retry(x, 202)
	// The new round starts at the first delay again and stops at a permanent error.
	x = lab.await("channel=webhook&state=pending", failed+",unavailable")
	lab.skipDelay(x, 30*time.Second)
	x = lab.await("channel=webhook&state=failed", failed+",unavailable,rejected")
	lab.retry(x, 202)
	x = lab.await("channel=webhook&state=delivered", failed+",unavailable,rejected,delivered")
	lab.retry(x, 409)
	hooks, _ := lab.received()
	for _, r := range hooks {
		if r.id != hooks[0].id {
			t.Fatalf("event ID changed: %+v", hooks)
		}
	}
	var audited int
	must(t, lab.db.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE resource_id=$1 AND principal_id=$2`, x.ID, t.Name()+"-admin").Scan(&audited))
	if len(hooks) != 8 || audited != 2 {
		t.Fatalf("%d requests, %d audited retries", len(hooks), audited)
	}
}

// revoked queues while no worker runs, so access changes before the first send.
// change returns the approvals that the worker then starts with.
func revoked(t *testing.T, change func(*notifyLab, caseDetail) string) {
	t.Helper()
	t.Parallel()
	lab := newNotifyLab(t, "api", "hook", "mail")
	d := lab.assign(lab.open(lab.alice), "bob")
	if queued := lab.deliveries("state=pending"); len(queued) != 2 {
		t.Fatalf("queued: %+v", queued)
	}
	lab.start("worker", change(lab, d))
	eventually(t, func() bool { return len(lab.deliveries("state=cancelled")) == 2 })
	hooks, mails := lab.received()
	if len(hooks)+len(mails) != 0 {
		t.Fatalf("sent after revocation: %+v %+v", hooks, mails)
	}
}

func TestC33RevokedApproval(t *testing.T) {
	revoked(t, func(*notifyLab, caseDetail) string { return "" })
}

func TestC33RevokedDestination(t *testing.T) {
	revoked(t, func(lab *notifyLab, _ caseDetail) string { lab.choose(); return lab.sites })
}

func TestC33RevokedMember(t *testing.T) {
	revoked(t, func(lab *notifyLab, _ caseDetail) string {
		lab.exec("UPDATE memberships SET active=false,version=version+1 WHERE id='bob'")
		return lab.sites
	})
}

func TestC33RevokedTeam(t *testing.T) {
	revoked(t, func(lab *notifyLab, _ caseDetail) string {
		lab.exec("DELETE FROM member_teams WHERE member_id='bob'")
		return lab.sites
	})
}

func TestC33RevokedOwner(t *testing.T) {
	revoked(t, func(lab *notifyLab, d caseDetail) string {
		lab.act(lab.alice, d, map[string]string{"action": "assign", "teamId": "desk"})
		return lab.sites
	})
}

// A deadline reminder is dropped once its clock has stopped.
func TestC33StaleReminder(t *testing.T) {
	t.Parallel()
	lab := newNotifyLab(t, "all", "hook")
	lab.respond([]int{503, 503}, nil)
	d, kept := lab.open(lab.alice), lab.open(lab.alice)
	lab.due(d, -time.Minute, 24*time.Hour)
	lab.due(kept, -time.Minute, 24*time.Hour)
	lab.scan()
	eventually(t, func() bool { hooks, _ := lab.received(); return len(hooks) == 2 })
	lab.alice.caseJSON(lab.alice.caseRequest("/cases/"+d.Record.ID+"/replies", "contact", d.tag(), map[string]any{
		"channel": "phone", "body": "已電話告知", "confirmed": true, "contactedAt": time.Now().UTC().Format(time.RFC3339Nano)}), nil, 201)
	for _, x := range lab.deliveries("channel=webhook") {
		lab.skipDelay(x, 30*time.Second)
	}
	lab.await("channel=webhook&state=cancelled", "unavailable")
	lab.await("channel=webhook&state=delivered", "unavailable,delivered")
	hooks, _ := lab.received()
	if len(hooks) != 3 || !strings.HasPrefix(hooks[2].text, kept.Record.Number) {
		t.Fatalf("requests: %+v", hooks)
	}
}

func TestC33Address(t *testing.T) {
	t.Parallel()
	lab := newNotifyLab(t, "all", "mail")
	lab.exec("UPDATE directory SET email=NULL WHERE username='bob'")
	d := lab.assign(lab.open(lab.alice), "bob")
	x := lab.await("channel=email&state=failed", "no_address")
	lab.exec("UPDATE directory SET email=$1 WHERE username='bob'", "bob@example.test>\r\nBcc: <eve@example.test")
	lab.retry(x, 202)
	lab.await("channel=email&state=failed", "no_address,invalid_address")
	if _, mails := lab.received(); len(mails) != 0 {
		t.Fatalf("sent without a valid address: %+v", mails)
	}
	lab.expect(lab.bob, d, "已指派給您")
}

func TestC33WorkerStops(t *testing.T) {
	t.Parallel()
	lab := newNotifyLab(t, "api", "hook")
	_, worker := lab.start("worker", lab.sites)
	hang := make(chan struct{})
	defer close(hang)
	lab.Lock()
	lab.hang = hang
	lab.Unlock()
	lab.assign(lab.open(lab.alice), "bob")
	eventually(t, func() bool { hooks, _ := lab.received(); return len(hooks) == 1 })
	must(t, worker.Process.Kill())
	_ = worker.Wait()
	lab.Lock()
	lab.hang = nil
	lab.Unlock()
	lab.exec("UPDATE jobs SET lease_until=now()-interval '1 second' WHERE status='running'")
	lab.start("worker", lab.sites)
	x := lab.await("channel=webhook&state=delivered", ",delivered")
	hooks, _ := lab.received()
	if len(hooks) != 2 || hooks[0].id != hooks[1].id || x.Attempts[0].FinishedAt != nil {
		t.Fatalf("resend: %+v, %+v", hooks, x)
	}
}

func TestNotificationAccess(t *testing.T) {
	t.Parallel()
	lab := newNotifyLab(t, "api", "hook")
	first := lab.assign(lab.open(lab.alice), "bob")
	second := lab.assign(lab.open(lab.alice), "bob")
	notices := lab.inbox(lab.bob)
	if len(notices) != 2 || notices[0].CaseID != second.Record.ID || notices[1].CaseID != first.Record.ID || notices[0].Read {
		t.Fatalf("newest first: %+v", notices)
	}
	page := lab.bob.request("GET", "/notifications?limit=1", 200, nil)
	next := lab.bob.request("GET", "/notifications?limit=1&cursor="+page.NextCursor, 200, nil)
	if page.Items[0].ID != notices[0].ID || len(next.Items) != 1 || next.Items[0].ID != notices[1].ID || next.NextCursor != "" {
		t.Fatalf("pages: %+v %+v", page, next)
	}
	summary := func(unread int, newest string) {
		t.Helper()
		var got struct {
			Unread int
			Older  bool
			Newest string
		}
		lab.bob.caseJSON(lab.bob.caseRequest("/notifications/summary", "", "", nil), &got, 200)
		if got.Unread != unread || got.Older || got.Newest != newest {
			t.Fatalf("summary: %+v, want %d unread and newest %q", got, unread, newest)
		}
	}
	summary(2, notices[0].ID)
	lab.admin.request("GET", "/notifications/summary", 403, nil)
	path := "/notifications/" + notices[0].ID + "/read"
	for _, c := range []client{lab.alice, lab.eve} {
		c.caseJSON(c.caseRequest(path, rand.Text(), "", map[string]any{}), nil, 404)
	}
	lab.admin.caseJSON(lab.admin.caseRequest(path, rand.Text(), "", map[string]any{}), nil, 403)
	readAt := ""
	for range 2 {
		var got noticeItem
		lab.bob.caseJSON(lab.bob.caseRequest(path, rand.Text(), "", map[string]any{}), &got, 200)
		var at string
		must(t, lab.db.QueryRow(t.Context(), "SELECT read_at::text FROM notifications WHERE id=$1", got.ID).Scan(&at))
		if !got.Read || readAt != "" && at != readAt {
			t.Fatalf("read again: %+v at %s, first %s", got, at, readAt)
		}
		readAt = at
	}
	summary(1, notices[0].ID)
	lab.exec("UPDATE case_files SET team_id='other' WHERE id=$1", second.Record.ID)
	summary(1, notices[1].ID)
	if left := lab.inbox(lab.bob); len(left) != 1 || left[0].CaseID != first.Record.ID {
		t.Fatalf("hidden case still listed: %+v", left)
	}
	lab.bob.caseJSON(lab.bob.caseRequest(path, rand.Text(), "", map[string]any{}), nil, 404)

	lab.alice.request("GET", "/deliveries", 403, nil)
	lab.admin.request("GET", "/deliveries?state=other", 400, nil)
	var raw json.RawMessage
	lab.admin.caseJSON(lab.admin.caseRequest("/deliveries", "", "", nil), &raw, 200)
	excludes(t, "delivery list", string(raw), "title", first.Record.ID, second.Record.ID, first.Record.Number, "已指派給您")
	seen := map[string]bool{}
	for cursor := ""; ; {
		page := lab.admin.request("GET", "/deliveries?limit=1"+cursor, 200, nil)
		for _, item := range page.Items {
			seen[item.ID] = true
		}
		if page.NextCursor == "" {
			break
		}
		cursor = "&cursor=" + page.NextCursor
	}
	if len(seen) != 4 {
		t.Fatalf("paged over %d deliveries, want 4", len(seen))
	}
	lab.admin.caseJSON(lab.admin.caseRequest("/deliveries/unknown/retry", rand.Text(), "", map[string]any{}), nil, 404)
}
