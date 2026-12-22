package ledger

import (
	"fmt"
	"sort"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/dec"
)

// WashWindow is how many days either side of a loss sale a purchase of the
// same security makes it a wash sale.
const WashWindow = 30

// Options choose how Replay treats the things a transaction list leaves open.
// The zero value is the usual choice: FIFO, wash sales applied, and a
// purchase that cash does not cover treated as money deposited that day.
type Options struct {
	// Method chooses lots for a sale that names neither lots nor a method.
	// Empty means FIFO, which is what a broker assumes unless told otherwise.
	Method Method
	// NoWashSales leaves losses as realized, with no wash-sale adjustment.
	NoWashSales bool
	// NoImpliedDeposits lets cash go negative rather than assuming that a
	// purchase beyond the cash on hand was funded from outside.
	NoImpliedDeposits bool
}

// Lot is shares bought together and still held.
type Lot struct {
	ID     string  `json:"id"`
	TxnID  string  `json:"txnId"` // the purchase it came from
	Symbol string  `json:"symbol"`
	Bought day.Day `json:"bought"`
	// Held is the day the tax holding period counts from: Bought, or earlier
	// when a wash sale carried over the holding period of the shares sold.
	Held   day.Day `json:"held"`
	Shares dec.D   `json:"shares"`
	// Basis is the lot's whole cost: price, commission, and any loss a wash
	// sale moved onto it.
	Basis dec.D `json:"basis"`
	// WashAdj is the part of Basis that a wash sale added.
	WashAdj dec.D `json:"washAdj,omitempty"`
}

// Realized is the part of one sale that came from one lot.
type Realized struct {
	TxnID    string  `json:"txnId"`
	LotID    string  `json:"lotId"`
	Symbol   string  `json:"symbol"`
	Bought   day.Day `json:"bought"`
	Held     day.Day `json:"held"`
	Sold     day.Day `json:"sold"`
	Shares   dec.D   `json:"shares"`
	Proceeds dec.D   `json:"proceeds"`
	Basis    dec.D   `json:"basis"`
	// Gain is Proceeds less Basis: what the sale made or lost.
	Gain dec.D `json:"gain"`
	// Disallowed is the part of a loss the wash-sale rule defers, as a
	// positive amount. It has been added to the basis of the replacement lot.
	Disallowed dec.D `json:"disallowed,omitempty"`
	// LongTerm is true when the shares were held more than one year.
	LongTerm bool `json:"longTerm"`
}

// Recognized is the gain or loss that counts for tax this year: the gain,
// with any loss a wash sale disallowed taken back out.
func (r Realized) Recognized() dec.D { return r.Gain + r.Disallowed }

// Income is cash a holding paid.
type Income struct {
	TxnID  string  `json:"txnId"`
	Date   day.Day `json:"date"`
	Kind   Kind    `json:"kind"` // Dividend or Interest
	Symbol string  `json:"symbol,omitempty"`
	Amount dec.D   `json:"amount"`
	// Qualified is what the transaction said about a dividend's tax
	// character, or nil if it did not say.
	Qualified *bool `json:"qualified,omitempty"`
}

// Flow is money crossing the account's edge: positive in, negative out.
// Returns are measured around these, so that a deposit is not counted as a
// gain.
type Flow struct {
	Date   day.Day `json:"date"`
	Amount dec.D   `json:"amount"`
	TxnID  string  `json:"txnId,omitempty"`
	// Implied marks a deposit nobody recorded: cash that a purchase needed
	// and the account did not have.
	Implied bool `json:"implied,omitempty"`
}

// DayState is the account at the end of a day on which something happened.
type DayState struct {
	Date   day.Day          `json:"date"`
	Cash   dec.D            `json:"cash"`
	Shares map[string]dec.D `json:"shares"`
	// Deposits and Withdrawals are the day's external flows, both positive.
	Deposits    dec.D `json:"deposits,omitempty"`
	Withdrawals dec.D `json:"withdrawals,omitempty"`
}

// Book is everything Replay derives from a transaction list.
type Book struct {
	Cash   dec.D      `json:"cash"`
	Lots   []Lot      `json:"lots"`   // open lots, oldest first
	Sales  []Realized `json:"sales"`  // in the order they were realized
	Income []Income   `json:"income"` // dividends and interest
	Flows  []Flow     `json:"flows"`  // deposits and withdrawals
	// Fees is every commission and account fee paid, for the record; each is
	// already in a basis, a sale's proceeds, or Cash.
	Fees dec.D      `json:"fees"`
	Days []DayState `json:"days"` // one entry per day with a transaction
}

// Position is every open lot of one symbol added up.
type Position struct {
	Symbol string `json:"symbol"`
	Shares dec.D  `json:"shares"`
	Basis  dec.D  `json:"basis"`
}

// Positions adds the open lots up by symbol, in symbol order.
func (b *Book) Positions() []Position {
	by := map[string]*Position{}
	for _, l := range b.Lots {
		p := by[l.Symbol]
		if p == nil {
			p = &Position{Symbol: l.Symbol}
			by[l.Symbol] = p
		}
		p.Shares += l.Shares
		p.Basis += l.Basis
	}
	out := make([]Position, 0, len(by))
	for _, p := range by {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Symbol < out[j].Symbol })
	return out
}

// LongTermFrom returns the first day on which shares whose holding period
// started on held can be sold as a long-term holding.
//
// The holding period counts from the day after the purchase and must run to
// more than a year, so shares bought on January 4 are long-term on January 5
// of the next year. A purchase on the last day of February is long-term on
// March 1 (Rev. Rul. 66-7), which falls out of counting from the day after.
func LongTermFrom(held day.Day) day.Day {
	y, m, d := held.Add(1).Date()
	return day.Of(y+1, m, d)
}

// lot is a Lot while Replay is working on it.
type lot struct {
	Lot
	seq int
	// repl is how many of these shares have already stood as the replacement
	// in a wash sale. A share can replace only once.
	repl dec.D
}

// washAdj is a wash-sale adjustment waiting for the purchase it lands on.
type washAdj struct {
	shares dec.D
	basis  dec.D
	tack   int // days of holding period carried over
}

type replay struct {
	opt     Options
	txns    []Txn
	book    *Book
	lots    []*lot
	seq     int
	pending map[string][]washAdj // by the future purchase's transaction id
	selling map[*lot]dec.D       // the lots the sale in hand takes from
	dayIn   dec.D
	dayOut  dec.D
}

// Replay applies the transactions in date order and returns the resulting
// book. It fails, naming the transaction, if one is invalid on its own or
// asks for something the account cannot do: selling shares it does not hold,
// or naming a lot that is not there.
//
// Replay does not modify txns and has no other input, so the same list and
// options always give the same book.
func Replay(txns []Txn, opt Options) (*Book, error) {
	if opt.Method == "" {
		opt.Method = FIFO
	}
	if !opt.Method.Valid() {
		return nil, fmt.Errorf("unknown lot method %q", opt.Method)
	}
	r := &replay{
		opt:     opt,
		txns:    Sorted(txns),
		book:    &Book{Lots: []Lot{}, Sales: []Realized{}, Income: []Income{}, Flows: []Flow{}, Days: []DayState{}},
		pending: map[string][]washAdj{},
	}
	seen := map[string]bool{}
	for _, t := range r.txns {
		if err := t.Validate(); err != nil {
			return nil, &TxnError{ID: t.ID, Err: err}
		}
		if t.ID != "" {
			if seen[t.ID] {
				return nil, &TxnError{ID: t.ID, Err: fmt.Errorf("the id is used twice")}
			}
			seen[t.ID] = true
		}
	}
	for i := 0; i < len(r.txns); {
		date := r.txns[i].Date
		for ; i < len(r.txns) && r.txns[i].Date == date; i++ {
			if err := r.apply(i); err != nil {
				return nil, &TxnError{ID: r.txns[i].ID, Err: err}
			}
		}
		r.endDay(date)
	}
	for _, l := range r.lots {
		r.book.Lots = append(r.book.Lots, l.Lot)
	}
	return r.book, nil
}

func (r *replay) apply(i int) error {
	t := r.txns[i]
	b := r.book
	switch t.Kind {
	case Buy:
		cost := t.Shares.Mul(t.Price).RoundCents() + t.Fee
		b.Cash -= cost
		b.Fees += t.Fee
		r.open(t, cost)
	case Sell:
		return r.sell(i)
	case Dividend, Interest:
		b.Cash += t.Amount
		b.Income = append(b.Income, Income{
			TxnID: t.ID, Date: t.Date, Kind: t.Kind, Symbol: t.Symbol,
			Amount: t.Amount, Qualified: t.Qualified,
		})
	case Deposit:
		b.Cash += t.Amount
		r.dayIn += t.Amount
		b.Flows = append(b.Flows, Flow{Date: t.Date, Amount: t.Amount, TxnID: t.ID})
	case Withdrawal:
		b.Cash -= t.Amount
		r.dayOut += t.Amount
		b.Flows = append(b.Flows, Flow{Date: t.Date, Amount: -t.Amount, TxnID: t.ID})
	case Fee:
		b.Cash -= t.Amount
		b.Fees += t.Amount
	case Split:
		for _, l := range r.lots {
			if l.Symbol == t.Symbol {
				l.Shares = l.Shares.Mul(t.Shares)
				l.repl = l.repl.Mul(t.Shares)
			}
		}
	}
	return nil
}

// open adds the lot a purchase creates. Shares that an earlier loss sale
// named as its replacement become a lot of their own, carrying the
// disallowed loss in their basis and the sold shares' holding period.
func (r *replay) open(t Txn, cost dec.D) {
	shares, basis := t.Shares, cost
	n := 0
	for _, a := range r.pending[t.ID] {
		part := basis.MulDiv(a.shares, shares)
		n++
		r.seq++
		r.lots = append(r.lots, &lot{
			Lot: Lot{
				ID: fmt.Sprintf("%s~%d", t.ID, n), TxnID: t.ID, Symbol: t.Symbol,
				Bought: t.Date, Held: t.Date.Add(-a.tack),
				Shares: a.shares, Basis: part + a.basis, WashAdj: a.basis,
			},
			seq:  r.seq,
			repl: a.shares,
		})
		shares -= a.shares
		basis -= part
	}
	delete(r.pending, t.ID)
	if shares > 0 {
		r.seq++
		r.lots = append(r.lots, &lot{
			Lot: Lot{ID: t.ID, TxnID: t.ID, Symbol: t.Symbol, Bought: t.Date, Held: t.Date, Shares: shares, Basis: basis},
			seq: r.seq,
		})
	}
}

type match struct {
	l      *lot
	shares dec.D
}

func (r *replay) sell(i int) error {
	t := r.txns[i]
	var held []*lot
	var have dec.D
	for _, l := range r.lots {
		if l.Symbol == t.Symbol {
			held = append(held, l)
			have += l.Shares
		}
	}
	if have < t.Shares {
		return fmt.Errorf("sells %s %s but only %s are held on %s", t.Shares, t.Symbol, have, t.Date)
	}
	proceeds := t.Shares.Mul(t.Price).RoundCents() - t.Fee
	r.book.Cash += proceeds
	r.book.Fees += t.Fee

	// Named lots first, then the method for whatever is left.
	var matches []match
	left := t.Shares
	taken := map[*lot]dec.D{}
	for _, p := range t.Lots {
		var found *lot
		for _, l := range held {
			if l.ID == p.LotID {
				found = l
				break
			}
		}
		if found == nil {
			return fmt.Errorf("names lot %s, which is not an open %s lot on %s", p.LotID, t.Symbol, t.Date)
		}
		if taken[found]+p.Shares > found.Shares {
			return fmt.Errorf("takes %s shares from lot %s, which holds %s", taken[found]+p.Shares, found.ID, found.Shares)
		}
		taken[found] += p.Shares
		matches = append(matches, match{found, p.Shares})
		left -= p.Shares
	}
	if left > 0 {
		method := t.Method
		if method == "" {
			method = r.opt.Method
		}
		netPrice := proceeds.Div(t.Shares)
		for _, l := range ordered(held, method, netPrice, t.Date) {
			avail := l.Shares - taken[l]
			if avail <= 0 {
				continue
			}
			n := min(avail, left)
			taken[l] += n
			matches = append(matches, match{l, n})
			left -= n
			if left == 0 {
				break
			}
		}
	}

	r.selling = taken
	defer func() { r.selling = nil }()

	// Split the proceeds across the lots in proportion, the last taking what
	// rounding left, so the parts add up to the whole.
	remainingProceeds, remainingShares := proceeds, t.Shares
	for _, m := range matches {
		part := remainingProceeds.MulDiv(m.shares, remainingShares)
		remainingProceeds -= part
		remainingShares -= m.shares

		basis := m.l.Basis.MulDiv(m.shares, m.l.Shares)
		rz := Realized{
			TxnID: t.ID, LotID: m.l.ID, Symbol: t.Symbol,
			Bought: m.l.Bought, Held: m.l.Held, Sold: t.Date,
			Shares: m.shares, Proceeds: part, Basis: basis, Gain: part - basis,
			LongTerm: t.Date >= LongTermFrom(m.l.Held),
		}
		washShare := m.l.WashAdj.MulDiv(m.shares, m.l.Shares)
		m.l.Shares -= m.shares
		m.l.Basis -= basis
		m.l.WashAdj -= washShare
		m.l.repl = min(m.l.repl, m.l.Shares)
		if rz.Gain < 0 && !r.opt.NoWashSales {
			rz.Disallowed = r.wash(i, m.l, rz)
		}
		r.book.Sales = append(r.book.Sales, rz)
	}

	kept := r.lots[:0]
	for _, l := range r.lots {
		if l.Shares > 0 {
			kept = append(kept, l)
		}
	}
	r.lots = kept
	return nil
}

// wash applies the wash-sale rule to one loss and returns how much of it is
// disallowed.
//
// Replacement shares are shares of the same symbol bought from thirty days
// before the sale to thirty days after it, other than the lots the sale
// itself takes from. They are used earliest purchase first, each share once. The
// disallowed loss moves onto the replacement shares' basis, and they take
// over the sold shares' holding period.
//
// Only this account's own trades are seen: a purchase in an IRA or a
// spouse's account also counts for the rule, and cannot be known here.
func (r *replay) wash(i int, from *lot, rz Realized) dec.D {
	t := r.txns[i]
	loss := -rz.Gain
	tack := rz.Sold.Sub(rz.Held)
	left := rz.Shares
	var disallowed dec.D

	take := func(n dec.D) dec.D {
		// This share count's part of the loss; the final part takes the rest.
		part := loss.MulDiv(n, left)
		loss -= part
		left -= n
		disallowed += part
		return part
	}

	// Shares bought before the sale and still held.
	var earlier []*lot
	for _, l := range r.lots {
		if _, sold := r.selling[l]; sold || l == from {
			continue
		}
		if l.Symbol == t.Symbol && l.Shares > l.repl &&
			l.Bought >= t.Date.Add(-WashWindow) && l.Bought <= t.Date {
			earlier = append(earlier, l)
		}
	}
	sort.SliceStable(earlier, func(a, b int) bool {
		if earlier[a].Bought != earlier[b].Bought {
			return earlier[a].Bought < earlier[b].Bought
		}
		return earlier[a].seq < earlier[b].seq
	})
	for _, l := range earlier {
		if left == 0 {
			return disallowed
		}
		n := min(l.Shares-l.repl, left)
		add := take(n)
		if n == l.Shares {
			l.Basis += add
			l.WashAdj += add
			l.Held = l.Bought.Add(-tack)
			l.repl = n
			continue
		}
		// Only part of the lot replaces: that part becomes its own lot.
		basis := l.Basis.MulDiv(n, l.Shares)
		washShare := l.WashAdj.MulDiv(n, l.Shares)
		l.Shares -= n
		l.Basis -= basis
		l.WashAdj -= washShare
		r.seq++
		r.lots = append(r.lots, &lot{
			Lot: Lot{
				ID: fmt.Sprintf("%s~w%d", l.ID, r.seq), TxnID: l.TxnID, Symbol: l.Symbol,
				Bought: l.Bought, Held: l.Bought.Add(-tack),
				Shares: n, Basis: basis + add, WashAdj: washShare + add,
			},
			seq:  r.seq,
			repl: n,
		})
	}

	// Shares bought later the same day, or in the thirty days after.
	for j := i + 1; j < len(r.txns) && left > 0; j++ {
		b := r.txns[j]
		if b.Date > t.Date.Add(WashWindow) {
			break
		}
		if b.Kind != Buy || b.Symbol != t.Symbol {
			continue
		}
		avail := b.Shares
		for _, a := range r.pending[b.ID] {
			avail -= a.shares
		}
		if avail <= 0 {
			continue
		}
		n := min(avail, left)
		add := take(n)
		r.pending[b.ID] = append(r.pending[b.ID], washAdj{shares: n, basis: add, tack: tack})
	}
	return disallowed
}

func (r *replay) endDay(date day.Day) {
	b := r.book
	if b.Cash < 0 && !r.opt.NoImpliedDeposits {
		b.Flows = append(b.Flows, Flow{Date: date, Amount: -b.Cash, Implied: true})
		r.dayIn += -b.Cash
		b.Cash = 0
	}
	shares := map[string]dec.D{}
	for _, l := range r.lots {
		shares[l.Symbol] += l.Shares
	}
	b.Days = append(b.Days, DayState{
		Date: date, Cash: b.Cash, Shares: shares,
		Deposits: r.dayIn, Withdrawals: r.dayOut,
	})
	r.dayIn, r.dayOut = 0, 0
}

// ordered returns a symbol's lots in the order a method sells them.
// netPrice is the sale's proceeds per share and sold its date, which the
// tax-aware order needs to tell a gain from a loss and long from short.
func ordered(lots []*lot, m Method, netPrice dec.D, sold day.Day) []*lot {
	out := make([]*lot, len(lots))
	copy(out, lots)
	perShare := func(l *lot) dec.D { return l.Basis.Div(l.Shares) }
	older := func(a, b *lot) bool {
		if a.Bought != b.Bought {
			return a.Bought < b.Bought
		}
		return a.seq < b.seq
	}
	switch m {
	case LIFO:
		sort.SliceStable(out, func(i, j int) bool { return older(out[j], out[i]) })
	case HIFO:
		sort.SliceStable(out, func(i, j int) bool {
			a, b := perShare(out[i]), perShare(out[j])
			if a != b {
				return a > b
			}
			return older(out[i], out[j])
		})
	case TaxOpt:
		// Short-term losses, long-term losses, long-term gains, short-term
		// gains; the largest loss per share first and the smallest gain.
		rank := func(l *lot) (int, dec.D) {
			gain := netPrice - perShare(l)
			long := sold >= LongTermFrom(l.Held)
			switch {
			case gain < 0 && !long:
				return 0, gain
			case gain < 0:
				return 1, gain
			case long:
				return 2, gain
			default:
				return 3, gain
			}
		}
		sort.SliceStable(out, func(i, j int) bool {
			ri, gi := rank(out[i])
			rj, gj := rank(out[j])
			if ri != rj {
				return ri < rj
			}
			if gi != gj {
				return gi < gj
			}
			return older(out[i], out[j])
		})
	default: // FIFO
		sort.SliceStable(out, func(i, j int) bool { return older(out[i], out[j]) })
	}
	return out
}
