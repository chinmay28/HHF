package strategy

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

// The investment portfolio divides whatever stock allocation the selected
// model gives it three ways (guide, pages 1 and 8): a fixed core in the
// Nasdaq-100 and the broad market, and a sleeve that goes whole to the one
// candidate with the best recent total return. The two paper accounts that
// choose the model keep VTI and QQQ equal, and none of this touches them.
const (
	CoreNasdaq  = 0.70 // of the stock allocation, in QQQM
	CoreBroad   = 0.05 // in VTI
	SleeveShare = 0.25 // in the momentum winner
)

// MomentumIntervals is how many daily returns a ranking compounds: 126,
// from 127 session closes (page 8).
const MomentumIntervals = 126

// Candidate is a fund the sleeve can hold. It is ranked on Signal's prices
// and bought as Trade; only the Nasdaq-100's differ, QQQ's long history
// supplying the ranking for QQQM.
type Candidate struct {
	Signal string `json:"signal"`
	Trade  string `json:"trade"`
}

// Candidates are the five the sleeve chooses from, in the order an exact
// tie is settled in: SOXX, XLK, QQQ, VTI, QUAL (page 8).
var Candidates = []Candidate{
	{"SOXX", "SOXX"},
	{"XLK", "XLK"},
	{"QQQ", "QQQM"},
	{"VTI", "VTI"},
	{"QUAL", "QUAL"},
}

// IsCandidate reports whether a trading fund can hold the sleeve.
func IsCandidate(trade string) bool {
	for _, c := range Candidates {
		if c.Trade == trade {
			return true
		}
	}
	return false
}

// Invest turns a model's target into the investment portfolio's ticket
// (pages 2 and 8): of the model's stock total, 70% in QQQM, 5% in VTI and
// 25% in the momentum winner, named by the fund traded; the whole gold
// weight in GLDM; and the defensive funds at the model's own weights. A
// winner that is already in the core adds to it, so QQQM as winner holds
// 95% of the stocks and VTI 30%.
//
// An empty winner means none has been chosen, and the sleeve stays in VTI.
// That is the 70/30 mix the portfolio held before the sleeve began on
// December 24, 2026.
func Invest(model Weights, winner string) Ticket {
	stocks := model.Stocks()
	if !IsCandidate(winner) {
		winner = "VTI"
	}
	t := Ticket{GLDM: model.GLD, TLT: model.TLT, BOXX: model.BOXX}
	t.add("QQQM", CoreNasdaq*stocks)
	t.add("VTI", CoreBroad*stocks)
	t.add(winner, SleeveShare*stocks)
	return t
}

// MomentumReturn compounds a candidate's daily total returns over the
// ranking window (page 8): each day's is (close + cash paid on that
// ex-date) / the close before, on one split basis throughout. closes must
// be the 127 consecutive session closes ending at the cutoff and cash the
// distributions on the same sessions; cash's first entry is not read. The
// result is a decimal, 0.021 for 2.1%.
//
// A day that moves by more than a fund does (below half or above 1.8
// times the close before) is taken for a split the prices were not
// restated for, and is an error: a ranking is never made from it.
func MomentumReturn(closes, cash []float64) (float64, error) {
	if len(closes) != MomentumIntervals+1 || len(cash) != len(closes) {
		return 0, fmt.Errorf("a ranking needs %d session closes, and has %d", MomentumIntervals+1, len(closes))
	}
	growth := 1.0
	for i, c := range closes {
		if !(c > 0) || math.IsInf(c, 0) || !(cash[i] >= 0) {
			return 0, errors.New("a close or distribution is not a price")
		}
		if i == 0 {
			continue
		}
		g := (c + cash[i]) / closes[i-1]
		if !(g > 0.50 && g < 1.80) {
			return 0, fmt.Errorf("a close of %g follows %g: check for a split or a wrong price", c, closes[i-1])
		}
		growth *= g
	}
	return growth - 1, nil
}

// Ranked is one candidate's place in a ranking.
type Ranked struct {
	Rank   int    `json:"rank"` // 1 is the winner
	Signal string `json:"signal"`
	Trade  string `json:"trade"`
	// Return is the 126-session total return as a decimal, unrounded.
	Return float64 `json:"return"`
}

// Rank orders the five candidates by their returns, keyed by signal fund,
// best first (page 8). The highest unrounded return wins even if every one
// is negative: there is no move to cash. An exact tie goes to the earlier
// of SOXX, XLK, QQQ, VTI, QUAL. It is an error for any candidate's return
// to be missing, since four are not a ranking of five.
func Rank(returns map[string]float64) ([]Ranked, error) {
	out := make([]Ranked, 0, len(Candidates))
	for _, c := range Candidates {
		r, ok := returns[c.Signal]
		if !ok || r != r || math.IsInf(r, 0) {
			return nil, fmt.Errorf("no return for %s", c.Signal)
		}
		out = append(out, Ranked{Signal: c.Signal, Trade: c.Trade, Return: r})
	}
	// Stable, so equal returns keep the tie order they were listed in.
	sort.SliceStable(out, func(i, j int) bool { return out[i].Return > out[j].Return })
	for i := range out {
		out[i].Rank = i + 1
	}
	return out, nil
}
