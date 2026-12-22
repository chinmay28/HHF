package prices

import (
	"bytes"
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chinmay28/HHF/internal/day"
)

func dd(s string) day.Day { return day.MustParse(s) }

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestUpsertMergesAndSorts(t *testing.T) {
	b := New()
	if got := b.Upsert(" vti ", Bar{Date: dd("2026-12-22"), Close: 362}, Bar{Date: dd("2026-12-18"), Close: 360}); got != 2 {
		t.Fatalf("added %d", got)
	}
	// A dividend entered later keeps the close already there.
	if got := b.Upsert("VTI", Bar{Date: dd("2026-12-22"), Dividend: 1.1246}); got != 1 {
		t.Fatalf("changed %d", got)
	}
	// The same values again change nothing; an empty bar is ignored.
	if got := b.Upsert("VTI", Bar{Date: dd("2026-12-22"), Close: 362}, Bar{Date: dd("2026-12-23")}, Bar{Close: 5}); got != 0 {
		t.Fatalf("changed %d, want 0", got)
	}
	list := b["VTI"]
	if len(list) != 2 || list[0].Date != dd("2026-12-18") {
		t.Fatalf("list = %+v", list)
	}
	if list[1].Close != 362 || list[1].Dividend != 1.1246 {
		t.Fatalf("merged bar = %+v", list[1])
	}
	// A correction replaces the close.
	b.Upsert("VTI", Bar{Date: dd("2026-12-22"), Close: 363})
	if bar, _ := b.At("VTI", dd("2026-12-22")); bar.Close != 363 || bar.Dividend != 1.1246 {
		t.Fatalf("corrected bar = %+v", bar)
	}
}

func TestLatestAndDelete(t *testing.T) {
	b := New()
	b.Upsert("GLD", Bar{Date: dd("2026-11-30"), Close: 332.15}, Bar{Date: dd("2026-12-18"), Close: 330})
	b.Upsert("GLD", Bar{Date: dd("2026-12-21"), Dividend: 0.5}) // no close that day

	if _, ok := b.Latest("GLD", dd("2026-11-29")); ok {
		t.Error("nothing is known before the first bar")
	}
	if bar, ok := b.Latest("GLD", dd("2026-12-10")); !ok || bar.Close != 332.15 {
		t.Errorf("Latest mid-month = %+v %v", bar, ok)
	}
	if bar, ok := b.Latest("GLD", dd("2026-12-31")); !ok || bar.Date != dd("2026-12-18") {
		t.Errorf("Latest skips a bar with no close: %+v", bar)
	}
	if _, ok := b.Latest("TLT", dd("2026-12-31")); ok {
		t.Error("unknown symbol")
	}

	if !b.Delete("gld", dd("2026-12-18")) || b.Delete("GLD", dd("2026-12-18")) {
		t.Error("Delete should report whether a bar was there")
	}
	b.Delete("GLD", dd("2026-11-30"))
	b.Delete("GLD", dd("2026-12-21"))
	if len(b.Symbols()) != 0 {
		t.Errorf("symbols = %v", b.Symbols())
	}
}

func TestFillNeverOverrides(t *testing.T) {
	b := New()
	b.Upsert("VTI", Bar{Date: dd("2027-01-04"), Close: 361})
	b.Fill("VTI", dd("2027-01-04"), 359.5) // a trade price that day
	b.Fill("VTI", dd("2027-01-05"), 362.25)
	b.Fill("VTI", dd("2027-01-06"), 0)
	if bar, _ := b.At("VTI", dd("2027-01-04")); bar.Close != 361 {
		t.Errorf("a market close was overridden: %+v", bar)
	}
	if bar, ok := b.At("VTI", dd("2027-01-05")); !ok || bar.Close != 362.25 {
		t.Errorf("fill = %+v", bar)
	}
	if _, ok := b.At("VTI", dd("2027-01-06")); ok {
		t.Error("a zero price was recorded")
	}
	c := b.Clone()
	c.Upsert("VTI", Bar{Date: dd("2027-01-04"), Close: 1})
	if bar, _ := b.At("VTI", dd("2027-01-04")); bar.Close != 361 {
		t.Error("Clone shares storage with the original")
	}
}

func TestTotalReturn(t *testing.T) {
	b := New()
	b.Upsert("VTI",
		Bar{Date: dd("2026-12-18"), Close: 100},
		Bar{Date: dd("2026-12-21"), Close: 102},
		Bar{Date: dd("2026-12-22"), Close: 100.98, Dividend: 1.02}, // ex-date: price drops by the payout
		Bar{Date: dd("2026-12-23"), Close: 111.078},
	)
	tr := b.TotalReturn("VTI")
	want := []float64{1, 1.02, 1.02, 1.122}
	if len(tr) != 4 {
		t.Fatalf("levels = %+v", tr)
	}
	for i, w := range want {
		if !near(tr[i].Value, w) {
			t.Errorf("level %d = %v, want %v", i, tr[i].Value, w)
		}
	}
	if l, ok := LevelAt(tr, dd("2026-12-20")); !ok || l.Date != dd("2026-12-18") {
		t.Errorf("LevelAt weekend = %+v %v", l, ok)
	}
	if _, ok := LevelAt(tr, dd("2026-12-17")); ok {
		t.Error("LevelAt before the first bar")
	}
	if got := b.TotalReturn("QQQ"); got != nil {
		t.Errorf("unknown symbol = %+v", got)
	}
}

func TestParseCSV(t *testing.T) {
	in := "\ufeffDate,Symbol,Open,Close,Dividend,Volume\n" +
		"2026-12-21,qqq,610.5,612.25,1.1812,1000\n" +
		"12/22/2026,VTI,,\"1,362.50\",1.1246,\n" +
		"\n" +
		"2026-12-22,QQQ,611,613,,\n"
	got, err := ParseCSV(strings.NewReader(in), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got["QQQ"]) != 2 || len(got["VTI"]) != 1 {
		t.Fatalf("parsed %+v", got)
	}
	if b := got["QQQ"][0]; b.Open != 610.5 || b.Close != 612.25 || b.Dividend != 1.1812 || b.Date != dd("2026-12-21") {
		t.Errorf("QQQ = %+v", b)
	}
	if b := got["VTI"][0]; b.Close != 1362.5 || b.Date != dd("2026-12-22") {
		t.Errorf("VTI = %+v", b)
	}

	// One fund's download: no symbol column, and an adjusted close to ignore.
	one := "Date,Open,High,Low,Close,Adj Close,Volume\n2026-12-18,360,361,359,360.5,358.1,12345\n"
	got, err = ParseCSV(strings.NewReader(one), "vti")
	if err != nil {
		t.Fatal(err)
	}
	if b := got["VTI"][0]; b.Close != 360.5 || b.Open != 360 {
		t.Errorf("single-fund file = %+v", b)
	}

	bad := map[string]string{
		"empty":            "",
		"no date column":   "symbol,close\nVTI,1\n",
		"no price column":  "date,symbol\n2026-12-18,VTI\n",
		"no symbol":        "date,close\n2026-12-18,360\n",
		"bad date":         "date,symbol,close\nyesterday,VTI,360\n",
		"bad price":        "date,symbol,close\n2026-12-18,VTI,abc\n",
		"negative price":   "date,symbol,close\n2026-12-18,VTI,-1\n",
		"row with no fund": "date,symbol,close\n2026-12-18,,360\n",
	}
	for name, in := range bad {
		if _, err := ParseCSV(strings.NewReader(in), ""); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCSVRoundTrip(t *testing.T) {
	b := New()
	b.Upsert("VTI", Bar{Date: dd("2026-12-22"), Open: 361.5, Close: 362, Dividend: 1.1246})
	b.Upsert("GLD", Bar{Date: dd("2026-12-18"), Close: 330.25})
	var buf bytes.Buffer
	if err := b.WriteCSV(&buf); err != nil {
		t.Fatal(err)
	}
	want := "date,symbol,open,close,dividend\n2026-12-18,GLD,,330.25,\n2026-12-22,VTI,361.5,362,1.1246\n"
	if buf.String() != want {
		t.Fatalf("csv =\n%s", buf.String())
	}
	got, err := ParseCSV(&buf, "")
	if err != nil {
		t.Fatal(err)
	}
	back := New()
	for sym, bars := range got {
		back.Upsert(sym, bars...)
	}
	if len(back["VTI"]) != 1 || back["VTI"][0] != b["VTI"][0] || back["GLD"][0] != b["GLD"][0] {
		t.Errorf("round trip = %+v", back)
	}
}

// A response in the shape Yahoo's chart endpoint gives: timestamps at the
// 9:30 open in UTC, a null on a day with no data, and a dividend keyed by
// its ex-date.
const yahooSample = `{"chart":{"result":[{"meta":{"symbol":"VTI","gmtoffset":-18000},
"timestamp":[1797604200,1797863400,1797949800,1798036200],
"events":{"dividends":{"1797949800":{"amount":1.1246,"date":1797949800}}},
"indicators":{"quote":[{"open":[359.5,360.25,null,361.0],"close":[360.0,361.5,null,362.75]}]}}],"error":null}}`

func TestYahooFetch(t *testing.T) {
	var gotPath, gotQuery, gotAgent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery, gotAgent = r.URL.Path, r.URL.RawQuery, r.UserAgent()
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(yahooSample))
	}))
	defer srv.Close()

	bars, err := Yahoo{BaseURL: srv.URL}.Fetch(context.Background(), "vti", dd("2026-12-18"), dd("2026-12-23"))
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v8/finance/chart/VTI" || !strings.Contains(gotQuery, "interval=1d") || !strings.Contains(gotQuery, "events=div") {
		t.Errorf("request = %s?%s", gotPath, gotQuery)
	}
	if strings.HasPrefix(gotAgent, "Go-http-client") {
		t.Errorf("user agent = %q", gotAgent)
	}
	// Dec 18, Dec 21, Dec 22 (dividend only: no close that day), Dec 23.
	if len(bars) != 4 {
		t.Fatalf("bars = %+v", bars)
	}
	if bars[0].Date != dd("2026-12-18") || bars[0].Close != 360 || bars[0].Open != 359.5 {
		t.Errorf("first = %+v", bars[0])
	}
	if bars[2].Date != dd("2026-12-22") || bars[2].Close != 0 || bars[2].Dividend != 1.1246 {
		t.Errorf("ex-date = %+v", bars[2])
	}
	if bars[3].Date != dd("2026-12-23") || bars[3].Close != 362.75 {
		t.Errorf("last = %+v", bars[3])
	}

	// Only the range asked for comes back.
	bars, err = Yahoo{BaseURL: srv.URL}.Fetch(context.Background(), "VTI", dd("2026-12-21"), dd("2026-12-21"))
	if err != nil || len(bars) != 1 || bars[0].Close != 361.5 {
		t.Errorf("one day = %+v, %v", bars, err)
	}
}

func TestYahooFetchErrors(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"service error": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"chart":{"result":null,"error":{"code":"Not Found","description":"No data found, symbol may be delisted"}}}`))
		},
		"rate limited": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte("Too Many Requests"))
		},
		"empty result": func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(`{"chart":{"result":[],"error":null}}`))
		},
		"not json": func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte("<html>"))
		},
	}
	for name, h := range cases {
		srv := httptest.NewServer(h)
		_, err := Yahoo{BaseURL: srv.URL}.Fetch(context.Background(), "VTI", dd("2026-12-18"), dd("2026-12-23"))
		srv.Close()
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := (Yahoo{}).Fetch(context.Background(), "VTI", dd("2026-12-23"), dd("2026-12-18")); err == nil {
		t.Error("a backwards range should fail before any request")
	}
	if _, err := (Yahoo{}).Fetch(context.Background(), " ", dd("2026-12-18"), dd("2026-12-23")); err == nil {
		t.Error("an empty symbol should fail")
	}
}
