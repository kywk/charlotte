//go:build integration

package service

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

type preferencesBody struct {
	Version int
	Theme   string
	Columns []string
	Views   []struct {
		Name    string
		Default bool
		Filters map[string]string
	}
}

func (c client) readPreferences() preferencesBody {
	c.t.Helper()
	var p preferencesBody
	c.caseJSON(c.caseRequest("/me/preferences", "", "", nil), &p, 200)
	return p
}

func (c client) putPreferences(key, tag string, body any, want int) preferencesBody {
	c.t.Helper()
	req := c.caseRequest("/me/preferences", key, tag, body)
	req.Method = http.MethodPut
	var p preferencesBody
	var out any = &p
	if want != 200 {
		out = nil
	}
	c.caseJSON(req, out, want)
	return p
}

func TestPreferences(t *testing.T) {
	t.Parallel()
	db, dsn := isolatedSchema(t)
	password := seedCases(t, db)
	base, _ := start(t, "api", 200, "CHARLOTTE_ORIGIN=http://127.0.0.1", "CHARLOTTE_DATABASE_URL="+dsn)
	alice, bob, admin := caseBrowser(t, base, password, "alice"), caseBrowser(t, base, password, "bob"), caseBrowser(t, base, password, "admin")
	settings := func(views ...map[string]any) map[string]any {
		return map[string]any{"theme": "dark", "columns": []string{"due", "summary", "number"}, "views": views}
	}
	view := func(name string, filters map[string]string) map[string]any {
		return map[string]any{"name": name, "filters": filters}
	}

	defaults := alice.readPreferences()
	if defaults.Version != 0 || defaults.Theme != "system" || len(defaults.Columns) != 7 || defaults.Views == nil {
		t.Fatalf("defaults %+v", defaults)
	}

	// An administrator reads no cases but still owns their own preferences.
	admin.caseJSON(admin.caseRequest("/cases", "", "", nil), nil, 403)
	if saved := admin.putPreferences("admin-1", `"0"`, settings(), 200); saved.Version != 1 || admin.readPreferences().Theme != "dark" {
		t.Fatalf("administrator preferences %+v", saved)
	}

	mine := view("  合成檢視甲  ", map[string]string{"priority": "P1", "from": "2026-01-01T00:00:00Z", "to": "2026-02-01T00:00:00Z"})
	mine["default"] = true
	saved := alice.putPreferences("first", `"0"`, settings(mine), 200)
	got := alice.readPreferences()
	if saved.Version != 1 || got.Version != 1 || got.Views[0].Name != "合成檢視甲" || !got.Views[0].Default ||
		strings.Join(got.Columns, ",") != "number,summary,due" || got.Views[0].Filters["priority"] != "P1" {
		t.Fatalf("saved %+v, read %+v", saved, got)
	}
	// Another member of the same tenant sees only their own.
	if other := bob.readPreferences(); other.Version != 0 || len(other.Views) != 0 {
		t.Fatalf("another member sees %+v", other)
	}
	bob.putPreferences("bob-1", `"0"`, map[string]any{"theme": "light", "columns": []string{"number", "summary"}}, 200)

	// The same person with the same member ID in another tenant has a separate record, even under the same key.
	const elsewhere = "PreferencesElsewhere"
	for _, sql := range []string{
		"INSERT INTO tenants(id,local_enabled) VALUES ($1,true)",
		"INSERT INTO directory(tenant_id,principal_id,username,password_hash) SELECT $1,principal_id,username,password_hash FROM directory WHERE tenant_id='TestPreferences' AND username='alice'",
		"INSERT INTO memberships(tenant_id,id,principal_id,active) SELECT $1,id,principal_id,true FROM memberships WHERE tenant_id='TestPreferences' AND id='alice'",
		"INSERT INTO member_roles VALUES ($1,'alice','support')",
	} {
		_, err := db.Exec(t.Context(), sql, elsewhere)
		must(t, err)
	}
	stranger := browser(t, base)
	stranger.request("POST", "/auth/login", 200, map[string]string{"tenant": elsewhere, "username": "alice", "password": password})
	if p := stranger.readPreferences(); p.Version != 0 || len(p.Views) != 0 {
		t.Fatalf("other tenant sees %+v", p)
	}
	stranger.putPreferences("first", `"0"`, settings(), 200)
	if after := alice.readPreferences(); after.Version != 1 || len(after.Views) != 1 {
		t.Fatalf("overwritten by someone else: %+v", after)
	}

	// Versions, keys and replay.
	alice.putPreferences("stale", `"0"`, settings(), 412)
	alice.putPreferences("untagged", "", settings(), 400)
	alice.putPreferences("", `"1"`, settings(), 400)
	if replay := alice.putPreferences("first", `"0"`, settings(mine), 200); replay.Version != 1 || replay.Views[0].Name != "合成檢視甲" {
		t.Fatalf("replay %+v", replay)
	}
	alice.putPreferences("first", `"0"`, settings(), 409)

	long := strings.Repeat("長", 51)
	var many []map[string]any
	for i := range 21 {
		many = append(many, view(strings.Repeat("v", i+1), nil))
	}
	second := view("乙", nil)
	second["default"] = true
	columns := func(names ...string) map[string]any { return map[string]any{"theme": "dark", "columns": names} }
	for name, body := range map[string]any{
		"theme":          map[string]any{"theme": "blue", "columns": []string{"number", "summary"}},
		"hidden summary": columns("number"),
		"hidden number":  columns("summary", "due"),
		"unknown column": columns("number", "summary", "contact"),
		"twice":          columns("number", "summary", "due", "due"),
		"search":         settings(view("a", map[string]string{"q": "CS-000001"})),
		"unknown filter": settings(view("a", map[string]string{"cursor": "x"})),
		"empty value":    settings(view("a", map[string]string{"priority": ""})),
		"priority":       settings(view("a", map[string]string{"priority": "P9"})),
		"status":         settings(view("a", map[string]string{"caseStatus": "open"})),
		"progress":       settings(view("a", map[string]string{"progress": "done"})),
		"due":            settings(view("a", map[string]string{"due": "soon"})),
		"owner text":     settings(view("a", map[string]string{"ownerId": "王 小明"})),
		"time":           settings(view("a", map[string]string{"from": "昨天"})),
		"reversed":       settings(view("a", map[string]string{"from": "2026-02-01T00:00:00Z", "to": "2026-01-01T00:00:00Z"})),
		"blank name":     settings(view("  ", nil)),
		"long name":      settings(view(long, nil)),
		"control":        settings(view("a\nb", nil)),
		"same name":      settings(view("Mine", nil), view(" mine ", nil)),
		"two defaults":   settings(mine, second),
		"too many":       settings(many...),
	} {
		t.Run(name, func(t *testing.T) {
			own := alice
			own.t = t
			own.putPreferences("invalid-"+strings.ReplaceAll(name, " ", "-"), `"1"`, body, 422)
		})
	}
	alice.putPreferences("free", `"1"`, map[string]any{"theme": "dark", "columns": []string{"number", "summary"}, "q": "x"}, 400)

	// Receipts hold no names or filters, and old ones go with the next save.
	receipts := func() (keys, dump string) {
		t.Helper()
		must(t, db.QueryRow(t.Context(), `SELECT coalesce(string_agg(key,',' ORDER BY key),''),coalesce(string_agg(result::text,' '),'')
 FROM operation_keys WHERE tenant_id=$1 AND operation='PUT /api/v1/me/preferences' AND principal_id=$2`,
			t.Name(), t.Name()+"-alice").Scan(&keys, &dump))
		return keys, dump
	}
	if keys, dump := receipts(); keys != "first" || strings.Contains(dump, "合成檢視甲") || strings.Contains(dump, "P1") {
		t.Fatalf("receipts %q %s", keys, dump)
	}
	_, err := db.Exec(t.Context(), "UPDATE operation_keys SET created_at=now()-interval '25 hours' WHERE key IN ('first','bob-1')")
	must(t, err)
	alice.putPreferences("second", `"1"`, settings(), 200)
	alice.putPreferences("third", `"2"`, settings(), 200)
	if keys, _ := receipts(); keys != "second,third" {
		t.Fatalf("receipts after cleanup %q", keys)
	}
	var others int
	must(t, db.QueryRow(t.Context(), "SELECT count(*) FROM operation_keys WHERE key='bob-1'").Scan(&others))
	if others != 1 {
		t.Fatal("removed another person's receipt")
	}

	// The stored row is exactly the validated settings.
	var stored json.RawMessage
	must(t, db.QueryRow(t.Context(), "SELECT settings FROM preferences WHERE tenant_id=$1 AND member_id='alice'", t.Name()).Scan(&stored))
	if string(stored) != `{"theme": "dark", "views": [], "columns": ["number", "summary", "due"]}` {
		t.Fatalf("stored %s", stored)
	}

	_, err = db.Exec(t.Context(), "UPDATE memberships SET active=false,version=version+1 WHERE tenant_id=$1 AND id='alice'", t.Name())
	must(t, err)
	alice.caseJSON(alice.caseRequest("/me/preferences", "", "", nil), nil, 401, 403)
	alice.putPreferences("after", `"3"`, settings(), 401)
}
