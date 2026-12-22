package cpi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// answer is the shape the bureau's API returns, newest month first, with
// an annual average and an unpublished month among the rows.
const answer = `{"status":"REQUEST_SUCCEEDED","responseTime":120,"message":[],"Results":{"series":[
{"seriesID":"CUUR0000SA0","data":[
 {"year":"2026","period":"M11","periodName":"November","latest":"true","value":"336.040","footnotes":[{}]},
 {"year":"2026","period":"M10","periodName":"October","value":"-","footnotes":[{"code":"X","text":"Data unavailable"}]},
 {"year":"2026","period":"M09","periodName":"September","value":"336.940","footnotes":[{}]},
 {"year":"2025","period":"M13","periodName":"Annual","value":"321.943","footnotes":[{}]},
 {"year":"2025","period":"M11","periodName":"November","value":"324.122","footnotes":[{}]},
 {"year":"2025","period":"S01","periodName":"1st Half","value":"320.1","footnotes":[{}]}
]}]}}`

func TestBLS(t *testing.T) {
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.Method + " " + r.URL.RequestURI()
		io.WriteString(w, answer)
	}))
	defer srv.Close()
	got, err := BLS{BaseURL: srv.URL}.Fetch(context.Background(), 2025, 2026)
	if err != nil {
		t.Fatal(err)
	}
	if asked != "GET /publicAPI/v2/timeseries/data/CUUR0000SA0?startyear=2025&endyear=2026" {
		t.Errorf("asked %q", asked)
	}
	want := Levels{"2026-11": 336.04, "2026-09": 336.94, "2025-11": 324.122}
	if len(got) != len(want) {
		t.Fatalf("levels = %v", got)
	}
	for m, v := range want {
		if got[m] != v {
			t.Errorf("%s = %v, want %v", m, got[m], v)
		}
	}
}

func TestBLSErrors(t *testing.T) {
	for name, c := range map[string]struct {
		code int
		body string
		want string
	}{
		"refused":        {200, `{"status":"REQUEST_NOT_PROCESSED","message":["daily threshold for total number of requests reached"],"Results":{}}`, "daily threshold"},
		"server error":   {503, `busy`, "503"},
		"not json":       {200, `<html>`, "not understood"},
		"nothing in it":  {200, `{"status":"REQUEST_SUCCEEDED","Results":{"series":[{"seriesID":"CUUR0000SA0","data":[]}]}}`, "no monthly levels"},
		"another series": {200, `{"status":"REQUEST_SUCCEEDED","Results":{"series":[{"seriesID":"CUSR0000SA0","data":[{"year":"2026","period":"M11","value":"330.1"}]}]}}`, "no monthly levels"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.code)
			io.WriteString(w, c.body)
		}))
		_, err := BLS{BaseURL: srv.URL}.Fetch(context.Background(), 2025, 2026)
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	for _, span := range [][2]int{{2026, 2025}, {1800, 1801}, {2000, 2026}} {
		if _, err := (BLS{BaseURL: "http://127.0.0.1:1"}).Fetch(context.Background(), span[0], span[1]); err == nil || !strings.Contains(err.Error(), "span") {
			t.Errorf("span %v: %v", span, err)
		}
	}
}

type counting struct {
	n   int
	err error
}

func (c *counting) Name() string { return "counting" }
func (c *counting) Fetch(context.Context, int, int) (Levels, error) {
	c.n++
	return Levels{"2026-11": 336.04}, c.err
}

func TestThrottled(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	src := &counting{}
	th := &Throttled{Source: src, Every: 6 * time.Hour, Now: func() time.Time { return now }}
	if _, err := th.Fetch(context.Background(), 2025, 2026); err != nil || src.n != 1 {
		t.Fatalf("first: %v, %d", err, src.n)
	}
	now = now.Add(5*time.Hour + 59*time.Minute)
	if _, err := th.Fetch(context.Background(), 2025, 2026); !errors.Is(err, ErrTooSoon) || src.n != 1 {
		t.Fatalf("inside the interval: %v, %d", err, src.n)
	}
	now = now.Add(time.Minute)
	if _, err := th.Fetch(context.Background(), 2025, 2026); err != nil || src.n != 2 {
		t.Fatalf("after it: %v, %d", err, src.n)
	}
	// A failure counts too: a refusing publisher is not asked harder.
	src.err = errors.New("refused")
	now = now.Add(7 * time.Hour)
	if _, err := th.Fetch(context.Background(), 2025, 2026); err == nil || src.n != 3 {
		t.Fatalf("failing: %v, %d", err, src.n)
	}
	if _, err := th.Fetch(context.Background(), 2025, 2026); !errors.Is(err, ErrTooSoon) || src.n != 3 {
		t.Fatalf("after a failure: %v, %d", err, src.n)
	}
	// Unless the investor asks by hand.
	th.Reset()
	if _, err := th.Fetch(context.Background(), 2025, 2026); err == nil || src.n != 4 {
		t.Fatalf("after reset: %v, %d", err, src.n)
	}
	if th.Name() != "counting" {
		t.Errorf("name = %q", th.Name())
	}
}
