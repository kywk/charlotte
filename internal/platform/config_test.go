package platform

import (
	"strings"
	"testing"
)

func TestRejectInvalidConfigWithoutLeakingCredentials(t *testing.T) {
	for _, tc := range []struct{ mode, db, addr string }{
		{"other", "postgres://localhost/demo", ":8080"},
		{"api", "", ":8080"},
		{"worker", "postgres://synthetic@localhost/demo?pool_max_conns=bad", ":8080"},
		{"all", "postgres://localhost/demo", ":65536"},
	} {
		_, err := ParseConfig([]string{tc.mode}, tc.db, tc.addr)
		if err == nil || strings.Contains(err.Error(), "synthetic") {
			t.Fatal("expected a sanitized configuration error")
		}
	}
}
