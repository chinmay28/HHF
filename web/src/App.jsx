import { useCallback, useEffect, useMemo, useState } from 'react'
import { api, bridge, openGuide, setUnauthorizedHandler } from './api.js'
import { AppContext, useAutoFetch } from './hooks.js'
import { today } from './format.js'
import Dashboard from './pages/Dashboard.jsx'
import Trades from './pages/Trades.jsx'
import Compare from './pages/Compare.jsx'
import Tax from './pages/Tax.jsx'
import Strategy from './pages/Strategy.jsx'
import Prices from './pages/Prices.jsx'
import Settings from './pages/Settings.jsx'
import Login from './pages/Login.jsx'

const PAGES = [
  { id: '', label: 'Home', view: Dashboard },
  { id: 'trades', label: 'Trades', view: Trades },
  { id: 'compare', label: 'Compare', view: Compare },
  { id: 'tax', label: 'Tax', view: Tax },
  { id: 'strategy', label: 'Strategy', view: Strategy },
  { id: 'prices', label: 'Prices', view: Prices },
]
const SETTINGS = { id: 'settings', label: 'Settings', view: Settings }

// The server's alerts name the page that settles them; "rebalance" lives on
// the Strategy page.
export const pageHref = (page) => `#/${page === 'rebalance' ? 'strategy' : page || ''}`

const pageFromHash = () => window.location.hash.replace(/^#\/?/, '').split(/[/?]/)[0]

export default function App() {
  const [session, setSession] = useState(null)
  const [sessionError, setSessionError] = useState(null)
  const [page, setPage] = useState(pageFromHash)
  const [version, setVersion] = useState(0)
  // The date being looked at. Normally the viewer's own today; it can be
  // set back to see the account, the models and the tax picture as they
  // stood on an earlier date.
  const [asOf, setAsOf] = useState(today)

  const loadSession = useCallback(() => {
    api.get('/api/session').then(setSession, (err) => setSessionError(err.message))
  }, [])

  useEffect(() => {
    setUnauthorizedHandler(() => setSession((s) => (s ? { ...s, signedIn: false } : s)))
    loadSession()
    const onHash = () => { setPage(pageFromHash()); window.scrollTo(0, 0) }
    window.addEventListener('hashchange', onHash)
    return () => window.removeEventListener('hashchange', onHash)
  }, [loadSession])

  // Follow the calendar while the page stays open overnight, unless an
  // earlier date was chosen on purpose.
  useEffect(() => {
    let last = today()
    const tick = setInterval(() => {
      const now = today()
      if (now !== last) {
        setAsOf((cur) => (cur === last ? now : cur))
        last = now
      }
    }, 60000)
    return () => clearInterval(tick)
  }, [])

  const changed = useCallback(() => setVersion((v) => v + 1), [])
  const fetched = useAutoFetch(Boolean(session && session.signedIn && session.canFetch), changed)
  const ctx = useMemo(
    () => ({ asOf, version, changed, session, reloadSession: loadSession }),
    [asOf, version, changed, session, loadSession],
  )

  if (sessionError) return <Shell><p className="error" role="alert">{sessionError}</p></Shell>
  if (!session) return <Shell><p className="muted">Loading…</p></Shell>
  if (!session.signedIn) return <Shell><Login onDone={loadSession} /></Shell>

  const current = [...PAGES, SETTINGS].find((p) => p.id === page) || PAGES[0]
  const View = current.view
  const now = today()

  return (
    <AppContext.Provider value={ctx}>
      <header className="top">
        <div className="wrap">
          <div>
            <a className="wordmark" href="#/">HHF2026</a>
            <span>Portfolio tracker</span>
          </div>
          <div className="asof">
            <label htmlFor="asof"><span>As of</span></label>
            <input
              id="asof" type="date" value={asOf} max={now} aria-label="Show the account as of this date"
              onChange={(e) => e.target.value && setAsOf(e.target.value)}
            />
            {asOf !== now && <button type="button" onClick={() => setAsOf(now)}>Today</button>}
            {session.hasGuide && (
              <button type="button" className="guide-link" title="Open the HHF2026 investor guide (PDF)" onClick={() => openGuide().catch((err) => window.alert(err.message))}>Guide</button>
            )}
            <a href="#/settings" aria-label="Settings" aria-current={current.id === 'settings' ? 'page' : undefined} className="gear">
              <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <circle cx="12" cy="12" r="3.2" />
                <path d="M19.4 13.5a7.6 7.6 0 0 0 0-3l2-1.5-2-3.5-2.4 1a7.6 7.6 0 0 0-2.6-1.5L14 2.5h-4L9.6 5a7.6 7.6 0 0 0-2.6 1.5l-2.4-1-2 3.5 2 1.5a7.6 7.6 0 0 0 0 3l-2 1.5 2 3.5 2.4-1a7.6 7.6 0 0 0 2.6 1.5l.4 2.5h4l.4-2.5a7.6 7.6 0 0 0 2.6-1.5l2.4 1 2-3.5z" />
              </svg>
            </a>
          </div>
        </div>
      </header>
      <nav className="tabs" aria-label="Sections">
        <div className="wrap">
          {PAGES.map((p) => (
            <a key={p.id} href={`#/${p.id}`} aria-current={p.id === current.id ? 'page' : undefined}>{p.label}</a>
          ))}
        </div>
      </nav>
      <main>
        <View />
        <p className="sub foot">
          HHF2026 is a personal, rules-based strategy, not investment or tax advice. Model results are paper results.
          {fetched ? ` ${fetched}` : ''}
          {' '}hhf {session.version}{bridge() && bridge().appVersion ? ` · app ${bridge().appVersion()}` : ''}
        </p>
      </main>
    </AppContext.Provider>
  )
}

function Shell({ children }) {
  return (
    <>
      <header className="top"><div className="wrap"><div><span className="wordmark">HHF2026</span><span>Portfolio tracker</span></div></div></header>
      <main>{children}</main>
    </>
  )
}
