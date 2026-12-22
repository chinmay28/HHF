package ledger

import (
	"errors"
	"strings"
	"testing"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/dec"
)

func dd(s string) day.Day { return day.MustParse(s) }
func n(s string) dec.D    { return dec.MustParse(s) }

func buy(id, date, sym, shares, price string) Txn {
	return Txn{ID: id, Date: dd(date), Kind: Buy, Symbol: sym, Shares: n(shares), Price: n(price)}
}

func sell(id, date, sym, shares, price string) Txn {
	return Txn{ID: id, Date: dd(date), Kind: Sell, Symbol: sym, Shares: n(shares), Price: n(price)}
}

func cash(id, date string, k Kind, amount string) Txn {
	return Txn{ID: id, Date: dd(date), Kind: k, Amount: n(amount)}
}

func mustReplay(t *testing.T, txns []Txn, opt Options) *Book {
	t.Helper()
	b, err := Replay(txns, opt)
	if err != nil {
		t.Fatalf("Replay: %v", err)
	}
	return b
}

func lotByID(t *testing.T, b *Book, id string) Lot {
	t.Helper()
	for _, l := range b.Lots {
		if l.ID == id {
			return l
		}
	}
	t.Fatalf("no lot %q in %+v", id, b.Lots)
	return Lot{}
}

// The guide's first purchase (page 10): $20,000 across four funds.
func TestFirstPurchaseFromCash(t *testing.T) {
	b := mustReplay(t, []Txn{
		cash("d1", "2027-01-04", Deposit, "20000"),
		buy("b1", "2027-01-04", "VTI", "25", "360"),
		buy("b2", "2027-01-04", "QQQ", "15", "600"),
		buy("b3", "2027-01-04", "GLD", "3", "333.33"),
		{ID: "b4", Date: dd("2027-01-04"), Kind: Buy, Symbol: "BOXX", Shares: n("8.5"), Price: n("117.5"), Fee: n("1.25")},
	}, Options{})

	// 9000 + 9000 + 999.99 + 998.75 + 1.25 fee = 19999.99.
	if b.Cash != n("0.01") {
		t.Errorf("cash = %v, want 0.01", b.Cash)
	}
	if len(b.Lots) != 4 {
		t.Fatalf("lots = %d", len(b.Lots))
	}
	if got := lotByID(t, b, "b4").Basis; got != n("1000") {
		t.Errorf("BOXX basis = %v, want 1000 (price plus commission)", got)
	}
	if b.Fees != n("1.25") {
		t.Errorf("fees = %v", b.Fees)
	}
	if len(b.Flows) != 1 || b.Flows[0].Amount != n("20000") || b.Flows[0].Implied {
		t.Errorf("flows = %+v", b.Flows)
	}
	pos := b.Positions()
	if len(pos) != 4 || pos[0].Symbol != "BOXX" || pos[3].Symbol != "VTI" || pos[3].Shares != n("25") {
		t.Errorf("positions = %+v", pos)
	}
}

func TestImpliedDeposit(t *testing.T) {
	txns := []Txn{buy("b1", "2027-01-04", "VTI", "10", "360")}
	b := mustReplay(t, txns, Options{})
	if b.Cash != 0 {
		t.Errorf("cash = %v", b.Cash)
	}
	if len(b.Flows) != 1 || !b.Flows[0].Implied || b.Flows[0].Amount != n("3600") {
		t.Errorf("flows = %+v", b.Flows)
	}
	if b.Days[0].Deposits != n("3600") {
		t.Errorf("day deposits = %v", b.Days[0].Deposits)
	}

	b = mustReplay(t, txns, Options{NoImpliedDeposits: true})
	if b.Cash != n("-3600") || len(b.Flows) != 0 {
		t.Errorf("without implied deposits: cash %v flows %+v", b.Cash, b.Flows)
	}
}

// A rebalance sells and buys on one day. The purchase may be recorded first;
// the day's sales still pay for it.
func TestSameDayRebalanceNeedsNoDeposit(t *testing.T) {
	b := mustReplay(t, []Txn{
		buy("b1", "2027-01-04", "GLD", "10", "300"),
		buy("b2", "2027-01-22", "VTI", "5", "300"),
		sell("s1", "2027-01-22", "GLD", "5", "310"),
	}, Options{})
	if b.Cash != n("50") {
		t.Errorf("cash = %v, want 50", b.Cash)
	}
	if len(b.Flows) != 1 {
		t.Errorf("flows = %+v, want only the first day's", b.Flows)
	}
}

func TestSellSplitsBasisAndProceeds(t *testing.T) {
	b := mustReplay(t, []Txn{
		{ID: "b1", Date: dd("2027-01-04"), Kind: Buy, Symbol: "VTI", Shares: n("3"), Price: n("333.33"), Fee: n("0.02")},
		{ID: "s1", Date: dd("2027-03-01"), Kind: Sell, Symbol: "VTI", Shares: n("1"), Price: n("350"), Fee: n("0.01")},
		sell("s2", "2027-03-02", "VTI", "1", "350"),
		sell("s3", "2027-03-03", "VTI", "1", "350"),
	}, Options{})
	if len(b.Sales) != 3 || len(b.Lots) != 0 {
		t.Fatalf("sales %d lots %d", len(b.Sales), len(b.Lots))
	}
	var basis, proceeds dec.D
	for _, s := range b.Sales {
		basis += s.Basis
		proceeds += s.Proceeds
		if s.Gain != s.Proceeds-s.Basis {
			t.Errorf("gain %v != proceeds %v - basis %v", s.Gain, s.Proceeds, s.Basis)
		}
		if s.LongTerm {
			t.Errorf("a two-month holding is short-term")
		}
	}
	if basis != n("1000.01") {
		t.Errorf("basis across the sales = %v, want the lot's 1000.01", basis)
	}
	if proceeds != n("1049.99") {
		t.Errorf("proceeds = %v", proceeds)
	}
	// Nothing was deposited, so the purchase was an implied deposit and the
	// cash is the three sales' proceeds.
	if b.Cash != n("1049.99") {
		t.Errorf("cash = %v", b.Cash)
	}
}

func threeLots() []Txn {
	return []Txn{
		buy("old", "2025-06-02", "VTI", "10", "280"), // long-term by 2027, big gain
		buy("mid", "2026-11-02", "VTI", "10", "365"), // short-term, loss at 350
		buy("new", "2026-12-01", "VTI", "10", "340"), // short-term, small gain
	}
}

func TestLotMethods(t *testing.T) {
	cases := []struct {
		method Method
		want   []string // lot ids in the order sold
	}{
		{FIFO, []string{"old", "mid", "new"}},
		{LIFO, []string{"new", "mid", "old"}},
		{HIFO, []string{"mid", "new", "old"}},
		// Loss first, then the long-term gain, then the short-term gain.
		{TaxOpt, []string{"mid", "old", "new"}},
	}
	for _, c := range cases {
		txns := append(threeLots(), sell("s", "2027-02-01", "VTI", "25", "350"))
		b := mustReplay(t, txns, Options{Method: c.method, NoWashSales: true})
		var got []string
		for _, s := range b.Sales {
			got = append(got, s.LotID)
		}
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%s sold %v, want %v", c.method, got, c.want)
		}
		last := b.Sales[len(b.Sales)-1]
		if last.Shares != n("5") {
			t.Errorf("%s: last lot gave %v shares, want 5", c.method, last.Shares)
		}
		if len(b.Lots) != 1 || b.Lots[0].Shares != n("5") {
			t.Errorf("%s: left %+v", c.method, b.Lots)
		}
	}
}

func TestSaleMethodOverridesDefault(t *testing.T) {
	s := sell("s", "2027-02-01", "VTI", "10", "350")
	s.Method = LIFO
	b := mustReplay(t, append(threeLots(), s), Options{Method: FIFO, NoWashSales: true})
	if b.Sales[0].LotID != "new" {
		t.Errorf("sold %s, want the newest lot", b.Sales[0].LotID)
	}
}

func TestSpecificLots(t *testing.T) {
	s := sell("s", "2027-02-01", "VTI", "12", "350")
	s.Lots = []LotPick{{LotID: "new", Shares: n("4")}, {LotID: "mid", Shares: n("6")}}
	b := mustReplay(t, append(threeLots(), s), Options{NoWashSales: true})
	// 4 from new, 6 from mid, and the 2 left over by FIFO from old.
	want := map[string]string{"new": "4", "mid": "6", "old": "2"}
	if len(b.Sales) != 3 {
		t.Fatalf("sales = %+v", b.Sales)
	}
	for _, r := range b.Sales {
		if r.Shares != n(want[r.LotID]) {
			t.Errorf("lot %s gave %v, want %s", r.LotID, r.Shares, want[r.LotID])
		}
	}

	s.Lots = []LotPick{{LotID: "gone", Shares: n("1")}}
	if _, err := Replay(append(threeLots(), s), Options{}); err == nil || !strings.Contains(err.Error(), "gone") {
		t.Errorf("unknown lot: err = %v", err)
	}
	s.Lots = []LotPick{{LotID: "new", Shares: n("11")}}
	if _, err := Replay(append(threeLots(), s), Options{}); err == nil {
		t.Error("taking 11 shares from a 10-share lot should fail")
	}
}

func TestOversellNamesTheTransaction(t *testing.T) {
	_, err := Replay([]Txn{
		buy("b1", "2027-01-04", "VTI", "10", "360"),
		sell("s1", "2027-01-05", "VTI", "10.000001", "360"),
	}, Options{})
	var te *TxnError
	if !errors.As(err, &te) || te.ID != "s1" {
		t.Fatalf("err = %v, want a TxnError for s1", err)
	}
	// Selling before the purchase's date is also an oversell.
	_, err = Replay([]Txn{
		buy("b1", "2027-01-04", "VTI", "10", "360"),
		sell("s1", "2027-01-03", "VTI", "1", "360"),
	}, Options{})
	if err == nil {
		t.Fatal("a sale dated before the purchase should fail")
	}
}

func TestLongTermBoundary(t *testing.T) {
	cases := []struct {
		bought, sold string
		long         bool
	}{
		{"2027-01-04", "2028-01-04", false}, // exactly a year: not more than one
		{"2027-01-04", "2028-01-05", true},
		{"2027-02-28", "2028-02-29", false}, // bought on a month's last day
		{"2027-02-28", "2028-03-01", true},
		{"2028-02-29", "2029-02-28", false},
		{"2028-02-29", "2029-03-01", true},
		{"2028-02-28", "2029-02-28", false},
		{"2028-02-28", "2029-03-01", true},
		{"2026-12-31", "2027-12-31", false},
		{"2026-12-31", "2028-01-01", true},
	}
	for _, c := range cases {
		b := mustReplay(t, []Txn{
			buy("b", c.bought, "VTI", "1", "100"),
			sell("s", c.sold, "VTI", "1", "110"),
		}, Options{})
		if got := b.Sales[0].LongTerm; got != c.long {
			t.Errorf("bought %s sold %s: long-term = %v, want %v", c.bought, c.sold, got, c.long)
		}
	}
	if got := LongTermFrom(dd("2027-01-04")); got != dd("2028-01-05") {
		t.Errorf("LongTermFrom = %v", got)
	}
}

func TestWashSaleReplacementBoughtAfter(t *testing.T) {
	b := mustReplay(t, []Txn{
		buy("b1", "2027-01-04", "QQQ", "100", "10"),
		sell("s1", "2027-02-01", "QQQ", "100", "8"),
		buy("b2", "2027-02-15", "QQQ", "100", "8.5"),
	}, Options{})
	s := b.Sales[0]
	if s.Gain != n("-200") || s.Disallowed != n("200") || s.Recognized() != 0 {
		t.Fatalf("sale = %+v", s)
	}
	l := lotByID(t, b, "b2~1")
	if l.Basis != n("1050") || l.WashAdj != n("200") {
		t.Errorf("replacement basis = %v (wash %v), want 1050 (200)", l.Basis, l.WashAdj)
	}
	// The sold shares were held 28 days, which the replacement takes over.
	if l.Held != dd("2027-01-18") || l.Bought != dd("2027-02-15") {
		t.Errorf("replacement held from %v, bought %v", l.Held, l.Bought)
	}

	// Selling the replacement recovers the deferred loss.
	b = mustReplay(t, []Txn{
		buy("b1", "2027-01-04", "QQQ", "100", "10"),
		sell("s1", "2027-02-01", "QQQ", "100", "8"),
		buy("b2", "2027-02-15", "QQQ", "100", "8.5"),
		sell("s2", "2027-06-01", "QQQ", "100", "9"),
	}, Options{})
	if got := b.Sales[1].Recognized(); got != n("-150") {
		t.Errorf("second sale recognizes %v, want -150 (900 less the 1050 basis)", got)
	}
	var total dec.D
	for _, s := range b.Sales {
		total += s.Recognized()
	}
	if total != n("-150") {
		t.Errorf("recognized in all = %v; the economic result is -150", total)
	}
}

func TestWashSalePartialReplacement(t *testing.T) {
	b := mustReplay(t, []Txn{
		buy("b1", "2027-01-04", "QQQ", "100", "10"),
		sell("s1", "2027-02-01", "QQQ", "100", "8"),
		buy("b2", "2027-02-10", "QQQ", "40", "8"),
	}, Options{})
	if got := b.Sales[0].Disallowed; got != n("80") {
		t.Errorf("disallowed = %v, want 80 (40 of the 100 shares replaced)", got)
	}
	if got := b.Sales[0].Recognized(); got != n("-120") {
		t.Errorf("recognized = %v", got)
	}
}

func TestWashSaleReplacementBoughtBefore(t *testing.T) {
	b := mustReplay(t, []Txn{
		buy("b1", "2027-01-04", "QQQ", "100", "10"),
		buy("b2", "2027-01-20", "QQQ", "60", "9"),
		sell("s1", "2027-01-25", "QQQ", "100", "8"), // FIFO: all from b1
	}, Options{})
	s := b.Sales[0]
	if s.LotID != "b1" || s.Disallowed != n("120") {
		t.Fatalf("sale = %+v, want 120 disallowed (60 replacement shares)", s)
	}
	l := lotByID(t, b, "b2")
	if l.Basis != n("660") || l.Held != dd("2026-12-30") {
		t.Errorf("replacement = %+v", l)
	}
}

func TestWashSaleSplitsAPartlyUsedLot(t *testing.T) {
	b := mustReplay(t, []Txn{
		buy("b1", "2027-01-04", "QQQ", "50", "10"),
		buy("b2", "2027-01-20", "QQQ", "100", "9"),
		sell("s1", "2027-01-25", "QQQ", "50", "8"),
	}, Options{})
	if got := b.Sales[0].Disallowed; got != n("100") {
		t.Fatalf("disallowed = %v", got)
	}
	if len(b.Lots) != 2 {
		t.Fatalf("lots = %+v", b.Lots)
	}
	var shares, basis, wash dec.D
	for _, l := range b.Lots {
		shares += l.Shares
		basis += l.Basis
		wash += l.WashAdj
	}
	if shares != n("100") || basis != n("1000") || wash != n("100") {
		t.Errorf("lots hold %v shares at %v (wash %v), want 100 at 1000 (100)", shares, basis, wash)
	}
}

func TestNoWashSale(t *testing.T) {
	cases := map[string][]Txn{
		"part of one lot sold, nothing else bought": {
			buy("b1", "2027-01-04", "QQQ", "100", "10"),
			sell("s1", "2027-01-10", "QQQ", "50", "8"),
		},
		"repurchase 31 days later": {
			buy("b1", "2027-01-04", "QQQ", "100", "10"),
			sell("s1", "2027-02-01", "QQQ", "100", "8"),
			buy("b2", "2027-03-04", "QQQ", "100", "8"),
		},
		"earlier purchase 31 days before": {
			buy("b1", "2026-12-01", "QQQ", "100", "10"),
			buy("b2", "2027-01-01", "QQQ", "100", "10"),
			{ID: "s1", Date: dd("2027-02-01"), Kind: Sell, Symbol: "QQQ", Shares: n("100"), Price: n("8"),
				Lots: []LotPick{{LotID: "b1", Shares: n("100")}}},
		},
		"a different fund": {
			buy("b1", "2027-01-04", "QQQ", "100", "10"),
			sell("s1", "2027-02-01", "QQQ", "100", "8"),
			buy("b2", "2027-02-02", "VTI", "100", "8"),
		},
		"a gain": {
			buy("b1", "2027-01-04", "QQQ", "100", "10"),
			sell("s1", "2027-02-01", "QQQ", "100", "12"),
			buy("b2", "2027-02-02", "QQQ", "100", "12"),
		},
	}
	for name, txns := range cases {
		b := mustReplay(t, txns, Options{})
		for _, s := range b.Sales {
			if s.Disallowed != 0 {
				t.Errorf("%s: disallowed %v", name, s.Disallowed)
			}
		}
	}
}

// WeeklyRatio trades every 28 days, inside the 30-day window (guide, page 22).
func TestFourWeekCycleIsInsideTheWashWindow(t *testing.T) {
	txns := []Txn{
		buy("b1", "2027-01-04", "GLD", "10", "330"),
		sell("s1", "2027-01-22", "GLD", "10", "300"),
		buy("b2", "2027-02-19", "GLD", "10", "305"), // the next eligible close
	}
	b := mustReplay(t, txns, Options{})
	if got := b.Sales[0].Disallowed; got != n("300") {
		t.Errorf("disallowed = %v, want the whole 300 loss", got)
	}
	b = mustReplay(t, txns, Options{NoWashSales: true})
	if got := b.Sales[0].Disallowed; got != 0 {
		t.Errorf("with wash sales off: disallowed = %v", got)
	}
}

func TestEachShareReplacesOnce(t *testing.T) {
	b := mustReplay(t, []Txn{
		buy("b1", "2027-01-04", "QQQ", "100", "10"),
		sell("s1", "2027-02-01", "QQQ", "50", "8"),
		sell("s2", "2027-02-02", "QQQ", "50", "8"),
		buy("b2", "2027-02-10", "QQQ", "60", "8"),
	}, Options{})
	// 60 replacement shares cover the first sale's 50 and 10 of the second.
	if b.Sales[0].Disallowed != n("100") || b.Sales[1].Disallowed != n("20") {
		t.Errorf("disallowed = %v and %v, want 100 and 20", b.Sales[0].Disallowed, b.Sales[1].Disallowed)
	}
	var basis dec.D
	for _, l := range b.Lots {
		basis += l.Basis
	}
	if basis != n("600") {
		t.Errorf("replacement basis = %v, want 480 + 120", basis)
	}
}

func TestSplit(t *testing.T) {
	b := mustReplay(t, []Txn{
		buy("b1", "2027-01-04", "VTI", "10", "360"),
		{ID: "x1", Date: dd("2027-06-01"), Kind: Split, Symbol: "VTI", Shares: n("2")},
		sell("s1", "2027-06-02", "VTI", "5", "185"),
	}, Options{})
	if got := b.Lots[0].Shares; got != n("15") {
		t.Errorf("shares after split and sale = %v, want 15", got)
	}
	if got := b.Sales[0].Basis; got != n("900") {
		t.Errorf("basis of 5 post-split shares = %v, want a quarter of 3600", got)
	}
}

func TestIncomeFeesAndWithdrawals(t *testing.T) {
	q := true
	b := mustReplay(t, []Txn{
		cash("d1", "2027-01-04", Deposit, "1000"),
		{ID: "v1", Date: dd("2027-03-25"), Kind: Dividend, Symbol: "VTI", Amount: n("11.25"), Qualified: &q},
		cash("i1", "2027-03-31", Interest, "2.5"),
		cash("f1", "2027-04-01", Fee, "1"),
		cash("w1", "2027-04-02", Withdrawal, "100"),
	}, Options{})
	if b.Cash != n("912.75") {
		t.Errorf("cash = %v", b.Cash)
	}
	if len(b.Income) != 2 || b.Income[0].Qualified == nil || !*b.Income[0].Qualified || b.Income[1].Kind != Interest {
		t.Errorf("income = %+v", b.Income)
	}
	if b.Fees != n("1") {
		t.Errorf("fees = %v", b.Fees)
	}
	if len(b.Flows) != 2 || b.Flows[1].Amount != n("-100") {
		t.Errorf("flows = %+v", b.Flows)
	}
	last := b.Days[len(b.Days)-1]
	if last.Date != dd("2027-04-02") || last.Withdrawals != n("100") || last.Deposits != 0 {
		t.Errorf("last day = %+v", last)
	}
}

func TestReplayIsPureAndOrdersByDate(t *testing.T) {
	txns := []Txn{
		sell("s1", "2027-02-01", "VTI", "1", "370"),
		buy("b1", "2027-01-04", "VTI", "1", "360"),
	}
	b := mustReplay(t, txns, Options{})
	if txns[0].ID != "s1" {
		t.Error("Replay reordered its input")
	}
	if len(b.Days) != 2 || b.Days[0].Date != dd("2027-01-04") {
		t.Errorf("days = %+v", b.Days)
	}
	if b.Days[0].Shares["VTI"] != n("1") || b.Days[1].Shares["VTI"] != 0 {
		t.Errorf("day shares = %+v", b.Days)
	}
}

func TestValidate(t *testing.T) {
	bad := []Txn{
		{Kind: Buy, Symbol: "VTI", Shares: n("1"), Price: n("1")},                        // no date
		{Date: dd("2027-01-04"), Kind: Buy, Shares: n("1"), Price: n("1")},               // no symbol
		{Date: dd("2027-01-04"), Kind: Buy, Symbol: "VTI", Price: n("1")},                // no shares
		{Date: dd("2027-01-04"), Kind: Sell, Symbol: "VTI", Shares: n("1"), Price: -1},   // negative price
		{Date: dd("2027-01-04"), Kind: Sell, Symbol: "VTI", Shares: n("1"), Method: "x"}, // unknown method
		{Date: dd("2027-01-04"), Kind: Dividend, Symbol: "VTI"},                          // no amount
		{Date: dd("2027-01-04"), Kind: Deposit},                                          // no amount
		{Date: dd("2027-01-04"), Kind: Split, Symbol: "VTI", Shares: n("1")},             // 1-for-1
		{Date: dd("2027-01-04"), Kind: "gift", Amount: n("1")},                           // unknown kind
		{Date: dd("2027-01-04"), Kind: Sell, Symbol: "VTI", Shares: n("1"),
			Lots: []LotPick{{LotID: "a", Shares: n("2")}}}, // lots exceed the sale
	}
	for i, tx := range bad {
		if err := tx.Validate(); err == nil {
			t.Errorf("case %d: %+v validated", i, tx)
		}
	}
	if _, err := Replay([]Txn{
		buy("a", "2027-01-04", "VTI", "1", "1"),
		buy("a", "2027-01-05", "VTI", "1", "1"),
	}, Options{}); err == nil {
		t.Error("duplicate ids should fail")
	}
	if _, err := Replay(nil, Options{Method: "random"}); err == nil {
		t.Error("an unknown default method should fail")
	}
}

func TestNormalize(t *testing.T) {
	q := true
	got := Txn{
		Kind: Deposit, Symbol: " vti ", Shares: n("3"), Price: n("2"), Amount: n("10"),
		Method: LIFO, Qualified: &q, Note: "  first  ",
	}.Normalize()
	if got.Symbol != "" || got.Shares != 0 || got.Price != 0 || got.Method != "" || got.Qualified != nil {
		t.Errorf("a deposit kept trade fields: %+v", got)
	}
	if got.Amount != n("10") || got.Note != "first" {
		t.Errorf("normalize dropped the wrong things: %+v", got)
	}
	if got := (Txn{Kind: Buy, Symbol: " qqq "}).Normalize().Symbol; got != "QQQ" {
		t.Errorf("symbol = %q", got)
	}
}
