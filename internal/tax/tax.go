// Package tax estimates what a year's investment results cost in tax, and
// what a sale that has not happened yet would add.
//
// It is a planning estimate at marginal rates, not a return. It takes the
// rates as given (Profile) rather than working them out from income, nets
// gains and losses the way Schedule D does, and treats the state as taxing
// everything at one rate, which is how California works. It does not know
// about the rest of a household's return, the alternative minimum tax, or
// what a fund's year-end forms will say. The broker's 1099-B is the record.
package tax

import (
	"errors"
	"sort"

	"github.com/chinmay28/HHF/internal/dec"
	"github.com/chinmay28/HHF/internal/ledger"
)

// Profile is the investor's tax position, as marginal rates. Rates are
// fractions: 0.37 is 37%.
type Profile struct {
	// Ordinary is the federal rate on ordinary income, which is what
	// short-term gains, interest and non-qualified dividends are taxed at.
	Ordinary float64 `json:"ordinary"`
	// LongTerm is the federal rate on long-term gains and qualified
	// dividends: 0, 0.15 or 0.20.
	LongTerm float64 `json:"longTerm"`
	// Collectibles caps the federal rate on long-term gains from
	// collectibles, which is how a gold trust such as GLD is taxed. The rate
	// used is the lower of this and Ordinary.
	Collectibles float64 `json:"collectibles"`
	// NIIT is the net investment income tax rate, 0.038 for an investor over
	// the income threshold and 0 for one under it.
	NIIT float64 `json:"niit"`
	// State is the state rate, applied to every gain and all income alike.
	State float64 `json:"state"`
	// LossLimit is how much net capital loss may offset other income in a
	// year: $3,000, or $1,500 married filing separately.
	LossLimit dec.D `json:"lossLimit"`
	// CarryShort and CarryLong are capital losses carried into the first
	// year the ledger covers, as positive amounts.
	CarryShort dec.D `json:"carryShort"`
	CarryLong  dec.D `json:"carryLong"`
	// CollectibleSymbols are the holdings taxed as collectibles.
	CollectibleSymbols []string `json:"collectibleSymbols"`
	// QualifiedSymbols are the funds whose dividends are presumed qualified
	// when a dividend does not say. The year-end 1099-DIV is what decides.
	QualifiedSymbols []string `json:"qualifiedSymbols"`
}

// Default is the illustration on page 22 of the HHF2026 guide: the top
// federal bracket, the surtax and the 2026 California rate, 52.1% in all on a
// short-term gain. It is a starting point to edit, not a guess at anyone's
// bracket.
func Default() Profile {
	return Profile{
		Ordinary:           0.37,
		LongTerm:           0.20,
		Collectibles:       0.28,
		NIIT:               0.038,
		State:              0.113,
		LossLimit:          dec.Int(3000),
		CollectibleSymbols: []string{"GLDM", "GLD"},
		QualifiedSymbols:   []string{"VTI", "QQQM", "QQQ"},
	}
}

// Validate checks that every rate is a fraction between 0 and 1 and no
// amount is negative.
func (p Profile) Validate() error {
	for _, r := range []float64{p.Ordinary, p.LongTerm, p.Collectibles, p.NIIT, p.State} {
		if r < 0 || r > 1 || r != r {
			return errors.New("a tax rate must be between 0 and 1 (0.37 for 37%)")
		}
	}
	if p.LossLimit < 0 || p.CarryShort < 0 || p.CarryLong < 0 {
		return errors.New("the loss limit and carryovers cannot be negative")
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// IsCollectible reports whether a symbol's long-term gains are taxed as
// collectibles gains.
func (p Profile) IsCollectible(symbol string) bool { return contains(p.CollectibleSymbols, symbol) }

// ShortRate is the combined marginal rate on a short-term gain.
func (p Profile) ShortRate() float64 { return p.Ordinary + p.NIIT + p.State }

// LongRate is the combined marginal rate on a long-term gain: the
// collectibles one if collectible is true.
func (p Profile) LongRate(collectible bool) float64 {
	if collectible {
		return min(p.Ordinary, p.Collectibles) + p.NIIT + p.State
	}
	return p.LongTerm + p.NIIT + p.State
}

// Year is one tax year's investment results and the tax estimated on them.
type Year struct {
	Year int `json:"year"`

	// What was recognized, before netting. Losses are negative. A loss that a
	// wash sale disallowed is not here; it is in Disallowed.
	ShortGain       dec.D `json:"shortGain"`
	ShortLoss       dec.D `json:"shortLoss"`
	LongGain        dec.D `json:"longGain"`
	LongLoss        dec.D `json:"longLoss"`
	CollectibleGain dec.D `json:"collectibleGain"`
	CollectibleLoss dec.D `json:"collectibleLoss"`
	Disallowed      dec.D `json:"disallowed"`

	QualifiedDividends dec.D `json:"qualifiedDividends"`
	OrdinaryDividends  dec.D `json:"ordinaryDividends"`
	Interest           dec.D `json:"interest"`

	CarryInShort dec.D `json:"carryInShort"`
	CarryInLong  dec.D `json:"carryInLong"`

	// After netting: the gain left to tax in each group, never negative.
	NetShort       dec.D `json:"netShort"`
	NetLong        dec.D `json:"netLong"`
	NetCollectible dec.D `json:"netCollectible"`
	// LossDeduction is the net loss used against other income this year.
	LossDeduction dec.D `json:"lossDeduction"`
	CarryOutShort dec.D `json:"carryOutShort"`
	CarryOutLong  dec.D `json:"carryOutLong"`

	// The estimate. Federal and State are negative when a loss deduction
	// outweighs the year's gains and income: tax saved elsewhere.
	Federal dec.D `json:"federal"`
	NIIT    dec.D `json:"niit"`
	State   dec.D `json:"state"`
	Total   dec.D `json:"total"`
}

// Realized is the year's net recognized gain or loss, all groups together.
func (y Year) Realized() dec.D {
	return y.ShortGain + y.ShortLoss + y.LongGain + y.LongLoss + y.CollectibleGain + y.CollectibleLoss
}

// Years summarizes every tax year from the first with a sale or income
// through the year given, carrying each year's unused losses into the next.
// A year with nothing in it still appears, since it may pass a carryover on.
// It returns nothing if there is no activity up to that year.
func Years(p Profile, sales []ledger.Realized, income []ledger.Income, through int) []Year {
	first := 0
	note := func(y int) {
		if y <= through && (first == 0 || y < first) {
			first = y
		}
	}
	for _, s := range sales {
		note(s.Sold.Year())
	}
	for _, in := range income {
		note(in.Date.Year())
	}
	if first == 0 {
		if p.CarryShort == 0 && p.CarryLong == 0 {
			return nil
		}
		first = through
	}

	by := map[int]*Year{}
	for y := first; y <= through; y++ {
		by[y] = &Year{Year: y}
	}
	for _, s := range sales {
		y := by[s.Sold.Year()]
		if y == nil {
			continue
		}
		y.Disallowed += s.Disallowed
		g := s.Recognized()
		gain, loss := &y.ShortGain, &y.ShortLoss
		if s.LongTerm {
			gain, loss = &y.LongGain, &y.LongLoss
			if p.IsCollectible(s.Symbol) {
				gain, loss = &y.CollectibleGain, &y.CollectibleLoss
			}
		}
		if g >= 0 {
			*gain += g
		} else {
			*loss += g
		}
	}
	for _, in := range income {
		y := by[in.Date.Year()]
		if y == nil {
			continue
		}
		switch {
		case in.Kind == ledger.Interest:
			y.Interest += in.Amount
		case in.Qualified != nil && *in.Qualified,
			in.Qualified == nil && contains(p.QualifiedSymbols, in.Symbol):
			y.QualifiedDividends += in.Amount
		default:
			y.OrdinaryDividends += in.Amount
		}
	}

	out := make([]Year, 0, len(by))
	carryS, carryL := p.CarryShort, p.CarryLong
	for y := first; y <= through; y++ {
		yr := by[y]
		yr.CarryInShort, yr.CarryInLong = carryS, carryL
		p.settle(yr)
		carryS, carryL = yr.CarryOutShort, yr.CarryOutLong
		out = append(out, *yr)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Year < out[j].Year })
	return out
}

// For returns the summary of one year, or a zero Year carrying only the year
// number if the ledger has nothing up to it.
func For(p Profile, sales []ledger.Realized, income []ledger.Income, year int) Year {
	ys := Years(p, sales, income, year)
	if len(ys) == 0 {
		return Year{Year: year}
	}
	return ys[len(ys)-1]
}

// offset uses up to all of loss against gain, where both are positive
// amounts, and reduces each by what was used.
func offset(loss, gain *dec.D) {
	if *loss <= 0 || *gain <= 0 {
		return
	}
	n := min(*loss, *gain)
	*loss -= n
	*gain -= n
}

// settle nets the year's groups against each other in Schedule D's order and
// prices what is left.
//
// Long-term gains come in two groups, collectibles (taxed at up to 28%) and
// the rest. A loss is used where it saves the taxpayer least: a loss carried
// in, and a net short-term loss, come off collectibles gains first. Only when
// the long-term side is a net loss does it reduce short-term gains.
func (p Profile) settle(y *Year) {
	st := y.ShortGain + y.ShortLoss - y.CarryInShort
	c := y.CollectibleGain + y.CollectibleLoss
	l := y.LongGain + y.LongLoss

	carry := y.CarryInLong
	offset(&carry, &c)
	l -= carry
	if c < 0 { // a net collectibles loss is just a long-term loss
		l += c
		c = 0
	}
	if l < 0 && c > 0 {
		loss := -l
		offset(&loss, &c)
		l = -loss
	}
	// Here c >= 0, and l < 0 only if c == 0.

	switch {
	case st < 0:
		loss := -st
		offset(&loss, &c)
		if l > 0 {
			offset(&loss, &l)
		}
		st = -loss
	case st > 0 && l < 0:
		loss := -l
		offset(&loss, &st)
		l = -loss
	}

	y.NetShort = max(st, 0)
	y.NetCollectible = c
	y.NetLong = max(l, 0)

	// What is still a loss offsets other income up to the limit, short-term
	// first, and the rest carries forward keeping its character.
	lossS, lossL := max(-st, 0), max(-l, 0)
	y.LossDeduction = min(p.LossLimit, lossS+lossL)
	y.CarryOutShort = max(lossS-y.LossDeduction, 0)
	y.CarryOutLong = lossL - max(y.LossDeduction-lossS, 0)

	rate := func(r float64) dec.D { return dec.FromFloat(r) }
	ordinaryIncome := y.NetShort + y.OrdinaryDividends + y.Interest - y.LossDeduction
	preferential := y.NetLong + y.QualifiedDividends
	y.Federal = (ordinaryIncome.Mul(rate(p.Ordinary)) +
		y.NetCollectible.Mul(rate(min(p.Ordinary, p.Collectibles))) +
		preferential.Mul(rate(p.LongTerm))).RoundCents()
	base := ordinaryIncome + preferential + y.NetCollectible
	y.NIIT = max(base, 0).Mul(rate(p.NIIT)).RoundCents()
	y.State = base.Mul(rate(p.State)).RoundCents()
	y.Total = y.Federal + y.NIIT + y.State
}
