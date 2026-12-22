package strategy

import (
	"encoding/json"
	"math"
)

// Two of the five funds come in pairs. The models, their paper accounts
// and every backtest are worked out in the reference funds, QQQ and GLD,
// whose histories reach back to 2004; those are never bought. Orders use
// the trading funds, QQQM and GLDM, which hold the same things at a lower
// fee (guide, pages 1 and 3). A model's Weights are in reference funds; a
// Ticket is the same target in the funds to trade.
//
// The pairing matters most for gold: the models' ratio is VTI's close over
// GLD's, and GLDM trades near a fifth of GLD's price, so a GLDM price in
// that ratio would switch every gold step on (page 9).

// TradingFunds are the five funds orders are placed in, in the guide's
// order.
var TradingFunds = []string{"VTI", "QQQM", "GLDM", "TLT", "BOXX"}

var trading = map[string]string{"QQQ": "QQQM", "GLD": "GLDM"}
var reference = map[string]string{"QQQM": "QQQ", "GLDM": "GLD"}

// AllFunds are the reference funds followed by the trading funds that
// stand in for two of them: every symbol the app keeps prices for.
var AllFunds = []string{"VTI", "QQQ", "GLD", "TLT", "BOXX", "QQQM", "GLDM"}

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
	GLDM float64 `json:"GLDM"`
	TLT  float64 `json:"TLT"`
	BOXX float64 `json:"BOXX"`
}

// UnmarshalJSON reads a ticket. A target written before the trading funds
// were adopted names QQQ and GLD; those weights are read as QQQM's and
// GLDM's, since a change of ticker is not a change of target.
func (t *Ticket) UnmarshalJSON(b []byte) error {
	var raw struct {
		VTI, QQQM, GLDM, TLT, BOXX float64
		QQQ, GLD                   float64
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*t = Ticket{VTI: raw.VTI, QQQM: raw.QQQM + raw.QQQ, GLDM: raw.GLDM + raw.GLD, TLT: raw.TLT, BOXX: raw.BOXX}
	return nil
}

// Sum returns the total of the five weights, 100 for a complete target.
func (t Ticket) Sum() float64 { return t.asWeights().Sum() }

// IsZero reports whether no weight is set.
func (t Ticket) IsZero() bool { return t == Ticket{} }

// Stocks returns the stock allocation: VTI plus QQQM.
func (t Ticket) Stocks() float64 { return t.VTI + t.QQQM }

// Of returns the weight of a trading fund. A reference fund has no weight
// on a ticket, and neither has any other symbol.
func (t Ticket) Of(symbol string) float64 {
	switch symbol {
	case "VTI":
		return t.VTI
	case "QQQM":
		return t.QQQM
	case "GLDM":
		return t.GLDM
	case "TLT":
		return t.TLT
	case "BOXX":
		return t.BOXX
	}
	return 0
}

// Check reports what is wrong with a ticket, or "": the general rules of a
// target (see Weights.Check) and QQQM at 70% of the stock allocation, VTI
// at 30% (page 23).
func (t Ticket) Check() string {
	if msg := t.asWeights().Check(); msg != "" {
		return msg
	}
	if math.Abs(t.QQQM-NasdaqShare*t.Stocks()) > 1e-6 {
		return "the stock allocation is not 70% QQQM and 30% VTI"
	}
	return ""
}

// asWeights is the ticket with its weights in the reference funds' places,
// for the rules the two share.
func (t Ticket) asWeights() Weights {
	return Weights{VTI: t.VTI, QQQ: t.QQQM, GLD: t.GLDM, TLT: t.TLT, BOXX: t.BOXX}
}

// NasdaqShare is the part of the stock allocation the investment portfolio
// puts in the Nasdaq-100 fund; the rest is VTI (page 2). The two paper
// accounts that choose the model keep the stock funds equal, and that does
// not change.
const NasdaqShare = 0.70

// Invest turns a model's target into the investment portfolio's ticket
// (page 2): the same stock total with 70% of it in QQQM and 30% in VTI,
// the whole gold weight in GLDM, and the defensive funds at the model's
// own weights. A 70% stock target becomes 49% QQQM and 21% VTI.
func Invest(model Weights) Ticket {
	w := model.WithNasdaq(NasdaqShare)
	return Ticket{VTI: w.VTI, QQQM: w.QQQ, GLDM: w.GLD, TLT: w.TLT, BOXX: w.BOXX}
}
