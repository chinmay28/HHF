package dec

import (
	"encoding/json"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		in   string
		want D
	}{
		{"0", 0},
		{"1", 1_000_000},
		{"-1", -1_000_000},
		{"+2.5", 2_500_000},
		{"361.08", 361_080_000},
		{"0.000001", 1},
		{"-0.000001", -1},
		{".5", 500_000},
		{"5.", 5_000_000},
		{"1,234.56", 1_234_560_000},
		{"$20,000", 20_000_000_000},
		{" 12.3400000 ", 12_340_000}, // trailing zeros past six places are harmless
	}
	for _, c := range cases {
		got, err := Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("Parse(%q) = %d, want %d", c.in, got, c.want)
		}
	}
	for _, bad := range []string{"", ".", "-", "abc", "1.2.3", "1e5", "0.0000001", "99999999999999999999"} {
		if v, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) = %v, want an error", bad, v)
		}
	}
}

func TestString(t *testing.T) {
	cases := []struct {
		in   D
		want string
	}{
		{0, "0"},
		{1_000_000, "1"},
		{-2_500_000, "-2.5"},
		{1, "0.000001"},
		{-1, "-0.000001"},
		{3_795_190_000, "3795.19"},
	}
	for _, c := range cases {
		if got := c.in.String(); got != c.want {
			t.Errorf("String(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestMulDivRounding(t *testing.T) {
	cases := []struct {
		d, num, den D
		want        D
	}{
		{10, 1, 3, 3},   // 3.33 down
		{20, 1, 3, 7},   // 6.67 up
		{-10, 1, 3, -3}, // symmetric
		{-20, 1, 3, -7},
		{1, 1, 2, 1}, // half away from zero
		{-1, 1, 2, -1},
		{3, 1, 2, 2},
		{-3, 1, 2, -2},
		{1, 1, -2, -1},
		{7, 3, 7, 3}, // exact
	}
	for _, c := range cases {
		if got := c.d.MulDiv(c.num, c.den); got != c.want {
			t.Errorf("%d*%d/%d = %d, want %d", c.d, c.num, c.den, got, c.want)
		}
	}
}

func TestMulDoesNotOverflow(t *testing.T) {
	// A million shares at $5,000 is 5e21 in raw units before rescaling.
	shares, price := Int(1_000_000), Int(5_000)
	if got := shares.Mul(price); got != Int(5_000_000_000) {
		t.Fatalf("Mul = %v", got)
	}
	if got := Int(9000).Div(MustParse("361.08")); got != MustParse("24.925224") {
		t.Fatalf("Div = %v", got)
	}
}

func TestRoundCents(t *testing.T) {
	cases := []struct{ in, want string }{
		{"1.004999", "1"},
		{"1.005", "1.01"},
		{"-1.005", "-1.01"},
		{"-1.004999", "-1"},
		{"2409.62", "2409.62"},
	}
	for _, c := range cases {
		if got := MustParse(c.in).RoundCents().String(); got != c.want {
			t.Errorf("RoundCents(%s) = %s, want %s", c.in, got, c.want)
		}
	}
}

// A split of a basis across partial sales must give back every unit.
func TestProportionalSplitConserves(t *testing.T) {
	basis, shares := MustParse("1000.01"), MustParse("3")
	var sum D
	remainingBasis, remainingShares := basis, shares
	for i := 0; i < 3; i++ {
		part := remainingBasis.MulDiv(One, remainingShares)
		sum += part
		remainingBasis -= part
		remainingShares -= One
	}
	if sum != basis || remainingBasis != 0 {
		t.Fatalf("split lost %v", basis-sum)
	}
}

func TestJSON(t *testing.T) {
	type doc struct {
		A D `json:"a"`
		B D `json:"b"`
		C D `json:"c"`
	}
	var got doc
	if err := json.Unmarshal([]byte(`{"a":12.5,"b":"1,000.25","c":""}`), &got); err != nil {
		t.Fatal(err)
	}
	if got.A != MustParse("12.5") || got.B != MustParse("1000.25") || got.C != 0 {
		t.Fatalf("unmarshal = %+v", got)
	}
	b, _ := json.Marshal(got)
	if string(b) != `{"a":12.5,"b":1000.25,"c":0}` {
		t.Fatalf("marshal = %s", b)
	}
	if err := json.Unmarshal([]byte(`{"a":1e3}`), &got); err == nil {
		t.Fatal("accepted an exponent")
	}
	if err := json.Unmarshal([]byte(`{"a":true}`), &got); err == nil {
		t.Fatal("accepted a boolean")
	}
}

func TestFloat(t *testing.T) {
	if got := FromFloat(0.1 + 0.2); got != MustParse("0.3") {
		t.Fatalf("FromFloat(0.1+0.2) = %v", got)
	}
	if got := MustParse("0.3").Float(); got != 0.3 {
		t.Fatalf("Float = %v", got)
	}
}
