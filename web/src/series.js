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

export const ORDER = ['account', 'HHF2026', 'WeeklyRatio', 'CPIGuided', 'VTI', 'QQQ', 'GLD']

const COLOR = {
  account: 'var(--s-account)',
  HHF2026: 'var(--s-hhf)',
  WeeklyRatio: 'var(--s-weekly)',
  CPIGuided: 'var(--s-cpi)',
  VTI: 'var(--s-vti)',
  QQQ: 'var(--s-qqq)',
  GLD: 'var(--s-gld)',
}

// The backtest names the same entities in its own spelling.
const ALIAS = { hhf2026: 'HHF2026', cpiGuided: 'CPIGuided', weeklyRatio: 'WeeklyRatio', vti: 'VTI', qqq: 'QQQ' }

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

export const FUNDS = ['VTI', 'QQQ', 'GLD', 'TLT', 'BOXX']

// sliceStyle is the color of a holding's slice of the account. The funds
// that have a hue on the line charts wear it here too. The bond fund, the
// cash-like fund and cash itself are three grays of different lightness,
// and anything else held shares a fourth: there is no eighth hue, so a
// slice is always named beside the ring as well.
const SLICE = { TLT: 'var(--slice-tlt)', BOXX: 'var(--slice-boxx)', Cash: 'var(--slice-cash)' }
export function sliceStyle(key) {
  return { color: COLOR[key] || SLICE[key] || 'var(--slice-other)' }
}
