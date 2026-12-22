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
