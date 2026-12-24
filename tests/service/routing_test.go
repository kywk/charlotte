//go:build integration

package service

import (
	"charlotte/internal/routing"
	"fmt"
	"testing"
	"time"
)

func putRoute(c client, kind, key string, version int, body any, want int) {
	req := c.caseRequest("/routing/"+kind, key, fmt.Sprintf(`"%d"`, version), body)
	req.Method = "PUT"
	c.caseJSON(req, nil, want)
}
func setupDuty(t *testing.T, admin client) {
	t.Helper()
	interval := routing.Interval{Start: time.Now().UTC().Add(-time.Hour), End: time.Now().UTC().Add(24 * time.Hour)}
	r := routing.Rule{Interval: interval, Environment: "test", Kind: "operation", Key: "c:POST /apply", Team: "desk"}
	putRoute(admin, "directory", "overlap", 0, map[string]any{"rules": []routing.Rule{r, r}}, 422)
	putRoute(admin, "directory", "directory", 0, map[string]any{"rules": []routing.Rule{r}, "schedules": map[string][]int{"P1": {0, 5, 10, 15}, "P3": {0, 5, 10, 15}}}, 200)
	s := routing.Shift{Interval: interval, Zone: "UTC", Team: "desk", Member: "other-tenant"}
	putRoute(admin, "rotations", "foreign", 1, map[string]any{"shifts": []routing.Shift{s}}, 422)
	s.Member = "dev"
	putRoute(admin, "rotations", "rotations", 1, map[string]any{"shifts": []routing.Shift{s}}, 200)
}
func TestDirectoryC52(t *testing.T) {
	t.Setenv("CHARLOTTE_FAULT_TENANTS", t.Name())
	base, password := setupCases(t)
	admin := caseBrowser(t, base, password, "admin")
	setupDuty(t, admin)
	var d routing.Directory
	admin.caseJSON(admin.caseRequest("/routing/directory", "", "", nil), &d, 200)
	if d.Version != 2 || len(d.Shifts) != 1 {
		t.Fatal(d)
	}
	alice := caseBrowser(t, base, password, "alice")
	alice.caseJSON(alice.caseRequest("/routing/directory", "", "", nil), nil, 403)
}
