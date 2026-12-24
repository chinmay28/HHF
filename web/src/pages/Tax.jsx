import { useState } from 'react'
import { api } from '../api.js'
import { useApp, useLoad, useAction } from '../hooks.js'
import { Load, PageHead, Tile, Gain, Notice, Status, Field } from '../ui/bits.jsx'
import SaleOptions from '../ui/SaleOptions.jsx'
import { money, money0, signedMoney, pct, num, date, parseNumber } from '../format.js'

const GROUP = { short: 'Short-term', long: 'Long-term', collectible: 'Gold, long-term' }

export default function Tax() {
  const { asOf } = useApp()
  const thisYear = Number(asOf.slice(0, 4))
  const [year, setYear] = useState(thisYear)
  const state = useLoad(`/api/tax?asOf=${asOf}&year=${year}`)
  return (
    <>
      <PageHead title="Tax" sub="An estimate at the marginal rates in Settings, to plan with. Your broker’s Form 1099-B is the record to file from." />
      <Load state={state}>
        {(t) => {
          const years = [...new Set([...(t.years || []), thisYear, year])].sort((a, b) => b - a)
          return (
            <>
              <div className="row">
                <label className="row" style={{ fontWeight: 450 }}>
                  <span className="muted">Tax year</span>
                  <select value={year} onChange={(e) => setYear(Number(e.target.value))} style={{ width: 'auto' }}>
                    {years.map((y) => <option key={y} value={y}>{y}</option>)}
                  </select>
                </label>
              </div>
              <YearSummary t={t} />
              <Lots t={t} />
              <Simulator t={t} asOf={asOf} />
              <Budget t={t} />
              <Realized t={t} />
            </>
          )
        }}
      </Load>
    </>
  )
}

function YearSummary({ t }) {
  const y = t.year
  const line = (label, value, signed = true) => (
    <tr><td>{label}</td><td>{signed ? signedMoney(value) : money(value)}</td></tr>
  )
  return (
    <>
      <div className="tiles">
        <Tile label={`Estimated tax on ${y.year} investing`} value={money(y.total)} note="federal, net investment income and state" />
        <Tile label="Net short-term" value={signedMoney(y.netShort)} note={`taxed at about ${pct(t.shortRate, 1)}`} />
        <Tile label="Net long-term" value={signedMoney(y.netLong)} note={`taxed at about ${pct(t.longRate, 1)}`} />
        <Tile label="Net gold, long-term" value={signedMoney(y.netCollectible)} note={`taxed at about ${pct(t.collectibleRate, 1)}`} />
      </div>
      <div className="grid2">
        <div className="card">
          <h2>Gains and losses, {y.year}</h2>
          <span className="sub">Realized by sales this year, netted the way Schedule D does.</span>
          <table>
            <tbody>
              {line('Short-term gains', y.shortGain)}
              {line('Short-term losses', y.shortLoss)}
              {line('Long-term gains', y.longGain)}
              {line('Long-term losses', y.longLoss)}
              {line('Gold gains (collectibles)', y.collectibleGain)}
              {line('Gold losses', y.collectibleLoss)}
              {y.disallowed !== 0 && line('Losses deferred by the wash-sale rule', y.disallowed, false)}
              {(y.carryInShort !== 0 || y.carryInLong !== 0) && line('Loss carried in from earlier years', -(Math.abs(y.carryInShort) + Math.abs(y.carryInLong)))}
              {y.lossDeduction !== 0 && line('Loss deducted against other income', -Math.abs(y.lossDeduction))}
              {(y.carryOutShort !== 0 || y.carryOutLong !== 0) && line('Loss carried to next year', Math.abs(y.carryOutShort) + Math.abs(y.carryOutLong), false)}
            </tbody>
          </table>
        </div>
        <div className="card">
          <h2>Income and tax, {y.year}</h2>
          <span className="sub">Dividends and interest received, and what the year comes to.</span>
          <table>
            <tbody>
              {line('Qualified dividends', y.qualifiedDividends, false)}
              {line('Other dividends', y.ordinaryDividends, false)}
              {line('Interest', y.interest, false)}
              {line('Federal income tax', y.federal, false)}
              {line('Net investment income tax', y.niit, false)}
              {line('State income tax', y.state, false)}
              <tr className="total"><td>Estimated total</td><td>{money(y.total)}</td></tr>
            </tbody>
          </table>
        </div>
      </div>
    </>
  )
}

// Lots is the planning table: for each purchase still held, what selling
// it today would cost and what waiting for long-term treatment would save.
function Lots({ t }) {
  if (!t.lots.length) return null
  const losses = t.lots.filter((l) => l.gain < 0)
  return (
    <div className="card stack">
      <div>
        <h2>What you hold, lot by lot</h2>
        <span className="sub">
          Unrealized: {signedMoney(t.unrealizedShort)} short-term, {signedMoney(t.unrealizedLong)} long-term.
          A lot turns long-term the day after it has been held a year.
        </span>
      </div>
      {t.harvestSavings > 0 && (
        <Notice>Selling the lots now at a loss would cut this year’s tax by about {money(t.harvestSavings)}. Buying the same fund back within 30 days defers the loss.</Notice>
      )}
      {losses.some((l) => l.washRisk) && (
        <Notice level="warn">A lot marked “wash risk” is at a loss, and other shares of the same fund were bought in the last 30 days: selling it now would defer that loss.</Notice>
      )}
      <div className="scroll">
        <table>
          <thead>
            <tr><th>Fund</th><th>Bought</th><th>Shares</th><th>Value</th><th>Gain</th><th className="left">Term</th><th>Tax if sold now</th><th>Tax once long-term</th><th>Waiting saves</th></tr>
          </thead>
          <tbody>
            {t.lots.map((l) => (
              <tr key={l.id}>
                <td><b>{l.symbol}</b>{l.washRisk && <> <span className="badge bad">wash risk</span></>}</td>
                <td>{date(l.bought)}</td>
                <td>{num(l.shares, 4)}</td>
                <td>{l.priced ? money(l.value) : '–'}</td>
                <td>{l.priced ? <Gain value={l.gain} /> : '–'}</td>
                <td className="left">
                  {l.longTerm ? <span className="badge">Long-term</span> : <>Short · long on {date(l.longTermOn)} <span className="muted">({l.daysToLongTerm} d)</span></>}
                </td>
                <td>{l.priced ? money(l.taxNow) : '–'}</td>
                <td>{l.priced && !l.longTerm ? money(l.taxIfLong) : '–'}</td>
                <td>{l.priced && !l.longTerm && l.waitSaves > 0 ? money(l.waitSaves) : '–'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {t.nextCycle && t.nextCycle.close && (
        <p className="sub">
          WeeklyRatio’s next scheduled review is the {date(t.nextCycle.close)} close. A loss sold within 30 days before a repurchase of the same fund is a wash sale.
        </p>
      )}
    </div>
  )
}

function Simulator({ t, asOf }) {
  const held = [...new Set(t.lots.map((l) => l.symbol))]
  const [symbol, setSymbol] = useState(held[0] || '')
  const [shares, setShares] = useState('')
  const [price, setPrice] = useState('')
  const [result, setResult] = useState(null)
  const act = useAction()
  if (!held.length) return null
  const have = t.lots.filter((l) => l.symbol === symbol).reduce((a, l) => a + l.shares, 0)
  const run = (e) => {
    e.preventDefault()
    act.run(async () => {
      const n = parseNumber(shares)
      if (n === null || n <= 0) throw new Error('Enter how many shares to sell.')
      const body = { date: asOf, symbol, shares: n }
      if (price.trim()) {
        const p = parseNumber(price)
        if (p === null) throw new Error('The price is not a number.')
        body.price = p
      }
      setResult(await api.post('/api/tax/simulate', body))
    }, { quiet: true })
  }
  return (
    <form className="card stack" onSubmit={run}>
      <div>
        <h2>Try a sale</h2>
        <span className="sub">Nothing is recorded. See what a sale would add to this year’s tax under each way of choosing lots.</span>
      </div>
      <div className="form">
        <Field label="Fund">
          <select value={symbol} onChange={(e) => { setSymbol(e.target.value); setResult(null) }}>
            {held.map((s) => <option key={s} value={s}>{s}</option>)}
          </select>
        </Field>
        <Field label="Shares" hint={`You hold ${num(have, 4)}.`}>
          <input inputMode="decimal" value={shares} onChange={(e) => { setShares(e.target.value); setResult(null) }} />
        </Field>
        <Field label="Price per share" hint="Blank uses the latest close on file.">
          <input inputMode="decimal" value={price} onChange={(e) => { setPrice(e.target.value); setResult(null) }} />
        </Field>
        <span className="row">
          <button type="button" className="plain" onClick={() => { setShares(String(have)); setResult(null) }}>All</button>
          <button type="submit" disabled={act.busy}>Estimate</button>
        </span>
      </div>
      <Status action={act} />
      <SaleOptions result={result} />
    </form>
  )
}

// Budget is the guide's page on how taxes can absorb the advantage: the
// momentum sleeve's lead in its backtest is modest, and extra short-term gains
// realized in a year can cost more in tax than that lead is worth.
function Budget({ t }) {
  const b = t.budget
  if (!b || !b.lead) return null
  return (
    <div className="card">
      <h2>What tax can absorb</h2>
      <span className="sub">
        In the guide’s 2005–2026 test, the portfolio with the momentum sleeve led the 70/30 stock mix it replaced by about 1.3 points a year before tax ($1,304 on $100,000).
        Extra gains realized short-term have a tax price to set against that.
      </span>
      <div className="tiles">
        <Tile label="That lead on this account, a year" value={money0(b.lead)} note="1.304% of the account, before tax" />
        <Tile label="Short-term gain that would use it up" value={money0(b.breakEvenShortGain)} note={`extra gain taxed at ${pct(t.shortRate, 1)}`} />
        <Tile label="Gain made short-term instead of long" value={money0(b.breakEvenReclassified)} note={`at the ${pct(t.profile.ordinary - t.profile.longTerm, 1)} rate difference`} />
      </div>
      <p className="sub" style={{ marginTop: 10 }}>
        This year’s net short-term gain so far is {signedMoney(t.year.netShort)}. A historical lead is not a promise; the comparison is a rule of thumb.
      </p>
    </div>
  )
}

function Realized({ t }) {
  return (
    <>
      <div className="card">
        <h2>Sales in {t.year.year}</h2>
        {t.sales.length === 0 ? <p className="muted">No sales this year.</p> : (
          <div className="scroll">
            <table>
              <thead>
                <tr><th>Sold</th><th className="left">Fund</th><th>Shares</th><th>Bought</th><th>Proceeds</th><th>Cost basis</th><th>Gain</th><th className="left">Treated as</th></tr>
              </thead>
              <tbody>
                {t.sales.map((s, i) => (
                  <tr key={i}>
                    <td>{date(s.sold)}</td>
                    <td className="left"><b>{s.symbol}</b></td>
                    <td>{num(s.shares, 4)}</td>
                    <td>{date(s.bought)}</td>
                    <td>{money(s.proceeds)}</td>
                    <td>{money(s.basis)}</td>
                    <td>
                      <Gain value={s.gain} />
                      {s.recognized !== s.gain && <div className="sub">{signedMoney(s.recognized)} after wash sale</div>}
                    </td>
                    <td className="left">{GROUP[s.group] || s.group}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
      {t.income.length > 0 && (
        <div className="card">
          <h2>Income in {t.year.year}</h2>
          <div className="scroll">
            <table>
              <thead><tr><th>Date</th><th className="left">Type</th><th className="left">Fund</th><th>Amount</th></tr></thead>
              <tbody>
                {t.income.map((x, i) => (
                  <tr key={i}>
                    <td>{date(x.date)}</td>
                    <td className="left">{x.kind === 'interest' ? 'Interest' : 'Dividend'}</td>
                    <td className="left">{x.symbol || ''}</td>
                    <td>{money(x.amount)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </>
  )
}
