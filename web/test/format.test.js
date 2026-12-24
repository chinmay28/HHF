import test from 'node:test'
import assert from 'node:assert/strict'
import * as f from '../src/format.js'

test('money', () => {
  assert.equal(f.money(1234.5), '$1,234.50')
  assert.equal(f.money(-20), '−$20.00')
  assert.equal(f.money(-0.001), '$0.00')
  assert.equal(f.money(undefined), '–')
  assert.equal(f.money0(148396.81), '$148,397')
  assert.equal(f.money0(-0.4), '$0')
  assert.equal(f.signedMoney(12), '+$12.00')
  assert.equal(f.signedMoney(-12), '−$12.00')
  assert.equal(f.signedMoney(0), '$0.00')
})

test('moneyCompact', () => {
  assert.equal(f.moneyCompact(950), '$950')
  assert.equal(f.moneyCompact(1500), '$1.5K')
  assert.equal(f.moneyCompact(12000), '$12K')
  assert.equal(f.moneyCompact(1500000), '$1.5M')
  assert.equal(f.moneyCompact(-25000), '−$25K')
})

test('percentages', () => {
  assert.equal(f.pct(0.1234), '12.34%')
  assert.equal(f.pct(-0.2), '−20.00%')
  assert.equal(f.pct(-0.00001), '0.00%')
  assert.equal(f.signedPct(0.05), '+5.00%')
  assert.equal(f.signedPct(-0.05, 1), '−5.0%')
  assert.equal(f.signedPct(0), '0.00%')
  assert.equal(f.points(45), '45%')
  assert.equal(f.points(37.951917239), '37.95%')
  assert.equal(f.points(0), '0%')
  assert.equal(f.points(-1.5), '−1.5%')
})

test('numbers', () => {
  assert.equal(f.num(128.6748, 4), '128.6748')
  assert.equal(f.num(1234567.891), '1,234,567.89')
  assert.equal(f.num(-0.001), '0')
  assert.equal(f.fixed(-1.55983, 4), '−1.5598')
  assert.equal(f.fixed(-0.01, 1), '0.0')
})

test('dates do not depend on the time zone', () => {
  assert.equal(f.date('2027-01-04'), 'Jan 4, 2027')
  assert.equal(f.shortDate('2026-12-31'), 'Dec 31')
  assert.equal(f.monthName('2026-11'), 'Nov 2026')
  assert.equal(f.date('soon'), '–')
  assert.equal(f.dayNumber('1970-01-02'), 1)
  assert.equal(f.fromDayNumber(f.dayNumber('2027-03-01')), '2027-03-01')
  assert.equal(f.daysBetween('2027-01-04', '2028-01-05'), 366)
  assert.equal(f.today(new Date(2026, 11, 22, 23, 59)), '2026-12-22')
})

test('humanDates', () => {
  assert.equal(
    f.humanDates('The 2027-09-30 month-end keeps CPIGuided. Nothing to trade at the 2027-10-01 open.'),
    'The Sep 30, 2027 month-end keeps CPIGuided. Nothing to trade at the Oct 1, 2027 open.',
  )
  assert.equal(f.humanDates('gap 10.8962 points'), 'gap 10.8962 points')
  assert.equal(f.humanDates(undefined), '')
})

test('weights', () => {
  assert.equal(f.weights({ VTI: 45, QQQ: 45, GLD: 5, TLT: 0, BOXX: 5 }), '45% VTI · 45% QQQ · 5% GLD · 5% BOXX')
  assert.equal(f.weights({ VTI: 4.5, QQQM: 63, QUAL: 22.5, GLDM: 5, BOXX: 5 }), '4.5% VTI · 63% QQQM · 22.5% QUAL · 5% GLDM · 5% BOXX')
  assert.equal(f.weights({}), '–')
})

test('parseNumber', () => {
  assert.equal(f.parseNumber(' $1,234.50 '), 1234.5)
  assert.equal(f.parseNumber('.5'), 0.5)
  assert.equal(f.parseNumber('-3'), -3)
  assert.equal(f.parseNumber(''), null)
  assert.equal(f.parseNumber('1e5'), null)
  assert.equal(f.parseNumber('12 shares'), null)
})
