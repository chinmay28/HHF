package strategy

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/dec"
)

func dd(s string) day.Day { return day.MustParse(s) }
func n(s string) dec.D    { return dec.MustParse(s) }

func within(got, want, tol float64) bool { return math.Abs(got-want) <= tol }

// Page 6: November 30, 2026, step by step.
func TestCPIGuidedNovemberReading(t *testing.T) {
	r := CPIGuidedTarget(CPIGuidedInputs{
		Ratio:     361.08 / 332.15,
		Mean:      0.9193,
		Inflation: 3.737685,
		Prior:     75.904,
	})
	if r.Trend != 25 {
		t.Errorf("trend = %v, want +25 (1.0871 > 0.9193)", r.Trend)
	}
	if !within(r.Target, 71.895, 0.0005) {
		t.Errorf("target = %.4f, want 71.895", r.Target)
	}
	if !within(r.Change, 4.009, 0.0005) {
		t.Errorf("change = %.4f, want 4.009", r.Change)
	}
	if r.Changed || r.Adopted != 75.904 {
		t.Errorf("a 4-point change should retain the October target: %+v", r)
	}
	if !within(361.08/332.15, 1.0871, 0.00005) {
		t.Error("the guide's ratio does not reproduce")
	}
}

func TestCPIGuidedRule(t *testing.T) {
	// An exact tie between R and M is a downtrend.
	if r := CPIGuidedTarget(CPIGuidedInputs{Ratio: 1, Mean: 1, Inflation: 3, Prior: 60}); r.Trend != -25 || r.Raw != 45 {
		t.Errorf("tie: %+v", r)
	}
	// The target is limited to 50–100.
	if r := CPIGuidedTarget(CPIGuidedInputs{Ratio: 1, Mean: 1, Inflation: 3, Prior: 60}); r.Target != 50 {
		t.Errorf("floor: %+v", r)
	}
	if r := CPIGuidedTarget(CPIGuidedInputs{Ratio: 0.5, Mean: 0.4, Inflation: 0, Prior: 60}); r.Target != 100 {
		t.Errorf("ceiling: %+v", r)
	}
	// A change of exactly 10 points is adopted; 9.99 is not.
	in := CPIGuidedInputs{Ratio: 1, Mean: 0.9, Inflation: 3, Prior: 85} // raw 95
	if r := CPIGuidedTarget(in); !r.Changed || r.Adopted != 95 || r.Weights != (Weights{VTI: 47.5, QQQ: 47.5, GLD: 5}) {
		t.Errorf("10-point change: %+v", r)
	}
	in.Prior = 85.01
	if r := CPIGuidedTarget(in); r.Changed || r.Adopted != 85.01 {
		t.Errorf("9.99-point change: %+v", r)
	}
	// With no adopted target yet, the reading is adopted outright.
	in.Prior = 0
	if r := CPIGuidedTarget(in); !r.Changed || r.Adopted != 95 {
		t.Errorf("first reading: %+v", r)
	}
}

// Page 9: December's CPI check.
func TestInflation(t *testing.T) {
	if got := Inflation(336.040, 324.122); !within(got, 3.67701, 0.000005) {
		t.Errorf("inflation = %.6f, want 3.67701", got)
	}
}

func TestGoldFlags(t *testing.T) {
	var off Flags
	// Page 7: a ratio of 1.100 can leave all five off or keep steps 1 and 2 on.
	if got := off.Update(1.100); got.Count() != 0 {
		t.Errorf("1.100 from all off = %v", got)
	}
	on := Flags{true, true, true, true, true}
	if got := on.Update(1.100); got != (Flags{true, true, false, false, false}) {
		t.Errorf("1.100 from all on = %v", got)
	}
	// Thresholds are inclusive on both sides.
	if got := off.Update(1.150); got != (Flags{true}) {
		t.Errorf("1.150 turns step 1 on: %v", got)
	}
	if got := (Flags{true}).Update(1.050); got.Count() != 0 {
		t.Errorf("1.050 turns step 1 off: %v", got)
	}
	if got := (Flags{true}).Update(1.0501); got.Count() != 1 {
		t.Errorf("just above the off level keeps the step: %v", got)
	}
	if got := off.Update(1.30); got.Count() != 5 {
		t.Errorf("1.30 turns everything on: %v", got)
	}
	// A week-by-week walk up and back down shows the memory.
	f := off
	for _, c := range []struct {
		ratio float64
		count int
	}{{1.16, 1}, {1.12, 1}, {1.21, 3}, {1.12, 3}, {1.08, 2}, {1.06, 1}, {1.04, 0}} {
		f = f.Update(c.ratio)
		if f.Count() != c.count {
			t.Errorf("after %.2f: %d steps on, want %d", c.ratio, f.Count(), c.count)
		}
	}
}

func TestWeeklyRatioTarget(t *testing.T) {
	all := Flags{true, true, true, true, true}
	cases := []struct {
		name         string
		flags        Flags
		weak, bonds  bool
		want         Weights
		firstPurchas bool
	}{
		// Page 7's two examples.
		{"all on, weak", all, true, false, Weights{VTI: 22.5, QQQ: 22.5, GLD: 50, BOXX: 5}, false},
		{"all off, strong", Flags{}, false, true, Weights{VTI: 50, QQQ: 50}, false},
		// Page 9: the December 18 target.
		{"all off, weak, bonds below average", Flags{}, true, false, Weights{VTI: 45, QQQ: 45, GLD: 5, BOXX: 5}, true},
		{"all off, weak, bonds qualify", Flags{}, true, true, Weights{VTI: 45, QQQ: 45, GLD: 5, TLT: 5}, false},
		{"two on, strong", Flags{true, true}, false, false, Weights{VTI: 40, QQQ: 40, GLD: 20}, false},
		{"two on, weak", Flags{true, true}, true, true, Weights{VTI: 37.5, QQQ: 37.5, GLD: 20, TLT: 5}, false},
	}
	for _, c := range cases {
		got := WeeklyRatioTarget(c.flags, c.weak, c.bonds)
		if got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
		if msg := got.CheckModel(); msg != "" {
			t.Errorf("%s: %s", c.name, msg)
		}
		if msg := Invest(got, "QUAL").Check(); msg != "" {
			t.Errorf("%s, invested: %s", c.name, msg)
		}
	}
}

func TestTrends(t *testing.T) {
	flat := make([]float64, 40)
	for i := range flat {
		flat[i] = 100
	}
	// Equal to the average: stocks are not weak (the test is strict), and
	// bonds qualify (at or above).
	if weak, ok := StocksWeak(flat); !ok || weak {
		t.Errorf("flat stocks: weak=%v ok=%v", weak, ok)
	}
	if q, ok := BondsQualify(flat); !ok || !q {
		t.Errorf("flat bonds: qualify=%v ok=%v", q, ok)
	}
	down := append(append([]float64{}, flat[:39]...), 99)
	if weak, _ := StocksWeak(down); !weak {
		t.Error("a close below the average is weak")
	}
	if q, _ := BondsQualify(down); q {
		t.Error("a level below the average does not qualify")
	}
	// Page 9: TLT's index at 100 against a 40-week mean of 101.3345.
	if _, ok := StocksWeak(flat[:39]); ok {
		t.Error("39 weeks is not enough")
	}
	// Only the last 40 count.
	long := append([]float64{1e9}, flat...)
	if weak, ok := StocksWeak(long); !ok || weak {
		t.Error("an older value leaked into the average")
	}
}

func TestWeightsCheck(t *testing.T) {
	bad := map[string]Weights{
		"sum":      {VTI: 45, QQQ: 45, GLD: 5},
		"unequal":  {VTI: 50, QQQ: 40, GLD: 10},
		"both":     {VTI: 42.5, QQQ: 42.5, GLD: 5, TLT: 5, BOXX: 5},
		"negative": {VTI: 55, QQQ: 55, GLD: -10},
	}
	for name, w := range bad {
		if w.CheckModel() == "" {
			t.Errorf("%s: %+v passed", name, w)
		}
	}
	if msg := SplitStocks(75.9038).CheckModel(); msg != "" {
		t.Errorf("CPIGuided split: %s", msg)
	}
	// Unequal stock weights are wrong for a model's own target and right
	// for the investment portfolio's, and the reverse.
	model, invest := Weights{VTI: 45, QQQ: 45, GLD: 5, BOXX: 5}, Ticket{VTI: 27, QQQM: 63, GLDM: 5, BOXX: 5}
	if model.Check() != "" {
		t.Error("a sound target failed the checks every target must pass")
	}
	if (Ticket{VTI: 45, QQQM: 45, GLDM: 5, BOXX: 5}).Check() == "" || (Weights{VTI: 27, QQQ: 63, GLD: 5, BOXX: 5}).CheckModel() == "" {
		t.Error("a target passed the other kind's check")
	}
	if msg := invest.Check(); msg != "" {
		t.Errorf("an investment target: %s", msg)
	}
	if (Ticket{VTI: 27, QQQM: 63, GLDM: 5, TLT: 5, BOXX: 5}).Check() == "" {
		t.Error("an investment target holding both TLT and BOXX passed")
	}
	if got := SplitStocks(70); got != (Weights{VTI: 35, QQQ: 35, GLD: 30}) {
		t.Errorf("page 2's 70%% example: %+v", got)
	}
	w := Weights{VTI: 45, QQQ: 45, GLD: 5, BOXX: 5}
	if w.Stocks() != 90 || w.Of("BOXX") != 5 || w.Of("SPY") != 0 {
		t.Errorf("accessors: %+v", w)
	}
}

// Page 5: the November 30, 2026 worked example.
func TestGapWorkedExample(t *testing.T) {
	rv, rq, gap := Gap(105.979665, 100, 107.539493, 100)
	if !within(rv, 0.05979665, 1e-9) || !within(rq, 0.07539493, 1e-9) {
		t.Errorf("returns = %v, %v", rv, rq)
	}
	if !within(gap, -1.5598, 0.00005) {
		t.Errorf("gap = %.6f, want -1.5598", gap)
	}
	if got := Select(CPIGuided, gap); got != WeeklyRatio {
		t.Errorf("selected %s", got)
	}
}

func TestSelect(t *testing.T) {
	cases := []struct {
		prior Model
		gap   float64
		want  Model
	}{
		{WeeklyRatio, 1.9586, CPIGuided},  // Oct 2007
		{CPIGuided, -2.2506, WeeklyRatio}, // Aug 2012
		{WeeklyRatio, 1.0393, CPIGuided},  // Jan 2015
		{CPIGuided, -1.0476, WeeklyRatio}, // Jan 2017
		{WeeklyRatio, 1.1913, CPIGuided},  // Jul 2018
		{CPIGuided, -6.5012, WeeklyRatio}, // Dec 2018
		// Page 18's two close calls, under each data set.
		{WeeklyRatio, 0.9587, WeeklyRatio},
		{WeeklyRatio, 1.0024, CPIGuided},
		{CPIGuided, -0.9813, CPIGuided},
		{CPIGuided, -1.0006, WeeklyRatio},
		// Exactly one point keeps the prior selection, either way.
		{WeeklyRatio, 1.0, WeeklyRatio},
		{CPIGuided, -1.0, CPIGuided},
		{CPIGuided, 0, CPIGuided},
		{"", 0.5, ""}, // nothing in force and no lead: still nothing
	}
	for _, c := range cases {
		if got := Select(c.prior, c.gap); got != c.want {
			t.Errorf("Select(%s, %+.4f) = %s, want %s", c.prior, c.gap, got, c.want)
		}
	}
}

// Page 8: the whole 2027 calendar.
func TestGuideCalendar2027(t *testing.T) {
	rows := []struct{ signal, close string }{
		{"2027-01-15", "2027-01-22"},
		{"2027-02-12", "2027-02-19"},
		{"2027-03-12", "2027-03-19"},
		{"2027-04-09", "2027-04-16"},
		{"2027-05-07", "2027-05-14"},
		{"2027-06-04", "2027-06-11"},
		{"2027-07-02", "2027-07-09"},
		{"2027-07-30", "2027-08-06"},
		{"2027-08-27", "2027-09-03"},
		{"2027-09-24", "2027-10-01"},
		{"2027-10-22", "2027-10-29"},
		{"2027-11-19", "2027-11-26"},
		{"2027-12-17", "2027-12-23"}, // the Friday is the Christmas holiday
	}
	got := Cycles(dd("2027-01-01"), dd("2027-12-31"))
	if len(got) != len(rows) {
		t.Fatalf("%d cycles in 2027, want %d: %+v", len(got), len(rows), got)
	}
	for i, r := range rows {
		if got[i].Signal != dd(r.signal) || got[i].Close != dd(r.close) {
			t.Errorf("cycle %d = signal %v close %v, want %s and %s", i+1, got[i].Signal, got[i].Close, r.signal, r.close)
		}
	}
	if !got[11].Early {
		t.Error("November 26 closes early")
	}
	if got[12].Label != dd("2027-12-24") {
		t.Errorf("the last cycle is labeled %v, want the calendar Friday", got[12].Label)
	}

	// Page 4: December 24, 2026 is an eligible close on the December 18 signal.
	c := NextCycle(dd("2026-12-21"))
	if c.Close != dd("2026-12-24") || c.Signal != dd("2026-12-18") || !c.Early {
		t.Errorf("December 2026 cycle = %+v", c)
	}
	// The day after an eligible close, the next one is four weeks on.
	if c := NextCycle(dd("2027-01-23")); c.Close != dd("2027-02-19") {
		t.Errorf("next after Jan 22 = %+v", c)
	}
	if !IsEligibleWeek(dd("2027-01-19")) || IsEligibleWeek(dd("2027-01-29")) {
		t.Error("IsEligibleWeek")
	}
}

func TestMonthEnds(t *testing.T) {
	m := NextMonthEnd(dd("2026-12-22"))
	if m.Close != dd("2026-12-31") || m.NextOpen != dd("2027-01-04") {
		t.Errorf("December 2026 = %+v", m)
	}
	// On the month-end itself it is still this month's.
	if m := NextMonthEnd(dd("2027-01-29")); m.Close != dd("2027-01-29") {
		t.Errorf("on the day = %+v", m)
	}
	// After it (the 30th and 31st are a weekend), it is next month's.
	if m := NextMonthEnd(dd("2027-01-30")); m.Close != dd("2027-02-26") {
		t.Errorf("after the last session = %+v", m)
	}
}

// Page 8: October 29, 2027 is both an eligible close and the month-end, and
// the close is processed first.
func TestEventsOrder(t *testing.T) {
	ev := Events(dd("2027-10-22"), dd("2027-11-01"))
	var got []string
	for _, e := range ev {
		got = append(got, e.Date.String()+" "+e.Kind)
	}
	want := []string{
		"2027-10-22 signal",
		"2027-10-29 cycle",
		"2027-10-29 month-end",
		"2027-11-01 open",
	}
	if len(got) != len(want) {
		t.Fatalf("events = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d = %s, want %s", i, got[i], want[i])
		}
	}
	// The range is inclusive at both ends and holds nothing else.
	if ev := Events(dd("2027-01-04"), dd("2027-01-04")); len(ev) != 1 || ev[0].Kind != "open" {
		t.Errorf("January 4 = %+v", ev)
	}
}

// Page 4's two first purchases from $10,000, and page 10's from $20,000.
func TestRebalanceFirstPurchases(t *testing.T) {
	weekly := Invest(Weights{VTI: 45, QQQ: 45, GLD: 5, BOXX: 5}, "")
	p := Rebalance(nil, n("10000"), weekly, 0)
	want := map[string]string{"VTI": "2700", "QQQM": "6300", "GLDM": "500", "BOXX": "500"}
	if len(p.Orders) != 4 {
		t.Fatalf("orders = %+v (TLT has a zero target and no holding: skip it)", p.Orders)
	}
	for _, o := range p.Orders {
		if o.Delta != n(want[o.Symbol]) || o.Current != 0 {
			t.Errorf("%s: buy %v, want %s", o.Symbol, o.Delta, want[o.Symbol])
		}
	}
	if p.Buys != n("10000") || p.Sells != 0 || p.CashAfter != 0 {
		t.Errorf("totals = %+v", p)
	}

	// CPIGuided at its 75.9038% stock target. The three round to a cent
	// more than $10,000, and gold absorbs it.
	p = Rebalance(nil, n("10000"), Invest(SplitStocks(75.90383447734932), ""), 0)
	want = map[string]string{"VTI": "2277.12", "QQQM": "5313.27", "GLDM": "2409.61"}
	if len(p.Orders) != 3 {
		t.Fatalf("CPIGuided orders = %+v", p.Orders)
	}
	for _, o := range p.Orders {
		if o.Delta != n(want[o.Symbol]) {
			t.Errorf("CPIGuided %s: buy %v, want %s", o.Symbol, o.Delta, want[o.Symbol])
		}
	}
	if p.Buys != n("10000") || p.CashAfter != 0 {
		t.Errorf("CPIGuided totals = %+v", p)
	}

	p = Rebalance(nil, n("20000"), weekly, 0)
	want = map[string]string{"VTI": "5400", "QQQM": "12600", "GLDM": "1000", "BOXX": "1000"}
	for _, o := range p.Orders {
		if o.Target != n(want[o.Symbol]) {
			t.Errorf("$20,000 %s: %v, want %s", o.Symbol, o.Target, want[o.Symbol])
		}
	}
}

func TestRebalanceNeverOverspends(t *testing.T) {
	// Two 50% targets of $148,396.81 each round up to $74,198.41, a cent
	// more than there is. The largest target gives the cent back.
	holdings := map[string]dec.D{"VTI": n("76065.75"), "QQQM": n("72321.06")}
	p := Rebalance(holdings, n("10"), Ticket{VTI: 50, QQQM: 50}, 0)
	var sum dec.D
	for _, o := range p.Orders {
		sum += o.Target
	}
	if sum != p.Investable || p.CashAfter != 0 {
		t.Errorf("targets add up to %v of %v, cash after %v", sum, p.Investable, p.CashAfter)
	}
	if p.Orders[0].Target != n("74198.40") || p.Orders[1].Target != n("74198.41") {
		t.Errorf("targets = %v and %v", p.Orders[0].Target, p.Orders[1].Target)
	}
	if p.Sells+n("10") != p.Buys {
		t.Errorf("buys %v should be sells %v plus the $10 of cash", p.Buys, p.Sells)
	}
}

func TestRebalanceExistingPortfolio(t *testing.T) {
	// Page 10: gold worth $1,250 against a $1,000 target is a $250 sale.
	holdings := map[string]dec.D{
		"VTI": n("5300"), "QQQM": n("12450"), "GLDM": n("1250"), "BOXX": n("1000"),
	}
	p := Rebalance(holdings, 0, Ticket{VTI: 27, QQQM: 63, GLDM: 5, BOXX: 5}, 0)
	by := map[string]Order{}
	for _, o := range p.Orders {
		by[o.Symbol] = o
	}
	if by["GLDM"].Delta != n("-250") {
		t.Errorf("gold order = %+v", by["GLDM"])
	}
	if by["VTI"].Delta != n("100") || by["QQQM"].Delta != n("150") || by["BOXX"].Delta != 0 {
		t.Errorf("orders = %+v", p.Orders)
	}
	if p.Buys != p.Sells || p.CashAfter != 0 {
		t.Errorf("a rebalance of a fully invested account nets to zero: %+v", p)
	}

	// A reserve stays in cash, and a holding outside the target is sold.
	holdings = map[string]dec.D{"VTI": n("5000"), "SPY": n("1000")}
	p = Rebalance(holdings, n("4100"), Ticket{VTI: 50, QQQM: 50}, n("100"))
	if p.Investable != n("10000") || p.CashAfter != n("100") {
		t.Errorf("reserve: %+v", p)
	}
	last := p.Orders[len(p.Orders)-1]
	if last.Symbol != "SPY" || last.Delta != n("-1000") || last.Target != 0 {
		t.Errorf("outside holding = %+v", last)
	}

	// A switch to CPIGuided drops BOXX: it is held, so it gets a sell line.
	holdings = map[string]dec.D{"VTI": n("4500"), "QQQM": n("4500"), "GLDM": n("500"), "BOXX": n("500")}
	p = Rebalance(holdings, 0, Invest(SplitStocks(80), ""), 0)
	if len(p.Orders) != 4 || p.Orders[3].Symbol != "BOXX" || p.Orders[3].Delta != n("-500") {
		t.Errorf("switch = %+v", p.Orders)
	}
}

// The investment portfolio's targets, from the guide's own examples.
func TestInvest(t *testing.T) {
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	weekly := Weights{VTI: 45, QQQ: 45, GLD: 5, BOXX: 5}
	cases := []struct {
		name   string
		model  Weights
		winner string
		want   Ticket
	}{
		// Page 2: 80% equity and 20% gold. SOXX wins: 56% QQQM, 4% VTI,
		// 20% SOXX. VTI wins: 56% QQQM, 24% VTI.
		{"80% stocks, SOXX", SplitStocks(80), "SOXX", Ticket{VTI: 4, QQQM: 56, SOXX: 20, GLDM: 20}},
		{"80% stocks, VTI", SplitStocks(80), "VTI", Ticket{VTI: 24, QQQM: 56, GLDM: 20}},
		// Pages 1 and 4: the December 24 target, with QUAL the winner.
		{"December 24", weekly, "QUAL", Ticket{VTI: 4.5, QQQM: 63, QUAL: 22.5, GLDM: 5, BOXX: 5}},
		// Page 8: at 90% equity, 5% GLDM and 5% BOXX.
		{"90% stocks, QQQM", weekly, "QQQM", Ticket{VTI: 4.5, QQQM: 85.5, GLDM: 5, BOXX: 5}},
		{"90% stocks, VTI", weekly, "VTI", Ticket{VTI: 27, QQQM: 63, GLDM: 5, BOXX: 5}},
		{"90% stocks, XLK", weekly, "XLK", Ticket{VTI: 4.5, QQQM: 63, XLK: 22.5, GLDM: 5, BOXX: 5}},
		// Page 21: full equity from CPIGuided.
		{"all stocks, QQQM", SplitStocks(100), "QQQM", Ticket{VTI: 5, QQQM: 95}},
		{"all stocks, VTI", SplitStocks(100), "VTI", Ticket{VTI: 30, QQQM: 70}},
		{"all stocks, QUAL", SplitStocks(100), "QUAL", Ticket{VTI: 5, QQQM: 70, QUAL: 25}},
		// Page 7: all five flags on and stocks weak is 45% equity.
		{"45% stocks, SOXX", Weights{VTI: 22.5, QQQ: 22.5, GLD: 50, TLT: 5}, "SOXX", Ticket{VTI: 2.25, QQQM: 31.5, SOXX: 11.25, GLDM: 50, TLT: 5}},
		{"all gold and defense", Weights{GLD: 95, BOXX: 5}, "SOXX", Ticket{GLDM: 95, BOXX: 5}},
		// Before the sleeve began there was no winner, and the mix was
		// 70/30: the December 22 target.
		{"no winner", weekly, "", Ticket{VTI: 27, QQQM: 63, GLDM: 5, BOXX: 5}},
		// A reference fund or a stranger is not a winner either.
		{"QQQ is not traded", weekly, "QQQ", Ticket{VTI: 27, QQQM: 63, GLDM: 5, BOXX: 5}},
	}
	for _, c := range cases {
		got := Invest(c.model, c.winner)
		if got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
		if msg := got.Check(); msg != "" {
			t.Errorf("%s: %s", c.name, msg)
		}
		if !near(got.Stocks(), c.model.Stocks()) || got.GLDM != c.model.GLD || got.TLT != c.model.TLT || got.BOXX != c.model.BOXX {
			t.Errorf("%s: only the split of the stock allocation may change: %+v from %+v", c.name, got, c.model)
		}
		if w, ok := got.Winner(); !ok || (got.Stocks() > 0 && IsCandidate(c.winner) && w != c.winner) {
			t.Errorf("%s: the ticket's winner reads as %q, %v", c.name, w, ok)
		}
	}
	// CPIGuided's 75.9038% stock target keeps its full precision.
	got := Invest(SplitStocks(75.90383447734932), "QUAL")
	if !near(got.QQQM, 0.70*75.90383447734932) || !near(got.VTI, 0.05*75.90383447734932) || !near(got.QUAL, 0.25*75.90383447734932) || !near(got.Sum(), 100) {
		t.Errorf("CPIGuided in December: %+v", got)
	}
	// The stock mix is part of the audit: two extra funds, the old 50/50
	// and a sleeve of the wrong size all fail.
	for name, bad := range map[string]Ticket{
		"two winners":  {VTI: 4.5, QQQM: 63, SOXX: 11.25, QUAL: 11.25, GLDM: 5, BOXX: 5},
		"equal stocks": {VTI: 45, QQQM: 45, GLDM: 5, BOXX: 5},
		"small sleeve": {VTI: 4.5, QQQM: 75.5, QUAL: 10, GLDM: 5, BOXX: 5},
		"both defense": {VTI: 4.5, QQQM: 63, QUAL: 22.5, TLT: 5, BOXX: 5},
		"over 100":     {VTI: 5, QQQM: 70, QUAL: 25, GLDM: 5},
	} {
		if bad.Check() == "" {
			t.Errorf("%s passed the audit: %+v", name, bad)
		}
	}
	// A model's own target is the same division at one half.
	if w := (Weights{VTI: 27, QQQ: 63, GLD: 10}); w.WithNasdaq(0.5) != SplitStocks(90) {
		t.Errorf("WithNasdaq(0.5) = %+v", w.WithNasdaq(0.5))
	}
	// The calculator reports both, with the winner it is given.
	r := CPIGuidedTarget(CPIGuidedInputs{Ratio: 1.0871, Mean: 0.9193, Inflation: 3.737685, Prior: 75.904, Winner: "QUAL"})
	if r.Changed || r.Weights != SplitStocks(75.904) || r.Invest != Invest(SplitStocks(75.904), "QUAL") || r.Invest.QUAL == 0 {
		t.Errorf("November's reading: %+v", r)
	}
}

// The ranking: 126 compounded daily total returns, the best of five, ties
// in the guide's fixed order (page 8).
func TestMomentum(t *testing.T) {
	// The December 23, 2026 ranking, as the guide prints it (page 4).
	got, err := Rank(map[string]float64{"QUAL": 0.021045, "VTI": 0.003398, "QQQ": -0.052001, "XLK": -0.093829, "SOXX": -0.311688})
	if err != nil {
		t.Fatal(err)
	}
	order := ""
	for i, r := range got {
		if r.Rank != i+1 {
			t.Errorf("rank %d at place %d", r.Rank, i)
		}
		order += r.Trade + " "
	}
	if order != "QUAL VTI QQQM XLK SOXX " {
		t.Errorf("December's order: %s", order)
	}
	// The best return wins even when all five are negative, and the
	// Nasdaq-100 is ranked as QQQ and bought as QQQM.
	got, _ = Rank(map[string]float64{"QUAL": -0.30, "VTI": -0.20, "QQQ": -0.01, "XLK": -0.02, "SOXX": -0.31})
	if got[0].Signal != "QQQ" || got[0].Trade != "QQQM" {
		t.Errorf("all negative: %+v", got[0])
	}
	// Exact ties: SOXX, XLK, QQQ, VTI, QUAL.
	for _, c := range []struct {
		tied []string
		want string
	}{
		{[]string{"SOXX", "XLK", "QQQ", "VTI", "QUAL"}, "SOXX"},
		{[]string{"XLK", "QQQ", "VTI", "QUAL"}, "XLK"},
		{[]string{"QQQ", "VTI", "QUAL"}, "QQQM"},
		{[]string{"VTI", "QUAL"}, "VTI"},
	} {
		returns := map[string]float64{"SOXX": 0, "XLK": 0, "QQQ": 0, "VTI": 0, "QUAL": 0}
		for _, s := range c.tied {
			returns[s] = 0.05
		}
		if got, _ := Rank(returns); got[0].Trade != c.want {
			t.Errorf("tie among %v went to %s, want %s", c.tied, got[0].Trade, c.want)
		}
	}
	// Four returns are not a ranking of five.
	if _, err := Rank(map[string]float64{"QUAL": 0.1, "VTI": 0.1, "QQQ": 0.1, "XLK": 0.1}); err == nil {
		t.Error("a ranking was made without SOXX")
	}
	if _, err := Rank(map[string]float64{"QUAL": 0.1, "VTI": 0.1, "QQQ": 0.1, "XLK": 0.1, "SOXX": math.NaN()}); err == nil {
		t.Error("a ranking was made from a return that is not a number")
	}

	// 127 closes rising 1% a day compound to 1.01^126 − 1, and a
	// distribution counts on its ex-date and not before the window.
	closes, cash := make([]float64, MomentumIntervals+1), make([]float64, MomentumIntervals+1)
	closes[0] = 100
	for i := 1; i < len(closes); i++ {
		closes[i] = closes[i-1] * 1.01
	}
	r, err := MomentumReturn(closes, cash)
	if want := math.Pow(1.01, MomentumIntervals) - 1; err != nil || math.Abs(r-want) > 1e-9 {
		t.Errorf("return %v, %v; want %v", r, err, want)
	}
	cash[0] = 50 // paid before the first interval
	if r2, _ := MomentumReturn(closes, cash); r2 != r {
		t.Error("a distribution on the window's first session was counted")
	}
	cash[60] = closes[59] * 0.01
	want := (math.Pow(1.01, MomentumIntervals) / 1.01 * 1.02) - 1
	if r, _ := MomentumReturn(closes, cash); math.Abs(r-want) > 1e-9 {
		t.Errorf("with a distribution: %v, want %v", r, want)
	}
	// A window of the wrong length, a missing close and an unadjusted
	// split are all refused.
	if _, err := MomentumReturn(closes[1:], cash[1:]); err == nil {
		t.Error("126 closes were accepted")
	}
	gap := append([]float64(nil), closes...)
	gap[40] = 0
	if _, err := MomentumReturn(gap, cash); err == nil {
		t.Error("a missing close was accepted")
	}
	split := append([]float64(nil), closes...)
	for i := 80; i < len(split); i++ {
		split[i] /= 4
	}
	if _, err := MomentumReturn(split, cash); err == nil {
		t.Error("a 4:1 split the prices were not restated for was accepted")
	}
}

// Quarter-ends are the last sessions of March, June, September and December.
func TestQuarterEnds(t *testing.T) {
	// The guide's 2027 calendar (page 9): rank closes and next opens.
	want := [][2]string{{"2026-12-31", "2027-01-04"}, {"2027-03-31", "2027-04-01"}, {"2027-06-30", "2027-07-01"}, {"2027-09-30", "2027-10-01"}, {"2027-12-31", "2028-01-03"}}
	q := NextQuarterEnd(day.MustParse("2026-12-24"))
	for _, w := range want {
		if q.Close.String() != w[0] || q.NextOpen.String() != w[1] {
			t.Errorf("quarter-end %s, open %s; want %s, %s", q.Close, q.NextOpen, w[0], w[1])
		}
		if !IsQuarterEnd(q.Close) {
			t.Errorf("%s is not a quarter-end", q.Close)
		}
		q = NextQuarterEnd(q.Close.Add(1))
	}
	for _, s := range []string{"2027-01-29", "2027-03-30", "2027-06-29", "2027-12-30"} {
		if IsQuarterEnd(day.MustParse(s)) {
			t.Errorf("%s is a quarter-end", s)
		}
	}
	ranks := 0
	for _, e := range Events(day.MustParse("2027-03-25"), day.MustParse("2027-04-05")) {
		if e.Rank {
			ranks++
		}
	}
	if ranks != 2 {
		t.Errorf("%d events around the March quarter-end carry the ranking, want 2", ranks)
	}
}

// The funds traded stand in for the reference funds, and a reference fund
// already held counts as the same exposure.
func TestTradingFunds(t *testing.T) {
	for ref, trade := range map[string]string{"QQQ": "QQQM", "GLD": "GLDM", "VTI": "VTI", "TLT": "TLT", "BOXX": "BOXX", "SPY": "SPY"} {
		if TradingFund(ref) != trade || ReferenceFund(trade) != ref {
			t.Errorf("%s and %s: %s, %s", ref, trade, TradingFund(ref), ReferenceFund(trade))
		}
		if ReferenceOnly(ref) != (ref != trade) {
			t.Errorf("ReferenceOnly(%s) = %v", ref, ReferenceOnly(ref))
		}
	}
	tk := Invest(Weights{VTI: 45, QQQ: 45, GLD: 5, BOXX: 5}, "")
	if tk.Of("QQQM") != 63 || tk.Of("GLDM") != 5 || tk.Of("QQQ") != 0 || tk.Of("GLD") != 0 || tk.Of("SPY") != 0 || tk.Sum() != 100 || tk.Stocks() != 90 {
		t.Errorf("ticket = %+v", tk)
	}
	// On the wire a ticket names the funds traded, and one written with
	// the reference funds' names is read as the same target.
	b, _ := json.Marshal(tk)
	if string(b) != `{"VTI":27,"QQQM":63,"SOXX":0,"XLK":0,"QUAL":0,"GLDM":5,"TLT":0,"BOXX":5}` {
		t.Errorf("ticket JSON = %s", b)
	}
	var old, cur Ticket
	if err := json.Unmarshal([]byte(`{"VTI":27,"QQQ":63,"GLD":5,"TLT":0,"BOXX":5}`), &old); err != nil || old != tk {
		t.Errorf("old names: %+v, %v", old, err)
	}
	if err := json.Unmarshal(b, &cur); err != nil || cur != tk {
		t.Errorf("round trip: %+v, %v", cur, err)
	}

	// QQQ and GLD bought before the change: no sale and no second
	// purchase. Each keeps a line of its own, counted toward its trading
	// fund, which needs none.
	held := map[string]dec.D{"VTI": n("2700"), "QQQ": n("6300"), "GLD": n("500"), "BOXX": n("500")}
	p := Rebalance(held, 0, tk, 0)
	if len(p.Orders) != 4 || p.Buys != 0 || p.Sells != 0 || p.CashAfter != 0 {
		t.Fatalf("plan = %+v", p)
	}
	line := func(p Plan, sym string) Order {
		for _, o := range p.Orders {
			if o.Symbol == sym {
				return o
			}
		}
		return Order{Symbol: "none"}
	}
	if q, g := line(p, "QQQ"), line(p, "GLD"); q.Delta != 0 || q.CountsAs != "QQQM" || q.Weight != 63 || g.CountsAs != "GLDM" || g.Target != n("500") {
		t.Errorf("QQQ = %+v, GLD = %+v", q, g)
	}
	if line(p, "QQQM").Symbol != "none" {
		t.Errorf("QQQM has a line with nothing to do: %+v", line(p, "QQQM"))
	}

	// Held under both tickers: one exposure, topped up in QQQM. The two
	// lines' targets and weights add up to the exposure's.
	held = map[string]dec.D{"VTI": n("2700"), "QQQ": n("3000"), "QQQM": n("3000"), "GLDM": n("500"), "BOXX": n("500")}
	p = Rebalance(held, n("300"), tk, 0)
	q, m := line(p, "QQQ"), line(p, "QQQM")
	if q.Delta != 0 || q.Target != n("3000") || m.Current != n("3000") || m.Delta != n("300") || m.Includes != "QQQ" {
		t.Errorf("QQQ = %+v, QQQM = %+v", q, m)
	}
	if q.Target+m.Target != n("6300") || math.Abs(q.Weight+m.Weight-63) > 1e-9 {
		t.Errorf("the two lines make %v at %v%%", q.Target+m.Target, q.Weight+m.Weight)
	}
	if i, j := indexOf(p, "QQQ"), indexOf(p, "QQQM"); j != i+1 {
		t.Errorf("QQQ at %d, QQQM at %d", i, j)
	}

	// The exposure must shrink: the reference fund is sold first, and the
	// trading fund only for what is left.
	half := Ticket{VTI: 15, QQQM: 35, GLDM: 50}
	p = Rebalance(held, 0, half, 0) // 9,700 in all: 3,395 of Nasdaq-100 against 6,000 held
	q, m = line(p, "QQQ"), line(p, "QQQM")
	if q.Delta != n("-2605") || m.Delta != 0 || m.Target != n("3000") || q.Target != n("395") {
		t.Errorf("QQQ = %+v, QQQM = %+v", q, m)
	}
	out := Ticket{VTI: 100}
	p = Rebalance(held, 0, out, 0)
	if q, m = line(p, "QQQ"), line(p, "QQQM"); q.Delta != n("-3000") || m.Delta != n("-3000") || q.Weight != 0 || m.Weight != 0 {
		t.Errorf("selling out: QQQ = %+v, QQQM = %+v", q, m)
	}
	var sum dec.D
	for _, o := range p.Orders {
		sum += o.Delta
		if o.Symbol == "GLD" {
			t.Errorf("GLD is not held and has a line: %+v", o)
		}
	}
	if sum != 0 || p.Buys != p.Sells {
		t.Errorf("orders do not net to zero: %v, buys %v sells %v", sum, p.Buys, p.Sells)
	}
}

func indexOf(p Plan, sym string) int {
	for i, o := range p.Orders {
		if o.Symbol == sym {
			return i
		}
	}
	return -1
}
