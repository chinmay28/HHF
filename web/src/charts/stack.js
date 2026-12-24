// The arithmetic behind the target-allocation chart: a target split into
// stacked layers, and a list of dated targets turned into the spans each
// one was in force for. Pure functions, so `node --test` can check them.

// STACK is the order funds are stacked in, from the bottom up: the stocks
// first (the momentum sleeve, then the two core funds), then gold, then
// the defense. It is also an order in which every pair of neighbouring
// hues stays distinguishable under color-vision deficiency in both themes
// (checked with the dataviz palette validator): VTI may not sit next to
// GLDM, nor the sleeve next to QQQM.
export const STACK = ['SOXX', 'XLK', 'QUAL', 'VTI', 'QQQM', 'GLDM', 'TLT', 'BOXX']

// SLEEVE are the funds only the momentum sleeve holds. At most one is in a
// target at a time, so the three share one hue and are told apart by name:
// in the band under the chart, the tooltip and the table.
export const SLEEVE = ['SOXX', 'XLK', 'QUAL']

export const STOCKS = ['SOXX', 'XLK', 'QUAL', 'VTI', 'QQQM']

// layers stacks a target, a map of fund to percent, into
// [{ fund, from, to }] in STACK order, leaving out what it does not hold.
// The layers are scaled to fill 0 to 100 even if the target, rounded for
// print, sums a tenth off.
export function layers(target) {
  const held = STACK.filter((f) => (target?.[f] || 0) > 0)
  const total = held.reduce((a, f) => a + target[f], 0)
  let at = 0
  return held.map((fund) => {
    const from = at
    at += (target[fund] / total) * 100
    return { fund, from, to: at, weight: target[fund] }
  })
}

// stocksOf is the share of a target in stock funds, in percent.
export function stocksOf(target) {
  return STOCKS.reduce((a, f) => a + (target?.[f] || 0), 0)
}

// spans turns dated steps, oldest first, into [{ from, to, step }] where
// from and to are x values: a step is in force from its own date to the
// next step's, and the last one to `end` (or a little beyond its own date
// if `end` is not after it, so that it can be seen).
export function spans(steps, x, end) {
  return steps.map((step, i) => {
    const from = x(step.date)
    const to = i + 1 < steps.length ? x(steps[i + 1].date) : Math.max(end ?? from, from + 1)
    return { from, to, step }
  })
}

// runs joins neighbouring spans that share a value of `key` (the winner,
// the model) into [{ from, to, value }], for the bands under the chart.
export function runs(list, key) {
  const out = []
  for (const s of list) {
    const value = key(s.step)
    const last = out[out.length - 1]
    if (last && last.value === value && last.to === s.from) last.to = s.to
    else out.push({ from: s.from, to: s.to, value })
  }
  return out
}
