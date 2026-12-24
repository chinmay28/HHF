package strategy

import (
	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/market"
)

// CycleAnchor is the week WeeklyRatio's four-week schedule counts from: weeks
// labeled January 6, 2017 plus multiples of 28 days may trade (page 7).
var CycleAnchor = day.MustParse("2017-01-06")

// CycleDays is the length of WeeklyRatio's trading cycle.
const CycleDays = 28

// IsEligibleWeek reports whether the week containing d is one in which
// WeeklyRatio may trade. Weeks are labeled by their calendar Friday, whether
// or not that Friday is a session: a holiday moves the trade earlier in the
// week and never moves the schedule.
func IsEligibleWeek(d day.Day) bool {
	n := market.Friday(d).Sub(CycleAnchor)
	return n%CycleDays == 0
}

// Cycle is one WeeklyRatio trading opportunity.
type Cycle struct {
	// Label is the eligible week's calendar Friday.
	Label day.Day `json:"label"`
	// Signal is the last close of the week before: the target computed then
	// is the one traded.
	Signal day.Day `json:"signal"`
	// Close is the eligible week's last session, where the trade happens.
	Close day.Day `json:"close"`
	// Early is true if Close is a session scheduled to end at 1 pm Eastern.
	Early bool `json:"early,omitempty"`
}

// CycleFor returns the cycle whose eligible week is labeled by the first
// eligible Friday on or after d's own week's Friday.
func CycleFor(d day.Day) Cycle {
	label := market.Friday(d)
	if rem := label.Sub(CycleAnchor) % CycleDays; rem != 0 {
		if rem < 0 {
			rem += CycleDays
		}
		label = label.Add(CycleDays - rem)
	}
	c := Cycle{Label: label}
	c.Close, _ = market.WeekClose(label)
	c.Signal, _ = market.WeekClose(label.Add(-7))
	c.Early = market.ClosesEarly(c.Close)
	return c
}

// NextCycle returns the first cycle whose trading close is on or after d.
func NextCycle(d day.Day) Cycle {
	c := CycleFor(d)
	if c.Close < d {
		c = CycleFor(c.Label.Add(7))
	}
	return c
}

// Cycles returns every cycle whose trading close falls from first through
// last.
func Cycles(first, last day.Day) []Cycle {
	var out []Cycle
	for c := NextCycle(first); c.Close <= last; c = CycleFor(c.Label.Add(7)) {
		out = append(out, c)
	}
	return out
}

// MonthEnd is one month's decision point.
type MonthEnd struct {
	// Close is the month's final regular session, when both models are
	// marked and the choice between them is made.
	Close day.Day `json:"close"`
	// NextOpen is the session whose open trades that choice.
	NextOpen day.Day `json:"nextOpen"`
}

// MonthEndFor returns the decision point of the month containing d.
func MonthEndFor(d day.Day) MonthEnd {
	c := market.MonthClose(d)
	return MonthEnd{Close: c, NextOpen: market.Next(c)}
}

// NextMonthEnd returns the first month-end close on or after d.
func NextMonthEnd(d day.Day) MonthEnd {
	m := MonthEndFor(d)
	if m.Close < d {
		m = MonthEndFor(d.MonthEnd().Add(1))
	}
	return m
}

// IsQuarterEnd reports whether d is the final session of March, June,
// September or December: a close the momentum candidates are ranked at
// (page 8).
func IsQuarterEnd(d day.Day) bool {
	return d.Month()%3 == 0 && market.MonthClose(d) == d
}

// NextQuarterEnd returns the first quarter-end close on or after d, with
// the open its ranking takes effect at.
func NextQuarterEnd(d day.Day) MonthEnd {
	m := NextMonthEnd(d)
	for !IsQuarterEnd(m.Close) {
		m = NextMonthEnd(m.Close.Add(1))
	}
	return m
}

// Event is something the calendar asks the investor to do on a date.
type Event struct {
	Date day.Day `json:"date"`
	// Kind is "signal" (record the week's close; WeeklyRatio's target for the
	// coming eligible close is set), "cycle" (WeeklyRatio's eligible close),
	// "month-end" (mark both models and choose) or "open" (the month's first
	// session, which trades the choice).
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Early bool   `json:"early,omitempty"`
	// Rank is true on a quarter's final close, where the momentum
	// candidates are ranked as well, and on the open that ranking is
	// traded at.
	Rank bool `json:"rank,omitempty"`
}

// Events lists the strategy's dates from first through last, in order. A
// date with two roles appears twice, the eligible close before the
// month-end, which is the order the guide processes them in (page 5).
func Events(first, last day.Day) []Event {
	var out []Event
	// A cycle's signal can fall before first while its close does not.
	for _, c := range Cycles(first.Add(-7), last.Add(7)) {
		if c.Signal >= first && c.Signal <= last {
			out = append(out, Event{Date: c.Signal, Kind: "signal", Label: "WeeklyRatio signal close", Early: market.ClosesEarly(c.Signal)})
		}
		if c.Close >= first && c.Close <= last {
			out = append(out, Event{Date: c.Close, Kind: "cycle", Label: "WeeklyRatio eligible close", Early: c.Early})
		}
	}
	for m := NextMonthEnd(first.Add(-7)); m.Close <= last.Add(7); m = NextMonthEnd(m.Close.Add(1)) {
		if m.Close >= first && m.Close <= last {
			e := Event{Date: m.Close, Kind: "month-end", Label: "Month-end decision", Early: market.ClosesEarly(m.Close)}
			if IsQuarterEnd(m.Close) {
				e.Label, e.Rank = "Quarter-end decision and momentum ranking", true
			}
			out = append(out, e)
		}
		if m.NextOpen >= first && m.NextOpen <= last {
			e := Event{Date: m.NextOpen, Kind: "open", Label: "Month's first open"}
			if IsQuarterEnd(m.Close) {
				e.Label, e.Rank = "Quarter's first open", true
			}
			out = append(out, e)
		}
	}
	rank := map[string]int{"open": 0, "signal": 1, "cycle": 2, "month-end": 3}
	// Insertion sort: the list is short and mostly ordered.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			a, b := out[j-1], out[j]
			if a.Date < b.Date || (a.Date == b.Date && rank[a.Kind] <= rank[b.Kind]) {
				break
			}
			out[j-1], out[j] = b, a
		}
	}
	return out
}
