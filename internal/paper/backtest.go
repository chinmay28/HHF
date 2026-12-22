package paper

import (
	_ "embed"
	"encoding/json"
	"sync"
)

// Backtest is the guide's historical simulation: what $10,000 at the
// December 31, 2004 close became under the strategy, each model alone, and
// the alternatives the guide weighs it against. All of it is simulated,
// after modeled trading costs and before taxes.
//
// The guide publishes the portfolio as it is invested, with 70% of its
// stocks in QQQ, as a table of results (page 13). The month-by-month values
// here are the original study's, with the stock funds equal (page 24),
// which is what the tracker this record was taken from charted.
type Backtest struct {
	Note string `json:"note"`
	// Tables are the guide's results, the invested portfolio's first.
	Tables []BacktestTable `json:"tables"`
	// Months are the month-ends, "2005-01" onward. Each series has one
	// value per month.
	Months []string         `json:"months"`
	Series []BacktestSeries `json:"series"`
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

// BacktestSeries is one line of the original study.
type BacktestSeries struct {
	Key    string    `json:"key"`
	Label  string    `json:"label"`
	Values []float64 `json:"values"`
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
	return b
})
