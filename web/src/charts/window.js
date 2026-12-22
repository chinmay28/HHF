// A chart's window: the span of dates it shows, as [from, to] in day
// numbers, inside the domain its data covers. Pure functions, tested with
// node --test.

import { valueAt } from './scale.js'

const DAY = 86400000

// presets are the windows offered as buttons: those shorter than the data,
// each ending at the data's last day, and the whole of it.
export function presets([lo, hi]) {
  const out = []
  const back = (key, days) => { if (hi - days > lo) out.push({ key, label: key, win: [hi - days, hi] }) }
  back('1M', 30)
  back('3M', 91)
  back('6M', 182)
  const jan1 = Math.round(Date.UTC(new Date(hi * DAY).getUTCFullYear(), 0, 1) / DAY)
  if (jan1 > lo && jan1 < hi) out.push({ key: 'YTD', label: 'YTD', win: [jan1, hi] })
  back('1Y', 365)
  back('3Y', 1096)
  back('5Y', 1826)
  back('10Y', 3652)
  out.push({ key: 'All', label: 'All', win: null })
  return out
}

// fit keeps a window's length where it can and slides it inside the
// domain. A window as long as the domain, or longer, is the whole domain:
// null. So is no window.
export function fit(win, [lo, hi]) {
  if (!win) return null
  let [a, b] = win[0] <= win[1] ? win : [win[1], win[0]]
  if (!(b - a >= 1)) b = a + 1
  if (b - a >= hi - lo) return null
  if (a < lo) { b += lo - a; a = lo }
  if (b > hi) { a -= b - hi; b = hi }
  return [Math.round(a), Math.round(b)]
}

// zoom scales a window about its middle: a factor below one looks closer,
// above one wider. A window that touches the data's last day keeps
// touching it, so "the last three months" grows into "the last six".
export function zoom(win, domain, factor) {
  const [a, b] = win || domain
  const span = Math.max(2, (b - a) * factor)
  if (b >= domain[1]) return fit([b - span, b], domain)
  const mid = (a + b) / 2
  return fit([mid - span / 2, mid + span / 2], domain)
}

// pan slides a window by a fraction of its own length; it stops at the
// domain's ends.
export function pan(win, domain, fraction) {
  if (!win) return null
  const step = Math.sign(fraction) * Math.max(1, Math.round((win[1] - win[0]) * Math.abs(fraction)))
  return fit([win[0] + step, win[1] + step], domain)
}

// domainOf is the span of dates a list of series covers, or null.
export function domainOf(series) {
  let lo = Infinity, hi = -Infinity
  for (const s of series) {
    if (!s.points.length) continue
    lo = Math.min(lo, s.points[0].x)
    hi = Math.max(hi, s.points[s.points.length - 1].x)
  }
  return lo < hi ? [lo, hi] : null
}

// REBASE says how a line restarts at a window's left edge. 'return' is for
// lines whose y is a gain since some start (0.25 for +25%): each restarts
// at zero. 'growth' is for lines whose y is the worth of a sum invested:
// each restarts at `start` dollars. Without a mode a line is only cut.
const REBASE = {
  return: (y, base) => (1 + y) / (1 + base) - 1,
  growth: (y, base, start) => (y / base) * start,
}

// crop cuts one line to a window. The line's value going into the window
// (its last at or before `from`, else its first inside) is the base. With
// a rebase mode every value is restated against that base, and a line that
// was already running begins exactly at the window's edge.
//
// It returns { points, change }: change is the line's gain across the
// window as a fraction, or null if the line has nothing in it.
export function crop(points, win, mode, start = 10000) {
  if (!win) {
    const first = points[0], last = points[points.length - 1]
    const whole = !first ? null : mode === 'return' ? last.y : mode === 'growth' ? last.y / start - 1 : null
    return { points, change: whole }
  }
  const [from, to] = win
  const inside = points.filter((p) => p.x >= from && p.x <= to)
  if (!inside.length) return { points: [], change: null }
  const before = valueAt(points, from)
  const base = before ?? inside[0].y
  const f = REBASE[mode]
  const lead = before !== null && inside[0].x > from ? [{ x: from, y: before }] : []
  const cut = [...lead, ...inside]
  const out = f ? cut.map((p) => ({ x: p.x, y: f(p.y, base, start) })) : cut
  const end = inside[inside.length - 1].y
  const change = mode === 'return' ? (1 + end) / (1 + base) - 1 : mode === 'growth' ? end / base - 1 : null
  return { points: out, change }
}

// cropAll cuts every series to a window, keeping each one's other fields
// and adding its change.
export function cropAll(series, win, mode, start) {
  return series.map((s) => ({ ...s, ...crop(s.points, win, mode, start) }))
}

// drawable says whether a window leaves a chart something to draw: two or
// more distinct dates among its series.
export function drawable(series, win) {
  const xs = new Set()
  for (const s of series) for (const p of crop(s.points, win).points) xs.add(p.x)
  return xs.size >= 2
}

// perYear turns a gain across a window into a yearly rate, for windows of
// a year or more; shorter ones have none worth quoting (null).
export function perYear(change, win) {
  const years = (win[1] - win[0]) / 365.25
  if (change === null || years < 1 || change <= -1) return null
  return (1 + change) ** (1 / years) - 1
}
