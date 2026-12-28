package cases

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"

	"charlotte/internal/identity"
)

func TestPermitted(t *testing.T) {
	actor := func(roles, perms []string) identity.Actor {
		return identity.Actor{Session: identity.Session{Roles: roles, Permissions: perms}}
	}
	cases := []struct {
		name  string
		actor identity.Actor
		path  string
		write bool
		want  bool
	}{
		{"preferences own", actor(nil, nil), "/api/v1/me/preferences", true, true},
		{"me other path needs cases:read", actor(nil, nil), "/api/v1/me/other", false, false},
		{"routing needs members:manage", actor(nil, []string{"cases:read", "cases:write"}), "/api/v1/routing", false, false},
		{"routing with members:manage", actor(nil, []string{"members:manage"}), "/api/v1/routing", true, true},
		{"log-sources needs sources:manage", actor(nil, []string{"sources:manage"}), "/api/v1/log-sources", true, true},
		{"audit needs audit:read", actor(nil, []string{"audit:read"}), "/api/v1/audit", false, true},
		{"deliveries needs members:manage", actor(nil, []string{"members:manage"}), "/api/v1/deliveries", false, true},
		{"metrics needs both grants", actor(nil, []string{"metrics:read"}), "/api/v1/metrics", false, false},
		{"metrics with both grants", actor(nil, []string{"cases:read", "metrics:read"}), "/api/v1/metrics", false, true},
		{"notifications write allowed with cases:read", actor(nil, []string{"cases:read"}), "/api/v1/notifications/1/read", true, true},
		{"knowledge review needs knowledge:review", actor(nil, []string{"cases:read", "cases:write"}), "/api/v1/knowledge/1/reviews", true, false},
		{"knowledge review granted", actor(nil, []string{"knowledge:review"}), "/api/v1/knowledge/1/reviews", true, true},
		{"knowledge read with knowledge:review", actor(nil, []string{"knowledge:review"}), "/api/v1/knowledge", false, true},
		{"settings admin", actor(nil, []string{"members:manage"}), "/api/v1/settings", true, true},
		{"settings support_lead write", actor([]string{"support_lead"}, []string{"cases:read", "cases:write"}), "/api/v1/settings", true, true},
		{"settings support denied", actor([]string{"support"}, []string{"cases:read", "cases:write"}), "/api/v1/settings", false, false},
		{"cases read", actor(nil, []string{"cases:read"}), "/api/v1/cases", false, true},
		{"cases write denied without cases:write", actor(nil, []string{"cases:read"}), "/api/v1/cases", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := permitted(tc.actor, tc.path, tc.write); got != tc.want {
				t.Fatalf("permitted(%s, write=%v) = %v, want %v", tc.path, tc.write, got, tc.want)
			}
		})
	}
}

func TestCursorPagination(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	newReq := func(target string, actor string) *request {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		return &request{
			r:     r,
			key:   key,
			actor: identity.Actor{MemberID: actor},
		}
	}

	q := newReq("/api/v1/cases?status=working&limit=25", "m1")
	after, limit, err := q.page()
	if err != nil || after != "" || limit != 25 {
		t.Fatalf("initial page = (%q, %d, %v)", after, limit, err)
	}
	cur := q.cursor("2026-12-28|CS-1001")

	q2 := newReq("/api/v1/cases?status=working&limit=25&cursor="+cur, "m1")
	after, limit, err = q2.page()
	if err != nil || after != "2026-12-28|CS-1001" || limit != 25 {
		t.Fatalf("valid cursor page = (%q, %d, %v)", after, limit, err)
	}

	// Filter change invalidates cursor.
	if _, _, err := newReq("/api/v1/cases?status=closed&limit=25&cursor="+cur, "m1").page(); err == nil {
		t.Fatal("expected error when query filter changes")
	}
	// Different actor invalidates cursor.
	if _, _, err := newReq("/api/v1/cases?status=working&limit=25&cursor="+cur, "m2").page(); err == nil {
		t.Fatal("expected error for different actor")
	}
	// Limit out of bounds.
	for _, bad := range []string{"0", "201", "-1", "abc"} {
		if _, _, err := newReq("/api/v1/cases?limit="+bad, "m1").page(); err == nil {
			t.Fatalf("expected error for limit=%s", bad)
		}
	}
	// Tampered cursor.
	if _, _, err := newReq("/api/v1/cases?status=working&cursor=not-valid-base64!", "m1").page(); err == nil {
		t.Fatal("expected error for tampered cursor")
	}
}

func TestValidTransitions(t *testing.T) {
	if validTransitions(nil) {
		t.Fatal("nil rules should be invalid")
	}
	if !validTransitions([]transitionRule{}) {
		t.Fatal("empty non-nil rules should be valid")
	}
	if !validTransitions([]transitionRule{{From: "new", To: "working", Roles: []string{"support", "admin"}, ReasonRequired: true}}) {
		t.Fatal("valid rule rejected")
	}
	if validTransitions([]transitionRule{
		{From: "new", To: "working", Roles: []string{"support"}},
		{From: "new", To: "working", Roles: []string{"admin"}},
	}) {
		t.Fatal("duplicate transition pair should be rejected")
	}
	if validTransitions([]transitionRule{{From: "unknown", To: "working", Roles: []string{"support"}}}) {
		t.Fatal("unknown status should be rejected")
	}
	if validTransitions([]transitionRule{{From: "new", To: "working", Roles: []string{"superhero"}}}) {
		t.Fatal("unknown role should be rejected")
	}
	if validTransitions([]transitionRule{{From: "new", To: "working", Roles: nil}}) {
		t.Fatal("nil roles slice should be rejected")
	}
}

func TestDecodeCalendar(t *testing.T) {
	validJSON := `{
		"timeZone": "Asia/Taipei",
		"weeklySlots": ["Mon 09:00-18:00", "Tue 09:00-18:00"],
		"holidays": ["2027-01-01"],
		"pauseOnWaiting": true,
		"targets": [
			{"priority": "P1", "firstMinutes": 15, "resolveMinutes": 240},
			{"priority": "P2", "firstMinutes": 30, "resolveMinutes": 480},
			{"priority": "P3", "firstMinutes": 60, "resolveMinutes": 1440},
			{"priority": "P4", "firstMinutes": 240, "resolveMinutes": 2880}
		]
	}`
	cal, err := decodeCalendar(json.NewDecoder(strings.NewReader(validJSON)))
	if err != nil || cal.TimeZone != "Asia/Taipei" || len(cal.Targets) != 4 {
		t.Fatalf("valid calendar failed: %+v, err=%v", cal, err)
	}

	// Exceeding 52 nominal work weeks (weekly = 60 min -> 52*60 = 3120).
	tooSparse := `{
		"timeZone": "UTC",
		"weeklySlots": ["Mon 09:00-10:00"],
		"holidays": [],
		"pauseOnWaiting": false,
		"targets": [
			{"priority": "P1", "firstMinutes": 15, "resolveMinutes": 60},
			{"priority": "P2", "firstMinutes": 30, "resolveMinutes": 120},
			{"priority": "P3", "firstMinutes": 60, "resolveMinutes": 240},
			{"priority": "P4", "firstMinutes": 240, "resolveMinutes": 3121}
		]
	}`
	if _, err := decodeCalendar(json.NewDecoder(strings.NewReader(tooSparse))); err == nil {
		t.Fatal("expected error when target exceeds 52 nominal work weeks")
	}

	// Missing pauseOnWaiting should fail.
	missingPause := strings.Replace(validJSON, `"pauseOnWaiting": true,`, ``, 1)
	if _, err := decodeCalendar(json.NewDecoder(strings.NewReader(missingPause))); err == nil {
		t.Fatal("expected error when pauseOnWaiting is omitted")
	}
}

func TestMediaTypeAndFileName(t *testing.T) {
	if got := mediaType([]byte("\x89PNG\r\n\x1a\nrest")); got != "image/png" {
		t.Fatalf("png got %q", got)
	}
	if got := mediaType([]byte("\xff\xd8\xff\xe0jpeg")); got != "image/jpeg" {
		t.Fatalf("jpeg got %q", got)
	}
	if got := mediaType([]byte("%PDF-1.7\n")); got != "application/pdf" {
		t.Fatalf("pdf got %q", got)
	}
	if got := mediaType([]byte("hello\tworld\r\nline2\f")); got != PlainText {
		t.Fatalf("text got %q", got)
	}
	for _, bad := range [][]byte{
		{},
		{0xff, 0xfe, 0xfd},            // invalid UTF-8
		[]byte("has\x00null byte"),    // NUL control char
		[]byte("has\x07bell control"), // BEL control char
	} {
		if got := mediaType(bad); got != "" {
			t.Fatalf("expected empty mediaType for %x, got %q", bad, got)
		}
	}

	makePart := func(disposition string) *multipart.Part {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", disposition)
		pw, _ := mw.CreatePart(h)
		_, _ = pw.Write([]byte("x"))
		_ = mw.Close()
		mr := multipart.NewReader(&buf, mw.Boundary())
		p, _ := mr.NextRawPart()
		return p
	}

	// Strip Windows/Unix paths and BiDi RLO (U+202E) control characters.
	if got := fileName(makePart(`form-data; name="file"; filename="C:\evil\foo` + "\u202e" + `gpj.exe"`)); got != "foogpj.exe" {
		t.Fatalf("sanitized filename = %q", got)
	}
	// Dots-only falls back to "attachment".
	if got := fileName(makePart(`form-data; name="file"; filename="... "`)); got != "attachment" {
		t.Fatalf("dots filename = %q", got)
	}
	// Long filename keeps the trailing 120 runes (preserving extension).
	long := strings.Repeat("a", 150) + ".log"
	gotLong := fileName(makePart(`form-data; name="file"; filename="` + long + `"`))
	if len([]rune(gotLong)) != 120 || !strings.HasSuffix(gotLong, ".log") {
		t.Fatalf("long filename = %q (len=%d)", gotLong, len([]rune(gotLong)))
	}
}
