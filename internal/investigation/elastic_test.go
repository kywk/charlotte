package investigation

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestElasticTruncated(t *testing.T) {
	cases := []struct {
		name     string
		total    string
		returned int
		limit    int
		want     bool
	}{
		{"returned exceeds limit", `{"value":5,"relation":"eq"}`, 6, 5, true},
		{"null total full page", `null`, 10, 10, true},
		{"empty total partial page", ``, 3, 10, false},
		{"legacy int exact match", `4`, 4, 10, false},
		{"legacy int mismatch", `12`, 10, 10, true},
		{"modern eq exact", `{"value":3,"relation":"eq"}`, 3, 10, false},
		{"modern gte truncated", `{"value":10000,"relation":"gte"}`, 10000, 10000, true},
		{"malformed total", `"bad"`, 1, 10, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := elasticTruncated(json.RawMessage(tc.total), tc.returned, tc.limit); got != tc.want {
				t.Fatalf("elasticTruncated(%s, %d, %d) = %v, want %v", tc.total, tc.returned, tc.limit, got, tc.want)
			}
		})
	}
}

func TestNewMasker(t *testing.T) {
	mask := NewMasker([]string{"  CUST-9988  ", "abc", "order_xyz_1"})
	input := "user cust-9988 called https://secret.example/a?x=1 from 10.0.0.1 and 2001:db8::1 mail a@b.co id A123456789 token Bearer s3cr3t order_xyz_1 keep abc"
	got := mask(input)
	for _, leak := range []string{"cust-9988", "secret.example", "10.0.0.1", "2001:db8::1", "a@b.co", "A123456789", "s3cr3t", "order_xyz_1"} {
		if strings.Contains(strings.ToLower(got), strings.ToLower(leak)) {
			t.Fatalf("leaked %q in masked output: %q", leak, got)
		}
	}
	if !strings.Contains(got, "keep abc") {
		t.Fatalf("short (<4 rune) identifier should not be masked: %q", got)
	}
	if clean := mask("normal error message without secrets"); clean != "normal error message without secrets" {
		t.Fatalf("clean text altered: %q", clean)
	}
}
