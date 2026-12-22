package prices

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chinmay28/HHF/internal/day"
)

// fakeTickers answers the two calls the way the Tickers server does: the
// bars as its handler encodes them, and the SQL tool's result as text
// inside a JSON-RPC tools/call answer.
type fakeTickers struct {
	t        *testing.T
	bars     string // the body for GET …/bars
	barsCode int
	rows     string // the "rows" of the SQL result
	sqlError string // an isError answer instead
	noMCP    bool
	sql      []string // statements received
	paths    []string
}

func (f *fakeTickers) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.paths = append(f.paths, r.Method+" "+r.URL.RequestURI())
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/archive/symbols/"):
		if f.barsCode != 0 {
			w.WriteHeader(f.barsCode)
		}
		io.WriteString(w, f.bars)
	case r.Method == "POST" && r.URL.Path == "/mcp" && !f.noMCP:
		if r.Header.Get("Origin") != "" {
			f.t.Error("the MCP endpoint refuses requests that carry an Origin")
		}
		var call struct {
			JSONRPC string `json:"jsonrpc"`
			ID      int    `json:"id"`
			Method  string `json:"method"`
			Params  struct {
				Name      string `json:"name"`
				Arguments struct {
					SQL     string `json:"sql"`
					MaxRows int    `json:"maxRows"`
				} `json:"arguments"`
			} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&call); err != nil || call.JSONRPC != "2.0" || call.Method != "tools/call" || call.Params.Name != "query_sql" {
			f.t.Errorf("unexpected call: %+v, err %v", call, err)
		}
		f.sql = append(f.sql, call.Params.Arguments.SQL)
		text, isError := `{"columns":["date","amount"],"rows":`+f.rows+`,"count":0}`, false
		if f.sqlError != "" {
			text, isError = f.sqlError, true
		}
		json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0", "id": call.ID,
			"result": map[string]any{"content": []map[string]string{{"type": "text", "text": text}}, "isError": isError},
		})
	default:
		http.NotFound(w, r)
	}
}

func TestTickersFetch(t *testing.T) {
	d21, d22, d23 := dd("2026-12-21"), dd("2026-12-22"), dd("2026-12-23")
	ts := func(d day.Day) int64 { return int64(d) * 86400 }
	bars, _ := json.Marshal(map[string]any{"interval": "1d", "indicators": []any{}, "bars": []map[string]any{
		{"t": ts(d21), "o": 360.5, "h": 363, "l": 359, "c": 361.91, "v": 1000},
		{"t": ts(d22), "o": 361, "h": 364, "l": 360, "c": 362.4, "v": 900, "vw": 362.1},
		{"t": ts(d23), "o": 0, "c": 0},             // no close: skipped
		{"t": ts(d23), "o": 1, "c": 2, "s": "pre"}, // not the regular session
	}})
	f := &fakeTickers{t: t, bars: string(bars), rows: `[["2026-12-22",1.1246],["2026-12-24",0.5]]`}
	srv := httptest.NewServer(f)
	defer srv.Close()
	src := Tickers{BaseURL: srv.URL}

	got, err := src.Fetch(context.Background(), " vti ", d21, dd("2026-12-24"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Bar{
		{Date: d21, Open: 360.5, Close: 361.91},
		{Date: d22, Open: 361, Close: 362.4, Dividend: 1.1246},
		{Date: dd("2026-12-24"), Dividend: 0.5}, // an ex-date with no bar yet
	}
	if len(got) != len(want) {
		t.Fatalf("bars = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("bar %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if len(f.paths) != 2 || f.paths[0] != "GET /api/archive/symbols/VTI/bars?from=2026-12-21&interval=1d&to=2026-12-24" || f.paths[1] != "POST /mcp" {
		t.Errorf("requests = %q", f.paths)
	}
	if len(f.sql) != 1 || f.sql[0] != "SELECT date, amount FROM dividends WHERE symbol = 'VTI' AND date >= '2026-12-21' AND date <= '2026-12-24' ORDER BY date" {
		t.Errorf("sql = %q", f.sql)
	}
	if name := src.Name(); !strings.HasPrefix(name, "Tickers at 127.0.0.1:") {
		t.Errorf("name = %q", name)
	}
}

func TestTickersFetchErrors(t *testing.T) {
	d1, d2 := dd("2026-12-21"), dd("2026-12-22")
	oneBar := `{"bars":[{"t":` + json.Number(itoa(int64(d1)*86400)).String() + `,"o":1,"c":2}]}`
	for name, c := range map[string]struct {
		f    fakeTickers
		want string
	}{
		"the archive is not open": {fakeTickers{bars: `{"error":"the archive isn't open — choose a folder, or plug its drive back in"}`, barsCode: 409}, "the archive isn't open"},
		"no archive":              {fakeTickers{bars: `not json`, barsCode: 501}, "501"},
		"bars not understood":     {fakeTickers{bars: `<html>`}, "not understood"},
		// Bars alone are refused: a missing distribution is a wrong return.
		"no SQL tool":               {fakeTickers{bars: oneBar, noMCP: true}, "distributions"},
		"the SQL tool fails":        {fakeTickers{bars: oneBar, sqlError: "no such table: dividends"}, "no such table"},
		"a row of the wrong shape":  {fakeTickers{bars: oneBar, rows: `[["2026-12-22","1.1"]]`}, "not understood"},
		"a negative amount":         {fakeTickers{bars: oneBar, rows: `[["2026-12-22",-1]]`}, "not understood"},
		"a symbol it does not have": {fakeTickers{bars: `{"bars":[]}`, rows: `[]`}, "has nothing for VTI"},
	} {
		f := c.f
		f.t = t
		srv := httptest.NewServer(&f)
		_, err := Tickers{BaseURL: srv.URL}.Fetch(context.Background(), "VTI", d1, d2)
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want one mentioning %q", name, err, c.want)
		}
	}

	// Nothing is sent for a symbol that could not be quoted safely, a
	// backwards range, or no address.
	f := &fakeTickers{t: t}
	srv := httptest.NewServer(f)
	defer srv.Close()
	for _, sym := range []string{"", "VTI' OR '1'='1", "A/B", "VT I", strings.Repeat("A", 21)} {
		if _, err := (Tickers{BaseURL: srv.URL}).Fetch(context.Background(), sym, d1, d2); err == nil {
			t.Errorf("symbol %q was accepted", sym)
		}
	}
	if _, err := (Tickers{BaseURL: srv.URL}).Fetch(context.Background(), "VTI", d2, d1); err == nil {
		t.Error("a backwards range was accepted")
	}
	if _, err := (Tickers{}).Fetch(context.Background(), "VTI", d1, d2); err == nil {
		t.Error("no address was accepted")
	}
	if len(f.paths) != 0 {
		t.Errorf("requests were sent: %q", f.paths)
	}

	// A server that is not there.
	srv.Close()
	if _, err := (Tickers{BaseURL: srv.URL}).Fetch(context.Background(), "VTI", d1, d2); err == nil {
		t.Error("a closed server answered")
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestParseTickersURL(t *testing.T) {
	for in, want := range map[string]string{
		"http://127.0.0.1:8797":          "http://127.0.0.1:8797",
		" 127.0.0.1:8797 ":               "http://127.0.0.1:8797",
		"http://raspberrypi.local:8797/": "http://raspberrypi.local:8797",
		"https://tickers.example/base/":  "https://tickers.example/base",
	} {
		if got, err := ParseTickersURL(in); err != nil || got != want {
			t.Errorf("ParseTickersURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "ftp://host", "http://", "http://user:pw@host:8797", "http://host?x=1", "http://host#frag"} {
		if got, err := ParseTickersURL(in); err == nil {
			t.Errorf("ParseTickersURL(%q) = %q, want an error", in, got)
		}
	}
}

// stub is a Named source with a fixed answer.
type stub struct {
	name  string
	bars  []Bar
	err   error
	calls *int
}

func (s stub) Name() string { return s.name }
func (s stub) Fetch(context.Context, string, day.Day, day.Day) ([]Bar, error) {
	*s.calls++
	return s.bars, s.err
}

func TestChain(t *testing.T) {
	d := dd("2026-12-22")
	var a, b int
	first := stub{name: "first", bars: []Bar{{Date: d, Close: 1}}, calls: &a}
	second := stub{name: "second", bars: []Bar{{Date: d, Close: 2}}, calls: &b}

	// The first source that answers is the one used; the next is not asked.
	bars, from, err := Chain{first, second}.FetchFrom(context.Background(), "VTI", d, d)
	if err != nil || from != "first" || len(bars) != 1 || bars[0].Close != 1 || a != 1 || b != 0 {
		t.Fatalf("bars %+v from %q, err %v, calls %d/%d", bars, from, err, a, b)
	}
	// One that fails is passed over.
	first.err = errors.New("connection refused")
	bars, from, err = Chain{first, second}.FetchFrom(context.Background(), "VTI", d, d)
	if err != nil || from != "second" || bars[0].Close != 2 {
		t.Fatalf("bars %+v from %q, err %v", bars, from, err)
	}
	if got, err := (Chain{first, second}).Fetch(context.Background(), "VTI", d, d); err != nil || got[0].Close != 2 {
		t.Errorf("Fetch = %+v, %v", got, err)
	}
	// If all fail, the error carries what each said.
	second.err = errors.New("rate limited")
	_, _, err = Chain{first, second}.FetchFrom(context.Background(), "VTI", d, d)
	if err == nil || !strings.Contains(err.Error(), "connection refused") || !strings.Contains(err.Error(), "rate limited") {
		t.Errorf("err = %v", err)
	}
	if _, _, err := (Chain{}).FetchFrom(context.Background(), "VTI", d, d); err == nil {
		t.Error("an empty chain answered")
	}
	// A cancelled request does not go on to the next source.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b = 0
	if _, _, err := (Chain{first, second}).FetchFrom(ctx, "VTI", d, d); err == nil || b != 0 {
		t.Errorf("after cancel: err %v, second asked %d times", err, b)
	}
	if names := (Chain{first, Yahoo{}}).Names(); len(names) != 2 || names[0] != "first" || names[1] != "Yahoo Finance" {
		t.Errorf("names = %q", names)
	}
}
