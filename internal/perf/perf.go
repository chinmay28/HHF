// Package perf measures how an account has done: its value day by day, its
// return with deposits and withdrawals taken out, and the same for the
// things it is fair to compare it with.
//
// The account's own record is a time-weighted index. The history is broken
// at every cash flow and the pieces compounded, so that a deposit does not
// pass for a gain (guide, page 24). Comparisons are curves on that index's
// dates, each starting at 1 where the account does.
package perf

import (
	"math"
	"sort"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/ledger"
	"github.com/chinmay28/HHF/internal/prices"
)

// Point is the account at one close.
type Point struct {
	Date day.Day `json:"date"`
	// Value is cash plus every holding at its latest known close.
	Value float64 `json:"value"`
	Cash  float64 `json:"cash"`
	// Deposits and Withdrawals are that day's external flows, both positive.
	Deposits    float64 `json:"deposits,omitempty"`
	Withdrawals float64 `json:"withdrawals,omitempty"`
	// NetInvested is every deposit less every withdrawal so far.
	NetInvested float64 `json:"netInvested"`
	// Index is the growth of 1 since the first day, flows excluded.
	Index float64 `json:"index"`
	// Drawdown is how far Index is below its earlier high, as a negative
	// fraction, or zero at a high.
	Drawdown float64 `json:"drawdown"`
}

// Series values the account at every close from its first transaction
// through the given day: each day something was recorded, and each day a
// fund it has held has a price.
//
// A holding is valued at its latest close on or before the day, and at zero
// if the price book has never had one, so the caller should see that every
// holding has at least its purchase price on file.
//
// A deposit counts as arriving before its day's return and a withdrawal as
// leaving after it, so the day's return is
//
//	(value + withdrawals) / (previous value + deposits) − 1
//
// which is defined from the very first day, when the previous value is zero.
func Series(book *ledger.Book, px prices.Book, through day.Day) []Point {
	if len(book.Days) == 0 || book.Days[0].Date > through {
		return []Point{}
	}
	first := book.Days[0].Date

	held := map[string]bool{}
	dates := map[day.Day]bool{}
	for _, ds := range book.Days {
		if ds.Date <= through {
			dates[ds.Date] = true
		}
		for sym := range ds.Shares {
			held[sym] = true
		}
	}
	for sym := range held {
		for _, bar := range px[sym] {
			if bar.Close > 0 && bar.Date >= first && bar.Date <= through {
				dates[bar.Date] = true
			}
		}
	}
	order := make([]day.Day, 0, len(dates))
	for d := range dates {
		order = append(order, d)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })

	out := make([]Point, 0, len(order))
	var state ledger.DayState
	next := 0
	index, peak, prev, net := 1.0, 1.0, 0.0, 0.0
	for _, d := range order {
		p := Point{Date: d}
		for next < len(book.Days) && book.Days[next].Date <= d {
			state = book.Days[next]
			if state.Date == d {
				p.Deposits = state.Deposits.Float()
				p.Withdrawals = state.Withdrawals.Float()
			}
			next++
		}
		p.Cash = state.Cash.Float()
		p.Value = p.Cash
		for sym, shares := range state.Shares {
			if bar, ok := px.Latest(sym, d); ok {
				p.Value += shares.Float() * bar.Close
			}
		}
		if base := prev + p.Deposits; base > 0 {
			index *= (p.Value + p.Withdrawals) / base
		}
		net += p.Deposits - p.Withdrawals
		peak = math.Max(peak, index)
		p.NetInvested = net
		p.Index = index
		p.Drawdown = index/peak - 1
		prev = p.Value
		out = append(out, p)
	}
	return out
}

// Stats summarizes a series.
type Stats struct {
	Start day.Day `json:"start"`
	End   day.Day `json:"end"`
	Days  int     `json:"days"` // calendar days from Start to End

	Value       float64 `json:"value"`
	NetInvested float64 `json:"netInvested"`
	// Gain is Value less NetInvested: the dollars made or lost, before tax.
	Gain float64 `json:"gain"`

	// Return is the time-weighted return over the whole period.
	Return float64 `json:"return"`
	// Annualized is Return as a yearly rate. It is only given (HasAnnualized)
	// for a period of at least a year: annualizing a few weeks multiplies
	// noise.
	Annualized    float64 `json:"annualized"`
	HasAnnualized bool    `json:"hasAnnualized"`
	// MoneyWeighted is the yearly rate at which the deposits, when they were
	// made, would have grown to Value: the investor's own rate, which the
	// timing of flows does affect. HasMoneyWeighted is false when it cannot
	// be solved or the period is under a year.
	MoneyWeighted    float64 `json:"moneyWeighted"`
	HasMoneyWeighted bool    `json:"hasMoneyWeighted"`

	// MaxDrawdown is the deepest decline from a high, as a negative
	// fraction, and Trough the day it bottomed.
	MaxDrawdown float64 `json:"maxDrawdown"`
	Trough      day.Day `json:"trough,omitempty"`
	// Drawdown is the decline from the high as of End.
	Drawdown float64 `json:"drawdown"`
	// Volatility is the standard deviation of the returns between
	// consecutive closes, scaled to a year of 252 sessions (guide, page 23).
	// It is zero with fewer than twenty closes, and overstated if the closes
	// are not daily.
	Volatility float64 `json:"volatility"`
}

// Summarize computes the statistics of a series; the zero Stats for an
// empty one.
func Summarize(points []Point) Stats {
	if len(points) == 0 {
		return Stats{}
	}
	first, last := points[0], points[len(points)-1]
	s := Stats{
		Start: first.Date, End: last.Date, Days: last.Date.Sub(first.Date),
		Value: last.Value, NetInvested: last.NetInvested, Gain: last.Value - last.NetInvested,
		Return: last.Index - 1, Drawdown: last.Drawdown,
	}
	for _, p := range points {
		if p.Drawdown < s.MaxDrawdown {
			s.MaxDrawdown, s.Trough = p.Drawdown, p.Date
		}
	}
	if s.Days >= 365 && last.Index > 0 {
		s.Annualized = math.Pow(last.Index, 365/float64(s.Days)) - 1
		s.HasAnnualized = true
		flows := make([]CashFlow, 0, 8)
		for _, p := range points {
			if amt := p.Deposits - p.Withdrawals; amt != 0 {
				flows = append(flows, CashFlow{Date: p.Date, Amount: amt})
			}
		}
		s.MoneyWeighted, s.HasMoneyWeighted = XIRR(flows, last.Value, last.Date)
	}
	if len(points) >= 20 {
		var rets []float64
		for i := 1; i < len(points); i++ {
			if points[i-1].Index > 0 {
				rets = append(rets, points[i].Index/points[i-1].Index-1)
			}
		}
		s.Volatility = stdev(rets) * math.Sqrt(252)
	}
	return s
}

func stdev(v []float64) float64 {
	if len(v) < 2 {
		return 0
	}
	var mean float64
	for _, x := range v {
		mean += x
	}
	mean /= float64(len(v))
	var ss float64
	for _, x := range v {
		ss += (x - mean) * (x - mean)
	}
	return math.Sqrt(ss / float64(len(v)-1))
}

// CashFlow is money put into the account (positive) or taken out of it
// (negative) on a day.
type CashFlow struct {
	Date   day.Day
	Amount float64
}

// XIRR solves for the yearly rate r at which the flows, each compounded
// from its date to end, add up to the final value:
//
//	Σ amount × (1 + r)^(days to end / 365) = final
//
// It reports false if there are no flows or no rate between −99.99% and
// +10,000% balances the equation.
func XIRR(flows []CashFlow, final float64, end day.Day) (float64, bool) {
	if len(flows) == 0 {
		return 0, false
	}
	f := func(r float64) float64 {
		sum := -final
		for _, c := range flows {
			sum += c.Amount * math.Pow(1+r, float64(end.Sub(c.Date))/365)
		}
		return sum
	}
	lo, hi := -0.9999, 100.0
	flo, fhi := f(lo), f(hi)
	if math.IsNaN(flo) || math.IsNaN(fhi) || flo*fhi > 0 {
		return 0, false
	}
	for i := 0; i < 200; i++ {
		mid := (lo + hi) / 2
		fm := f(mid)
		if (fm > 0) == (fhi > 0) {
			hi, fhi = mid, fm
		} else {
			lo = mid
		}
		if hi-lo < 1e-10 {
			break
		}
	}
	return (lo + hi) / 2, true
}
