package tax

import (
	"sort"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/dec"
	"github.com/chinmay28/HHF/internal/ledger"
)

// PriceFunc gives the latest known price of a symbol, or false if there is
// none.
type PriceFunc func(symbol string) (dec.D, bool)

// LotView is an open lot with what selling it today would mean.
type LotView struct {
	ledger.Lot
	Collectible bool `json:"collectible"`
	// Priced is false when there is no price for the symbol; the money
	// fields below are then zero.
	Priced bool  `json:"priced"`
	Price  dec.D `json:"price"`
	Value  dec.D `json:"value"`
	Gain   dec.D `json:"gain"`

	LongTerm bool `json:"longTerm"`
	// LongTermOn is the first day a sale of the lot is long-term, and
	// DaysToLongTerm how far off that is (zero once it has passed).
	LongTermOn     day.Day `json:"longTermOn"`
	DaysToLongTerm int     `json:"daysToLongTerm"`

	// TaxNow is what selling the lot today at Price would add to this year's
	// estimate, on top of everything already realized. Negative for a loss
	// that would reduce it.
	TaxNow dec.D `json:"taxNow"`
	// TaxIfLong is the same sale treated as long-term, and WaitSaves the
	// difference: what holding a short-term gain until LongTermOn is worth
	// if the price is the same then. Both equal TaxNow, and WaitSaves is
	// zero, for a lot that is already long-term.
	TaxIfLong dec.D `json:"taxIfLong"`
	WaitSaves dec.D `json:"waitSaves"`

	// WashRisk is set on a lot at a loss when other shares of the symbol
	// were bought in the last thirty days: selling it now would be a wash
	// sale against them.
	WashRisk bool `json:"washRisk"`
}

// Lots prices every open lot as of a date and estimates the tax of selling
// each one, alone, on that date.
//
// Each estimate is marginal against the year's realized results so far, so a
// lot's TaxNow already allows for losses or gains taken earlier in the year.
// The estimates are not additive: selling two lots can cost more or less
// than the sum, once one uses up a loss the other was counted against.
func Lots(p Profile, book *ledger.Book, price PriceFunc, asOf day.Day) []LotView {
	year := asOf.Year()
	base := For(p, book.Sales, book.Income, year).Total
	marginal := func(l ledger.Lot, proceeds dec.D, long bool) dec.D {
		hyp := ledger.Realized{
			Symbol: l.Symbol, LotID: l.ID, Bought: l.Bought, Held: l.Held, Sold: asOf,
			Shares: l.Shares, Proceeds: proceeds, Basis: l.Basis, Gain: proceeds - l.Basis,
			LongTerm: long,
		}
		with := append(append([]ledger.Realized{}, book.Sales...), hyp)
		return For(p, with, book.Income, year).Total - base
	}

	// The most recent purchase of each symbol, and the one before it, to tell
	// whether shares other than a given lot were bought in the wash window.
	recent := map[string][]ledger.Lot{}
	for _, l := range book.Lots {
		if l.Bought >= asOf.Add(-ledger.WashWindow) && l.Bought <= asOf {
			recent[l.Symbol] = append(recent[l.Symbol], l)
		}
	}

	out := make([]LotView, 0, len(book.Lots))
	for _, l := range book.Lots {
		v := LotView{Lot: l, Collectible: p.IsCollectible(l.Symbol)}
		v.LongTermOn = ledger.LongTermFrom(l.Held)
		v.LongTerm = asOf >= v.LongTermOn
		if !v.LongTerm {
			v.DaysToLongTerm = v.LongTermOn.Sub(asOf)
		}
		if px, ok := price(l.Symbol); ok {
			v.Priced = true
			v.Price = px
			v.Value = l.Shares.Mul(px).RoundCents()
			v.Gain = v.Value - l.Basis
			v.TaxNow = marginal(l, v.Value, v.LongTerm)
			v.TaxIfLong = marginal(l, v.Value, true)
			v.WaitSaves = v.TaxNow - v.TaxIfLong
			if v.Gain < 0 {
				for _, o := range recent[l.Symbol] {
					if o.TxnID != l.TxnID {
						v.WashRisk = true
						break
					}
				}
			}
		}
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Symbol != out[j].Symbol {
			return out[i].Symbol < out[j].Symbol
		}
		return out[i].Bought < out[j].Bought
	})
	return out
}

// SaleOption is one way of filling a proposed sale, and what it would cost.
type SaleOption struct {
	Method ledger.Method `json:"method"`
	// Parts are the lots this method would sell, as the ledger would record
	// them.
	Parts []ledger.Realized `json:"parts"`

	Proceeds dec.D `json:"proceeds"`
	// Short, Long and Collectible are the recognized gain or loss by group.
	Short       dec.D `json:"short"`
	Long        dec.D `json:"long"`
	Collectible dec.D `json:"collectible"`
	// Disallowed is loss the wash-sale rule would defer, given the purchases
	// already in the ledger.
	Disallowed dec.D `json:"disallowed"`
	// Tax is what the sale adds to its year's estimate; AfterTax is Proceeds
	// less Tax.
	Tax      dec.D `json:"tax"`
	AfterTax dec.D `json:"afterTax"`
}

// SimulateSale works out a sale that has not been recorded under each lot
// method, cheapest in tax first, without changing anything.
//
// The sale is replayed with the rest of the ledger, so it sees the lots as
// they stand on its date and any wash sale the existing purchases would make
// of it. Methods that pick the same lots give the same figures. It fails if
// the sale is invalid or the shares are not there.
func SimulateSale(p Profile, txns []ledger.Txn, opt ledger.Options, sale ledger.Txn) ([]SaleOption, error) {
	const id = "~simulated"
	sale.ID = id
	sale.Kind = ledger.Sell
	sale = sale.Normalize()
	if err := sale.Validate(); err != nil {
		return nil, err
	}
	before, err := ledger.Replay(txns, opt)
	if err != nil {
		return nil, err
	}
	year := sale.Date.Year()
	base := For(p, before.Sales, before.Income, year).Total

	var out []SaleOption
	for _, m := range ledger.Methods {
		s := sale
		s.Method = m
		after, err := ledger.Replay(append(append([]ledger.Txn{}, txns...), s), opt)
		if err != nil {
			return nil, err
		}
		o := SaleOption{Method: m, Parts: []ledger.Realized{}}
		for _, r := range after.Sales {
			if r.TxnID != id {
				continue
			}
			o.Parts = append(o.Parts, r)
			o.Proceeds += r.Proceeds
			o.Disallowed += r.Disallowed
			switch {
			case !r.LongTerm:
				o.Short += r.Recognized()
			case p.IsCollectible(r.Symbol):
				o.Collectible += r.Recognized()
			default:
				o.Long += r.Recognized()
			}
		}
		o.Tax = For(p, after.Sales, after.Income, year).Total - base
		o.AfterTax = o.Proceeds - o.Tax
		out = append(out, o)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Tax < out[j].Tax })
	return out, nil
}

// SwitchingBudget answers the question on page 22 of the guide: how much
// extra short-term gain can the hybrid strategy realize in a year before the
// extra tax eats its historical lead over CPIGuided.
type SwitchingBudget struct {
	// Lead is the balance times the annual lead: the hybrid's expected edge
	// in dollars for one year, before tax.
	Lead dec.D `json:"lead"`
	// BreakEvenShortGain is the extra net short-term gain whose tax equals
	// Lead.
	BreakEvenShortGain dec.D `json:"breakEvenShortGain"`
	// BreakEvenReclassified is the amount of gain that would have to be
	// short-term instead of long-term for the rate difference to equal Lead.
	BreakEvenReclassified dec.D `json:"breakEvenReclassified"`
}

// Budget computes the switching budget for a balance and an annual lead
// given as a fraction (0.01154 for the guide's 1.154 points).
func Budget(p Profile, balance dec.D, lead float64) SwitchingBudget {
	b := SwitchingBudget{Lead: balance.Mul(dec.FromFloat(lead)).RoundCents()}
	if r := p.ShortRate(); r > 0 {
		b.BreakEvenShortGain = b.Lead.Div(dec.FromFloat(r)).RoundCents()
	}
	if diff := p.Ordinary - p.LongTerm; diff > 0 {
		b.BreakEvenReclassified = b.Lead.Div(dec.FromFloat(diff)).RoundCents()
	}
	return b
}
