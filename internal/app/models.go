package app

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/market"
	"github.com/chinmay28/HHF/internal/paper"
	"github.com/chinmay28/HHF/internal/perf"
	"github.com/chinmay28/HHF/internal/prices"
	"github.com/chinmay28/HHF/internal/sleeve"
	"github.com/chinmay28/HHF/internal/store"
	"github.com/chinmay28/HHF/internal/strategy"
)

// Models runs the strategy's paper accounts from the manual's snapshot
// through a date, using the five funds' prices and the CPI levels on file.
// The funded portfolios start on the day of the first transaction, and
// those that hold the momentum sleeve follow the rankings made from the
// prices on file: see Sleeve.
func Models(doc store.Doc, asOf day.Day) paper.Result {
	seed := paper.Default()
	obs := paper.Observations(doc.Prices, seed.Date, asOf)
	return paper.Replay(seed, obs, doc.CPI, asOf, paper.Options{
		Funded: launchDate(doc),
		Sleeve: Sleeve(doc, asOf).Changes(),
	})
}

// Sleeve is the momentum sleeve's rankings as of a date: the December 24,
// 2026 launch and every quarter-end since.
func Sleeve(doc store.Doc, asOf day.Day) sleeve.Timeline {
	return sleeve.Build(doc.Prices, asOf)
}

// launchDate is the date of the earliest transaction, or zero if there is
// none.
func launchDate(doc store.Doc) day.Day {
	var first day.Day
	for _, t := range doc.Txns {
		if first.IsZero() || t.Date < first {
			first = t.Date
		}
	}
	return first
}

// activeOf is the allocation the models say to follow: the model selected
// for the next open and its adopted target, with the stock allocation
// divided as the investment portfolio holds it: 70% QQQM, 5% VTI and 25%
// in the momentum winner.
func activeOf(res paper.Result) strategy.Active {
	a := strategy.Active{Model: res.Next, Winner: res.Winner}
	for _, me := range res.MonthEnds {
		if me.Action == paper.Switch {
			a.Since = me.Date
		}
	}
	switch res.Next {
	case strategy.CPIGuided:
		a.ModelTarget = res.CPIGuidedTarget
		for _, me := range res.MonthEnds {
			if me.Adopted {
				a.TargetAsOf = me.Date
			}
		}
	case strategy.WeeklyRatio:
		a.ModelTarget = res.WeeklyRatioTarget
		for _, c := range res.Cycles {
			if c.Changed {
				a.TargetAsOf = c.Date
			}
		}
	}
	a.Target = strategy.Invest(a.ModelTarget, a.Winner)
	return a
}

// Keys of the paper portfolios in a comparison.
const (
	KeyHHF2026         = "HHF2026"
	KeyLegacy          = "Legacy"
	KeyOriginal        = "Original"
	KeyCPIGuided       = "CPIGuided"
	KeyWeeklyRatio     = "WeeklyRatio"
	KeyCPIGuidedLegacy = "CPIGuided-70-30"
	KeyCPIGuidedEqual  = "CPIGuided-equal"
)

// fundedModels are the funded paper portfolios as things to compare the
// account with (guide, page 22). A portfolio that holds the momentum sleeve
// ends where a price it needed ran out. There are none unless they
// began at the account's own first session: begun later, because that
// session's prices are not on file or it is before the snapshot, they would
// not be a like-for-like comparison.
func fundedModels(doc store.Doc, res paper.Result) []perf.Model {
	launch := launchDate(doc)
	if launch.IsZero() || res.Funded.IsZero() || res.Funded != market.OnOrAfter(launch) {
		return nil
	}
	models := []perf.Model{
		{Key: KeyHHF2026, Label: "HHF2026 Momentum 25 on paper"},
		{Key: KeyLegacy, Label: "Legacy HHF2026, 70/30 stocks"},
		{Key: KeyOriginal, Label: "Original HHF2026, 50/50 stocks"},
		{Key: KeyCPIGuided, Label: "CPIGuided + momentum"},
		{Key: KeyWeeklyRatio, Label: "WeeklyRatio + momentum"},
		{Key: KeyCPIGuidedLegacy, Label: "CPIGuided alone, 70/30 stocks"},
		{Key: KeyCPIGuidedEqual, Label: "CPIGuided alone, 50/50 stocks"},
	}
	stopped := make([]bool, len(models))
	for _, m := range res.Marks {
		f := m.Funded
		if f == nil {
			continue
		}
		for i, v := range []float64{f.HHF2026, f.Legacy, f.Original, f.CPIGuided, f.WeeklyRatio, f.CPIGuidedLegacy, f.CPIGuidedEqual} {
			if stopped[i] || !(v > 0) {
				stopped[i] = true
				continue
			}
			models[i].Base = paper.FundedBase
			models[i].Values = append(models[i].Values, prices.Level{Date: m.Date, Value: v})
		}
	}
	return models
}

// summary strips a result of its histories, for screens that only show
// where things stand.
func summary(res paper.Result) paper.Result {
	res.Marks, res.Weeks, res.Cycles, res.Months, res.Targets = nil, nil, nil, nil, nil
	if n := len(res.MonthEnds); n > 0 {
		res.MonthEnds = res.MonthEnds[n-1:]
	}
	return res
}

// weightsText writes a ticket the way it would be read out:
// "4.5% VTI, 63% QQQM, 22.5% QUAL, 5% GLDM, 5% BOXX".
func weightsText(w strategy.Ticket) string {
	var parts []string
	for _, f := range strategy.TradingFunds {
		if v := w.Of(f); v > 0 {
			parts = append(parts, strconv.FormatFloat(roundTo(v, 2), 'f', -1, 64)+"% "+f)
		}
	}
	return strings.Join(parts, ", ")
}

func roundTo(v float64, places int) float64 {
	s := strconv.FormatFloat(v, 'f', places, 64)
	out, _ := strconv.ParseFloat(s, 64)
	return out
}

// ImportObservations reads an observation log in the tracker's format and
// files its closes, distributions, opening prices and CPI levels. It
// returns how many price entries were added or changed.
func ImportObservations(doc *store.Doc, r io.Reader) (int, error) {
	rows, err := paper.ParseCSV(r)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, fmt.Errorf("the file has no rows")
	}
	n := 0
	for _, row := range rows {
		for i, f := range paper.Funds {
			bar := prices.Bar{Date: row.Date, Close: row.Close[i], Dividend: row.Div[i]}
			if i < 3 {
				bar.Open = row.Open[i]
			}
			if !(bar.Close > 0) {
				return 0, fmt.Errorf("%s: the close for %s must be above zero", row.Date, f)
			}
			n += doc.Prices.Upsert(f, bar)
		}
	}
	_, cpi := paper.Split(rows)
	for month, level := range cpi {
		doc.CPI[month] = level
	}
	return n, nil
}

// WriteObservations writes the sessions on file since the snapshot, through
// a date, as an observation log the guide's tracker will import. Sessions
// missing any of the five closes are left out.
func WriteObservations(w io.Writer, doc store.Doc, through day.Day) error {
	seed := paper.Default()
	cpi := map[string]float64{}
	for k, v := range seed.CPI {
		cpi[k] = v
	}
	for k, v := range doc.CPI {
		cpi[k] = v
	}
	return paper.WriteCSV(w, paper.Rows(paper.Observations(doc.Prices, seed.Date, through), cpi))
}
