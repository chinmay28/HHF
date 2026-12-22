import test from 'node:test'
import assert from 'node:assert/strict'
import * as s from '../src/charts/scale.js'
import { dayNumber } from '../src/format.js'

test('linear and its inverse', () => {
  const x = s.linear(0, 10, 100, 200)
  assert.equal(x(5), 150)
  assert.equal(x.invert(150), 5)
  assert.equal(s.linear(3, 3, 0, 10)(3), 0) // a flat domain does not divide by zero
})

test('log puts equal ratios equal distances apart', () => {
  const y = s.log(10, 1000, 0, 200)
  assert.ok(Math.abs(y(100) - 100) < 1e-9)
})

test('niceTicks are round and cover the data', () => {
  const t = s.niceTicks(97.2, 133.8)
  assert.deepEqual(t.ticks, [90, 100, 110, 120, 130, 140])
  assert.equal(t.min, 90)
  assert.equal(t.max, 140)
  const flat = s.niceTicks(5, 5)
  assert.ok(flat.min < 5 && flat.max > 5)
  assert.deepEqual(s.niceTicks(-0.21, 0).ticks, [-0.25, -0.2, -0.15, -0.1, -0.05, 0])
})

test('logTicks', () => {
  assert.deepEqual(s.logTicks(8000, 300000), [10000, 20000, 50000, 100000, 200000])
})

test('dateTicks thin out as the span grows', () => {
  const year = s.dateTicks(dayNumber('2027-01-04'), dayNumber('2027-12-31'))
  assert.deepEqual(year.map((t) => t.label), ['Mar 2027', 'May', 'Jul', 'Sep', 'Nov'])
  const long = s.dateTicks(dayNumber('2005-01-31'), dayNumber('2026-11-30'))
  assert.deepEqual(long.map((t) => t.label), ['2010', '2015', '2020', '2025'])
  const short = s.dateTicks(dayNumber('2027-01-04'), dayNumber('2027-01-20'))
  assert.equal(short.length, 0) // no month start inside: the chart labels its ends
})

test('nearestIndex and valueAt', () => {
  assert.equal(s.nearestIndex([1, 5, 9], 6), 1)
  assert.equal(s.nearestIndex([1, 5, 9], 8), 2)
  assert.equal(s.nearestIndex([], 3), -1)
  const pts = [{ x: 2, y: 20 }, { x: 4, y: 40 }]
  assert.equal(s.valueAt(pts, 1), null)
  assert.equal(s.valueAt(pts, 3), 20)
  assert.equal(s.valueAt(pts, 9), 40)
})

test('labelsFit', () => {
  assert.equal(s.labelsFit([10, 30, 50]), true)
  assert.equal(s.labelsFit([10, 20, 50]), false)
})

test('arcPath', () => {
  // A quarter turn from twelve o'clock: out along the top, round to three
  // o'clock, in to the inner radius, and back.
  assert.equal(s.arcPath(50, 50, 40, 20, 0, 0.25),
    'M 50.00 10.00 A 40 40 0 0 1 90.00 50.00 L 70.00 50.00 A 20 20 0 0 0 50.00 30.00 Z')
  // More than half a turn takes the long way round.
  assert.match(s.arcPath(50, 50, 40, 20, 0, 0.75), /A 40 40 0 1 1 10\.00 50\.00/)
  // A whole ring is two half arcs per radius, not a zero-length arc.
  const ring = s.arcPath(50, 50, 40, 20, 0, 1)
  assert.equal((ring.match(/A 40 40/g) || []).length, 2)
  assert.equal((ring.match(/A 20 20/g) || []).length, 2)
  assert.ok(!ring.includes('NaN'))
})
