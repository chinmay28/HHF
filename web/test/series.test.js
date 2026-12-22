import test from 'node:test'
import assert from 'node:assert/strict'
import { styles, sortSeries, rank, entityOf } from '../src/series.js'

test('an entity keeps its color whatever else is listed', () => {
  const a = styles(['account', 'CPIGuided', 'blend', 'mix-50-50'])
  const b = styles(['CPIGuided'])
  assert.equal(a.CPIGuided.color, b.CPIGuided.color)
  assert.equal(a.CPIGuided.dash, null)
})

test('series without a hue share gray and differ by dash', () => {
  const s = styles(['account', 'blend', 'SPY', 'mix-50-50'])
  assert.equal(s.blend.color, s.SPY.color)
  assert.notEqual(s.blend.dash, s.SPY.dash)
  assert.notEqual(s.SPY.dash, s['mix-50-50'].dash)
  assert.ok(s.blend.dash)
})

test('the backtest spelling maps to the same entity', () => {
  assert.equal(entityOf('cpiGuided'), 'CPIGuided')
  assert.equal(styles(['cpiGuided']).cpiGuided.color, styles(['CPIGuided']).CPIGuided.color)
})

test('drawing order is the validated order, gray last and stable', () => {
  const keys = ['blend', 'GLD', 'CPIGuided', 'twoGaps', 'account', 'WeeklyRatio', 'HHF2026']
  assert.deepEqual(
    sortSeries(keys.map((key) => ({ key }))).map((s) => s.key),
    ['account', 'HHF2026', 'WeeklyRatio', 'CPIGuided', 'GLD', 'blend', 'twoGaps'],
  )
  assert.ok(rank('vti') < rank('qqq'))
})
