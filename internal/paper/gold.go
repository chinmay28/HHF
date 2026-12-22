package paper

import (
	"fmt"
	"math"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/prices"
)

// The guide publishes what $10,000 of gold became over the backtest (its
// GLDM* row, which is GLD: the reference fund) but not
// the months between. GLD pays no distributions, so its month-end closes
// are the whole story, and they can be read from any price history.

// GoldKey and GoldLabel name the line Gold builds.
const (
	GoldKey   = "gld"
	GoldLabel = "GLDM* buy and hold"
	// GoldSymbol is the reference fund the line is drawn from, and GoldFrom the first day of history Gold
	// needs: far enough before the backtest's base, the last close of
	// 2004, to be sure of catching it.
	GoldSymbol = "GLD"
)

// GoldFrom is the first day of GLD history worth asking a source for.
var GoldFrom = day.Of(2004, 12, 20)

// goldTolerance is how far the line's last value may sit from the guide's
// published figure before the history is judged to be something else: an
// unadjusted split, another fund, a currency.
const goldTolerance = 0.03

// Gold draws GLD bought at the base close and held: $10,000 at the last
// close of the month before b's first, valued at the last close of each of
// b's months. It fails, rather than draw a line that only resembles the
// guide's, if any month has no close or if the last value is not within a
// few percent of the figure the guide publishes.
func Gold(b Backtest, bars []prices.Bar) (BacktestSeries, error) {
	out := BacktestSeries{Key: GoldKey, Label: GoldLabel}
	if len(b.Months) == 0 {
		return out, fmt.Errorf("the backtest has no months")
	}
	last := map[string]float64{} // "2005-01" → the month's last close
	for _, bar := range bars {
		if bar.Close > 0 {
			last[bar.Date.String()[:7]] = bar.Close // bars are in date order
		}
	}
	first, err := day.Parse(b.Months[0] + "-01")
	if err != nil {
		return out, fmt.Errorf("the backtest's first month %q is not a month", b.Months[0])
	}
	baseMonth := first.Add(-1).String()[:7]
	base, ok := last[baseMonth]
	if !ok {
		return out, fmt.Errorf("the GLD history has no close in %s, where the backtest begins", baseMonth)
	}
	for _, m := range b.Months {
		c, ok := last[m]
		if !ok {
			return out, fmt.Errorf("the GLD history has no close in %s", m)
		}
		out.Values = append(out.Values, math.Round(10000*c/base*100)/100)
	}
	if want, ok := b.published(GoldLabel); ok {
		got := out.Values[len(out.Values)-1]
		if math.Abs(got/want-1) > goldTolerance {
			return BacktestSeries{Key: GoldKey, Label: GoldLabel}, fmt.Errorf("the GLD history ends at $%.0f where the guide has $%.0f", got, want)
		}
	}
	return out, nil
}

// published finds what $10,000 became for a row of the guide's tables.
func (b Backtest) published(label string) (float64, bool) {
	for _, t := range b.Tables {
		for _, r := range t.Rows {
			if r.Label == label && r.Final > 0 {
				return r.Final, true
			}
		}
	}
	return 0, false
}

// With returns a copy of b with one more line.
func (b Backtest) With(s BacktestSeries) Backtest {
	b.Series = append(append([]BacktestSeries{}, b.Series...), s)
	return b
}
