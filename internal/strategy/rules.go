// Package strategy is the HHF2026 rulebook as code: the two allocation
// models, the monthly choice between them, the trading calendar, and the
// arithmetic of a rebalance.
//
// Every function here is a pure calculation on inputs the caller supplies,
// following the 2027 investor guide (docs/HHF2026-QQQ70-VTI30-Investor-Guide.pdf);
// the page each rule comes from is cited where it is implemented. The package
// does not simulate the paper accounts; the paper package does.
//
// A model's target divides its stock allocation equally between VTI and
// QQQ, and that is what its paper account holds. The investment portfolio
// holds the same stock total as 70% QQQ and 30% VTI: see Invest.
package strategy

import (
	"math"
)

// Model is one of the two strategies HHF2026 chooses between each month.
type Model string

const (
	CPIGuided   Model = "CPIGuided"
	WeeklyRatio Model = "WeeklyRatio"
)

// Valid reports whether m names a model.
func (m Model) Valid() bool { return m == CPIGuided || m == WeeklyRatio }

// Funds are the five funds the strategy holds, in the guide's order.
var Funds = []string{"VTI", "QQQ", "GLD", "TLT", "BOXX"}

// Weights is a target allocation in percent of the portfolio.
type Weights struct {
	VTI  float64 `json:"VTI"`
	QQQ  float64 `json:"QQQ"`
	GLD  float64 `json:"GLD"`
	TLT  float64 `json:"TLT"`
	BOXX float64 `json:"BOXX"`
}

// Sum returns the total of the five weights, 100 for a complete target.
func (w Weights) Sum() float64 { return w.VTI + w.QQQ + w.GLD + w.TLT + w.BOXX }

// IsZero reports whether no weight is set.
func (w Weights) IsZero() bool { return w == Weights{} }

// Of returns the weight of a fund, zero for a symbol that is not one.
func (w Weights) Of(symbol string) float64 {
	switch symbol {
	case "VTI":
		return w.VTI
	case "QQQ":
		return w.QQQ
	case "GLD":
		return w.GLD
	case "TLT":
		return w.TLT
	case "BOXX":
		return w.BOXX
	}
	return 0
}

// Stocks returns the combined stock weight.
func (w Weights) Stocks() float64 { return w.VTI + w.QQQ }

// Check applies the audit checks every target must pass (page 23): no
// weight is negative, the weights sum to 100, and TLT and BOXX are not both
// held. It returns what is wrong, or "" for a sound target.
func (w Weights) Check() string {
	for _, v := range []float64{w.VTI, w.QQQ, w.GLD, w.TLT, w.BOXX} {
		if v < 0 || v != v {
			return "a weight is negative"
		}
	}
	switch {
	case math.Abs(w.Sum()-100) > 1e-6:
		return "the weights do not sum to 100%"
	case w.TLT > 0 && w.BOXX > 0:
		return "TLT and BOXX are both held"
	}
	return ""
}

// CheckModel is Check for a model's own target, the one its paper account
// holds: the two stock funds must also have equal weights (page 23).
func (w Weights) CheckModel() string {
	if msg := w.Check(); msg != "" {
		return msg
	}
	if math.Abs(w.VTI-w.QQQ) > 1e-6 {
		return "the VTI and QQQ weights differ"
	}
	return ""
}

// CheckInvest is Check for a target of the investment portfolio: QQQ must
// be 70% of the stock allocation and VTI 30% (page 23).
func (w Weights) CheckInvest() string {
	if msg := w.Check(); msg != "" {
		return msg
	}
	if math.Abs(w.QQQ-QQQShare*w.Stocks()) > 1e-6 {
		return "the stock allocation is not 70% QQQ and 30% VTI"
	}
	return ""
}

// QQQShare is the part of the stock allocation the investment portfolio
// puts in QQQ; the rest is VTI (page 2). The two paper accounts that choose
// the model keep the stock funds equal, and that does not change.
const QQQShare = 0.70

// Invest turns a model's target into the investment portfolio's (page 2):
// the same stock total with 70% of it in QQQ and 30% in VTI, and gold and
// the defensive funds at the model's own weights. A 70% stock target
// becomes 49% QQQ and 21% VTI.
func Invest(model Weights) Weights {
	return model.WithQQQ(QQQShare)
}

// WithQQQ returns the target with its stock allocation divided so that the
// given fraction of it is QQQ. WithQQQ(0.5) is a model's own target.
func (w Weights) WithQQQ(share float64) Weights {
	stocks := w.Stocks()
	w.QQQ = roundWeight(share * stocks)
	w.VTI = roundWeight(stocks - w.QQQ)
	return w
}

// roundWeight drops the binary noise a product like 0.7 × 45 carries, so
// that a weight reads 31.5 and not 31.499999999999996.
func roundWeight(v float64) float64 { return math.Round(v*1e9) / 1e9 }

// SplitStocks is CPIGuided's own allocation for a stock target: half of it
// in each stock fund and the rest in gold (page 6).
func SplitStocks(stockPct float64) Weights {
	return Weights{VTI: stockPct / 2, QQQ: stockPct / 2, GLD: 100 - stockPct}
}

// CPIGuided's constants (page 6).
const (
	StockFloor     = 50.0 // the stock target's lower limit, percent
	StockCeiling   = 100.0
	StockHurdle    = 10.0 // a new target is adopted only if it differs by this many points
	RatioMeanCount = 18   // month-end ratios in the trend's mean
)

// CPIGuidedInputs are what CPIGuided reads at a month-end close.
type CPIGuidedInputs struct {
	// Ratio is R: VTI's close divided by GLD's, adjusted for splits only.
	Ratio float64 `json:"ratio"`
	// Mean is M: the arithmetic mean of the last 18 month-end ratios,
	// this one included.
	Mean float64 `json:"mean"`
	// Inflation is C: annual CPI-U growth in percent, 3.7 for 3.7%.
	Inflation float64 `json:"inflation"`
	// Prior is the last adopted stock target, in percent.
	Prior float64 `json:"prior"`
}

// CPIGuidedResult is CPIGuided's reading for a month.
type CPIGuidedResult struct {
	Trend float64 `json:"trend"` // +25 if R > M, otherwise −25
	Raw   float64 `json:"raw"`   // the formula's stock percentage
	// Target is Raw limited to 50–100.
	Target float64 `json:"target"`
	// Change is the absolute difference between Target and the prior
	// adopted target, in points.
	Change float64 `json:"change"`
	// Adopted is the target in force after this reading: Target if Change
	// reaches the hurdle, otherwise the prior one. Changed says which.
	Adopted float64 `json:"adopted"`
	Changed bool    `json:"changed"`
	// Weights is the model's own allocation for Adopted, with the stock
	// funds equal, and Invest the investment portfolio's.
	Weights Weights `json:"weights"`
	Invest  Weights `json:"invest"`
}

// CPIGuidedTarget applies the monthly rule (page 6):
//
//	raw = 70 − 100 × ln(R) + trend + 20 × (3 − C)
//
// limited to 50–100, and adopted only if it moves at least 10 points from
// the last adopted target. An exact tie between R and M counts as a
// downtrend. A prior of zero means there is no adopted target yet, and the
// new one is adopted outright.
func CPIGuidedTarget(in CPIGuidedInputs) CPIGuidedResult {
	r := CPIGuidedResult{Trend: -25}
	if in.Ratio > in.Mean {
		r.Trend = 25
	}
	r.Raw = 70 - 100*math.Log(in.Ratio) + r.Trend + 20*(3-in.Inflation)
	r.Target = math.Min(StockCeiling, math.Max(StockFloor, r.Raw))
	r.Change = math.Abs(r.Target - in.Prior)
	r.Adopted = in.Prior
	if in.Prior == 0 || r.Change >= StockHurdle {
		r.Adopted = r.Target
		r.Changed = true
	}
	r.Weights = SplitStocks(r.Adopted)
	r.Invest = Invest(r.Weights)
	return r
}

// Inflation returns annual CPI growth in percent from two index levels
// twelve months apart, at full precision (page 6).
func Inflation(level, yearAgo float64) float64 { return 100 * (level/yearAgo - 1) }

// GoldStep is one of WeeklyRatio's gold thresholds on the VTI/GLD ratio: the
// step turns on at or above On, off at or below Off, and keeps its state in
// between.
type GoldStep struct {
	On  float64 `json:"on"`
	Off float64 `json:"off"`
}

// GoldSteps are WeeklyRatio's five steps (page 7). Each active step is 10
// points of gold.
var GoldSteps = [5]GoldStep{
	{1.150, 1.050},
	{1.175, 1.075},
	{1.200, 1.100},
	{1.225, 1.125},
	{1.250, 1.150},
}

// Flags are the five gold steps' states, step 1 first.
type Flags [5]bool

// Update returns the flags after a week whose closing ratio is given.
func (f Flags) Update(ratio float64) Flags {
	for i, s := range GoldSteps {
		switch {
		case ratio >= s.On:
			f[i] = true
		case ratio <= s.Off:
			f[i] = false
		}
	}
	return f
}

// Count returns how many steps are on.
func (f Flags) Count() int {
	n := 0
	for _, on := range f {
		if on {
			n++
		}
	}
	return n
}

// TrendWeeks is how many weekly closes WeeklyRatio's averages cover (page 7).
const TrendWeeks = 40

// Mean returns the simple average of the last n values, and false if there
// are fewer than n.
func Mean(values []float64, n int) (float64, bool) {
	if n <= 0 || len(values) < n {
		return 0, false
	}
	var sum float64
	for _, v := range values[len(values)-n:] {
		sum += v
	}
	return sum / float64(n), true
}

// StocksWeak reports whether VTI's latest weekly close is strictly below the
// simple average of its last 40, itself included (page 7). The second result
// is false if there are fewer than 40 closes.
func StocksWeak(weeklyVTI []float64) (weak, ok bool) {
	m, ok := Mean(weeklyVTI, TrendWeeks)
	if !ok {
		return false, false
	}
	return weeklyVTI[len(weeklyVTI)-1] < m, true
}

// BondsQualify reports whether TLT's dividend-reinvested index is at or
// above the simple average of its last 40 weekly values (page 7).
func BondsQualify(weeklyTLT []float64) (qualifies, ok bool) {
	m, ok := Mean(weeklyTLT, TrendWeeks)
	if !ok {
		return false, false
	}
	return weeklyTLT[len(weeklyTLT)-1] >= m, true
}

// WeeklyRatioTarget builds the week's allocation (page 7). Gold is 10 points
// for each active step. When stocks are weak, gold is at least 5 points and
// another 5 go to TLT if bonds qualify, otherwise to BOXX. What remains is
// split equally between VTI and QQQ: this is the model's own target, and
// Invest gives the investment portfolio's.
func WeeklyRatioTarget(f Flags, stocksWeak, bondsQualify bool) Weights {
	w := Weights{GLD: 10 * float64(f.Count())}
	if stocksWeak {
		w.GLD = math.Max(w.GLD, 5)
		if bondsQualify {
			w.TLT = 5
		} else {
			w.BOXX = 5
		}
	}
	rest := 100 - w.GLD - w.TLT - w.BOXX
	w.VTI, w.QQQ = rest/2, rest/2
	return w
}

// SwitchHurdle is how many percentage points one model's 12-month return
// must lead the other's by to take over (page 5).
const SwitchHurdle = 1.0

// Gap returns each model's 12-month return as a decimal and the gap in
// percentage points, CPIGuided minus WeeklyRatio, from the paper accounts'
// values now and twelve month-ends ago (page 5).
func Gap(vtiNow, vtiThen, qqqNow, qqqThen float64) (retCPI, retWeekly, gap float64) {
	retCPI = vtiNow/vtiThen - 1
	retWeekly = qqqNow/qqqThen - 1
	return retCPI, retWeekly, 100 * (retCPI - retWeekly)
}

// Select applies the monthly choice (page 5): CPIGuided if the unrounded gap
// is above +1.00, WeeklyRatio if below −1.00, and the prior selection
// otherwise, the exact boundaries included.
func Select(prior Model, gap float64) Model {
	switch {
	case gap > SwitchHurdle:
		return CPIGuided
	case gap < -SwitchHurdle:
		return WeeklyRatio
	}
	return prior
}
