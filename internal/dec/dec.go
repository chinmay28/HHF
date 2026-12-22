// Package dec is a fixed-point decimal for money and share counts.
//
// A D counts millionths: one dollar is 1_000_000, and so is one share. Six
// places hold a broker's fractional shares and a four-place price exactly, so
// a ledger adds up to the cent however many lots a position is split into,
// which binary floating point does not promise.
//
// Sums and differences are exact. Products and quotients round half away from
// zero to the nearest millionth. A D is a JSON number, written without an
// exponent and read without passing through a float.
package dec

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
)

// D is a decimal number in millionths.
type D int64

// Scale is the number of D units in one whole.
const Scale = 1_000_000

// One is the D for 1.
const One D = Scale

// Cent is the D for 0.01.
const Cent D = Scale / 100

// Int returns the D for a whole number.
func Int(n int64) D { return D(n * Scale) }

// FromFloat rounds f to the nearest millionth.
func FromFloat(f float64) D { return D(math.Round(f * Scale)) }

// Float returns d as a float64, for charts and rates of return.
func (d D) Float() float64 { return float64(d) / Scale }

// Parse reads a plain decimal such as "12", "-0.5" or "1,234.56". It refuses
// more than six decimal places rather than rounding what was typed.
func Parse(s string) (D, error) {
	orig := s
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	s = strings.TrimPrefix(s, "$")
	if s == "" {
		return 0, errors.New("dec: empty number")
	}
	neg := false
	switch s[0] {
	case '-':
		neg, s = true, s[1:]
	case '+':
		s = s[1:]
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" && frac == "" {
		return 0, fmt.Errorf("dec: %q is not a number", orig)
	}
	if len(frac) > 6 {
		// Trailing zeros carry nothing; anything else would be lost.
		if strings.TrimRight(frac[6:], "0") != "" {
			return 0, fmt.Errorf("dec: %q has more than six decimal places", orig)
		}
		frac = frac[:6]
	}
	var v int64
	for _, c := range whole {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("dec: %q is not a number", orig)
		}
		if v > (math.MaxInt64/Scale-9)/10 {
			return 0, fmt.Errorf("dec: %q is too large", orig)
		}
		v = v*10 + int64(c-'0')
	}
	v *= Scale
	mul := int64(Scale / 10)
	for _, c := range frac {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("dec: %q is not a number", orig)
		}
		v += int64(c-'0') * mul
		mul /= 10
	}
	if neg {
		v = -v
	}
	return D(v), nil
}

// MustParse is Parse for numbers written in the source.
func MustParse(s string) D {
	d, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return d
}

// String writes d with as many decimal places as it needs and no more.
func (d D) String() string {
	neg := d < 0
	u := uint64(d)
	if neg {
		u = uint64(-d)
	}
	whole, frac := u/Scale, u%Scale
	s := fmt.Sprintf("%d", whole)
	if frac != 0 {
		s += "." + strings.TrimRight(fmt.Sprintf("%06d", frac), "0")
	}
	if neg {
		s = "-" + s
	}
	return s
}

// Abs returns the magnitude of d.
func (d D) Abs() D {
	if d < 0 {
		return -d
	}
	return d
}

// Mul returns d × o.
func (d D) Mul(o D) D { return d.MulDiv(o, One) }

// Div returns d ÷ o. It panics if o is zero, as integer division does.
func (d D) Div(o D) D { return d.MulDiv(One, o) }

// MulDiv returns d × num ÷ den, rounded half away from zero, without the
// intermediate product overflowing. It is how a lot's basis is split in
// proportion to the shares sold. It panics if den is zero.
func (d D) MulDiv(num, den D) D {
	if den == 0 {
		panic("dec: division by zero")
	}
	p := new(big.Int).Mul(big.NewInt(int64(d)), big.NewInt(int64(num)))
	q := big.NewInt(int64(den))
	negative := (p.Sign() < 0) != (q.Sign() < 0)
	// Truncate toward zero, then step one further out if the remainder is at
	// least half the divisor.
	rem := new(big.Int)
	quo := new(big.Int)
	quo.QuoRem(p, q, rem)
	rem.Abs(rem).Lsh(rem, 1)
	if rem.Cmp(new(big.Int).Abs(q)) >= 0 {
		if negative {
			quo.Sub(quo, big.NewInt(1))
		} else {
			quo.Add(quo, big.NewInt(1))
		}
	}
	return D(quo.Int64())
}

// RoundCents rounds d to the nearest cent, half away from zero.
func (d D) RoundCents() D {
	r := d % Cent
	d -= r
	switch {
	case r >= Cent/2:
		d += Cent
	case r <= -Cent/2:
		d -= Cent
	}
	return d
}

// MarshalJSON writes d as a JSON number.
func (d D) MarshalJSON() ([]byte, error) { return []byte(d.String()), nil }

// UnmarshalJSON reads a JSON number, or a string holding one (a form field
// posted as typed). null leaves d as it is.
func (d *D) UnmarshalJSON(b []byte) error {
	s := string(b)
	if s == "null" {
		return nil
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
		if strings.TrimSpace(s) == "" {
			*d = 0
			return nil
		}
	}
	if strings.ContainsAny(s, "eE") {
		return fmt.Errorf("dec: %s uses an exponent", s)
	}
	v, err := Parse(s)
	if err != nil {
		return err
	}
	*d = v
	return nil
}
