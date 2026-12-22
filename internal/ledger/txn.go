// Package ledger turns a list of brokerage transactions into what an
// investor owns and what they have realized: cash, tax lots, sales matched to
// the lots they came from, income, and the money that went in and out.
//
// The transactions are the only record. Everything else is derived by
// replaying them in date order (Replay), so a correction to an old trade
// re-derives every lot and gain after it, and nothing can drift out of step
// with the list.
//
// The package knows the mechanics of lots, including the wash-sale rule, but
// no tax rates: what a gain costs is package tax's question.
package ledger

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/dec"
)

// Kind is what a transaction did.
type Kind string

const (
	Buy        Kind = "buy"        // shares in, cash out
	Sell       Kind = "sell"       // shares out, cash in
	Dividend   Kind = "dividend"   // a fund's cash distribution
	Interest   Kind = "interest"   // interest on cash
	Deposit    Kind = "deposit"    // money added from outside
	Withdrawal Kind = "withdrawal" // money taken out
	Fee        Kind = "fee"        // an account charge, not tied to one trade
	Split      Kind = "split"      // a share split; Shares is new shares per old
)

// Kinds lists every Kind, in the order a form offers them.
var Kinds = []Kind{Buy, Sell, Dividend, Interest, Deposit, Withdrawal, Fee, Split}

// Method is a rule for choosing which lots a sale takes its shares from.
type Method string

const (
	FIFO   Method = "fifo"   // oldest shares first
	LIFO   Method = "lifo"   // newest shares first
	HIFO   Method = "hifo"   // highest cost per share first
	TaxOpt Method = "taxopt" // losses before gains, long-term gains before short-term
)

// Methods lists every Method.
var Methods = []Method{FIFO, LIFO, HIFO, TaxOpt}

// Valid reports whether m names a method ("" does not).
func (m Method) Valid() bool {
	for _, k := range Methods {
		if m == k {
			return true
		}
	}
	return false
}

// LotPick names shares of one lot, for a sale of specific lots.
type LotPick struct {
	LotID  string `json:"lotId"`
	Shares dec.D  `json:"shares"`
}

// Txn is one transaction as the investor recorded it.
//
// Which fields matter depends on Kind:
//
//	buy, sell               Symbol, Shares, Price, Fee (a commission, optional)
//	dividend                Symbol, Amount, Qualified (optional)
//	interest, deposit,
//	withdrawal, fee         Amount
//	split                   Symbol, Shares (new shares for each old one)
//
// A sale takes its lots by Lots if given, any shares Lots leaves over by
// Method, and by the book's default method if Method is empty.
type Txn struct {
	ID        string    `json:"id"`
	Date      day.Day   `json:"date"`
	Kind      Kind      `json:"kind"`
	Symbol    string    `json:"symbol,omitempty"`
	Shares    dec.D     `json:"shares,omitempty"`
	Price     dec.D     `json:"price,omitempty"`
	Amount    dec.D     `json:"amount,omitempty"`
	Fee       dec.D     `json:"fee,omitempty"`
	Method    Method    `json:"method,omitempty"`
	Lots      []LotPick `json:"lots,omitempty"`
	Qualified *bool     `json:"qualified,omitempty"`
	Note      string    `json:"note,omitempty"`
}

// Normalize tidies what a form or a CSV supplied: the symbol in upper case
// with no spaces around it, and fields the Kind does not use cleared so that
// they cannot linger from an edit.
func (t Txn) Normalize() Txn {
	t.Symbol = strings.ToUpper(strings.TrimSpace(t.Symbol))
	t.Note = strings.TrimSpace(t.Note)
	switch t.Kind {
	case Buy:
		t.Amount, t.Method, t.Lots, t.Qualified = 0, "", nil, nil
	case Sell:
		t.Amount, t.Qualified = 0, nil
	case Dividend:
		t.Shares, t.Price, t.Fee, t.Method, t.Lots = 0, 0, 0, "", nil
	case Interest, Deposit, Withdrawal, Fee:
		t.Symbol, t.Shares, t.Price, t.Fee, t.Method, t.Lots, t.Qualified = "", 0, 0, 0, "", nil, nil
	case Split:
		t.Price, t.Amount, t.Fee, t.Method, t.Lots, t.Qualified = 0, 0, 0, "", nil, nil
	}
	return t
}

// Validate checks one transaction on its own: that its Kind is known and the
// fields that Kind needs are present and in range. Whether a sale has the
// shares to sell is Replay's to say, since that depends on the rest.
func (t Txn) Validate() error {
	if t.Date.IsZero() {
		return errors.New("a date is required")
	}
	needSymbol := func() error {
		if t.Symbol == "" {
			return errors.New("a symbol is required")
		}
		return nil
	}
	switch t.Kind {
	case Buy, Sell:
		if err := needSymbol(); err != nil {
			return err
		}
		if t.Shares <= 0 {
			return errors.New("shares must be more than zero")
		}
		if t.Price < 0 {
			return errors.New("the price cannot be negative")
		}
		if t.Fee < 0 {
			return errors.New("the fee cannot be negative")
		}
		if t.Kind == Sell {
			if t.Method != "" && !t.Method.Valid() {
				return fmt.Errorf("unknown lot method %q", t.Method)
			}
			var picked dec.D
			for _, p := range t.Lots {
				if p.LotID == "" || p.Shares <= 0 {
					return errors.New("each chosen lot needs an id and a share count above zero")
				}
				picked += p.Shares
			}
			if picked > t.Shares {
				return errors.New("the chosen lots add up to more shares than the sale")
			}
		}
	case Dividend:
		if err := needSymbol(); err != nil {
			return err
		}
		if t.Amount <= 0 {
			return errors.New("the amount must be more than zero")
		}
	case Interest, Deposit, Withdrawal, Fee:
		if t.Amount <= 0 {
			return errors.New("the amount must be more than zero")
		}
	case Split:
		if err := needSymbol(); err != nil {
			return err
		}
		if t.Shares <= 0 || t.Shares == dec.One {
			return errors.New("a split needs the new shares per old share, such as 2 for a two-for-one")
		}
	default:
		return fmt.Errorf("unknown kind %q", t.Kind)
	}
	return nil
}

// Sorted returns the transactions in the order Replay applies them: by date,
// and within a day in the order they were given. The input is not changed.
func Sorted(txns []Txn) []Txn {
	out := make([]Txn, len(txns))
	copy(out, txns)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

// TxnError is a Replay failure tied to the transaction that caused it.
type TxnError struct {
	ID  string
	Err error
}

func (e *TxnError) Error() string {
	if e.ID == "" {
		return e.Err.Error()
	}
	return fmt.Sprintf("transaction %s: %v", e.ID, e.Err)
}

func (e *TxnError) Unwrap() error { return e.Err }
