// Formatting for money, percentages and dates. Pure functions, no DOM, so
// they can be tested with `node --test`.

const usd = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' })
const usd0 = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 0 })

const isNum = (v) => typeof v === 'number' && Number.isFinite(v)

// money writes dollars and cents: $1,234.50, and −$20.00 with a real minus.
export function money(v) {
  if (!isNum(v)) return '–'
  const s = usd.format(Math.abs(v))
  return v < -0.004999 ? '−' + s : s
}

// money0 drops the cents, for large figures.
export function money0(v) {
  if (!isNum(v)) return '–'
  const s = usd0.format(Math.abs(v))
  return Math.round(v) < 0 ? '−' + s : s
}

// signedMoney always shows the direction: +$12.00 or −$12.00.
export function signedMoney(v) {
  if (!isNum(v)) return '–'
  return (v > 0.004999 ? '+' : '') + money(v)
}

// moneyCompact is for axis ticks: $950, $12K, $1.5M.
export function moneyCompact(v) {
  if (!isNum(v)) return '–'
  const a = Math.abs(v)
  const sign = v < 0 ? '−' : ''
  if (a >= 1e6) return sign + '$' + trim(a / 1e6, a >= 1e7 ? 0 : 1) + 'M'
  if (a >= 1e4) return sign + '$' + trim(a / 1e3, 0) + 'K'
  if (a >= 1e3) return sign + '$' + trim(a / 1e3, 1) + 'K'
  return sign + '$' + trim(a, 0)
}

function trim(v, places) {
  return v.toFixed(places).replace(/\.0+$/, '')
}

// pct writes a fraction as a percentage: 0.1234 → 12.34%.
export function pct(v, places = 2) {
  if (!isNum(v)) return '–'
  const s = Math.abs(v * 100).toFixed(places) + '%'
  return v * 100 <= -0.5 * 10 ** -places ? '−' + s : s
}

// signedPct always shows the direction.
export function signedPct(v, places = 2) {
  if (!isNum(v)) return '–'
  return (v * 100 >= 0.5 * 10 ** -places ? '+' : '') + pct(v, places)
}

// points writes a number already in percent: 45 → 45%, 37.9519 → 37.95%.
export function points(v, places = 2) {
  if (!isNum(v)) return '–'
  const s = Math.abs(v).toFixed(places).replace(/\.?0+$/, '')
  return (v < 0 && Number(s) !== 0 ? '−' : '') + s + '%'
}

// num writes a plain number with up to `places` decimals and thousands
// separators: shares, prices, ratios.
export function num(v, places = 2) {
  if (!isNum(v)) return '–'
  const s = new Intl.NumberFormat('en-US', { maximumFractionDigits: places }).format(Math.abs(v))
  return (v < 0 && s !== '0' ? '−' : '') + s
}

// fixed writes a number with exactly `places` decimals. A value that rounds
// to zero has no sign.
export function fixed(v, places) {
  if (!isNum(v)) return '–'
  const s = Math.abs(v).toFixed(places)
  return (v < 0 && Number(s) !== 0 ? '−' : '') + s
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

// parts splits YYYY-MM-DD without going through a Date, which would bring
// the viewer's time zone into it.
function parts(iso) {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso || '')
  return m ? [Number(m[1]), Number(m[2]), Number(m[3])] : null
}

// date writes 2027-01-04 as Jan 4, 2027.
export function date(iso) {
  const p = parts(iso)
  return p ? `${MONTHS[p[1] - 1]} ${p[2]}, ${p[0]}` : '–'
}

// humanDates rewrites every YYYY-MM-DD inside a sentence the way date()
// writes it. The server's alerts carry their dates in that form.
export function humanDates(text) {
  return String(text ?? '').replace(/\b\d{4}-\d{2}-\d{2}\b/g, (iso) => date(iso))
}

// shortDate leaves the year off: Jan 4.
export function shortDate(iso) {
  const p = parts(iso)
  return p ? `${MONTHS[p[1] - 1]} ${p[2]}` : '–'
}

// monthName writes 2026-11 as Nov 2026.
export function monthName(key) {
  const m = /^(\d{4})-(\d{2})/.exec(key || '')
  return m ? `${MONTHS[Number(m[2]) - 1]} ${m[1]}` : '–'
}

// dayNumber counts days since 1970-01-01, the x value charts plot dates at.
export function dayNumber(iso) {
  const p = parts(iso)
  return p ? Math.round(Date.UTC(p[0], p[1] - 1, p[2]) / 86400000) : NaN
}

export function fromDayNumber(n) {
  return new Date(n * 86400000).toISOString().slice(0, 10)
}

// today is the viewer's own calendar date. The server is asked about this
// date, so a phone and a server in different time zones agree on "today".
export function today(now = new Date()) {
  const y = now.getFullYear()
  const m = String(now.getMonth() + 1).padStart(2, '0')
  const d = String(now.getDate()).padStart(2, '0')
  return `${y}-${m}-${d}`
}

// daysBetween counts calendar days from one date to another.
export function daysBetween(from, to) {
  return dayNumber(to) - dayNumber(from)
}

// weights writes a target the way it is read out: 4.5% VTI · 63% QQQM ·
// 22.5% QUAL · 5% GLDM for a ticket, 45% VTI · 45% QQQ · 5% GLD for a
// model's own target, which is in the reference funds.
export function weights(w, order = ['VTI', 'QQQM', 'QQQ', 'SOXX', 'XLK', 'QUAL', 'GLDM', 'GLD', 'TLT', 'BOXX']) {
  if (!w) return '–'
  const out = order.filter((f) => w[f] > 0).map((f) => `${points(w[f])} ${f}`)
  return out.length ? out.join(' · ') : '–'
}

// parseNumber reads what someone types into a number field: commas, a
// dollar sign and surrounding spaces are fine. Returns null for anything
// that is not a number.
export function parseNumber(text) {
  const s = String(text ?? '').replace(/[$,\s]/g, '')
  if (s === '' || !/^-?(\d+\.?\d*|\.\d+)$/.test(s)) return null
  return Number(s)
}
