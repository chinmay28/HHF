package tax

import (
	"testing"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/dec"
	"github.com/chinmay28/HHF/internal/ledger"
)

func dd(s string) day.Day { return day.MustParse(s) }
func n(s string) dec.D    { return dec.MustParse(s) }

// sale builds a realized gain or loss in 2027.
func sale(symbol, gain string, long bool) ledger.Realized {
	g := n(gain)
	return ledger.Realized{
		Symbol: symbol, Sold: dd("2027-06-01"), Bought: dd("2026-01-04"), Held: dd("2026-01-04"),
		Shares: dec.One, Proceeds: n("1000") + g, Basis: n("1000"), Gain: g, LongTerm: long,
	}
}

func year(t *testing.T, p Profile, sales ...ledger.Realized) Year {
	t.Helper()
	return For(p, sales, nil, 2027)
}

// Page 22 of the guide: extra short-term gain taxed at 52.1%.
func TestGuideShortTermIllustration(t *testing.T) {
	p := Default()
	cases := []struct{ gain, tax string }{
		{"1000", "521"},
		{"2000", "1042"},
		{"3000", "1563"},
	}
	for _, c := range cases {
		if got := year(t, p, sale("VTI", c.gain, false)).Total; got != n(c.tax) {
			t.Errorf("short-term gain of %s: tax %v, want %s", c.gain, got, c.tax)
		}
	}
	if got := p.ShortRate(); got < 0.5209 || got > 0.5211 {
		t.Errorf("ShortRate = %v, want 0.521", got)
	}
}

func TestRatesByGroup(t *testing.T) {
	p := Default()
	// Long-term: 20% + 3.8% + 11.3%.
	y := year(t, p, sale("VTI", "1000", true))
	if y.Federal != n("200") || y.NIIT != n("38") || y.State != n("113") || y.Total != n("351") {
		t.Errorf("long-term: %+v", y)
	}
	// GLD long-term is a collectibles gain: 28% federal.
	y = year(t, p, sale("GLD", "1000", true))
	if y.NetCollectible != n("1000") || y.Federal != n("280") || y.Total != n("431") {
		t.Errorf("collectible: %+v", y)
	}
	// GLD short-term is ordinary like anything else.
	y = year(t, p, sale("GLD", "1000", false))
	if y.NetShort != n("1000") || y.NetCollectible != 0 || y.Total != n("521") {
		t.Errorf("GLD short-term: %+v", y)
	}
	// In a bracket below 28%, collectibles are taxed at the ordinary rate.
	low := p
	low.Ordinary = 0.22
	if got := year(t, low, sale("GLD", "1000", true)).Federal; got != n("220") {
		t.Errorf("collectible in the 22%% bracket: federal %v", got)
	}
	if got := low.LongRate(true); got < 0.3709 || got > 0.3711 {
		t.Errorf("LongRate(collectible) = %v", got)
	}
}

func TestNettingOrder(t *testing.T) {
	p := Default()

	// A short-term loss comes off collectibles gains before other long-term.
	y := year(t, p, sale("VTI", "-5000", false), sale("GLD", "3000", true), sale("QQQ", "4000", true))
	if y.NetShort != 0 || y.NetCollectible != 0 || y.NetLong != n("2000") {
		t.Errorf("short loss vs long gains: %+v", y)
	}

	// A long-term loss offsets collectibles gains, then short-term gains.
	y = year(t, p, sale("QQQ", "-6000", true), sale("GLD", "1000", true), sale("VTI", "7000", false))
	if y.NetCollectible != 0 || y.NetLong != 0 || y.NetShort != n("2000") {
		t.Errorf("long loss vs the rest: %+v", y)
	}

	// A collectibles loss is a long-term loss like any other.
	y = year(t, p, sale("GLD", "-1000", true), sale("QQQ", "2500", true))
	if y.NetLong != n("1500") || y.NetCollectible != 0 {
		t.Errorf("collectibles loss: %+v", y)
	}

	// Gains and losses inside a group net first.
	y = year(t, p, sale("VTI", "900", false), sale("QQQ", "-400", false))
	if y.ShortGain != n("900") || y.ShortLoss != n("-400") || y.NetShort != n("500") {
		t.Errorf("within short-term: %+v", y)
	}
	if y.Realized() != n("500") {
		t.Errorf("Realized = %v", y.Realized())
	}
}

func TestLossLimitAndCarryover(t *testing.T) {
	p := Default()
	y := year(t, p, sale("VTI", "-10000", false), sale("QQQ", "-2000", true))
	if y.LossDeduction != n("3000") {
		t.Errorf("deduction = %v", y.LossDeduction)
	}
	// The deduction uses the short-term loss first.
	if y.CarryOutShort != n("7000") || y.CarryOutLong != n("2000") {
		t.Errorf("carryover = %v short, %v long", y.CarryOutShort, y.CarryOutLong)
	}
	// The deduction saves tax at the ordinary and state rates.
	if y.Federal != n("-1110") || y.NIIT != 0 || y.State != n("-339") {
		t.Errorf("tax on a net loss: %+v", y)
	}

	// A small short-term loss leaves room for the long-term one.
	y = year(t, p, sale("VTI", "-1000", false), sale("QQQ", "-5000", true))
	if y.LossDeduction != n("3000") || y.CarryOutShort != 0 || y.CarryOutLong != n("3000") {
		t.Errorf("mixed loss: %+v", y)
	}

	p.LossLimit = n("1500")
	if got := year(t, p, sale("VTI", "-10000", false)).LossDeduction; got != n("1500") {
		t.Errorf("married-filing-separately limit: %v", got)
	}
}

func TestCarryoverChainsAcrossYears(t *testing.T) {
	p := Default()
	loss := sale("VTI", "-10000", false)
	gain := sale("GLD", "5000", true)
	gain.Sold = dd("2029-03-01")
	ys := Years(p, []ledger.Realized{loss, gain}, nil, 2029)
	if len(ys) != 3 {
		t.Fatalf("years = %d, want 2027 through 2029", len(ys))
	}
	// 2027: 3,000 used, 7,000 carried. 2028: nothing realized, 3,000 more used.
	if ys[1].Year != 2028 || ys[1].CarryInShort != n("7000") || ys[1].LossDeduction != n("3000") || ys[1].CarryOutShort != n("4000") {
		t.Errorf("2028 = %+v", ys[1])
	}
	// 2029: the 4,000 left comes off the collectibles gain.
	if ys[2].NetCollectible != n("1000") || ys[2].CarryOutShort != 0 {
		t.Errorf("2029 = %+v", ys[2])
	}
}

func TestCarryInFromBeforeTheLedger(t *testing.T) {
	p := Default()
	p.CarryLong = n("2500")
	y := year(t, p, sale("GLD", "1000", true), sale("QQQ", "1000", true), sale("VTI", "1000", false))
	// 1,000 off collectibles, 1,000 off other long-term, 500 off short-term.
	if y.NetCollectible != 0 || y.NetLong != 0 || y.NetShort != n("500") {
		t.Errorf("carry-in: %+v", y)
	}
	// A carryover alone still produces a year.
	if got := For(p, nil, nil, 2027); got.LossDeduction != n("2500") {
		t.Errorf("carryover with no activity: %+v", got)
	}
	if got := Years(Default(), nil, nil, 2027); got != nil {
		t.Errorf("no activity and no carryover: %+v", got)
	}
}

func TestWashSaleLossIsNotRecognized(t *testing.T) {
	s := sale("QQQ", "-1000", false)
	s.Disallowed = n("600")
	y := year(t, Default(), s)
	if y.ShortLoss != n("-400") || y.Disallowed != n("600") {
		t.Errorf("wash sale: %+v", y)
	}
}

func TestIncome(t *testing.T) {
	p := Default()
	yes, no := true, false
	income := []ledger.Income{
		{Date: dd("2027-03-25"), Kind: ledger.Dividend, Symbol: "VTI", Amount: n("100")},                 // presumed qualified
		{Date: dd("2027-03-25"), Kind: ledger.Dividend, Symbol: "TLT", Amount: n("100")},                 // presumed ordinary
		{Date: dd("2027-03-25"), Kind: ledger.Dividend, Symbol: "TLT", Amount: n("10"), Qualified: &yes}, // says otherwise
		{Date: dd("2027-03-25"), Kind: ledger.Dividend, Symbol: "VTI", Amount: n("10"), Qualified: &no},
		{Date: dd("2027-03-31"), Kind: ledger.Interest, Amount: n("50")},
		{Date: dd("2028-01-05"), Kind: ledger.Interest, Amount: n("999")}, // next year
	}
	y := For(p, nil, income, 2027)
	if y.QualifiedDividends != n("110") || y.OrdinaryDividends != n("110") || y.Interest != n("50") {
		t.Fatalf("income = %+v", y)
	}
	// 110 at 20% + 160 at 37%, and 15.1% surtax and state on all 270.
	if y.Federal != n("81.2") || y.NIIT != n("10.26") || y.State != n("30.51") {
		t.Errorf("tax on income: %+v", y)
	}
}

func TestValidate(t *testing.T) {
	if err := Default().Validate(); err != nil {
		t.Fatal(err)
	}
	bad := Default()
	bad.Ordinary = 37
	if bad.Validate() == nil {
		t.Error("37 was accepted as a rate; it should be 0.37")
	}
	bad = Default()
	bad.CarryShort = -1
	if bad.Validate() == nil {
		t.Error("a negative carryover was accepted")
	}
}
