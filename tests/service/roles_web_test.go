//go:build integration

package service

import (
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// seedRoles adds the two roles that the shared case fixture lacks.
func seedRoles(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	for _, user := range []struct{ name, role, team string }{{"carl", "engineer", "desk"}, {"rita", "reviewer", ""}} {
		principal := t.Name() + "-" + user.name
		_, err := db.Exec(t.Context(), "INSERT INTO principals(id,display_name) VALUES ($1,$2)", principal, user.name)
		must(t, err)
		for _, sql := range []string{
			`INSERT INTO directory(tenant_id,principal_id,username,password_hash)
  SELECT $1,$2,$3,password_hash FROM directory WHERE tenant_id=$1 AND username='alice'`,
			"INSERT INTO memberships(tenant_id,id,principal_id,active) VALUES ($1,$3,$2,true)",
		} {
			_, err = db.Exec(t.Context(), sql, t.Name(), principal, user.name)
			must(t, err)
		}
		_, err = db.Exec(t.Context(), "INSERT INTO member_roles VALUES ($1,$2,$3)", t.Name(), user.name, user.role)
		must(t, err)
		if user.team != "" {
			_, err = db.Exec(t.Context(), "INSERT INTO member_teams VALUES ($1,$2,$3)", t.Name(), user.name, user.team)
			must(t, err)
		}
	}
}

func roleBrowsers(t *testing.T, spec string, seed func(string, string)) {
	t.Helper()
	if os.Getenv("CHARLOTTE_BROWSER") != "1" {
		t.Skip("requires CHARLOTTE_BROWSER=1")
	}
	t.Parallel()
	db, dsn := isolatedSchema(t)
	password := seedCases(t, db)
	seedRoles(t, db)
	base, _ := start(t, "api", 200, "CHARLOTTE_ORIGIN=http://127.0.0.1", "CHARLOTTE_DATABASE_URL="+dsn)
	seed(base, password)
	workbench(t, "http://"+address(t), base, password, spec)
}

func TestRolesWorkbench(t *testing.T) {
	roleBrowsers(t, "roles.spec.ts", func(string, string) {})
}

func TestRecoveryWorkbench(t *testing.T) {
	roleBrowsers(t, "recovery.spec.ts", func(base, password string) {
		alice := caseBrowser(t, base, password, "alice")
		alice.caseJSON(alice.caseRequest("/cases", "reply-case", "", map[string]any{"description": "合成回覆案件"}), nil, 201)
	})
}
