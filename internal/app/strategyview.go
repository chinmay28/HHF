package app

import (
	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/market"
	"github.com/chinmay28/HHF/internal/paper"
	"github.com/chinmay28/HHF/internal/perf"
	"github.com/chinmay28/HHF/internal/store"
	"github.com/chinmay28/HHF/internal/strategy"
)

// Governance is the review the manual asks to be fixed before investing
// (section 13; guide, page 21): look again at whether switching earns its
// keep at the earlier of 36 months or five completed model changes, by
// comparing the account with CPIGuided alone begun on the same day.
type Governance struct {
	// Launch is the first transaction's date, or zero before there is one.
	Launch day.Day `json:"launch"`
	// Months counts the launch month as month one.
	Months   int `json:"months"`
	Switches int `json:"switches"`
	// ReviewBy is the month-end close of the 36th month.
	ReviewBy day.Day `json:"reviewBy"`
	Due      bool    `json:"due"`
	Reason   string  `json:"reason,omitempty"`

	// The comparison so far. HasBenchmark is false until the models have
	// been run from the launch date. Account and Benchmark are time-weighted
	// returns over the same span, ending BenchmarkAsOf, and Lead is the
	// account's less the benchmark's.
	HasBenchmark  bool    `json:"hasBenchmark"`
	BenchmarkAsOf day.Day `json:"benchmarkAsOf,omitempty"`
	Account       float64 `json:"account"`
	Benchmark     float64 `json:"benchmark"`
	Lead          float64 `json:"lead"`
	// Status, once the review is due, is the manual's: "retain" if the
	// account is ahead, "simplify" if it ties or trails, and "pending" if
	// the comparison cannot be made yet. It is a recommendation to weigh,
	// before taxes, and nothing here acts on it.
	Status string `json:"status,omitempty"`
}

const (
	reviewMonths   = 36
	reviewSwitches = 5
)

func buildGovernance(doc store.Doc, d *Derived, res paper.Result, asOf day.Day) Governance {
	g := Governance{Launch: launchDate(doc)}
	if g.Launch.IsZero() || g.Launch > asOf {
		g.Launch = 0
		return g
	}
	ly, lm, _ := g.Launch.Date()
	ay, am, _ := asOf.Date()
	g.Months = (ay-ly)*12 + int(am) - int(lm) + 1
	g.ReviewBy = market.MonthClose(day.Of(ly, lm+reviewMonths-1, 1))

	// A switch is complete once its open has passed.
	var fifth day.Day
	for _, me := range res.MonthEnds {
		if me.Action == paper.Switch && me.Date >= g.Launch && me.Effective <= asOf {
			g.Switches++
			if g.Switches == reviewSwitches {
				fifth = me.Date
			}
		}
	}
	switch {
	case g.Switches >= reviewSwitches:
		g.Due = true
		g.Reason = "The fifth model change was decided at the " + fifth.String() + " month-end."
	case asOf >= g.ReviewBy:
		g.Due = true
		g.Reason = "Thirty-six months have passed since the launch."
	}

	points := perf.Series(d.Book, d.Prices, asOf)
	for _, c := range perf.Compare(points, d.Market, perf.Options{Fresh: freshLevels(res)}) {
		if c.Key == "CPIGuided-fresh" {
			g.HasBenchmark = true
			g.BenchmarkAsOf, g.Account, g.Benchmark, g.Lead = c.AsOf, c.Account, c.Return, c.Lead
		}
	}
	if g.Due {
		switch {
		case !g.HasBenchmark:
			g.Status = "pending"
		case g.Lead > 0:
			g.Status = "retain"
		default:
			g.Status = "simplify"
		}
	}
	return g
}

// StrategyView is the strategy screen.
type StrategyView struct {
	AsOf   day.Day         `json:"asOf"`
	Active strategy.Active `json:"active"`
	// Models is the paper accounts' full record since the snapshot.
	Models paper.Result `json:"models"`
	// Events are the calendar from a week back to four months on.
	Events    []strategy.Event  `json:"events"`
	NextCycle strategy.Cycle    `json:"nextCycle"`
	NextMonth strategy.MonthEnd `json:"nextMonth"`
	// CPI is every level the models can read: the snapshot's and those
	// entered since.
	CPI        map[string]float64   `json:"cpi"`
	Governance Governance           `json:"governance"`
	GoldSteps  [5]strategy.GoldStep `json:"goldSteps"`
}

// BuildStrategy assembles the strategy screen as of a date.
func BuildStrategy(doc store.Doc, asOf day.Day) (StrategyView, error) {
	d, err := Derive(doc)
	if err != nil {
		return StrategyView{}, err
	}
	res := Models(doc, asOf)
	v := StrategyView{
		AsOf:       asOf,
		Active:     activeOf(res),
		Models:     res,
		Events:     strategy.Events(asOf.Add(-7), asOf.Add(120)),
		NextCycle:  strategy.NextCycle(asOf),
		NextMonth:  strategy.NextMonthEnd(asOf),
		CPI:        map[string]float64{},
		Governance: buildGovernance(doc, d, res, asOf),
		GoldSteps:  strategy.GoldSteps,
	}
	for k, level := range paper.Default().CPI {
		v.CPI[k] = level
	}
	for k, level := range doc.CPI {
		v.CPI[k] = level
	}
	if v.Events == nil {
		v.Events = []strategy.Event{}
	}
	return v, nil
}
