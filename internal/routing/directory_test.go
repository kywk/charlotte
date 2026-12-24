package routing

import (
	"testing"
	"time"
)

func TestResponsibilityC52C53(t *testing.T) {
	zone, _ := time.LoadLocation("Asia/Taipei")
	day := time.Date(2026, 12, 25, 23, 0, 0, 0, zone)
	period := Interval{day, day.Add(8 * time.Hour)}
	d := Directory{Rules: []Rule{{period, "prod", "operation", "c:POST /apply", "one"}, {period, "prod", "operation", "c:GET /query", "two"}, {period, "prod", "service", "c", "service"}, {period, "prod", "system", "system", "system"}, {period, "prod", "fallback", "", "desk"}},
		Shifts:    []Shift{{period, "one", "dev", 0, "Asia/Taipei", false}, {Interval{day.Add(time.Hour), day.Add(2 * time.Hour)}, "one", "other", 0, "Asia/Taipei", true}},
		Schedules: map[string][]int{"P1": {0, 5, 10, 15}}}
	if !d.Valid() {
		t.Fatal(d)
	}
	for _, tc := range []struct{ op, service, system, want string }{{"c:POST /apply", "c", "system", "one"}, {"c:GET /query", "c", "system", "two"}, {"", "c", "system", "service"}, {"", "", "system", "system"}, {"", "", "", "desk"}} {
		r, ok := d.Match("prod", tc.op, tc.service, tc.system, day)
		if !ok || r.Team != tc.want {
			t.Fatal(r)
		}
	}
	for hour, want := range map[int]string{0: "dev", 1: "other", 2: "dev", 8: ""} {
		s, _ := d.Duty("one", 0, day.Add(time.Duration(hour)*time.Hour))
		if s.Member != want {
			t.Fatal(s)
		}
	}
	d.Rules = append(d.Rules, d.Rules[0])
	if d.Valid() {
		t.Fatal("overlap")
	}
}
