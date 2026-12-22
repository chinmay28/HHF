package market

import (
	"testing"

	"github.com/chinmay28/HHF/internal/day"
)

func d(s string) day.Day { return day.MustParse(s) }

func TestHolidays(t *testing.T) {
	closed := []string{
		"2026-01-01", "2026-01-19", "2026-02-16", "2026-04-03", "2026-05-25",
		"2026-06-19", "2026-07-03", // July 4, 2026 is a Saturday
		"2026-09-07", "2026-11-26", "2026-12-25",
		"2027-01-01", "2027-01-18", "2027-02-15", "2027-03-26", "2027-05-31",
		"2027-06-18", // Juneteenth 2027 is a Saturday
		"2027-07-05", // July 4, 2027 is a Sunday
		"2027-09-06", "2027-11-25",
		"2027-12-24",               // Christmas 2027 is a Saturday
		"2025-04-18", "2024-03-29", // Good Fridays
	}
	for _, s := range closed {
		if !IsHoliday(d(s)) {
			t.Errorf("%s should be a holiday", s)
		}
		if IsSession(d(s)) {
			t.Errorf("%s should not be a session", s)
		}
	}
	open := []string{
		"2026-12-24", "2026-12-31", "2027-01-04", "2027-11-26",
		"2027-12-31", // New Year's Day 2028 is a Saturday: no Friday closure
		"2027-12-23", "2027-07-02", "2027-06-21",
	}
	for _, s := range open {
		if !IsSession(d(s)) {
			t.Errorf("%s should be a session", s)
		}
	}
	for _, s := range []string{"2027-01-02", "2027-01-03"} {
		if IsSession(d(s)) || IsHoliday(d(s)) {
			t.Errorf("%s is a weekend: not a session, not a holiday", s)
		}
	}
}

func TestEarlyCloses(t *testing.T) {
	for _, s := range []string{"2026-12-24", "2027-11-26", "2026-11-27"} {
		if !ClosesEarly(d(s)) {
			t.Errorf("%s should close early", s)
		}
	}
	for _, s := range []string{"2027-12-24", "2027-12-23", "2026-07-03", "2027-01-04"} {
		if ClosesEarly(d(s)) {
			t.Errorf("%s should not be an early close", s)
		}
	}
}

func TestWeekAndMonth(t *testing.T) {
	if got := Friday(d("2027-12-20")); got != d("2027-12-24") {
		t.Errorf("Friday of Mon Dec 20 = %v", got)
	}
	if got := Friday(d("2027-12-26")); got != d("2027-12-24") {
		t.Errorf("Friday of Sun Dec 26 = %v (weeks run Monday to Sunday)", got)
	}
	// Christmas week 2027: the Friday is a holiday, so the week closes Thursday.
	if got, ok := WeekClose(d("2027-12-21")); !ok || got != d("2027-12-23") {
		t.Errorf("WeekClose = %v %v", got, ok)
	}
	if got, ok := WeekClose(d("2026-12-21")); !ok || got != d("2026-12-24") {
		t.Errorf("WeekClose 2026 Christmas week = %v %v", got, ok)
	}
	if got := Next(d("2026-12-31")); got != d("2027-01-04") {
		t.Errorf("Next after Dec 31, 2026 = %v", got)
	}
	if got := OnOrBefore(d("2027-01-03")); got != d("2026-12-31") {
		t.Errorf("OnOrBefore = %v", got)
	}
}

// The month-end and next-open columns of the guide's 2027 calendar (page 8).
func TestGuideCalendarMonthEnds(t *testing.T) {
	rows := []struct{ monthEnd, nextOpen string }{
		{"2027-01-29", "2027-02-01"},
		{"2027-02-26", "2027-03-01"},
		{"2027-03-31", "2027-04-01"},
		{"2027-04-30", "2027-05-03"},
		{"2027-05-28", "2027-06-01"},
		{"2027-06-30", "2027-07-01"},
		{"2027-07-30", "2027-08-02"},
		{"2027-08-31", "2027-09-01"},
		{"2027-09-30", "2027-10-01"},
		{"2027-10-29", "2027-11-01"},
		{"2027-11-30", "2027-12-01"},
		{"2027-12-31", "2028-01-03"},
	}
	for _, r := range rows {
		me := d(r.monthEnd)
		if got := MonthClose(me.Add(-10)); got != me {
			t.Errorf("MonthClose in %s = %v, want %v", r.monthEnd[:7], got, me)
		}
		if got := Next(me); got != d(r.nextOpen) {
			t.Errorf("Next(%v) = %v, want %s", me, got, r.nextOpen)
		}
		if got := MonthOpen(d(r.nextOpen)); got != d(r.nextOpen) {
			t.Errorf("MonthOpen(%s) = %v", r.nextOpen, got)
		}
	}
}

func TestSessions(t *testing.T) {
	got := Sessions(d("2026-12-21"), d("2027-01-04"))
	// Dec 21-24, Dec 28-31, Jan 4: Christmas and New Year's Day are closed.
	if len(got) != 9 {
		t.Fatalf("sessions = %v", got)
	}
	if got[0] != d("2026-12-21") || got[len(got)-1] != d("2027-01-04") {
		t.Fatalf("sessions = %v", got)
	}
}
