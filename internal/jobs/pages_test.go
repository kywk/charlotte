package jobs

import (
	"testing"
	"time"
)

func TestPageLevel(t *testing.T) {
	at := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	for elapsed, expected := range map[int]int{0: 0, 4: 0, 5: 1, 10: 2, 14: 2, 15: 3, 21: 3} {
		level, next := pageLevel(at, at.Add(time.Minute*time.Duration(elapsed)), []int{0, 5, 10, 15})
		if level != expected || next.Sub(at) != time.Duration((level+1)*5)*time.Minute {
			t.Fatalf("elapsed=%d: got level=%d next=%v", elapsed, level, next)
		}
	}
	// Empty schedule defaults to level 0 with 5-minute follow-up.
	level, next := pageLevel(at, at.Add(time.Minute), nil)
	if level != 0 || next.Sub(at) != 5*time.Minute {
		t.Fatalf("empty schedule: got level=%d next=%v", level, next)
	}
	// Single-level schedule waits 5 minutes after the single threshold.
	level, next = pageLevel(at, at.Add(2*time.Minute), []int{0})
	if level != 0 || next.Sub(at) != 5*time.Minute {
		t.Fatalf("single schedule: got level=%d next=%v", level, next)
	}
}
