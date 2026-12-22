package market

import (
	"time"
	_ "time/tzdata" // the exchange's zone, wherever this runs (a phone has no zone files to read)

	"github.com/chinmay28/HHF/internal/day"
)

// closeMargin is how long after the bell a close is treated as final: the
// closing auction prints a few minutes late, and price sources lag it.
const closeMargin = 20 * time.Minute

var newYork = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic("market: no time zone data for New York: " + err.Error())
	}
	return loc
}()

// CloseTime is the moment d's session ends: 4 pm in New York, or 1 pm on a
// day that closes early. It reports false if d is not a session.
func CloseTime(d day.Day) (time.Time, bool) {
	if !IsSession(d) {
		return time.Time{}, false
	}
	hour := 16
	if ClosesEarly(d) {
		hour = 13
	}
	y, m, dom := d.Date()
	return time.Date(y, m, dom, hour, 0, 0, 0, newYork), true
}

// Settled returns the latest session whose close is final at now: one that
// ended at least closeMargin ago. During a session, and for a few minutes
// after it, that is the session before. A price recorded for a later day
// than this is a price in passing, not a close.
func Settled(now time.Time) day.Day {
	d := OnOrBefore(day.FromTime(now.In(newYork)))
	if end, ok := CloseTime(d); ok && now.Before(end.Add(closeMargin)) {
		d = OnOrBefore(d.Add(-1))
	}
	return d
}
