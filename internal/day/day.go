// Package day is a calendar date with no time of day and no zone.
//
// Trades, prices and tax holding periods are all counted in whole days, and a
// time.Time invites a zone bug into every one of them. A Day is the number of
// days since 1970-01-01, so days subtract, compare and sort as integers.
//
// The zero Day means "no date": it marshals to an empty string, and nothing
// this program records happened in 1970.
package day

import (
	"fmt"
	"time"
)

// Day is a civil date: days since 1970-01-01.
type Day int32

const layout = "2006-01-02"

// Of returns the Day for a year, month and day of month. Out-of-range values
// normalize as time.Date does (month 13 is January of the next year).
func Of(year int, month time.Month, dom int) Day {
	t := time.Date(year, month, dom, 0, 0, 0, 0, time.UTC)
	return Day(t.Unix() / 86400)
}

// Parse reads a date written as YYYY-MM-DD.
func Parse(s string) (Day, error) {
	t, err := time.Parse(layout, s)
	if err != nil {
		return 0, fmt.Errorf("day: %q is not a YYYY-MM-DD date", s)
	}
	return Day(t.Unix() / 86400), nil
}

// ParseAny reads a date as a person or a spreadsheet writes one: YYYY-MM-DD,
// M/D/YYYY, M/D/YY, YYYY/MM/DD or "Jan 2, 2006".
func ParseAny(s string) (Day, error) {
	if d, err := Parse(s); err == nil {
		return d, nil
	}
	for _, l := range []string{"1/2/2006", "1/2/06", "2006/01/02", "Jan 2, 2006"} {
		if t, err := time.Parse(l, s); err == nil {
			return Day(t.Unix() / 86400), nil
		}
	}
	return 0, fmt.Errorf("day: %q is not a date such as 2027-01-04 or 1/4/2027", s)
}

// MustParse is Parse for dates written in the source. It panics on a bad one.
func MustParse(s string) Day {
	d, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return d
}

// FromTime returns the date t falls on in t's own location.
func FromTime(t time.Time) Day {
	y, m, d := t.Date()
	return Of(y, m, d)
}

// Time returns midnight UTC at the start of d.
func (d Day) Time() time.Time { return time.Unix(int64(d)*86400, 0).UTC() }

// IsZero reports whether d is the "no date" value.
func (d Day) IsZero() bool { return d == 0 }

// String writes d as YYYY-MM-DD, or "" for the zero Day.
func (d Day) String() string {
	if d == 0 {
		return ""
	}
	return d.Time().Format(layout)
}

// Date returns d's year, month and day of month.
func (d Day) Date() (int, time.Month, int) { return d.Time().Date() }

// Year returns d's calendar year.
func (d Day) Year() int { return d.Time().Year() }

// Month returns d's calendar month.
func (d Day) Month() time.Month { return d.Time().Month() }

// Weekday returns d's day of the week.
func (d Day) Weekday() time.Weekday { return d.Time().Weekday() }

// Add returns the date n days after d (before it, for a negative n).
func (d Day) Add(n int) Day { return d + Day(n) }

// Sub returns the number of days from o to d.
func (d Day) Sub(o Day) int { return int(d - o) }

// AddYears returns the same month and day n years on. February 29 lands on
// February 28 in a year that has none, which is the anniversary the tax
// holding-period rule wants.
func (d Day) AddYears(n int) Day {
	y, m, dom := d.Date()
	if m == time.February && dom == 29 && !isLeap(y+n) {
		dom = 28
	}
	return Of(y+n, m, dom)
}

// MonthEnd returns the last calendar day of d's month.
func (d Day) MonthEnd() Day {
	y, m, _ := d.Date()
	return Of(y, m+1, 0)
}

func isLeap(y int) bool { return y%4 == 0 && (y%100 != 0 || y%400 == 0) }

// MarshalText writes d as YYYY-MM-DD, so a Day is a JSON string and can key
// a JSON object.
func (d Day) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// UnmarshalText reads YYYY-MM-DD; an empty string is the zero Day.
func (d *Day) UnmarshalText(b []byte) error {
	if len(b) == 0 {
		*d = 0
		return nil
	}
	v, err := Parse(string(b))
	if err != nil {
		return err
	}
	*d = v
	return nil
}
