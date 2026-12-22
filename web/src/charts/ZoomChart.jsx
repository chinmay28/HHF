import { useCallback, useMemo, useState } from 'react'
import LineChart from './LineChart.jsx'
import { presets, fit, zoom, pan, domainOf, cropAll, drawable } from './window.js'
import { fromDayNumber, dayNumber } from '../format.js'

// useChartWindow holds a chart's window for a caller that wants to read it
// (to head a table with it, or to give two charts the same one). null is
// the whole of the data.
export function useChartWindow() {
  return useState(null)
}

// ZoomChart is a LineChart with a window on its dates. Above the chart sit
// the ways to set it: buttons for the usual spans, two date fields for any
// other, and closer / wider / earlier / later. With a mouse, dragging
// across the chart picks the span dragged over, and a double click shows
// everything again.
//
//   rebase   'return' or 'growth': restart every line at the window's left
//            edge (see window.js). Without it the lines are only cut.
//   start    the sum a 'growth' line restarts at
//   window   [win, setWin] from useChartWindow, to share or read the
//            window; the chart keeps its own otherwise
//   domain   the span of dates to offer, when it should be wider than the
//            series now shown (so hiding a series never moves the window)
//   bar      false to leave the controls out (a second chart sharing a
//            window with the one above it)
//
// Every other property is LineChart's.
export default function ZoomChart({ series, rebase, start, window: shared, domain: given, bar = true, ...chart }) {
  const own = useState(null)
  const [win, setWin] = shared || own
  const domain = useMemo(() => given || domainOf(series), [given, series])
  const cut = useMemo(() => (domain ? cropAll(series, fit(win, domain), rebase, start) : series), [series, win, domain, rebase, start])

  // A window is taken only if it leaves something to draw.
  const set = useCallback((next) => {
    if (!domain) return
    const w = fit(next, domain)
    if (drawable(series, w)) setWin(w)
  }, [domain, series, setWin])

  if (!domain) return <LineChart series={series} {...chart} />
  const cur = fit(win, domain)
  return (
    <div className="zoom">
      {bar && <RangeBar domain={domain} win={cur} set={set} />}
      <LineChart series={cut} onSelect={set} onReset={() => setWin(null)} {...chart} />
    </div>
  )
}

// RangeBar is the row of window controls.
export function RangeBar({ domain, win, set }) {
  const [from, to] = win || domain
  const iso = fromDayNumber
  const same = (a, b) => (a === null || b === null ? a === b : a[0] === b[0] && a[1] === b[1])
  const typed = (which) => (e) => {
    const n = dayNumber(e.target.value)
    if (Number.isNaN(n)) return
    const next = which === 'from' ? [n, to] : [from, n]
    if (next[0] < next[1]) set([Math.max(domain[0], next[0]), Math.min(domain[1], next[1])])
  }
  return (
    <div className="rangebar" role="group" aria-label="Dates shown">
      <div className="chips">
        {presets(domain).map((p) => (
          <button key={p.key} type="button" className="chip" aria-pressed={same(fit(p.win, domain), win)} onClick={() => set(p.win)}>{p.label}</button>
        ))}
      </div>
      <div className="span">
        <label>From <input type="date" value={iso(from)} min={iso(domain[0])} max={iso(to - 1)} onChange={typed('from')} /></label>
        <label>To <input type="date" value={iso(to)} min={iso(from + 1)} max={iso(domain[1])} onChange={typed('to')} /></label>
      </div>
      <div className="steps-row">
        <button type="button" className="chip" onClick={() => set(pan(win, domain, -0.5))} disabled={!win || from <= domain[0]} aria-label="Earlier" title="Earlier">◀</button>
        <button type="button" className="chip" onClick={() => set(zoom(win, domain, 0.5))} aria-label="Zoom in" title="Zoom in">＋</button>
        <button type="button" className="chip" onClick={() => set(zoom(win, domain, 2))} disabled={!win} aria-label="Zoom out" title="Zoom out">－</button>
        <button type="button" className="chip" onClick={() => set(pan(win, domain, 0.5))} disabled={!win || to >= domain[1]} aria-label="Later" title="Later">▶</button>
      </div>
      <span className="sub hint">Drag across the chart to zoom; double-click for everything.</span>
    </div>
  )
}
