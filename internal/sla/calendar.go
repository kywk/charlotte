// Package sla computes deadlines in a tenant's working hours.
package sla

import (
	"cmp"
	"fmt"
	"iter"
	"slices"
	"time"
)

type Calendar struct {
	TimeZone       string   `json:"timeZone"`
	WeeklySlots    []string `json:"weeklySlots"`
	Holidays       []string `json:"holidays"`
	PauseOnWaiting bool     `json:"pauseOnWaiting"`
	Targets        []Target `json:"targets"`
}

type Target struct {
	Priority       string `json:"priority"`
	FirstMinutes   int    `json:"firstMinutes"`
	ResolveMinutes int    `json:"resolveMinutes"`
}

func Default() Calendar {
	c := Calendar{TimeZone: "UTC", Holidays: []string{}, PauseOnWaiting: true,
		Targets: []Target{{"P1", 15, 240}, {"P2", 30, 480}, {"P3", 60, 1440}, {"P4", 240, 2880}}}
	for day := time.Sunday; day <= time.Saturday; day++ {
		c.WeeklySlots = append(c.WeeklySlots, day.String()[:3]+" 00:00-24:00")
	}
	return c
}

type slot struct{ start, end time.Duration }
type schedule struct {
	continuous bool
	zone       *time.Location
	week       [7][]slot
	holidays   map[string]bool
	targets    map[string]Target
}

func (c Calendar) Validate() error {
	_, err := c.compile()
	return err
}

// The common calendar is immutable and shared. Default still gives callers
// their own slices. PauseOnWaiting is applied by callers, never by compile.
var standard = Default()
var standardSchedule, standardError = standard.build()

func (c Calendar) compile() (*schedule, error) {
	if c.TimeZone == standard.TimeZone && slices.Equal(c.Holidays, standard.Holidays) &&
		slices.Equal(c.WeeklySlots, standard.WeeklySlots) && slices.Equal(c.Targets, standard.Targets) {
		return standardSchedule, standardError
	}
	return c.build()
}

func (c Calendar) build() (*schedule, error) {
	zone, err := time.LoadLocation(c.TimeZone)
	if err != nil || c.TimeZone == "" || c.TimeZone == "Local" {
		return nil, fmt.Errorf("invalid timeZone %q", c.TimeZone)
	}
	s := &schedule{zone: zone, holidays: map[string]bool{}, targets: map[string]Target{}}
	if len(c.WeeklySlots) == 0 {
		return nil, fmt.Errorf("weeklySlots requires working hours")
	}
	for _, raw := range c.WeeklySlots {
		day, w, ok := parseSlot(raw)
		if !ok {
			return nil, fmt.Errorf("invalid weekly slot %q", raw)
		}
		s.week[day] = append(s.week[day], w)
	}
	s.continuous = len(c.Holidays) == 0 && zone == time.UTC
	for day, windows := range s.week {
		if len(windows) != 1 || windows[0] != (slot{0, 24 * time.Hour}) {
			s.continuous = false
		}
		slices.SortFunc(windows, func(a, b slot) int { return cmp.Compare(a.start, b.start) })
		for i := 1; i < len(windows); i++ {
			if windows[i].start < windows[i-1].end {
				return nil, fmt.Errorf("overlapping slots on %s", time.Weekday(day))
			}
		}
	}
	for _, date := range c.Holidays {
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			return nil, fmt.Errorf("invalid holiday %q", date)
		}
		s.holidays[date] = true
	}
	const maxMinutes = (1<<63 - 1) / int64(time.Minute)
	for _, t := range c.Targets {
		_, duplicate := s.targets[t.Priority]
		if !slices.Contains([]string{"P1", "P2", "P3", "P4"}, t.Priority) || duplicate ||
			t.FirstMinutes < 0 || t.ResolveMinutes < 0 || int64(t.FirstMinutes) > maxMinutes || int64(t.ResolveMinutes) > maxMinutes {
			return nil, fmt.Errorf("invalid or duplicate target %q", t.Priority)
		}
		s.targets[t.Priority] = t
	}
	return s, nil
}

func parseSlot(raw string) (time.Weekday, slot, bool) {
	if len(raw) != 15 || raw[3] != ' ' || raw[9] != '-' {
		return 0, slot{}, false
	}
	start, err := time.Parse("15:04", raw[4:9])
	if err != nil {
		return 0, slot{}, false
	}
	var day time.Weekday
	for ; day <= time.Saturday; day++ {
		if day.String()[:3] == raw[:3] {
			break
		}
	}
	w := slot{time.Duration(start.Hour()*60+start.Minute()) * time.Minute, 24 * time.Hour}
	if raw[10:] != "24:00" {
		end, err := time.Parse("15:04", raw[10:])
		if err != nil {
			return 0, slot{}, false
		}
		w.end = time.Duration(end.Hour()*60+end.Minute()) * time.Minute
	}
	return day, w, day <= time.Saturday && w.start < w.end
}

// Deadlines returns zero times for invalid calendars or unconfigured priorities.
func (c Calendar) Deadlines(start time.Time, priority string) (first, resolution time.Time) {
	s, err := c.compile()
	if err != nil {
		return
	}
	t, ok := s.targets[priority]
	if !ok {
		return
	}
	return s.advance(start, time.Duration(t.FirstMinutes)*time.Minute), s.advance(start, time.Duration(t.ResolveMinutes)*time.Minute)
}

// Pause credits only working time in [from,to) for a still-open deadline.
func (c Calendar) Pause(due, from, to time.Time) time.Time {
	if !c.PauseOnWaiting || !due.After(from) || !to.After(from) {
		return due
	}
	s, err := c.compile()
	if err != nil {
		return due
	}
	credit, ok := s.working(from, to)
	if !ok {
		return due
	}
	return s.advance(due, credit)
}

type Interval struct{ From, To time.Time }

// Worked is the working time in [from,to), without the waits when this calendar
// pauses for them. Waits must not overlap.
func (c Calendar) Worked(from, to time.Time, waits []Interval) time.Duration {
	s, err := c.compile()
	if err != nil {
		return 0
	}
	total, _ := s.working(from, to)
	if c.PauseOnWaiting {
		for _, w := range waits {
			paused, _ := s.working(w.From, w.To)
			total -= paused
		}
	}
	return max(total, 0)
}

// working reports false when the total does not fit a duration.
func (s *schedule) working(from, to time.Time) (time.Duration, bool) {
	from, to = from.Round(0), to.Round(0)
	if !to.After(from) {
		return 0, true
	}
	// An uninterrupted UTC week covers every instant. Preserve the iterator's year bounds
	// and overflow signal even for timestamps outside the normal case range.
	if s.continuous && from.UTC().Year() >= 0 && to.UTC().Year() <= 9999 {
		elapsed := to.Sub(from)
		if !from.Add(elapsed).Equal(to) {
			return 0, false
		}
		return elapsed, true
	}
	var total time.Duration
	for a, b := range s.windows(from) {
		if !a.Before(to) {
			break
		}
		if b.After(to) {
			b = to
		}
		delta := b.Sub(a)
		if total+delta < total {
			return 0, false
		}
		total += delta
		if b.Equal(to) {
			break
		}
	}
	return total, true
}

func (s *schedule) advance(start time.Time, remaining time.Duration) time.Time {
	if remaining == 0 {
		return start
	}
	for a, b := range s.windows(start) {
		if remaining <= b.Sub(a) {
			return a.Add(remaining).In(start.Location())
		}
		remaining -= b.Sub(a)
	}
	return time.Time{}
}

// Walk constant-offset portions of each local date. Splitting at transitions
// counts repeated clock hours twice and skips nonexistent hours. Stop at the
// four-digit year limit for timestamps even for extremely sparse schedules.
func (s *schedule) windows(start time.Time) iter.Seq2[time.Time, time.Time] {
	return func(yield func(time.Time, time.Time) bool) {
		for cursor := start.In(s.zone); cursor.Year() >= 0 && cursor.Year() <= 9999; {
			y, m, d := cursor.Date()
			_, offset := cursor.Zone()
			midnight := time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Add(-time.Duration(offset) * time.Second)
			limit := midnight.Add(24 * time.Hour)
			if _, change := cursor.ZoneBounds(); change.After(cursor) && change.Before(limit) {
				limit = change
			}
			if len(s.holidays) == 0 || !s.holidays[cursor.Format(time.DateOnly)] {
				for _, w := range s.week[cursor.Weekday()] {
					a, b := midnight.Add(w.start), midnight.Add(w.end)
					if a.Before(cursor) {
						a = cursor
					}
					if b.After(limit) {
						b = limit
					}
					if a.Before(b) && !yield(a, b) {
						return
					}
				}
			}
			cursor = limit.In(s.zone)
		}
	}
}
