import { useEffect, useMemo, useRef, useState } from 'react'
import { api, download } from '../api.js'
import { useApp, useLoad, useAction } from '../hooks.js'
import { Load, PageHead, Status, FileButton, Field } from '../ui/bits.jsx'
import SaleOptions, { METHOD_NAMES } from '../ui/SaleOptions.jsx'
import { FUNDS, TRADED_AS } from '../series.js'
import { money, signedMoney, num, date, parseNumber } from '../format.js'

const KIND_NAMES = {
  buy: 'Buy', sell: 'Sell', dividend: 'Dividend', interest: 'Interest',
  deposit: 'Deposit', withdrawal: 'Withdrawal', fee: 'Fee', split: 'Split',
}
const TRADE = (k) => k === 'buy' || k === 'sell'
const CASH = (k) => k === 'interest' || k === 'deposit' || k === 'withdrawal' || k === 'fee'

const blank = (asOf) => ({
  id: null, kind: 'buy', date: asOf, symbol: 'VTI', shares: '', price: '', amount: '', fee: '',
  method: '', qualified: '', note: '', reinvest: false, reShares: '', rePrice: '',
})

// cashEffect is what a transaction did to the cash balance.
function cashEffect(t) {
  switch (t.kind) {
    case 'buy': return -((t.shares || 0) * (t.price || 0) + (t.fee || 0))
    case 'sell': return (t.shares || 0) * (t.price || 0) - (t.fee || 0)
    case 'dividend': case 'interest': case 'deposit': return t.amount || 0
    case 'withdrawal': case 'fee': return -(t.amount || 0)
    default: return 0
  }
}

// toTxns turns the form into what the API takes, or throws a message that
// says what is missing.
function toTxns(f) {
  const need = (text, name) => {
    const v = parseNumber(text)
    if (v === null) throw new Error(`Enter ${name}.`)
    return v
  }
  const opt = (text, name) => {
    if (String(text).trim() === '') return undefined
    const v = parseNumber(text)
    if (v === null) throw new Error(`${name} is not a number.`)
    return v
  }
  const t = { date: f.date, kind: f.kind }
  if (f.note.trim()) t.note = f.note.trim()
  if (!f.date) throw new Error('Enter the date.')
  if (!CASH(f.kind)) {
    t.symbol = f.symbol.trim().toUpperCase()
    if (!t.symbol) throw new Error('Enter the fund’s symbol.')
  }
  if (TRADE(f.kind)) {
    t.shares = need(f.shares, 'the number of shares')
    t.price = need(f.price, 'the price per share')
    const fee = opt(f.fee, 'The fee')
    if (fee) t.fee = fee
    if (f.kind === 'sell' && f.method) t.method = f.method
  } else if (f.kind === 'split') {
    t.shares = need(f.shares, 'the new shares for each old one')
  } else {
    t.amount = need(f.amount, 'the amount')
    if (f.kind === 'dividend' && f.qualified) t.qualified = f.qualified === 'yes'
  }
  const out = [t]
  if (f.kind === 'dividend' && f.reinvest && !f.id) {
    out.push({
      date: f.date, kind: 'buy', symbol: t.symbol, note: 'Reinvested dividend',
      shares: need(f.reShares, 'the shares the dividend bought'),
      price: need(f.rePrice, 'the reinvestment price'),
    })
  }
  return out
}

const fromTxn = (t) => ({
  ...blank(t.date), id: t.id, kind: t.kind, date: t.date, symbol: t.symbol || '',
  shares: t.shares ? String(t.shares) : '', price: t.price !== undefined ? String(t.price) : '',
  amount: t.amount ? String(t.amount) : '', fee: t.fee ? String(t.fee) : '', method: t.method || '',
  qualified: t.qualified === undefined ? '' : t.qualified ? 'yes' : 'no', note: t.note || '',
})

export default function Trades() {
  const { asOf } = useApp()
  const state = useLoad('/api/txns')
  const [form, setForm] = useState(() => blank(asOf))
  const [preview, setPreview] = useState(null)
  const [filter, setFilter] = useState('')
  const save = useAction()
  const other = useAction()
  const formRef = useRef(null)

  const set = (patch) => { setForm((f) => ({ ...f, ...patch })); setPreview(null) }
  const f = form
  const shares = parseNumber(f.shares), price = parseNumber(f.price), fee = parseNumber(f.fee) || 0
  const total = TRADE(f.kind) && shares !== null && price !== null
    ? shares * price + (f.kind === 'buy' ? fee : -fee) : null

  const submit = (e) => {
    e.preventDefault()
    save.run(async () => {
      const txns = toTxns(f)
      if (f.id) await api.put(`/api/txns/${f.id}`, txns[0])
      else await api.post('/api/txns', { txns })
      setForm((cur) => ({ ...blank(cur.date), kind: cur.kind, symbol: cur.symbol }))
      setPreview(null)
      return f.id ? 'Saved the change.' : txns.length > 1 ? 'Added the dividend and its reinvestment.' : 'Added.'
    })
  }

  const runPreview = () => other.run(async () => {
    const [t] = toTxns(f)
    setPreview(await api.post('/api/tax/simulate', { date: t.date, symbol: t.symbol, shares: t.shares, price: t.price, fee: t.fee }))
  }, { quiet: true })

  const edit = (t) => {
    setForm(fromTxn(t))
    setPreview(null)
    save.clear()
    if (formRef.current) formRef.current.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }
  const remove = (t) => {
    if (!window.confirm(`Delete this ${KIND_NAMES[t.kind].toLowerCase()} of ${date(t.date)}? Everything after it is worked out again.`)) return
    other.run(async () => { await api.del(`/api/txns/${t.id}`); return 'Deleted.' })
  }
  const importCsv = (text) => other.run(async () => {
    const r = await api.upload('/api/txns/import', text)
    return `Imported ${r.added} transaction${r.added === 1 ? '' : 's'}.`
  })
  const exportCsv = () => other.run(async () => `Saved ${await download('/api/txns/export', 'hhf-transactions.csv')}.`, { quiet: true })

  return (
    <>
      <PageHead title="Trades" sub="Every deposit, purchase, sale and dividend. This list is the record; holdings, gains and tax are worked out from it.">
        <FileButton accept=".csv,text/csv" onText={importCsv} disabled={other.busy}>Import CSV</FileButton>
        <button type="button" className="plain" onClick={exportCsv} disabled={other.busy}>Export CSV</button>
      </PageHead>

      <div className="stack">
        <form className="card stack" onSubmit={submit} ref={formRef}>
          <h2>{f.id ? 'Edit transaction' : 'Add a transaction'}</h2>
          <div className="form">
            <Field label="Type">
              <select value={f.kind} disabled={Boolean(f.id)} onChange={(e) => set({ kind: e.target.value })}>
                {Object.entries(KIND_NAMES).map(([k, name]) => <option key={k} value={k}>{name}</option>)}
              </select>
            </Field>
            <Field label="Date">
              <input type="date" value={f.date} required onChange={(e) => set({ date: e.target.value })} />
            </Field>
            {!CASH(f.kind) && (
              <Field label="Fund" hint={f.kind === 'buy' && TRADED_AS[String(f.symbol).trim().toUpperCase()] ? `${String(f.symbol).trim().toUpperCase()} is a reference fund, for signals and backtests. Orders use ${TRADED_AS[String(f.symbol).trim().toUpperCase()]}. Record it as it filled.` : undefined}>
                <input list="funds" value={f.symbol} autoCapitalize="characters" onChange={(e) => set({ symbol: e.target.value })} />
              </Field>
            )}
            {TRADE(f.kind) && (
              <>
                <Field label="Shares"><input inputMode="decimal" value={f.shares} onChange={(e) => set({ shares: e.target.value })} /></Field>
                <Field label="Price per share"><input inputMode="decimal" value={f.price} onChange={(e) => set({ price: e.target.value })} /></Field>
                <Field label="Fee (optional)"><input inputMode="decimal" value={f.fee} onChange={(e) => set({ fee: e.target.value })} /></Field>
              </>
            )}
            {f.kind === 'sell' && (
              <Field label="Lots to sell">
                <select value={f.method} onChange={(e) => set({ method: e.target.value })}>
                  <option value="">Account default</option>
                  {Object.entries(METHOD_NAMES).map(([k, name]) => <option key={k} value={k}>{name}</option>)}
                </select>
              </Field>
            )}
            {f.kind === 'split' && (
              <Field label="New shares per old share" hint="2 for a 2-for-1 split, 0.5 for a 1-for-2 reverse split.">
                <input inputMode="decimal" value={f.shares} onChange={(e) => set({ shares: e.target.value })} />
              </Field>
            )}
            {(CASH(f.kind) || f.kind === 'dividend') && (
              <Field label="Amount"><input inputMode="decimal" value={f.amount} onChange={(e) => set({ amount: e.target.value })} /></Field>
            )}
            {f.kind === 'dividend' && (
              <Field label="Qualified dividend?">
                <select value={f.qualified} onChange={(e) => set({ qualified: e.target.value })}>
                  <option value="">Usual for this fund</option>
                  <option value="yes">Yes</option>
                  <option value="no">No</option>
                </select>
              </Field>
            )}
            <Field label="Note (optional)" wide>
              <input value={f.note} onChange={(e) => set({ note: e.target.value })} />
            </Field>
          </div>

          {f.kind === 'dividend' && !f.id && (
            <>
              <label className="check">
                <input type="checkbox" checked={f.reinvest} onChange={(e) => set({ reinvest: e.target.checked })} />
                It was reinvested: also record the purchase it made
              </label>
              {f.reinvest && (
                <div className="form">
                  <Field label="Shares bought"><input inputMode="decimal" value={f.reShares} onChange={(e) => set({ reShares: e.target.value })} /></Field>
                  <Field label="Price per share"><input inputMode="decimal" value={f.rePrice} onChange={(e) => set({ rePrice: e.target.value })} /></Field>
                </div>
              )}
            </>
          )}

          <div className="row spread">
            <span className="muted num">
              {total !== null && (f.kind === 'buy' ? `Cost ${money(total)}` : `Proceeds ${money(total)}`)}
            </span>
            <span className="row">
              {f.kind === 'sell' && <button type="button" className="plain" onClick={runPreview} disabled={other.busy}>Preview tax</button>}
              {f.id && <button type="button" className="plain" onClick={() => { setForm(blank(asOf)); setPreview(null) }}>Cancel</button>}
              <button type="submit" disabled={save.busy}>{f.id ? 'Save' : 'Add'}</button>
            </span>
          </div>
          {preview && <SaleOptions result={preview} chosen={f.method || preview.method} pick={(m) => setForm((cur) => ({ ...cur, method: m }))} />}
          <Status action={save} />
          <datalist id="funds">{FUNDS.map((s) => <option key={s} value={s} />)}</datalist>
        </form>

        <Status action={other} />

        <Load state={state}>
          {(d) => <History d={d} filter={filter} setFilter={setFilter} edit={edit} remove={remove} />}
        </Load>
      </div>
    </>
  )
}

function History({ d, filter, setFilter, edit, remove }) {
  const symbols = useMemo(() => [...new Set(d.txns.map((t) => t.symbol).filter(Boolean))].sort(), [d.txns])
  useEffect(() => { if (filter && !symbols.includes(filter)) setFilter('') }, [filter, symbols, setFilter])
  const rows = useMemo(
    () => d.txns.filter((t) => !filter || t.symbol === filter).slice().reverse(),
    [d.txns, filter],
  )
  if (!d.txns.length) {
    return <div className="card empty"><h2>No transactions yet</h2><p>Start with a deposit, then the purchases you made with it.</p></div>
  }
  return (
    <>
      <div className="card">
        <div className="row spread">
          <h2>History</h2>
          <label className="row" style={{ fontWeight: 450 }}>
            <span className="muted">Fund</span>
            <select value={filter} onChange={(e) => setFilter(e.target.value)} style={{ width: 'auto' }}>
              <option value="">All</option>
              {symbols.map((s) => <option key={s} value={s}>{s}</option>)}
            </select>
          </label>
        </div>
        <div className="scroll" style={{ maxHeight: 520 }}>
          <table>
            <thead>
              <tr><th>Date</th><th className="left">Type</th><th className="left">Fund</th><th>Shares</th><th>Price</th><th>Cash</th><th className="left">Note</th><th /></tr>
            </thead>
            <tbody>
              {rows.map((t) => (
                <tr key={t.id}>
                  <td>{date(t.date)}</td>
                  <td className="left">{KIND_NAMES[t.kind] || t.kind}</td>
                  <td className="left">{t.symbol || ''}</td>
                  <td>{t.shares ? num(t.shares, 6) : ''}</td>
                  <td>{TRADE(t.kind) ? money(t.price || 0) : ''}</td>
                  <td>{t.kind === 'split' ? '' : signedMoney(cashEffect(t))}</td>
                  <td className="left muted">{t.note || ''}</td>
                  <td>
                    <button type="button" className="quiet" onClick={() => edit(t)}>Edit</button>
                    <button type="button" className="quiet" onClick={() => remove(t)}>Delete</button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p className="sub" style={{ marginTop: 8 }}>Cash balance {money(d.cash)} · {d.txns.length} transactions</p>
      </div>

      <div className="card">
        <h2>Open lots</h2>
        <span className="sub">Each purchase still held, with what it cost. The Tax page shows what selling each would cost.</span>
        {d.lots.length === 0 ? <p className="muted">No shares held.</p> : (
          <div className="scroll">
            <table>
              <thead><tr><th>Fund</th><th>Bought</th><th>Shares</th><th>Cost basis</th><th>Cost per share</th></tr></thead>
              <tbody>
                {d.lots.filter((l) => !filter || l.symbol === filter).map((l) => (
                  <tr key={l.id}>
                    <td><b>{l.symbol}</b></td>
                    <td>{date(l.bought)}{l.held !== l.bought ? ` (held from ${date(l.held)})` : ''}</td>
                    <td>{num(l.shares, 6)}</td>
                    <td>{money(l.basis)}{l.washAdj ? ' †' : ''}</td>
                    <td>{money(l.shares ? l.basis / l.shares : 0)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {d.lots.some((l) => l.washAdj) && <p className="sub">† Includes a loss carried into this lot by the wash-sale rule.</p>}
      </div>
    </>
  )
}
