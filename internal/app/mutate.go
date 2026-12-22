package app

import (
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/dec"
	"github.com/chinmay28/HHF/internal/ledger"
	"github.com/chinmay28/HHF/internal/prices"
	"github.com/chinmay28/HHF/internal/store"
)

// ErrNotFound is returned when the thing to change is not in the record.
var ErrNotFound = errors.New("not found")

func newID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // the system's random source failing is not recoverable
	}
	return hex.EncodeToString(b[:])
}

// AddTxns appends transactions to the record, giving each a new id, and
// returns them as stored. They are checked one by one here; whether the
// ledger still replays with them is store.Update's check.
func AddTxns(doc *store.Doc, txns ...ledger.Txn) ([]ledger.Txn, error) {
	out := make([]ledger.Txn, 0, len(txns))
	for i, t := range txns {
		t = t.Normalize()
		t.ID = newID()
		if err := t.Validate(); err != nil {
			if len(txns) > 1 {
				return nil, fmt.Errorf("transaction %d: %v", i+1, err)
			}
			return nil, err
		}
		doc.Txns = append(doc.Txns, t)
		out = append(out, t)
	}
	return out, nil
}

// UpdateTxn replaces the transaction with the given id, keeping its id and
// its place in the list.
func UpdateTxn(doc *store.Doc, id string, t ledger.Txn) (ledger.Txn, error) {
	for i := range doc.Txns {
		if doc.Txns[i].ID != id {
			continue
		}
		t = t.Normalize()
		t.ID = id
		if err := t.Validate(); err != nil {
			return ledger.Txn{}, err
		}
		doc.Txns[i] = t
		return t, nil
	}
	return ledger.Txn{}, ErrNotFound
}

// DeleteTxn removes the transaction with the given id.
func DeleteTxn(doc *store.Doc, id string) error {
	for i := range doc.Txns {
		if doc.Txns[i].ID == id {
			doc.Txns = append(doc.Txns[:i], doc.Txns[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

// PutPrices records bars for a symbol and returns how many were new or
// changed.
func PutPrices(doc *store.Doc, symbol string, bars ...prices.Bar) (int, error) {
	symbol = prices.Symbol(symbol)
	if symbol == "" {
		return 0, errors.New("a symbol is required")
	}
	for _, b := range bars {
		if b.Date.IsZero() {
			return 0, errors.New("a date is required")
		}
		if b.Open < 0 || b.Close < 0 || b.Dividend < 0 || b.Open != b.Open || b.Close != b.Close || b.Dividend != b.Dividend {
			return 0, errors.New("prices cannot be negative")
		}
	}
	return doc.Prices.Upsert(symbol, bars...), nil
}

// ImportPrices reads a price CSV into the record and returns how many bars
// were new or changed.
func ImportPrices(doc *store.Doc, r io.Reader, defaultSymbol string) (int, error) {
	parsed, err := prices.ParseCSV(r, defaultSymbol)
	if err != nil {
		return 0, err
	}
	n := 0
	for sym, bars := range parsed {
		n += doc.Prices.Upsert(sym, bars...)
	}
	return n, nil
}

// DeletePrice removes one symbol's bar for one date.
func DeletePrice(doc *store.Doc, symbol string, date day.Day) error {
	if !doc.Prices.Delete(symbol, date) {
		return ErrNotFound
	}
	return nil
}

// SetCPI records a month's CPI-U level; a level of zero removes the month.
func SetCPI(doc *store.Doc, month string, level float64) error {
	if _, err := day.Parse(month + "-01"); err != nil || len(month) != 7 {
		return fmt.Errorf("%q is not a month like 2026-11", month)
	}
	if level < 0 || level != level {
		return errors.New("the index level cannot be negative")
	}
	if level == 0 {
		delete(doc.CPI, month)
		return nil
	}
	doc.CPI[month] = level
	return nil
}

// SetSettings replaces the settings. Symbols are tidied to upper case.
func SetSettings(doc *store.Doc, s store.Settings) error {
	tidy := func(list []string) []string {
		out := []string{}
		seen := map[string]bool{}
		for _, v := range list {
			v = prices.Symbol(v)
			if v != "" && !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
		return out
	}
	s.Benchmarks = tidy(s.Benchmarks)
	s.Tax.CollectibleSymbols = tidy(s.Tax.CollectibleSymbols)
	s.Tax.QualifiedSymbols = tidy(s.Tax.QualifiedSymbols)
	doc.Settings = s
	return nil
}

var txnColumns = []string{"date", "kind", "symbol", "shares", "price", "amount", "fee", "method", "qualified", "note"}

// WriteTxnCSV writes the transactions in date order, in the form
// ParseTxnCSV reads.
func WriteTxnCSV(w io.Writer, txns []ledger.Txn) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(txnColumns); err != nil {
		return err
	}
	num := func(d dec.D) string {
		if d == 0 {
			return ""
		}
		return d.String()
	}
	for _, t := range ledger.Sorted(txns) {
		q := ""
		if t.Qualified != nil {
			q = fmt.Sprint(*t.Qualified)
		}
		rec := []string{
			t.Date.String(), string(t.Kind), t.Symbol, num(t.Shares), num(t.Price),
			num(t.Amount), num(t.Fee), string(t.Method), q, t.Note,
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// ParseTxnCSV reads transactions from a spreadsheet. The first row names
// the columns, in any order:
//
//	date      YYYY-MM-DD or M/D/YYYY
//	kind      buy, sell, dividend, interest, deposit, withdrawal, fee, split
//	          (also: type, action; "bought" and "sold" are understood)
//	symbol    (also: ticker)
//	shares    (also: quantity, qty)
//	price
//	amount    for dividends, interest, deposits, withdrawals and fees
//	fee       a trade's commission (also: commission)
//	method    a sale's lot method, optional
//	qualified true or false for a dividend, optional
//	note      (also: description, memo)
//
// Only date and kind are required of the file; each row then needs what its
// kind needs. The transactions come back unvalidated and without ids, for
// AddTxns.
func ParseTxnCSV(r io.Reader) ([]ledger.Txn, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	header, err := cr.Read()
	if err != nil {
		return nil, errors.New("the file is empty")
	}
	alias := map[string]string{
		"type": "kind", "action": "kind", "ticker": "symbol",
		"quantity": "shares", "qty": "shares", "commission": "fee",
		"description": "note", "memo": "note",
	}
	col := map[string]int{}
	for i, h := range header {
		name := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))
		if a, ok := alias[name]; ok {
			name = a
		}
		if _, dup := col[name]; !dup {
			col[name] = i
		}
	}
	for _, need := range []string{"date", "kind"} {
		if _, ok := col[need]; !ok {
			return nil, fmt.Errorf("the first row must name the columns, including %q", need)
		}
	}
	field := func(rec []string, name string) string {
		i, ok := col[name]
		if !ok || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}
	kindAlias := map[string]ledger.Kind{
		"bought": ledger.Buy, "sold": ledger.Sell, "div": ledger.Dividend,
		"dividends": ledger.Dividend, "withdraw": ledger.Withdrawal,
	}

	var out []ledger.Txn
	for line := 2; ; line++ {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("row %d: %v", line, err)
		}
		blank := true
		for _, f := range rec {
			if strings.TrimSpace(f) != "" {
				blank = false
			}
		}
		if blank {
			continue
		}
		fail := func(err error) ([]ledger.Txn, error) { return nil, fmt.Errorf("row %d: %v", line, err) }

		var t ledger.Txn
		if t.Date, err = day.ParseAny(field(rec, "date")); err != nil {
			return fail(fmt.Errorf("date %q is not YYYY-MM-DD or M/D/YYYY", field(rec, "date")))
		}
		k := strings.ToLower(field(rec, "kind"))
		t.Kind = ledger.Kind(k)
		if a, ok := kindAlias[k]; ok {
			t.Kind = a
		}
		t.Symbol = field(rec, "symbol")
		t.Note = field(rec, "note")
		t.Method = ledger.Method(strings.ToLower(field(rec, "method")))
		for name, dst := range map[string]*dec.D{"shares": &t.Shares, "price": &t.Price, "amount": &t.Amount, "fee": &t.Fee} {
			s := field(rec, name)
			if s == "" {
				continue
			}
			v, err := dec.Parse(s)
			if err != nil {
				return fail(fmt.Errorf("%s: %v", name, err))
			}
			// A broker's export may sign a sale's quantity or a
			// withdrawal's amount; the kind already says the direction.
			*dst = v.Abs()
		}
		switch strings.ToLower(field(rec, "qualified")) {
		case "true", "yes", "y", "1":
			yes := true
			t.Qualified = &yes
		case "false", "no", "n", "0":
			no := false
			t.Qualified = &no
		}
		t = t.Normalize()
		if err := t.Validate(); err != nil {
			return fail(err)
		}
		out = append(out, t)
	}
	if len(out) == 0 {
		return nil, errors.New("the file has no transactions")
	}
	return out, nil
}
