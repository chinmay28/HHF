package app

import (
	"bytes"
	"errors"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/dec"
	"github.com/chinmay28/HHF/internal/ledger"
	"github.com/chinmay28/HHF/internal/paper"
	"github.com/chinmay28/HHF/internal/perf"
	"github.com/chinmay28/HHF/internal/prices"
	"github.com/chinmay28/HHF/internal/store"
	"github.com/chinmay28/HHF/internal/strategy"
)

func dd(s string) day.Day { return day.MustParse(s) }
func n(s string) dec.D    { return dec.MustParse(s) }

func within(got, want, tol float64) bool { return math.Abs(got-want) <= tol }

func buy(date, sym, shares, price string) ledger.Txn {
	return ledger.Txn{Date: dd(date), Kind: ledger.Buy, Symbol: sym, Shares: n(shares), Price: n(price)}
}

func sell(date, sym, shares, price string) ledger.Txn {
	return ledger.Txn{Date: dd(date), Kind: ledger.Sell, Symbol: sym, Shares: n(shares), Price: n(price)}
}

func mustAdd(t *testing.T, doc *store.Doc, txns ...ledger.Txn) {
	t.Helper()
	if _, err := AddTxns(doc, txns...); err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
}

// launched is the guide's page-10 example: $20,000 into WeeklyRatio's
// 45/45/5/0/5 at the January 4, 2027 open. With no prices on file the models
// stand at the manual's snapshot, where WeeklyRatio is selected at that
// target.
func launched(t *testing.T) store.Doc {
	t.Helper()
	doc := store.NewDoc()
	mustAdd(t, &doc,
		ledger.Txn{Date: dd("2027-01-04"), Kind: ledger.Deposit, Amount: n("20000")},
		buy("2027-01-04", "VTI", "25", "360"),
		buy("2027-01-04", "QQQ", "15", "600"),
		buy("2027-01-04", "GLD", "3", "333"),
		buy("2027-01-04", "BOXX", "8", "125"),
	)
	return doc
}

// withYear files the paper package's invented 2027 (scenario b), in which
// gold surges early, the selection switches to CPIGuided at the June 30
// close, and CPIGuided adopts new targets through the year.
func withYear(t *testing.T, doc *store.Doc) {
	t.Helper()
	f, err := os.Open("../paper/testdata/observations-b.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := ImportObservations(doc, f); err != nil {
		t.Fatal(err)
	}
}

func alertTexts(o Overview) string {
	var out []string
	for _, a := range o.Alerts {
		out = append(out, a.Level+"/"+a.Page+": "+a.Text)
	}
	return strings.Join(out, "\n")
}

func TestOverviewOfANewRecord(t *testing.T) {
	doc := store.NewDoc()
	o, err := BuildOverview(doc, dd("2026-12-21"))
	if err != nil {
		t.Fatal(err)
	}
	if !o.Empty || o.Value != 0 || len(o.Holdings) != 0 {
		t.Errorf("overview = %+v", o)
	}
	// The snapshot's state: WeeklyRatio selected, at its December 18 target.
	if o.Active.Model != strategy.WeeklyRatio || o.Active.Target != (strategy.Weights{VTI: 45, QQQ: 45, GLD: 5, BOXX: 5}) {
		t.Errorf("active = %+v", o.Active)
	}
	if !within(o.Models.CPIGuided, 107.17722319, 1e-8) || o.Models.Through != dd("2026-12-18") || o.Models.Marks != nil {
		t.Errorf("models = %+v", o.Models)
	}
	// December 21 is an ex-date the models need, but it has not closed
	// yet: the only thing to say is that nothing is invested.
	if len(o.Alerts) != 1 || o.Alerts[0].Level != "info" || !strings.Contains(o.Alerts[0].Text, "45% VTI, 45% QQQ, 5% GLD, 5% BOXX") {
		t.Errorf("alerts:\n%s", alertTexts(o))
	}
	// December 24 (eligible close), December 31 (month-end), January 4 (open)
	// and January 15 (signal) fall in the next five weeks.
	var kinds []string
	for _, e := range o.Next {
		kinds = append(kinds, e.Date.String()+" "+e.Kind)
	}
	want := "2026-12-24 cycle,2026-12-31 month-end,2027-01-04 open,2027-01-15 signal,2027-01-22 cycle"
	if strings.Join(kinds, ",") != want {
		t.Errorf("next = %v", kinds)
	}

	// A day later the models are waiting for it.
	o, _ = BuildOverview(doc, dd("2026-12-22"))
	if len(o.Alerts) != 2 || o.Alerts[0].Level != "action" || o.Alerts[0].Page != "prices" || !strings.Contains(o.Alerts[0].Text, "waiting for 2026-12-21") {
		t.Errorf("alerts:\n%s", alertTexts(o))
	}

	// With the year-end on file, the first purchase is called for.
	withYear(t, &doc)
	o, _ = BuildOverview(doc, dd("2027-01-02"))
	if len(o.Alerts) != 1 || o.Alerts[0].Level != "action" || !strings.Contains(o.Alerts[0].Text, "First purchase at the 2027-01-04 open: WeeklyRatio") {
		t.Errorf("alerts:\n%s", alertTexts(o))
	}
}

func TestOverviewFollowsTheModels(t *testing.T) {
	doc := launched(t)
	withYear(t, &doc)

	// At the June 30 close the comparison turns: a switch for July 1.
	o, err := BuildOverview(doc, dd("2027-06-30"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(alertTexts(o), "action/rebalance: Switch to CPIGuided at the 2027-07-01 open") {
		t.Errorf("alerts:\n%s", alertTexts(o))
	}
	if o.Active.Model != strategy.CPIGuided || o.Active.Since != dd("2027-06-30") {
		t.Errorf("active = %+v", o.Active)
	}
	// CPIGuided's target then is all stocks: no gold, no BOXX.
	rows := map[string]float64{}
	for _, h := range o.Holdings {
		rows[h.Symbol] = h.Target
	}
	if rows["VTI"] != 50 || rows["QQQ"] != 50 || rows["GLD"] != 0 || rows["BOXX"] != 0 {
		t.Errorf("targets = %v", rows)
	}
	// Once the open has passed there is nothing pending.
	o, _ = BuildOverview(doc, dd("2027-07-02"))
	if strings.Contains(alertTexts(o), "Switch") || o.Models.Pending != nil || o.Models.Active != strategy.CPIGuided {
		t.Errorf("after the open:\n%s", alertTexts(o))
	}
	// A month-end where CPIGuided stays selected and adopts a new target.
	o, _ = BuildOverview(doc, dd("2027-10-29"))
	if !strings.Contains(alertTexts(o), "CPIGuided adopted a new target at the 2027-10-29 close") {
		t.Errorf("alerts:\n%s", alertTexts(o))
	}
	// And one that changes nothing.
	o, _ = BuildOverview(doc, dd("2027-07-30"))
	if !strings.Contains(alertTexts(o), "info/strategy: The 2027-07-30 month-end keeps CPIGuided") {
		t.Errorf("alerts:\n%s", alertTexts(o))
	}
}

func TestOverviewAfterLaunch(t *testing.T) {
	doc := launched(t)
	doc.Prices.Upsert("VTI", prices.Bar{Date: dd("2027-01-08"), Close: 370})
	doc.Prices.Upsert("QQQ", prices.Bar{Date: dd("2027-01-08"), Close: 590})
	o, err := BuildOverview(doc, dd("2027-01-08"))
	if err != nil {
		t.Fatal(err)
	}
	// 9,250 + 8,850 + 999 (trade price) + 1,000 (trade price) + 1 cash.
	if o.Value != n("20100") || o.Cash != n("1") || o.Invested != n("20099") {
		t.Errorf("totals: value %v cash %v invested %v", o.Value, o.Cash, o.Invested)
	}
	if o.NetDeposits != n("20000") || o.TotalGain != n("100") || o.Unrealized != n("100") {
		t.Errorf("gain: net deposits %v total %v unrealized %v", o.NetDeposits, o.TotalGain, o.Unrealized)
	}
	if len(o.Holdings) != 4 || o.Holdings[0].Symbol != "VTI" || o.Holdings[3].Symbol != "BOXX" {
		t.Fatalf("holdings = %+v", o.Holdings)
	}
	vti, gld := o.Holdings[0], o.Holdings[2]
	if vti.PriceFromTrade || vti.Value != n("9250") || vti.Gain != n("250") || vti.Target != 45 {
		t.Errorf("VTI = %+v", vti)
	}
	if !within(vti.Weight, 100*9250.0/20100, 1e-9) || !within(vti.Drift, vti.Weight-45, 1e-9) {
		t.Errorf("VTI weight %v drift %v", vti.Weight, vti.Drift)
	}
	if !gld.PriceFromTrade || gld.Price != 333 {
		t.Errorf("GLD has no market close and should be valued at the trade: %+v", gld)
	}
	if !within(o.Stats.Return, 0.005, 1e-9) {
		t.Errorf("return = %v, want 100 on 20,000", o.Stats.Return)
	}
	found := false
	for _, a := range o.Alerts {
		if a.Page == "prices" && strings.Contains(a.Text, "last trade price") {
			found = true
		}
	}
	if !found {
		t.Errorf("alerts = %+v", o.Alerts)
	}
}

func TestOverviewAddsARowForAnUnheldTargetFund(t *testing.T) {
	doc := store.NewDoc()
	mustAdd(t, &doc, buy("2027-01-04", "VTI", "10", "360"))
	o, _ := BuildOverview(doc, dd("2027-01-05"))
	var syms []string
	for _, h := range o.Holdings {
		syms = append(syms, h.Symbol)
	}
	if strings.Join(syms, ",") != "VTI,QQQ,GLD,BOXX" {
		t.Errorf("rows = %v", syms)
	}
	if o.Holdings[1].Shares != 0 || o.Holdings[1].Drift != -45 {
		t.Errorf("QQQ row = %+v", o.Holdings[1])
	}
}

func TestPerformance(t *testing.T) {
	doc := launched(t)
	for _, sym := range []string{"VTI", "QQQ", "GLD"} {
		base := map[string]float64{"VTI": 360, "QQQ": 600, "GLD": 333}[sym]
		doc.Prices.Upsert(sym,
			prices.Bar{Date: dd("2026-12-31"), Close: base},
			prices.Bar{Date: dd("2027-01-04"), Open: base, Close: base},
			prices.Bar{Date: dd("2027-01-29"), Close: base * 1.10},
		)
	}
	p, err := BuildPerformance(doc, dd("2027-01-29"))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Points) != 2 {
		t.Fatalf("points = %+v", p.Points)
	}
	// 19,000 of 20,000 is in funds that rose 10%; BOXX and cash did not move.
	if !within(p.Stats.Return, 0.0949, 0.0001) {
		t.Errorf("return = %v", p.Stats.Return)
	}
	keys := map[string]float64{}
	for _, c := range p.Curves {
		keys[c.Key] = c.Return
	}
	for _, k := range []string{"VTI", "QQQ", "GLD", "mix-50-50", "mix-38-38-24"} {
		if _, ok := keys[k]; !ok {
			t.Errorf("no %s curve; have %v", k, keys)
		}
	}
	if !within(keys["VTI"], 0.10, 1e-9) {
		t.Errorf("returns = %v", keys)
	}
	// The models have not been run past the snapshot, so they are not drawn.
	if _, ok := keys["HHF2026"]; ok {
		t.Errorf("model curves without model data: %v", keys)
	}

	// An extra benchmark appears once it has prices.
	doc.Settings.Benchmarks = []string{"SPY", "VTI"}
	doc.Prices.Upsert("SPY", prices.Bar{Date: dd("2027-01-04"), Close: 700}, prices.Bar{Date: dd("2027-01-29"), Close: 707})
	p, _ = BuildPerformance(doc, dd("2027-01-29"))
	spy := 0
	for _, c := range p.Curves {
		if c.Key == "SPY" {
			spy++
		}
		if c.Key == "VTI" {
			spy += 10
		}
	}
	if spy != 11 {
		t.Errorf("SPY once and VTI once, got code %d", spy)
	}
}

func TestTaxReport(t *testing.T) {
	doc := launched(t)
	mustAdd(t, &doc,
		sell("2027-03-01", "VTI", "5", "380"), // 100 short-term gain
		ledger.Txn{Date: dd("2027-03-25"), Kind: ledger.Dividend, Symbol: "VTI", Amount: n("20")},
	)
	doc.Prices.Upsert("QQQ", prices.Bar{Date: dd("2027-06-01"), Close: 560})
	doc.Prices.Upsert("VTI", prices.Bar{Date: dd("2027-06-01"), Close: 400})
	r, err := BuildTax(doc, dd("2027-06-01"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if r.Year.Year != 2027 || r.Year.ShortGain != n("100") || r.Year.QualifiedDividends != n("20") {
		t.Errorf("year = %+v", r.Year)
	}
	// 100 at 52.1% and 20 at 35.1%.
	if r.Year.Total != n("59.12") {
		t.Errorf("tax = %v", r.Year.Total)
	}
	if len(r.Sales) != 1 || r.Sales[0].Group != "short" || len(r.Income) != 1 {
		t.Errorf("rows: %+v %+v", r.Sales, r.Income)
	}
	if len(r.Lots) != 4 {
		t.Fatalf("lots = %d", len(r.Lots))
	}
	// QQQ is down 600; VTI's 20 remaining shares are up 800.
	if r.UnrealizedShort != n("200") || r.UnrealizedLong != 0 {
		t.Errorf("unrealized short %v long %v", r.UnrealizedShort, r.UnrealizedLong)
	}
	// Harvesting QQQ's 600 loss: 100 offsets the gain at 52.1%, the other
	// 500 is a deduction at 48.3%, and with net investment income now below
	// zero the 3.8% surtax on the dividend goes too.
	if r.HarvestSavings != n("294.36") {
		t.Errorf("harvest savings = %v", r.HarvestSavings)
	}
	if !within(r.ShortRate, 0.521, 1e-9) || !within(r.CollectibleRate, 0.431, 1e-9) {
		t.Errorf("rates = %v %v", r.ShortRate, r.CollectibleRate)
	}
	if r.Budget.Lead <= 0 || r.NextCycle.Close != dd("2027-06-11") {
		t.Errorf("budget %+v next cycle %+v", r.Budget, r.NextCycle)
	}
	if len(r.Years) != 1 || r.Years[0] != 2027 {
		t.Errorf("years = %v", r.Years)
	}

	// Another year can be asked for; the lots stay as of today.
	r, _ = BuildTax(doc, dd("2027-06-01"), 2026)
	if r.Year.Year != 2026 || r.Year.Total != 0 || len(r.Sales) != 0 || len(r.Lots) != 4 {
		t.Errorf("2026 = %+v", r.Year)
	}
}

func TestSimulateSaleUsesLatestPrice(t *testing.T) {
	doc := launched(t)
	doc.Prices.Upsert("VTI", prices.Bar{Date: dd("2027-02-01"), Close: 380})
	opts, err := SimulateSale(doc, ledger.Txn{Date: dd("2027-02-02"), Symbol: "vti", Shares: n("10")})
	if err != nil {
		t.Fatal(err)
	}
	if opts[0].Proceeds != n("3800") || opts[0].Short != n("200") {
		t.Errorf("option = %+v", opts[0])
	}
	if _, err := SimulateSale(doc, ledger.Txn{Date: dd("2027-02-02"), Symbol: "TLT", Shares: n("1")}); err == nil {
		t.Error("selling a fund that is not held should fail")
	}
}

func TestRebalance(t *testing.T) {
	// From cash, before any purchase: the guide's first orders.
	doc := store.NewDoc()
	mustAdd(t, &doc, ledger.Txn{Date: dd("2027-01-04"), Kind: ledger.Deposit, Amount: n("20000")})
	doc.Prices.Upsert("VTI", prices.Bar{Date: dd("2026-12-31"), Close: 360})
	v, err := BuildRebalance(doc, dd("2027-01-04"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if v.Model != strategy.WeeklyRatio || v.Problem != "" || len(v.Lines) != 4 {
		t.Fatalf("view = %+v", v)
	}
	if v.Lines[0].Delta != n("9000") || v.Lines[0].Shares != n("25") || v.Lines[1].Shares != 0 {
		t.Errorf("VTI has a price and QQQ does not: %+v", v.Lines[:2])
	}

	// After launch, a switch to CPIGuided at 80% stocks sells BOXX outright.
	doc = launched(t)
	target := strategy.SplitStocks(80)
	v, err = BuildRebalance(doc, dd("2027-02-01"), &target, 0)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]RebalanceLine{}
	for _, l := range v.Lines {
		by[l.Symbol] = l
	}
	if by["BOXX"].Delta != n("-1000") || by["BOXX"].Shares != n("-8") {
		t.Errorf("BOXX = %+v", by["BOXX"])
	}
	// 20,000 in all: 8,000 each stock fund, 4,000 gold.
	if by["GLD"].Target != n("4000") || by["VTI"].Delta != n("-1000") || by["QQQ"].Delta != n("-1000") {
		t.Errorf("lines = %+v", v.Lines)
	}
	if v.Tax != 0 {
		t.Errorf("selling at cost has no tax: %v", v.Tax)
	}

	// A reserve of 100 stays out.
	v, _ = BuildRebalance(doc, dd("2027-02-01"), &target, n("100"))
	if v.Plan.Investable != n("19900") || v.Plan.CashAfter != n("100") {
		t.Errorf("reserve: %+v", v.Plan)
	}
	// A negative reserve means the setting.
	doc.Settings.Reserve = n("50")
	v, _ = BuildRebalance(doc, dd("2027-02-01"), &target, -1)
	if v.Reserve != n("50") {
		t.Errorf("reserve from settings = %v", v.Reserve)
	}

	// A target that fails the audit is flagged but still worked out.
	bad := strategy.Weights{VTI: 60, QQQ: 30, GLD: 10}
	v, _ = BuildRebalance(doc, dd("2027-02-01"), &bad, 0)
	if !strings.Contains(v.Problem, "differ") || len(v.Lines) == 0 {
		t.Errorf("problem = %q", v.Problem)
	}

}

func TestRebalanceTaxAndWashWarnings(t *testing.T) {
	doc := launched(t)
	mustAdd(t, &doc, sell("2027-02-01", "GLD", "1", "300")) // a 33 loss
	doc.Prices.Upsert("VTI", prices.Bar{Date: dd("2027-02-19"), Close: 400})
	doc.Prices.Upsert("QQQ", prices.Bar{Date: dd("2027-02-19"), Close: 600})
	doc.Prices.Upsert("GLD", prices.Bar{Date: dd("2027-02-19"), Close: 300})
	target := strategy.Weights{VTI: 40, QQQ: 40, GLD: 20}
	v, err := BuildRebalance(doc, dd("2027-02-19"), &target, 0)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]RebalanceLine{}
	for _, l := range v.Lines {
		by[l.Symbol] = l
	}
	if !by["GLD"].Wash {
		t.Errorf("buying GLD 18 days after selling it at a loss should warn: %+v", by["GLD"])
	}
	if by["VTI"].Delta >= 0 || by["VTI"].Tax <= 0 {
		t.Errorf("selling VTI at a gain should show tax: %+v", by["VTI"])
	}
	if v.Tax <= 0 {
		t.Errorf("total tax = %v", v.Tax)
	}
}

func TestPerformanceAgainstTheModels(t *testing.T) {
	doc := launched(t)
	withYear(t, &doc)
	asOf := dd("2027-09-30")
	p, err := BuildPerformance(doc, asOf)
	if err != nil {
		t.Fatal(err)
	}
	curves := map[string]perf.Curve{}
	for _, c := range p.Curves {
		curves[c.Key] = c
	}
	for _, k := range []string{"HHF2026", "CPIGuided", "WeeklyRatio", "blend", "CPIGuided-fresh", "VTI", "mix-50-50"} {
		if _, ok := curves[k]; !ok {
			t.Fatalf("no %s curve", k)
		}
	}
	res := Models(doc, asOf)
	var base, last float64
	for _, m := range res.Marks {
		if m.Date == dd("2026-12-31") {
			base = m.CPIGuided
		}
		last = m.CPIGuided
	}
	// The model curves start from the close before the account's first day.
	c := curves["CPIGuided"]
	if c.Points[0].Date != dd("2026-12-31") || c.AsOf != asOf || !within(c.Return, last/base-1, 1e-12) {
		t.Errorf("CPIGuided curve = %v from %v to %v", c.Return, c.Points[0].Date, c.AsOf)
	}
	// HHF2026 was WeeklyRatio through June and CPIGuided after, so it is
	// neither model's own return.
	h := curves["HHF2026"]
	if within(h.Return, c.Return, 1e-6) || within(h.Return, curves["WeeklyRatio"].Return, 1e-6) {
		t.Errorf("HHF2026 = %v, CPIGuided %v, WeeklyRatio %v", h.Return, c.Return, curves["WeeklyRatio"].Return)
	}
	// The funding-date benchmark starts on the account's own first day.
	f := curves["CPIGuided-fresh"]
	if f.Points[0].Date != dd("2027-01-04") || within(f.Return, c.Return, 1e-9) || !within(f.Lead, f.Account-f.Return, 1e-12) {
		t.Errorf("funding-date benchmark = %+v", f)
	}
}

func TestGovernance(t *testing.T) {
	doc := launched(t)
	gov := func(asOf string) Governance {
		t.Helper()
		v, err := BuildStrategy(doc, dd(asOf))
		if err != nil {
			t.Fatal(err)
		}
		return v.Governance
	}
	g := gov("2027-01-04")
	if g.Months != 1 || g.Switches != 0 || g.ReviewBy != dd("2029-12-31") || g.Due || g.HasBenchmark {
		t.Errorf("at launch = %+v", g)
	}
	if g := gov("2028-03-15"); g.Months != 15 {
		t.Errorf("months = %d", g.Months)
	}
	// At 36 months the review is due; without model data it cannot be made.
	if g := gov("2029-12-31"); !g.Due || g.Months != 36 || g.Status != "pending" {
		t.Errorf("at 36 months = %+v", g)
	}

	withYear(t, &doc)
	// The June 30 switch is complete once the July 1 open has passed.
	if g := gov("2027-06-30"); g.Switches != 0 {
		t.Errorf("before the open = %+v", g)
	}
	g = gov("2027-12-31")
	if g.Switches != 1 || g.Due || g.Status != "" {
		t.Errorf("after the switch = %+v", g)
	}
	if !g.HasBenchmark || g.BenchmarkAsOf != dd("2027-12-31") || !within(g.Lead, g.Account-g.Benchmark, 1e-12) || g.Benchmark == 0 {
		t.Errorf("comparison = %+v", g)
	}
	// Before any transaction there is nothing to govern.
	v, _ := BuildStrategy(store.NewDoc(), dd("2027-01-04"))
	if !v.Governance.Launch.IsZero() || v.Governance.Due {
		t.Errorf("empty = %+v", v.Governance)
	}
}

func TestStrategyView(t *testing.T) {
	doc := store.NewDoc()
	v, err := BuildStrategy(doc, dd("2026-12-22"))
	if err != nil {
		t.Fatal(err)
	}
	m := v.Models
	if m.Halt == nil || m.Halt.Date != dd("2026-12-21") || m.Need.Date != dd("2026-12-21") || len(m.MonthEnds) != 1 || len(m.Weeks) != 1 {
		t.Errorf("models = %+v", m)
	}
	if v.CPI["2026-11"] != 336.04 || len(v.Events) == 0 || v.Active.Model != strategy.WeeklyRatio {
		t.Errorf("view = %+v", v)
	}
	withYear(t, &doc)
	v, _ = BuildStrategy(doc, dd("2027-03-31"))
	m = v.Models
	if m.Halt != nil || m.Through != dd("2027-03-31") || len(m.MonthEnds) != 5 || m.Pending == nil || len(m.Cycles) != 4 {
		t.Errorf("models through March: halt %+v through %v, %d month-ends, %d cycles", m.Halt, m.Through, len(m.MonthEnds), len(m.Cycles))
	}
	if v.CPI["2027-02"] == 0 {
		t.Error("the CPI levels in the log were not filed")
	}
}

func TestObservationLog(t *testing.T) {
	doc := store.NewDoc()
	withYear(t, &doc)
	// Importing the same log again changes nothing.
	f, _ := os.Open("../paper/testdata/observations-b.csv")
	defer f.Close()
	if n, err := ImportObservations(&doc, f); err != nil || n != 0 {
		t.Errorf("second import changed %d, err %v", n, err)
	}
	// What is written back replays to the same place.
	var buf bytes.Buffer
	if err := WriteObservations(&buf, doc, dd("2027-12-31")); err != nil {
		t.Fatal(err)
	}
	again := store.NewDoc()
	if _, err := ImportObservations(&again, &buf); err != nil {
		t.Fatal(err)
	}
	a, b := Models(doc, dd("2027-12-31")), Models(again, dd("2027-12-31"))
	if a.Halt != nil || b.Halt != nil || a.CPIGuided != b.CPIGuided || a.WeeklyRatio != b.WeeklyRatio || a.Next != b.Next {
		t.Errorf("round trip: %v %v against %v %v", a.CPIGuided, a.WeeklyRatio, b.CPIGuided, b.WeeklyRatio)
	}
	for name, body := range map[string]string{
		"not a log": "date,close\n2026-12-21,5\n",
		"no rows":   strings.Join(paper.Header, ",") + "\n",
		"zero":      strings.Join(paper.Header, ",") + "\n2026-12-21,361.91,0,331.29,79.98,119.505,0,0,0,0,0,,,,,\n",
	} {
		d := store.NewDoc()
		if _, err := ImportObservations(&d, strings.NewReader(body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestTxnMutations(t *testing.T) {
	doc := store.NewDoc()
	added, err := AddTxns(&doc, buy("2027-01-04", " vti ", "10", "360"), buy("2027-01-04", "QQQ", "5", "600"))
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 2 || added[0].ID == "" || added[0].ID == added[1].ID || added[0].Symbol != "VTI" {
		t.Fatalf("added = %+v", added)
	}
	// A bad one in a batch stops the batch.
	if _, err := AddTxns(&doc, buy("2027-01-05", "VTI", "1", "1"), ledger.Txn{Kind: ledger.Buy}); err == nil || !strings.Contains(err.Error(), "transaction 2") {
		t.Errorf("err = %v", err)
	}

	id := added[0].ID
	got, err := UpdateTxn(&doc, id, buy("2027-01-05", "VTI", "12", "361"))
	if err != nil || got.ID != id || doc.Txns[0].Shares != n("12") {
		t.Errorf("update = %+v, %v", got, err)
	}
	if _, err := UpdateTxn(&doc, id, ledger.Txn{Kind: ledger.Buy}); err == nil {
		t.Error("an invalid update was accepted")
	}
	if _, err := UpdateTxn(&doc, "nope", buy("2027-01-05", "VTI", "1", "1")); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v", err)
	}
	if err := DeleteTxn(&doc, id); err != nil {
		t.Fatal(err)
	}
	if err := DeleteTxn(&doc, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v", err)
	}
}

func TestTxnCSVRoundTrip(t *testing.T) {
	doc := launched(t)
	yes := true
	mustAdd(t, &doc,
		ledger.Txn{Date: dd("2027-03-25"), Kind: ledger.Dividend, Symbol: "VTI", Amount: n("20.5"), Qualified: &yes, Note: "Q1, paid"},
		ledger.Txn{Date: dd("2027-04-01"), Kind: ledger.Sell, Symbol: "VTI", Shares: n("2.5"), Price: n("380.1234"), Fee: n("0.03"), Method: ledger.HIFO},
	)
	var buf bytes.Buffer
	if err := WriteTxnCSV(&buf, doc.Txns); err != nil {
		t.Fatal(err)
	}
	back, err := ParseTxnCSV(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != len(doc.Txns) {
		t.Fatalf("%d of %d came back", len(back), len(doc.Txns))
	}
	sorted := ledger.Sorted(doc.Txns)
	for i, b := range back {
		want := sorted[i]
		want.ID = ""
		if b.Date != want.Date || b.Kind != want.Kind || b.Symbol != want.Symbol || b.Shares != want.Shares ||
			b.Price != want.Price || b.Amount != want.Amount || b.Fee != want.Fee || b.Method != want.Method || b.Note != want.Note {
			t.Errorf("row %d = %+v, want %+v", i, b, want)
		}
		if (b.Qualified == nil) != (want.Qualified == nil) {
			t.Errorf("row %d qualified = %v", i, b.Qualified)
		}
	}
}

func TestParseTxnCSVFromABroker(t *testing.T) {
	in := "Date,Action,Ticker,Quantity,Price,Amount,Commission,Description\n" +
		"1/4/2027,Bought,vti,25,360.00,,0,first purchase\n" +
		"01/22/2027,SOLD,VTI,-5,\"$370.00\",,,\n" +
		"\n" +
		"3/25/2027,Dividend,VTI,,,22.49,,\n" +
		"4/1/2027,Withdrawal,,,,-500,,\n"
	got, err := ParseTxnCSV(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("parsed %d", len(got))
	}
	if got[0].Kind != ledger.Buy || got[0].Symbol != "VTI" || got[0].Date != dd("2027-01-04") || got[0].Note != "first purchase" {
		t.Errorf("row 1 = %+v", got[0])
	}
	if got[1].Kind != ledger.Sell || got[1].Shares != n("5") || got[1].Price != n("370") {
		t.Errorf("a signed quantity should be read as its size: %+v", got[1])
	}
	if got[3].Kind != ledger.Withdrawal || got[3].Amount != n("500") {
		t.Errorf("row 4 = %+v", got[3])
	}

	bad := map[string]string{
		"empty":       "",
		"no kind":     "date,symbol\n2027-01-04,VTI\n",
		"bad date":    "date,kind,amount\nsoon,deposit,5\n",
		"bad number":  "date,kind,amount\n2027-01-04,deposit,five\n",
		"invalid row": "date,kind,symbol\n2027-01-04,buy,VTI\n",
		"only header": "date,kind\n",
	}
	for name, in := range bad {
		if _, err := ParseTxnCSV(strings.NewReader(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestOtherMutations(t *testing.T) {
	doc := store.NewDoc()

	if n, err := PutPrices(&doc, "vti", prices.Bar{Date: dd("2026-12-22"), Close: 362, Dividend: 1.1246}); err != nil || n != 1 {
		t.Errorf("PutPrices = %d, %v", n, err)
	}
	if _, err := PutPrices(&doc, "", prices.Bar{Date: dd("2026-12-22"), Close: 1}); err == nil {
		t.Error("no symbol")
	}
	if _, err := PutPrices(&doc, "VTI", prices.Bar{Date: dd("2026-12-22"), Close: -1}); err == nil {
		t.Error("negative price")
	}
	if _, err := PutPrices(&doc, "VTI", prices.Bar{Close: 1}); err == nil {
		t.Error("no date")
	}
	cnt, err := ImportPrices(&doc, strings.NewReader("date,symbol,close\n2026-12-22,VTI,362\n2026-12-22,QQQ,612\n"), "")
	if err != nil || cnt != 1 {
		t.Errorf("import changed %d (VTI's close was already 362), err %v", cnt, err)
	}
	if err := DeletePrice(&doc, "QQQ", dd("2026-12-22")); err != nil {
		t.Error(err)
	}
	if err := DeletePrice(&doc, "QQQ", dd("2026-12-22")); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v", err)
	}

	if err := SetCPI(&doc, "2026-12", 337.5); err != nil || doc.CPI["2026-12"] != 337.5 {
		t.Errorf("SetCPI: %v", err)
	}
	if err := SetCPI(&doc, "2026-12", 0); err != nil {
		t.Error(err)
	}
	if _, ok := doc.CPI["2026-12"]; ok {
		t.Error("a zero level should remove the month")
	}
	for _, bad := range []string{"December", "2026-13", "2026-1", ""} {
		if err := SetCPI(&doc, bad, 300); err == nil {
			t.Errorf("month %q accepted", bad)
		}
	}

	s := doc.Settings
	s.Benchmarks = []string{" spy ", "SPY", "", "iau"}
	s.Tax.CollectibleSymbols = []string{"gld", "iau"}
	if err := SetSettings(&doc, s); err != nil {
		t.Fatal(err)
	}
	if strings.Join(doc.Settings.Benchmarks, ",") != "SPY,IAU" || strings.Join(doc.Settings.Tax.CollectibleSymbols, ",") != "GLD,IAU" {
		t.Errorf("settings = %+v", doc.Settings)
	}
}
