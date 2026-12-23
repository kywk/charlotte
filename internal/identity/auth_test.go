package identity

import (
	"slices"
	"testing"
)

func TestBearerCannotExpandOrBypassScopes(t *testing.T) {
	roles := []string{"admin", "engineer", "support"}
	if got := permissions(roles, []string{"cases:read"}, true); !slices.Equal(got, []string{"cases:read"}) {
		t.Fatalf("expected one grant from overlapping roles, got %v", got)
	}
	if got := permissions(roles, nil, true); got == nil || len(got) != 0 {
		t.Fatalf("empty bearer scope must produce an empty JSON array, got %#v", got)
	}
}

func TestRejectAmbiguousMemberPatch(t *testing.T) {
	for _, body := range []string{
		`{"active":true,"active":false}`,
		`{"Active":true}`,
		`{"active":null}`,
		`{"active":true,"tenantId":"east"}`,
		`{"active":true} {}`,
	} {
		if validObject([]byte(body), &memberChange{}) {
			t.Errorf("accepted %s", body)
		}
	}
}
