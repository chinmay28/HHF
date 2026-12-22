import test from 'node:test'
import assert from 'node:assert/strict'
import { fromReturns, fromValues, fromPoints, merged, yearsOf, yearTable } from '../src/monthly.js'

const near = (a, b) => assert.ok(Math.abs(a - b) < 1e-9, `${a} is not ${b}`)

test('fromReturns walks the months from the first', () => {
  const m = fromReturns('2025-11', [2.28, 0.93, 5, 0.24])
  assert.deepEqual([...m.keys()], ['2025-11', '2025-12', '2026-01', '2026-02'])
  near(m.get('2025-12'), 0.0093)
})

test('fromValues and fromPoints', () => {
  const v = fromValues(['2005-01', '2005-02'], [9561, 9725.45], 10000)
  near(v.get('2005-01'), -0.0439); near(v.get('2005-02'), 9725.45 / 9561 - 1)
  // A line that begins on December 22: December is the part of it since.
  const p = fromPoints([
    { date: '2026-12-22', value: 1.01 }, { date: '2026-12-31', value: 1.02 },
    { date: '2027-01-04', value: 1.0 }, { date: '2027-01-29', value: 1.071 },
  ])
  assert.deepEqual([...p.keys()], ['2026-12', '2027-01'])
  near(p.get('2026-12'), 0.02); near(p.get('2027-01'), 0.05)
  assert.equal(fromPoints([]).size, 0)
})

test('merged prefers the first column and adds what followed', () => {
  const sim = new Map([['2026-10', 0.01], ['2026-11', 0.02]])
  const live = new Map([['2026-11', 0.5], ['2026-12', 0.03]])
  const m = merged(sim, live)
  assert.equal(m.get('2026-11'), 0.02); assert.equal(m.get('2026-12'), 0.03); assert.equal(m.size, 3)
  assert.equal(merged(sim, null).size, 2)
})

test('yearTable lays a year out and compounds each column', () => {
  const cols = [
    { key: 'a', months: fromReturns('2025-11', [10, 10, 10, -50]) },
    { key: 'b', months: new Map([['2026-02', 0.04]]) },
    { key: 'c', months: new Map() },
  ]
  assert.deepEqual(yearsOf(cols), [2025, 2026])
  const t = yearTable(cols, 2026)
  assert.equal(t.rows.length, 12); assert.equal(t.rows[0].month, 'Jan'); assert.equal(t.rows[11].key, '2026-12')
  near(t.rows[0].cells[0], 0.1); assert.equal(t.rows[0].cells[1], null); near(t.rows[1].cells[1], 0.04)
  assert.equal(t.rows[2].cells[0], null)
  near(t.totals[0].value, 1.1 * 0.5 - 1); assert.equal(t.totals[0].count, 2)
  near(t.totals[1].value, 0.04); assert.equal(t.totals[1].count, 1)
  assert.deepEqual(t.totals[2], { value: null, count: 0 })
  near(yearTable(cols, 2025).totals[0].value, 0.21)
})
