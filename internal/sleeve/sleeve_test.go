package sleeve

import (
	"math"
	"strings"
	"testing"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/market"
	"github.com/chinmay28/HHF/internal/prices"
	"github.com/chinmay28/HHF/internal/strategy"
)

func dd(s string) day.Day { return day.MustParse(s) }

// book files a close for every candidate on every session of a range, each
// growing at its own daily rate.
func book(first, last string, rate map[string]float64) prices.Book {
	px := prices.New()
	level := map[string]float64{}
	for d := market.OnOrAfter(dd(first)); d <= dd(last); d = market.Next(d) {
		for _, c := range strategy.Candidates {
			if level[c.Signal] == 0 {
				level[c.Signal] = 100
			}
			level[c.Signal] *= 1 + rate[c.Signal]
			px.Upsert(c.Signal, prices.Bar{Date: d, Close: level[c.Signal]})
		}
	}
	return px
}

// The launch is the guide's own ranking (page 4), and stands whatever
// prices are on file.
func TestLaunch(t *testing.T) {
	l := Launch()
	if l.Winner != "QUAL" || !l.Launch || !l.AtClose || !l.Changed || l.Close != dd("2026-12-23") || l.Effective != dd("2026-12-24") {
		t.Errorf("launch = %+v", l)
	}
	want := []string{"QUAL", "VTI", "QQQM", "XLK", "SOXX"}
	for i, r := range l.Ranking {
		if r.Trade != want[i] || r.Rank != i+1 {
			t.Errorf("rank %d = %+v", i+1, r)
		}
	}
	if math.Abs(l.Ranking[0].Return-0.021045) > 1e-12 || math.Abs(l.Ranking[4].Return+0.311688) > 1e-12 {
		t.Errorf("returns = %+v", l.Ranking)
	}
	if tl := Build(prices.New(), dd("2026-12-22")); len(tl.Decisions) != 0 || tl.Winner() != "" || tl.Latest() != nil || len(tl.Changes()) != 0 {
		t.Errorf("before the launch = %+v", tl)
	}
	tl := Build(prices.New(), dd("2026-12-30"))
	if len(tl.Decisions) != 1 || tl.Winner() != "QUAL" {
		t.Errorf("after the launch = %+v", tl)
	}
	if c := tl.Changes(); len(c) != 1 || c[0] != (Change{Date: dd("2026-12-24"), Winner: "QUAL", AtClose: true}) {
		t.Errorf("changes = %+v", c)
	}
}

// A ranking reads exactly 127 sessions, the cutoff's own included.
func TestWindow(t *testing.T) {
	w := Window(dd("2026-12-23"))
	// The guide's launch window: June 25 to December 23, 2026 (page 4).
	if len(w) != 127 || w[0] != dd("2026-06-25") || w[126] != dd("2026-12-23") {
		t.Errorf("window = %s … %s, %d sessions", w[0], w[len(w)-1], len(w))
	}
	for i := 1; i < len(w); i++ {
		if market.Next(w[i-1]) != w[i] {
			t.Errorf("%s does not follow %s", w[i], w[i-1])
		}
	}
}

func TestQuarterEnds(t *testing.T) {
	rate := map[string]float64{"SOXX": 0.002, "XLK": 0.001, "QQQ": 0.0005, "VTI": 0.0002, "QUAL": -0.001}
	px := book("2026-06-01", "2027-07-15", rate)

	// December 31, 2026: SOXX leads and takes the sleeve from QUAL at the
	// January 4 open. March 31: SOXX again, and nothing changes.
	tl := Build(px, dd("2027-03-31"))
	if len(tl.Decisions) != 3 {
		t.Fatalf("decisions = %+v", tl.Decisions)
	}
	q1, q2 := tl.Decisions[1], tl.Decisions[2]
	if q1.Close != dd("2026-12-31") || q1.Effective != dd("2027-01-04") || q1.AtClose || q1.Winner != "SOXX" || q1.Previous != "QUAL" || !q1.Changed || q1.Missing != "" {
		t.Errorf("December 31 = %+v", q1)
	}
	if want := math.Pow(1.002, 126) - 1; math.Abs(q1.Ranking[0].Return-want) > 1e-9 || q1.Ranking[4].Trade != "QUAL" {
		t.Errorf("ranking = %+v, want SOXX at %v", q1.Ranking, want)
	}
	if q2.Close != dd("2027-03-31") || q2.Effective != dd("2027-04-01") || q2.Winner != "SOXX" || q2.Changed {
		t.Errorf("March 31 = %+v", q2)
	}
	if c := tl.Changes(); len(c) != 2 || c[1] != (Change{Date: dd("2027-01-04"), Winner: "SOXX"}) {
		t.Errorf("changes = %+v", c)
	}
	// A ranking is only known from its cutoff: the day before, it is not there.
	if tl := Build(px, dd("2027-03-30")); len(tl.Decisions) != 2 {
		t.Errorf("a day early = %+v", tl.Decisions)
	}
	// The Nasdaq-100 is ranked on QQQ and held as QQQM.
	nasdaq := book("2026-06-01", "2027-01-05", map[string]float64{"QQQ": 0.003})
	if tl := Build(nasdaq, dd("2026-12-31")); tl.Winner() != "QQQM" {
		t.Errorf("winner = %q", tl.Winner())
	}
	// An exact tie of all five goes to SOXX.
	flat := book("2026-06-01", "2027-01-05", nil)
	if tl := Build(flat, dd("2026-12-31")); tl.Winner() != "SOXX" {
		t.Errorf("tie went to %q", tl.Winner())
	}
}

// A distribution is part of the return, so it can decide a ranking.
func TestDistributionsCount(t *testing.T) {
	px := book("2026-06-01", "2027-01-05", map[string]float64{"SOXX": 0.0001})
	if tl := Build(px, dd("2026-12-31")); tl.Winner() != "SOXX" {
		t.Fatalf("winner = %q", tl.Winner())
	}
	px.Upsert("QUAL", prices.Bar{Date: dd("2026-09-15"), Dividend: 5})
	if tl := Build(px, dd("2026-12-31")); tl.Winner() != "QUAL" {
		t.Errorf("with QUAL's distribution the winner is %q", tl.Winner())
	}
}

// Missing or unusable prices keep the winner and say why: DATA_REQUIRED.
func TestDataRequired(t *testing.T) {
	rate := map[string]float64{"SOXX": 0.002}
	px := book("2026-06-01", "2027-07-15", rate)
	px.Delete("VTI", dd("2026-10-14"))
	tl := Build(px, dd("2026-12-31"))
	q := tl.Decisions[1]
	if q.Winner != "QUAL" || q.Changed || len(q.Ranking) != 0 || !strings.Contains(q.Missing, "VTI has no close on file for 2026-10-14") {
		t.Errorf("with a gap = %+v", q)
	}
	if len(tl.Changes()) != 1 {
		t.Errorf("a ranking that was not made moved the sleeve: %+v", tl.Changes())
	}
	// The fetch is asked to go back to the window's start.
	if got := Wanted(px, dd("2027-01-06")); got != Window(dd("2026-12-31"))[0] {
		t.Errorf("wanted from %s", got)
	}
	// Once the close arrives the same cutoff is ranked, late.
	px.Upsert("VTI", prices.Bar{Date: dd("2026-10-14"), Close: 100})
	if tl := Build(px, dd("2027-01-06")); tl.Decisions[1].Winner != "SOXX" || tl.Decisions[1].Effective != dd("2027-01-04") {
		t.Errorf("after the close arrived = %+v", tl.Decisions[1])
	}
	if got := Wanted(px, dd("2027-01-06")); !got.IsZero() {
		t.Errorf("with everything on file, wanted from %s", got)
	}
	// Before any candidate has prices, the next ranking's whole window is
	// wanted; before the launch, nothing is.
	if got := Wanted(prices.New(), dd("2026-12-28")); got != Window(dd("2026-12-31"))[0] {
		t.Errorf("empty book: wanted from %s", got)
	}
	if got := Wanted(prices.New(), dd("2026-12-01")); !got.IsZero() {
		t.Errorf("before the launch: wanted from %s", got)
	}

	// A 4:1 split the prices were never restated for is not a ranking.
	split := book("2026-06-01", "2027-01-05", rate)
	for d := market.OnOrAfter(dd("2026-11-05")); d <= dd("2027-01-05"); d = market.Next(d) {
		bar, _ := split.At("QUAL", d)
		bar.Close /= 4
		split.Upsert("QUAL", bar)
	}
	if q := Build(split, dd("2026-12-31")).Decisions[1]; q.Winner != "QUAL" || !strings.Contains(q.Missing, "QUAL") || !strings.Contains(q.Missing, "split") {
		t.Errorf("with an unadjusted split = %+v", q)
	}
}
