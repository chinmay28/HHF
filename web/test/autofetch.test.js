import test from 'node:test'
import assert from 'node:assert/strict'
import { fetchDue, autoFetchNote, AUTO_FETCH_MS } from '../src/hooks.js'

test('an automatic fetch is due on opening and every half hour in view', () => {
  const t0 = 1_800_000_000_000
  assert.equal(AUTO_FETCH_MS, 30 * 60 * 1000)
  assert.equal(fetchDue({ lastAt: null, now: t0, busy: false, hidden: false }), true)
  assert.equal(fetchDue({ lastAt: t0, now: t0 + AUTO_FETCH_MS - 1, busy: false, hidden: false }), false)
  assert.equal(fetchDue({ lastAt: t0, now: t0 + AUTO_FETCH_MS, busy: false, hidden: false }), true)
  // Not while one is running, and not while the page is out of view; it
  // catches up when the page is looked at again.
  assert.equal(fetchDue({ lastAt: null, now: t0, busy: true, hidden: false }), false)
  assert.equal(fetchDue({ lastAt: t0, now: t0 + 3 * AUTO_FETCH_MS, busy: false, hidden: true }), false)
  assert.equal(fetchDue({ lastAt: t0, now: t0 + 3 * AUTO_FETCH_MS, busy: false, hidden: false }), true)
})

test('the note on an automatic fetch', () => {
  const at = new Date(2026, 11, 22, 14, 30)
  const time = at.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
  assert.equal(autoFetchNote({ results: [], current: true }, at), `Prices checked at ${time}: up to date.`)
  assert.equal(
    autoFetchNote({ results: [{ symbol: 'VTI', changed: 2, source: 'Tickers at 127.0.0.1:8797' }, { symbol: 'GLD', changed: 1, source: 'Yahoo Finance' }], cpi: { changed: 1, source: 'x' } }, at),
    `Prices checked at ${time} from Tickers at 127.0.0.1:8797 and Yahoo Finance: 4 new or changed.`,
  )
  assert.equal(
    autoFetchNote({ results: [{ symbol: 'VTI', changed: 0, source: 'Yahoo Finance' }, { symbol: 'QQQ', changed: 0, error: 'rate limited' }], cpi: { changed: 0, error: 'refused' } }, at),
    `Prices checked at ${time} from Yahoo Finance: up to date; could not fetch QQQ; CPI could not be fetched.`,
  )
  // When nothing answered, the last source's reason is shown.
  assert.equal(
    autoFetchNote({ results: [{ symbol: 'VTI', changed: 0, error: 'Tickers has nothing for VTI\nYahoo refused' }] }, at),
    `Prices could not be fetched at ${time}: Yahoo refused`,
  )
})
