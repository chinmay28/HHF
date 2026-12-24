import { useRef } from 'react'
import { readFile } from '../api.js'
import { signedMoney, signedPct } from '../format.js'

// Load shows a page section once its data is in: an error if the first
// fetch failed, a dimmed copy of the last answer while a reload runs.
export function Load({ state, children }) {
  if (state.data === null) {
    return state.error
      ? <p className="error" role="alert">{state.error}</p>
      : <p className="muted" aria-live="polite">Loading…</p>
  }
  return (
    <div className={state.loading ? 'stale stack' : 'stack'}>
      {state.error && <p className="error" role="alert">{state.error}</p>}
      {children(state.data)}
    </div>
  )
}

export function PageHead({ title, sub, children }) {
  return (
    <div className="page-head">
      <div>
        <h1>{title}</h1>
        {sub && <p>{sub}</p>}
      </div>
      {children && <div className="row">{children}</div>}
    </div>
  )
}

// Tile is one figure with its label. A figure that is a gain or loss says
// so with its sign as well as its color.
export function Tile({ label, value, note, tone }) {
  return (
    <div className="tile">
      <div className="label">{label}</div>
      <div className={`value ${tone || ''}`}>{value}</div>
      {note && <div className="note">{note}</div>}
    </div>
  )
}

export const toneOf = (v) => (v > 0.004999 ? 'up' : v < -0.004999 ? 'down' : '')

export function Gain({ value, percent, places = 2 }) {
  const tone = toneOf(percent === undefined ? value : percent)
  return <span className={`num ${tone}`}>{percent === undefined ? signedMoney(value) : signedPct(percent, places)}</span>
}

const ICON = { info: 'i', action: '!', warn: '!' }
const WORD = { info: 'Note', action: 'To do', warn: 'Warning' }

// Notice is one alert from the server. Its level is said in words for
// screen readers and shown by an icon, not by color alone.
export function Notice({ level = 'info', children, link }) {
  return (
    <div className={`notice ${level === 'info' ? '' : level}`}>
      <span className="icon" aria-hidden="true">{ICON[level] || 'i'}</span>
      <span className="grow"><span className="sr">{WORD[level] || 'Note'}: </span>{children}</span>
      {link}
    </div>
  )
}

// Status reports what a save did.
export function Status({ action }) {
  if (action.error) return <p className="error" role="alert">{action.error}</p>
  if (action.done) return <p className="notice" role="status">{action.done}</p>
  return null
}

// FileButton opens the file chooser and hands back the chosen file's text.
export function FileButton({ children, accept, onText, disabled, className = 'plain' }) {
  const input = useRef(null)
  const pick = async (e) => {
    const file = e.target.files && e.target.files[0]
    e.target.value = ''
    if (file) onText(await readFile(file), file.name)
  }
  return (
    <>
      <input ref={input} type="file" accept={accept} hidden onChange={pick} />
      <button type="button" className={className} disabled={disabled} onClick={() => input.current.click()}>{children}</button>
    </>
  )
}

// Field is a labelled control. `wide` takes the whole row of a form and
// `double` two columns, for a control whose text needs the room.
export function Field({ label, hint, children, wide, double }) {
  return (
    <label className={wide ? 'wide' : double ? 'double' : undefined}>
      {label}
      {children}
      {hint && <span className="hint">{hint}</span>}
    </label>
  )
}

// Key is the small colored stroke that says which series a row is.
export function Key({ color, dash }) {
  return <span className="linekey" style={{ borderColor: color, borderTopStyle: dash ? 'dashed' : 'solid' }} />
}
