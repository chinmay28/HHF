package app

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/paper"
	"github.com/chinmay28/HHF/internal/prices"
	"github.com/chinmay28/HHF/internal/store"
	"github.com/chinmay28/HHF/internal/strategy"
)

// Models runs the strategy's two paper accounts from the manual's snapshot
// through a date, using the five funds' prices and the CPI levels on file.
// The funding-date benchmark starts on the day of the first transaction.
func Models(doc store.Doc, asOf day.Day) paper.Result {
	seed := paper.Default()
	obs := paper.Observations(doc.Prices, seed.Date, asOf)
	return paper.Replay(seed, obs, doc.CPI, asOf, paper.Options{Fresh: launchDate(doc)})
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
// for the next open and its adopted target.
func activeOf(res paper.Result) strategy.Active {
	a := strategy.Active{Model: res.Next}
	for _, me := range res.MonthEnds {
		if me.Action == paper.Switch {
			a.Since = me.Date
		}
	}
	switch res.Next {
	case strategy.CPIGuided:
		a.Target = res.CPIGuidedTarget
		for _, me := range res.MonthEnds {
			if me.Adopted {
				a.TargetAsOf = me.Date
			}
		}
	case strategy.WeeklyRatio:
		a.Target = res.WeeklyRatioTarget
		for _, c := range res.Cycles {
			if c.Changed {
				a.TargetAsOf = c.Date
			}
		}
	}
	return a
}

// freshLevels is the funding-date benchmark as a series.
func freshLevels(res paper.Result) []prices.Level {
	var out []prices.Level
	for _, m := range res.Marks {
		if m.Fresh > 0 {
			out = append(out, prices.Level{Date: m.Date, Value: m.Fresh})
		}
	}
	return out
}

// summary strips a result of its histories, for screens that only show
// where things stand.
func summary(res paper.Result) paper.Result {
	res.Marks, res.Weeks, res.Cycles, res.Months = nil, nil, nil, nil
	if n := len(res.MonthEnds); n > 0 {
		res.MonthEnds = res.MonthEnds[n-1:]
	}
	return res
}

// weightsText writes a target the way an order ticket would be read out:
// "45% VTI, 45% QQQ, 5% GLD, 5% BOXX".
func weightsText(w strategy.Weights) string {
	var parts []string
	for _, f := range strategy.Funds {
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
