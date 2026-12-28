//go:build integration

package service

import (
	"os"
	"testing"
)

func runCaseWorkbench(t *testing.T, spec string) {
	t.Helper()
	if os.Getenv("CHARLOTTE_BROWSER") != "1" {
		t.Skip("requires CHARLOTTE_BROWSER=1")
	}
	t.Parallel()
	db, dsn := isolatedSchema(t)
	password := seedCases(t, db)
	base, _ := start(t, "api", 200, "CHARLOTTE_ORIGIN=http://127.0.0.1", "CHARLOTTE_DATABASE_URL="+dsn)
	workbench(t, "http://"+address(t), base, password, spec)
}

func TestCaseFormsWorkbench(t *testing.T) {
	runCaseWorkbench(t, "caseforms.spec.ts")
}

func TestContinuityWorkbench(t *testing.T) {
	runCaseWorkbench(t, "continuity.spec.ts")
}

func TestPreferencesWorkbench(t *testing.T) {
	runCaseWorkbench(t, "preferences.spec.ts")
}
