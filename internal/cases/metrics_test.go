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
