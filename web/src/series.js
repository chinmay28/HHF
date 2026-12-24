// What each thing drawn on a chart is called and which color it wears. A
// color belongs to the entity, so it is the same on every chart and does
// not change when other series are switched on or off.
//
// Seven entities have a hue. ORDER is the order they are drawn and listed
// in, and it is not cosmetic: it is an order in which every neighbouring
// pair stays distinguishable under color-vision deficiency in both the
// light and dark themes (checked with the dataviz palette validator, as
// were all pairs among the first four, which are usually on screen
// together). Anything else is drawn in gray with a dash pattern and told
// apart by its label, never by an eighth hue. That includes the paper
// portfolios that hold VTI and QQQ equally ("Original", "CPIGuided-equal"):
// on the live chart the hues belong to the portfolios as invested.

export const ORDER = ['account', 'HHF2026', 'WeeklyRatio', 'CPIGuided', 'VTI', 'QQQM', 'GLDM']

const COLOR = {
  account: 'var(--s-account)',
  HHF2026: 'var(--s-hhf)',
  WeeklyRatio: 'var(--s-weekly)',
  CPIGuided: 'var(--s-cpi)',
  VTI: 'var(--s-vti)',
  QQQM: 'var(--s-qqq)',
  GLDM: 'var(--s-gld)',
}

// The backtest names the same entities in its own spelling. The Nasdaq-100
// and gold are one entity each whichever fund carries them: QQQ and GLD in
// signals and backtests, QQQM and GLDM in the account.
const ALIAS = { hhf2026: 'HHF2026', cpiGuided: 'CPIGuided', weeklyRatio: 'WeeklyRatio', vti: 'VTI', qqq: 'QQQM', gld: 'GLDM', QQQ: 'QQQM', GLD: 'GLDM' }

const DASHES = ['6 4', '2 4', '10 3 2 3', '1 3', '12 4']

export const entityOf = (key) => ALIAS[key] || key

// rank orders series keys: the seven in ORDER, then the rest as given.
export function rank(key) {
  const i = ORDER.indexOf(entityOf(key))
  return i < 0 ? ORDER.length : i
}

// sortSeries puts a list of { key } in drawing order without disturbing
// the relative order of the gray ones.
export function sortSeries(list) {
  return list.map((s, i) => ({ s, i })).sort((a, b) => rank(a.s.key) - rank(b.s.key) || a.i - b.i).map((x) => x.s)
}

// styles gives every key in a list its { color, dash }. A gray series takes
// its dash from its place among the gray keys of the full list, so toggling
// others on and off never changes how it looks.
export function styles(keys) {
  const out = {}
  let gray = 0
  for (const key of keys) {
    const color = COLOR[entityOf(key)]
    out[key] = color ? { color, dash: null } : { color: 'var(--s-other)', dash: DASHES[gray++ % DASHES.length] }
  }
  return out
}

// FUNDS are the eight funds orders are placed in, in the order of the
// guide's review sheet. SLEEVE_FUNDS are the three only the momentum
// sleeve buys. SIGNAL_FUNDS are the five the models read: QQQ and GLD
// there are reference funds, used for backtests, paper signals and the
// momentum ranking only and never bought. PRICE_FUNDS is every fund the
// app keeps prices for.
export const FUNDS = ['VTI', 'QQQM', 'SOXX', 'XLK', 'QUAL', 'GLDM', 'TLT', 'BOXX']
export const SLEEVE_FUNDS = ['SOXX', 'XLK', 'QUAL']
export const SIGNAL_FUNDS = ['VTI', 'QQQ', 'GLD', 'TLT', 'BOXX']
export const PRICE_FUNDS = [...SIGNAL_FUNDS, 'QQQM', 'GLDM', ...SLEEVE_FUNDS]
export const TRADED_AS = { QQQ: 'QQQM', GLD: 'GLDM' }
export const REFERENCE_NOTE = 'Trade QQQM and GLDM. QQQ and GLD are reference funds: they supply the prices for backtests, for the models’ paper signals and for the momentum ranking, and never go on an order ticket.'

// byAllocation orders holdings for a list or a ring: the largest share
// first. Equal shares fall back to the second field given (a target, say),
// then to the funds' usual order, then to the name, so the order is the
// same every time.
export function byAllocation(lines, field, then) {
  const place = (sym) => { const i = FUNDS.indexOf(TRADED_AS[sym] || sym); return i < 0 ? FUNDS.length : i }
  return [...lines].sort((a, b) => (b[field] || 0) - (a[field] || 0)
    || (then ? (b[then] || 0) - (a[then] || 0) : 0)
    || place(a.sym) - place(b.sym)
    || String(a.sym).localeCompare(String(b.sym)))
}

// sliceStyle is the color of a holding's slice of the account or of a
// target. The funds that have a hue on the line charts wear it here too.
// The three momentum funds share one more: the sleeve holds one of them at
// a time, so the hue says "the momentum winner" and the name says which.
// The bond fund, the cash-like fund and cash itself are three grays of
// different lightness, and anything else held shares a fourth, so a slice
// is always named beside the ring or chart as well.
const SLICE = {
  SOXX: 'var(--slice-sleeve)', XLK: 'var(--slice-sleeve)', QUAL: 'var(--slice-sleeve)',
  TLT: 'var(--slice-tlt)', BOXX: 'var(--slice-boxx)', Cash: 'var(--slice-cash)',
}
export function sliceStyle(key) {
  return { color: COLOR[entityOf(key)] || SLICE[key] || 'var(--slice-other)' }
}
