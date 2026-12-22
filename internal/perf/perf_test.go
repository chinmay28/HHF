package perf

import (
	"math"
	"testing"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/dec"
	"github.com/chinmay28/HHF/internal/ledger"
	"github.com/chinmay28/HHF/internal/prices"
	"github.com/chinmay28/HHF/internal/strategy"
)

func dd(s string) day.Day { return day.MustParse(s) }
func n(s string) dec.D    { return dec.MustParse(s) }

func near(got, want float64) bool { return math.Abs(got-want) < 1e-9 }

func book(t *testing.T, txns ...ledger.Txn) *ledger.Book {
	t.Helper()
	b, err := ledger.Replay(txns, ledger.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func buy(id, date, sym, shares, price string) ledger.Txn {
	return ledger.Txn{ID: id, Date: dd(date), Kind: ledger.Buy, Symbol: sym, Shares: n(shares), Price: n(price)}
}

func cash(id, date string, k ledger.Kind, amount string) ledger.Txn {
	return ledger.Txn{ID: id, Date: dd(date), Kind: k, Amount: n(amount)}
}

func closes(px prices.Book, sym string, pairs ...any) {
	for i := 0; i < len(pairs); i += 2 {
		px.Upsert(sym, prices.Bar{Date: dd(pairs[i].(string)), Close: pairs[i+1].(float64)})
	}
}

func TestSeriesEmpty(t *testing.T) {
	if got := Series(&ledger.Book{}, prices.New(), dd("2027-01-04")); len(got) != 0 {
		t.Errorf("empty book = %+v", got)
	}
	b := book(t, buy("b", "2027-01-04", "VTI", "10", "100"))
	if got := Series(b, prices.New(), dd("2027-01-03")); len(got) != 0 {
		t.Errorf("before the first transaction = %+v", got)
	}
	if s := Summarize(nil); s != (Stats{}) {
		t.Errorf("stats of nothing = %+v", s)
	}
}

// A deposit must not look like a gain, nor a withdrawal like a loss.
func TestTimeWeightedReturnIgnoresFlows(t *testing.T) {
	px := prices.New()
	closes(px, "VTI",
		"2027-01-04", 100.0,
		"2027-01-05", 110.0, // +10%
		"2027-01-06", 110.0, // flat; 1,100 more is deposited and invested
		"2027-01-07", 121.0, // +10%
		"2027-01-08", 121.0, // flat; 1,210 withdrawn
		"2027-01-11", 108.9, // −10%
	)
	b := book(t,
		cash("d1", "2027-01-04", ledger.Deposit, "1000"),
		buy("b1", "2027-01-04", "VTI", "10", "100"),
		cash("d2", "2027-01-06", ledger.Deposit, "1100"),
		buy("b2", "2027-01-06", "VTI", "10", "110"),
		ledger.Txn{ID: "s1", Date: dd("2027-01-08"), Kind: ledger.Sell, Symbol: "VTI", Shares: n("10"), Price: n("121")},
		cash("w1", "2027-01-08", ledger.Withdrawal, "1210"),
	)
	pts := Series(b, px, dd("2027-01-31"))
	if len(pts) != 6 {
		t.Fatalf("points = %+v", pts)
	}
	wantIndex := []float64{1, 1.1, 1.1, 1.21, 1.21, 1.089}
	wantValue := []float64{1000, 1100, 2200, 2420, 1210, 1089}
	wantNet := []float64{1000, 1000, 2100, 2100, 890, 890}
	for i, p := range pts {
		if !near(p.Index, wantIndex[i]) || !near(p.Value, wantValue[i]) || !near(p.NetInvested, wantNet[i]) {
			t.Errorf("%v: index %.4f value %.2f net %.2f; want %.4f %.2f %.2f",
				p.Date, p.Index, p.Value, p.NetInvested, wantIndex[i], wantValue[i], wantNet[i])
		}
	}
	if !near(pts[5].Drawdown, -0.1) || pts[3].Drawdown != 0 {
		t.Errorf("drawdowns = %v, %v", pts[5].Drawdown, pts[3].Drawdown)
	}

	s := Summarize(pts)
	if !near(s.Return, 0.089) || !near(s.Gain, 199) || !near(s.MaxDrawdown, -0.1) || s.Trough != dd("2027-01-11") {
		t.Errorf("stats = %+v", s)
	}
	if s.HasAnnualized || s.HasMoneyWeighted || s.Days != 7 {
		t.Errorf("a week is not annualized: %+v", s)
	}
}

// The first day's return is measured from the cash deposited, so buying
// above the close shows as a first-day loss.
func TestFirstDayCountsFromTheDeposit(t *testing.T) {
	px := prices.New()
	closes(px, "VTI", "2027-01-04", 99.0)
	b := book(t, buy("b1", "2027-01-04", "VTI", "10", "100")) // implied deposit of 1,000
	pts := Series(b, px, dd("2027-01-04"))
	if len(pts) != 1 || !near(pts[0].Index, 0.99) || !near(pts[0].Deposits, 1000) {
		t.Errorf("points = %+v", pts)
	}
}

func TestDividendsAndFeesAreReturnNotFlows(t *testing.T) {
	px := prices.New()
	closes(px, "VTI", "2027-01-04", 100.0, "2027-03-25", 100.0, "2027-03-26", 100.0)
	b := book(t,
		buy("b1", "2027-01-04", "VTI", "10", "100"),
		ledger.Txn{ID: "v1", Date: dd("2027-03-25"), Kind: ledger.Dividend, Symbol: "VTI", Amount: n("12")},
		cash("f1", "2027-03-26", ledger.Fee, "2"),
	)
	pts := Series(b, px, dd("2027-03-31"))
	last := pts[len(pts)-1]
	if !near(last.Index, 1.01) || !near(last.NetInvested, 1000) || !near(last.Cash, 10) {
		t.Errorf("last = %+v", last)
	}
}

func TestAnnualizedAndMoneyWeighted(t *testing.T) {
	px := prices.New()
	closes(px, "VTI", "2027-01-04", 100.0, "2028-01-04", 110.0)
	b := book(t, buy("b1", "2027-01-04", "VTI", "10", "100"))
	s := Summarize(Series(b, px, dd("2028-01-04")))
	if !s.HasAnnualized || !near(s.Annualized, 0.1) {
		t.Errorf("annualized = %v (%v)", s.Annualized, s.HasAnnualized)
	}
	if !s.HasMoneyWeighted || math.Abs(s.MoneyWeighted-0.1) > 1e-6 {
		t.Errorf("money-weighted = %v (%v)", s.MoneyWeighted, s.HasMoneyWeighted)
	}
}

func TestXIRR(t *testing.T) {
	end := dd("2028-01-04")
	// 1,000 a year ago and 1,000 half a year ago, at 10% a year.
	half := end.Add(-182)
	final := 1000*1.1 + 1000*math.Pow(1.1, 182.0/365)
	r, ok := XIRR([]CashFlow{{dd("2027-01-04"), 1000}, {half, 1000}}, final, end)
	if !ok || math.Abs(r-0.1) > 1e-6 {
		t.Errorf("XIRR = %v %v", r, ok)
	}
	// A loss.
	r, ok = XIRR([]CashFlow{{dd("2027-01-04"), 1000}}, 800, end)
	if !ok || math.Abs(r+0.2) > 1e-6 {
		t.Errorf("XIRR of a loss = %v %v", r, ok)
	}
	if _, ok := XIRR(nil, 100, end); ok {
		t.Error("no flows has no rate")
	}
	// Money came out and none went in: nothing balances.
	if _, ok := XIRR([]CashFlow{{dd("2027-01-04"), -1000}}, 500, end); ok {
		t.Error("an unsolvable case reported a rate")
	}
}

func TestVolatilityNeedsTwentyCloses(t *testing.T) {
	px := prices.New()
	d := dd("2027-01-04")
	price := 100.0
	for i := 0; i < 25; i++ {
		px.Upsert("VTI", prices.Bar{Date: d.Add(i), Close: price})
		if i%2 == 0 {
			price *= 1.01
		} else {
			price /= 1.01
		}
	}
	b := book(t, buy("b1", "2027-01-04", "VTI", "10", "100"))
	if s := Summarize(Series(b, px, d.Add(10))); s.Volatility != 0 {
		t.Errorf("volatility from 11 closes = %v", s.Volatility)
	}
	s := Summarize(Series(b, px, d.Add(30)))
	// Alternating ±1%: about 1% a day, 16% a year.
	if s.Volatility < 0.15 || s.Volatility > 0.17 {
		t.Errorf("volatility = %v", s.Volatility)
	}
}

func curve(t *testing.T, cs []Curve, key string) Curve {
	t.Helper()
	for _, c := range cs {
		if c.Key == key {
			return c
		}
	}
	t.Fatalf("no curve %q among %d", key, len(cs))
	return Curve{}
}

func TestCompareFunds(t *testing.T) {
	px := prices.New()
	px.Upsert("VTI",
		prices.Bar{Date: dd("2026-12-31"), Close: 98},
		prices.Bar{Date: dd("2027-01-04"), Open: 100, Close: 101},
		prices.Bar{Date: dd("2027-02-01"), Close: 110},
	)
	px.Upsert("QQQ",
		prices.Bar{Date: dd("2026-12-31"), Close: 200}, // no open on file for Jan 4: base is this close
		prices.Bar{Date: dd("2027-01-04"), Close: 202},
		prices.Bar{Date: dd("2027-02-01"), Close: 190, Dividend: 10},
	)
	// The account buys VTI at the Jan 4 open and holds it.
	b := book(t, buy("b1", "2027-01-04", "VTI", "10", "100"))
	pts := Series(b, px, dd("2027-02-28"))
	cs := Compare(pts, px, Options{
		Funds: []string{"VTI", "QQQ", "GLD"}, // GLD has no prices: left out
		Mixes: []Mix{
			{Key: "half", Label: "half and half", Weights: map[string]float64{"VTI": 0.5, "QQQ": 0.5}},
			{Key: "gold", Label: "needs GLD", Weights: map[string]float64{"VTI": 0.5, "GLD": 0.5}},
		},
	})
	if len(cs) != 3 {
		t.Fatalf("curves = %+v", cs)
	}

	vti := curve(t, cs, "VTI")
	if !near(vti.Return, 0.10) || !near(vti.Account, 0.10) || !near(vti.Lead, 0) {
		t.Errorf("an account that is all VTI from the open matches VTI: %+v", vti)
	}
	if !vti.HasShadow || !near(vti.Shadow, 1100) {
		t.Errorf("shadow = %v", vti.Shadow)
	}
	if len(vti.Points) != 2 || !near(vti.Points[0].Value, 1.01) {
		t.Errorf("points = %+v", vti.Points)
	}

	// QQQ: 200 to 190 with a 10 distribution reinvested is flat.
	qqq := curve(t, cs, "QQQ")
	if !near(qqq.Return, 0) || !near(qqq.Lead, 0.10) || !near(qqq.Shadow, 1000) {
		t.Errorf("QQQ = %+v", qqq)
	}

	// Half of each: +5%.
	half := curve(t, cs, "half")
	if !near(half.Return, 0.05) || half.Kind != "mix" {
		t.Errorf("mix = %+v", half)
	}
}

func TestBlendResetsEachJanuary(t *testing.T) {
	dates := []day.Day{dd("2027-06-30"), dd("2027-12-31"), dd("2028-01-03"), dd("2028-06-30")}
	a := []float64{1, 2, 2, 4}    // doubles in each half-year
	flat := []float64{1, 1, 1, 1} // does nothing
	got := blend(dates, [][]float64{a, flat}, []float64{0.5, 0.5})
	// 2027: 0.5 doubles: 1.5. Reset in January to 0.75 each; 0.75 doubles: 2.25.
	want := []float64{1, 1.5, 1.5, 2.25}
	for i := range want {
		if !near(got[i], want[i]) {
			t.Errorf("blend[%d] = %v, want %v", i, got[i], want[i])
		}
	}
	// Without the reset it would have been 0.5×4 + 0.5 = 2.5.
}

func TestCompareModels(t *testing.T) {
	ds := []strategy.Decision{
		{Date: dd("2026-11-30"), MonthEnd: true, CPIGuided: 105, WeeklyRatio: 107, Selected: strategy.WeeklyRatio},
		{Date: dd("2026-12-31"), MonthEnd: true, CPIGuided: 110, WeeklyRatio: 110, Selected: strategy.WeeklyRatio},
		{Date: dd("2027-01-29"), MonthEnd: true, CPIGuided: 111.1, WeeklyRatio: 115.5, Selected: strategy.CPIGuided},
		{Date: dd("2027-02-26"), MonthEnd: true, CPIGuided: 122.21, WeeklyRatio: 115.5, Selected: strategy.CPIGuided},
		{Date: dd("2027-03-31"), MonthEnd: true, CPIGuided: 130, WeeklyRatio: 130}, // after the account's last close
	}
	px := prices.New()
	closes(px, "VTI", "2027-01-04", 100.0, "2027-01-29", 104.0, "2027-02-26", 108.0, "2027-03-05", 120.0)
	b := book(t, buy("b1", "2027-01-04", "VTI", "10", "100"))
	pts := Series(b, px, dd("2027-03-05"))
	cs := Compare(pts, px, Options{Decisions: ds})
	if len(cs) != 4 {
		t.Fatalf("curves = %+v", cs)
	}

	gv := curve(t, cs, "CPIGuided")
	// Based on December 31; points there and at the two month-ends since.
	if len(gv.Points) != 3 || gv.Points[0].Date != dd("2026-12-31") || gv.AsOf != dd("2027-02-26") {
		t.Fatalf("CPIGuided points = %+v", gv.Points)
	}
	if !near(gv.Return, 0.111) {
		t.Errorf("CPIGuided return = %v", gv.Return)
	}
	// The account is compared through the curve's last date, not its own.
	if !near(gv.Account, 0.08) || !near(gv.Lead, 0.08-0.111) || gv.HasShadow {
		t.Errorf("CPIGuided comparison = %+v", gv)
	}

	// HHF2026 held WeeklyRatio in January (+5%) and CPIGuided in February (+10%).
	hhf := curve(t, cs, "HHF2026")
	if !near(hhf.Return, 1.05*1.10-1) {
		t.Errorf("HHF2026 return = %v", hhf.Return)
	}
	// The blend: +1% and +5% in January, then +10% and 0% in February,
	// weights drifting within the year.
	bl := curve(t, cs, "blend")
	if !near(bl.Return, 0.5*1.01*1.10+0.5*1.05-1) {
		t.Errorf("blend return = %v", bl.Return)
	}

	// The funding-date benchmark is drawn when it starts with the account.
	fresh := []prices.Level{{Date: dd("2027-01-04"), Value: 101}, {Date: dd("2027-01-29"), Value: 103}, {Date: dd("2027-03-05"), Value: 112}, {Date: dd("2027-03-08"), Value: 150}}
	cs = Compare(pts, px, Options{Decisions: ds, Fresh: fresh})
	fr := curve(t, cs, "CPIGuided-fresh")
	if len(fr.Points) != 3 || !near(fr.Return, 0.12) || !near(fr.Account, 0.20) || !near(fr.Lead, 0.08) {
		t.Errorf("funding-date benchmark = %+v", fr)
	}
	if cs := Compare(pts, px, Options{Fresh: fresh[1:]}); len(cs) != 0 {
		t.Errorf("a benchmark that starts late was drawn: %+v", cs)
	}

	// An account that starts before any decision has no model curves.
	early := book(t, buy("b1", "2025-06-02", "VTI", "10", "100"))
	closes(px, "VTI", "2025-06-02", 100.0)
	if got := Compare(Series(early, px, dd("2027-03-05")), px, Options{Decisions: ds}); len(got) != 0 {
		t.Errorf("curves for an early account = %d", len(got))
	}
}
