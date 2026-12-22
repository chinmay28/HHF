import test from 'node:test'
import assert from 'node:assert/strict'
import { presets, fit, zoom, pan, domainOf, crop, cropAll, drawable, perYear } from '../src/charts/window.js'

const d = (iso) => Math.round(Date.parse(iso + 'T00:00:00Z') / 86400000)
const near = (a, b) => assert.ok(Math.abs(a - b) < 1e-9, `${a} is not ${b}`)

test('presets offered are those shorter than the data', () => {
  const keys = (lo, hi) => presets([d(lo), d(hi)]).map((p) => p.key)
  assert.deepEqual(keys('2026-12-22', '2026-12-30'), ['All'])
  assert.deepEqual(keys('2026-12-22', '2027-05-10'), ['1M', '3M', 'YTD', 'All'])
  assert.deepEqual(keys('2005-01-31', '2026-11-30'), ['1M', '3M', '6M', 'YTD', '1Y', '3Y', '5Y', '10Y', 'All'])
  const p = presets([d('2025-01-01'), d('2026-11-30')])
  assert.deepEqual(p.find((x) => x.key === 'YTD').win, [d('2026-01-01'), d('2026-11-30')])
  assert.deepEqual(p.find((x) => x.key === '1Y').win, [d('2025-11-30'), d('2026-11-30')])
  assert.equal(p.find((x) => x.key === 'All').win, null)
})

test('fit slides a window inside the data and knows the whole of it', () => {
  const dom = [100, 200]
  assert.deepEqual(fit([120, 150], dom), [120, 150])
  assert.deepEqual(fit([150, 120], dom), [120, 150]) // given backwards
  assert.deepEqual(fit([80, 110], dom), [100, 130])
  assert.deepEqual(fit([190, 230], dom), [160, 200])
  assert.equal(fit([100, 200], dom), null)
  assert.equal(fit([50, 400], dom), null)
  assert.equal(fit(null, dom), null)
  assert.deepEqual(fit([150, 150], dom), [150, 151]) // never empty
})

test('zoom and pan', () => {
  const dom = [0, 1000]
  assert.deepEqual(zoom(null, dom, 0.5), [500, 1000]) // from everything: the later half
  assert.deepEqual(zoom([400, 600], dom, 0.5), [450, 550])
  assert.deepEqual(zoom([400, 600], dom, 2), [300, 700])
  assert.deepEqual(zoom([900, 1000], dom, 2), [800, 1000]) // stays on the last day
  assert.equal(zoom([100, 900], dom, 2), null) // out to everything
  assert.deepEqual(pan([400, 600], dom, 0.5), [500, 700])
  assert.deepEqual(pan([400, 600], dom, -0.5), [300, 500])
  assert.deepEqual(pan([900, 1000], dom, 0.5), [900, 1000]) // stops at the end
  assert.deepEqual(pan([0, 100], dom, -0.5), [0, 100])
  assert.equal(pan(null, dom, 0.5), null)
})

test('domainOf', () => {
  assert.deepEqual(domainOf([{ points: [{ x: 5, y: 1 }, { x: 9, y: 1 }] }, { points: [] }, { points: [{ x: 3, y: 1 }, { x: 7, y: 1 }] }]), [3, 9])
  assert.equal(domainOf([{ points: [{ x: 5, y: 1 }] }]), null)
  assert.equal(domainOf([]), null)
})

test('crop restarts a return line at zero from the window edge', () => {
  // +0%, +10%, +21%, +33.1%: ten percent a step.
  const pts = [{ x: 0, y: 0 }, { x: 10, y: 0.1 }, { x: 20, y: 0.21 }, { x: 30, y: 0.331 }]
  const c = crop(pts, [10, 30], 'return')
  assert.deepEqual(c.points.map((p) => p.x), [10, 20, 30])
  near(c.points[0].y, 0); near(c.points[1].y, 0.1); near(c.points[2].y, 0.21)
  near(c.change, 0.21)
  // An edge between two points: the line begins at the edge, at the value
  // it held going in.
  const e = crop(pts, [15, 30], 'return')
  assert.deepEqual(e.points.map((p) => p.x), [15, 20, 30])
  near(e.points[0].y, 0); near(e.points[1].y, 0.1); near(e.change, 0.21)
  // A line that starts inside the window starts where it starts.
  const late = crop(pts.slice(2), [5, 30], 'return')
  assert.deepEqual(late.points.map((p) => p.x), [20, 30])
  near(late.points[0].y, 0); near(late.change, 0.1)
  // Nothing in the window.
  assert.deepEqual(crop(pts, [40, 50], 'return'), { points: [], change: null })
  // No window: untouched, and the change is the whole line's.
  const all = crop(pts, null, 'return')
  assert.equal(all.points, pts); near(all.change, 0.331)
})

test('crop restarts a growth line at the starting sum, or only cuts', () => {
  const pts = [{ x: 0, y: 10000 }, { x: 10, y: 20000 }, { x: 20, y: 30000 }]
  const g = crop(pts, [10, 20], 'growth', 10000)
  assert.deepEqual(g.points, [{ x: 10, y: 10000 }, { x: 20, y: 15000 }])
  near(g.change, 0.5)
  near(crop(pts, null, 'growth', 10000).change, 2)
  const cut = crop(pts, [5, 20])
  assert.deepEqual(cut.points, [{ x: 5, y: 10000 }, { x: 10, y: 20000 }, { x: 20, y: 30000 }])
  assert.equal(cut.change, null)
})

test('cropAll, drawable and perYear', () => {
  const series = [{ key: 'a', color: 'red', points: [{ x: 0, y: 0 }, { x: 10, y: 0.1 }, { x: 20, y: 0.21 }] }]
  const out = cropAll(series, [10, 20], 'return')
  assert.equal(out[0].key, 'a'); assert.equal(out[0].color, 'red'); assert.equal(out[0].points.length, 2)
  assert.equal(drawable(series, [10, 20]), true)
  assert.equal(drawable(series, [12, 18]), false) // one date: the edge
  assert.equal(drawable(series, [12, 20]), true) // the edge and a point
  assert.equal(drawable(series, null), true)
  near(perYear(0.21, [0, 730.5]), 0.1)
  assert.equal(perYear(0.21, [0, 200]), null)
  assert.equal(perYear(null, [0, 800]), null)
})
