package strategy

import (
	"sort"

	"github.com/chinmay28/HHF/internal/dec"
)

// Order is one line of a rebalance: what a holding is worth, what the target
// makes it, and the difference to trade.
type Order struct {
	Symbol string `json:"symbol"`
	// Weight is the target weight in percent.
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
// held or targeted. Each target is rounded to the cent, and the targets never
// add up to more than Investable: gold gives back any cent the rounding
// adds, as in the guide's example (page 4), or the largest target if no
// gold is held.
func Rebalance(holdings map[string]dec.D, cash dec.D, target Weights, reserve dec.D) Plan {
	var total dec.D
	for _, v := range holdings {
		total += v
	}
	p := Plan{Investable: total + cash - reserve, Orders: []Order{}}
	if p.Investable < 0 {
		p.Investable = 0
	}

	symbols := append([]string(nil), Funds...)
	var others []string
	for s := range holdings {
		if target.Of(s) == 0 && !isFund(s) {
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
		if w == 0 && cur == 0 {
			continue
		}
		o := Order{Symbol: s, Weight: w, Current: cur}
		o.Target = p.Investable.Mul(dec.FromFloat(w / 100)).RoundCents()
		targeted += o.Target
		if largest < 0 || o.Target > p.Orders[largest].Target {
			largest = len(p.Orders)
		}
		if s == "GLD" {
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

func isFund(s string) bool {
	for _, f := range Funds {
		if f == s {
			return true
		}
	}
	return false
}
