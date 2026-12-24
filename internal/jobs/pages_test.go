package jobs

import (
	"testing"
	"time"
)

func TestPageLevelC55(t *testing.T) {
	at := time.Now()
	for elapsed, expected := range map[int]int{0: 0, 4: 0, 5: 1, 10: 2, 14: 2, 15: 3, 21: 3} {
		level, next := pageLevel(at, at.Add(time.Minute*time.Duration(elapsed)), []int{0, 5, 10, 15})
		if level != expected || next.Sub(at) != time.Duration((level+1)*5)*time.Minute {
			t.Fatal(level, next)
		}
	}
}
