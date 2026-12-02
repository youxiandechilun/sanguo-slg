package clock

import (
	"time"
	_ "time/tzdata"
)

var shanghai = loadShanghai()

func loadShanghai() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		panic(err)
	}
	return loc
}

func Location() *time.Location { return shanghai }

func Now() time.Time { return time.Now().In(shanghai) }

func DayStart(at time.Time) time.Time {
	year, month, day := at.In(shanghai).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, shanghai)
}

func WeekStart(at time.Time) time.Time {
	day := DayStart(at)
	return day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
}
