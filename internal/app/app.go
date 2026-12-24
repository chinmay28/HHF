// Package app answers the questions the screens ask, from the stored record.
//
// Each view (Overview, Performance, Tax, Strategy, Rebalance) is a function
// of a store.Doc and a date, with no state of its own, so the same record
// always gives the same answer and each can be tested with a record written
// in a test. The functions that change a record (in mutate.go) take a
// *store.Doc and are meant to be run inside store.Update, which refuses the
// change if the result does not replay.
package app

import (
	"sort"
	"strconv"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/dec"
	"github.com/chinmay28/HHF/internal/ledger"
	"github.com/chinmay28/HHF/internal/market"
	"github.com/chinmay28/HHF/internal/paper"
	"github.com/chinmay28/HHF/internal/perf"
	"github.com/chinmay28/HHF/internal/prices"
	"github.com/chinmay28/HHF/internal/sleeve"
	"github.com/chinmay28/HHF/internal/store"
	"github.com/chinmay28/HHF/internal/strategy"
)

// Derived is what every view starts from: the ledger replayed, and prices to
// value it with.
type Derived struct {
	Book *ledger.Book
	// Market is the price book as entered. Prices is that plus each trade's
	// own price on its date wherever the market book has no close, so a
	// holding always has a value even if no price was ever entered for it.
	Market prices.Book
	Prices prices.Book
	// Sleeve is the momentum sleeve's rankings as of the view's date. Only
	// the overview fills it in.
	Sleeve sleeve.Timeline
}

// Derive replays the record's ledger under its settings.
func Derive(doc store.Doc) (*Derived, error) {
	book, err := ledger.Replay(doc.Txns, doc.Settings.LedgerOptions())
	if err != nil {
		return nil, err
	}
	d := &Derived{Book: book, Market: doc.Prices, Prices: doc.Prices.Clone()}
	for _, t := range doc.Txns {
		if (t.Kind == ledger.Buy || t.Kind == ledger.Sell) && t.Price > 0 {
			d.Prices.Fill(t.Symbol, t.Date, t.Price.Float())
		}
	}
	return d, nil
}

// Holding is one position on the overview.
type Holding struct {
	Symbol string `json:"symbol"`
	Shares dec.D  `json:"shares"`
	// Price is the latest close on file, PriceDate its date, and
	// PriceFromTrade true when it is only the price of the investor's own
	// last trade because no market close has been entered since.
	Price          float64 `json:"price"`
	PriceDate      day.Day `json:"priceDate"`
	PriceFromTrade bool    `json:"priceFromTrade"`
	Value          dec.D   `json:"value"`
	Basis          dec.D   `json:"basis"`
	Gain           dec.D   `json:"gain"`
	// Weight is the holding's share of the whole account, cash included, in
	// percent; Target is the active model's weight for it in the
	// investment portfolio; Drift is Weight less Target.
	Weight float64 `json:"weight"`
	Target float64 `json:"target"`
	Drift  float64 `json:"drift"`
}

// Alert is something the overview wants the investor to notice.
type Alert struct {
	// Level is "action" (something to do), "warn" (something to check) or
	// "info".
	Level string `json:"level"`
	Text  string `json:"text"`
	// Page names the screen that deals with it.
	Page string `json:"page,omitempty"`
}

// Overview is the account at a glance.
type Overview struct {
	AsOf  day.Day `json:"asOf"`
	Empty bool    `json:"empty"` // no transactions yet

	Value      dec.D `json:"value"`    // cash plus holdings
	Cash       dec.D `json:"cash"`     //
	Invested   dec.D `json:"invested"` // holdings at market
	Basis      dec.D `json:"basis"`
	Unrealized dec.D `json:"unrealized"`
	// NetDeposits is everything put in less everything taken out, and
	// TotalGain what the account is worth beyond that.
	NetDeposits dec.D `json:"netDeposits"`
	TotalGain   dec.D `json:"totalGain"`
	// This calendar year's realized gain (as recognized for tax), income and
	// costs.
	RealizedYTD dec.D `json:"realizedYTD"`
	IncomeYTD   dec.D `json:"incomeYTD"`
	Fees        dec.D `json:"fees"`

	Holdings []Holding       `json:"holdings"`
	CashPct  float64         `json:"cashPct"`
	Active   strategy.Active `json:"active"`
	// Models is where the paper accounts stand, without their histories.
	Models paper.Result `json:"models"`
	Stats  perf.Stats   `json:"stats"`
	Alerts []Alert      `json:"alerts"`
	// Next are the strategy's dates over the coming five weeks.
	Next []strategy.Event `json:"next"`
}

// BuildOverview assembles the overview as of a date.
func BuildOverview(doc store.Doc, asOf day.Day) (Overview, error) {
	d, err := Derive(doc)
	if err != nil {
		return Overview{}, err
	}
	res := Models(doc, asOf)
	d.Sleeve = Sleeve(doc, asOf)
	o := Overview{
		AsOf:     asOf,
		Empty:    len(doc.Txns) == 0,
		Holdings: []Holding{},
		Alerts:   []Alert{},
		Active:   activeOf(res),
		Models:   summary(res),
		Next:     strategy.Events(asOf, asOf.Add(35)),
	}
	if o.Next == nil {
		o.Next = []strategy.Event{}
	}

	// Positions come from the open lots, which are as of the end of the
	// ledger; the overview is of the account now.
	basis := map[string]dec.D{}
	shares := map[string]dec.D{}
	for _, l := range d.Book.Lots {
		basis[l.Symbol] += l.Basis
		shares[l.Symbol] += l.Shares
	}
	o.Cash = d.Book.Cash
	symbols := make([]string, 0, len(shares))
	for s := range shares {
		symbols = append(symbols, s)
	}
	sort.Slice(symbols, func(i, j int) bool {
		ri, rj := fundRank(symbols[i]), fundRank(symbols[j])
		if ri != rj {
			return ri < rj
		}
		return symbols[i] < symbols[j]
	})
	var oldest day.Day
	for _, s := range symbols {
		h := Holding{Symbol: s, Shares: shares[s], Basis: basis[s], Target: targetOf(o.Active.Target, s, shares)}
		if bar, ok := d.Prices.Latest(s, asOf); ok {
			h.Price, h.PriceDate = bar.Close, bar.Date
			if m, ok := d.Market.At(s, bar.Date); !ok || m.Close == 0 {
				h.PriceFromTrade = true
			}
			h.Value = h.Shares.Mul(dec.FromFloat(bar.Close)).RoundCents()
			if oldest.IsZero() || bar.Date < oldest {
				oldest = bar.Date
			}
		}
		h.Gain = h.Value - h.Basis
		o.Invested += h.Value
		o.Basis += h.Basis
		o.Holdings = append(o.Holdings, h)
	}
	// A fund the target wants and the account does not hold still gets a
	// row, so the drift shows.
	if !o.Empty {
		for _, s := range strategy.TradingFunds {
			_, held := shares[s]
			_, heldAsReference := shares[strategy.ReferenceFund(s)]
			if !held && !heldAsReference && o.Active.Target.Of(s) > 0 {
				o.Holdings = append(o.Holdings, Holding{Symbol: s, Target: o.Active.Target.Of(s)})
			}
		}
		sort.SliceStable(o.Holdings, func(i, j int) bool {
			return fundRank(o.Holdings[i].Symbol) < fundRank(o.Holdings[j].Symbol)
		})
	}
	o.Value = o.Invested + o.Cash
	o.Unrealized = o.Invested - o.Basis
	if o.Value > 0 {
		total := o.Value.Float()
		for i := range o.Holdings {
			h := &o.Holdings[i]
			h.Weight = 100 * h.Value.Float() / total
			h.Drift = h.Weight - h.Target
		}
		o.CashPct = 100 * o.Cash.Float() / total
	}
	for _, f := range d.Book.Flows {
		o.NetDeposits += f.Amount
	}
	o.TotalGain = o.Value - o.NetDeposits
	o.Fees = d.Book.Fees
	year := asOf.Year()
	for _, s := range d.Book.Sales {
		if s.Sold.Year() == year {
			o.RealizedYTD += s.Recognized()
		}
	}
	for _, in := range d.Book.Income {
		if in.Date.Year() == year {
			o.IncomeYTD += in.Amount
		}
	}
	o.Stats = perf.Summarize(perf.Series(d.Book, d.Prices, asOf))
	o.Alerts = alerts(d, o, res, oldest)
	return o, nil
}

// fundRank orders holdings: the eight funds in the guide's order, a
// reference fund beside its trading fund, then everything else.
func fundRank(symbol string) int {
	symbol = strategy.TradingFund(symbol)
	for i, f := range strategy.TradingFunds {
		if f == symbol {
			return i
		}
	}
	return len(strategy.TradingFunds)
}

// targetOf is the target weight to show against a holding. A trading fund
// has its ticket weight. A reference fund held instead (QQQ bought before
// QQQM was adopted, and no QQQM since) is the same exposure and is shown
// against that weight; held alongside its trading fund it has none of its
// own, so the target is counted once.
func targetOf(t strategy.Ticket, symbol string, shares map[string]dec.D) float64 {
	if !strategy.ReferenceOnly(symbol) {
		return t.Of(symbol)
	}
	if _, both := shares[strategy.TradingFund(symbol)]; both {
		return 0
	}
	return t.Of(strategy.TradingFund(symbol))
}

// alerts works out what needs attention.
func alerts(d *Derived, o Overview, res paper.Result, oldestPrice day.Day) []Alert {
	out := []Alert{}
	asOf := o.AsOf

	// The models cannot go on without a session that has closed. Today's
	// own close is not overdue yet.
	if h := res.Halt; h != nil && h.Date < asOf {
		out = append(out, Alert{
			Level: "action", Page: "prices",
			Text: "The models are run through " + res.Through.String() + " and are waiting for " + h.Date.String() + ": " + h.Reason + ".",
		})
	}

	// A month-end decision whose open is still ahead of the models.
	if p := res.Pending; p != nil {
		at := " at the " + p.Effective.String() + " open"
		switch {
		case o.Empty:
			out = append(out, Alert{Level: "action", Page: "rebalance",
				Text: "First purchase" + at + ": " + string(p.Model) + " is selected. Its target is " + weightsText(p.Invest) + "."})
		case p.Action == paper.Switch:
			out = append(out, Alert{Level: "action", Page: "rebalance",
				Text: "Switch to " + string(p.Model) + at + ", by " + gapText(p.Gap) + ". Reset to " + weightsText(p.Invest) + "."})
		case p.Action == paper.Rebalance:
			out = append(out, Alert{Level: "action", Page: "rebalance",
				Text: "CPIGuided adopted a new target at the " + p.Date.String() + " close. Rebalance to " + weightsText(p.Invest) + at + "."})
		case p.Action == paper.Rotate:
			out = append(out, Alert{Level: "action", Page: "rebalance",
				Text: "The " + p.Date.String() + " ranking moves the momentum sleeve to " + p.Winner + ". " + string(p.Model) + " stays selected. Rebalance to " + weightsText(p.Invest) + at + "."})
		default:
			out = append(out, Alert{Level: "info", Page: "strategy",
				Text: "The " + p.Date.String() + " month-end keeps " + string(p.Model) + " (gap " + gapText(p.Gap) + "). Nothing to trade" + at + "."})
		}
	} else if o.Empty {
		// An account can be funded on any day: the target in force is the
		// one to buy.
		out = append(out, Alert{Level: "info", Page: "rebalance",
			Text: "Nothing is invested yet. " + string(res.Next) + " is selected: to start now, record a deposit and buy its target, " + weightsText(o.Active.Target) + "."})
	}

	// A quarter-end whose ranking could not be made: the guide's
	// DATA_REQUIRED. The winner before it stays until the prices arrive.
	if s := d.Sleeve.Latest(); s != nil && s.Missing != "" {
		out = append(out, Alert{Level: "action", Page: "prices",
			Text: "The " + s.Close.String() + " momentum ranking cannot be made: " + s.Missing + ". " + s.Winner + " stays the winner until it can."})
	}

	// WeeklyRatio's four-weekly review, once its signal is final.
	if rd := res.Ready; rd != nil && rd.Changed && !o.Empty {
		switch rd.Model {
		case strategy.WeeklyRatio:
			out = append(out, Alert{Level: "action", Page: "rebalance",
				Text: "WeeklyRatio's target changes at the " + rd.Date.String() + " close. Rebalance to " + weightsText(rd.Invest) + " then."})
		case "":
			out = append(out, Alert{Level: "info", Page: "strategy",
				Text: "WeeklyRatio's target changes at the " + rd.Date.String() + " close, to " + weightsText(rd.Invest) + ". Whether that is yours to trade depends on the month-end before it."})
		}
	}

	if n := len(res.MonthEnds); n > 0 {
		last := res.MonthEnds[n-1]
		if !last.FromSeed && asOf.Sub(last.Date) < 40 {
			if last.Borderline {
				out = append(out, Alert{Level: "warn", Page: "strategy",
					Text: "The " + last.Date.String() + " gap of " + gapText(last.Gap) + " is within 0.05 point of the one-point hurdle. Verify prices, distributions and CPI against a second source before acting on it."})
			}
			if last.CPICarried {
				out = append(out, Alert{Level: "warn", Page: "prices",
					Text: "The " + last.Date.String() + " month-end used the " + last.CPIMonth + " inflation comparison, because the level a year before the latest month is not on file."})
			}
		}
	}

	fromTrade := 0
	for _, h := range o.Holdings {
		if h.PriceFromTrade && h.Shares > 0 {
			fromTrade++
		}
	}
	lastSession := market.OnOrBefore(asOf.Add(-1))
	switch {
	case fromTrade > 0:
		out = append(out, Alert{Level: "info", Page: "prices", Text: "Some holdings are valued at your last trade price because no market close has been entered since."})
	case !oldestPrice.IsZero() && oldestPrice < lastSession:
		out = append(out, Alert{Level: "info", Page: "prices", Text: "Values use closes from " + oldestPrice.String() + ". Update prices for current figures."})
	}

	washy := 0
	for _, s := range d.Book.Sales {
		if s.Disallowed > 0 && s.Sold.Year() == asOf.Year() {
			washy++
		}
	}
	if washy > 0 {
		out = append(out, Alert{Level: "warn", Page: "tax", Text: plural(washy, "sale this year has", "sales this year have") + " a loss deferred by the wash-sale rule."})
	}
	return out
}

// gapText writes a gap in points to four places, signed.
func gapText(gap float64) string {
	return strconv.FormatFloat(gap, 'f', 4, 64) + " points"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
