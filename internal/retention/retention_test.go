package retention

import "testing"

func TestOnlyGrantedPeriods(t *testing.T) {
	const grant = `{"tenantId":"demo","category":"attachment","minDays":7,"maxDays":30}`
	t.Setenv("CHARLOTTE_RETENTION", "["+grant+"]")
	for _, c := range []struct {
		tenant, category string
		days             int
		want             bool
	}{{"demo", "attachment", 7, true}, {"demo", "attachment", 30, true}, {"demo", "attachment", 6, false},
		{"demo", "attachment", 31, false}, {"demo", "case", 7, false}, {"other", "attachment", 7, false}} {
		if got := Allowed(c.tenant, map[string]int{c.category: c.days}); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
	for _, raw := range []string{"{}", "[" + grant + "," + grant + "]",
		`[{"tenantId":"demo","category":"logs","minDays":1,"maxDays":2}]`,
		`[{"tenantId":"demo","category":"case","minDays":0,"maxDays":2}]`} {
		t.Setenv("CHARLOTTE_RETENTION", raw)
		if Allowed("demo", map[string]int{"attachment": 7}) {
			t.Errorf("accepted %s", raw)
		}
	}
}
