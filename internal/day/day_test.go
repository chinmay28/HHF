package day

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseAndString(t *testing.T) {
	d := MustParse("2027-01-04")
	if got := d.String(); got != "2027-01-04" {
		t.Fatalf("String = %q", got)
	}
	if d.Weekday() != time.Monday {
		t.Fatalf("2027-01-04 is a Monday, got %v", d.Weekday())
	}
	if _, err := Parse("01/04/2027"); err == nil {
		t.Fatal("Parse accepted a US-style date")
	}
	if _, err := Parse("2027-02-30"); err == nil {
		t.Fatal("Parse accepted February 30")
	}
}

func TestParseAny(t *testing.T) {
	for _, s := range []string{"2027-01-04", "1/4/2027", "01/04/2027", "1/4/27", "2027/01/04", "Jan 4, 2027"} {
		got, err := ParseAny(s)
		if err != nil || got != MustParse("2027-01-04") {
			t.Errorf("ParseAny(%q) = %v, %v", s, got, err)
		}
	}
	for _, s := range []string{"", "soon", "13/40/2027", "2027-13-01"} {
		if _, err := ParseAny(s); err == nil {
			t.Errorf("ParseAny(%q) accepted", s)
		}
	}
}

func TestArithmetic(t *testing.T) {
	a, b := MustParse("2026-12-18"), MustParse("2027-01-04")
	if got := b.Sub(a); got != 17 {
		t.Fatalf("Sub = %d, want 17", got)
	}
	if got := a.Add(17); got != b {
		t.Fatalf("Add = %v, want %v", got, b)
	}
	// Ten years from the WeeklyRatio anchor, across the 2020 and 2024 leap days.
	if got := MustParse("2027-01-06").Sub(MustParse("2017-01-06")); got != 3652 {
		t.Fatalf("ten years = %d days, want 3652", got)
	}
}

func TestAddYears(t *testing.T) {
	cases := []struct{ in, want string }{
		{"2027-01-04", "2028-01-04"},
		{"2028-02-29", "2029-02-28"}, // no Feb 29 in 2029
		{"2027-02-28", "2028-02-28"},
		{"2027-12-31", "2028-12-31"},
	}
	for _, c := range cases {
		if got := MustParse(c.in).AddYears(1).String(); got != c.want {
			t.Errorf("%s + 1y = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestMonthEnd(t *testing.T) {
	cases := []struct{ in, want string }{
		{"2027-02-10", "2027-02-28"},
		{"2028-02-10", "2028-02-29"},
		{"2026-12-31", "2026-12-31"},
		{"2027-04-01", "2027-04-30"},
	}
	for _, c := range cases {
		if got := MustParse(c.in).MonthEnd().String(); got != c.want {
			t.Errorf("MonthEnd(%s) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestJSON(t *testing.T) {
	type doc struct {
		When Day         `json:"when"`
		None Day         `json:"none"`
		By   map[Day]int `json:"by"`
	}
	in := doc{When: MustParse("2026-11-30"), By: map[Day]int{MustParse("2026-12-18"): 1}}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"when":"2026-11-30","none":"","by":{"2026-12-18":1}}`
	if string(b) != want {
		t.Fatalf("marshal = %s, want %s", b, want)
	}
	var out doc
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out.When != in.When || !out.None.IsZero() || out.By[MustParse("2026-12-18")] != 1 {
		t.Fatalf("round trip = %+v", out)
	}
	if err := json.Unmarshal([]byte(`{"when":"soon"}`), &out); err == nil {
		t.Fatal("unmarshal accepted a non-date")
	}
}

func TestFromTime(t *testing.T) {
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Skip("no zone database")
	}
	// 11pm Pacific on Dec 31 is already Jan 1 in UTC; the date is the local one.
	at := time.Date(2026, 12, 31, 23, 0, 0, 0, la)
	if got := FromTime(at).String(); got != "2026-12-31" {
		t.Fatalf("FromTime = %s", got)
	}
}
