package clock

import (
	"testing"
	"time"
)

func TestBusinessBoundaries(t *testing.T) {
	for _, tt := range []struct {
		utc  time.Time
		day  int
		week int
	}{
		{time.Date(2026, 12, 6, 15, 59, 59, 0, time.UTC), 6, 30},
		{time.Date(2026, 12, 6, 16, 0, 0, 0, time.UTC), 7, 7},
	} {
		day, week := DayStart(tt.utc), WeekStart(tt.utc)
		if day.Day() != tt.day || week.Day() != tt.week || day.Hour() != 0 || week.Hour() != 0 || week.Weekday() != time.Monday || day.Location().String() != "Asia/Shanghai" {
			t.Fatalf("%v: day=%v week=%v", tt.utc, day, week)
		}
	}
}
