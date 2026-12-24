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
	"github.com/chinmay28/HHF/internal/market"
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

// launched is an account from before the momentum sleeve: $20,000 into
// WeeklyRatio's 90% stocks, 5% gold and 5% BOXX at the January 4, 2027
// open, as 27% VTI and 63% QQQM. The target has since become 4.5% VTI,
// 63% QQQM and 22.5% QUAL, so the account is off it by the sleeve. With no
// prices on file the models stand at the manual's snapshot, where
// WeeklyRatio is selected.
func launched(t *testing.T) store.Doc {
	t.Helper()
	doc := store.NewDoc()
	mustAdd(t, &doc,
		ledger.Txn{Date: dd("2027-01-04"), Kind: ledger.Deposit, Amount: n("20000")},
		buy("2027-01-04", "VTI", "15", "360"),
		buy("2027-01-04", "QQQM", "21", "600"),
		buy("2027-01-04", "GLDM", "3", "333"),
		buy("2027-01-04", "BOXX", "8", "125"),
	)
	return doc
}

// withCandidates files what a momentum ranking reads and the observation
// log does not hold: SOXX, XLK and QUAL from June 2026 through 2027, and
// VTI and QQQ for the months before the log begins. QUAL climbs 0.15% a
// session, SOXX is flat and XLK sags, so QUAL stays the winner at every
// quarter-end unless a test files something else on top.
func withCandidates(doc *store.Doc) {
	seed := paper.Default().Date
	qual, xlk := 40.0, 260.0
	for d := market.OnOrAfter(dd("2026-06-01")); d <= dd("2027-12-31"); d = market.Next(d) {
		qual *= 1.0015
		xlk *= 0.9995
		doc.Prices.Upsert("QUAL", prices.Bar{Date: d, Close: qual})
		doc.Prices.Upsert("XLK", prices.Bar{Date: d, Close: xlk})
		doc.Prices.Upsert("SOXX", prices.Bar{Date: d, Close: 300})
		if d <= seed {
			doc.Prices.Upsert("VTI", prices.Bar{Date: d, Close: 359.8})
			doc.Prices.Upsert("QQQ", prices.Bar{Date: d, Close: 677.9})
		}
	}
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
	// The observation log holds the reference funds, which is all the
	// models read. The account holds QQQM and GLDM, whose prices a fetch
	// would bring; here the reference funds' stand in for them.
	for ref, trade := range map[string]string{"QQQ": "QQQM", "GLD": "GLDM"} {
		doc.Prices.Upsert(trade, doc.Prices[ref]...)
	}
	withCandidates(doc)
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
	// Its own target keeps the stock funds equal; the account's is 70/30.
	if o.Active.Model != strategy.WeeklyRatio ||
		o.Active.ModelTarget != (strategy.Weights{VTI: 45, QQQ: 45, GLD: 5, BOXX: 5}) ||
		o.Active.Target != (strategy.Ticket{VTI: 27, QQQM: 63, GLDM: 5, BOXX: 5}) {
		t.Errorf("active = %+v", o.Active)
	}
	if !within(o.Models.CPIGuided, 107.17722319, 1e-8) || o.Models.Through != dd("2026-12-18") || o.Models.Marks != nil {
		t.Errorf("models = %+v", o.Models)
	}
	// December 21 is an ex-date the models need, but it has not closed
	// yet: the only thing to say is that nothing is invested.
	if len(o.Alerts) != 1 || o.Alerts[0].Level != "info" || !strings.Contains(o.Alerts[0].Text, "27% VTI, 63% QQQM, 5% GLDM, 5% BOXX") {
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
	if len(o.Alerts) != 1 || o.Alerts[0].Level != "action" || !strings.Contains(o.Alerts[0].Text, "First purchase at the 2027-01-04 open: WeeklyRatio is selected. Its target is 4.5% VTI, 63% QQQM, 22.5% QUAL, 5% GLDM, 5% BOXX.") {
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
	if !strings.Contains(alertTexts(o), "action/rebalance: Switch to CPIGuided at the 2027-07-01 open") || !strings.Contains(alertTexts(o), "Reset to 5% VTI, 70% QQQM, 25% QUAL.") {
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
	if rows["VTI"] != 5 || rows["QQQM"] != 70 || rows["QUAL"] != 25 || rows["GLDM"] != 0 || rows["BOXX"] != 0 {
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
	doc.Prices.Upsert("QQQM", prices.Bar{Date: dd("2027-01-08"), Close: 590})
	o, err := BuildOverview(doc, dd("2027-01-08"))
	if err != nil {
		t.Fatal(err)
	}
	// 5,550 + 12,390 + 999 (trade price) + 1,000 (trade price) + 1 cash.
	if o.Value != n("19940") || o.Cash != n("1") || o.Invested != n("19939") {
		t.Errorf("totals: value %v cash %v invested %v", o.Value, o.Cash, o.Invested)
	}
	if o.NetDeposits != n("20000") || o.TotalGain != n("-60") || o.Unrealized != n("-60") {
		t.Errorf("gain: net deposits %v total %v unrealized %v", o.NetDeposits, o.TotalGain, o.Unrealized)
	}
	// The eight funds' order: VTI, QQQM, the winner, gold, defense. QUAL
	// is the winner and is not held, so it has a row for its target.
	if len(o.Holdings) != 5 || o.Holdings[0].Symbol != "VTI" || o.Holdings[2].Symbol != "QUAL" || o.Holdings[4].Symbol != "BOXX" {
		t.Fatalf("holdings = %+v", o.Holdings)
	}
	if q := o.Holdings[2]; o.Active.Winner != "QUAL" || q.Target != 22.5 || q.Shares != 0 || q.Drift != -22.5 {
		t.Errorf("the sleeve: winner %q, QUAL = %+v", o.Active.Winner, q)
	}
	vti, gld := o.Holdings[0], o.Holdings[3]
	if vti.PriceFromTrade || vti.Value != n("5550") || vti.Gain != n("150") || vti.Target != 4.5 || o.Holdings[1].Target != 63 {
		t.Errorf("VTI = %+v", vti)
	}
	if !within(vti.Weight, 100*5550.0/19940, 1e-9) || !within(vti.Drift, vti.Weight-4.5, 1e-9) {
		t.Errorf("VTI weight %v drift %v", vti.Weight, vti.Drift)
	}
	if !gld.PriceFromTrade || gld.Price != 333 {
		t.Errorf("GLD has no market close and should be valued at the trade: %+v", gld)
	}
	if !within(o.Stats.Return, -0.003, 1e-9) {
		t.Errorf("return = %v, want -60 on 20,000", o.Stats.Return)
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
	if strings.Join(syms, ",") != "VTI,QQQM,QUAL,GLDM,BOXX" {
		t.Errorf("rows = %v", syms)
	}
	if o.Holdings[1].Shares != 0 || o.Holdings[1].Drift != -63 || o.Holdings[2].Drift != -22.5 {
		t.Errorf("QQQM and QUAL rows = %+v", o.Holdings[1:3])
	}
}

func TestPerformance(t *testing.T) {
	doc := launched(t)
	for _, sym := range []string{"VTI", "QQQM", "GLDM"} {
		base := map[string]float64{"VTI": 360, "QQQM": 600, "GLDM": 333}[sym]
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
	for _, k := range []string{"VTI", "QQQM", "GLDM", "mix-50-50", "mix-38-38-24"} {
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
	doc.Prices.Upsert("QQQM", prices.Bar{Date: dd("2027-06-01"), Close: 560})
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
	// QQQ is down 840; VTI's 10 remaining shares are up 400.
	if r.UnrealizedShort != n("-440") || r.UnrealizedLong != 0 {
		t.Errorf("unrealized short %v long %v", r.UnrealizedShort, r.UnrealizedLong)
	}
	// Harvesting QQQ's 840 loss: 100 offsets the gain at 52.1%, the other
	// 740 is a deduction at 48.3%, and with net investment income now below
	// zero the 3.8% surtax on the dividend goes too.
	if r.HarvestSavings != n("410.28") {
		t.Errorf("harvest savings = %v", r.HarvestSavings)
	}
	if !within(r.ShortRate, 0.521, 1e-9) || !within(r.CollectibleRate, 0.431, 1e-9) {
		t.Errorf("rates = %v %v", r.ShortRate, r.CollectibleRate)
	}
	// The guide's 1.304-point lead on the account's value, and the extra
	// short-term gain whose tax would use it up (page 22).
	value := r.Budget.Lead.Float() / HistoricalLead
	if !within(value, 20000, 1500) || !within(r.Budget.BreakEvenShortGain.Float(), r.Budget.Lead.Float()/0.521, 0.01) || r.NextCycle.Close != dd("2027-06-11") {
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
	if v.Model != strategy.WeeklyRatio || v.Problem != "" || len(v.Lines) != 5 {
		t.Fatalf("view = %+v", v)
	}
	if v.Target != (strategy.Ticket{VTI: 4.5, QQQM: 63, QUAL: 22.5, GLDM: 5, BOXX: 5}) {
		t.Errorf("target = %+v", v.Target)
	}
	if v.Lines[2].Symbol != "QUAL" || v.Lines[2].Delta != n("4500") {
		t.Errorf("the winner's line = %+v", v.Lines[2])
	}
	if v.Lines[0].Delta != n("900") || v.Lines[0].Shares != n("2.5") || v.Lines[1].Delta != n("12600") || v.Lines[1].Shares != 0 {
		t.Errorf("VTI has a price and QQQ does not: %+v", v.Lines[:2])
	}

	// After launch, a switch to CPIGuided at 80% stocks sells BOXX outright.
	doc = launched(t)
	target := strategy.Invest(strategy.SplitStocks(80), "")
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
	// 20,000 in all: 4,800 VTI, 11,200 QQQ, 4,000 gold.
	if by["GLDM"].Target != n("4000") || by["VTI"].Delta != n("-600") || by["QQQM"].Delta != n("-1400") {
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

	// A target that fails the audit is flagged but still worked out: here
	// a model's own, with the stock funds equal.
	bad := strategy.Ticket{VTI: 40, QQQM: 40, GLDM: 20}
	v, _ = BuildRebalance(doc, dd("2027-02-01"), &bad, 0)
	if !strings.Contains(v.Problem, "70% QQQM, 5% VTI and 25% in one momentum winner") || len(v.Lines) == 0 {
		t.Errorf("problem = %q", v.Problem)
	}

}

func TestRebalanceTaxAndWashWarnings(t *testing.T) {
	doc := launched(t)
	mustAdd(t, &doc, sell("2027-02-01", "GLDM", "1", "300")) // a 33 loss
	doc.Prices.Upsert("VTI", prices.Bar{Date: dd("2027-02-19"), Close: 400})
	doc.Prices.Upsert("QQQM", prices.Bar{Date: dd("2027-02-19"), Close: 600})
	doc.Prices.Upsert("GLDM", prices.Bar{Date: dd("2027-02-19"), Close: 300})
	target := strategy.Invest(strategy.SplitStocks(80), "")
	v, err := BuildRebalance(doc, dd("2027-02-19"), &target, 0)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]RebalanceLine{}
	for _, l := range v.Lines {
		by[l.Symbol] = l
	}
	if !by["GLDM"].Wash {
		t.Errorf("buying GLDM 18 days after selling it at a loss should warn: %+v", by["GLDM"])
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
	for _, k := range []string{KeyHHF2026, KeyLegacy, KeyOriginal, KeyCPIGuided, KeyWeeklyRatio, KeyCPIGuidedLegacy, KeyCPIGuidedEqual, "VTI", "mix-50-50"} {
		if _, ok := curves[k]; !ok {
			t.Fatalf("no %s curve", k)
		}
	}
	// The paper portfolios come first, in the guide's order.
	if p.Curves[0].Key != KeyHHF2026 || p.Curves[1].Key != KeyLegacy || p.Curves[6].Key != KeyCPIGuidedEqual {
		t.Errorf("order = %s, %s, ... %s", p.Curves[0].Key, p.Curves[1].Key, p.Curves[6].Key)
	}
	// Each begins at the account's own first open, at 100, and its curve
	// is the paper portfolio's growth since.
	res := Models(doc, asOf)
	last := res.Marks[len(res.Marks)-1].Funded
	for k, v := range map[string]float64{KeyHHF2026: last.HHF2026, KeyOriginal: last.Original, KeyCPIGuided: last.CPIGuided, KeyWeeklyRatio: last.WeeklyRatio, KeyCPIGuidedEqual: last.CPIGuidedEqual} {
		c := curves[k]
		if c.Points[0].Date != dd("2027-01-04") || c.AsOf != asOf || !within(c.Return, v/100-1, 1e-12) || !within(c.Lead, c.Account-c.Return, 1e-12) || c.Kind != "model" {
			t.Errorf("%s curve = %v from %v to %v", k, c.Return, c.Points[0].Date, c.AsOf)
		}
	}
	// HHF2026 was WeeklyRatio through June and CPIGuided after, so it is
	// neither model's own return, and not the equal-weight strategy's.
	h := curves[KeyHHF2026]
	for _, k := range []string{KeyOriginal, KeyCPIGuided, KeyWeeklyRatio} {
		if within(h.Return, curves[k].Return, 1e-6) {
			t.Errorf("HHF2026 = %v, the same as %s", h.Return, k)
		}
	}

	// An account that began on a day whose session is not on file has no
	// paper portfolio that began when it did, and so none to compare with.
	late := store.NewDoc()
	mustAdd(t, &late, ledger.Txn{Date: dd("2027-01-06"), Kind: ledger.Deposit, Amount: n("1000")}, buy("2027-01-06", "VTI", "2", "360"))
	withYear(t, &late)
	late.Prices.Delete("VTI", dd("2027-01-06"))
	p, err = BuildPerformance(late, asOf)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range p.Curves {
		if c.Kind == "model" {
			t.Errorf("a %s curve for an account the models did not start with", c.Key)
		}
	}
	// One funded on a Saturday starts with Monday's open.
	weekend := store.NewDoc()
	mustAdd(t, &weekend, ledger.Txn{Date: dd("2027-01-02"), Kind: ledger.Deposit, Amount: n("1000")}, buy("2027-01-04", "VTI", "2", "360"))
	withYear(t, &weekend)
	p, _ = BuildPerformance(weekend, asOf)
	if len(p.Curves) == 0 || p.Curves[0].Key != KeyHHF2026 || p.Curves[0].Points[0].Date != dd("2027-01-04") {
		t.Errorf("an account funded on a weekend has no model curves")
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
	if g.Months != 1 || g.Switches != 0 || g.ReviewBy != dd("2029-12-31") || g.Due || len(g.Checks) != 0 {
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
	// The five comparisons of the review, the deciding one first.
	if len(g.Checks) != 5 || g.Checks[0].Key != KeyCPIGuidedEqual || g.Checks[1].Key != KeyOriginal || g.Checks[2].Key != KeyLegacy || g.Checks[3].Key != KeyCPIGuided || g.Checks[4].Key != KeyCPIGuidedLegacy {
		t.Fatalf("checks = %+v", g.Checks)
	}
	for _, c := range g.Checks {
		if c.AsOf != dd("2027-12-31") || !within(c.Lead, c.Account-c.Benchmark, 1e-12) || c.Benchmark == 0 || c.Tests == "" || c.Label == "" {
			t.Errorf("check = %+v", c)
		}
	}
	// Once due, the first check decides: ahead retains, otherwise simplify.
	doc.Txns[0].Date = dd("2027-01-04")
	if g := gov("2029-12-31"); !g.Due || (g.Status != "retain" && g.Status != "simplify") || (g.Status == "retain") != (g.Checks[0].Lead > 0) {
		t.Errorf("due with a comparison = %+v", g)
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

// The guide plans a first purchase at the January 4, 2027 open, but an
// account can be funded on any day. One begun on December 22, 2026 buys the
// target then in force, is followed by paper portfolios begun the same day,
// and is reviewed on the guide's date.
func TestStartingBeforeTheGuidesLaunch(t *testing.T) {
	doc := store.NewDoc()
	mustAdd(t, &doc,
		ledger.Txn{Date: dd("2026-12-22"), Kind: ledger.Deposit, Amount: n("20000")},
		buy("2026-12-22", "VTI", "15", "358"),
		buy("2026-12-22", "QQQM", "18", "698"),
		buy("2026-12-22", "GLDM", "3", "329"),
		buy("2026-12-22", "BOXX", "8", "119.60"),
	)
	withYear(t, &doc)

	o, err := BuildOverview(doc, dd("2026-12-22"))
	if err != nil {
		t.Fatal(err)
	}
	if o.Active.Model != strategy.WeeklyRatio || o.Active.Target != (strategy.Ticket{VTI: 27, QQQM: 63, GLDM: 5, BOXX: 5}) {
		t.Errorf("active = %+v", o.Active)
	}
	if strings.Contains(alertTexts(o), "First purchase") || strings.Contains(alertTexts(o), "Nothing is invested") {
		t.Errorf("alerts:\n%s", alertTexts(o))
	}
	// The December 31 decision is an ordinary month-end for this account.
	o, _ = BuildOverview(doc, dd("2026-12-31"))
	if !strings.Contains(alertTexts(o), "info/strategy: The 2026-12-31 month-end keeps WeeklyRatio") || !strings.Contains(alertTexts(o), "Nothing to trade at the 2027-01-04 open") {
		t.Errorf("alerts:\n%s", alertTexts(o))
	}

	// The month of funding is month one, so the review falls where the
	// guide puts it for a December 2026 start: the November 2029 month-end.
	gov := func(asOf string) Governance {
		t.Helper()
		v, err := BuildStrategy(doc, dd(asOf))
		if err != nil {
			t.Fatal(err)
		}
		return v.Governance
	}
	if g := gov("2026-12-22"); g.Launch != dd("2026-12-22") || g.Months != 1 || g.ReviewBy != dd("2029-11-30") || g.Due {
		t.Errorf("at the start = %+v", g)
	}
	if g := gov("2027-01-04"); g.Months != 2 {
		t.Errorf("in January = %+v", g)
	}
	if g := gov("2029-10-31"); g.Due || g.Months != 35 {
		t.Errorf("a month early = %+v", g)
	}
	if g := gov("2029-11-30"); !g.Due || g.Months != 36 {
		t.Errorf("at 36 months = %+v", g)
	}

	// The paper portfolios begin with the account, at 100.
	p, err := BuildPerformance(doc, dd("2027-01-29"))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Curves) == 0 || p.Curves[0].Key != KeyHHF2026 || p.Curves[0].Points[0].Date != dd("2026-12-22") {
		t.Fatalf("curves = %+v", p.Curves)
	}
	g := gov("2027-01-29")
	if len(g.Checks) != 5 || g.Checks[0].AsOf != dd("2027-01-29") {
		t.Errorf("checks = %+v", g.Checks)
	}
}

func TestReviewStart(t *testing.T) {
	for _, c := range []struct{ launch, want string }{
		{"2027-01-04", "2027-01-01"}, // the month's first session
		{"2027-01-02", "2027-01-01"}, // a Saturday before it
		{"2027-01-05", "2027-01-01"},
		{"2026-12-22", "2026-12-01"}, // the guide's own start
		{"2026-12-01", "2026-12-01"},
	} {
		if got := reviewStart(dd(c.launch)); got != dd(c.want) {
			t.Errorf("reviewStart(%s) = %s, want %s", c.launch, got, c.want)
		}
	}
}

// QQQ and GLD bought before orders moved to QQQM and GLDM are the same
// exposure: they are shown against the target once, and the rebalance asks
// for no sale and no second purchase.
func TestReferenceFundsAlreadyHeld(t *testing.T) {
	doc := store.NewDoc()
	mustAdd(t, &doc,
		ledger.Txn{Date: dd("2027-01-04"), Kind: ledger.Deposit, Amount: n("20000")},
		buy("2027-01-04", "VTI", "2.5", "360"),
		buy("2027-01-04", "QUAL", "90", "50"),
		buy("2027-01-04", "QQQ", "21", "600"),
		buy("2027-01-04", "GLD", "3", "333"),
		buy("2027-01-04", "BOXX", "8", "125"),
	)
	o, err := BuildOverview(doc, dd("2027-01-04"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	target := map[string]float64{}
	for _, h := range o.Holdings {
		rows = append(rows, h.Symbol)
		target[h.Symbol] = h.Target
	}
	if strings.Join(rows, ",") != "VTI,QQQ,QUAL,GLD,BOXX" || target["QQQ"] != 63 || target["GLD"] != 5 {
		t.Errorf("rows = %v, targets = %v", rows, target)
	}
	v, err := BuildRebalance(doc, dd("2027-01-04"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range v.Lines {
		if l.Delta.Abs() > n("10") { // the cash left over, a dollar here and there
			t.Errorf("line = %+v", l)
		}
	}
	if v.Plan.Sells != 0 {
		t.Errorf("a change of ticker sold something: %+v", v.Plan)
	}
	// When the Nasdaq-100 must shrink it is the QQQ held that is sold, at
	// QQQ's price and with its tax: all 21 shares for an all-VTI target.
	doc.Prices.Upsert("QQQ", prices.Bar{Date: dd("2027-01-04"), Close: 700})
	allVTI := strategy.Ticket{VTI: 100}
	v, _ = BuildRebalance(doc, dd("2027-01-04"), &allVTI, 0)
	for _, l := range v.Lines {
		if l.Symbol == "QQQ" && (l.Shares != n("-21") || l.Price != 700 || l.Tax <= 0 || l.CountsAs != "QQQM") {
			t.Errorf("QQQ sale = %+v", l)
		}
		if l.Symbol == "QQQM" {
			t.Errorf("a QQQM line with none held: %+v", l)
		}
	}

	// Some QQQM bought since: QQQ keeps no target of its own, so the
	// 63% is counted once.
	mustAdd(t, &doc, ledger.Txn{Date: dd("2027-01-05"), Kind: ledger.Deposit, Amount: n("600")}, buy("2027-01-05", "QQQM", "2", "300"))
	o, _ = BuildOverview(doc, dd("2027-01-05"))
	target = map[string]float64{}
	for _, h := range o.Holdings {
		target[h.Symbol] = h.Target
	}
	if target["QQQM"] != 63 || target["QQQ"] != 0 || target["GLD"] != 5 {
		t.Errorf("targets with both held = %v", target)
	}
}

// The momentum sleeve through the app: the launch, a quarter-end that keeps
// the winner, one that moves it, and one whose prices are missing.
func TestMomentumSleeve(t *testing.T) {
	doc := launched(t)
	doc.Txns[0].Date = dd("2026-12-22")
	withYear(t, &doc)

	// Before the December 23 ranking there is no winner: the mix is 70/30.
	o, _ := BuildOverview(doc, dd("2026-12-22"))
	if o.Active.Winner != "" || o.Active.Target != (strategy.Ticket{VTI: 27, QQQM: 63, GLDM: 5, BOXX: 5}) {
		t.Errorf("December 22: %+v", o.Active)
	}
	// From it, QUAL holds the sleeve: the guide's December 24 target.
	o, _ = BuildOverview(doc, dd("2026-12-24"))
	if o.Active.Winner != "QUAL" || o.Active.Target != (strategy.Ticket{VTI: 4.5, QQQM: 63, QUAL: 22.5, GLDM: 5, BOXX: 5}) {
		t.Errorf("December 24: %+v", o.Active)
	}
	if msg := o.Active.Target.Check(); msg != "" {
		t.Errorf("the December 24 target fails the audit: %s", msg)
	}

	// December 31 is a ranking as well as a month-end. QUAL leads again,
	// so there is nothing to trade on January 4.
	v, err := BuildStrategy(doc, dd("2026-12-31"))
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Sleeve.Decisions) != 2 || !v.Sleeve.Decisions[0].Launch || v.NextRank.Close != dd("2027-03-31") || len(v.Candidates) != 5 {
		t.Fatalf("sleeve = %+v, next rank %+v", v.Sleeve, v.NextRank)
	}
	q := v.Sleeve.Decisions[1]
	if q.Close != dd("2026-12-31") || q.Effective != dd("2027-01-04") || q.Winner != "QUAL" || q.Changed || q.Missing != "" || len(q.Ranking) != 5 || q.Ranking[0].Trade != "QUAL" {
		t.Errorf("December 31 ranking = %+v", q)
	}
	if p := v.Models.Pending; p == nil || p.Action != paper.Hold || p.Winner != "QUAL" || p.WinnerChanged {
		t.Errorf("pending = %+v", p)
	}

	// SOXX then doubles over the first quarter, and takes the sleeve at
	// the April 1 open. Neither model's target changes: it is a rotation.
	price := 300.0
	for d := market.Next(dd("2026-12-31")); d <= dd("2027-12-31"); d = market.Next(d) {
		if d <= dd("2027-03-31") {
			price *= 1.012
		}
		doc.Prices.Upsert("SOXX", prices.Bar{Date: d, Close: price})
	}
	o, _ = BuildOverview(doc, dd("2027-03-31"))
	if o.Active.Winner != "SOXX" || o.Active.Target.SOXX == 0 || o.Active.Target.QUAL != 0 {
		t.Errorf("March 31: %+v", o.Active)
	}
	if p := o.Models.Pending; p == nil || p.Action != paper.Rotate || p.Winner != "SOXX" || !p.WinnerChanged || p.Invest != o.Active.Target {
		t.Errorf("pending = %+v", o.Models.Pending)
	}
	if !strings.Contains(alertTexts(o), "action/rebalance: The 2027-03-31 ranking moves the momentum sleeve to SOXX. WeeklyRatio stays selected.") {
		t.Errorf("alerts:\n%s", alertTexts(o))
	}
	// The winner is frozen for the quarter: nothing moves in May.
	o, _ = BuildOverview(doc, dd("2027-05-28"))
	if o.Active.Winner != "SOXX" || strings.Contains(alertTexts(o), "momentum sleeve") {
		t.Errorf("May 28: %+v\n%s", o.Active, alertTexts(o))
	}
	// A change of winner is not a change of model, and does not count
	// toward the review's five.
	v, _ = BuildStrategy(doc, dd("2027-04-05"))
	if v.Governance.Switches != 0 {
		t.Errorf("switches after a rotation = %d", v.Governance.Switches)
	}
	// The paper portfolio that holds the sleeve ran through the rotation.
	res := Models(doc, dd("2027-04-05"))
	if last := res.Marks[len(res.Marks)-1]; res.SleeveHalt != nil || last.Funded == nil || !(last.Funded.HHF2026 > 0) || last.Funded.HHF2026 == last.Funded.Legacy {
		t.Errorf("funded = %+v, halt %+v", last.Funded, res.SleeveHalt)
	}

	// With one of XLK's closes gone the June ranking cannot be made: SOXX
	// stays, and the overview says what is missing.
	doc.Prices.Delete("XLK", dd("2027-05-12"))
	o, _ = BuildOverview(doc, dd("2027-06-30"))
	if o.Active.Winner != "SOXX" || !strings.Contains(alertTexts(o), "action/prices: The 2027-06-30 momentum ranking cannot be made: XLK has no close on file for 2027-05-12") {
		t.Errorf("June 30: %+v\n%s", o.Active, alertTexts(o))
	}
}
