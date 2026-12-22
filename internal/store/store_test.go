package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/dec"
	"github.com/chinmay28/HHF/internal/ledger"
	"github.com/chinmay28/HHF/internal/prices"
)

func buy(id, date, sym, shares, price string) ledger.Txn {
	return ledger.Txn{
		ID: id, Date: day.MustParse(date), Kind: ledger.Buy, Symbol: sym,
		Shares: dec.MustParse(shares), Price: dec.MustParse(price),
	}
}

func TestOpenCreatesASeededRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "hhf.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.View(func(d Doc) {
		if len(d.CPI) != 13 || d.CPI["2026-11"] != 336.040 || d.Settings.LotMethod != ledger.FIFO || !d.Settings.WashSales {
			t.Errorf("seed = %+v", d)
		}
	})
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestUpdatePersistsAndReloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hhf.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	err = s.Update(func(d *Doc) error {
		d.Txns = append(d.Txns, buy("b1", "2027-01-04", "VTI", "10", "360"))
		d.Prices.Upsert("VTI", prices.Bar{Date: day.MustParse("2027-01-04"), Close: 361})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	again.View(func(d Doc) {
		if len(d.Txns) != 1 || d.Txns[0].Shares != dec.Int(10) || len(d.Prices["VTI"]) != 1 {
			t.Errorf("reloaded = %+v", d)
		}
	})
	// The version before the change is kept beside the file.
	bak, err := os.ReadFile(path + ".bak")
	if err != nil || strings.Contains(string(bak), `"b1"`) {
		t.Errorf("backup should hold the record before the purchase: %v", err)
	}
	// No temporary files are left behind.
	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("left %s behind", e.Name())
		}
	}
}

func TestUpdateRefusesWhatWouldNotReplay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hhf.json")
	s, _ := Open(path)
	if err := s.Update(func(d *Doc) error {
		d.Txns = append(d.Txns, buy("b1", "2027-01-04", "VTI", "10", "360"))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)

	err := s.Update(func(d *Doc) error {
		d.Txns = append(d.Txns, ledger.Txn{
			ID: "s1", Date: day.MustParse("2027-01-05"), Kind: ledger.Sell, Symbol: "VTI",
			Shares: dec.Int(11), Price: dec.Int(360),
		})
		return nil
	})
	var te *ledger.TxnError
	if !errors.As(err, &te) || te.ID != "s1" {
		t.Fatalf("err = %v, want the oversell named", err)
	}
	s.View(func(d Doc) {
		if len(d.Txns) != 1 {
			t.Errorf("a refused update changed the record: %+v", d.Txns)
		}
	})
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Error("a refused update changed the file")
	}

	// An error from fn itself also leaves everything alone.
	boom := errors.New("boom")
	if err := s.Update(func(d *Doc) error { d.Txns = nil; return boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	s.View(func(d Doc) {
		if len(d.Txns) != 1 {
			t.Error("a failed update leaked its changes")
		}
	})
}

func TestValidate(t *testing.T) {
	cases := map[string]func(*Doc){
		"newer layout":      func(d *Doc) { d.Version = Version + 1 },
		"bad lot method":    func(d *Doc) { d.Settings.LotMethod = "random" },
		"bad tax rate":      func(d *Doc) { d.Settings.Tax.Ordinary = 37 },
		"negative reserve":  func(d *Doc) { d.Settings.Reserve = -1 },
		"bad CPI month":     func(d *Doc) { d.CPI["November"] = 300 },
		"bad CPI level":     func(d *Doc) { d.CPI["2026-12"] = 0 },
		"transaction no id": func(d *Doc) { d.Txns = append(d.Txns, buy("", "2027-01-04", "VTI", "1", "1")) },
	}
	for name, breakIt := range cases {
		d := NewDoc()
		breakIt(&d)
		if d.Validate() == nil {
			t.Errorf("%s: validated", name)
		}
	}
	d := NewDoc()
	if err := d.Validate(); err != nil {
		t.Errorf("a new record should be valid: %v", err)
	}
}

func TestExportImport(t *testing.T) {
	s, _ := Open("")
	if err := s.Update(func(d *Doc) error {
		d.Txns = append(d.Txns, buy("b1", "2027-01-04", "VTI", "10", "360"))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	backup, err := s.Export()
	if err != nil {
		t.Fatal(err)
	}

	other, _ := Open(filepath.Join(t.TempDir(), "hhf.json"))
	if err := other.Import(backup); err != nil {
		t.Fatal(err)
	}
	other.View(func(d Doc) {
		if len(d.Txns) != 1 || d.Txns[0].ID != "b1" {
			t.Errorf("imported = %+v", d.Txns)
		}
	})

	for name, bad := range map[string]string{
		"not json":      "hello",
		"wrong shape":   `{"txns":"none"}`,
		"will not play": `{"version":1,"txns":[{"id":"s","date":"2027-01-04","kind":"sell","symbol":"VTI","shares":1,"price":1}]}`,
	} {
		if err := other.Import([]byte(bad)); err == nil {
			t.Errorf("%s: imported", name)
		}
	}
	other.View(func(d Doc) {
		if len(d.Txns) != 1 {
			t.Error("a refused import changed the record")
		}
	})

	// A minimal file from by hand gets its gaps filled.
	if err := other.Import([]byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	other.View(func(d Doc) {
		if d.Txns == nil || d.Prices == nil || d.CPI == nil || d.Settings.LotMethod != ledger.FIFO {
			t.Errorf("normalized = %+v", d)
		}
	})
}

func TestOpenRefusesACorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hhf.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("opened a corrupt file")
	}
	b, _ := os.ReadFile(path)
	if string(b) != "{broken" {
		t.Error("a file that could not be read was overwritten")
	}
}

func TestConcurrentUpdates(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "hhf.json"))
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = s.Update(func(d *Doc) error {
				d.Txns = append(d.Txns, buy(string(rune('a'+i)), "2027-01-04", "VTI", "1", "360"))
				return nil
			})
			s.View(func(d Doc) { _ = len(d.Txns) })
		}(i)
	}
	wg.Wait()
	s.View(func(d Doc) {
		if len(d.Txns) != 20 {
			t.Errorf("%d of 20 updates landed", len(d.Txns))
		}
	})
}

// A record written before orders moved to QQQM and GLDM lists only the
// reference funds in its tax settings. Reading it adds the funds traded
// in their place, once, so GLDM is taxed as the collectible it is.
func TestOlderRecordGainsTheTradingFunds(t *testing.T) {
	doc := NewDoc()
	doc.Settings.Tax.CollectibleSymbols = []string{"GLD", "IAU"}
	doc.Settings.Tax.QualifiedSymbols = []string{"VTI", "QQQ"}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // reading it twice changes nothing more
		got, err := Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		if c, q := strings.Join(got.Settings.Tax.CollectibleSymbols, " "), strings.Join(got.Settings.Tax.QualifiedSymbols, " "); c != "GLD GLDM IAU" || q != "VTI QQQ QQQM" {
			t.Fatalf("collectibles %q, qualified %q", c, q)
		}
		if b, err = json.Marshal(got); err != nil {
			t.Fatal(err)
		}
	}
	// A new record starts with both.
	fresh := NewDoc()
	if c := strings.Join(fresh.Settings.Tax.CollectibleSymbols, " "); c != "GLDM GLD" {
		t.Errorf("a new record's collectibles = %q", c)
	}
	// A list without the reference funds is left as it is.
	doc.Settings.Tax.CollectibleSymbols = []string{"IAU"}
	b, _ = json.Marshal(doc)
	if got, _ := Decode(b); strings.Join(got.Settings.Tax.CollectibleSymbols, " ") != "IAU" {
		t.Errorf("collectibles = %v", got.Settings.Tax.CollectibleSymbols)
	}
}
