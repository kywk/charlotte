package platform

import (
	"os"
	"path/filepath"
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

func TestReadPassword(t *testing.T) {
	c, err := ParseConfig([]string{"api"}, "postgres://user:url@localhost/demo", "")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "password")
	for _, tc := range []struct {
		body, want string
		ok         bool
	}{{"", "url", false}, {"\n", "url", false}, {" p@ss/word \n", " p@ss/word ", true}} {
		if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := c.ReadPassword(path); (err == nil) != tc.ok || c.Database.ConnConfig.Password != tc.want {
			t.Errorf("%q: got %q, %v", tc.body, c.Database.ConnConfig.Password, err)
		}
	}
	if c.ReadPassword("") != nil || c.ReadPassword(path+"-missing") == nil {
		t.Error("only an unset path may be ignored")
	}
}
