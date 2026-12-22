// Scales and ticks for the charts. Pure functions, tested with node --test.

// linear maps [d0, d1] onto [r0, r1].
export function linear(d0, d1, r0, r1) {
  const span = d1 - d0 || 1
  const f = (v) => r0 + ((v - d0) / span) * (r1 - r0)
  f.invert = (px) => d0 + ((px - r0) / (r1 - r0 || 1)) * span
  return f
}

// log maps [d0, d1] (both above zero) onto [r0, r1] so that equal distances
// are equal percentage changes.
export function log(d0, d1, r0, r1) {
  const a = Math.log(d0), b = Math.log(d1)
  const span = b - a || 1
  return (v) => r0 + ((Math.log(v) - a) / span) * (r1 - r0)
}

// niceTicks picks about `count` round values covering [min, max], and
// returns them with the padded range they span.
export function niceTicks(min, max, count = 5) {
  if (!(max > min)) {
    const pad = Math.abs(min) * 0.05 || 1
    min -= pad
    max += pad
  }
  const raw = (max - min) / Math.max(1, count)
  const mag = 10 ** Math.floor(Math.log10(raw))
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= raw) || 10 * mag
  const lo = Math.floor(min / step + 1e-9) * step
  const hi = Math.ceil(max / step - 1e-9) * step
  const ticks = []
  for (let v = lo; v <= hi + step / 2; v += step) ticks.push(Math.abs(v) < step * 1e-9 ? 0 : Number(v.toPrecision(12)))
  return { ticks, min: lo, max: hi, step }
}

// logTicks picks 1-2-5 values inside [min, max].
export function logTicks(min, max) {
  const out = []
  for (let e = Math.floor(Math.log10(min)); e <= Math.ceil(Math.log10(max)); e++) {
    for (const m of [1, 2, 5]) {
      const v = m * 10 ** e
      if (v >= min && v <= max) out.push(v)
    }
  }
  return out
}

// dateTicks picks month starts between two day numbers: every month for a
// short span, thinning to quarters and years as it grows. Each tick is
// { x: dayNumber, label }.
export function dateTicks(d0, d1, maxTicks = 6) {
  const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
  const start = new Date(d0 * 86400000), end = new Date(d1 * 86400000)
  const months = (end.getUTCFullYear() - start.getUTCFullYear()) * 12 + end.getUTCMonth() - start.getUTCMonth()
  const every = [1, 2, 3, 6, 12, 24, 60, 120].find((n) => months / n <= maxTicks) || 240
  const out = []
  let y = start.getUTCFullYear(), m = start.getUTCMonth()
  // First month start on or after d0 that falls on the grid.
  for (let guard = 0; guard < 5000; guard++) {
    const x = Math.round(Date.UTC(y, m, 1) / 86400000)
    if (x > d1) break
    if (x >= d0 && (y * 12 + m) % every === 0) {
      const label = every >= 12 ? String(y) : m === 0 || out.length === 0 ? `${MONTHS[m]} ${y}` : MONTHS[m]
      out.push({ x, label })
    }
    if (++m === 12) { m = 0; y++ }
  }
  return out
}

// nearestIndex finds the index of the value in a sorted list closest to x.
export function nearestIndex(xs, x) {
  if (!xs.length) return -1
  let lo = 0, hi = xs.length - 1
  while (hi - lo > 1) {
    const mid = (lo + hi) >> 1
    if (xs[mid] < x) lo = mid
    else hi = mid
  }
  return Math.abs(xs[lo] - x) <= Math.abs(xs[hi] - x) ? lo : hi
}

// valueAt reads a series (sorted {x, y} points) at or before x: the last
// value known by then, or null if the series has not started.
export function valueAt(points, x) {
  let lo = 0, hi = points.length - 1, at = -1
  while (lo <= hi) {
    const mid = (lo + hi) >> 1
    if (points[mid].x <= x) { at = mid; lo = mid + 1 } else hi = mid - 1
  }
  return at < 0 ? null : points[at].y
}

// spreadLabels decides whether end labels at the given y positions can be
// drawn without touching: true if every neighbouring pair is at least `gap`
// apart.
export function labelsFit(ys, gap = 15) {
  const sorted = [...ys].sort((a, b) => a - b)
  return sorted.every((y, i) => i === 0 || y - sorted[i - 1] >= gap)
}

// arcPath is the SVG path of a ring segment centered on (cx, cy) between
// two radii, from fraction a to fraction b of a full turn, clockwise from
// twelve o'clock. A whole ring (b - a >= 1) is drawn as two halves, since
// an arc cannot end where it starts.
export function arcPath(cx, cy, outer, inner, a, b) {
  const pt = (radius, f) => {
    const t = 2 * Math.PI * f
    return `${(cx + radius * Math.sin(t)).toFixed(2)} ${(cy - radius * Math.cos(t)).toFixed(2)}`
  }
  if (b - a >= 1 - 1e-9) {
    const half = (radius, sweep) => `A ${radius} ${radius} 0 1 ${sweep} ${pt(radius, 0.5)} A ${radius} ${radius} 0 1 ${sweep} ${pt(radius, 0)}`
    return `M ${pt(outer, 0)} ${half(outer, 1)} Z M ${pt(inner, 0)} ${half(inner, 0)} Z`
  }
  const large = b - a > 0.5 ? 1 : 0
  return `M ${pt(outer, a)} A ${outer} ${outer} 0 ${large} 1 ${pt(outer, b)} L ${pt(inner, b)} A ${inner} ${inner} 0 ${large} 0 ${pt(inner, a)} Z`
}
