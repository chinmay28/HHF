// Package paper runs the strategy's two paper accounts forward.
//
// HHF2026 chooses between CPIGuided and WeeklyRatio by comparing how two
// simulated accounts did over twelve months, so following it means keeping
// both simulations going whichever one is held. This package is a port of
// the reference program in the agent manual (Appendix B), which is itself
// the calculation the guide's tracker performs: it starts from the manual's
// snapshot of the December 18, 2026 close (Appendix A, embedded here as
// seed.json) and applies each recorded session to it.
//
// The manual and tracker call CPIGuided "Split V2" and WeeklyRatio "V4"; this
// program uses the guide's names. Vectors are in the order VTI, QQQ, GLD,
// TLT, BOXX, and weights inside the replay are fractions as in the
// reference, so that results agree with it to floating-point precision.
// Everything the replay reports is in percent.
//
// Replay never fails. Where the record stops short of what the rules need
// (a week's last close, a month-end's CPI level, an opening price for a
// trade at the open) it stops there and says so in Result.Halt, with the
// state as of the last session it could apply. That is the manual's
// DATA_REQUIRED: the last verified state stands and nothing after it is
// recommended.
package paper

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/strategy"
)

// Funds is the order of every vector.
var Funds = [5]string{"VTI", "QQQ", "GLD", "TLT", "BOXX"}

// Vec is one number per fund, in Funds order.
type Vec [5]float64

// Sum adds the five.
func (v Vec) Sum() float64 { return v[0] + v[1] + v[2] + v[3] + v[4] }

// pct turns a fraction into percent, dropping the binary noise a product
// like 0.45*100 carries so that a target reads 45 and not 45.00000000000001.
func pct(x float64) float64 { return math.Round(x*1e11) / 1e9 }

// Weights returns a vector of fractions as percentages.
func (v Vec) Weights() strategy.Weights {
	return strategy.Weights{VTI: pct(v[0]), QQQ: pct(v[1]), GLD: pct(v[2]), TLT: pct(v[3]), BOXX: pct(v[4])}
}

// Shares returns each position's share of the whole, in percent: a paper
// account's drifted weights, as opposed to its target.
func (v Vec) Shares() strategy.Weights {
	total := v.Sum()
	if total <= 0 {
		return strategy.Weights{}
	}
	var f Vec
	for i := range v {
		f[i] = v[i] / total
	}
	return f.Weights()
}

// MonthValue is the two paper accounts' values at a month's final close.
// Only ratios of them matter; the seed's are scaled to 100 at November 2025.
type MonthValue struct {
	Month       string  `json:"month"` // "2026-11"
	CPIGuided   float64 `json:"cpiGuided"`
	WeeklyRatio float64 `json:"weeklyRatio"`
}

// UnmarshalJSON reads the snapshot's ["2025-11", 100.0, 100.0] form.
func (m *MonthValue) UnmarshalJSON(b []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	if len(raw) != 3 {
		return errors.New("a month's values must be [month, CPIGuided, WeeklyRatio]")
	}
	if err := json.Unmarshal(raw[0], &m.Month); err != nil {
		return err
	}
	if err := json.Unmarshal(raw[1], &m.CPIGuided); err != nil {
		return err
	}
	return json.Unmarshal(raw[2], &m.WeeklyRatio)
}

// MarshalJSON writes the same form back.
func (m MonthValue) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{m.Month, m.CPIGuided, m.WeeklyRatio})
}

// Seed is the state both simulations start from: the manual's Appendix A,
// field for field. The calendar fields of the snapshot are not read; the
// market package works the exchange's schedule out by rule, and a test
// checks that the two agree for the period the snapshot covers.
type Seed struct {
	// Date is the last session already applied, and Closes its closes.
	Date   day.Day `json:"date"`
	Closes Vec     `json:"closes"`
	// V2 and V4 are CPIGuided's and WeeklyRatio's five position values.
	V2 Vec `json:"v2"`
	V4 Vec `json:"v4"`
	// Adopted2 and Adopted4 are the last targets each model accepted.
	Adopted2 Vec `json:"adopted2"`
	Adopted4 Vec `json:"adopted4"`
	// Active is the monthly selection in force: "Split V2" or "V4".
	Active string `json:"active"`
	// Flags are WeeklyRatio's five gold steps, and W4 its latest weekly
	// signal, which becomes its target at the next eligible close.
	Flags [5]bool `json:"flags"`
	W4    Vec     `json:"w4"`
	// TLT is the bond fund's total-return index, 100 at the snapshot.
	TLT float64 `json:"tlt"`
	// Weeks are the last forty weekly [VTI close, TLT index] pairs and
	// Ratios the last eighteen month-end VTI/GLD ratios, oldest first.
	Weeks  [][2]float64 `json:"weeks"`
	Ratios []float64    `json:"ratios"`
	// Vals are the last thirteen month-end values of both accounts.
	Vals []MonthValue `json:"vals"`
	// CPI is unadjusted CPI-U by month.
	CPI map[string]float64 `json:"cpi"`
	// ExDates are sessions known to carry a distribution, which must
	// therefore be recorded.
	ExDates []day.Day `json:"known_ex_dates"`
}

//go:embed seed.json
var seedJSON []byte

// Default returns the manual's snapshot of the December 18, 2026 close. It
// is parsed once; treat what it returns as read-only.
func Default() Seed { return defaultSeed() }

var defaultSeed = sync.OnceValue(func() Seed {
	s, err := ParseSeed(seedJSON)
	if err != nil {
		panic("paper: the embedded snapshot is unusable: " + err.Error())
	}
	return s
})

// ParseSeed reads and checks a snapshot.
func ParseSeed(b []byte) (Seed, error) {
	var s Seed
	if err := json.Unmarshal(b, &s); err != nil {
		return Seed{}, err
	}
	if err := s.Validate(); err != nil {
		return Seed{}, err
	}
	return s, nil
}

// Validate checks that a snapshot has everything the rules read.
func (s Seed) Validate() error {
	switch {
	case s.Date.IsZero():
		return errors.New("the snapshot has no date")
	case len(s.Weeks) != strategy.TrendWeeks:
		return fmt.Errorf("the snapshot needs %d weekly observations, and has %d", strategy.TrendWeeks, len(s.Weeks))
	case len(s.Ratios) != strategy.RatioMeanCount:
		return fmt.Errorf("the snapshot needs %d month-end ratios, and has %d", strategy.RatioMeanCount, len(s.Ratios))
	case len(s.Vals) < 13:
		return errors.New("the snapshot needs thirteen month-end values")
	case modelOf(s.Active) == "":
		return errors.New(`the snapshot's active model must be "Split V2" or "V4"`)
	case !(s.TLT > 0):
		return errors.New("the snapshot has no TLT index")
	}
	for i := range Funds {
		if !(s.Closes[i] > 0) {
			return errors.New("the snapshot is missing a close for " + Funds[i])
		}
	}
	for _, w := range []Vec{s.Adopted2, s.Adopted4, s.W4} {
		if msg := w.Weights().CheckModel(); msg != "" {
			return errors.New("a target in the snapshot is unsound: " + msg)
		}
	}
	if !(s.V2.Sum() > 0) || !(s.V4.Sum() > 0) {
		return errors.New("the snapshot's paper accounts are empty")
	}
	return nil
}

// modelOf maps the manual's names for the two models to the guide's.
func modelOf(name string) strategy.Model {
	switch name {
	case "Split V2", "V2", string(strategy.CPIGuided):
		return strategy.CPIGuided
	case "V4", string(strategy.WeeklyRatio):
		return strategy.WeeklyRatio
	}
	return ""
}

// MonthKey is the "2026-11" form months are keyed by.
func MonthKey(d day.Day) string {
	y, m, _ := d.Date()
	return fmt.Sprintf("%04d-%02d", y, int(m))
}

// monthBefore returns the key n months before the month d is in.
func monthBefore(d day.Day, n int) string {
	y, m, _ := d.Date()
	return MonthKey(day.Of(y, m-time.Month(n), 1))
}
