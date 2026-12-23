package sla

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func instant(s string) time.Time {
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return v
}

func TestC31WaitingAcrossHoliday(t *testing.T) {
	c := Calendar{TimeZone: "Asia/Taipei", WeeklySlots: []string{"Fri 09:00-17:00", "Mon 09:00-17:00", "Tue 13:00-17:00", "Tue 09:00-12:00", "Wed 09:00-17:00"}, Holidays: []string{"2026-12-28"}, PauseOnWaiting: true, Targets: []Target{{"P2", 90, 480}}}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	// Friday 16:00 local. Tuesday has an unpaid lunch break.
	first, resolve := c.Deadlines(instant("2026-12-25T08:00:00Z"), "P2")
	check := func(got time.Time, want string) {
		t.Helper()
		if !got.Equal(instant(want)) {
			t.Errorf("got %v, want %s", got, want)
		}
	}
	check(first, "2026-12-29T09:30:00+08:00")
	check(resolve, "2026-12-29T17:00:00+08:00")
	from, to := instant("2026-12-25T16:30:00+08:00"), instant("2026-12-29T10:00:00+08:00")
	check(c.Pause(first, from, to), "2026-12-29T11:00:00+08:00")
	check(c.Pause(resolve, from, to), "2026-12-30T10:30:00+08:00")
	for _, start := range []time.Time{first, first.Add(time.Second), to} {
		if got := c.Pause(first, start, to); !got.Equal(first) {
			t.Errorf("expired deadline changed to %v", got)
		}
	}
	if got := c.Pause(resolve, instant("2026-12-25T17:00:00+08:00"), instant("2026-12-29T09:00:00+08:00")); !got.Equal(resolve) {
		t.Error("nonworking time credited")
	}
	c.PauseOnWaiting = false
	if !c.Pause(first, from, to).Equal(first) {
		t.Error("pause disabled")
	}
}

func TestDefaultAndContract(t *testing.T) {
	c := Default()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	start := instant("2026-12-26T23:59:59.123Z")
	for _, p := range []string{"P1", "P2", "P3", "P4"} {
		a, b := c.Deadlines(start, p)
		if !a.After(start) || !b.After(a) {
			t.Errorf("%s: %v %v", p, a, b)
		}
	}
	var custom Calendar
	if err := json.Unmarshal([]byte(`{"timeZone":"UTC","weeklySlots":["Mon 09:00-10:00"],"holidays":[],"pauseOnWaiting":true,"targets":[{"priority":"P1","firstMinutes":0,"resolveMinutes":60}]}`), &custom); err != nil {
		t.Fatal(err)
	}
	a, b := custom.Deadlines(start, "P1")
	if !a.Equal(start) || !b.Equal(instant("2026-12-28T10:00:00Z")) {
		t.Fatal(a, b)
	}
	a, b = custom.Deadlines(start, "P3")
	if !a.IsZero() || !b.IsZero() {
		t.Fatal("unconfigured target")
	}
	data, err := json.Marshal(c)
	var roundTrip Calendar
	if err != nil || json.Unmarshal(data, &roundTrip) != nil || !reflect.DeepEqual(c, roundTrip) {
		t.Fatal(string(data))
	}
}

func TestDaylightSaving(t *testing.T) {
	c := Default()
	c.TimeZone = "America/New_York"
	c.WeeklySlots = []string{"Sun 01:00-04:00"}
	c.Targets = []Target{{"P1", 120, 240}}
	a, _ := c.Deadlines(instant("2026-03-08T01:00:00-05:00"), "P1")
	_, b := c.Deadlines(instant("2026-11-01T01:00:00-04:00"), "P1")
	if !a.Equal(instant("2026-03-08T04:00:00-04:00")) || !b.Equal(instant("2026-11-01T04:00:00-05:00")) {
		t.Fatal(a, b)
	}
}

func TestInvalidCalendars(t *testing.T) {
	for _, change := range []func(*Calendar){
		func(c *Calendar) { c.TimeZone = "Invalid/Zone" },
		func(c *Calendar) { c.WeeklySlots = nil },
		func(c *Calendar) { c.WeeklySlots = []string{"Mon 09:00-09:00"} },
		func(c *Calendar) { c.WeeklySlots = []string{"Foo 09:00-17:00"} },
		func(c *Calendar) { c.WeeklySlots = []string{"Mon 09:00-24:01"} },
		func(c *Calendar) { c.WeeklySlots = append(c.WeeklySlots, "Mon 09:00-17:00") },
		func(c *Calendar) { c.Holidays = []string{"2026-02-29"} },
		func(c *Calendar) { c.Targets[0].FirstMinutes = -1 },
		func(c *Calendar) { c.Targets[0].Priority = "P5" },
		func(c *Calendar) { c.Targets[0].Priority = "P2" },
	} {
		c := Default()
		change(&c)
		if c.Validate() == nil {
			t.Errorf("accepted %+v", c)
		}
		a, b := c.Deadlines(instant("2026-01-01T00:00:00Z"), "P1")
		if !a.IsZero() || !b.IsZero() {
			t.Fatal(a, b)
		}
	}
}
