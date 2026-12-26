package cases

import (
	"testing"
	"time"

	"charlotte/internal/sla"
)

func TestMetricBuckets(t *testing.T) {
	zone, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatal(err)
	}
	// Sunday evening in UTC is already Monday, the first of the month, in Taipei.
	for _, c := range []struct{ at, day, week, month string }{
		{"2027-01-31T15:59:59Z", "2027-01-31", "2027-01-25", "2027-01-01"},
		{"2027-01-31T16:00:00Z", "2027-02-01", "2027-02-01", "2027-02-01"},
		{"2027-01-01T04:00:00Z", "2027-01-01", "2026-12-28", "2027-01-01"},
	} {
		at, err := time.Parse(time.RFC3339, c.at)
		if err != nil {
			t.Fatal(err)
		}
		for bucket, want := range map[string]string{"day": c.day, "week": c.week, "month": c.month} {
			if got := (metricFilter{bucket: bucket, zone: zone}).key(at); got != want {
				t.Errorf("%s %s: got %s, want %s", c.at, bucket, got, want)
			}
		}
	}
}

func TestPunctuality(t *testing.T) {
	start := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	at := func(minutes int) *time.Time { v := start.Add(time.Duration(minutes) * time.Minute); return &v }
	pausing, running := sla.Default(), sla.Default()
	running.PauseOnWaiting = false
	for name, c := range map[string]struct {
		done, waiting *time.Time
		calendar      sla.Calendar
		now           int
		want          string
	}{
		"done at the deadline":      {done: at(60), calendar: pausing, now: 90, want: onTime},
		"done after it":             {done: at(61), calendar: pausing, now: 90, want: late},
		"open before it":            {calendar: pausing, now: 59, want: notDue},
		"open at the deadline":      {calendar: pausing, now: 60, want: late},
		"paused before it":          {waiting: at(59), calendar: pausing, now: 90, want: notDue},
		"paused when already late":  {waiting: at(60), calendar: pausing, now: 90, want: late},
		"waiting without any pause": {waiting: at(59), calendar: running, now: 90, want: late},
	} {
		r := caseRound{WaitingSince: c.waiting, Calendar: &c.calendar}
		if got := r.punctual(*at(60), c.done, *at(c.now)); got != c.want {
			t.Errorf("%s: got %s, want %s", name, got, c.want)
		}
	}
}

func TestMetricSummary(t *testing.T) {
	minutes := int64(0)
	rows := []metricCase{
		{Bucket: "2026-02", FirstReply: late, Resolution: notDue, IncidentIDs: []string{"a"}},
		{Bucket: "2026-01", FirstReply: onTime, Resolution: late, IncidentIDs: []string{"a", "b"}, HandlingMinutes: &minutes, Reopened: 2},
		{Bucket: "2026-01", FirstReply: late, Resolution: notDue, IncidentIDs: []string{"a"}},
	}
	buckets := metricBuckets{}
	for _, row := range rows {
		buckets.add(row)
	}
	got := buckets.items()
	if len(got) != 4 || got[0].Bucket != "2026-01" || got[2].Bucket != "2026-02" {
		t.Fatalf("bucket order: %+v", got)
	}
	first, resolution := got[0], got[1]
	if first.Measure != "first_reply" || first.Cases != 2 || first.Eligible != 2 || first.OnTime != 1 ||
		first.Incidents != 2 || first.Resolved != nil || got[2].Incidents != 1 {
		t.Fatalf("first reply: %+v", got)
	}
	if resolution.Measure != "resolution" || resolution.Eligible != 1 || resolution.OnTime != 0 ||
		resolution.Incidents != 2 || *resolution.Reopened != 2 || *resolution.Resolved != 1 || *resolution.HandlingMinutes != 0 {
		t.Fatalf("resolution: %+v", got)
	}
	if empty := (metricBuckets{}).items(); empty == nil || len(empty) != 0 {
		t.Fatalf("empty response must encode as []")
	}
}
