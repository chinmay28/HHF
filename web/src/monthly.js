// Monthly returns, for the table on the Compare page. A column is a Map
// from a month ("2026-11") to that month's return as a fraction. Pure
// functions, tested with node --test.

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

// fromReturns reads returns published in percent, one a month from `first`.
export function fromReturns(first, percents) {
  const out = new Map()
  let [y, m] = first.split('-').map(Number)
  for (const p of percents) {
    out.set(`${y}-${String(m).padStart(2, '0')}`, p / 100)
    if (++m > 12) { m = 1; y++ }
  }
  return out
}

// fromValues reads month-end values of a sum that began at `start` before
// the first month.
export function fromValues(months, values, start) {
  const out = new Map()
  let prev = start
  months.forEach((month, i) => {
    out.set(month, values[i] / prev - 1)
    prev = values[i]
  })
  return out
}

// fromPoints reads a daily line of { date, value } that began at `start`
// (1 for an index): each month's return is its last value over the last
// value of the month before, or over `start` in the line's first month.
// That first month is usually a part of one, and so is the last.
export function fromPoints(points, start = 1) {
  const last = new Map()
  for (const p of points) last.set(p.date.slice(0, 7), p.value)
  const out = new Map()
  let prev = start
  for (const [month, v] of last) {
    out.set(month, v / prev - 1)
    prev = v
  }
  return out
}

// merged joins a simulated history with what followed it: the first
// column wins where both have a month.
export function merged(first, then) {
  const out = new Map(then || [])
  for (const [k, v] of first || []) out.set(k, v)
  return out
}

// yearsOf lists the calendar years any of the columns has a month in.
export function yearsOf(columns) {
  const ys = new Set()
  for (const c of columns) for (const k of c.months.keys()) ys.add(Number(k.slice(0, 4)))
  return [...ys].sort((a, b) => a - b)
}

// yearTable lays one calendar year out: a row for each month with a cell
// per column (null where the column has nothing), and each column's total,
// which compounds the months it has. `count` is how many months that is.
export function yearTable(columns, year) {
  const rows = MONTHS.map((name, i) => {
    const key = `${year}-${String(i + 1).padStart(2, '0')}`
    return { month: name, key, cells: columns.map((c) => (c.months.has(key) ? c.months.get(key) : null)) }
  })
  const totals = columns.map((_, j) => {
    const have = rows.map((r) => r.cells[j]).filter((v) => v !== null)
    return { value: have.length ? have.reduce((a, v) => a * (1 + v), 1) - 1 : null, count: have.length }
  })
  return { rows, totals }
}
