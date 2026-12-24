//go:build integration

package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charlotte/internal/sites"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ownDatabase is needed because a backup always covers a whole database.
func ownDatabase(t *testing.T) string {
	t.Helper()
	root := database(t)
	name := "recovery_" + strings.ToLower(rand.Text())
	_, err := root.Exec(t.Context(), "CREATE DATABASE "+name+" TEMPLATE template0")
	must(t, err)
	t.Cleanup(func() {
		_, err := root.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		must(t, err)
	})
	dsn, err := url.Parse(os.Getenv("CHARLOTTE_DATABASE_URL"))
	must(t, err)
	dsn.Path = "/" + name
	// The test's own idle connections must not look like a running Charlotte.
	query := dsn.Query()
	query.Set("pool_max_conn_idle_time", "1s")
	query.Set("pool_health_check_period", "200ms")
	dsn.RawQuery = query.Encode()
	return dsn.String()
}

// recovery runs one of the scripts with the client tools of the database container.
func recovery(t *testing.T, dsn, files, script string, args ...string) (string, error) {
	t.Helper()
	u, err := url.Parse(dsn)
	must(t, err)
	runner := os.Getenv("CHARLOTTE_PG_EXEC")
	if runner == "" {
		id, err := exec.Command("docker", "ps", "-q", "--filter", "publish="+u.Port()).Output()
		must(t, err)
		runner = "docker exec -i " + strings.TrimSpace(string(id))
	}
	cmd := exec.Command("bash", append([]string{"../../deploy/" + script}, args...)...)
	cmd.Env = append(os.Environ(), "CHARLOTTE_PG_EXEC="+runner, "PGUSER="+u.User.Username(), "PGDATABASE="+strings.TrimPrefix(u.Path, "/"),
		"CHARLOTTE_FILES="+files)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func realDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	return dir
}

func TestC38Restore(t *testing.T) {
	// The lab builds its tables in a schema of its own. They move to public later.
	source := ownDatabase(t)
	main := database(t)
	history, err := main.Query(t.Context(), "SELECT installed_rank,version,description,type,script,checksum,installed_by,installed_on,execution_time,success FROM flyway_schema_history")
	must(t, err)
	applied, err := pgx.CollectRows(history, func(row pgx.CollectableRow) ([]any, error) { return row.Values() })
	must(t, err)
	t.Setenv("CHARLOTTE_DATABASE_URL", source)
	db := database(t)
	_, err = db.Exec(t.Context(), `CREATE TABLE flyway_schema_history(installed_rank int PRIMARY KEY,version varchar(50),description varchar(200),
 type varchar(20),script varchar(1000),checksum int,installed_by varchar(100),installed_on timestamp DEFAULT now(),execution_time int,success boolean)`)
	must(t, err)
	_, err = db.CopyFrom(t.Context(), pgx.Identifier{"flyway_schema_history"}, []string{"installed_rank", "version", "description", "type", "script",
		"checksum", "installed_by", "installed_on", "execution_time", "success"}, pgx.CopyFromRows(applied))
	must(t, err)

	outside := newNotifyDouble(t)
	approved, err := json.Marshal([]sites.Site{{TenantID: t.Name(), ID: "hook", Kind: sites.Webhook, Endpoint: outside.hookURL, Credential: hookSecret}})
	must(t, err)
	t.Setenv("CHARLOTTE_NOTIFY_SITES", string(approved))
	lab := newRetentionLab(t)
	alice, tenant := lab.alice, t.Name()
	lab.settings(map[string]any{"knowledgeRef": "small", "destinationRefs": []string{"hook"}})

	upload := func(key, name, content string) (file attachmentView) {
		draft := alice.request("POST", "/drafts", 201, map[string]string{"description": key}, "Idempotency-Key", key).ID
		alice.caseJSON(uploadRequest(alice, key+"-file", "draftId", draft, name, content), &file, 201)
		eventually(t, func() bool {
			alice.caseJSON(alice.caseRequest("/attachments/"+file.ID, "", "", nil), &file, 200)
			return file.State == "available"
		})
		return file
	}
	kept, old := upload("kept", "kept.txt", "保留的合成附件\n"), upload("old", "old.txt", "到期的合成附件\n")
	first, second, third := lab.openFailed(), lab.openFailed(), lab.openFailed()
	lab.idle()
	id := strings.TrimPrefix(first.path, "/cases/")
	lab.resolve(id)
	shared := lab.rita.review("a", alice.propose("shared", proposal(id, "核准案例", "送出申請失敗", "*")), "approve", 200)
	recalled := lab.rita.review("b", alice.propose("recalled", proposal(id, "撤回案例", "送出申請失敗", "*")), "approve", 200)
	lab.embedded(embedRef(t, lab), 2)
	outside.respond([]int{503}, nil)
	var assigned caseDetail
	d := alice.readCase(second.path)
	alice.caseJSON(alice.caseRequest(second.path+"/actions", "assign", d.tag(), map[string]string{"action": "assign", "teamId": "desk", "ownerId": tenant + "-bob"}), &assigned, 200)
	eventually(t, func() bool {
		return lab.count("SELECT count(*) FROM delivery_attempts WHERE outcome='unavailable'") == 1
	})
	must(t, lab.server.Process.Signal(os.Interrupt))
	must(t, lab.server.Wait())

	// The moment before a request leaves, and the moment after one left.
	unfinished := `UPDATE jobs SET status='pending',run_at=now() WHERE kind='analysis' AND id=(SELECT job_id FROM analyses WHERE run_id=$1)`
	lab.exec(unfinished, second.runID)
	lab.exec(`UPDATE analyses SET state='pending',sent_at=NULL,deadline=NULL,finished_at=NULL,result=NULL WHERE run_id=$1`, second.runID)
	lab.exec(`UPDATE investigations SET progress='verifying' WHERE id=$1`, second.runID)
	lab.exec(`UPDATE jobs SET status='running',worker_id='gone',lease_until=now() WHERE id=(SELECT job_id FROM investigations WHERE id=$1)`, third.runID)
	lab.exec(`UPDATE investigations SET progress='searching',report=NULL WHERE id=$1`, third.runID)
	lab.exec(`WITH j AS (INSERT INTO jobs(tenant_id,kind) VALUES($1,'recognition') RETURNING id)
 INSERT INTO recognitions(tenant_id,attachment_id,job_id,actor_id,actor_version,method,provider_id,allow_external,created_at)
 SELECT $1,$2,j.id,m.principal_id,m.version,'ocr','ocr',false,now() FROM j,memberships m WHERE m.tenant_id=$1 AND m.id='alice'`, tenant, kept.ID)
	lab.exec("UPDATE jobs SET run_at=now() WHERE kind='delivery' AND status='pending'")
	lab.exec(`INSERT INTO routing_versions(tenant_id,version,actor,created_at,config)
 SELECT tenant_id,1,principal_id,now(),'{}' FROM memberships WHERE tenant_id=$1 AND id='alice'`, tenant)
	lab.exec(`WITH j AS (INSERT INTO jobs(tenant_id,kind) VALUES($1,'fault_page') RETURNING id)
 INSERT INTO fault_pages(tenant_id,case_id,team_id,run_id,revision,target,directory_version,job_id,confirmed_by,confirmed_at,reason,minutes)
 SELECT $1,$2,'desk',$3,1,'synthetic',1,j.id,m.principal_id,now(),'synthetic',ARRAY[0,5] FROM j,memberships m
 WHERE m.tenant_id=$1 AND m.id='alice'`, tenant, strings.TrimPrefix(second.path, "/cases/"), second.runID)
	// Its reminder goes out after the backup, so the restored data does not know about it.
	lab.exec("UPDATE case_files SET first_due=now()-interval '1 minute' WHERE id=$1", strings.TrimPrefix(third.path, "/cases/"))
	lab.exec("UPDATE jobs SET run_at=now() WHERE kind='scan_deadlines' AND status='pending'")
	lab.exec("UPDATE attachments SET created_at=now()-interval '100 days' WHERE id=$1", old.ID)
	lab.exec(`INSERT INTO access_tokens SELECT sha256(convert_to(x,'UTF8')),$1,'alice',version,ARRAY['cases:read'],now()+interval '1 hour'
 FROM memberships,unnest(ARRAY['valid','revoked']) x WHERE tenant_id=$1 AND id='alice'`, tenant)
	if n := lab.count("SELECT count(*) FROM jobs WHERE status<>'completed' AND kind IN ('analysis','recognition','delivery','log_investigation')"); n != 4 {
		t.Fatalf("%d unfinished jobs, want one of each kind", n)
	}

	backups, target, files := realDir(t), ownDatabase(t), realDir(t)
	// Idle connections close within a second, which may be before the script looks.
	held, err := db.Acquire(t.Context())
	must(t, err)
	out, err := recovery(t, source, lab.dir, "backup.sh", backups)
	held.Release()
	if err == nil || !strings.Contains(out, "in use") {
		t.Fatalf("backed up a database in use: %s", out)
	}
	var schema string
	must(t, lab.db.QueryRow(t.Context(), "SELECT current_schema()").Scan(&schema))
	lab.exec("DROP VIEW flyway_schema_history")
	_, err = db.Exec(t.Context(), `DO $$ DECLARE r record; BEGIN
 FOR r IN SELECT tablename FROM pg_tables WHERE schemaname='`+schema+`' LOOP EXECUTE format('ALTER TABLE `+schema+`.%I SET SCHEMA public',r.tablename); END LOOP;
 ALTER FUNCTION `+schema+`.receipt_strings(jsonb) SET SCHEMA public; END $$`)
	must(t, err)
	eventually(t, func() bool {
		var open int
		must(t, main.QueryRow(t.Context(), "SELECT count(*) FROM pg_stat_activity WHERE datname=$1", db.Config().ConnConfig.Database).Scan(&open))
		return open == 0
	})
	out, err = recovery(t, source, lab.dir, "backup.sh", backups)
	if err != nil {
		t.Fatalf("backup: %s", out)
	}
	saved, err := filepath.Glob(backups + "/charlotte-*")
	must(t, err)
	if len(saved) != 1 {
		t.Fatalf("backups: %v", saved)
	}

	// Charlotte went on after the backup. Only the list of rights knows about it.
	for _, change := range []string{
		"UPDATE articles SET status='withdrawn',version=version+1,embedding=NULL,embedding_ref=NULL WHERE id='" + recalled.ID + "'",
		"UPDATE memberships SET active=false,version=version+1 WHERE id='bob'",
		"DELETE FROM member_roles WHERE member_id='dev'",
		"INSERT INTO member_roles VALUES ('" + tenant + "','dev','support')",
		"UPDATE directory SET password_hash=password_hash||'x' WHERE username='eve'",
		"DELETE FROM access_tokens WHERE digest=sha256('revoked')",
		"UPDATE case_policies SET settings=jsonb_set(settings,'{retentionDays}','{\"attachment\":30}')",
	} {
		_, err := db.Exec(t.Context(), change)
		must(t, err)
	}
	grants := filepath.Join(backups, "grants.tsv")
	if out, err := recovery(t, source, "", "backup.sh", "--grants", grants); err != nil {
		t.Fatalf("grants: %s", out)
	}

	sent := func() [4]int {
		hooks, mails := outside.received()
		searches := 0
		for _, l := range lab.logs {
			searches += int(l.calls.Load())
		}
		return [4]int{len(lab.agents[0].received()), len(hooks), len(mails), searches}
	}
	before := sent()

	// Everything that is not a whole backup and an empty target is refused.
	refused := func(why, backup, dir string, rights ...string) {
		t.Helper()
		if out, err := recovery(t, target, dir, "restore.sh", append([]string{backup}, rights...)...); err == nil || !strings.Contains(out, why) {
			t.Errorf("want refusal %q, got %v: %s", why, err, out)
		}
	}
	list, err := os.ReadFile(grants)
	must(t, err)
	short := filepath.Join(backups, "short.tsv")
	must(t, os.WriteFile(short, []byte(string(list)[strings.Index(string(list), "\n")+1:]), 0o600))
	refused("incomplete", saved[0], files, "--grants", short)
	broken := filepath.Join(backups, "broken.tsv")
	must(t, os.WriteFile(broken, []byte(strings.Replace(string(list), "\tattachment\t30\n", "\tattachment\tsoon\n", 1)), 0o600))
	refused("invalid input syntax", saved[0], files, "--grants", broken)
	refused("Usage", saved[0], files, "--unknown")
	refused("empty attachment directory", saved[0], lab.dir, "--grants", grants)
	damaged := realDir(t)
	must(t, os.CopyFS(damaged, os.DirFS(saved[0])))
	dump, err := os.ReadFile(damaged + "/database.dump")
	must(t, err)
	dump[len(dump)/2] ^= 1
	must(t, os.WriteFile(damaged+"/database.dump", dump, 0o600))
	refused("damaged", damaged, files, "--grants", grants)
	if left, _ := os.ReadDir(files); len(left) != 0 {
		t.Errorf("a refused restore left %d files", len(left))
	}

	out, err = recovery(t, target, files, "restore.sh", saved[0], "--grants", grants)
	if err != nil {
		t.Fatalf("restore: %s", out)
	}
	for _, want := range []string{"fault_page x 1", "analysis x 1", "recognition x 1", "notification x 1", "investigation x 1", `They used ["hook"]`} {
		if !strings.Contains(out, want) {
			t.Errorf("the report lacks %q:\n%s", want, out)
		}
	}
	refused("not empty", saved[0], realDir(t), "--grants", grants)

	raw, err := json.Marshal(map[string]string{"store": "file", "path": files, "scanner": "format-only"})
	must(t, err)
	t.Setenv("CHARLOTTE_ATTACHMENTS", string(raw))
	restored, err := pgxpool.New(t.Context(), target)
	must(t, err)
	t.Cleanup(restored.Close)
	var heldPage bool
	must(t, restored.QueryRow(t.Context(), `SELECT p.state='manual' AND j.status='completed' FROM fault_pages p
 JOIN jobs j ON j.tenant_id=p.tenant_id AND j.id=p.job_id WHERE p.tenant_id=$1`, tenant).Scan(&heldPage))
	if !heldPage {
		t.Fatal("restored page could be resent")
	}
	lab.dsn = target
	base, _ := lab.start("all", "main")
	eventually(t, func() bool {
		var done bool
		must(t, restored.QueryRow(t.Context(), `SELECT NOT EXISTS(SELECT FROM jobs WHERE status='running' OR status='pending' AND run_at<=now())
 AND EXISTS(SELECT FROM attachments WHERE purged_at IS NOT NULL) AND EXISTS(SELECT FROM notifications WHERE kind='deadline_overdue')`).Scan(&done))
		return done
	})
	time.Sleep(2 * time.Second)
	if after := sent(); after != before {
		t.Errorf("requests to analysis, webhook, mail, logs: %v before the backup, %v after the restore", before, after)
	}
	if entries, _ := os.ReadDir(files); len(entries) != 1 {
		t.Errorf("%d files after the purge, want only the one still kept", len(entries))
	}

	again := caseBrowser(t, base, lab.password, "alice")
	for _, c := range []analysisCase{first, second, third} {
		again.readCase(c.path)
	}
	res, err := again.http.Do(again.caseRequest("/attachments/"+kept.ID+"/content", "", "", nil))
	must(t, err)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Errorf("the kept attachment answers %d", res.StatusCode)
	}
	again.refused(again.caseRequest("/attachments/"+old.ID+"/content", "", "", nil), 410, "expired")
	same(t, "after the restore", again.search("送出申請失敗"), shared.Title)
	for _, name := range []string{"bob", "eve"} {
		browser(t, base).request("POST", "/auth/login", 401, map[string]string{"tenant": tenant, "username": name, "password": lab.password})
	}
	dev := caseBrowser(t, base, lab.password, "dev")
	dev.request("GET", first.path, 200, nil)
	var roles string
	must(t, restored.QueryRow(t.Context(), "SELECT string_agg(role_id,',') FROM member_roles WHERE member_id='dev'").Scan(&roles))
	if roles != "support" {
		t.Errorf("dev has roles %s", roles)
	}
	for token, want := range map[string]int{"valid": 200, "revoked": 401} {
		req, err := http.NewRequest("GET", base+"/api/v1/cases", nil)
		must(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		must(t, err)
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("token %s answers %d", token, res.StatusCode)
		}
	}
	// New work runs as usual, so the hold did not switch anything off for good.
	lab.alice = again
	lab.revise(third, nil)
	eventually(t, func() bool { return len(lab.agents[0].received()) == before[0]+1 })
}
