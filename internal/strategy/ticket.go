package strategy

import (
	"encoding/json"
	"math"
)

// Two of the models' five funds come in pairs. The models, their paper accounts
// and every backtest are worked out in the reference funds, QQQ and GLD,
// whose histories reach back to 2004; those are never bought. Orders use
// the trading funds, QQQM and GLDM, which hold the same things at a lower
// fee (guide, pages 1 and 3). A model's Weights are in reference funds; a
// Ticket is the same target in the funds to trade.
//
// The pairing matters most for gold: the models' ratio is VTI's close over
// GLD's, and GLDM trades near a fifth of GLD's price, so a GLDM price in
// that ratio would switch every gold step on (page 9).

// TradingFunds are the eight funds orders are placed in, in the order of
// the guide's review sheet (page 31). SOXX, XLK and QUAL are held only
// while one of them is the momentum winner: see Invest.
var TradingFunds = []string{"VTI", "QQQM", "SOXX", "XLK", "QUAL", "GLDM", "TLT", "BOXX"}

var trading = map[string]string{"QQQ": "QQQM", "GLD": "GLDM"}
var reference = map[string]string{"QQQM": "QQQ", "GLDM": "GLD"}

// AllFunds are the reference funds, the trading funds that stand in for
// two of them, and the three funds only the momentum sleeve holds: every
// symbol the app keeps prices for.
var AllFunds = []string{"VTI", "QQQ", "GLD", "TLT", "BOXX", "QQQM", "GLDM", "SOXX", "XLK", "QUAL"}

// TradingFund returns the fund to trade for a reference fund (QQQM for
// QQQ), and any other symbol unchanged.
func TradingFund(symbol string) string {
	if t, ok := trading[symbol]; ok {
		return t
	}
	return symbol
}

// ReferenceFund returns the fund the models read for a trading fund (GLD
// for GLDM), and any other symbol unchanged.
func ReferenceFund(symbol string) string {
	if r, ok := reference[symbol]; ok {
		return r
	}
	return symbol
}

// ReferenceOnly reports whether a symbol is a reference fund with a
// trading fund in its place: one that belongs in signals and backtests and
// not on an order ticket.
func ReferenceOnly(symbol string) bool {
	_, ok := trading[symbol]
	return ok
}

// Ticket is a target allocation for the investment portfolio, in percent,
// in the funds that are traded.
type Ticket struct {
	VTI  float64 `json:"VTI"`
	QQQM float64 `json:"QQQM"`
	SOXX float64 `json:"SOXX"`
	XLK  float64 `json:"XLK"`
	QUAL float64 `json:"QUAL"`
	GLDM float64 `json:"GLDM"`
	TLT  float64 `json:"TLT"`
	BOXX float64 `json:"BOXX"`
}

// UnmarshalJSON reads a ticket. A target written before the trading funds
// were adopted names QQQ and GLD; those weights are read as QQQM's and
// GLDM's, since a change of ticker is not a change of target.
func (t *Ticket) UnmarshalJSON(b []byte) error {
	var raw struct {
		VTI, QQQM, SOXX, XLK, QUAL, GLDM, TLT, BOXX float64
		QQQ, GLD                                    float64
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*t = Ticket{
		VTI: raw.VTI, QQQM: raw.QQQM + raw.QQQ, SOXX: raw.SOXX, XLK: raw.XLK, QUAL: raw.QUAL,
		GLDM: raw.GLDM + raw.GLD, TLT: raw.TLT, BOXX: raw.BOXX,
	}
	return nil
}

// Sum returns the total of the eight weights, 100 for a complete target.
func (t Ticket) Sum() float64 { return t.Stocks() + t.GLDM + t.TLT + t.BOXX }

// IsZero reports whether no weight is set.
func (t Ticket) IsZero() bool { return t == Ticket{} }

// Stocks returns the stock allocation: the five equity funds together.
func (t Ticket) Stocks() float64 { return t.VTI + t.QQQM + t.SOXX + t.XLK + t.QUAL }

// Of returns the weight of a trading fund. A reference fund has no weight
// on a ticket, and neither has any other symbol.
func (t Ticket) Of(symbol string) float64 {
	switch symbol {
	case "VTI":
		return t.VTI
	case "QQQM":
		return t.QQQM
	case "SOXX":
		return t.SOXX
	case "XLK":
		return t.XLK
	case "QUAL":
		return t.QUAL
	case "GLDM":
		return t.GLDM
	case "TLT":
		return t.TLT
	case "BOXX":
		return t.BOXX
	}
	return 0
}

// add puts weight on a trading fund; any other symbol is ignored.
func (t *Ticket) add(symbol string, w float64) {
	switch symbol {
	case "VTI":
		t.VTI = roundWeight(t.VTI + w)
	case "QQQM":
		t.QQQM = roundWeight(t.QQQM + w)
	case "SOXX":
		t.SOXX = roundWeight(t.SOXX + w)
	case "XLK":
		t.XLK = roundWeight(t.XLK + w)
	case "QUAL":
		t.QUAL = roundWeight(t.QUAL + w)
	}
}

// Winner names the fund holding the momentum sleeve on a ticket that
// follows the rule, and reports whether one does: the stock allocation is
// 70% QQQM, 5% VTI and 25% in a single candidate. A ticket with no stocks
// follows the rule with no winner.
func (t Ticket) Winner() (string, bool) {
	stocks := t.Stocks()
	if stocks == 0 {
		return "", true
	}
	for _, c := range Candidates {
		want := Ticket{}
		want.add("QQQM", CoreNasdaq*stocks)
		want.add("VTI", CoreBroad*stocks)
		want.add(c.Trade, SleeveShare*stocks)
		same := true
		for _, f := range TradingFunds[:5] {
			if math.Abs(t.Of(f)-want.Of(f)) > 1e-6 {
				same = false
			}
		}
		if same {
			return c.Trade, true
		}
	}
	return "", false
}

// Check reports what is wrong with a ticket, or "": no weight is negative,
// the weights sum to 100, TLT and BOXX are not both held (page 31), and
// the stock allocation is 70% QQQM, 5% VTI and 25% in one momentum
// candidate (page 8).
func (t Ticket) Check() string {
	for _, f := range TradingFunds {
		if v := t.Of(f); v < 0 || v != v {
			return "a weight is negative"
		}
	}
	switch {
	case math.Abs(t.Sum()-100) > 1e-6:
		return "the weights do not sum to 100%"
	case t.TLT > 0 && t.BOXX > 0:
		return "TLT and BOXX are both held"
	}
	if _, ok := t.Winner(); !ok {
		return "the stock allocation is not 70% QQQM, 5% VTI and 25% in one momentum winner"
	}
	return ""
}
