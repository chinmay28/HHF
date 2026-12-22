package prices

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/chinmay28/HHF/internal/day"
)

// ParseCSV reads prices from a spreadsheet export. The first row names the
// columns, in any order and any case:
//
//	date                         required; YYYY-MM-DD or M/D/YYYY
//	symbol (or ticker)           which fund the row is for
//	close (or price)             the session's close
//	open                         optional
//	dividend (or distribution)   optional cash per share on an ex-date
//
// A file with no symbol column is all one fund, named by defaultSymbol, which
// is how a single fund's history downloads from most sites. Other columns
// (high, low, volume, an adjusted close) are ignored: the adjusted close is
// deliberately not read, since it folds dividends into the price.
//
// It returns the bars by symbol, or an error naming the first bad row.
func ParseCSV(r io.Reader, defaultSymbol string) (map[string][]Bar, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	header, err := cr.Read()
	if err != nil {
		return nil, errors.New("the file is empty")
	}
	col := map[string]int{}
	for i, h := range header {
		name := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))
		switch name {
		case "ticker":
			name = "symbol"
		case "price":
			name = "close"
		case "dividends", "distribution", "distributions":
			name = "dividend"
		}
		if _, dup := col[name]; !dup {
			col[name] = i
		}
	}
	if _, ok := col["date"]; !ok {
		return nil, errors.New("the first row must name the columns, and one must be \"date\"")
	}
	_, hasClose := col["close"]
	_, hasDiv := col["dividend"]
	if !hasClose && !hasDiv {
		return nil, errors.New("the file needs a \"close\" column, a \"dividend\" column, or both")
	}
	defaultSymbol = Symbol(defaultSymbol)
	if _, ok := col["symbol"]; !ok && defaultSymbol == "" {
		return nil, errors.New("the file has no \"symbol\" column, so say which fund it is for")
	}

	field := func(rec []string, name string) string {
		i, ok := col[name]
		if !ok || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}
	number := func(rec []string, name string) (float64, error) {
		s := strings.ReplaceAll(strings.TrimPrefix(field(rec, name), "$"), ",", "")
		if s == "" || strings.EqualFold(s, "null") || s == "-" {
			return 0, nil
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || v < 0 || v != v {
			return 0, fmt.Errorf("%s %q is not a price", name, s)
		}
		return v, nil
	}

	out := map[string][]Bar{}
	for line := 2; ; line++ {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("row %d: %v", line, err)
		}
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		d, err := day.ParseAny(field(rec, "date"))
		if err != nil {
			return nil, fmt.Errorf("row %d: date %q is not YYYY-MM-DD or M/D/YYYY", line, field(rec, "date"))
		}
		bar := Bar{Date: d}
		for name, dst := range map[string]*float64{"open": &bar.Open, "close": &bar.Close, "dividend": &bar.Dividend} {
			v, err := number(rec, name)
			if err != nil {
				return nil, fmt.Errorf("row %d: %v", line, err)
			}
			*dst = v
		}
		sym := Symbol(field(rec, "symbol"))
		if sym == "" {
			sym = defaultSymbol
		}
		if sym == "" {
			return nil, fmt.Errorf("row %d: no symbol", line)
		}
		out[sym] = append(out[sym], bar)
	}
	return out, nil
}

// WriteCSV writes the whole book in the form ParseCSV reads, by date and then
// symbol.
func (b Book) WriteCSV(w io.Writer) error {
	type row struct {
		sym string
		bar Bar
	}
	var rows []row
	for sym, list := range b {
		for _, bar := range list {
			rows = append(rows, row{sym, bar})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].bar.Date != rows[j].bar.Date {
			return rows[i].bar.Date < rows[j].bar.Date
		}
		return rows[i].sym < rows[j].sym
	})
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"date", "symbol", "open", "close", "dividend"}); err != nil {
		return err
	}
	num := func(v float64) string {
		if v == 0 {
			return ""
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	for _, r := range rows {
		if err := cw.Write([]string{r.bar.Date.String(), r.sym, num(r.bar.Open), num(r.bar.Close), num(r.bar.Dividend)}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
