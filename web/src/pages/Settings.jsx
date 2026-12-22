import { useEffect, useState } from 'react'
import { api, bridge, download, openGuide } from '../api.js'
import { useApp, useLoad, useAction } from '../hooks.js'
import { Load, PageHead, Status, FileButton, Field } from '../ui/bits.jsx'
import { METHOD_NAMES } from '../ui/SaleOptions.jsx'
import { parseNumber, today } from '../format.js'

const RATES = [
  ['ordinary', 'Ordinary income and short-term gains'],
  ['longTerm', 'Long-term gains and qualified dividends'],
  ['collectibles', 'Long-term gains on gold (collectibles)'],
  ['niit', 'Net investment income tax'],
  ['state', 'State income tax'],
]

// toForm turns the stored settings into text fields; rates are shown as
// percentages.
const toForm = (s) => ({
  ...Object.fromEntries(RATES.map(([k]) => [k, String(Number((s.tax[k] * 100).toFixed(4)))])),
  lossLimit: String(s.tax.lossLimit), carryShort: String(s.tax.carryShort), carryLong: String(s.tax.carryLong),
  collectibleSymbols: (s.tax.collectibleSymbols || []).join(', '),
  qualifiedSymbols: (s.tax.qualifiedSymbols || []).join(', '),
  lotMethod: s.lotMethod, washSales: s.washSales, reserve: String(s.reserve),
  benchmarks: (s.benchmarks || []).join(', '),
})

const symbols = (text) => text.split(/[\s,]+/).map((x) => x.trim().toUpperCase()).filter(Boolean)

function fromForm(f) {
  const n = (text, name, max) => {
    const v = parseNumber(text)
    if (v === null || v < 0 || (max !== undefined && v > max)) throw new Error(`${name} is not a usable number.`)
    return v
  }
  const tax = {
    lossLimit: n(f.lossLimit, 'The loss limit'), carryShort: n(f.carryShort, 'The short-term carryover'), carryLong: n(f.carryLong, 'The long-term carryover'),
    collectibleSymbols: symbols(f.collectibleSymbols), qualifiedSymbols: symbols(f.qualifiedSymbols),
  }
  for (const [k, label] of RATES) tax[k] = n(f[k], label, 100) / 100
  return { tax, lotMethod: f.lotMethod, washSales: f.washSales, reserve: n(f.reserve, 'The cash reserve'), benchmarks: symbols(f.benchmarks) }
}

export default function Settings() {
  const { session, reloadSession } = useApp()
  const state = useLoad('/api/settings')
  const other = useAction()
  const android = bridge()

  const backup = () => other.run(async () => `Saved ${await download('/api/backup', 'hhf-backup.json', `hhf-backup-${today()}.json`)}.`, { quiet: true })
  const restore = (text, name) => {
    if (!window.confirm(`Replace everything in this app with the contents of ${name}? Download a backup first if you may want the current data back.`)) return
    other.run(async () => {
      try { JSON.parse(text) } catch { throw new Error('That file is not a backup: it is not JSON.') }
      await api.upload('/api/restore', text, 'application/json')
      return 'Restored from the backup.'
    })
  }
  const signOut = () => other.run(async () => { await api.post('/api/logout'); reloadSession() }, { quiet: true })

  return (
    <>
      <PageHead title="Settings" />
      <div className="stack">
        <Load state={state}>{(s) => <SettingsForm s={s} />}</Load>

        <div className="card stack">
          <div>
            <h2>Backup</h2>
            <span className="sub">One file holds everything: transactions, prices, CPI and settings. Keep a copy somewhere other than this device.</span>
          </div>
          <div className="row">
            <button type="button" onClick={backup} disabled={other.busy}>Download backup</button>
            <FileButton accept=".json,application/json" onText={restore} disabled={other.busy}>Restore from a backup…</FileButton>
          </div>
          <Status action={other} />
        </div>

        <div className="card stack">
          <h2>About</h2>
          <dl className="facts">
            <dt>Server</dt><dd>hhf {session.version}</dd>
            {android && android.appVersion && <><dt>Android app</dt><dd>{android.appVersion()}</dd></>}
            <dt>Price fetching</dt><dd>{session.canFetch ? 'On' : 'Off on this server'}</dd>
          </dl>
          <div className="row">
            {session.hasGuide && <button type="button" className="plain" onClick={() => other.run(openGuide, { quiet: true })}>Open the investor guide (PDF)</button>}
            {android && android.openSettings && <button type="button" className="plain" onClick={() => android.openSettings()}>App and server settings</button>}
            {session.passwordRequired && !android && <button type="button" className="plain" onClick={signOut}>Sign out</button>}
          </div>
        </div>
      </div>
    </>
  )
}

function SettingsForm({ s }) {
  const [f, setF] = useState(() => toForm(s))
  const act = useAction()
  useEffect(() => { setF(toForm(s)) }, [s])
  const set = (patch) => setF((cur) => ({ ...cur, ...patch }))
  const submit = (e) => {
    e.preventDefault()
    act.run(async () => { await api.put('/api/settings', fromForm(f)); return 'Saved.' })
  }
  const text = (key, label, hint, props = {}) => (
    <Field label={label} hint={hint}>
      <input inputMode="decimal" value={f[key]} onChange={(e) => set({ [key]: e.target.value })} {...props} />
    </Field>
  )
  return (
    <form className="stack" onSubmit={submit}>
      <div className="card stack">
        <div>
          <h2>Tax rates</h2>
          <span className="sub">Your marginal rates, in percent. The Tax page multiplies gains by these; it does not work out brackets.</span>
        </div>
        <div className="form">{RATES.map(([k, label]) => <span key={k}>{text(k, `${label}, %`)}</span>)}</div>
        <div className="form">
          {text('lossLimit', 'Net loss deductible a year, $', '$3,000 for most filers; $1,500 if married filing separately.')}
          {text('carryShort', 'Short-term loss carried in, $', 'From before your first year here.')}
          {text('carryLong', 'Long-term loss carried in, $')}
        </div>
        <div className="form">
          <Field label="Funds taxed as collectibles" hint="Physical gold funds such as GLD.">
            <input value={f.collectibleSymbols} onChange={(e) => set({ collectibleSymbols: e.target.value })} />
          </Field>
          <Field label="Funds whose dividends are usually qualified">
            <input value={f.qualifiedSymbols} onChange={(e) => set({ qualifiedSymbols: e.target.value })} />
          </Field>
        </div>
      </div>

      <div className="card stack">
        <div>
          <h2>Account</h2>
          <span className="sub">How sales choose their lots, and what comparisons are drawn.</span>
        </div>
        <div className="form">
          <Field label="Lots a sale takes" hint="Match the method set at your broker.">
            <select value={f.lotMethod} onChange={(e) => set({ lotMethod: e.target.value })}>
              {Object.entries(METHOD_NAMES).map(([k, name]) => <option key={k} value={k}>{name}</option>)}
            </select>
          </Field>
          {text('reserve', 'Cash to keep uninvested, $', 'Left out of rebalance orders.')}
          <Field label="Extra funds to compare against" hint="Symbols, separated by commas. Their prices are fetched with the rest.">
            <input value={f.benchmarks} placeholder="SPY, BND" onChange={(e) => set({ benchmarks: e.target.value })} />
          </Field>
        </div>
        <label className="check">
          <input type="checkbox" checked={f.washSales} onChange={(e) => set({ washSales: e.target.checked })} />
          Apply the wash-sale rule (defer a loss when the same fund is bought within 30 days either side)
        </label>
        <div className="row end"><button type="submit" disabled={act.busy}>Save settings</button></div>
        <Status action={act} />
      </div>
    </form>
  )
}
