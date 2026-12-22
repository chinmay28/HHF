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

test('the equal-weight paper portfolios are their own gray series', () => {
  // They are not the strategy or the model as invested, so they do not
  // borrow those hues; the label and dash tell them apart.
  const s = styles(['HHF2026', 'Original', 'CPIGuided', 'CPIGuided-equal'])
  assert.notEqual(s.Original.color, s.HHF2026.color)
  assert.equal(s.Original.color, s['CPIGuided-equal'].color)
  assert.notEqual(s.Original.dash, s['CPIGuided-equal'].dash)
  assert.deepEqual(
    sortSeries(['Original', 'CPIGuided', 'CPIGuided-equal', 'HHF2026'].map((key) => ({ key }))).map((x) => x.key),
    ['HHF2026', 'CPIGuided', 'Original', 'CPIGuided-equal'],
  )
})

test('slices of the account', async () => {
  const { sliceStyle } = await import('../src/series.js')
  // The three funds with a hue keep it; the rest are grays told apart by
  // their labels, and anything unknown shares one.
  assert.equal(sliceStyle('VTI').color, 'var(--s-vti)')
  assert.equal(sliceStyle('GLD').color, 'var(--s-gld)')
  const grays = ['TLT', 'BOXX', 'Cash'].map((k) => sliceStyle(k).color)
  assert.equal(new Set(grays).size, 3)
  assert.ok(grays.every((c) => c.startsWith('var(--slice-')))
  assert.equal(sliceStyle('SPY').color, sliceStyle('IWM').color)
})
