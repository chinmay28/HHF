import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react'
import { api } from './api.js'

// AppContext carries what every page needs: the date being looked at, a
// counter that rises whenever something was saved (pages reload on it), and
// the session.
export const AppContext = createContext(null)
export const useApp = () => useContext(AppContext)

// useLoad fetches a path and refetches when the path or the app's change
// counter moves. While a reload is in flight the last answer stays, so the
// page holds its frame instead of flashing empty.
export function useLoad(path) {
  const { version } = useApp()
  const [state, setState] = useState({ data: null, error: null, loading: Boolean(path) })
  useEffect(() => {
    if (!path) return undefined
    let live = true
    setState((s) => ({ ...s, loading: true }))
    api.get(path).then(
      (data) => live && setState({ data, error: null, loading: false }),
      (err) => live && setState((s) => ({ data: s.data, error: err.message, loading: false })),
    )
    return () => { live = false }
  }, [path, version])
  return state
}

// useAction wraps something that saves: it tracks whether it is running,
// keeps the error or a short confirmation to show, and tells the app that
// data changed when it succeeds.
export function useAction() {
  const { changed } = useApp()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(null)
  const [done, setDone] = useState(null)
  const live = useRef(true)
  useEffect(() => () => { live.current = false }, [])
  const run = useCallback(async (fn, { quiet = false } = {}) => {
    setBusy(true)
    setError(null)
    setDone(null)
    try {
      const message = await fn()
      if (!quiet) changed()
      if (live.current && typeof message === 'string') setDone(message)
      return true
    } catch (err) {
      if (live.current) setError(err.message || String(err))
      return false
    } finally {
      if (live.current) setBusy(false)
    }
  }, [changed])
  return { busy, error, done, run, clear: () => { setError(null); setDone(null) } }
}

// How often an open page brings prices and CPI up to date by itself.
export const AUTO_FETCH_MS = 30 * 60 * 1000

// fetchDue says whether an automatic fetch should start: none is running,
// the page is in view, and none has been started in the last interval
// (lastAt is when the last one started, or null).
export function fetchDue({ lastAt, now, busy, hidden, every = AUTO_FETCH_MS }) {
  if (busy || hidden) return false
  return lastAt == null || now - lastAt >= every
}

// autoFetchNote words what an automatic fetch did, for the page's foot.
export function autoFetchNote(r, at) {
  const time = at.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
  const results = r.results || []
  const failed = results.filter((x) => x.error)
  const changed = results.reduce((a, x) => a + (x.changed || 0), 0) + ((r.cpi && r.cpi.changed) || 0)
  const from = [...new Set(results.filter((x) => !x.error && x.source).map((x) => x.source))]
  if (results.length && failed.length === results.length) return `Prices could not be fetched at ${time}: ${failed[0].error.split('\n').pop()}`
  let note = `Prices checked at ${time}`
  if (from.length) note += ` from ${from.join(' and ')}`
  note += changed ? `: ${changed} new or changed` : ': up to date'
  if (failed.length) note += `; could not fetch ${failed.map((x) => x.symbol).join(', ')}`
  if (r.cpi && r.cpi.error) note += '; CPI could not be fetched'
  return note + '.'
}

// useAutoFetch keeps the record's prices and CPI up to date while the page
// is open: once when it opens, then every half hour, and on coming back
// into view after longer than that. It asks only for sessions whose close
// is final, so a price in passing is never recorded as a close. Pages
// reload when something new arrived. It returns a short note on the last
// attempt, or null before the first.
export function useAutoFetch(enabled, changed) {
  const [note, setNote] = useState(null)
  const state = useRef({ lastAt: null, busy: false })
  useEffect(() => {
    if (!enabled) return undefined
    let live = true
    const st = state.current
    const tick = async () => {
      if (!fetchDue({ lastAt: st.lastAt, now: Date.now(), busy: st.busy, hidden: document.hidden })) return
      st.busy = true
      st.lastAt = Date.now()
      try {
        const r = await api.post('/api/prices/fetch', { settled: true })
        if (!live) return
        setNote(autoFetchNote(r, new Date()))
        const n = (r.results || []).reduce((a, x) => a + (x.changed || 0), 0) + ((r.cpi && r.cpi.changed) || 0)
        if (n > 0) changed()
      } catch (err) {
        if (live) setNote(`Prices could not be fetched: ${err.message}`)
      } finally {
        st.busy = false
      }
    }
    tick()
    // A minute's beat, so a laptop that slept catches up soon after waking.
    const timer = setInterval(tick, 60000)
    document.addEventListener('visibilitychange', tick)
    return () => { live = false; clearInterval(timer); document.removeEventListener('visibilitychange', tick) }
  }, [enabled, changed])
  return note
}
