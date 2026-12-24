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
	"github.com/chinmay28/HHF/internal/sleeve"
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

func TestFunded(t *testing.T) {
	seed := Default()
	obs, cpi := loadB(t)
	// Funded on a Saturday: the portfolios begin at Monday's open.
	start := day.MustParse("2027-01-04")
	r := Replay(seed, obs, cpi, day.MustParse("2027-12-31"), Options{Funded: day.MustParse("2027-01-02")})
	if r.Funded != start {
		t.Fatalf("funded at %s, want %s", r.Funded, start)
	}
	// In this scenario WeeklyRatio is selected until the June 30 month-end
	// chooses CPIGuided for the July 1 open, and CPIGuided adopts new
	// targets for the November 1 and December 1 opens.
	switched, reset := day.MustParse("2027-07-01"), day.MustParse("2027-11-01")
	var first, prev Mark
	for _, m := range r.Marks {
		if m.Date < start {
			if m.Funded != nil {
				t.Fatalf("%s: the funded portfolios exist before their start", m.Date)
			}
			continue
		}
		f := m.Funded
		if f == nil {
			t.Fatalf("%s: no funded portfolios", m.Date)
		}
		if first.Date.IsZero() {
			first = m
		}
		switch {
		case m.Date < switched:
			// The strategy holds exactly what WeeklyRatio alone holds.
			if f.HHF2026 != f.WeeklyRatio {
				t.Fatalf("%s: HHF2026 %v is not WeeklyRatio's %v before the switch", m.Date, f.HHF2026, f.WeeklyRatio)
			}
		case m.Date == switched:
			if f.HHF2026 == f.WeeklyRatio {
				t.Fatalf("%s: the switch did not trade", m.Date)
			}
		case m.Date > reset:
			// Both were reset to CPIGuided's new target at the same open,
			// so they earn the same from then on.
			p := prev.Funded
			if a, b := f.HHF2026/p.HHF2026, f.CPIGuided/p.CPIGuided; !near(a, b, 1e-12) {
				t.Fatalf("%s: HHF2026 earned %v, CPIGuided alone %v", m.Date, a, b)
			}
			if a, b := f.Original/p.Original, f.CPIGuidedEqual/p.CPIGuidedEqual; !near(a, b, 1e-12) {
				t.Fatalf("%s: the original earned %v, CPIGuided with equal stocks %v", m.Date, a, b)
			}
			// And the equal-weight portfolios hold what the selection
			// account holds.
			if a, b := f.CPIGuidedEqual/p.CPIGuidedEqual, m.CPIGuided/prev.CPIGuided; !near(a, b, 1e-12) {
				t.Fatalf("%s: CPIGuided with equal stocks earned %v, its selection account %v", m.Date, a, b)
			}
		}
		// The stock mix matters every day stocks are held.
		if f.HHF2026 == f.Original {
			t.Fatalf("%s: the 70/30 and equal-weight portfolios are worth the same", m.Date)
		}
		prev = m
	}
	// Each starts with 100 at the open, at its own target, and so ends the
	// first session a little off 100.
	f := first.Funded
	for name, v := range map[string]float64{"HHF2026": f.HHF2026, "Original": f.Original, "CPIGuided": f.CPIGuided, "WeeklyRatio": f.WeeklyRatio, "CPIGuidedEqual": f.CPIGuidedEqual} {
		if first.Date != start || near(v, 100, 1e-9) || !near(v, 100, 5) {
			t.Errorf("%s first mark = %v on %s", name, v, first.Date)
		}
	}
	if near(f.CPIGuidedEqual, first.CPIGuided, 1e-6) {
		t.Error("the funded CPIGuided began on the selection account's value")
	}

	// Without a funding date there are none.
	r = Replay(seed, obs, cpi, day.MustParse("2027-03-31"), Options{})
	if !r.Funded.IsZero() || r.Marks[len(r.Marks)-1].Funded != nil {
		t.Error("funded portfolios without a funding date")
	}
}

// The arithmetic of a funded portfolio's trades, worked by hand.
func TestFundedTrades(t *testing.T) {
	d0 := day.MustParse("2027-06-30")
	newState := func() *state {
		return &state{
			t2:     Vec{0.5, 0.5, 0, 0, 0},
			t4:     Vec{0.45, 0.45, 0.05, 0, 0.05},
			active: strategy.WeeklyRatio, fundFrom: d0,
		}
	}
	opens := [3]float64{1, 1, 1} // only their presence is read here

	// Day one: bought at the open, 27% VTI, 63% QQQ, 5% GLD, 5% BOXX,
	// then VTI gains 1% and QQQ 2% from the open to the close.
	s := newState()
	gross1, toOpen1 := Vec{1.02, 1.03, 1, 1, 1}, Vec{1.01, 1.01, 1, 1, 1}
	s.fund(Obs{Date: d0, Open: opens}, role{}, gross1, toOpen1)
	vti, qqq := 27*1.02/1.01, 63*1.03/1.01
	hhf := s.tracks[0]
	if !near(hhf.v[0], vti, 1e-12) || !near(hhf.v[1], qqq, 1e-12) || hhf.v[2] != 5 || hhf.v[3] != 0 || hhf.v[4] != 5 {
		t.Fatalf("after the first purchase = %v", hhf.v)
	}
	if eq := s.tracks[2]; !near(eq.v[0], 45*1.02/1.01, 1e-12) || !near(eq.v[1], 45*1.03/1.01, 1e-12) {
		t.Fatalf("the equal-weight portfolio after its first purchase = %v", eq.v)
	}

	// Day two opens a month in which CPIGuided is selected, at 100% stocks.
	// Everything rises 1% to the open; the portfolio sells its gold and
	// BOXX and buys 30% VTI and 70% QQQ there, paying 0.10% of what it
	// trades; VTI then gains 10% to the close.
	s.active = strategy.CPIGuided
	s.t2 = Vec{0.5, 0.5, 0, 0, 0}
	gross2, toOpen2 := Vec{1.111, 1.01, 1.01, 1.01, 1.01}, Vec{1.01, 1.01, 1.01, 1.01, 1.01}
	want := func(atClose bool) (float64, float64) {
		v := []float64{vti, qqq, 5, 0, 5}
		for i := range v {
			if atClose {
				v[i] *= gross2[i]
			} else {
				v[i] *= toOpen2[i]
			}
		}
		total := v[0] + v[1] + v[2] + v[3] + v[4]
		traded := math.Abs(v[0]-0.3*total) + math.Abs(v[1]-0.7*total) + v[2] + v[4]
		net := total - 0.001*traded
		if atClose {
			return 0.3 * net, 0.7 * net
		}
		return 0.3 * net * 1.1, 0.7 * net
	}
	s.fund(Obs{Date: d0.Add(1), Open: opens}, role{first: true}, gross2, toOpen2)
	hhf = s.tracks[0]
	if a, b := want(false); !near(hhf.v[0], a, 1e-12) || !near(hhf.v[1], b, 1e-12) || hhf.v[2] != 0 || hhf.v[4] != 0 {
		t.Errorf("after the switch at the open = %v, want VTI %v QQQ %v", hhf.v, a, b)
	}
	// WeeklyRatio alone has nothing to trade and just earns the session.
	if w := s.tracks[4]; !near(w.v[0], vti*1.111, 1e-12) || !near(w.v[2], 5*1.01, 1e-12) {
		t.Errorf("WeeklyRatio alone = %v", w.v)
	}

	// With no opening prices on file the same trade is made at the close.
	s = newState()
	s.fund(Obs{Date: d0, Open: opens}, role{}, gross1, toOpen1)
	s.active = strategy.CPIGuided
	s.fund(Obs{Date: d0.Add(1)}, role{first: true}, gross2, toOpen2)
	hhf = s.tracks[0]
	if a, b := want(true); !near(hhf.v[0], a, 1e-12) || !near(hhf.v[1], b, 1e-12) {
		t.Errorf("after the switch at the close = %v, want VTI %v QQQ %v", hhf.v, a, b)
	}

	// Outside a month's first session nothing trades, whatever the target.
	s = newState()
	s.fund(Obs{Date: d0, Open: opens}, role{}, gross1, toOpen1)
	s.active = strategy.CPIGuided
	s.fund(Obs{Date: d0.Add(1), Open: opens}, role{}, gross2, toOpen2)
	if hhf = s.tracks[0]; !near(hhf.v[2], 5*1.01, 1e-12) {
		t.Errorf("a mid-month session traded: %v", hhf.v)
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
	if len(h.Months) != 263 || h.Months[0] != "2005-01" || h.Months[262] != "2026-11" || len(h.Series) != 11 {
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
	if !near(end["original"], 286368.25, 0.01) || !near(end["cpiGuided"]-end["weeklyRatio"], 522.30, 0.01) {
		t.Errorf("final values = %v", end)
	}

	// The portfolio as invested is drawn from the guide's monthly returns
	// (pages 35 and 36), which are printed to one decimal: compounded, they
	// land within half a percent of the published $412,189.
	inv := h.Series[0]
	if inv.Key != "hhf2026" || inv.Label != "HHF2026 Momentum 25" || len(inv.Returns) != 263 {
		t.Fatalf("first series = %s %q with %d returns", inv.Key, inv.Label, len(inv.Returns))
	}
	if math.Abs(end["hhf2026"]/412189-1) > 0.005 {
		t.Errorf("HHF2026 ends at %v", end["hhf2026"])
	}
	// The 70/30 portfolio it replaced is kept beside it, from the previous
	// guide's returns: $336,762.
	if old := h.Series[1]; old.Key != "legacy" || math.Abs(end["legacy"]/336762-1) > 0.001 {
		t.Errorf("the legacy portfolio = %s ending at %v", old.Key, end["legacy"])
	}
	at := func(m string) float64 {
		for i, x := range h.Months {
			if x == m {
				return inv.Returns[i]
			}
		}
		return math.NaN()
	}
	if at("2008-10") != -16.1 || at("2026-04") != 20.1 || at("2026-11") != -6.7 {
		t.Errorf("Oct 2008 %v, Apr 2026 %v, Nov 2026 %v", at("2008-10"), at("2026-04"), at("2026-11"))
	}
	if got := Compound(100, []float64{10, -50, 0}); len(got) != 3 || got[0] != 110 || got[1] != 55 || got[2] != 55 {
		t.Errorf("Compound = %v", got)
	}

	// The same strategy with QQQM and GLDM from 2021 (page 37): 71 months,
	// and $10,000 became $30,511.
	mn := h.Minis
	if mn == nil || mn.First != "2021-01" || len(mn.Returns) != 71 || mn.Label == "" || mn.Note == "" {
		t.Fatalf("minis = %+v", mn)
	}
	if grown := Compound(10000, mn.Returns); math.Abs(grown[70]/30511-1) > 0.005 {
		t.Errorf("minis end at %v", grown[70])
	}

	// The year-end targets (page 34): each is a target the rules can
	// produce, to the tenth the guide prints.
	al := h.Allocations
	if al == nil || len(al.Rows) != 23 || al.Note == "" || al.Rows[0].Date.String() != "2004-12-31" || al.Rows[22].Date.String() != "2026-11-30" {
		t.Fatalf("allocations = %+v", al)
	}
	for _, row := range al.Rows {
		// Rounded to a tenth, a row can sum a little off 100; the sleeve
		// holds a quarter of the stocks in the winner named.
		stocks := row.Target.Stocks()
		share := row.Target.Of(row.Winner) / stocks
		want := strategy.SleeveShare
		switch row.Winner {
		case "QQQM":
			want += strategy.CoreNasdaq
		case "VTI":
			want += strategy.CoreBroad
		}
		if math.Abs(row.Target.Sum()-100) > 0.25 || math.Abs(share-want) > 0.005 || (row.Target.TLT > 0 && row.Target.BOXX > 0) {
			t.Errorf("%s: %+v sums to %v, %s is %.3f of the stocks", row.Date, row.Target, row.Target.Sum(), row.Winner, share)
		}
	}
	if last := al.Rows[22]; last.Model != strategy.CPIGuided || last.Winner != "SOXX" || last.Target.SOXX != 19 || last.Target.GLDM != 24.1 {
		t.Errorf("the last target = %+v", last)
	}

	// The guide's two tables (pages 14 and 26), the invested portfolio's
	// first. Each row's final value is its compound rate applied to $10,000
	// over the 263 months, to the precision the guide prints the rate at.
	if len(h.Tables) != 2 || h.Tables[0].Key != "invested" || h.Tables[1].Key != "original" {
		t.Fatalf("tables = %+v", h.Tables)
	}
	for _, tb := range h.Tables {
		if len(tb.Rows) != 10 || tb.Title == "" || tb.Note == "" {
			t.Errorf("%s: %d rows", tb.Key, len(tb.Rows))
		}
		for _, r := range tb.Rows {
			implied := 10000 * math.Pow(1+r.CAGR/100, 263.0/12)
			if math.Abs(implied/r.Final-1) > 0.002 || r.Drawdown >= 0 || r.Volatility <= 0 || r.Turnover < 0 {
				t.Errorf("%s / %s: %+v implies $%.0f", tb.Key, r.Label, r, implied)
			}
		}
	}
	top := h.Tables[0].Rows[0]
	if top.Label != "HHF2026 Momentum 25" || top.CAGR != 18.50 || top.Drawdown != -36.42 || top.Final != 412189 {
		t.Errorf("the invested portfolio = %+v", top)
	}
	// The original study's table and its chart are the same simulation.
	orig := h.Tables[1].Rows
	if !near(orig[0].Final, end["original"], 1) || !near(orig[1].Final, end["cpiGuided"], 1) || !near(orig[2].Final, end["weeklyRatio"], 1) || !near(orig[3].Final, end["blend"], 1) {
		t.Errorf("the original table does not match the series: %+v", orig[:4])
	}
}

// An account funded before the guide's January 4 launch, in the middle of a
// month: the portfolios begin on that session at the targets then in force,
// and the next month-end is an ordinary decision for them.
func TestFundedMidMonth(t *testing.T) {
	obs, cpi := loadB(t)
	start := day.MustParse("2026-12-22")
	r := Replay(Default(), obs, cpi, day.MustParse("2027-01-29"), Options{Funded: start})
	if r.Funded != start {
		t.Fatalf("funded at %s, want %s", r.Funded, start)
	}
	var seen int
	for _, m := range r.Marks {
		if m.Date < start {
			if m.Funded != nil {
				t.Fatalf("%s: funded before the start", m.Date)
			}
			continue
		}
		f := m.Funded
		if f == nil {
			t.Fatalf("%s: no funded portfolios", m.Date)
		}
		seen++
		if m.Date == start {
			// No opening prices are on file for a mid-month session, so the
			// first purchase is at its close: worth exactly 100 that day.
			for _, v := range []float64{f.HHF2026, f.Original, f.CPIGuided, f.WeeklyRatio, f.CPIGuidedEqual} {
				if !near(v, FundedBase, 1e-9) {
					t.Fatalf("first mark = %+v", *f)
				}
			}
			continue
		}
		// WeeklyRatio stays selected through January, so the strategy is
		// WeeklyRatio alone, and not CPIGuided alone.
		if f.HHF2026 != f.WeeklyRatio || f.HHF2026 == f.CPIGuided || f.HHF2026 == f.Original {
			t.Fatalf("%s: %+v", m.Date, *f)
		}
	}
	if seen < 20 {
		t.Errorf("only %d sessions marked", seen)
	}
}

// goldBars is a GLD history whose month-end closes rise in a straight line
// from base to end over the backtest's months, with a mid-month close in
// each month that must be ignored.
func goldBars(b Backtest, base, end float64) []prices.Bar {
	bars := []prices.Bar{
		{Date: day.MustParse("2004-12-30"), Close: base * 2},
		{Date: day.MustParse("2004-12-31"), Close: base},
	}
	for i, m := range b.Months {
		first := day.MustParse(m + "-01")
		c := base + (end-base)*float64(i+1)/float64(len(b.Months))
		bars = append(bars, prices.Bar{Date: first.Add(9), Close: c * 3}, prices.Bar{Date: first.Add(26), Close: c})
	}
	return bars
}

func TestGold(t *testing.T) {
	b := History()
	want, ok := b.published(GoldLabel)
	if !ok || want != 75833 {
		t.Fatalf("the guide's GLD figure = %v, %v", want, ok)
	}
	// 43.80 at the end of 2004; the close that makes $10,000 into $75,833.
	s, err := Gold(b, goldBars(b, 43.80, 43.80*want/10000))
	if err != nil {
		t.Fatal(err)
	}
	if s.Key != "gld" || len(s.Values) != len(b.Months) {
		t.Fatalf("series = %s with %d values", s.Key, len(s.Values))
	}
	if got := s.Values[len(s.Values)-1]; math.Abs(got-want) > 0.01 {
		t.Errorf("last value = %v, want %v", got, want)
	}
	if first := s.Values[0]; first <= 10000 || first > 10300 {
		t.Errorf("first value = %v", first)
	}
	with := b.With(s)
	if len(with.Series) != len(b.Series)+1 || len(History().Series) != len(b.Series) {
		t.Errorf("With changed the embedded backtest: %d, %d", len(with.Series), len(History().Series))
	}

	// A history that does not end where the guide's does is refused.
	if _, err := Gold(b, goldBars(b, 43.80, 43.80*want/10000*1.05)); err == nil || !strings.Contains(err.Error(), "where the guide has $75833") {
		t.Errorf("5%% off: %v", err)
	}
	if _, err := Gold(b, goldBars(b, 43.80, 43.80*want/10000*1.02)); err != nil {
		t.Errorf("2%% off: %v", err)
	}
	// So is one with a month missing, or that starts too late.
	bars := goldBars(b, 43.80, 43.80*want/10000)
	var holed []prices.Bar
	for _, bar := range bars {
		if bar.Date.String()[:7] != "2015-06" {
			holed = append(holed, bar)
		}
	}
	if _, err := Gold(b, holed); err == nil || !strings.Contains(err.Error(), "no close in 2015-06") {
		t.Errorf("a missing month: %v", err)
	}
	if _, err := Gold(b, bars[2:]); err == nil || !strings.Contains(err.Error(), "2004-12") {
		t.Errorf("no base: %v", err)
	}
	if _, err := Gold(b, nil); err == nil {
		t.Error("no history at all was accepted")
	}
}

// withSleeve gives every observation closes for SOXX, XLK and QUAL: SOXX
// up 1% a session, XLK flat, QUAL up 0.1%.
func withSleeve(obs []Obs) []Obs {
	out := append([]Obs(nil), obs...)
	soxx, qual := 300.0, 50.0
	for i := range out {
		soxx *= 1.01
		qual *= 1.001
		out[i].SleeveClose = [3]float64{soxx, 250, qual}
	}
	return out
}

// The momentum sleeve changes what the funded portfolios hold and nothing
// about the two selection accounts (guide, page 5).
func TestSleeve(t *testing.T) {
	seed := Default()
	plain, cpi := loadB(t)
	obs := withSleeve(plain)
	through := day.MustParse("2027-12-31")
	funded := day.MustParse("2026-12-22")
	launch := sleeve.Change{Date: day.MustParse("2026-12-24"), Winner: "QUAL", AtClose: true}
	rotate := sleeve.Change{Date: day.MustParse("2027-04-01"), Winner: "SOXX"}

	base := Replay(seed, plain, cpi, through, Options{Funded: funded})
	r := Replay(seed, obs, cpi, through, Options{Funded: funded, Sleeve: []sleeve.Change{launch, rotate}})
	if r.Halt != nil || r.SleeveHalt != nil || len(r.Marks) != len(base.Marks) {
		t.Fatalf("halt %+v, sleeve halt %+v, %d marks against %d", r.Halt, r.SleeveHalt, len(r.Marks), len(base.Marks))
	}
	if r.Winner != "SOXX" || base.Winner != "" {
		t.Errorf("winners = %q, %q", r.Winner, base.Winner)
	}
	var prev Mark
	for i, m := range r.Marks {
		b := base.Marks[i]
		// The selection accounts, the selection and the portfolios without
		// the sleeve are the same to the last bit.
		if m.CPIGuided != b.CPIGuided || m.WeeklyRatio != b.WeeklyRatio || m.Active != b.Active {
			t.Fatalf("%s: the sleeve moved a selection account: %+v against %+v", m.Date, m, b)
		}
		f, g := m.Funded, b.Funded
		if f == nil {
			continue // before the funding date
		}
		if f.Legacy != g.Legacy || f.Original != g.Original || f.CPIGuidedLegacy != g.CPIGuidedLegacy || f.CPIGuidedEqual != g.CPIGuidedEqual {
			t.Fatalf("%s: the sleeve moved a portfolio that does not hold it", m.Date)
		}
		// With no winner the sleeve sits in VTI, which is the 70/30 mix.
		if !near(g.HHF2026, g.Legacy, 1e-9) || !near(g.CPIGuided, g.CPIGuidedLegacy, 1e-9) {
			t.Fatalf("%s: without a winner HHF2026 is %v and the 70/30 portfolio %v", m.Date, g.HHF2026, g.Legacy)
		}
		switch {
		case m.Date < launch.Date:
			if !near(f.HHF2026, f.Legacy, 1e-9) {
				t.Fatalf("%s: before the launch HHF2026 is %v and the 70/30 portfolio %v", m.Date, f.HHF2026, f.Legacy)
			}
		case m.Date == launch.Date:
			// The launch trades at the close: the day's return is the
			// 70/30 portfolio's, less the cost of moving 22.5% of the
			// portfolio from VTI to QUAL, 0.10% a side.
			cost := 1 - (f.HHF2026/prev.Funded.HHF2026)/(f.Legacy/prev.Funded.Legacy)
			if !(cost > 0.00040 && cost < 0.00050) {
				t.Errorf("the launch cost %.6f of the portfolio, want about 0.00045", cost)
			}
		case m.Date > launch.Date && near(f.HHF2026/prev.Funded.HHF2026, f.Legacy/prev.Funded.Legacy, 1e-12):
			if m.Date > day.MustParse("2026-12-28") {
				break // rarely, by chance
			}
			t.Errorf("%s: with QUAL in the sleeve HHF2026 earned exactly what the 70/30 portfolio did", m.Date)
		}
		prev = m
	}
	// SOXX's 1% a day shows from the April 1 open on.
	last := r.Marks[len(r.Marks)-1].Funded
	if !(last.HHF2026 > 1.2*last.Legacy) || !(last.CPIGuided > last.CPIGuidedLegacy) || !(last.WeeklyRatio > 0) {
		t.Errorf("at the end = %+v", last)
	}

	// The month-end records carry the winner for the open they decide.
	for _, me := range r.MonthEnds {
		want := ""
		switch {
		case me.Effective >= rotate.Date:
			want = "SOXX"
		case me.Effective > launch.Date:
			want = "QUAL"
		}
		if me.Winner != want || me.Invest != strategy.Invest(me.Target, want) {
			t.Errorf("%s: winner %q, invest %+v", me.Date, me.Winner, me.Invest)
		}
		if msg := me.Invest.Check(); msg != "" {
			t.Errorf("%s: %s", me.Date, msg)
		}
		// March 31 keeps the model and its target and moves the sleeve.
		if me.Date == day.MustParse("2027-03-31") {
			if me.Action != Rotate || !me.WinnerChanged || me.Invest.SOXX == 0 {
				t.Errorf("March 31 = %+v", me)
			}
		} else if me.WinnerChanged || me.Action == Rotate {
			t.Errorf("%s: a rotation with no change of winner: %+v", me.Date, me)
		}
	}
	// The target over time: one step per change, each a sound ticket, in
	// date order, and no CPIGuided target before the open it trades at.
	steps := map[string]TargetStep{}
	for i, st := range r.Targets {
		steps[st.Date.String()] = st
		if msg := st.Target.Check(); msg != "" {
			t.Errorf("step %s: %s", st.Date, msg)
		}
		if i > 0 && (st.Date <= r.Targets[i-1].Date || (st.Target == r.Targets[i-1].Target && st.Model == r.Targets[i-1].Model)) {
			t.Errorf("step %s repeats or precedes %s", st.Date, r.Targets[i-1].Date)
		}
	}
	if first := r.Targets[0]; first.Date != seed.Date || first.Winner != "" || first.Target != (strategy.Ticket{VTI: 27, QQQM: 63, GLDM: 5, BOXX: 5}) {
		t.Errorf("first step = %+v", first)
	}
	if st, ok := steps["2026-12-24"]; !ok || st.Target != (strategy.Ticket{VTI: 4.5, QQQM: 63, QUAL: 22.5, GLDM: 5, BOXX: 5}) {
		t.Errorf("the launch step = %+v", st)
	}
	if st, ok := steps["2027-04-01"]; !ok || st.Winner != "SOXX" || st.Target.SOXX == 0 || st.Target.QUAL != 0 {
		t.Errorf("the rotation step = %+v", st)
	}
	// The June 30 month-end chooses CPIGuided; the step is July 1's.
	if _, early := steps["2027-06-30"]; early {
		t.Error("the switch shows a session before its open")
	}
	if st, ok := steps["2027-07-01"]; !ok || st.Model != strategy.CPIGuided {
		t.Errorf("the switch step = %+v", st)
	}
	// CPIGuided's October 29 adoption trades at the November 1 open.
	if _, early := steps["2027-10-29"]; early {
		t.Error("an adopted target shows before the open it trades at")
	}
	if _, ok := steps["2027-11-01"]; !ok {
		t.Error("no step at the November 1 open")
	}

	// Reviews and weekly signals are as invested on their own dates.
	for _, c := range r.Cycles {
		if (c.Date >= rotate.Date) != (c.Invest.SOXX > 0) || (c.Date >= launch.Date && c.Date < rotate.Date) != (c.Invest.QUAL > 0) {
			t.Errorf("review %s invests as %+v", c.Date, c.Invest)
		}
	}
	if r.WeeklyRatioInvest != strategy.Invest(r.WeeklyRatioTarget, "SOXX") || r.CPIGuidedInvest != strategy.Invest(r.CPIGuidedTarget, "SOXX") {
		t.Errorf("the standing targets do not use the winner: %+v", r.WeeklyRatioInvest)
	}
}

// A portfolio that holds the sleeve stops where its fund has no price, and
// nothing else does.
func TestSleeveWithoutPrices(t *testing.T) {
	seed := Default()
	plain, cpi := loadB(t)
	through := day.MustParse("2027-03-31")
	opt := Options{Funded: day.MustParse("2026-12-22"), Sleeve: []sleeve.Change{{Date: day.MustParse("2026-12-24"), Winner: "QUAL", AtClose: true}}}
	base := Replay(seed, plain, cpi, through, Options{Funded: opt.Funded})

	// No sleeve prices at all: the portfolios stop the session after QUAL
	// is bought.
	r := Replay(seed, plain, cpi, through, opt)
	if r.Halt != nil || r.SleeveHalt == nil || r.SleeveHalt.Date != day.MustParse("2026-12-28") || !strings.Contains(r.SleeveHalt.Reason, "QUAL") {
		t.Fatalf("halt %+v, sleeve halt %+v", r.Halt, r.SleeveHalt)
	}
	for i, m := range r.Marks {
		b := base.Marks[i]
		if m.CPIGuided != b.CPIGuided || m.WeeklyRatio != b.WeeklyRatio {
			t.Fatalf("%s: a missing sleeve price moved a selection account", m.Date)
		}
		if m.Funded == nil {
			continue // before the funding date
		}
		if m.Funded.Legacy != b.Funded.Legacy {
			t.Fatalf("%s: a missing sleeve price moved the 70/30 portfolio", m.Date)
		}
		if stopped := m.Date >= r.SleeveHalt.Date; stopped != (m.Funded.HHF2026 == 0) || stopped != (m.Funded.CPIGuided == 0) || stopped != (m.Funded.WeeklyRatio == 0) {
			t.Fatalf("%s: HHF2026 %v, CPIGuided %v", m.Date, m.Funded.HHF2026, m.Funded.CPIGuided)
		}
		for _, v := range []float64{m.Funded.HHF2026, m.Funded.CPIGuided, m.Funded.WeeklyRatio} {
			if math.IsNaN(v) {
				t.Fatalf("%s: a value that is not a number", m.Date)
			}
		}
	}

	// One missing close stops them there. A price that jumps like an
	// unadjusted split does the same.
	for name, spoil := range map[string]func(o *Obs){
		"gap":   func(o *Obs) { o.SleeveClose[2] = 0 },
		"split": func(o *Obs) { o.SleeveClose[2] /= 4 },
	} {
		obs := withSleeve(plain)
		at := day.MustParse("2027-02-10")
		for i := range obs {
			if obs[i].Date == at {
				spoil(&obs[i])
			}
		}
		r := Replay(seed, obs, cpi, through, opt)
		if r.SleeveHalt == nil || r.SleeveHalt.Date != at {
			t.Errorf("%s: sleeve halt = %+v", name, r.SleeveHalt)
		}
	}
	// A fund the portfolios do not hold needs no price.
	obs := withSleeve(plain)
	for i := range obs {
		obs[i].SleeveClose[0], obs[i].SleeveClose[1] = 0, 0
	}
	if r := Replay(seed, obs, cpi, through, opt); r.SleeveHalt != nil {
		t.Errorf("without SOXX and XLK, which are not held: %+v", r.SleeveHalt)
	}
}
