package identity

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestMemberChangeValidate(t *testing.T) {
	str := func(s string) *string { return &s }
	boolPtr := func(b bool) *bool { return &b }
	list := func(s ...string) *[]string { return &s }

	t.Run("create valid deduplicates and sorts", func(t *testing.T) {
		c := memberChange{
			PrincipalID: str("user-1"),
			TeamIDs:     list("team-b", "team-a", "team-b"),
			Roles:       list("support", "admin", "support"),
			Active:      boolPtr(true),
		}
		if !c.validate(true) {
			t.Fatal("expected valid create")
		}
		if !slices.Equal(*c.TeamIDs, []string{"team-a", "team-b"}) {
			t.Fatalf("teamIds not sorted/compacted: %v", *c.TeamIDs)
		}
		if !slices.Equal(*c.Roles, []string{"admin", "support"}) {
			t.Fatalf("roles not sorted/compacted: %v", *c.Roles)
		}
	})

	t.Run("create missing required field", func(t *testing.T) {
		c := memberChange{PrincipalID: str("user-1"), Roles: list("support"), Active: boolPtr(true)}
		if c.validate(true) {
			t.Fatal("expected create without teamIds to fail")
		}
	})

	t.Run("patch empty fails", func(t *testing.T) {
		var c memberChange
		if c.validate(false) {
			t.Fatal("expected empty patch to fail")
		}
	})

	t.Run("patch empty roles fails", func(t *testing.T) {
		empty := []string{}
		c := memberChange{Roles: &empty}
		if c.validate(false) {
			t.Fatal("expected empty roles to fail")
		}
	})

	t.Run("invalid identifier fails", func(t *testing.T) {
		c := memberChange{PrincipalID: str("bad id with spaces")}
		if c.validate(false) {
			t.Fatal("expected invalid principalId to fail")
		}
	})
}

func TestCredential(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "bearer tok_123")
	if raw, bearer := credential(req); raw != "tok_123" || !bearer {
		t.Fatalf("bearer = (%q, %v)", raw, bearer)
	}

	// Multiple Authorization headers rejected.
	reqMulti := httptest.NewRequest(http.MethodGet, "/", nil)
	reqMulti.Header.Add("Authorization", "Bearer a")
	reqMulti.Header.Add("Authorization", "Bearer b")
	if raw, bearer := credential(reqMulti); raw != "" || !bearer {
		t.Fatalf("multi auth = (%q, %v)", raw, bearer)
	}

	// Token with whitespace/comma rejected.
	reqBad := httptest.NewRequest(http.MethodGet, "/", nil)
	reqBad.Header.Set("Authorization", "Bearer a,b")
	if raw, bearer := credential(reqBad); raw != "" || !bearer {
		t.Fatalf("bad token = (%q, %v)", raw, bearer)
	}

	// Cookie fallback.
	reqCookie := httptest.NewRequest(http.MethodGet, "/", nil)
	reqCookie.AddCookie(&http.Cookie{Name: sessionCookie, Value: "sess_abc"})
	if raw, bearer := credential(reqCookie); raw != "sess_abc" || bearer {
		t.Fatalf("cookie = (%q, %v)", raw, bearer)
	}

	// Duplicate session cookies rejected.
	reqCookie.AddCookie(&http.Cookie{Name: sessionCookie, Value: "sess_def"})
	if raw, bearer := credential(reqCookie); raw != "" || bearer {
		t.Fatalf("duplicate cookie = (%q, %v)", raw, bearer)
	}
}
