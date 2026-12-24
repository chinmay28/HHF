package paper

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/market"
	"github.com/chinmay28/HHF/internal/sleeve"
	"github.com/chinmay28/HHF/internal/strategy"
)

// Obs is one session's observation: what the manual's observation log holds
// in a row, less the CPI levels, which are kept by month.
type Obs struct {
	Date day.Day
	// Close is each fund's regular-session close and Div the cash paid per
	// share to holders as of this ex-date, zero where there was none.
	Close Vec
	Div   Vec
	// Open is the opening price of VTI, QQQ and GLD, zero where not
	// recorded. It is read only on a session CPIGuided trades at the open.
	Open [3]float64
	// Missing names the funds with no close on file. A row with any cannot
	// be applied.
	Missing []string
	// SleeveClose and SleeveDiv are the same for SOXX, XLK and QUAL, in
	// SleeveFunds order, zero where not on file. Only the funded portfolios
	// that hold the momentum sleeve read them; the two selection accounts
	// never do, and a row is applied without them.
	SleeveClose [3]float64
	SleeveDiv   [3]float64
}

// SleeveFunds are the momentum candidates outside the models' five funds.
var SleeveFunds = [3]string{"SOXX", "XLK", "QUAL"}

// Options adjust a replay.
type Options struct {
	// Funded, if set, starts the funded portfolios on that date, or on the
	// first session recorded after it: see Funded.
	Funded day.Day
	// Sleeve lists the sessions the momentum sleeve moved to another fund
	// on, oldest first: see the sleeve package. Before the first of them
	// the investment portfolio holds its stocks 70/30.
	Sleeve []sleeve.Change
}

// Funded holds the paper portfolios that begin from cash when the investor
// does, each at the target it would then be given: 100 at the open they
// start from. They are what the guide asks the account to be measured
// against (pages 21 and 30), which the two selection accounts cannot be:
// those have run since 2004 and hold drifted weights on the funding date.
//
// A funded portfolio trades when the model it follows gives it a new target
// and at no other time, paying the model's cost on what it trades:
// CPIGuided's changes at a month's first open, WeeklyRatio's at its eligible
// closes, and a change of model at the first open after the month-end that
// chose it (page 5), and a new momentum winner at its quarter's first open
// (page 8). Its first purchase is free, as in the guide's study (page 24).
//
// The portfolios that hold the momentum sleeve need SOXX's, XLK's or
// QUAL's closes while one of those is the winner. Where one is not on
// file they stop, and their values are zero from that session on:
// Result.SleeveHalt says why. The others carry on.
type Funded struct {
	// HHF2026 is the strategy as it is invested: the selected model's
	// target with 70% of its stocks in QQQ, 5% in VTI and 25% in the
	// momentum winner (70/30 before the sleeve began).
	HHF2026 float64 `json:"hhf2026"`
	// Legacy makes the same switches with 70% of its stocks in QQQ and 30%
	// in VTI, which tests what the momentum sleeve adds (page 22).
	Legacy float64 `json:"legacy"`
	// Original makes them with the stock funds equal, which tests the
	// larger Nasdaq-100 weight and the sleeve together.
	Original float64 `json:"original"`
	// CPIGuided and WeeklyRatio are each model alone with the momentum
	// stock mix, which tests the work of switching.
	CPIGuided   float64 `json:"cpiGuided"`
	WeeklyRatio float64 `json:"weeklyRatio"`
	// CPIGuidedLegacy is CPIGuided alone with 70/30 stocks.
	CPIGuidedLegacy float64 `json:"cpiGuidedLegacy"`
	// CPIGuidedEqual is CPIGuided alone with the stock funds equal: the
	// simpler rule the review compares the strategy with (page 22).
	CPIGuidedEqual float64 `json:"cpiGuidedEqual"`
}

// FundedBase is what each funded portfolio is worth at the open it starts.
const FundedBase = 100

// Mark is the paper accounts' values after a session.
type Mark struct {
	Date day.Day `json:"date"`
	// CPIGuided and WeeklyRatio are the two selection accounts, which keep
	// the stock funds equal.
	CPIGuided   float64 `json:"cpiGuided"`
	WeeklyRatio float64 `json:"weeklyRatio"`
	// Funded is the funded portfolios, nil before they start.
	Funded *Funded `json:"funded,omitempty"`
	// Active is the model the strategy followed during the session.
	Active   strategy.Model `json:"active"`
	MonthEnd bool           `json:"monthEnd,omitempty"`
}

// Actions a month-end decision can call for, from the strategy's side. An
// investor who holds nothing yet makes a first purchase whatever it says.
const (
	Hold      = "hold"
	Switch    = "switch"
	Rebalance = "rebalance"
	// Rotate is a quarter's first open at which neither model's target
	// changes and the momentum sleeve moves to another fund.
	Rotate = "rotate"
)

// MonthEnd is the record of a month's final close: the evidence the manual
// asks to be kept (section 10) and the decision that follows from it.
type MonthEnd struct {
	Date day.Day `json:"date"`
	// Effective is the next session, at whose open the decision applies.
	Effective day.Day `json:"effective"`
	// Action is Switch if the model changes, Rebalance if CPIGuided stays
	// selected and adopted a new target, Rotate if only the momentum
	// winner changes, and Hold otherwise. Whatever changes at one open is
	// one trade, to Invest.
	Action   string         `json:"action"`
	Previous strategy.Model `json:"previous"`
	Model    strategy.Model `json:"model"`
	// Target is the selected model's adopted target, as its paper account
	// holds it, and Invest the same for the investment portfolio, with the
	// momentum winner in force at the Effective open. Winner is that fund,
	// empty before the sleeve began, and WinnerChanged whether it differs
	// from the one held at this close.
	Target        strategy.Weights `json:"target"`
	Invest        strategy.Ticket  `json:"invest"`
	Winner        string           `json:"winner,omitempty"`
	WinnerChanged bool             `json:"winnerChanged,omitempty"`

	CPIGuided   float64 `json:"cpiGuided"`
	WeeklyRatio float64 `json:"weeklyRatio"`
	// RetCPIGuided and RetWeeklyRatio are the twelve-month returns as decimals, and Gap
	// CPIGuided's less WeeklyRatio's in percentage points, unrounded.
	RetCPIGuided   float64 `json:"retCPIGuided"`
	RetWeeklyRatio float64 `json:"retWeeklyRatio"`
	Gap            float64 `json:"gap"`
	// Borderline is true when the gap is within 0.05 point of a hurdle,
	// where two data sources can disagree about the answer.
	Borderline bool `json:"borderline,omitempty"`

	// CPIGuided's reading: the VTI/GLD ratio, the mean of the last eighteen
	// month-end ratios, inflation, the formula's result, whether it was far
	// enough from the adopted target to replace it, and the adopted stock
	// target after this close. A replacement trades at the next open.
	Ratio       float64 `json:"ratio"`
	Mean        float64 `json:"mean"`
	Inflation   float64 `json:"inflation"`
	Candidate   float64 `json:"candidate"`
	Adopted     bool    `json:"adopted"`
	StockTarget float64 `json:"stockTarget"`
	// CPIMonth is the month whose CPI level was compared with the same
	// month a year before. CPICarried is true when that is not the month
	// before this one, because the year-earlier level it would be compared
	// with was never published: the last valid comparison is carried.
	CPIMonth   string `json:"cpiMonth,omitempty"`
	CPICarried bool   `json:"cpiCarried,omitempty"`
	// FromSeed marks the one record taken from the snapshot, not replayed.
	FromSeed bool `json:"fromSeed,omitempty"`
}

// BorderlineBand is how close to a hurdle, in points, a gap is flagged.
// Both close calls in the manual's backtest (section 12) were within it.
const BorderlineBand = 0.05

// Cycle is one of WeeklyRatio's four-weekly reviews.
type Cycle struct {
	// Date is the eligible week's last session and Signal the close of the
	// week before, whose target was compared with the adopted one.
	Date   day.Day `json:"date"`
	Signal day.Day `json:"signal"`
	// Changed is true if the target differed and the paper account traded.
	// Target is the model's own and Invest the investment portfolio's.
	Changed bool             `json:"changed"`
	Target  strategy.Weights `json:"target"`
	Invest  strategy.Ticket  `json:"invest"`
	// Active is the model the strategy was following. The review is an
	// instruction to the investor only when it is WeeklyRatio.
	Active strategy.Model `json:"active"`
}

// Week is WeeklyRatio's reading at a week's last close.
type Week struct {
	Date  day.Day        `json:"date"`
	Ratio float64        `json:"ratio"`
	Flags strategy.Flags `json:"flags"`
	// VTI is the close and VTIAvg its forty-week average; TLT is the bond
	// fund's total-return index and TLTAvg its average.
	VTI    float64 `json:"vti"`
	VTIAvg float64 `json:"vtiAvg"`
	TLT    float64 `json:"tlt"`
	TLTAvg float64 `json:"tltAvg"`
	// Weak is true when VTI is below its average, and BondsQualify when
	// TLT is at or above its own.
	Weak         bool `json:"weak"`
	BondsQualify bool `json:"bondsQualify"`
	// Signal is the allocation the reading implies, and Invest the same for
	// the investment portfolio. It becomes WeeklyRatio's target only at an
	// eligible close in a later week.
	Signal strategy.Weights `json:"signal"`
	Invest strategy.Ticket  `json:"invest"`
}

// Ready describes WeeklyRatio's next review once the signal it will use is
// final, which is from the close of the week before.
type Ready struct {
	Date   day.Day `json:"date"`
	Signal day.Day `json:"signal"`
	// Model is the model the strategy will be following then, or empty if a
	// month-end before the review can still change it.
	Model   strategy.Model   `json:"model,omitempty"`
	Changed bool             `json:"changed"`
	Target  strategy.Weights `json:"target"`
	Invest  strategy.Ticket  `json:"invest"`
}

// TargetStep is the investment portfolio's target from one session's close
// until the next step: the selected model's adopted target as it is
// invested, with the momentum winner then in force. A target CPIGuided
// adopted at a month-end is not in force until the next open, and is not
// shown before it.
type TargetStep struct {
	Date   day.Day         `json:"date"`
	Model  strategy.Model  `json:"model"`
	Winner string          `json:"winner,omitempty"`
	Target strategy.Ticket `json:"target"`
}

// Halt says where and why the replay stopped short of the date asked for.
type Halt struct {
	Date   day.Day `json:"date"`
	Reason string  `json:"reason"`
}

// Need is what the next session that must be recorded requires.
type Need struct {
	Date day.Day `json:"date"`
	// Why lists the session's roles: "week" (its last close), "month-end",
	// "month-open" and "ex-date".
	Why []string `json:"why"`
	// Opens is true if VTI's, QQQ's and GLD's opening prices are needed,
	// because CPIGuided trades at that open.
	Opens bool `json:"opens,omitempty"`
	// CPIMonth is the month whose CPI level a month-end needs, and CPIHave
	// whether it is on file.
	CPIMonth string `json:"cpiMonth,omitempty"`
	CPIHave  bool   `json:"cpiHave,omitempty"`
}

// Result is the state of the simulations after a replay.
type Result struct {
	// Seeded is the snapshot's date and Through the last session applied,
	// which is Seeded if none was.
	Seeded  day.Day `json:"seeded"`
	Through day.Day `json:"through"`

	CPIGuided   float64 `json:"cpiGuided"`
	WeeklyRatio float64 `json:"weeklyRatio"`
	// Active is the model followed during the last session, and Next the
	// one selected for the next month's first open. They differ between a
	// month-end that switches and the open it takes effect at.
	Active strategy.Model `json:"active"`
	Next   strategy.Model `json:"next"`

	// StockTarget is CPIGuided's adopted stock target, CPIGuidedTarget the
	// allocation it implies and WeeklyRatioTarget WeeklyRatio's adopted
	// target, each with the stock funds equal as the paper accounts hold
	// them. CPIGuidedInvest and WeeklyRatioInvest are the same targets for
	// the investment portfolio. CPIGuidedHeld and WeeklyRatioHeld are what
	// the paper accounts actually hold after drifting.
	StockTarget       float64          `json:"stockTarget"`
	CPIGuidedTarget   strategy.Weights `json:"cpiGuidedTarget"`
	WeeklyRatioTarget strategy.Weights `json:"weeklyRatioTarget"`
	CPIGuidedInvest   strategy.Ticket  `json:"cpiGuidedInvest"`
	WeeklyRatioInvest strategy.Ticket  `json:"weeklyRatioInvest"`
	CPIGuidedHeld     strategy.Weights `json:"cpiGuidedHeld"`
	WeeklyRatioHeld   strategy.Weights `json:"weeklyRatioHeld"`
	// Winner is the momentum sleeve's fund, as traded: the one held, or to
	// be held from the latest ranking's open. It is empty before the
	// sleeve began. The Invest targets here all use it.
	Winner string `json:"winner,omitempty"`
	// Funded is the session the funded portfolios began at, zero if they
	// have not.
	Funded day.Day `json:"funded,omitempty"`
	// SleeveHalt is set if the funded portfolios that hold the momentum
	// sleeve stopped for want of a price: where, and which.
	SleeveHalt *Halt `json:"sleeveHalt,omitempty"`
	// OpenTrade is true when CPIGuided adopted a target at the last
	// month-end and its paper account has yet to trade it.
	OpenTrade bool `json:"openTrade"`

	// Week is the latest weekly reading and Weeks every one since the
	// snapshot, oldest first, the snapshot's own included.
	Week  Week   `json:"week"`
	Weeks []Week `json:"weeks"`

	// Marks are the paper portfolios' values after each session applied.
	Marks     []Mark       `json:"marks"`
	MonthEnds []MonthEnd   `json:"monthEnds"`
	Months    []MonthValue `json:"months"`
	Cycles    []Cycle      `json:"cycles"`

	// Targets is what the investment portfolio was to hold, as a list of
	// steps: the target in force at the snapshot, then one entry for each
	// session that closed on a different one (guide, page 33).
	Targets []TargetStep `json:"targets"`

	// Pending is the last month-end's decision while its open is still
	// ahead. NextCycle is WeeklyRatio's next eligible close and Ready its
	// review, once the signal for it is known.
	Pending   *MonthEnd `json:"pending"`
	NextCycle day.Day   `json:"nextCycle"`
	Ready     *Ready    `json:"ready"`

	// Need is the next session that has to be recorded, and Halt is set if
	// the replay could not reach the date asked for.
	Need Need  `json:"need"`
	Halt *Halt `json:"halt"`
}

// The reference program's tolerances. They absorb binary representation
// error at an exact boundary and nothing more.
const (
	sameWeight  = 1e-10 // two targets differ if any weight does by this much
	hurdleSlack = 1e-10
	costRate    = 0.001 // per dollar bought and per dollar sold
)

// Flags for a session's roles in the calendar.
type role struct {
	first, week, month, cycle bool
	next                      day.Day
}

func roleOf(d day.Day) role {
	wc, _ := market.WeekClose(d)
	r := role{
		first: market.MonthOpen(d) == d,
		week:  wc == d,
		month: market.MonthClose(d) == d,
		next:  market.Next(d),
	}
	r.cycle = r.week && strategy.IsEligibleWeek(d)
	return r
}

// rebalance resets marked positions to a target, charging the model's cost
// on every dollar traded.
func rebalance(v, target Vec) Vec {
	rebalanceTo(v[:], target[:])
	return v
}

// rebalanceTo is rebalance on positions of any width, in place.
func rebalanceTo(v, target []float64) {
	var total float64
	for _, x := range v {
		total += x
	}
	var traded float64
	for i := range v {
		traded += math.Abs(v[i] - total*target[i])
	}
	for i := range v {
		v[i] = (total - costRate*traded) * target[i]
	}
}

func different(a, b Vec) bool { return differ(a[:], b[:]) }

func differ(a, b []float64) bool {
	for i := range a {
		if math.Abs(a[i]-b[i]) >= sameWeight {
			return true
		}
	}
	return false
}

func mean(xs []float64) float64 {
	var s float64
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

// weekly applies a week's closing ratio to the gold flags and returns them
// with the allocation they imply.
func weekly(ratio float64, flags [5]bool, weak, bond bool) ([5]bool, Vec) {
	flags = strategy.Flags(flags).Update(ratio)
	var defense float64
	if weak {
		defense = 0.05
	}
	gold := math.Max(0.10*float64(strategy.Flags(flags).Count()), defense)
	half := (1 - gold - defense) / 2
	w := Vec{half, half, gold, 0, 0}
	if bond {
		w[3] = defense
	} else {
		w[4] = defense
	}
	return flags, w
}

// monthly is CPIGuided's formula: the stock fraction it gives, and whether
// that is at least ten points from the adopted one.
func monthly(ratio, avg, inflation float64, adopted Vec) (stock float64, change bool) {
	trend := -0.25
	if ratio > avg {
		trend = 0.25
	}
	raw := 0.70 - math.Log(ratio) + trend + 0.20*(3-inflation)
	stock = math.Max(0.50, math.Min(1, raw))
	return stock, math.Abs(stock-2*adopted[0]) >= 0.10-hurdleSlack
}

// choose is the monthly selection: a lead of more than one point switches.
func choose(gap float64, previous strategy.Model) strategy.Model {
	switch {
	case gap > strategy.SwitchHurdle+hurdleSlack:
		return strategy.CPIGuided
	case gap < -strategy.SwitchHurdle-hurdleSlack:
		return strategy.WeeklyRatio
	}
	return previous
}

// compare is the twelve-month comparison at the latest month-end.
func compare(vals []MonthValue) (retCPI, retWeekly, gap float64) {
	old, now := vals[len(vals)-13], vals[len(vals)-1]
	retCPI = now.CPIGuided/old.CPIGuided - 1
	retWeekly = now.WeeklyRatio/old.WeeklyRatio - 1
	return retCPI, retWeekly, 100 * (retCPI - retWeekly)
}

func borderline(gap float64) bool {
	for _, h := range []float64{strategy.SwitchHurdle, -strategy.SwitchHurdle} {
		if d := gap - h; d > -BorderlineBand && d < BorderlineBand {
			return true
		}
	}
	return false
}

// cpiFor finds the inflation comparison for a month-end: the month before
// it against the same month a year earlier. If that month's level is not on
// file the answer is not known yet (ok is false). If it is, but the
// year-earlier level was never published, the latest earlier month with
// both is used and carried is true.
func cpiFor(cpi map[string]float64, monthEnd day.Day) (inflation float64, month string, carried, ok bool) {
	if !(cpi[monthBefore(monthEnd, 1)] > 0) {
		return 0, monthBefore(monthEnd, 1), false, false
	}
	for back := 1; back <= 12; back++ {
		now, then := cpi[monthBefore(monthEnd, back)], cpi[monthBefore(monthEnd, back+12)]
		if now > 0 && then > 0 {
			return strategy.Inflation(now, then), monthBefore(monthEnd, back), back > 1, true
		}
	}
	return 0, monthBefore(monthEnd, 1), false, false
}

// state is everything the replay carries from one session to the next.
type state struct {
	prev          Vec
	a, b          Vec // the selection accounts: CPIGuided and WeeklyRatio
	tracks        []track
	funded        day.Day // the session the funded portfolios began at
	t2, t4, wt    Vec
	weeks         [][2]float64
	flags         [5]bool
	tlt           float64
	ratios        []float64
	vals          []MonthValue
	active, next  strategy.Model
	open2         bool
	lastWeek      day.Day
	exDates       map[day.Day]bool
	cpi           map[string]float64
	fundFrom      day.Day
	lastMonthEnd  *MonthEnd
	lastProcessed day.Day

	// The momentum sleeve: every change, those still to come, the winner
	// in force, whether it moved during the session being applied, the
	// last close seen for each sleeve fund (zero if the session before had
	// none), and where the portfolios holding the sleeve stopped.
	// held2 is CPIGuided's target as traded: t2 from the open after the
	// month-end that adopted it.
	held2        Vec
	all, changes []sleeve.Change
	winner       string
	winnerMoved  bool
	sleevePrev   [3]float64
	sleeveHalt   *Halt
}

// step records the investment portfolio's target at a session's close if
// it is not the one already in force.
func (s *state) step(d day.Day, res *Result) {
	model := s.held2
	if s.active == strategy.WeeklyRatio {
		model = s.t4
	}
	t := TargetStep{Date: d, Model: s.active, Winner: s.winner, Target: strategy.Invest(model.Weights(), s.winner)}
	if n := len(res.Targets); n > 0 {
		if last := res.Targets[n-1]; last.Model == t.Model && last.Winner == t.Winner && last.Target == t.Target {
			return
		}
	}
	res.Targets = append(res.Targets, t)
}

// advance applies the sleeve's changes that have taken effect by a
// session's open, or by its close.
func (s *state) advance(d day.Day, close bool) {
	for len(s.changes) > 0 {
		c := s.changes[0]
		if c.Date > d || (c.Date == d && c.AtClose && !close) {
			return
		}
		s.winner, s.winnerMoved = c.Winner, true
		s.changes = s.changes[1:]
	}
}

// winnerAt is the winner in force at a session's open, or at its close,
// whether or not the replay has reached it.
func winnerAt(changes []sleeve.Change, d day.Day, close bool) string {
	w := ""
	for _, c := range changes {
		if c.Date > d || (c.Date == d && c.AtClose && !close) {
			break
		}
		w = c.Winner
	}
	return w
}

// due reports whether a session has to be recorded, and why.
func (s *state) due(d day.Day, r role) []string {
	var why []string
	if r.first {
		why = append(why, "month-open")
	}
	if r.week {
		why = append(why, "week")
	}
	if r.month {
		why = append(why, "month-end")
	}
	if s.exDates[d] {
		why = append(why, "ex-date")
	}
	return why
}

// check finds what is wrong with a row before any of it is applied, so that
// a row is applied whole or not at all.
func (s *state) check(o Obs, r role) string {
	if len(o.Missing) > 0 {
		return "no close is on file for " + strings.Join(o.Missing, ", ")
	}
	for i, name := range Funds {
		x, v := o.Close[i], o.Div[i]
		if math.IsNaN(x) || math.IsInf(x, 0) || !(x > 0) {
			return "the close for " + name + " is not a price"
		}
		if q := x / s.prev[i]; !(q > 0.50 && q < 1.80) {
			return fmt.Sprintf("%s closed at %g against %g before. Check for a split or a wrong price: the models keep the December 2026 share basis", name, x, s.prev[i])
		}
		if math.IsNaN(v) || !(v >= 0 && v < 0.50*x) {
			return "the distribution for " + name + " is out of range"
		}
	}
	if r.first && s.open2 {
		for i := 0; i < 3; i++ {
			x := o.Open[i]
			if !(x > 0) {
				return "CPIGuided's paper account trades at this open, so the opening prices of VTI, QQQ and GLD are needed. " + Funds[i] + "'s is not on file"
			}
			if q := x / s.prev[i]; !(q > 0.50 && q < 1.80) {
				return "the opening price for " + Funds[i] + " is out of range"
			}
		}
	}
	if r.month {
		if _, month, _, ok := cpiFor(s.cpi, o.Date); !ok {
			return "the month-end needs the CPI-U level for " + month + " and for the same month a year earlier"
		}
	}
	return ""
}

// apply advances the state by one checked row, in the order the manual sets
// out (section 4): the open, the close, then what follows the close.
func (s *state) apply(o Obs, r role, res *Result) {
	d := o.Date
	if r.first {
		s.active = s.next
	}
	s.winnerMoved = false
	s.advance(d, false)
	var gross, toOpen Vec
	for i := range gross {
		gross[i] = (o.Close[i] + o.Div[i]) / s.prev[i]
		toOpen[i] = 1
		if i < 3 && o.Open[i] > 0 {
			toOpen[i] = (o.Open[i] + o.Div[i]) / s.prev[i]
		}
	}
	atOpen := func(v Vec) Vec { return tradeAtOpen(v, s.t2, gross, toOpen) }
	through := func(v Vec) Vec { return earn(v, gross) }
	trade := r.first && s.open2
	s.fund(o, r, gross, toOpen)
	s.advance(d, true)
	if trade {
		s.a = atOpen(s.a)
		s.open2 = false
		s.held2 = s.t2
	} else {
		s.a = through(s.a)
	}
	s.b = through(s.b)
	s.tlt *= gross[3]

	if r.cycle {
		changed := different(s.t4, s.wt)
		if changed {
			s.t4 = s.wt
			s.b = rebalance(s.b, s.t4)
		}
		// A funded portfolio that is following WeeklyRatio takes the new
		// target at this close too.
		for i := range s.tracks {
			if t := &s.tracks[i]; s.funded != 0 && !t.dead && s.modelOf(t) == strategy.WeeklyRatio {
				if w := s.want(t); differ(w[:], t.held[:]) {
					rebalanceTo(t.v[:], w[:])
					t.held = w
				}
			}
		}
		res.Cycles = append(res.Cycles, Cycle{
			Date: d, Signal: s.lastWeek, Changed: changed,
			Target: s.t4.Weights(), Invest: strategy.Invest(s.t4.Weights(), s.winner), Active: s.active,
		})
	}
	// A winner that takes over at a close, as the sleeve's first did, is
	// traded there by the portfolios that hold the sleeve.
	if s.winnerMoved && s.funded != 0 {
		for i := range s.tracks {
			if t := &s.tracks[i]; t.momentum && !t.dead {
				if w := s.want(t); differ(w[:], t.held[:]) {
					rebalanceTo(t.v[:], w[:])
					t.held = w
				}
			}
		}
	}
	s.settle(o)

	ratio := o.Close[0] / o.Close[2]
	if r.week {
		s.lastWeek = d
		s.weeks = append(s.weeks, [2]float64{o.Close[0], s.tlt})
		if len(s.weeks) > strategy.TrendWeeks {
			s.weeks = s.weeks[len(s.weeks)-strategy.TrendWeeks:]
		}
		res.Weeks = append(res.Weeks, s.week(d, ratio, o.Close[0]))
	}
	if r.month {
		s.ratios = append(s.ratios, ratio)
		if len(s.ratios) > strategy.RatioMeanCount {
			s.ratios = s.ratios[len(s.ratios)-strategy.RatioMeanCount:]
		}
		inflation, month, carried, _ := cpiFor(s.cpi, d)
		avg := mean(s.ratios)
		stock, change := monthly(ratio, avg, inflation, s.t2)
		s.open2 = change
		if change {
			s.t2 = Vec{stock / 2, stock / 2, 1 - stock, 0, 0}
		}
		s.vals = append(s.vals, MonthValue{Month: MonthKey(d), CPIGuided: s.a.Sum(), WeeklyRatio: s.b.Sum()})
		retCPI, retWeekly, gap := compare(s.vals)
		s.next = choose(gap, s.active)
		me := MonthEnd{
			Date: d, Effective: r.next, Action: Hold, Previous: s.active, Model: s.next,
			CPIGuided: s.a.Sum(), WeeklyRatio: s.b.Sum(),
			RetCPIGuided: retCPI, RetWeeklyRatio: retWeekly, Gap: gap, Borderline: borderline(gap),
			Ratio: ratio, Mean: avg, Inflation: inflation,
			Candidate: pct(stock), Adopted: change, StockTarget: pct(2 * s.t2[0]),
			CPIMonth: month, CPICarried: carried,
		}
		me.Winner = winnerAt(s.all, r.next, false)
		me.WinnerChanged = me.Winner != s.winner
		switch {
		case s.next != s.active:
			me.Action = Switch
		case s.next == strategy.CPIGuided && change:
			me.Action = Rebalance
		case me.WinnerChanged:
			me.Action = Rotate
		}
		me.Target = s.target(s.next).Weights()
		me.Invest = strategy.Invest(me.Target, me.Winner)
		res.MonthEnds = append(res.MonthEnds, me)
		s.lastMonthEnd = &res.MonthEnds[len(res.MonthEnds)-1]
	}
	s.step(d, res)
	s.prev = o.Close
	s.lastProcessed = d
	m := Mark{Date: d, CPIGuided: s.a.Sum(), WeeklyRatio: s.b.Sum(), Active: s.active, MonthEnd: r.month}
	if s.funded != 0 {
		t := s.tracks
		m.Funded = &Funded{
			HHF2026: t[0].value(), Legacy: t[1].value(), Original: t[2].value(),
			CPIGuided: t[3].value(), WeeklyRatio: t[4].value(),
			CPIGuidedLegacy: t[5].value(), CPIGuidedEqual: t[6].value(),
		}
	}
	res.Marks = append(res.Marks, m)
}

// wide is one number per fund a funded portfolio can hold: the models' five
// in Funds order, then SOXX, XLK and QUAL.
type wide [8]float64

// slot is where each momentum candidate, as traded, sits in a wide.
var slot = map[string]int{"VTI": 0, "QQQM": 1, "SOXX": 5, "XLK": 6, "QUAL": 7}

// track is one funded portfolio.
type track struct {
	// follow is the model it holds, or empty for whichever is selected.
	follow strategy.Model
	// momentum is true if it divides its stocks as the investment
	// portfolio does: 70% QQQ, 5% VTI and 25% in the sleeve's winner.
	// Otherwise qqq is the part of its stock allocation it puts in QQQ.
	momentum bool
	qqq      float64
	// v is its positions' values and held the target it last traded to.
	v, held wide
	// dead is set once a price it needed was not on file.
	dead bool
}

// value is what the portfolio is worth, zero once it has stopped.
func (t *track) value() float64 {
	if t.dead {
		return 0
	}
	var sum float64
	for _, x := range t.v {
		sum += x
	}
	return sum
}

// newTracks lists the funded portfolios in the order Funded's fields are
// filled from.
func newTracks() []track {
	return []track{
		{momentum: true},
		{qqq: strategy.CoreNasdaq},
		{qqq: 0.5},
		{follow: strategy.CPIGuided, momentum: true},
		{follow: strategy.WeeklyRatio, momentum: true},
		{follow: strategy.CPIGuided, qqq: strategy.CoreNasdaq},
		{follow: strategy.CPIGuided, qqq: 0.5},
	}
}

func (s *state) modelOf(t *track) strategy.Model {
	if t.follow != "" {
		return t.follow
	}
	return s.active
}

// want is the target a funded portfolio should hold now: its model's
// adopted target with the stock allocation divided its own way.
func (s *state) want(t *track) wide {
	m := s.target(s.modelOf(t))
	var w wide
	copy(w[:], m[:])
	stocks := m[0] + m[1]
	if !t.momentum {
		w[1] = t.qqq * stocks
		w[0] = stocks - w[1]
		return w
	}
	w[1] = strategy.CoreNasdaq * stocks
	w[0] = strategy.CoreBroad * stocks
	i, ok := slot[s.winner]
	if !ok {
		i = 0 // no winner yet: the sleeve stays in VTI, which is 70/30
	}
	w[i] += strategy.SleeveShare * stocks
	return w
}

// fund advances the funded portfolios through a session's open and close.
// A trade at the open needs the opening prices of VTI, QQQ and GLD, which
// the observation log carries; with them on file it is made there, and
// otherwise at the session's close. The other funds have no opening price
// in the log and are traded at their previous close.
func (s *state) fund(o Obs, r role, gross, toOpen Vec) {
	opens := o.Open[0] > 0 && o.Open[1] > 0 && o.Open[2] > 0
	// The session's growth for all eight funds. A sleeve fund's is unknown
	// (NaN) without its close today and at the session before.
	var g, to wide
	copy(g[:], gross[:])
	copy(to[:], toOpen[:])
	for j := range SleeveFunds {
		g[5+j], to[5+j] = math.NaN(), 1
		if c, p := o.SleeveClose[j], s.sleevePrev[j]; c > 0 && p > 0 {
			if q := (c + o.SleeveDiv[j]) / p; q > 0.50 && q < 1.80 {
				g[5+j] = q
			}
		}
	}
	if s.funded == 0 {
		if s.fundFrom == 0 || o.Date < s.fundFrom {
			return
		}
		// Begin from cash at the target each would be given today.
		s.funded = o.Date
		s.tracks = newTracks()
		for i := range s.tracks {
			t := &s.tracks[i]
			t.held = s.want(t)
			for j := range t.v {
				t.v[j] = FundedBase * t.held[j]
				if opens && t.v[j] != 0 {
					t.v[j] *= g[j] / to[j]
				}
			}
		}
		return
	}
	for i := range s.tracks {
		t := &s.tracks[i]
		if t.dead {
			continue
		}
		w := s.want(t)
		switch {
		case !r.first || !differ(w[:], t.held[:]):
			earnWide(&t.v, g)
		case opens:
			for j := range t.v {
				t.v[j] *= to[j]
			}
			rebalanceTo(t.v[:], w[:])
			for j := range t.v {
				if t.v[j] != 0 {
					t.v[j] *= g[j] / to[j]
				}
			}
			t.held = w
		default:
			earnWide(&t.v, g)
			rebalanceTo(t.v[:], w[:])
			t.held = w
		}
	}
}

// earnWide marks a funded portfolio through a session. A fund it does not
// hold needs no price.
func earnWide(v *wide, g wide) {
	for j := range v {
		if v[j] != 0 {
			v[j] *= g[j]
		}
	}
}

// settle closes a session for the portfolios that hold the sleeve: any
// whose value is no longer a number held a fund with no price and stops
// here, and the sleeve funds' closes are kept for the next session.
func (s *state) settle(o Obs) {
	for i := range s.tracks {
		t := &s.tracks[i]
		if t.dead || !math.IsNaN(t.value()) {
			continue
		}
		t.dead = true
		if s.sleeveHalt == nil {
			name := "its momentum fund"
			for j, f := range SleeveFunds {
				if t.held[5+j] > 0 {
					name = f
				}
			}
			s.sleeveHalt = &Halt{Date: o.Date, Reason: "the paper portfolios that hold the momentum sleeve stop here: " + name + " has no usable close on file for this session or the one before"}
		}
	}
	s.sleevePrev = o.SleeveClose
}

// earn marks positions through a session.
func earn(v, gross Vec) Vec {
	for i := range v {
		v[i] *= gross[i]
	}
	return v
}

// tradeAtOpen marks positions to the open, resets them to a target there,
// and lets the new positions earn the rest of the session (page 24).
func tradeAtOpen(v, target, gross, toOpen Vec) Vec {
	for i := range v {
		v[i] *= toOpen[i]
	}
	v = rebalance(v, target)
	for i := range v {
		v[i] *= gross[i] / toOpen[i]
	}
	return v
}

func (s *state) target(m strategy.Model) Vec {
	if m == strategy.CPIGuided {
		return s.t2
	}
	return s.t4
}

// week computes WeeklyRatio's reading from the forty weeks on hand, the
// latest of which is this one.
func (s *state) week(d day.Day, ratio, vti float64) Week {
	var vs, ts []float64
	for _, w := range s.weeks {
		vs = append(vs, w[0])
		ts = append(ts, w[1])
	}
	w := Week{Date: d, Ratio: ratio, VTI: vti, VTIAvg: mean(vs), TLT: s.tlt, TLTAvg: mean(ts)}
	w.Weak = vti < w.VTIAvg
	w.BondsQualify = s.tlt >= w.TLTAvg
	s.flags, s.wt = weekly(ratio, s.flags, w.Weak, w.BondsQualify)
	w.Flags = s.flags
	w.Signal = s.wt.Weights()
	w.Invest = strategy.Invest(w.Signal, s.winner)
	return w
}

// Replay applies the observations after the snapshot, in date order, up to
// and including through, and reports where the simulations stand.
//
// cpi is unadjusted CPI-U by month ("2026-12"), added to the snapshot's own
// and taking precedence over it. Observations on or before the snapshot's
// date, after through, or on a day the exchange is closed are ignored. A
// session with no observation is skipped unless it has to be recorded (a
// week's or month's last session, a month's first, or an ex-date), and then
// the replay stops there.
func Replay(seed Seed, obs []Obs, cpi map[string]float64, through day.Day, opt Options) Result {
	s := &state{
		prev: seed.Closes, a: seed.V2, b: seed.V4,
		t2: seed.Adopted2, t4: seed.Adopted4, wt: seed.W4, held2: seed.Adopted2,
		weeks:  append([][2]float64(nil), seed.Weeks...),
		flags:  seed.Flags,
		tlt:    seed.TLT,
		ratios: append([]float64(nil), seed.Ratios...),
		vals:   append([]MonthValue(nil), seed.Vals...),
		active: modelOf(seed.Active), next: modelOf(seed.Active),
		lastWeek: seed.Date, lastProcessed: seed.Date,
		exDates: map[day.Day]bool{}, cpi: map[string]float64{},
		fundFrom: opt.Funded,
		all:      opt.Sleeve, changes: opt.Sleeve,
	}
	for _, d := range seed.ExDates {
		s.exDates[d] = true
	}
	for k, v := range seed.CPI {
		s.cpi[k] = v
	}
	for k, v := range cpi {
		if v > 0 {
			s.cpi[k] = v
		}
	}
	byDate := map[day.Day]Obs{}
	for _, o := range obs {
		byDate[o.Date] = o
		// A distribution makes its session one that has to be recorded.
		for _, v := range o.Div {
			if v > 0 {
				s.exDates[o.Date] = true
			}
		}
	}

	res := Result{Seeded: seed.Date, Marks: []Mark{}, Cycles: []Cycle{}}
	// The snapshot's own evidence: its weekly reading, and the month-end
	// before it with the selection that was then in force.
	res.Weeks = []Week{seedWeek(seed)}
	s.step(seed.Date, &res)
	retCPI, retWeekly, gap := compare(s.vals)
	last := s.vals[len(s.vals)-1]
	if y, m, err := parseMonth(last.Month); err == nil {
		close := market.MonthClose(day.Of(y, m, 1))
		res.MonthEnds = []MonthEnd{{
			Date: close, Effective: market.Next(close), Action: Hold,
			Previous: s.active, Model: s.active,
			Target: s.target(s.active).Weights(), Invest: strategy.Invest(s.target(s.active).Weights(), winnerAt(s.all, market.Next(close), false)),
			Winner:    winnerAt(s.all, market.Next(close), false),
			CPIGuided: last.CPIGuided, WeeklyRatio: last.WeeklyRatio,
			RetCPIGuided: retCPI, RetWeeklyRatio: retWeekly, Gap: gap, Borderline: borderline(gap),
			Ratio: s.ratios[len(s.ratios)-1], Mean: mean(s.ratios),
			StockTarget: pct(2 * s.t2[0]), FromSeed: true,
		}}
	}

	for d := market.Next(seed.Date); d <= through; d = market.Next(d) {
		r := roleOf(d)
		o, have := byDate[d]
		why := s.due(d, r)
		if !have {
			if len(why) == 0 {
				continue
			}
			res.Halt = &Halt{Date: d, Reason: "no closes are on file for this session, which must be recorded (" + describe(why) + ")"}
			break
		}
		if msg := s.check(o, r); msg != "" {
			if len(o.Missing) > 0 && len(why) == 0 {
				continue // an incomplete row on a day that need not be recorded
			}
			res.Halt = &Halt{Date: d, Reason: msg}
			break
		}
		s.apply(o, r, &res)
	}

	res.Through = s.lastProcessed
	res.CPIGuided, res.WeeklyRatio = s.a.Sum(), s.b.Sum()
	res.Active, res.Next = s.active, s.next
	res.StockTarget = pct(2 * s.t2[0])
	res.CPIGuidedTarget, res.WeeklyRatioTarget = s.t2.Weights(), s.t4.Weights()
	if n := len(s.all); n > 0 {
		res.Winner = s.all[n-1].Winner
	}
	res.CPIGuidedInvest, res.WeeklyRatioInvest = strategy.Invest(res.CPIGuidedTarget, res.Winner), strategy.Invest(res.WeeklyRatioTarget, res.Winner)
	res.Funded = s.funded
	res.SleeveHalt = s.sleeveHalt
	res.CPIGuidedHeld, res.WeeklyRatioHeld = s.a.Shares(), s.b.Shares()
	res.OpenTrade = s.open2
	res.Week = res.Weeks[len(res.Weeks)-1]
	res.Months = s.vals
	if me := s.lastMonthEnd; me != nil && me.Effective > res.Through {
		p := *me
		res.Pending = &p
	}

	// What comes next.
	var nextWeek day.Day
	monthEndFirst := false // a month-end falls before the next review
	for d := market.Next(res.Through); ; d = market.Next(d) {
		r := roleOf(d)
		if res.Need.Date.IsZero() {
			if why := s.due(d, r); len(why) > 0 {
				res.Need = Need{Date: d, Why: why, Opens: r.first && s.open2}
				if r.month {
					res.Need.CPIMonth = monthBefore(d, 1)
					res.Need.CPIHave = s.cpi[res.Need.CPIMonth] > 0
				}
			}
		}
		if nextWeek.IsZero() && r.week {
			nextWeek = d
		}
		if r.month && !r.cycle {
			monthEndFirst = true
		}
		if r.cycle {
			res.NextCycle = d
			break
		}
	}
	if nextWeek == res.NextCycle {
		// The week before the eligible one is complete, so its signal is the
		// one the review will use. A month-end still ahead of the review can
		// change which model the strategy follows by then.
		rd := Ready{Date: res.NextCycle, Signal: s.lastWeek, Changed: different(s.wt, s.t4), Target: s.wt.Weights(), Invest: strategy.Invest(s.wt.Weights(), winnerAt(s.all, res.NextCycle, true))}
		if !monthEndFirst {
			rd.Model = s.next
		}
		res.Ready = &rd
	}
	return res
}

func describe(why []string) string {
	names := map[string]string{
		"week": "the week's last close", "month-end": "the month's last close",
		"month-open": "the month's first session", "ex-date": "a distribution's ex-date",
	}
	out := make([]string, len(why))
	for i, w := range why {
		out[i] = names[w]
	}
	return strings.Join(out, ", ")
}

func parseMonth(key string) (int, time.Month, error) {
	d, err := day.Parse(key + "-01")
	if err != nil {
		return 0, 0, err
	}
	y, m, _ := d.Date()
	return y, m, nil
}

// seedWeek is the weekly reading the snapshot was taken at.
func seedWeek(seed Seed) Week {
	var vs, ts []float64
	for _, w := range seed.Weeks {
		vs = append(vs, w[0])
		ts = append(ts, w[1])
	}
	w := Week{
		Date: seed.Date, Ratio: seed.Closes[0] / seed.Closes[2], Flags: seed.Flags,
		VTI: seed.Closes[0], VTIAvg: mean(vs), TLT: seed.TLT, TLTAvg: mean(ts),
		Signal: seed.W4.Weights(), Invest: strategy.Invest(seed.W4.Weights(), ""),
	}
	w.Weak = w.VTI < w.VTIAvg
	w.BondsQualify = w.TLT >= w.TLTAvg
	return w
}
