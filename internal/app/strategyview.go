package app

import (
	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/market"
	"github.com/chinmay28/HHF/internal/paper"
	"github.com/chinmay28/HHF/internal/perf"
	"github.com/chinmay28/HHF/internal/store"
	"github.com/chinmay28/HHF/internal/strategy"
)

// Governance is the review the guide asks to be fixed before investing
// (page 21): look again at whether the strategy earns its keep at the
// earlier of 36 months or five completed model changes, by comparing the
// account with simpler portfolios begun on the same day.
type Governance struct {
	// Launch is the first transaction's date, or zero before there is one.
	Launch day.Day `json:"launch"`
	// Months counts the months of the review so far, the first whole one as
	// month one: see reviewStart.
	Months   int `json:"months"`
	Switches int `json:"switches"`
	// ReviewBy is the month-end close of the 36th month.
	ReviewBy day.Day `json:"reviewBy"`
	Due      bool    `json:"due"`
	Reason   string  `json:"reason,omitempty"`

	// Checks are the comparisons so far, the deciding one first. It is
	// empty until the models have been run from the launch date.
	Checks []Check `json:"checks"`
	// Status, once the review is due, is the guide's answer to the first
	// check: "retain" if the account is ahead of CPIGuided alone with equal
	// stock weights, "simplify" if it ties or trails, and "pending" if the
	// comparison cannot be made yet. It is a recommendation to weigh,
	// before taxes, and nothing here acts on it.
	Status string `json:"status,omitempty"`
}

// Check compares the account with one paper portfolio begun from cash on
// the same day. Account and Benchmark are time-weighted returns over the
// same span, ending AsOf, and Lead is the account's less the benchmark's.
type Check struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Tests says what trailing this portfolio would call into question.
	Tests     string  `json:"tests"`
	AsOf      day.Day `json:"asOf"`
	Account   float64 `json:"account"`
	Benchmark float64 `json:"benchmark"`
	Lead      float64 `json:"lead"`
}

const (
	reviewMonths   = 36
	reviewSwitches = 5
)

// reviewChecks are the portfolios the review compares the account with
// (page 21), the deciding one first.
var reviewChecks = []struct{ key, tests string }{
	{KeyCPIGuidedEqual, "The whole strategy. If the account ties or trails this, review a move to this simpler rule."},
	{KeyOriginal, "The 70/30 stock mix. If the account trails this, review whether to restore equal stock weights."},
	{KeyCPIGuided, "Switching between models, with the stock mix held the same."},
}

// reviewStart is the first day of the first month that counts toward the
// 36: the launch month when the account was funded by that month's first
// session, as in the guide's January 4, 2027 launch (review at the December
// 2029 month-end), and otherwise the month after. An account funded in the
// middle of December 2026 is therefore reviewed on the same date, after 36
// whole months, not a part-month early.
func reviewStart(launch day.Day) day.Day {
	y, m, _ := launch.Date()
	if market.OnOrAfter(launch) > market.MonthOpen(launch) {
		m++
	}
	return day.Of(y, m, 1)
}

func buildGovernance(doc store.Doc, d *Derived, res paper.Result, asOf day.Day) Governance {
	g := Governance{Launch: launchDate(doc), Checks: []Check{}}
	if g.Launch.IsZero() || g.Launch > asOf {
		g.Launch = 0
		return g
	}
	first := reviewStart(g.Launch)
	fy, fm, _ := first.Date()
	ay, am, _ := asOf.Date()
	g.Months = max((ay-fy)*12+int(am)-int(fm)+1, 0)
	g.ReviewBy = market.MonthClose(day.Of(fy, fm+reviewMonths-1, 1))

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
	curves := map[string]perf.Curve{}
	for _, c := range perf.Compare(points, d.Market, perf.Options{Models: fundedModels(doc, res)}) {
		curves[c.Key] = c
	}
	for _, rc := range reviewChecks {
		if c, ok := curves[rc.key]; ok {
			g.Checks = append(g.Checks, Check{
				Key: c.Key, Label: c.Label, Tests: rc.tests,
				AsOf: c.AsOf, Account: c.Account, Benchmark: c.Return, Lead: c.Lead,
			})
		}
	}
	if g.Due {
		switch {
		case len(g.Checks) == 0:
			g.Status = "pending"
		case g.Checks[0].Lead > 0:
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
