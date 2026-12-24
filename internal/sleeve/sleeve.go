// Package sleeve decides which fund holds the investment portfolio's
// momentum sleeve: the quarter of the stock allocation that goes whole to
// one of five candidates (guide, page 8).
//
// The rule itself is in the strategy package, as arithmetic on returns.
// This package applies it to a price book on the guide's calendar: the
// candidates are ranked at each quarter's final close over the 127 session
// closes ending there, the winner is bought at the next session's open, and
// it is then frozen until the next quarter. The one exception is the
// sleeve's first winner, which the owner put on early, on December 24,
// 2026, from the December 23 closes (page 4); that ranking is recorded here
// as the guide prints it and is never recomputed.
//
// A Timeline is a pure function of the prices on file and a date, so the
// same record always gives the same answer. A quarter-end whose prices are
// incomplete keeps the winner before it and says what is missing, which is
// the guide's DATA_REQUIRED (page 11): nothing is ranked from part of a
// window, and the original cutoff is tried again whenever the book is read.
package sleeve

import (
	"fmt"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/market"
	"github.com/chinmay28/HHF/internal/prices"
	"github.com/chinmay28/HHF/internal/strategy"
)

// Decision is one ranking and what it did to the sleeve.
type Decision struct {
	// Close is the ranking's cutoff: the last close it read.
	Close day.Day `json:"close"`
	// Effective is the session the winner is traded on: at its open, or at
	// its close if AtClose, which only the launch is.
	Effective day.Day `json:"effective"`
	AtClose   bool    `json:"atClose,omitempty"`
	// Winner is the fund holding the sleeve from Effective, as traded, and
	// Previous the one before it, empty if there was none.
	Winner   string `json:"winner"`
	Previous string `json:"previous,omitempty"`
	// Changed is true if the sleeve moves to another fund.
	Changed bool `json:"changed"`
	// Ranking is the five candidates, best first. It is empty when the
	// ranking could not be made.
	Ranking []strategy.Ranked `json:"ranking"`
	// Missing says why not, when prices the ranking needs are not on file.
	// The previous winner then stays.
	Missing string `json:"missing,omitempty"`
	// Launch marks the December 24, 2026 activation.
	Launch bool `json:"launch,omitempty"`
}

// LaunchClose and LaunchDay are the sleeve's start: ranked on the closes
// of December 23, 2026 and put on the next day (page 4).
var (
	LaunchClose = day.Of(2026, 12, 23)
	LaunchDay   = day.Of(2026, 12, 24)
)

// Launch is the first ranking, as the guide records it (page 4): 126
// sessions from June 25 to December 23, 2026, with QUAL's and SOXX's
// November 5 splits allowed for.
func Launch() Decision {
	ranking, err := strategy.Rank(map[string]float64{
		"QUAL": 0.021045, "VTI": 0.003398, "QQQ": -0.052001, "XLK": -0.093829, "SOXX": -0.311688,
	})
	if err != nil {
		panic("sleeve: the launch ranking is unusable: " + err.Error())
	}
	return Decision{
		Close: LaunchClose, Effective: LaunchDay, AtClose: true,
		Winner: ranking[0].Trade, Changed: true, Ranking: ranking, Launch: true,
	}
}

// Timeline is every ranking made so far, oldest first.
type Timeline struct {
	Decisions []Decision `json:"decisions"`
}

// Build returns the rankings whose cutoff is on or before through: the
// launch, then one for each quarter-end close since.
func Build(px prices.Book, through day.Day) Timeline {
	t := Timeline{Decisions: []Decision{}}
	if through < LaunchClose {
		return t
	}
	t.Decisions = append(t.Decisions, Launch())
	for q := strategy.NextQuarterEnd(LaunchClose.Add(1)); q.Close <= through; q = strategy.NextQuarterEnd(q.Close.Add(1)) {
		prev := t.Decisions[len(t.Decisions)-1].Winner
		d := Decision{Close: q.Close, Effective: q.NextOpen, Winner: prev, Previous: prev, Ranking: []strategy.Ranked{}}
		if ranking, err := Rank(px, q.Close); err != nil {
			d.Missing = err.Error()
		} else {
			d.Ranking, d.Winner = ranking, ranking[0].Trade
			d.Changed = d.Winner != prev
		}
		t.Decisions = append(t.Decisions, d)
	}
	return t
}

// Winner is the latest ranking's winner: the fund the sleeve holds, or is
// to hold from that ranking's Effective session. It is empty before the
// launch.
func (t Timeline) Winner() string {
	if n := len(t.Decisions); n > 0 {
		return t.Decisions[n-1].Winner
	}
	return ""
}

// Latest returns the latest ranking, or nil before the launch.
func (t Timeline) Latest() *Decision {
	if n := len(t.Decisions); n > 0 {
		return &t.Decisions[n-1]
	}
	return nil
}

// Changes lists the sessions the sleeve moved to another fund on, for the
// paper portfolios that follow it.
func (t Timeline) Changes() []Change {
	var out []Change
	for _, d := range t.Decisions {
		if d.Changed {
			out = append(out, Change{Date: d.Effective, Winner: d.Winner, AtClose: d.AtClose})
		}
	}
	return out
}

// Change is the sleeve moving to a fund: at a session's open, or at its
// close if AtClose.
type Change struct {
	Date    day.Day
	Winner  string
	AtClose bool
}

// Window returns the 127 sessions a ranking at cutoff reads, oldest first.
func Window(cutoff day.Day) []day.Day {
	out := make([]day.Day, strategy.MomentumIntervals+1)
	d := market.OnOrBefore(cutoff)
	for i := len(out) - 1; i >= 0; i-- {
		out[i] = d
		d = market.OnOrBefore(d.Add(-1))
	}
	return out
}

// Rank ranks the five candidates at a cutoff from the closes and
// distributions on file. Every candidate needs a close on each of the 127
// sessions; a ranking is never made around a gap.
func Rank(px prices.Book, cutoff day.Day) ([]strategy.Ranked, error) {
	window := Window(cutoff)
	returns := map[string]float64{}
	for _, c := range strategy.Candidates {
		closes := make([]float64, len(window))
		cash := make([]float64, len(window))
		for i, d := range window {
			bar, ok := px.At(c.Signal, d)
			if !ok || !(bar.Close > 0) {
				return nil, fmt.Errorf("%s has no close on file for %s; the ranking reads every session from %s to %s", c.Signal, d, window[0], cutoff)
			}
			closes[i], cash[i] = bar.Close, bar.Dividend
		}
		r, err := strategy.MomentumReturn(closes, cash)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", c.Signal, err)
		}
		returns[c.Signal] = r
	}
	return strategy.Rank(returns)
}

// Wanted returns the first session whose prices should be fetched for the
// rankings in view on a date, or zero if every close they can use by then
// is on file: the window of the next quarter-end's ranking, and of the
// last one if that could not be made.
func Wanted(px prices.Book, asOf day.Day) day.Day {
	if asOf < LaunchClose {
		return 0
	}
	var first day.Day
	cutoffs := []day.Day{strategy.NextQuarterEnd(asOf).Close}
	if last := Build(px, asOf).Latest(); last != nil && last.Missing != "" {
		cutoffs = append(cutoffs, last.Close)
	}
	for _, cutoff := range cutoffs {
		window := Window(cutoff)
		for _, d := range window {
			if d > asOf {
				break
			}
			for _, c := range strategy.Candidates {
				if bar, ok := px.At(c.Signal, d); !ok || !(bar.Close > 0) {
					if first.IsZero() || window[0] < first {
						first = window[0]
					}
				}
			}
		}
	}
	return first
}
