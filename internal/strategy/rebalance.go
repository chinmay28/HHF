package strategy

import (
	"sort"

	"github.com/chinmay28/HHF/internal/dec"
)

// Order is one line of a rebalance: what a holding is worth, what the target
// makes it, and the difference to trade.
type Order struct {
	Symbol string `json:"symbol"`
	// Includes names a reference fund that is held and fills part of this
	// line's exposure: QQQ when the line is QQQM's. The line's target is
	// then what is left for the trading fund. Empty otherwise.
	Includes string `json:"includes,omitempty"`
	// CountsAs names the trading fund a held reference fund's line counts
	// toward: QQQM when the line is QQQ's. Empty otherwise.
	CountsAs string `json:"countsAs,omitempty"`
	// Weight is the target weight in percent. Where a reference fund and
	// its trading fund are both listed, the two lines share the weight in
	// proportion to their targets.
	Weight  float64 `json:"weight"`
	Current dec.D   `json:"current"`
	Target  dec.D   `json:"target"`
	// Delta is Target less Current: positive to buy, negative to sell.
	Delta dec.D `json:"delta"`
}

// Plan is a rebalance worked out in dollars.
type Plan struct {
	// Investable is holdings plus cash, less the reserve.
	Investable dec.D   `json:"investable"`
	Orders     []Order `json:"orders"`
	// Buys and Sells are the totals to trade, both positive.
	Buys  dec.D `json:"buys"`
	Sells dec.D `json:"sells"`
	// CashAfter is what is left uninvested once every order fills at the
	// values given: the reserve, plus whatever the weights leave over.
	CashAfter dec.D `json:"cashAfter"`
}

// Rebalance works out the orders that move a portfolio to a target (page
// 10): take current security values plus cash, set aside the reserve (costs,
// planned withdrawals), multiply by each target weight, and subtract the
// current position.
//
// holdings maps each symbol to its market value. A holding that is not one
// of the target's funds has a target of zero and is sold. Orders are listed
// in the guide's fund order, other holdings after, with one line per symbol
// held or targeted.
//
// QQQ or GLD already held is the same exposure as QQQM or GLDM, so it is
// counted toward that fund's target and never bought. It is kept while the
// target has room for it and, when the exposure must shrink, sold first; its
// line comes just before its trading fund's, whose target is the remainder. Each target is rounded to the cent, and the targets never
// add up to more than Investable: gold gives back any cent the rounding
// adds, as in the guide's example (page 4), or the largest target if no
// gold is held.
func Rebalance(holdings map[string]dec.D, cash dec.D, target Ticket, reserve dec.D) Plan {
	var total dec.D
	for _, v := range holdings {
		total += v
	}
	p := Plan{Investable: total + cash - reserve, Orders: []Order{}}
	if p.Investable < 0 {
		p.Investable = 0
	}

	symbols := append([]string(nil), TradingFunds...)
	var others []string
	for s := range holdings {
		if !isFund(s) && !ReferenceOnly(s) {
			others = append(others, s)
		}
	}
	sort.Strings(others)
	symbols = append(symbols, others...)

	var targeted dec.D
	largest, gold := -1, -1
	for _, s := range symbols {
		w := target.Of(s)
		cur := holdings[s]
		o := Order{Symbol: s, Weight: w}
		// A reference fund already held is the same exposure under another
		// ticker, and is counted once, with its trading fund (page 10).
		if ref := ReferenceFund(s); ref != s && holdings[ref] != 0 {
			cur += holdings[ref]
			o.Includes = ref
		}
		if w == 0 && cur == 0 {
			continue
		}
		o.Current = cur
		o.Target = p.Investable.Mul(dec.FromFloat(w / 100)).RoundCents()
		targeted += o.Target
		if largest < 0 || o.Target > p.Orders[largest].Target {
			largest = len(p.Orders)
		}
		if s == "GLDM" {
			gold = len(p.Orders)
		}
		p.Orders = append(p.Orders, o)
	}
	// Rounding each target to the cent can put their sum a cent or two over
	// what there is to invest. One target gives those cents back, so the
	// plan never spends money the account does not have.
	if over := targeted - p.Investable; over > 0 && largest >= 0 {
		from := largest
		if gold >= 0 && p.Orders[gold].Target >= over {
			from = gold
		}
		p.Orders[from].Target -= over
		targeted -= over
	}
	p.Orders = splitReferences(p.Orders, holdings)
	for i := range p.Orders {
		o := &p.Orders[i]
		o.Delta = o.Target - o.Current
		if o.Delta > 0 {
			p.Buys += o.Delta
		} else {
			p.Sells += -o.Delta
		}
	}
	p.CashAfter = total + cash - targeted
	return p
}

// splitReferences gives each held reference fund a line of its own, ahead
// of its trading fund's. Of the exposure's target the reference fund keeps
// as much as it already is, and the trading fund has the rest.
func splitReferences(orders []Order, holdings map[string]dec.D) []Order {
	out := make([]Order, 0, len(orders)+2)
	for _, o := range orders {
		if o.Includes == "" {
			out = append(out, o)
			continue
		}
		held := holdings[o.Includes]
		ref := Order{Symbol: o.Includes, CountsAs: o.Symbol, Current: held, Target: held}
		if over := o.Current - o.Target; over > 0 {
			ref.Target -= min(over, held)
		}
		if o.Target > 0 {
			ref.Weight = o.Weight * ref.Target.Float() / o.Target.Float()
		}
		o.Weight -= ref.Weight
		o.Current -= held
		o.Target -= ref.Target
		out = append(out, ref)
		// With the whole exposure in the reference fund and nothing to
		// add, the trading fund has no line.
		if o.Current != 0 || o.Target != 0 {
			out = append(out, o)
		}
	}
	return out
}

func isFund(s string) bool {
	for _, f := range TradingFunds {
		if f == s {
			return true
		}
	}
	return false
}
