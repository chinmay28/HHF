// Package store keeps the investor's whole record in one JSON file and
// guards the one rule that everything else relies on: what is stored always
// replays.
//
// The record is a Doc: the transactions, the prices, the strategy's
// decisions and the settings. Everything shown on a screen is derived from
// it, so the file is also the backup, and restoring one restores everything.
//
// Changes go through Update, which works on a copy, checks the result, and
// only then writes it and swaps it in. A change that would leave the ledger
// unable to replay (a sale of shares that are not there, say) is refused and
// nothing is altered. The file is replaced by rename, never written in
// place, so a crash mid-write leaves the old file whole; the version before
// each change is kept beside it as a .bak.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/chinmay28/HHF/internal/dec"
	"github.com/chinmay28/HHF/internal/ledger"
	"github.com/chinmay28/HHF/internal/paper"
	"github.com/chinmay28/HHF/internal/prices"
	"github.com/chinmay28/HHF/internal/strategy"
	"github.com/chinmay28/HHF/internal/tax"
)

// Version is the Doc layout this build writes. A file from a newer build is
// refused rather than half-understood.
const Version = 1

// Settings are the investor's choices.
type Settings struct {
	Tax tax.Profile `json:"tax"`
	// LotMethod chooses lots for a sale that does not say; it should match
	// the cost-basis method on file at the broker.
	LotMethod ledger.Method `json:"lotMethod"`
	// WashSales turns the wash-sale adjustment on.
	WashSales bool `json:"washSales"`
	// Reserve is cash a rebalance leaves uninvested, for costs.
	Reserve dec.D `json:"reserve"`
	// Benchmarks are extra symbols to compare the account with, beyond the
	// strategy's own funds.
	Benchmarks []string `json:"benchmarks"`
}

// Doc is the whole record.
type Doc struct {
	Version int          `json:"version"`
	Txns    []ledger.Txn `json:"txns"`
	// Prices are the closes, opening prices and distributions on file. The
	// five strategy funds' are also what the paper models are run from.
	Prices prices.Book `json:"prices"`
	// CPI is the unadjusted CPI-U index level (CPIAUCNS) by month, keyed
	// "2026-11".
	CPI      map[string]float64 `json:"cpi"`
	Settings Settings           `json:"settings"`
}

// NewDoc is the record a first run starts from: no trades, no prices, the
// CPI levels in the manual's snapshot, and the guide's illustrative tax
// rates.
func NewDoc() Doc {
	cpi := map[string]float64{}
	for month, level := range paper.Default().CPI {
		cpi[month] = level
	}
	return Doc{
		Version: Version,
		Txns:    []ledger.Txn{},
		Prices:  prices.New(),
		CPI:     cpi,
		Settings: Settings{
			Tax:        tax.Default(),
			LotMethod:  ledger.FIFO,
			WashSales:  true,
			Benchmarks: []string{},
		},
	}
}

// LedgerOptions are the replay options the settings imply.
func (s Settings) LedgerOptions() ledger.Options {
	return ledger.Options{Method: s.LotMethod, NoWashSales: !s.WashSales}
}

// normalize fills in what an older or hand-edited file may lack, so the
// rest of the program never meets a nil map or an empty method.
func (d *Doc) normalize() {
	if d.Version == 0 {
		d.Version = Version
	}
	if d.Txns == nil {
		d.Txns = []ledger.Txn{}
	}
	if d.Prices == nil {
		d.Prices = prices.New()
	}
	if d.CPI == nil {
		d.CPI = map[string]float64{}
	}
	if d.Settings.LotMethod == "" {
		d.Settings.LotMethod = ledger.FIFO
	}
	if d.Settings.Benchmarks == nil {
		d.Settings.Benchmarks = []string{}
	}
	if d.Settings.Tax.CollectibleSymbols == nil {
		d.Settings.Tax.CollectibleSymbols = []string{}
	}
	if d.Settings.Tax.QualifiedSymbols == nil {
		d.Settings.Tax.QualifiedSymbols = []string{}
	}
	// A record from before orders moved to QQQM and GLDM lists only the
	// reference funds. The trading funds are taxed the same way: gold held
	// in a trust is a collectible under either ticker.
	d.Settings.Tax.CollectibleSymbols = withTrading(d.Settings.Tax.CollectibleSymbols)
	d.Settings.Tax.QualifiedSymbols = withTrading(d.Settings.Tax.QualifiedSymbols)
}

// withTrading adds, after each reference fund in a list, the fund traded
// in its place if the list lacks it.
func withTrading(symbols []string) []string {
	have := map[string]bool{}
	for _, s := range symbols {
		have[s] = true
	}
	out := make([]string, 0, len(symbols))
	for _, s := range symbols {
		out = append(out, s)
		if t := strategy.TradingFund(s); t != s && !have[t] {
			have[t] = true
			out = append(out, t)
		}
	}
	return out
}

// Validate checks the rule the store exists to keep: the settings are sound
// and the transactions replay.
func (d *Doc) Validate() error {
	if d.Version > Version {
		return fmt.Errorf("this file was written by a newer version (layout %d; this build reads up to %d)", d.Version, Version)
	}
	if !d.Settings.LotMethod.Valid() {
		return fmt.Errorf("unknown lot method %q", d.Settings.LotMethod)
	}
	if err := d.Settings.Tax.Validate(); err != nil {
		return err
	}
	if d.Settings.Reserve < 0 {
		return errors.New("the cash reserve cannot be negative")
	}
	for month, level := range d.CPI {
		if len(month) != 7 || month[4] != '-' || !(level > 0) {
			return fmt.Errorf("CPI entry %q: want a month like 2026-11 and a level above zero", month)
		}
	}
	for _, t := range d.Txns {
		if t.ID == "" {
			return errors.New("a transaction has no id")
		}
	}
	if _, err := ledger.Replay(d.Txns, d.Settings.LedgerOptions()); err != nil {
		return err
	}
	return nil
}

// clone returns a deep copy, by way of the same encoding the file uses.
func (d Doc) clone() (Doc, error) {
	b, err := json.Marshal(d)
	if err != nil {
		return Doc{}, err
	}
	var out Doc
	if err := json.Unmarshal(b, &out); err != nil {
		return Doc{}, err
	}
	out.normalize()
	return out, nil
}

// Store is a Doc and the file it lives in. It is safe for concurrent use.
type Store struct {
	path string
	mu   sync.RWMutex
	doc  Doc
}

// Open loads the record at path, or starts a new one if there is no file
// yet. An empty path keeps the record in memory only, for tests and for
// trying the program out. It fails on a file that cannot be read, is not a
// record, or does not pass Validate, without touching it.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	if path == "" {
		s.doc = NewDoc()
		return s, nil
	}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		s.doc = NewDoc()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		return s, s.write(s.doc)
	case err != nil:
		return nil, err
	}
	doc, err := Decode(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	s.doc = doc
	return s, nil
}

// Decode reads a record from its JSON and checks it.
func Decode(b []byte) (Doc, error) {
	var doc Doc
	if err := json.Unmarshal(b, &doc); err != nil {
		return Doc{}, fmt.Errorf("not a record this program wrote: %v", err)
	}
	doc.normalize()
	if err := doc.Validate(); err != nil {
		return Doc{}, err
	}
	return doc, nil
}

// Path returns the file the store writes, or "" for one held in memory.
func (s *Store) Path() string { return s.path }

// View calls fn with the current record under a read lock. fn must not
// change it or keep it.
func (s *Store) View(fn func(Doc)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.doc)
}

// Update applies fn to a copy of the record. If fn succeeds and the result
// is valid, it is written to the file and becomes the record; otherwise the
// error is returned and nothing changes.
func (s *Store) Update(fn func(*Doc) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.doc.clone()
	if err != nil {
		return err
	}
	if err := fn(&next); err != nil {
		return err
	}
	next.normalize()
	if err := next.Validate(); err != nil {
		return err
	}
	if err := s.write(next); err != nil {
		return err
	}
	s.doc = next
	return nil
}

// Export returns the record as the JSON the file holds: a backup.
func (s *Store) Export() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return json.MarshalIndent(s.doc, "", "  ")
}

// Import replaces the whole record with a backup, if it is a valid one.
func (s *Store) Import(b []byte) error {
	doc, err := Decode(b)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.write(doc); err != nil {
		return err
	}
	s.doc = doc
	return nil
}

func (s *Store) write(doc Doc) error {
	if s.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// Keep the version being replaced. Losing the backup is not a reason to
	// lose the write.
	if old, err := os.ReadFile(s.path); err == nil {
		_ = os.WriteFile(s.path+".bak", old, 0o600)
	}
	return os.Rename(tmp.Name(), s.path)
}
