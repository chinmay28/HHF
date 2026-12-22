// Package prices holds what each fund closed at, day by day, and the cash it
// paid.
//
// Prices are on a split-adjusted, dividend-unadjusted basis: the close as it
// printed (restated only for later splits), with distributions recorded
// separately on their ex-dates. That is the basis the HHF2026 rules use for
// the stock-to-gold ratio, and it lets a total-return index be built from the
// two without counting a distribution twice.
//
// Prices are float64, not dec.D: nothing here is added up into a ledger, and
// returns are ratios.
package prices

import (
	"sort"
	"strings"

	"github.com/chinmay28/HHF/internal/day"
)

// Bar is one session of one fund.
type Bar struct {
	Date day.Day `json:"date"`
	// Open is the session's opening price, or zero if not recorded. Only a
	// trade at the open needs it.
	Open  float64 `json:"open,omitempty"`
	Close float64 `json:"close"`
	// Dividend is the cash paid per share to holders as of this ex-date.
	Dividend float64 `json:"dividend,omitempty"`
}

// Book is every fund's bars, by symbol, each list in date order with one bar
// per date. The zero value is not usable; make one with make(Book) or New.
type Book map[string][]Bar

// New returns an empty book.
func New() Book { return Book{} }

// Symbol returns the form symbols are stored under.
func Symbol(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

// Upsert records bars for a symbol. A bar for a date already present is
// merged into it: a field the new bar sets replaces the old one, and a field
// it leaves at zero keeps what was there, so a close entered by hand
// survives a later entry of that day's dividend. Bars with no date or
// nothing set are ignored. It returns how many bars were added or changed.
func (b Book) Upsert(symbol string, bars ...Bar) int {
	symbol = Symbol(symbol)
	if symbol == "" {
		return 0
	}
	list := b[symbol]
	changed := 0
	for _, n := range bars {
		if n.Date.IsZero() || (n.Open == 0 && n.Close == 0 && n.Dividend == 0) {
			continue
		}
		i := sort.Search(len(list), func(i int) bool { return list[i].Date >= n.Date })
		if i < len(list) && list[i].Date == n.Date {
			old := list[i]
			if n.Open != 0 {
				list[i].Open = n.Open
			}
			if n.Close != 0 {
				list[i].Close = n.Close
			}
			if n.Dividend != 0 {
				list[i].Dividend = n.Dividend
			}
			if list[i] != old {
				changed++
			}
			continue
		}
		list = append(list, Bar{})
		copy(list[i+1:], list[i:])
		list[i] = n
		changed++
	}
	b[symbol] = list
	return changed
}

// Delete removes a symbol's bar for a date and reports whether there was one.
func (b Book) Delete(symbol string, date day.Day) bool {
	symbol = Symbol(symbol)
	list := b[symbol]
	i := sort.Search(len(list), func(i int) bool { return list[i].Date >= date })
	if i >= len(list) || list[i].Date != date {
		return false
	}
	b[symbol] = append(list[:i], list[i+1:]...)
	if len(b[symbol]) == 0 {
		delete(b, symbol)
	}
	return true
}

// At returns the symbol's bar for exactly this date.
func (b Book) At(symbol string, date day.Day) (Bar, bool) {
	list := b[symbol]
	i := sort.Search(len(list), func(i int) bool { return list[i].Date >= date })
	if i < len(list) && list[i].Date == date {
		return list[i], true
	}
	return Bar{}, false
}

// Latest returns the symbol's most recent bar with a close on or before the
// date: the price to value a holding at when the day itself has none.
func (b Book) Latest(symbol string, onOrBefore day.Day) (Bar, bool) {
	list := b[symbol]
	i := sort.Search(len(list), func(i int) bool { return list[i].Date > onOrBefore })
	for i--; i >= 0; i-- {
		if list[i].Close > 0 {
			return list[i], true
		}
	}
	return Bar{}, false
}

// Symbols returns the symbols with at least one bar, in order.
func (b Book) Symbols() []string {
	out := make([]string, 0, len(b))
	for s, list := range b {
		if len(list) > 0 {
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// Clone returns a deep copy, so that a caller can add to it without changing
// the original.
func (b Book) Clone() Book {
	out := make(Book, len(b))
	for s, list := range b {
		out[s] = append([]Bar(nil), list...)
	}
	return out
}

// Fill adds a close for a symbol and date only if the book has no close for
// that date. It is how a trade's own price stands in for a market price
// nobody entered, without ever overriding one that was.
func (b Book) Fill(symbol string, date day.Day, close float64) {
	symbol = Symbol(symbol)
	if close <= 0 || symbol == "" {
		return
	}
	if bar, ok := b.At(symbol, date); ok && bar.Close > 0 {
		return
	}
	b.Upsert(symbol, Bar{Date: date, Close: close})
}

// Level is one point of an index.
type Level struct {
	Date  day.Day `json:"date"`
	Value float64 `json:"value"`
}

// TotalReturn builds the symbol's total-return index: what one unit grows to
// with every distribution reinvested at that ex-date's close. Each day's
// growth is (close + dividend) / previous close, as on page 23 of the guide.
// The index is 1 on the first bar with a close. Bars without a close are
// skipped; a dividend on one is carried to the next that has.
func (b Book) TotalReturn(symbol string) []Level {
	var out []Level
	var prev, carried float64
	level := 1.0
	for _, bar := range b[symbol] {
		if bar.Close <= 0 {
			carried += bar.Dividend
			continue
		}
		if prev > 0 {
			level *= (bar.Close + bar.Dividend + carried) / prev
		}
		carried = 0
		prev = bar.Close
		out = append(out, Level{Date: bar.Date, Value: level})
	}
	return out
}

// LevelAt returns the latest level on or before the date.
func LevelAt(levels []Level, date day.Day) (Level, bool) {
	i := sort.Search(len(levels), func(i int) bool { return levels[i].Date > date })
	if i == 0 {
		return Level{}, false
	}
	return levels[i-1], true
}
