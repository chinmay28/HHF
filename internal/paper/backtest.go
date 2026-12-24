package paper

import (
	_ "embed"
	"encoding/json"
	"math"
	"sync"
)

// Backtest is the guide's historical simulation: what $10,000 at the
// December 31, 2004 close became under the strategy, each model alone, and
// the alternatives the guide weighs it against. All of it is simulated,
// after modeled trading costs and before taxes.
//
// The whole of it is worked out in the reference funds, QQQ and GLD, which
// the guide marks with an asterisk; the funds traded, QQQM and GLDM, are
// too young for it. Minis is the one exception: the last six years again
// with the trading funds' own prices.
//
// The guide publishes the portfolio as it is invested, with the momentum
// sleeve, as a table of results (page 14) and as monthly returns (pages 35
// and 36); its line here is built from those returns. The 70/30 portfolio
// it replaced is kept the same way, from the previous guide's returns. The
// other month-by-month values are the original study's, with the stock
// funds equal (page 26), which is what the tracker this record was taken
// from charted.
type Backtest struct {
	Note string `json:"note"`
	// Tables are the guide's results, the invested portfolio's first.
	Tables []BacktestTable `json:"tables"`
	// Months are the month-ends, "2005-01" onward. Each series has one
	// value per month.
	Months []string         `json:"months"`
	Series []BacktestSeries `json:"series"`
	// Minis is the strategy from 2021 with QQQM and GLDM (page 37). It
	// covers the last months of Months, from First on.
	Minis *BacktestMinis `json:"minis,omitempty"`
	// Allocations is what the backtest's portfolio was to hold at each
	// year's final close (page 34).
	Allocations *BacktestAllocations `json:"allocations,omitempty"`
}

// BacktestAllocations is the backtest's target at a list of closes, oldest
// first, as the guide prints them: rounded to a tenth of a percent, so a
// row can sum a tenth off 100.
type BacktestAllocations struct {
	Note string       `json:"note"`
	Rows []TargetStep `json:"rows"`
}

// BacktestMinis is the simulation with the trading funds' own prices: one
// monthly return, in percent, for each month from First.
type BacktestMinis struct {
	Key     string    `json:"key"`
	Label   string    `json:"label"`
	Note    string    `json:"note"`
	First   string    `json:"first"`
	Returns []float64 `json:"returns"`
}

// BacktestTable is one of the guide's tables of results.
type BacktestTable struct {
	Key   string        `json:"key"` // "invested" or "original"
	Title string        `json:"title"`
	Note  string        `json:"note"`
	Rows  []BacktestRow `json:"rows"`
}

// BacktestRow is one portfolio's results over the whole simulation.
type BacktestRow struct {
	Label string `json:"label"`
	// CAGR, Volatility, Drawdown (negative) and Turnover are in percent a
	// year, the drawdown from daily closes and the turnover one-way.
	CAGR       float64 `json:"cagr"`
	Volatility float64 `json:"volatility"`
	Drawdown   float64 `json:"drawdown"`
	Turnover   float64 `json:"turnover"`
	// Final is what $10,000 became.
	Final float64 `json:"final"`
}

// BacktestSeries is one line: what $10,000 was worth at each month-end.
// Returns, where the guide publishes them, are the months' returns in
// percent as printed, and Values are then those compounded.
type BacktestSeries struct {
	Key     string    `json:"key"`
	Label   string    `json:"label"`
	Values  []float64 `json:"values"`
	Returns []float64 `json:"returns,omitempty"`
}

// Compound turns monthly returns in percent into what a starting sum was
// worth after each, to the cent.
func Compound(start float64, returns []float64) []float64 {
	out := make([]float64, len(returns))
	v := start
	for i, r := range returns {
		v *= 1 + r/100
		out[i] = math.Round(v*100) / 100
	}
	return out
}

//go:embed backtest.json
var backtestJSON []byte

// History returns the backtest. It is parsed once; treat it as read-only.
func History() Backtest { return history() }

var history = sync.OnceValue(func() Backtest {
	var b Backtest
	if err := json.Unmarshal(backtestJSON, &b); err != nil {
		panic("paper: the embedded backtest is unusable: " + err.Error())
	}
	for i := range b.Series {
		if s := &b.Series[i]; len(s.Values) == 0 && len(s.Returns) > 0 {
			s.Values = Compound(10000, s.Returns)
		}
	}
	return b
})
