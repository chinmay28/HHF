package paper

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/market"
	"github.com/chinmay28/HHF/internal/prices"
)

// Row is one line of the observation log the manual defines (section 3) and
// the tracker imports and exports: an Obs plus the two CPI levels a
// month-end row carries.
type Row struct {
	Obs
	// CPILatest and CPIYearAgo are index levels twelve months apart, zero
	// where the cells are empty.
	CPILatest  float64
	CPIYearAgo float64
}

// Header is the log's column order, which the tracker insists on.
var Header = []string{
	"date",
	"VTI_close", "QQQ_close", "GLD_close", "TLT_close", "BOXX_close",
	"VTI_dividend", "QQQ_dividend", "GLD_dividend", "TLT_dividend", "BOXX_dividend",
	"VTI_open", "QQQ_open", "GLD_open",
	"CPI_latest", "CPI_year_ago",
}

// ParseCSV reads an observation log. The header must be exactly the
// manual's. Closes and dividends are required on every row; opening prices
// and CPI levels may be empty.
func ParseCSV(r io.Reader) ([]Row, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	records, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, errors.New("the file is empty")
	}
	head := records[0]
	if len(head) > 0 {
		head[0] = strings.TrimPrefix(head[0], "\ufeff")
	}
	if len(head) != len(Header) {
		return nil, errors.New("the columns must match the tracker's export: " + strings.Join(Header, ","))
	}
	for i := range Header {
		if strings.TrimSpace(head[i]) != Header[i] {
			return nil, errors.New("the columns must match the tracker's export: " + strings.Join(Header, ","))
		}
	}
	var rows []Row
	seen := map[day.Day]bool{}
	for n, rec := range records[1:] {
		line := n + 2
		if len(rec) == 1 && strings.TrimSpace(rec[0]) == "" {
			continue
		}
		if len(rec) != len(Header) {
			return nil, fmt.Errorf("line %d has %d columns, not %d", line, len(rec), len(Header))
		}
		d, err := day.Parse(strings.TrimSpace(rec[0]))
		if err != nil {
			return nil, fmt.Errorf("line %d: the date must be YYYY-MM-DD", line)
		}
		if seen[d] {
			return nil, fmt.Errorf("line %d: %s appears twice", line, d)
		}
		seen[d] = true
		num := func(col int, required bool) (float64, error) {
			cell := strings.TrimSpace(rec[col])
			if cell == "" {
				if required {
					return 0, fmt.Errorf("line %d: %s is empty", line, Header[col])
				}
				return 0, nil
			}
			v, err := strconv.ParseFloat(cell, 64)
			if err != nil || v < 0 || v != v || v > 1e9 {
				return 0, fmt.Errorf("line %d: %s is not a plain number", line, Header[col])
			}
			return v, nil
		}
		row := Row{Obs: Obs{Date: d}}
		for i := 0; i < 5; i++ {
			if row.Close[i], err = num(1+i, true); err != nil {
				return nil, err
			}
			if row.Div[i], err = num(6+i, true); err != nil {
				return nil, err
			}
		}
		for i := 0; i < 3; i++ {
			if row.Open[i], err = num(11+i, false); err != nil {
				return nil, err
			}
		}
		if row.CPILatest, err = num(14, false); err != nil {
			return nil, err
		}
		if row.CPIYearAgo, err = num(15, false); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// WriteCSV writes rows as an observation log the tracker will import.
func WriteCSV(w io.Writer, rows []Row) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(Header); err != nil {
		return err
	}
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	opt := func(v float64) string {
		if v > 0 {
			return f(v)
		}
		return ""
	}
	for _, r := range rows {
		rec := []string{r.Date.String()}
		for i := 0; i < 5; i++ {
			rec = append(rec, f(r.Close[i]))
		}
		for i := 0; i < 5; i++ {
			rec = append(rec, f(r.Div[i])) // zeroes stay explicit
		}
		for i := 0; i < 3; i++ {
			rec = append(rec, opt(r.Open[i]))
		}
		rec = append(rec, opt(r.CPILatest), opt(r.CPIYearAgo))
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// CPIMonths names the two months a month-end row's CPI levels belong to:
// the month before the row's and the same month a year earlier. ok is false
// for a row that is not a month's final session.
func CPIMonths(d day.Day) (latest, yearAgo string, ok bool) {
	if market.MonthClose(d) != d {
		return "", "", false
	}
	return monthBefore(d, 1), monthBefore(d, 13), true
}

// Observations assembles the sessions after one date, up to and including
// another, from a price book: one Obs for each session with a close on file
// for any of the five funds, with Missing naming the funds that have none.
func Observations(px prices.Book, after, through day.Day) []Obs {
	var out []Obs
	for d := market.Next(after); d <= through; d = market.Next(d) {
		o := Obs{Date: d}
		any := false
		for i, name := range Funds {
			bar, ok := px.At(name, d)
			if ok && (bar.Close > 0 || bar.Dividend > 0) {
				any = true
			}
			if !ok || !(bar.Close > 0) {
				o.Missing = append(o.Missing, name)
				continue
			}
			o.Close[i], o.Div[i] = bar.Close, bar.Dividend
			if i < 3 {
				o.Open[i] = bar.Open
			}
		}
		for j, name := range SleeveFunds {
			if bar, ok := px.At(name, d); ok && bar.Close > 0 {
				o.SleeveClose[j], o.SleeveDiv[j] = bar.Close, bar.Dividend
			}
		}
		if any {
			out = append(out, o)
		}
	}
	return out
}

// Rows turns complete observations into log rows, filling a month-end's
// CPI cells from levels on file.
func Rows(obs []Obs, cpi map[string]float64) []Row {
	var out []Row
	for _, o := range obs {
		if len(o.Missing) > 0 {
			continue
		}
		r := Row{Obs: o}
		if latest, yearAgo, ok := CPIMonths(o.Date); ok && cpi[latest] > 0 && cpi[yearAgo] > 0 {
			r.CPILatest, r.CPIYearAgo = cpi[latest], cpi[yearAgo]
		}
		out = append(out, r)
	}
	return out
}

// Split separates log rows into observations and the CPI levels their
// month-end rows carry, keyed by month.
func Split(rows []Row) ([]Obs, map[string]float64) {
	obs := make([]Obs, 0, len(rows))
	cpi := map[string]float64{}
	for _, r := range rows {
		obs = append(obs, r.Obs)
		if latest, yearAgo, ok := CPIMonths(r.Date); ok {
			if r.CPILatest > 0 {
				cpi[latest] = r.CPILatest
			}
			if r.CPIYearAgo > 0 {
				cpi[yearAgo] = r.CPIYearAgo
			}
		}
	}
	return obs, cpi
}
