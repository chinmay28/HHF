package tax

import (
	"testing"

	"github.com/chinmay28/HHF/internal/dec"
	"github.com/chinmay28/HHF/internal/ledger"
)

func buy(id, date, sym, shares, price string) ledger.Txn {
	return ledger.Txn{ID: id, Date: dd(date), Kind: ledger.Buy, Symbol: sym, Shares: n(shares), Price: n(price)}
}

func prices(m map[string]string) PriceFunc {
	return func(s string) (dec.D, bool) {
		v, ok := m[s]
		if !ok {
			return 0, false
		}
		return n(v), true
	}
}

func viewOf(t *testing.T, vs []LotView, id string) LotView {
	t.Helper()
	for _, v := range vs {
		if v.ID == id {
			return v
		}
	}
	t.Fatalf("no lot %s", id)
	return LotView{}
}

func TestLots(t *testing.T) {
	book, err := ledger.Replay([]ledger.Txn{
		buy("old", "2025-06-02", "VTI", "10", "300"),
		buy("young", "2027-01-04", "VTI", "10", "350"),
		buy("gold", "2025-06-02", "GLD", "10", "300"),
		buy("under", "2027-01-04", "QQQ", "10", "600"),
		buy("mute", "2027-01-04", "TLT", "10", "90"),
	}, ledger.Options{})
	if err != nil {
		t.Fatal(err)
	}
	vs := Lots(Default(), book, prices(map[string]string{"VTI": "400", "GLD": "400", "QQQ": "550"}), dd("2027-06-01"))
	if len(vs) != 5 || vs[0].Symbol != "GLD" || vs[4].ID != "young" {
		t.Fatalf("order = %+v", vs)
	}

	old := viewOf(t, vs, "old")
	if !old.LongTerm || old.DaysToLongTerm != 0 || old.Gain != n("1000") {
		t.Errorf("old = %+v", old)
	}
	if old.TaxNow != n("351") || old.WaitSaves != 0 {
		t.Errorf("old: tax %v, waiting saves %v", old.TaxNow, old.WaitSaves)
	}

	young := viewOf(t, vs, "young")
	if young.LongTerm || young.LongTermOn != dd("2028-01-05") || young.DaysToLongTerm != 218 {
		t.Errorf("young = %+v", young)
	}
	// 500 gain: 52.1% now, 35.1% once long-term.
	if young.TaxNow != n("260.5") || young.TaxIfLong != n("175.5") || young.WaitSaves != n("85") {
		t.Errorf("young: now %v, long %v, saves %v", young.TaxNow, young.TaxIfLong, young.WaitSaves)
	}

	gold := viewOf(t, vs, "gold")
	if !gold.Collectible || gold.TaxNow != n("431") {
		t.Errorf("gold = %+v", gold)
	}

	// A 500 short-term loss, with nothing else realized, saves the tax on a
	// 500 deduction: ordinary plus state, no surtax.
	under := viewOf(t, vs, "under")
	if under.Gain != n("-500") || under.TaxNow != n("-241.5") || under.WashRisk {
		t.Errorf("under = %+v", under)
	}

	if mute := viewOf(t, vs, "mute"); mute.Priced || mute.Value != 0 || mute.TaxNow != 0 {
		t.Errorf("a lot with no price should carry no figures: %+v", mute)
	}
}

func TestLotsMarginalAgainstTheYearSoFar(t *testing.T) {
	// 2,000 of short-term gain already taken this year: a 500 loss now
	// offsets it, saving the full 52.1%.
	book, err := ledger.Replay([]ledger.Txn{
		buy("a", "2027-01-04", "VTI", "10", "300"),
		{ID: "s", Date: dd("2027-03-01"), Kind: ledger.Sell, Symbol: "VTI", Shares: n("10"), Price: n("500")},
		buy("b", "2027-01-04", "QQQ", "10", "600"),
	}, ledger.Options{})
	if err != nil {
		t.Fatal(err)
	}
	vs := Lots(Default(), book, prices(map[string]string{"QQQ": "550"}), dd("2027-06-01"))
	if got := viewOf(t, vs, "b").TaxNow; got != n("-260.5") {
		t.Errorf("loss against existing gains saves %v, want 260.5", got)
	}
}

func TestLotsWashRisk(t *testing.T) {
	book, err := ledger.Replay([]ledger.Txn{
		buy("a", "2027-01-04", "QQQ", "10", "600"),
		buy("b", "2027-05-20", "QQQ", "5", "560"),
	}, ledger.Options{})
	if err != nil {
		t.Fatal(err)
	}
	vs := Lots(Default(), book, prices(map[string]string{"QQQ": "550"}), dd("2027-06-01"))
	// Selling the January lot at a loss is a wash sale against the May
	// purchase. Selling the May lot is not: the only other shares are old.
	if !viewOf(t, vs, "a").WashRisk || viewOf(t, vs, "b").WashRisk {
		t.Errorf("wash risk = %+v", vs)
	}
	// Thirty-one days after the May purchase, it no longer counts.
	vs = Lots(Default(), book, prices(map[string]string{"QQQ": "550"}), dd("2027-06-21"))
	if viewOf(t, vs, "a").WashRisk || viewOf(t, vs, "b").WashRisk {
		t.Errorf("no purchase in the window: %+v", vs)
	}
}

func TestSimulateSale(t *testing.T) {
	txns := []ledger.Txn{
		buy("old", "2025-06-02", "VTI", "10", "280"),
		buy("mid", "2026-11-02", "VTI", "10", "365"),
		buy("new", "2026-12-01", "VTI", "10", "340"),
	}
	prop := ledger.Txn{Date: dd("2027-02-01"), Symbol: "vti", Shares: n("10"), Price: n("350")}
	opts, err := SimulateSale(Default(), txns, ledger.Options{}, prop)
	if err != nil {
		t.Fatal(err)
	}
	if len(opts) != len(ledger.Methods) {
		t.Fatalf("options = %d", len(opts))
	}
	by := map[ledger.Method]SaleOption{}
	for i, o := range opts {
		by[o.Method] = o
		if i > 0 && o.Tax < opts[i-1].Tax {
			t.Errorf("options are not sorted by tax: %v after %v", o.Tax, opts[i-1].Tax)
		}
		if o.Proceeds != n("3500") || o.AfterTax != o.Proceeds-o.Tax {
			t.Errorf("%s: proceeds %v after-tax %v", o.Method, o.Proceeds, o.AfterTax)
		}
	}
	// FIFO sells the long-term lot: 700 gain at 35.1%.
	if o := by[ledger.FIFO]; o.Long != n("700") || o.Tax != n("245.7") {
		t.Errorf("fifo = %+v", o)
	}
	// LIFO sells the newest: 100 short-term gain at 52.1%.
	if o := by[ledger.LIFO]; o.Short != n("100") || o.Tax != n("52.1") {
		t.Errorf("lifo = %+v", o)
	}
	// HIFO and the tax-aware order both take the lot at a loss: 150 off
	// ordinary income.
	for _, m := range []ledger.Method{ledger.HIFO, ledger.TaxOpt} {
		if o := by[m]; o.Short != n("-150") || o.Tax != n("-72.45") || o.Parts[0].LotID != "mid" {
			t.Errorf("%s = %+v", m, o)
		}
	}
	if opts[0].Tax != n("-72.45") {
		t.Errorf("cheapest = %+v", opts[0])
	}

	// Nothing was recorded.
	if len(txns) != 3 {
		t.Error("SimulateSale changed its input")
	}

	prop.Shares = n("31")
	if _, err := SimulateSale(Default(), txns, ledger.Options{}, prop); err == nil {
		t.Error("selling more than is held should fail")
	}
	prop.Shares = 0
	if _, err := SimulateSale(Default(), txns, ledger.Options{}, prop); err == nil {
		t.Error("an empty sale should fail")
	}
}

func TestSimulateSaleSeesWashSales(t *testing.T) {
	txns := []ledger.Txn{
		buy("a", "2027-01-04", "QQQ", "10", "600"),
		buy("b", "2027-01-22", "QQQ", "10", "580"),
	}
	prop := ledger.Txn{Date: dd("2027-02-01"), Symbol: "QQQ", Shares: n("10"), Price: n("550")}
	opts, err := SimulateSale(Default(), txns, ledger.Options{}, prop)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range opts {
		if o.Disallowed == 0 || o.Short != 0 {
			t.Errorf("%s: a loss sale with a purchase ten days earlier is a wash sale: %+v", o.Method, o)
		}
	}
}

// Page 23: at $100,000 the momentum sleeve's lead over the legacy mix is
// $1,304, which $2,502 of extra short-term gain at 52.1%, or about $7,670
// moved from long-term to short-term at the 17-point difference, uses up.
func TestBudget(t *testing.T) {
	b := Budget(Default(), n("100000"), 0.01304)
	if b.Lead != n("1304") {
		t.Errorf("lead = %v", b.Lead)
	}
	if b.BreakEvenShortGain < n("2502") || b.BreakEvenShortGain > n("2504") {
		t.Errorf("break-even short-term gain = %v, want about 2,502", b.BreakEvenShortGain)
	}
	if b.BreakEvenReclassified < n("7660") || b.BreakEvenReclassified > n("7680") {
		t.Errorf("break-even reclassified = %v, want about 7,670", b.BreakEvenReclassified)
	}
	zero := Budget(Profile{}, n("100000"), 0.01304)
	if zero.BreakEvenShortGain != 0 || zero.BreakEvenReclassified != 0 {
		t.Errorf("with no tax there is no break-even: %+v", zero)
	}
}
