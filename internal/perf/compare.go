package perf

import (
	"sort"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/prices"
	"github.com/chinmay28/HHF/internal/strategy"
)

// Curve is something to compare the account with, on the account's own
// dates and starting at 1 where the account's index does.
type Curve struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Kind is "fund" (one fund, distributions reinvested), "mix" (a fixed
	// blend of funds, reset each January), or "model" (the strategy's paper
	// accounts, known at the closes the models have been run through).
	Kind   string         `json:"kind"`
	Points []prices.Level `json:"points"`
	// AsOf is the curve's last date. A model curve ends at the last close
	// the models were run through, which can be before the account's.
	AsOf day.Day `json:"asOf"`
	// Return is the curve's growth from the start to AsOf. Account is the
	// account's own time-weighted return over exactly that span, and Lead
	// the account's return less the curve's: positive when the account is
	// ahead.
	Return  float64 `json:"return"`
	Account float64 `json:"account"`
	Lead    float64 `json:"lead"`
	// Shadow is what the account would be worth at AsOf had every deposit
	// and withdrawal gone into this instead, on the same days. HasShadow is
	// false for model curves, which have no value on most flow dates.
	Shadow    float64 `json:"shadow"`
	HasShadow bool    `json:"hasShadow"`
}

// Mix is a fixed blend of funds to compare against.
type Mix struct {
	Key     string
	Label   string
	Weights map[string]float64 // fractions that sum to 1
}

// Options say what Compare should build.
type Options struct {
	// Funds are symbols to compare with one at a time.
	Funds []string
	// Mixes are fixed blends, reset to their weights as each year begins.
	Mixes []Mix
	// Decisions are the paper accounts' values in date order; from them
	// come CPIGuided, WeeklyRatio, their 50/50 blend and HHF2026 itself.
	Decisions []strategy.Decision
	// Fresh is the funding-date CPIGuided account's values (see
	// paper.Options), 100 at the open it starts from.
	Fresh []prices.Level
}

// DefaultOptions are the comparisons the guide asks for (pages 13 and 24):
// the three funds, the two fixed mixes in its table, and the models.
func DefaultOptions(decisions []strategy.Decision) Options {
	return Options{
		Funds: []string{"VTI", "QQQ", "GLD"},
		Mixes: []Mix{
			{Key: "mix-50-50", Label: "50% VTI / 50% QQQ", Weights: map[string]float64{"VTI": 0.5, "QQQ": 0.5}},
			{Key: "mix-38-38-24", Label: "38% VTI / 38% QQQ / 24% GLD", Weights: map[string]float64{"VTI": 0.38, "QQQ": 0.38, "GLD": 0.24}},
		},
		Decisions: decisions,
	}
}

// Compare builds each comparison that the data supports, models first. One
// that lacks a price at the account's start, or a decision on or before it,
// is left out rather than drawn from a later date, where it would not be a
// like-for-like comparison.
func Compare(points []Point, px prices.Book, opt Options) []Curve {
	out := []Curve{}
	if len(points) == 0 {
		return out
	}
	start := points[0].Date
	dates := make([]day.Day, len(points))
	for i, p := range points {
		dates[i] = p.Date
	}

	out = append(out, modelCurves(points, opt.Decisions, opt.Fresh)...)

	aligned := map[string][]float64{}
	fund := func(sym string) []float64 {
		if v, ok := aligned[sym]; ok {
			return v
		}
		v := alignFund(px, sym, start, dates)
		aligned[sym] = v
		return v
	}
	for _, sym := range opt.Funds {
		if v := fund(sym); v != nil {
			out = append(out, finish(Curve{Key: sym, Label: sym + " buy and hold", Kind: "fund"}, points, dates, v, true))
		}
	}
	for _, m := range opt.Mixes {
		syms := make([]string, 0, len(m.Weights))
		for s := range m.Weights {
			syms = append(syms, s)
		}
		sort.Strings(syms)
		series := make([][]float64, 0, len(syms))
		weights := make([]float64, 0, len(syms))
		ok := true
		for _, s := range syms {
			v := fund(s)
			if v == nil {
				ok = false
				break
			}
			series = append(series, v)
			weights = append(weights, m.Weights[s])
		}
		if ok {
			v := blend(dates, series, weights)
			out = append(out, finish(Curve{Key: m.Key, Label: m.Label, Kind: "mix"}, points, dates, v, true))
		}
	}
	return out
}

// alignFund returns a fund's total-return index on the given dates, as
// growth of 1 from the start, or nil if the fund has no price by then.
//
// The base is the fund's open on the start date when that is on file, since
// the account's first purchases are made at that open (guide, page 4);
// failing that, the close before it; failing that, the start date's close.
func alignFund(px prices.Book, sym string, start day.Day, dates []day.Day) []float64 {
	tr := px.TotalReturn(sym)
	at, ok := prices.LevelAt(tr, start)
	if !ok {
		return nil
	}
	base := at.Value
	if bar, has := px.At(sym, start); has && bar.Open > 0 && bar.Close > 0 {
		base = at.Value * bar.Open / (bar.Close + bar.Dividend)
	} else if before, has := prices.LevelAt(tr, start.Add(-1)); has {
		base = before.Value
	}
	out := make([]float64, len(dates))
	for i, d := range dates {
		l, _ := prices.LevelAt(tr, d)
		out[i] = l.Value / base
	}
	return out
}

// blend combines series in fixed weights, letting the weights drift within
// a calendar year and resetting them as each new year begins.
func blend(dates []day.Day, series [][]float64, weights []float64) []float64 {
	out := make([]float64, len(dates))
	if len(dates) == 0 {
		return out
	}
	hold := make([]float64, len(series))
	// The series start at 1, but need not be 1 on the first date itself (a
	// fund that opened at 1 has moved by the close).
	value := 0.0
	for j := range series {
		hold[j] = weights[j] * series[j][0]
		value += hold[j]
	}
	out[0] = value
	for i := 1; i < len(dates); i++ {
		// Crossing into a new year: go back to the fixed weights as of the
		// old year's last date, before the new year's first move.
		if dates[i].Year() != dates[i-1].Year() {
			for j := range series {
				hold[j] = weights[j] * value
			}
		}
		value = 0
		for j := range series {
			if series[j][i-1] > 0 {
				hold[j] *= series[j][i] / series[j][i-1]
			}
			value += hold[j]
		}
		out[i] = value
	}
	return out
}

// finish fills in a curve's points and its comparison with the account.
func finish(c Curve, points []Point, dates []day.Day, values []float64, shadow bool) Curve {
	c.Points = make([]prices.Level, len(dates))
	for i, d := range dates {
		c.Points[i] = prices.Level{Date: d, Value: values[i]}
	}
	if len(dates) == 0 {
		return c
	}
	last := len(dates) - 1
	c.AsOf = dates[last]
	c.Return = values[last] - 1
	c.Account = accountReturn(points, c.AsOf)
	c.Lead = c.Account - c.Return
	if shadow {
		// A deposit buys at the previous close (1 on the first day) and a
		// withdrawal sells at the day's close, the same convention as the
		// account's own index.
		units, prev := 0.0, 1.0
		for i, p := range points {
			if i >= len(values) {
				break
			}
			if p.Deposits > 0 && prev > 0 {
				units += p.Deposits / prev
			}
			if p.Withdrawals > 0 && values[i] > 0 {
				units -= p.Withdrawals / values[i]
			}
			prev = values[i]
		}
		c.Shadow = units * values[last]
		c.HasShadow = true
	}
	return c
}

// accountReturn is the account's time-weighted return from its start to the
// latest close on or before the date.
func accountReturn(points []Point, asOf day.Day) float64 {
	i := sort.Search(len(points), func(i int) bool { return points[i].Date > asOf })
	if i == 0 {
		return 0
	}
	return points[i-1].Index - 1
}

// modelCurves builds the strategy's paper curves from the paper accounts'
// values. Each is based on the last close before the account's start (the
// December 31 close, for a January 4 start), and has a point at each value
// on record from there through the account's last close.
//
// HHF2026 follows whichever model was in force over each interval: the
// selection made at a month-end governs from that close on. That makes it
// the hybrid before the cost of a switch and its one-session lag. The blend
// holds the two models equally and resets each January (guide, page 15).
//
// fresh, if given, is CPIGuided begun from cash at the account's own start
// and scaled to 100 at that open: the benchmark the manual's review rule
// measures the strategy against (section 13). It is drawn only if it
// starts on the account's first day.
func modelCurves(points []Point, decisions []strategy.Decision, fresh []prices.Level) []Curve {
	start, end := points[0].Date, points[len(points)-1].Date
	var out []Curve

	base := -1
	var inForce strategy.Model
	for i, d := range decisions {
		if d.Date >= start {
			break
		}
		base = i
		if d.Selected != "" {
			inForce = d.Selected
		}
	}
	if base >= 0 {
		var dates []day.Day
		var cpi, weekly, hhf []float64
		level, defined := 1.0, true
		for i := base; i < len(decisions) && decisions[i].Date <= end; i++ {
			d := decisions[i]
			if i > base {
				prev := decisions[i-1]
				switch inForce {
				case strategy.CPIGuided:
					level *= d.CPIGuided / prev.CPIGuided
				case strategy.WeeklyRatio:
					level *= d.WeeklyRatio / prev.WeeklyRatio
				default:
					defined = false // no selection on record yet
				}
			}
			if d.Selected != "" {
				inForce = d.Selected
			}
			dates = append(dates, d.Date)
			cpi = append(cpi, d.CPIGuided/decisions[base].CPIGuided)
			weekly = append(weekly, d.WeeklyRatio/decisions[base].WeeklyRatio)
			hhf = append(hhf, level)
		}
		if len(dates) >= 2 {
			if defined {
				out = append(out, finish(Curve{Key: "HHF2026", Label: "HHF2026 on paper", Kind: "model"}, points, dates, hhf, false))
			}
			out = append(out,
				finish(Curve{Key: "CPIGuided", Label: "CPIGuided", Kind: "model"}, points, dates, cpi, false),
				finish(Curve{Key: "WeeklyRatio", Label: "WeeklyRatio", Kind: "model"}, points, dates, weekly, false),
				finish(Curve{Key: "blend", Label: "50/50 strategy blend", Kind: "model"}, points, dates, blend(dates, [][]float64{cpi, weekly}, []float64{0.5, 0.5}), false),
			)
		}
	}

	if len(fresh) > 0 && fresh[0].Date == start {
		var dates []day.Day
		var values []float64
		for _, l := range fresh {
			if l.Date > end {
				break
			}
			dates = append(dates, l.Date)
			values = append(values, l.Value/100)
		}
		out = append(out, finish(Curve{Key: "CPIGuided-fresh", Label: "CPIGuided from your start", Kind: "model"}, points, dates, values, false))
	}
	return out
}
