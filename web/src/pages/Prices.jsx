import { useEffect, useMemo, useState } from 'react'
import { api, download } from '../api.js'
import { useApp, useLoad, useAction } from '../hooks.js'
import { Load, PageHead, Notice, Status, FileButton, Field } from '../ui/bits.jsx'
import { PRICE_FUNDS as FUNDS, REFERENCE_NOTE } from '../series.js'
import { money, num, date, monthName, fixed, parseNumber } from '../format.js'

const OPENS = ['VTI', 'QQQ', 'GLD'] // CPIGuided's paper account trades at these funds' opens
// What each fund's prices are for.
const USE = { QQQ: 'reference: signals only', GLD: 'reference: signals only', QQQM: 'traded: values the account', GLDM: 'traded: values the account', SOXX: 'momentum candidate', XLK: 'momentum candidate', QUAL: 'momentum candidate' }

const WHY = {
  week: 'the week’s last close',
  'month-end': 'the month’s last close',
  'month-open': 'the month’s first session',
  'ex-date': 'a distribution’s ex-date',
}

export default function Prices() {
  const { asOf, session } = useApp()
  const prices = useLoad('/api/prices')
  const overview = useLoad(`/api/overview?asOf=${asOf}`)
  const act = useAction()
  const models = overview.data && overview.data.models

  const fetchNow = () => act.run(async () => {
    const r = await api.post('/api/prices/fetch', { to: asOf })
    const failed = r.results.filter((x) => x.error)
    const changed = r.results.reduce((a, x) => a + (x.changed || 0), 0)
    if (failed.length === r.results.length) throw new Error(`No prices could be fetched: ${failed[0].error}`)
    const from = [...new Set(r.results.filter((x) => !x.error && x.source).map((x) => x.source))]
    return `Fetched ${date(r.from)} to ${date(r.to)}${from.length ? ` from ${from.join(' and ')}` : ''}: ${changed} price${changed === 1 ? '' : 's'} new or changed.`
      + (failed.length ? ` Could not fetch ${failed.map((x) => x.symbol).join(', ')}.` : '')
      + (r.cpi ? (r.cpi.error ? ` CPI could not be fetched: ${r.cpi.error}.` : r.cpi.changed ? ` CPI: ${r.cpi.changed} month${r.cpi.changed === 1 ? '' : 's'} added from ${r.cpi.source}.` : '') : '')
  })
  const importLog = (text) => act.run(async () => {
    const r = await api.upload('/api/observations/import', text)
    return `Imported the observation log: ${r.changed} value${r.changed === 1 ? '' : 's'} new or changed.`
  })
  const importPrices = (symbol) => (text) => act.run(async () => {
    const r = await api.upload(`/api/prices/import?symbol=${encodeURIComponent(symbol)}`, text)
    return `Imported ${r.changed} price${r.changed === 1 ? '' : 's'}.`
  })
  const save = (name, path) => () => act.run(async () => `Saved ${await download(path, name)}.`, { quiet: true })

  return (
    <>
      <PageHead title="Prices" sub="Closing prices value the account and drive the two models. The models need their five funds’ closes on the sessions their rules run on; the momentum ranking needs SOXX, XLK and QUAL too, for the 127 sessions to each quarter’s end.">
        {session.canFetch && <button type="button" onClick={fetchNow} disabled={act.busy}>{act.busy ? 'Working…' : 'Fetch latest prices'}</button>}
      </PageHead>
      <div className="stack">
        {models && <Needs m={models} />}
        <Status action={act} />
        <Load state={prices}>
          {(p) => (
            <>
              <SessionForm p={p} need={models && models.need} asOf={asOf} />
              <Recent p={p} />
              <div className="card stack">
                <div>
                  <h2>Import and export</h2>
                  <span className="sub">
                    The observation log is the tracker’s CSV: one row per session with the five closes, dividends, the three opens and CPI.
                    A price CSV needs date and close columns, and a symbol column unless the file is all one fund.
                  </span>
                </div>
                <div className="row">
                  <FileButton accept=".csv,text/csv" onText={importLog} disabled={act.busy}>Import observation log</FileButton>
                  <button type="button" className="plain" disabled={act.busy} onClick={save('hhf-observations.csv', `/api/observations/export?asOf=${asOf}`)}>Export observation log</button>
                </div>
                <PriceImport run={importPrices} busy={act.busy} />
                <div className="row">
                  <button type="button" className="plain" disabled={act.busy} onClick={save('hhf-prices.csv', '/api/prices/export')}>Export all prices</button>
                </div>
              </div>
              <Cpi cpi={p.cpi} />
            </>
          )}
        </Load>
      </div>
    </>
  )
}

function Needs({ m }) {
  const need = m.need
  if (m.halt) {
    return <Notice level="action">The models are run through {date(m.through)} and are waiting on {date(m.halt.date)}: {m.halt.reason}.</Notice>
  }
  if (!need) return null
  return (
    <Notice>
      The models are run through {date(m.through)}. Next session to record: <b>{date(need.date)}</b> ({need.why.map((w) => WHY[w] || w).join(' and ')})
      {need.opens ? ', with opening prices for VTI, QQQ and GLD' : ''}
      {need.cpiMonth && !need.cpiHave ? `, and the CPI level for ${monthName(need.cpiMonth)}` : ''}.
    </Notice>
  )
}

const emptyRow = () => ({ close: '', open: '', dividend: '' })

// SessionForm enters one session's prices at once: the five funds the
// models read, the two traded in place of QQQ and GLD, and the three the
// momentum sleeve ranks beside them.
function SessionForm({ p, need, asOf }) {
  const start = need && need.date <= asOf ? need.date : asOf
  const [when, setWhen] = useState(start)
  const [rows, setRows] = useState({})
  const act = useAction()

  // Show what is already on file for the chosen date.
  useEffect(() => {
    const next = {}
    for (const f of FUNDS) {
      const bar = (p.prices[f] || []).find((b) => b.date === when)
      next[f] = bar
        ? { close: String(bar.close), open: bar.open ? String(bar.open) : '', dividend: bar.dividend ? String(bar.dividend) : '' }
        : emptyRow()
    }
    setRows(next)
  }, [when, p.prices])

  const set = (f, patch) => setRows((r) => ({ ...r, [f]: { ...r[f], ...patch } }))
  const submit = (e) => {
    e.preventDefault()
    act.run(async () => {
      const bars = []
      for (const f of FUNDS) {
        const r = rows[f] || emptyRow()
        if (!r.close.trim() && !r.open.trim() && !r.dividend.trim()) continue
        const close = parseNumber(r.close)
        if (close === null || close <= 0) throw new Error(`Enter ${f}’s close.`)
        const bar = { symbol: f, date: when, close }
        for (const k of ['open', 'dividend']) {
          if (r[k].trim()) {
            const v = parseNumber(r[k])
            if (v === null || v < 0) throw new Error(`${f}’s ${k} is not a number.`)
            if (v > 0) bar[k] = v
          }
        }
        bars.push(bar)
      }
      if (!bars.length) throw new Error('Enter at least one close.')
      const r = await api.put('/api/prices', { bars })
      return `Saved ${date(when)}: ${r.changed} price${r.changed === 1 ? '' : 's'} new or changed.`
    })
  }

  return (
    <form className="card stack" onSubmit={submit}>
      <div>
        <h2>Enter a session</h2>
        <span className="sub">Opens are needed only on a month’s first session, and a dividend only on its ex-date (cash per share). {REFERENCE_NOTE} The models need the first five; QQQM and GLDM only value what you hold. SOXX, XLK and QUAL are ranked each quarter, dividends included, and one of them may be held.</span>
      </div>
      <div className="form">
        <Field label="Session date"><input type="date" value={when} max={asOf} onChange={(e) => e.target.value && setWhen(e.target.value)} /></Field>
      </div>
      <div className="scroll">
        <table className="entry">
          <thead><tr><th>Fund</th><th>Close</th><th>Open</th><th>Dividend per share</th></tr></thead>
          <tbody>
            {FUNDS.map((f) => {
              const r = rows[f] || emptyRow()
              return (
                <tr key={f}>
                  <td><b>{f}</b>{USE[f] && <div className="sub">{USE[f]}</div>}</td>
                  <td><input inputMode="decimal" aria-label={`${f} close`} value={r.close} onChange={(e) => set(f, { close: e.target.value })} /></td>
                  <td>{OPENS.includes(f)
                    ? <input inputMode="decimal" aria-label={`${f} open`} value={r.open} onChange={(e) => set(f, { open: e.target.value })} />
                    : <span className="muted">not used</span>}</td>
                  <td><input inputMode="decimal" aria-label={`${f} dividend per share`} value={r.dividend} onChange={(e) => set(f, { dividend: e.target.value })} /></td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
      <div className="row end"><button type="submit" disabled={act.busy}>Save prices</button></div>
      <Status action={act} />
    </form>
  )
}

// Recent lists the latest sessions on file, one row per date.
function Recent({ p }) {
  const [all, setAll] = useState(false)
  const act = useAction()
  const symbols = useMemo(() => [...FUNDS, ...Object.keys(p.prices).filter((s) => !FUNDS.includes(s)).sort()].filter((s) => (p.prices[s] || []).length), [p.prices])
  const byDate = useMemo(() => {
    const map = new Map()
    for (const s of symbols) for (const b of p.prices[s]) {
      if (!map.has(b.date)) map.set(b.date, {})
      map.get(b.date)[s] = b
    }
    return [...map.entries()].sort((a, b) => (a[0] < b[0] ? 1 : -1))
  }, [p.prices, symbols])
  if (!byDate.length) {
    return <div className="card empty"><h2>No prices on file</h2><p>Enter a session above, import a CSV, or fetch the latest prices.</p></div>
  }
  const shown = all ? byDate : byDate.slice(0, 12)
  const remove = (when, bars) => {
    if (!window.confirm(`Delete every price on file for ${date(when)}?`)) return
    act.run(async () => {
      for (const s of Object.keys(bars)) await api.del(`/api/prices/${encodeURIComponent(s)}/${when}`)
      return `Deleted ${date(when)}.`
    })
  }
  return (
    <div className="card stack">
      <div>
        <h2>On file</h2>
        <span className="sub">{byDate.length} sessions, {date(byDate[byDate.length - 1][0])} to {date(byDate[0][0])}. A small “o” marks an open on file, “d” a dividend.</span>
      </div>
      <Status action={act} />
      <div className="scroll" style={{ maxHeight: 460 }}>
        <table>
          <thead><tr><th>Session</th>{symbols.map((s) => <th key={s}>{s}</th>)}<th /></tr></thead>
          <tbody>
            {shown.map(([when, bars]) => (
              <tr key={when}>
                <td>{date(when)}</td>
                {symbols.map((s) => {
                  const b = bars[s]
                  return (
                    <td key={s} title={b ? [b.open ? `open ${money(b.open)}` : '', b.dividend ? `dividend ${num(b.dividend, 4)} a share` : ''].filter(Boolean).join(', ') : ''}>
                      {b ? <>{fixed(b.close, 2)}{(b.open || b.dividend) && <sup className="muted"> {b.open ? 'o' : ''}{b.dividend ? 'd' : ''}</sup>}</> : <span className="muted">–</span>}
                    </td>
                  )
                })}
                <td><button type="button" className="quiet" disabled={act.busy} onClick={() => remove(when, bars)}>Delete</button></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {byDate.length > 12 && (
        <div className="row"><button type="button" className="plain" onClick={() => setAll(!all)}>{all ? 'Show fewer' : `Show all ${byDate.length}`}</button></div>
      )}
    </div>
  )
}

function PriceImport({ run, busy }) {
  const [symbol, setSymbol] = useState('VTI')
  return (
    <div className="row">
      <label className="row" style={{ fontWeight: 450 }}>
        <span className="muted">One fund’s file is for</span>
        <input list="funds-all" value={symbol} onChange={(e) => setSymbol(e.target.value.toUpperCase())} style={{ width: 90 }} aria-label="Symbol for a price file without a symbol column" />
      </label>
      <FileButton accept=".csv,text/csv" onText={run(symbol)} disabled={busy || !symbol.trim()}>Import price CSV</FileButton>
      <datalist id="funds-all">{FUNDS.map((s) => <option key={s} value={s} />)}</datalist>
    </div>
  )
}

// Cpi keeps the monthly CPI-U index levels CPIGuided's inflation reading
// is worked out from.
function Cpi({ cpi }) {
  const months = Object.keys(cpi || {}).sort().reverse()
  const [month, setMonth] = useState('')
  const [level, setLevel] = useState('')
  const act = useAction()
  const submit = (e) => {
    e.preventDefault()
    act.run(async () => {
      if (!/^\d{4}-\d{2}$/.test(month)) throw new Error('Choose the month.')
      const v = parseNumber(level)
      if (v === null || v <= 0) throw new Error('Enter the index level, such as 336.040.')
      await api.put('/api/cpi', { month, level: v })
      setLevel('')
      return `Saved ${monthName(month)}.`
    })
  }
  const remove = (m) => {
    if (!window.confirm(`Remove the CPI level for ${monthName(m)}?`)) return
    act.run(async () => { await api.put('/api/cpi', { month: m, level: 0 }); return `Removed ${monthName(m)}.` })
  }
  const yoy = (m) => {
    const [y, mo] = m.split('-')
    const prior = cpi[`${Number(y) - 1}-${mo}`]
    return prior ? cpi[m] / prior - 1 : null
  }
  return (
    <div className="card stack">
      <div>
        <h2>Consumer prices (CPI-U)</h2>
        <span className="sub">
          The all-items index, not seasonally adjusted, as the Bureau of Labor Statistics publishes it each month. A month-end uses the previous month’s level against the level a year before it.
        </span>
      </div>
      <form className="form" onSubmit={submit}>
        <Field label="Month"><input type="month" value={month} onChange={(e) => setMonth(e.target.value)} /></Field>
        <Field label="Index level"><input inputMode="decimal" value={level} placeholder="336.040" onChange={(e) => setLevel(e.target.value)} /></Field>
        <span className="row"><button type="submit" disabled={act.busy}>Save</button></span>
      </form>
      <Status action={act} />
      <div className="scroll" style={{ maxHeight: 320 }}>
        <table>
          <thead><tr><th>Month</th><th>Index level</th><th>Change over a year</th><th /></tr></thead>
          <tbody>
            {months.map((m) => {
              const ch = yoy(m)
              return (
                <tr key={m}>
                  <td>{monthName(m)}</td>
                  <td>{fixed(cpi[m], 3)}</td>
                  <td>{ch === null ? <span className="muted">–</span> : `${fixed(ch * 100, 2)}%`}</td>
                  <td><button type="button" className="quiet" disabled={act.busy} onClick={() => remove(m)}>Remove</button></td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </div>
  )
}
