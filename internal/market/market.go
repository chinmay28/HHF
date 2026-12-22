// Package market knows which days the U.S. stock exchanges are open.
//
// The HHF2026 rules are written in sessions: "the last close of the trading
// week", "the first open of the month". This package turns a calendar date
// into those sessions from the NYSE holiday rules, with no data file to keep
// current. It covers the holidays as they have stood since Juneteenth was
// added in 2022; it does not know about one-off closures (a day of mourning,
// a storm), so an exchange notice still wins.
package market

import (
	"time"

	"github.com/chinmay28/HHF/internal/day"
)

// IsHoliday reports whether d is a weekday on which the exchanges are closed
// for a holiday.
func IsHoliday(d day.Day) bool {
	y, m, _ := d.Date()
	wd := d.Weekday()
	if wd == time.Saturday || wd == time.Sunday {
		return false
	}
	switch {
	case d == goodFriday(y):
		return true
	case m == time.January && nthWeekday(y, m, time.Monday, 3) == d: // Martin Luther King Jr. Day
		return true
	case m == time.February && nthWeekday(y, m, time.Monday, 3) == d: // Washington's Birthday
		return true
	case m == time.May && lastWeekday(y, m, time.Monday) == d: // Memorial Day
		return true
	case m == time.September && nthWeekday(y, m, time.Monday, 1) == d: // Labor Day
		return true
	case m == time.November && nthWeekday(y, m, time.Thursday, 4) == d: // Thanksgiving
		return true
	}
	// Fixed-date holidays. One that falls on a Sunday is kept on the Monday;
	// one that falls on a Saturday is kept on the Friday, except New Year's
	// Day, which is then not kept at all (the Friday is December 31, the
	// year's last session).
	fixed := []struct {
		m        time.Month
		d        int
		saturday bool
	}{
		{time.January, 1, false},
		{time.June, 19, true},
		{time.July, 4, true},
		{time.December, 25, true},
	}
	for _, h := range fixed {
		on := day.Of(y, h.m, h.d)
		switch on.Weekday() {
		case time.Sunday:
			on = on.Add(1)
		case time.Saturday:
			if !h.saturday {
				continue
			}
			on = on.Add(-1)
		}
		if on == d {
			return true
		}
	}
	return false
}

// IsSession reports whether the exchanges hold a regular session on d.
func IsSession(d day.Day) bool {
	wd := d.Weekday()
	return wd != time.Saturday && wd != time.Sunday && !IsHoliday(d)
}

// ClosesEarly reports whether d is a session scheduled to end at 1 pm
// Eastern: the day after Thanksgiving, Christmas Eve, and July 3.
func ClosesEarly(d day.Day) bool {
	if !IsSession(d) {
		return false
	}
	y, m, dom := d.Date()
	switch {
	case m == time.November && d == nthWeekday(y, m, time.Thursday, 4).Add(1):
		return true
	case m == time.December && dom == 24:
		return true
	case m == time.July && dom == 3:
		return true
	}
	return false
}

// OnOrBefore returns the latest session that is d or earlier.
func OnOrBefore(d day.Day) day.Day {
	for !IsSession(d) {
		d = d.Add(-1)
	}
	return d
}

// OnOrAfter returns the earliest session that is d or later.
func OnOrAfter(d day.Day) day.Day {
	for !IsSession(d) {
		d = d.Add(1)
	}
	return d
}

// Next returns the first session after d.
func Next(d day.Day) day.Day { return OnOrAfter(d.Add(1)) }

// Friday returns the Friday of d's Monday-to-Sunday week. The HHF2026 guide
// labels each trading week by this date, whether or not the Friday trades.
func Friday(d day.Day) day.Day {
	// Monday = 0 … Sunday = 6.
	fromMonday := (int(d.Weekday()) + 6) % 7
	return d.Add(4 - fromMonday)
}

// WeekClose returns the last session of d's week, or false for a week with
// no session at all (which has not happened, but the calendar allows it).
func WeekClose(d day.Day) (day.Day, bool) {
	fri := Friday(d)
	for i := 0; i < 5; i++ {
		if c := fri.Add(-i); IsSession(c) {
			return c, true
		}
	}
	return 0, false
}

// MonthClose returns the last session of d's month.
func MonthClose(d day.Day) day.Day { return OnOrBefore(d.MonthEnd()) }

// MonthOpen returns the first session of d's month.
func MonthOpen(d day.Day) day.Day {
	y, m, _ := d.Date()
	return OnOrAfter(day.Of(y, m, 1))
}

// Sessions returns every session from first through last, inclusive.
func Sessions(first, last day.Day) []day.Day {
	var out []day.Day
	for d := first; d <= last; d++ {
		if IsSession(d) {
			out = append(out, d)
		}
	}
	return out
}

func nthWeekday(y int, m time.Month, wd time.Weekday, n int) day.Day {
	first := day.Of(y, m, 1)
	offset := (int(wd) - int(first.Weekday()) + 7) % 7
	return first.Add(offset + 7*(n-1))
}

func lastWeekday(y int, m time.Month, wd time.Weekday) day.Day {
	last := day.Of(y, m+1, 0)
	offset := (int(last.Weekday()) - int(wd) + 7) % 7
	return last.Add(-offset)
}

// goodFriday is two days before Easter Sunday, by the anonymous Gregorian
// computus.
func goodFriday(y int) day.Day {
	a := y % 19
	b, c := y/100, y%100
	d, e := b/4, b%4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i, k := c/4, c%4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	month := (h + l - 7*m + 114) / 31
	dom := (h+l-7*m+114)%31 + 1
	return day.Of(y, time.Month(month), dom).Add(-2)
}
