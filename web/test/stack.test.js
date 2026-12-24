import test from 'node:test'
import assert from 'node:assert/strict'
import { layers, spans, runs, stocksOf, STACK } from '../src/charts/stack.js'

test('layers stack a target from the sleeve up and fill the whole', () => {
  const l = layers({ QQQM: 63, VTI: 4.5, QUAL: 22.5, GLDM: 5, BOXX: 5, TLT: 0 })
  assert.deepEqual(l.map((x) => x.fund), ['QUAL', 'VTI', 'QQQM', 'GLDM', 'BOXX'])
  assert.equal(l[0].from, 0)
  assert.equal(l[0].to, 22.5)
  assert.equal(l[l.length - 1].to, 100)
  // The guide's rounded rows can sum a tenth off; the layers still fill 100.
  const r = layers({ QQQM: 53.1, VTI: 3.8, SOXX: 19.0, GLDM: 24.1 })
  assert.ok(Math.abs(r[r.length - 1].to - 100) < 1e-9)
  assert.deepEqual(layers(null), [])
})

test('the stack never puts VTI beside GLDM or the sleeve beside QQQM', () => {
  const i = (f) => STACK.indexOf(f)
  assert.ok(i('QQQM') > i('VTI') && i('GLDM') > i('QQQM'))
  assert.ok(Math.max(i('SOXX'), i('XLK'), i('QUAL')) < i('VTI'))
})

test('stocksOf adds the five stock funds', () => {
  assert.equal(stocksOf({ QQQM: 63, VTI: 4.5, QUAL: 22.5, GLDM: 5, BOXX: 5 }), 90)
})

test('spans run each step to the next and the last to the end', () => {
  const steps = [{ date: 1, winner: 'QUAL' }, { date: 5, winner: 'QUAL' }, { date: 9, winner: 'SOXX' }]
  const s = spans(steps, (d) => d, 12)
  assert.deepEqual(s.map((x) => [x.from, x.to]), [[1, 5], [5, 9], [9, 12]])
  assert.deepEqual(runs(s, (x) => x.winner), [{ from: 1, to: 9, value: 'QUAL' }, { from: 9, to: 12, value: 'SOXX' }])
  // A last step dated at the end still has some width.
  assert.deepEqual(spans([{ date: 3 }], (d) => d, 3).map((x) => [x.from, x.to]), [[3, 4]])
})
