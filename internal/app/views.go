package app

import (
	"sort"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/dec"
	"github.com/chinmay28/HHF/internal/ledger"
	"github.com/chinmay28/HHF/internal/perf"
	"github.com/chinmay28/HHF/internal/store"
	"github.com/chinmay28/HHF/internal/strategy"
	"github.com/chinmay28/HHF/internal/tax"
)

// Performance is the account's record and what it is compared with.
type Performance struct {
	AsOf   day.Day      `json:"asOf"`
	Points []perf.Point `json:"points"`
	Stats  perf.Stats   `json:"stats"`
	Curves []perf.Curve `json:"curves"`
}

// BuildPerformance values the account through asOf and builds every
// comparison the prices and decisions on file support.
func BuildPerformance(doc store.Doc, asOf day.Day) (Performance, error) {
	d, err := Derive(doc)
	if err != nil {
		return Performance{}, err
	}
	points := perf.Series(d.Book, d.Prices, asOf)
	res := Models(doc, asOf)
	opt := perf.DefaultOptions()
	opt.Models = fundedModels(doc, res)
	have := map[string]bool{}
	for _, f := range opt.Funds {
		have[f] = true
	}
	for _, b := range doc.Settings.Benchmarks {
		if !have[b] {
			have[b] = true
			opt.Funds = append(opt.Funds, b)
		}
	}
	// Comparisons use market closes only: a fund the account traded once is
	// not a price history.
	return Performance{
		AsOf:   asOf,
		Points: points,
		Stats:  perf.Summarize(points),
		Curves: perf.Compare(points, d.Market, opt),
	}, nil
}

// SaleRow is one realized sale as the tax screen lists it.
type SaleRow struct {
	ledger.Realized
	// Group is "short", "long" or "collectible".
	Group string `json:"group"`
	// Recognized is the gain or loss counted this year, after any wash-sale
	// deferral.
	Recognized dec.D `json:"recognized"`
}

// TaxReport is the tax screen for one year.
type TaxReport struct {
	AsOf    day.Day     `json:"asOf"`
	Year    tax.Year    `json:"year"`
	Years   []int       `json:"years"` // every year with activity, for the picker
	Profile tax.Profile `json:"profile"`
	// ShortRate, LongRate and CollectibleRate are the combined marginal
	// rates the profile implies.
	ShortRate       float64 `json:"shortRate"`
	LongRate        float64 `json:"longRate"`
	CollectibleRate float64 `json:"collectibleRate"`

	Sales  []SaleRow       `json:"sales"`
	Income []ledger.Income `json:"income"`
	// Lots are the open lots with what selling each today would cost. They
	// are always as of AsOf, whichever year is being viewed.
	Lots []tax.LotView `json:"lots"`
	// Unrealized gain and loss by holding period, at the latest prices.
	UnrealizedShort dec.D `json:"unrealizedShort"`
	UnrealizedLong  dec.D `json:"unrealizedLong"`
	// HarvestSavings is the tax that selling every lot now at a loss would
	// take off this year's estimate, wash-risk lots excluded.
	HarvestSavings dec.D `json:"harvestSavings"`
	// Budget is the guide's page-22 question at the account's current value.
	Budget tax.LeadBudget `json:"budget"`
	// NextCycle is WeeklyRatio's next eligible close: a loss sold within
	// thirty days before a scheduled repurchase is a wash sale.
	NextCycle strategy.Cycle `json:"nextCycle"`
}

// HistoricalLead is the momentum portfolio's annual lead over the legacy
// 70/30 stock mix in the guide's 2005–2026 test, as a fraction (page 23:
// about $1,304 a year on $100,000, before tax).
const HistoricalLead = 0.01304

// BuildTax assembles the tax screen for a year, with lots as of asOf.
func BuildTax(doc store.Doc, asOf day.Day, year int) (TaxReport, error) {
	d, err := Derive(doc)
	if err != nil {
		return TaxReport{}, err
	}
	p := doc.Settings.Tax
	if year == 0 {
		year = asOf.Year()
	}
	r := TaxReport{
		AsOf:            asOf,
		Year:            tax.For(p, d.Book.Sales, d.Book.Income, year),
		Profile:         p,
		ShortRate:       p.ShortRate(),
		LongRate:        p.LongRate(false),
		CollectibleRate: p.LongRate(true),
		Sales:           []SaleRow{},
		Income:          []ledger.Income{},
		NextCycle:       strategy.NextCycle(asOf),
	}
	years := map[int]bool{asOf.Year(): true, year: true}
	for _, s := range d.Book.Sales {
		years[s.Sold.Year()] = true
		if s.Sold.Year() != year {
			continue
		}
		row := SaleRow{Realized: s, Group: "short", Recognized: s.Recognized()}
		if s.LongTerm {
			row.Group = "long"
			if p.IsCollectible(s.Symbol) {
				row.Group = "collectible"
			}
		}
		r.Sales = append(r.Sales, row)
	}
	for _, in := range d.Book.Income {
		years[in.Date.Year()] = true
		if in.Date.Year() == year {
			r.Income = append(r.Income, in)
		}
	}
	for y := range years {
		r.Years = append(r.Years, y)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(r.Years)))

	price := func(symbol string) (dec.D, bool) {
		bar, ok := d.Prices.Latest(symbol, asOf)
		if !ok {
			return 0, false
		}
		return dec.FromFloat(bar.Close), true
	}
	r.Lots = tax.Lots(p, d.Book, price, asOf)
	var value dec.D
	for _, l := range r.Lots {
		value += l.Value
		if l.LongTerm {
			r.UnrealizedLong += l.Gain
		} else {
			r.UnrealizedShort += l.Gain
		}
		if l.Gain < 0 && !l.WashRisk && l.TaxNow < 0 {
			r.HarvestSavings += -l.TaxNow
		}
	}
	r.Budget = tax.Budget(p, value+d.Book.Cash, HistoricalLead)
	return r, nil
}

// SimulateSale prices a sale that has not been recorded, under each lot
// method. A zero price means the latest price on file.
func SimulateSale(doc store.Doc, sale ledger.Txn) ([]tax.SaleOption, error) {
	if sale.Price == 0 {
		d, err := Derive(doc)
		if err != nil {
			return nil, err
		}
		if bar, ok := d.Prices.Latest(sale.Normalize().Symbol, sale.Date); ok {
			sale.Price = dec.FromFloat(bar.Close)
		}
	}
	return tax.SimulateSale(doc.Settings.Tax, doc.Txns, doc.Settings.LedgerOptions(), sale)
}

// RebalanceLine is one order of a rebalance, with the shares it comes to and
// the tax a sale would add.
type RebalanceLine struct {
	strategy.Order
	Price  float64 `json:"price"`
	Shares dec.D   `json:"shares"` // to trade, at Price; negative to sell
	// Tax is the estimated tax of the sale under the account's lot method,
	// and Disallowed any loss the wash-sale rule would defer. Both zero for
	// a purchase.
	Tax        dec.D `json:"tax"`
	Disallowed dec.D `json:"disallowed"`
	// Wash warns that this purchase falls within thirty days of a loss sale
	// of the same fund already on record.
	Wash bool `json:"wash,omitempty"`
}

// RebalanceView is a rebalance to a target, priced and taxed.
type RebalanceView struct {
	AsOf  day.Day        `json:"asOf"`
	Model strategy.Model `json:"model,omitempty"`
	// Target is what the account is to hold: an investment target, with
	// 70% of its stocks in QQQM, 5% in VTI and 25% in the momentum winner.
	Target strategy.Ticket `json:"target"`
	// Problem says why the target cannot be used, or is empty.
	Problem string          `json:"problem,omitempty"`
	Plan    strategy.Plan   `json:"plan"`
	Lines   []RebalanceLine `json:"lines"`
	// Tax is the estimated tax of all the sales together, which is what
	// matters when one sale's loss offsets another's gain.
	Tax     dec.D `json:"tax"`
	Reserve dec.D `json:"reserve"`
}

// BuildRebalance works out the orders that move the account to a target as
// of a date. A nil target means the active model's, as the investment
// portfolio holds it. reserve is cash to leave uninvested; negative means
// the setting.
func BuildRebalance(doc store.Doc, asOf day.Day, target *strategy.Ticket, reserve dec.D) (RebalanceView, error) {
	d, err := Derive(doc)
	if err != nil {
		return RebalanceView{}, err
	}
	if reserve < 0 {
		reserve = doc.Settings.Reserve
	}
	v := RebalanceView{AsOf: asOf, Reserve: reserve, Lines: []RebalanceLine{}}
	active := activeOf(Models(doc, asOf))
	v.Model = active.Model
	if target != nil {
		v.Target = *target
	} else {
		v.Target = active.Target
	}
	if v.Target.IsZero() {
		v.Problem = "No target is on record for the selected model. Enter one here."
		v.Plan = strategy.Plan{Orders: []strategy.Order{}}
		return v, nil
	}
	if msg := v.Target.Check(); msg != "" {
		v.Problem = "The target fails the guide's audit check: " + msg + "."
	}

	holdings := map[string]dec.D{}
	shares := map[string]dec.D{}
	priceOf := map[string]float64{}
	for _, l := range d.Book.Lots {
		shares[l.Symbol] += l.Shares
	}
	for sym, n := range shares {
		if bar, ok := d.Prices.Latest(sym, asOf); ok {
			priceOf[sym] = bar.Close
			holdings[sym] = n.Mul(dec.FromFloat(bar.Close)).RoundCents()
		}
	}
	for _, f := range strategy.TradingFunds {
		if _, ok := priceOf[f]; !ok {
			if bar, ok := d.Prices.Latest(f, asOf); ok {
				priceOf[f] = bar.Close
			}
		}
	}
	v.Plan = strategy.Rebalance(holdings, d.Book.Cash, v.Target, reserve)

	// Price the sales together, in one hypothetical replay, so that their
	// gains and losses net as they would on the day.
	year := asOf.Year()
	base := tax.For(doc.Settings.Tax, d.Book.Sales, d.Book.Income, year).Total
	hyp := append([]ledger.Txn{}, doc.Txns...)
	for _, o := range v.Plan.Orders {
		line := RebalanceLine{Order: o, Price: priceOf[o.Symbol]}
		if line.Price > 0 {
			line.Shares = o.Delta.Div(dec.FromFloat(line.Price))
			// Selling the whole position sells the shares held, not a
			// rounded quotient of them.
			if o.Target == 0 && o.Delta < 0 {
				line.Shares = -shares[o.Symbol]
			}
		}
		if o.Delta < 0 && line.Price > 0 {
			n := min(-line.Shares, shares[o.Symbol])
			sale := ledger.Txn{Date: asOf, Symbol: o.Symbol, Shares: n, Price: dec.FromFloat(line.Price)}
			if opts, err := tax.SimulateSale(doc.Settings.Tax, doc.Txns, doc.Settings.LedgerOptions(), sale); err == nil {
				for _, opt := range opts {
					if opt.Method == doc.Settings.LotMethod {
						line.Tax, line.Disallowed = opt.Tax, opt.Disallowed
					}
				}
			}
			sale.ID = "~rebalance-" + o.Symbol
			sale.Kind = ledger.Sell
			hyp = append(hyp, sale)
		}
		if o.Delta > 0 {
			for _, s := range d.Book.Sales {
				if s.Symbol == o.Symbol && s.Gain < 0 && asOf.Sub(s.Sold) >= 0 && asOf.Sub(s.Sold) <= ledger.WashWindow {
					line.Wash = true
				}
			}
		}
		v.Lines = append(v.Lines, line)
	}
	if after, err := ledger.Replay(hyp, doc.Settings.LedgerOptions()); err == nil {
		v.Tax = tax.For(doc.Settings.Tax, after.Sales, after.Income, year).Total - base
	}
	return v, nil
}
