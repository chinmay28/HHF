package paper

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/market"
	"github.com/chinmay28/HHF/internal/prices"
	"github.com/chinmay28/HHF/internal/strategy"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// The manual's acceptance tests (section 11) that concern the replay.

func TestSnapshotAlone(t *testing.T) {
	seed := Default()
	r := Replay(seed, nil, nil, seed.Date, Options{})
	if !near(r.CPIGuided, 107.17722319, 1e-8) || !near(r.WeeklyRatio, 108.86406578, 1e-8) {
		t.Errorf("values = %.8f %.8f", r.CPIGuided, r.WeeklyRatio)
	}
	if r.Active != strategy.WeeklyRatio || r.Next != strategy.WeeklyRatio {
		t.Errorf("selection = %s then %s", r.Active, r.Next)
	}
	if r.Through != seed.Date || r.Halt != nil || len(r.Marks) != 0 {
		t.Errorf("through %s, halt %v, marks %d", r.Through, r.Halt, len(r.Marks))
	}
	if !near(r.StockTarget, 75.9038345, 1e-6) || r.WeeklyRatioTarget != (strategy.Weights{VTI: 45, QQQ: 45, GLD: 5, BOXX: 5}) {
		t.Errorf("targets = %v, %v", r.StockTarget, r.WeeklyRatioTarget)
	}
	// Page 9 of the guide and section 6 of the manual: the December 18
	// reading.
	w := r.Week
	if !near(w.Ratio, 1.0772778, 1e-7) || !near(w.VTIAvg, 363.3015, 1e-4) || !near(w.TLTAvg, 101.3345156, 1e-6) {
		t.Errorf("week = %+v", w)
	}
	if !w.Weak || w.BondsQualify || w.Flags.Count() != 0 {
		t.Errorf("week = %+v", w)
	}
	// Section 7's November check, carried in the snapshot.
	me := r.MonthEnds[0]
	if !me.FromSeed || me.Date.String() != "2026-11-30" || !near(me.Gap, -1.5598282992, 1e-9) || me.Model != strategy.WeeklyRatio {
		t.Errorf("November = %+v", me)
	}
	// The first session to record is the QQQ ex-date, and the next review
	// is December 24's, on the December 18 signal, unchanged.
	if r.Need.Date.String() != "2026-12-21" || strings.Join(r.Need.Why, ",") != "ex-date" {
		t.Errorf("need = %+v", r.Need)
	}
	if r.NextCycle.String() != "2026-12-24" || r.Ready == nil || r.Ready.Changed || r.Ready.Signal != seed.Date || r.Ready.Model != strategy.WeeklyRatio {
		t.Errorf("next cycle %s, ready %+v", r.NextCycle, r.Ready)
	}
}

func TestIllustrativeRow(t *testing.T) {
	seed := Default()
	rows, err := ParseCSV(strings.NewReader(strings.Join(Header, ",") + "\n2026-12-21,361.91,677.99,331.29,79.98,119.505,0,1.1812,0,0,0,,,,,\n"))
	if err != nil {
		t.Fatal(err)
	}
	obs, cpi := Split(rows)
	r := Replay(seed, obs, cpi, day.MustParse("2026-12-31"), Options{})
	if !near(r.CPIGuided, 107.29347859, 1e-8) || !near(r.WeeklyRatio, 109.19813018, 1e-8) {
		t.Errorf("values = %.8f %.8f", r.CPIGuided, r.WeeklyRatio)
	}
	// It stops at the next session that has to be recorded, and says why.
	if r.Through.String() != "2026-12-21" || r.Need.Date.String() != "2026-12-22" {
		t.Errorf("through %s, need %+v", r.Through, r.Need)
	}
	if r.Halt == nil || r.Halt.Date.String() != "2026-12-22" || !strings.Contains(r.Halt.Reason, "ex-date") {
		t.Errorf("halt = %+v", r.Halt)
	}
	// Asked only for the 21st, there is nothing to stop for.
	if r := Replay(seed, obs, cpi, day.MustParse("2026-12-21"), Options{}); r.Halt != nil {
		t.Errorf("halt = %+v", r.Halt)
	}
}

func TestRules(t *testing.T) {
	// 8% against 7% is exactly one point: inside the band either way.
	for _, c := range []struct {
		a, b float64
		prev strategy.Model
		want strategy.Model
	}{
		{0.08, 0.07, strategy.WeeklyRatio, strategy.WeeklyRatio},
		{0.07, 0.08, strategy.CPIGuided, strategy.CPIGuided},
		{0.0801, 0.07, strategy.WeeklyRatio, strategy.CPIGuided},
		{0.07, 0.0801, strategy.CPIGuided, strategy.WeeklyRatio},
	} {
		if got := choose(100*(c.a-c.b), c.prev); got != c.want {
			t.Errorf("%v against %v from %s = %s, want %s", c.a, c.b, c.prev, got, c.want)
		}
	}
	// A ten-point change qualifies.
	if stock, change := monthly(1, 1, 3, Vec{0.30, 0.30, 0.40}); stock != 0.50 || !change {
		t.Errorf("60%% to 50%%: %v %v", stock, change)
	}
	// At R = M the trend is negative: 0.70 - 0 - 0.25 + 0 = 0.45, clipped.
	if stock, change := monthly(1, 1, 3, Vec{0.25, 0.25, 0.50}); stock != 0.50 || change {
		t.Errorf("R = M: %v %v", stock, change)
	}
	off := [5]bool{}
	on := [5]bool{true, true, true, true, true}
	if f, _ := weekly(1.150, off, false, true); f != [5]bool{true, false, false, false, false} {
		t.Errorf("1.150 from all off = %v", f)
	}
	if f, _ := weekly(1.150, on, false, true); f != [5]bool{true, true, true, true, false} {
		t.Errorf("1.150 from all on = %v", f)
	}
	if _, w := weekly(1.30, on, true, true); !near(w[0], 0.225, 1e-12) || !near(w[2], 0.50, 1e-12) || w[3] != 0.05 || w[4] != 0 {
		t.Errorf("five steps, weak, bonds qualify = %v", w)
	}
	if _, w := weekly(1.0, off, true, false); !near(w[0], 0.45, 1e-12) || w[2] != 0.05 || w[3] != 0 || w[4] != 0.05 {
		t.Errorf("no steps, weak, bonds do not qualify = %v", w)
	}
	// $6,000 and $4,000 reset to equal weights: $2,000 traded, $2 of cost.
	got := rebalance(Vec{6000, 0, 4000}, Vec{0.5, 0, 0.5})
	if !near(got[0], 4999, 1e-9) || !near(got[2], 4999, 1e-9) {
		t.Errorf("rebalance = %v", got)
	}
}

func TestCPIFor(t *testing.T) {
	seed := Default()
	// December 31, 2026 compares November with November: 3.677%.
	infl, month, carried, ok := cpiFor(seed.CPI, day.MustParse("2026-12-31"))
	if !ok || carried || month != "2026-11" || !near(infl, 3.6770105084, 1e-9) {
		t.Errorf("December = %v %s %v %v", infl, month, carried, ok)
	}
	// January needs December 2026's level, which is not published yet.
	if _, month, _, ok := cpiFor(seed.CPI, day.MustParse("2027-01-29")); ok || month != "2026-12" {
		t.Errorf("January = %s %v", month, ok)
	}
	// October 2025's level was never published. A year on, the September
	// comparison is carried (the guide's 3.7377% at the November close).
	cpi := map[string]float64{"2025-09": 324.800, "2026-09": 336.94, "2026-10": 337.511}
	infl, month, carried, ok = cpiFor(cpi, day.MustParse("2026-11-30"))
	if !ok || !carried || month != "2026-09" || !near(infl, 3.7376847, 1e-6) {
		t.Errorf("carried = %v %s %v %v", infl, month, carried, ok)
	}
}

// The exchange calendar worked out by rule has to agree with the one the
// snapshot lists, session for session, through the period it covers.
func TestCalendarMatchesSnapshot(t *testing.T) {
	var raw struct {
		Closed []day.Day `json:"closed_weekdays"`
		Next   day.Day   `json:"calendar_next"`
	}
	if err := json.Unmarshal(seedJSON, &raw); err != nil {
		t.Fatal(err)
	}
	closed := map[day.Day]bool{}
	for _, d := range raw.Closed {
		closed[d] = true
	}
	for d := Default().Date; d <= raw.Next; d = d.Add(1) {
		wd := d.Weekday()
		want := wd != 0 && wd != 6 && !closed[d]
		if market.IsSession(d) != want {
			t.Errorf("%s: session = %v, the snapshot says %v", d, market.IsSession(d), want)
		}
	}
}

// reference is what the manual's Python program prints.
type reference struct {
	Paper    [2]float64 `json:"paper_values"`
	Adopted2 Vec        `json:"adopted2"`
	Adopted4 Vec        `json:"adopted4"`
	Weekly   Vec        `json:"weekly_target"`
	Flags    [5]bool    `json:"flags"`
	Open2    bool       `json:"open2"`
	Active   string     `json:"active_at_close"`
	Next     string     `json:"selected_next"`
	SMA      [2]float64 `json:"sma40"`
	LastWeek day.Day    `json:"last_week"`
	Marks    [][]any    `json:"marks"`
	Events   []struct {
		Session   day.Day `json:"session"`
		Event     string  `json:"event"`
		Signal    day.Day `json:"signal"`
		Changed   bool    `json:"changed"`
		Target    Vec     `json:"target"`
		Action    string  `json:"action"`
		Previous  string  `json:"previous"`
		Model     string  `json:"model"`
		Effective day.Day `json:"effective_open"`
		Candidate float64 `json:"v2_candidate"`
		Change    bool    `json:"v2_change"`
		R         float64 `json:"R"`
		M         float64 `json:"M"`
		Inflation float64 `json:"inflation_pp"`
		R2        float64 `json:"r2"`
		R4        float64 `json:"r4"`
		Gap       float64 `json:"gap_pp"`
	} `json:"events"`
	NextEligible day.Day `json:"next_eligible_close"`
	NextRequired day.Day `json:"next_required"`
}

// TestAgainstReference replays two invented years (testdata/gen.py) and
// holds every mark, review and decision to the reference program's.
func TestAgainstReference(t *testing.T) {
	for _, name := range []string{"a", "b"} {
		t.Run(name, func(t *testing.T) {
			f, err := os.Open("testdata/observations-" + name + ".csv")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			rows, err := ParseCSV(f)
			if err != nil {
				t.Fatal(err)
			}
			var ref reference
			b, err := os.ReadFile("testdata/reference-" + name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(b, &ref); err != nil {
				t.Fatal(err)
			}
			seed := Default()
			obs, cpi := Split(rows)
			r := Replay(seed, obs, cpi, day.MustParse("2027-12-31"), Options{})
			if r.Halt != nil {
				t.Fatalf("halted: %+v", r.Halt)
			}
			const tol = 1e-9
			if !near(r.CPIGuided, ref.Paper[0], tol) || !near(r.WeeklyRatio, ref.Paper[1], tol) {
				t.Errorf("values = %v %v, want %v", r.CPIGuided, r.WeeklyRatio, ref.Paper)
			}
			if len(r.Marks) != len(ref.Marks) {
				t.Fatalf("%d marks, want %d", len(r.Marks), len(ref.Marks))
			}
			for i, m := range r.Marks {
				want := ref.Marks[i]
				if m.Date.String() != want[0].(string) || !near(m.CPIGuided, want[1].(float64), tol) || !near(m.WeeklyRatio, want[2].(float64), tol) {
					t.Fatalf("mark %d = %+v, want %v", i, m, want)
				}
			}
			if r.Active != modelOf(ref.Active) || r.Next != modelOf(ref.Next) {
				t.Errorf("selection = %s then %s, want %s then %s", r.Active, r.Next, ref.Active, ref.Next)
			}
			if r.CPIGuidedTarget != ref.Adopted2.Weights() || r.WeeklyRatioTarget != ref.Adopted4.Weights() || r.Week.Signal != ref.Weekly.Weights() {
				t.Errorf("targets = %v %v %v", r.CPIGuidedTarget, r.WeeklyRatioTarget, r.Week.Signal)
			}
			if [5]bool(r.Week.Flags) != ref.Flags || r.OpenTrade != ref.Open2 || r.Week.Date != ref.LastWeek {
				t.Errorf("flags %v, open trade %v, last week %s", r.Week.Flags, r.OpenTrade, r.Week.Date)
			}
			if !near(r.Week.VTIAvg, ref.SMA[0], tol) || !near(r.Week.TLTAvg, ref.SMA[1], tol) {
				t.Errorf("averages = %v %v, want %v", r.Week.VTIAvg, r.Week.TLTAvg, ref.SMA)
			}
			// The reference's calendar ends with 2027; this one does not.
			if r.NextCycle.String() != "2028-01-21" || r.Need.Date.String() != "2028-01-03" || !ref.NextEligible.IsZero() {
				t.Errorf("next cycle %s (want %s), need %s (want %s)", r.NextCycle, ref.NextEligible, r.Need.Date, ref.NextRequired)
			}

			var cycles, months, switches, trades int
			for _, e := range ref.Events {
				switch e.Event {
				case "V4_CLOSE":
					c := r.Cycles[cycles]
					cycles++
					if c.Date != e.Session || c.Signal != e.Signal || c.Changed != e.Changed || c.Target != e.Target.Weights() || c.Active != modelOf(e.Model) {
						t.Errorf("cycle %s = %+v, want %+v", e.Session, c, e)
					}
				case "MONTH_END":
					months++
					me := r.MonthEnds[months] // [0] is the snapshot's
					action := map[string]string{"INITIAL_ALLOCATION": Hold, "HOLD": Hold, "SWITCH": Switch, "REBALANCE_V2": Rebalance}[e.Action]
					if me.Date != e.Session || me.Effective != e.Effective || me.Action != action || me.Previous != modelOf(e.Previous) || me.Model != modelOf(e.Model) {
						t.Errorf("month-end %s = %+v, want %+v", e.Session, me, e)
					}
					if me.Target != e.Target.Weights() || me.Adopted != e.Change || !near(me.Candidate, 100*e.Candidate, 1e-7) {
						t.Errorf("month-end %s target = %+v, want %+v", e.Session, me, e)
					}
					for what, pair := range map[string][2]float64{
						"R": {me.Ratio, e.R}, "M": {me.Mean, e.M}, "inflation": {me.Inflation, e.Inflation},
						"r2": {me.RetCPIGuided, e.R2}, "r4": {me.RetWeeklyRatio, e.R4}, "gap": {me.Gap, e.Gap},
					} {
						if !near(pair[0], pair[1], tol) {
							t.Errorf("month-end %s %s = %v, want %v", e.Session, what, pair[0], pair[1])
						}
					}
					if me.Action == Switch {
						switches++
					}
					if me.Adopted {
						trades++
					}
				}
			}
			if cycles != len(r.Cycles) || months != len(r.MonthEnds)-1 {
				t.Errorf("%d cycles and %d month-ends, want %d and %d", len(r.Cycles), len(r.MonthEnds)-1, cycles, months)
			}
			// The scenarios are there to exercise the rules, so make sure
			// they still do.
			if trades < 3 || (name == "b" && switches == 0) {
				t.Errorf("scenario %s has %d open trades and %d switches", name, trades, switches)
			}

			// The log survives a round trip through the tracker's format.
			var buf bytes.Buffer
			if err := WriteCSV(&buf, rows); err != nil {
				t.Fatal(err)
			}
			again, err := ParseCSV(&buf)
			if err != nil || len(again) != len(rows) {
				t.Fatalf("round trip: %v, %d rows", err, len(again))
			}
			for i := range rows {
				if again[i].Close != rows[i].Close || again[i].Div != rows[i].Div || again[i].Open != rows[i].Open || again[i].CPILatest != rows[i].CPILatest {
					t.Fatalf("row %d changed in the round trip", i)
				}
			}
		})
	}
}

func loadB(t *testing.T) ([]Obs, map[string]float64) {
	t.Helper()
	f, err := os.Open("testdata/observations-b.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := ParseCSV(f)
	if err != nil {
		t.Fatal(err)
	}
	return Split(rows)
}

func TestHalts(t *testing.T) {
	seed := Default()
	obs, cpi := loadB(t)
	end := day.MustParse("2027-12-31")
	without := func(date string) []Obs {
		var out []Obs
		for _, o := range obs {
			if o.Date.String() != date {
				out = append(out, o)
			}
		}
		return out
	}

	// A day that need not be recorded can be left out.
	if r := Replay(seed, without("2026-12-29"), cpi, end, Options{}); r.Halt != nil {
		t.Errorf("a skipped ordinary day halted the replay: %+v", r.Halt)
	}
	// A week's last close cannot.
	r := Replay(seed, without("2027-01-15"), cpi, end, Options{})
	if r.Halt == nil || r.Halt.Date.String() != "2027-01-15" || r.Through.String() != "2027-01-14" {
		t.Fatalf("halt = %+v, through %s", r.Halt, r.Through)
	}
	if r.Need.Date.String() != "2027-01-15" {
		t.Errorf("need = %+v", r.Need)
	}

	// A month-end without its CPI level stops before the month-end, and
	// says which month's level is wanted.
	short := map[string]float64{}
	for k, v := range cpi {
		if k != "2026-12" {
			short[k] = v
		}
	}
	r = Replay(seed, obs, short, end, Options{})
	if r.Halt == nil || r.Halt.Date.String() != "2027-01-29" || !strings.Contains(r.Halt.Reason, "2026-12") {
		t.Fatalf("halt = %+v", r.Halt)
	}
	if r.Need.CPIMonth != "2026-12" || r.Need.CPIHave {
		t.Errorf("need = %+v", r.Need)
	}
	// The December 31 decision was made and its open has passed.
	if len(r.MonthEnds) != 2 || r.Pending != nil {
		t.Errorf("%d month-ends, pending %+v", len(r.MonthEnds), r.Pending)
	}

	// A trade at the open needs opening prices. January's month-end adopts
	// a new target in this scenario, so February 1 trades.
	noOpen := append([]Obs(nil), obs...)
	for i := range noOpen {
		if noOpen[i].Date.String() == "2027-02-01" {
			noOpen[i].Open = [3]float64{}
		}
	}
	r = Replay(seed, noOpen, cpi, end, Options{})
	if r.Halt == nil || r.Halt.Date.String() != "2027-02-01" || !strings.Contains(r.Halt.Reason, "opening prices") {
		t.Fatalf("halt = %+v", r.Halt)
	}
	if !r.OpenTrade || !r.Need.Opens || r.Pending == nil || r.Pending.Date.String() != "2027-01-29" {
		t.Errorf("open trade %v, need %+v, pending %+v", r.OpenTrade, r.Need, r.Pending)
	}

	// A price that looks like an unadjusted split is refused.
	split := append([]Obs(nil), obs...)
	for i := range split {
		if split[i].Date.String() == "2027-01-05" {
			split[i].Close[0] /= 2
		}
	}
	r = Replay(seed, split, cpi, end, Options{})
	if r.Halt == nil || r.Halt.Date.String() != "2027-01-05" || !strings.Contains(r.Halt.Reason, "split") {
		t.Fatalf("halt = %+v", r.Halt)
	}

	// A row with a fund missing is skipped on an ordinary day and halts on
	// one that has to be recorded.
	partial := append([]Obs(nil), obs...)
	for i := range partial {
		if s := partial[i].Date.String(); s == "2026-12-29" || s == "2027-01-08" {
			partial[i].Missing = []string{"BOXX"}
		}
	}
	r = Replay(seed, partial, cpi, end, Options{})
	if r.Halt == nil || r.Halt.Date.String() != "2027-01-08" || !strings.Contains(r.Halt.Reason, "BOXX") {
		t.Fatalf("halt = %+v", r.Halt)
	}
}

func TestPendingAndReady(t *testing.T) {
	seed := Default()
	obs, cpi := loadB(t)
	// After the June 30 close the switch to CPIGuided is pending for July 1.
	r := Replay(seed, obs, cpi, day.MustParse("2027-06-30"), Options{})
	p := r.Pending
	if p == nil || p.Action != Switch || p.Model != strategy.CPIGuided || p.Effective.String() != "2027-07-01" {
		t.Fatalf("pending = %+v", p)
	}
	if r.Active != strategy.WeeklyRatio || r.Next != strategy.CPIGuided {
		t.Errorf("selection = %s then %s", r.Active, r.Next)
	}
	if p.Target != r.CPIGuidedTarget {
		t.Errorf("the switch's target %v is not CPIGuided's adopted %v", p.Target, r.CPIGuidedTarget)
	}
	// A day later it is in force and no longer pending.
	r = Replay(seed, obs, cpi, day.MustParse("2027-07-01"), Options{})
	if r.Pending != nil || r.Active != strategy.CPIGuided {
		t.Errorf("pending %+v, active %s", r.Pending, r.Active)
	}

	// Mid-week before an eligible week, the review's signal is not final.
	r = Replay(seed, obs, cpi, day.MustParse("2027-01-13"), Options{})
	if r.NextCycle.String() != "2027-01-22" || r.Ready != nil {
		t.Errorf("next cycle %s, ready %+v", r.NextCycle, r.Ready)
	}
	// From that week's close it is.
	r = Replay(seed, obs, cpi, day.MustParse("2027-01-15"), Options{})
	if r.Ready == nil || r.Ready.Signal.String() != "2027-01-15" || r.Ready.Date.String() != "2027-01-22" || r.Ready.Model != strategy.WeeklyRatio {
		t.Errorf("ready = %+v", r.Ready)
	}
	// October 29 is both an eligible close and a month-end; from October
	// 22 the model is known, because the selection changes only at an open.
	r = Replay(seed, obs, cpi, day.MustParse("2027-10-22"), Options{})
	if r.Ready == nil || r.Ready.Date.String() != "2027-10-29" || r.Ready.Model != strategy.CPIGuided {
		t.Errorf("ready = %+v", r.Ready)
	}
	// A review in the month after a month-end still to come is not.
	r = Replay(seed, obs, cpi, day.MustParse("2027-08-27"), Options{})
	if r.Ready == nil || r.Ready.Date.String() != "2027-09-03" || r.Ready.Model != "" {
		t.Errorf("ready = %+v", r.Ready)
	}
}

func TestFresh(t *testing.T) {
	seed := Default()
	obs, cpi := loadB(t)
	start := day.MustParse("2027-01-04")
	r := Replay(seed, obs, cpi, day.MustParse("2027-12-31"), Options{Fresh: start})
	var first, prev Mark
	for _, m := range r.Marks {
		if m.Date < start {
			if m.Fresh != 0 {
				t.Fatalf("%s: the funding-date account exists before its start", m.Date)
			}
			continue
		}
		if first.Date.IsZero() {
			first = m
		}
		// After the first open trade the two accounts hold the same
		// weights, so they earn the same from then on.
		if prev.Date > day.MustParse("2027-02-01") {
			if a, b := m.Fresh/prev.Fresh, m.CPIGuided/prev.CPIGuided; !near(a, b, 1e-12) {
				t.Fatalf("%s: funding-date account earned %v, CPIGuided %v", m.Date, a, b)
			}
		}
		prev = m
	}
	// It starts with 100 at the open, at the adopted target, and so ends
	// the first session a little off 100 and not on CPIGuided's own value.
	if first.Date != start || near(first.Fresh, 100, 1e-9) || !near(first.Fresh, 100, 5) || near(first.Fresh, first.CPIGuided, 1e-6) {
		t.Errorf("first mark = %+v", first)
	}
}

func TestObservationsFromPrices(t *testing.T) {
	px := prices.New()
	d1, d2, d3 := day.MustParse("2026-12-21"), day.MustParse("2026-12-22"), day.MustParse("2026-12-23")
	closes := []float64{361.91, 677.99, 331.29, 79.98, 119.505}
	for i, f := range Funds {
		px.Upsert(f, prices.Bar{Date: d1, Close: closes[i], Open: closes[i] - 1})
		if f != "BOXX" {
			px.Upsert(f, prices.Bar{Date: d2, Close: closes[i]})
		}
	}
	px.Upsert("QQQ", prices.Bar{Date: d1, Dividend: 1.1812})
	px.Upsert("AAPL", prices.Bar{Date: d3, Close: 200}) // not one of the five
	obs := Observations(px, Default().Date, day.MustParse("2026-12-31"))
	if len(obs) != 2 {
		t.Fatalf("observations = %+v", obs)
	}
	if o := obs[0]; o.Date != d1 || len(o.Missing) != 0 || o.Div[1] != 1.1812 || o.Open != [3]float64{360.91, 676.99, 330.29} || o.Close[4] != 119.505 {
		t.Errorf("first = %+v", o)
	}
	if o := obs[1]; o.Date != d2 || strings.Join(o.Missing, ",") != "BOXX" {
		t.Errorf("second = %+v", o)
	}
	r := Replay(Default(), obs, nil, day.MustParse("2026-12-31"), Options{})
	if !near(r.CPIGuided, 107.29347859, 1e-8) || r.Halt == nil || !strings.Contains(r.Halt.Reason, "BOXX") {
		t.Errorf("value %v, halt %+v", r.CPIGuided, r.Halt)
	}
	rows := Rows(obs, nil)
	if len(rows) != 1 || rows[0].Date != d1 {
		t.Errorf("rows = %+v", rows)
	}
}

func TestParseCSVRefuses(t *testing.T) {
	head := strings.Join(Header, ",") + "\n"
	for name, body := range map[string]string{
		"empty":         "",
		"wrong header":  "date,close\n2026-12-21,1\n",
		"short row":     head + "2026-12-21,1,2,3\n",
		"bad date":      head + "12/21/2026,361.91,677.99,331.29,79.98,119.505,0,0,0,0,0,,,,,\n",
		"missing close": head + "2026-12-21,361.91,,331.29,79.98,119.505,0,0,0,0,0,,,,,\n",
		"blank divs":    head + "2026-12-21,361.91,677.99,331.29,79.98,119.505,,,,,,,,,,\n",
		"not a number":  head + "2026-12-21,361.91,677.99,331.29,79.98,n/a,0,0,0,0,0,,,,,\n",
		"twice":         head + "2026-12-21,361.91,677.99,331.29,79.98,119.505,0,0,0,0,0,,,,,\n2026-12-21,361.91,677.99,331.29,79.98,119.505,0,0,0,0,0,,,,,\n",
	} {
		if _, err := ParseCSV(strings.NewReader(body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDecisions(t *testing.T) {
	seed := Default()
	obs, cpi := loadB(t)
	r := Replay(seed, obs, cpi, day.MustParse("2027-07-02"), Options{})
	ds := r.Decisions(seed)
	if ds[0].Date.String() != "2025-11-28" || ds[0].CPIGuided != 100 || !ds[0].MonthEnd {
		t.Errorf("first = %+v", ds[0])
	}
	byDate := map[string]strategy.Decision{}
	for i, d := range ds {
		byDate[d.Date.String()] = d
		if i > 0 && d.Date <= ds[i-1].Date {
			t.Fatalf("out of order at %s", d.Date)
		}
	}
	if d := byDate["2026-11-30"]; d.Selected != strategy.WeeklyRatio || !d.MonthEnd {
		t.Errorf("November = %+v", d)
	}
	if d := byDate["2026-12-18"]; d.MonthEnd || !near(d.CPIGuided, 107.17722319, 1e-8) {
		t.Errorf("snapshot = %+v", d)
	}
	if d := byDate["2027-06-30"]; d.Selected != strategy.CPIGuided || !d.MonthEnd {
		t.Errorf("June = %+v", d)
	}
	if d := byDate["2027-07-01"]; d.Selected != "" || d.MonthEnd {
		t.Errorf("July 1 = %+v", d)
	}
}

func TestSeedValidation(t *testing.T) {
	if _, err := ParseSeed([]byte(`{"date":"2026-12-18"}`)); err == nil {
		t.Error("an empty snapshot was accepted")
	}
	// The manual and the embedded copy must not drift apart.
	manual, err := os.ReadFile("../../docs/HHF2026-Agent-Manual.md")
	if err != nil {
		t.Skip("the manual is not alongside: " + err.Error())
	}
	if !bytes.Contains(manual, bytes.TrimSpace(seedJSON)) {
		t.Error("seed.json is not the snapshot printed in docs/HHF2026-Agent-Manual.md")
	}
}

func TestHistory(t *testing.T) {
	h := History()
	if len(h.Months) != 263 || h.Months[0] != "2005-01" || h.Months[262] != "2026-11" || len(h.Series) != 9 {
		t.Fatalf("%d months, %d series", len(h.Months), len(h.Series))
	}
	// The manual's table (section 12): $10,000 became $286,368 under the
	// strategy, and the two models finished $522 apart.
	end := map[string]float64{}
	for _, s := range h.Series {
		if len(s.Values) != len(h.Months) {
			t.Fatalf("%s has %d values", s.Key, len(s.Values))
		}
		end[s.Key] = s.Values[len(s.Values)-1]
	}
	if !near(end["hhf2026"], 286368.25, 0.01) || !near(end["cpiGuided"]-end["weeklyRatio"], 522.30, 0.01) {
		t.Errorf("final values = %v", end)
	}
}
