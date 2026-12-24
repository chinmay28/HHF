import { useMemo, useState } from 'react'
import { useApp, useLoad, useAction } from '../hooks.js'
import { openReview } from '../api.js'
import { fromReturns, fromValues, fromPoints, merged, yearsOf, yearTable } from '../monthly.js'
import { Load, PageHead, Notice, Gain, Key, Tile, Status, toneOf } from '../ui/bits.jsx'
import Chips, { toggled } from '../ui/Chips.jsx'
import ZoomChart, { useChartWindow } from '../charts/ZoomChart.jsx'
import AllocationChart from '../charts/AllocationChart.jsx'
import { TargetTable } from './Strategy.jsx'
import { cropAll, domainOf, fit, perYear } from '../charts/window.js'
import { sortSeries, styles } from '../series.js'
import { money, money0, moneyCompact, pct, signedPct, fixed, date, dayNumber, fromDayNumber, monthName } from '../format.js'

// The guide's monthly comparison: the original portfolio, both models alone
// and VTI.
const DEFAULT_ON = ['account', 'HHF2026', 'WeeklyRatio', 'CPIGuided', 'VTI', 'GLDM', 'Legacy']
const BACKTEST_ON = ['hhf2026', 'legacy', 'weeklyRatio', 'cpiGuided', 'vti', 'qqq', 'gld']
const MONTHLY_ON = ['hhf2026', 'account', 'vti', 'qqq', 'gld']

export default function Compare() {
  const { asOf } = useApp()
  const perf = useLoad(`/api/performance?asOf=${asOf}`)
  const backtest = useLoad('/api/backtest')
  return (
    <>
      <PageHead title="Compare" sub="Your account against the strategy on paper, the versions it replaced, each model alone, and simply holding the funds." />
      <div className="stack">
        <Load state={perf}>
          {(p) => (p.points.length < 2
            ? <div className="card empty"><h2>Nothing to compare yet</h2><p>Comparisons start once the account has been open for two market days.</p></div>
            : <Live p={p} />)}
        </Load>
        <Load state={backtest}>{(b) => <><Monthly b={b} p={perf.data} /><Backtest b={b} /></>}</Load>
      </div>
    </>
  )
}

function Live({ p }) {
  const [on, setOn] = useState(() => new Set(DEFAULT_ON))
  const all = useMemo(() => {
    const list = sortSeries([
      { key: 'account', label: 'Your account', points: p.points.map((x) => ({ x: dayNumber(x.date), y: x.index - 1 })) },
      ...p.curves.map((c) => ({ key: c.key, label: c.label, curve: c, points: c.points.map((x) => ({ x: dayNumber(x.date), y: x.value - 1 })) })),
    ])
    const st = styles(list.map((s) => s.key))
    return list.map((s) => ({ ...s, ...st[s.key] }))
  }, [p])
  const shown = all.filter((s) => on.has(s.key))
  const s = p.stats
  // One window for both charts here, over every series' dates, so that
  // hiding a line never moves it.
  const zoomed = useChartWindow()
  const domain = useMemo(() => domainOf(all), [all])
  const win = domain ? fit(zoomed[0], domain) : null
  const inWindow = useMemo(() => Object.fromEntries(cropAll(all, win, 'return').map((x) => [x.key, x.change])), [all, win])
  const span = win ? `${date(fromDayNumber(win[0]))} to ${date(fromDayNumber(win[1]))}` : ''
  const hhf = p.curves.find((c) => c.key === 'HHF2026')
  const paper = p.curves.some((c) => c.kind === 'model')
  const dd = [{ key: 'dd', label: 'Your account', color: 'var(--s-account)', points: p.points.map((x) => ({ x: dayNumber(x.date), y: x.drawdown })) }]

  return (
    <>
      {!paper && (
        <Notice link={<a href="#/prices">Prices ›</a>}>
          The strategy’s paper portfolios are not drawn yet. They start on the day your account did, {date(s.start)}, and need the models run from that session on.
        </Notice>
      )}
      <div className="tiles">
        <Tile label="Your return" value={signedPct(s.return)} tone={toneOf(s.return)} note={`time-weighted, since ${date(s.start)}`} />
        {hhf && <Tile label="HHF2026 on paper" value={signedPct(hhf.return)} tone={toneOf(hhf.return)} note="same dates, before taxes" />}
        {hhf && <Tile label="Your lead over the paper strategy" value={`${signedPct(hhf.lead)}`} tone={toneOf(hhf.lead)} note="points of return" />}
        <Tile label="Volatility" value={pct(s.volatility)} note="annualized, from daily moves" />
      </div>

      <div className="card stack">
        <div>
          <h2>{win ? `Return, ${span}` : 'Return since you started'}</h2>
          <span className="sub">
            Each line is the gain on money invested {win ? 'on the first day shown' : 'at your start date'}. Deposits and withdrawals do not move your line.
            {paper && ' The strategy lines are paper portfolios begun that day, worked out in the reference funds QQQ and GLD. They hold the momentum sleeve unless the name says 70/30 or 50/50.'}
            {' '}The fund lines are the funds you trade: VTI, QQQM and GLDM.
          </span>
        </div>
        <Chips items={all} on={on} toggle={(k) => setOn((cur) => toggled(cur, k))} label="Series shown" />
        <ZoomChart series={shown} rebase="return" window={zoomed} domain={domain} format={(v) => signedPct(v, 0)} tip={(v) => signedPct(v)} zero={0} height={320} legend={false} label={win ? `Return from ${span}, by series` : "Return since the account's start, by series"} />
        <details>
          <summary>Table</summary>
          <div className="scroll">
            <table>
              <thead><tr><th>Series</th>{win && <th>In the dates shown</th>}<th>{win ? 'Since you started' : 'Return'}</th><th>Your lead</th><th>Your deposits there would be worth</th></tr></thead>
              <tbody>
                <tr><td><Key color="var(--s-account)" />Your account</td>{win && <td><WindowGain v={inWindow.account} /></td>}<td><Gain percent={s.return} /></td><td>–</td><td>{money(s.value)}</td></tr>
                {all.filter((x) => x.curve).map((x) => (
                  <tr key={x.key}>
                    <td><Key color={x.color} dash={x.dash} />{x.label}</td>
                    {win && <td><WindowGain v={inWindow[x.key]} /></td>}
                    <td><Gain percent={x.curve.return} /></td>
                    <td><Gain percent={x.curve.lead} /></td>
                    <td>{x.curve.hasShadow ? money(x.curve.shadow) : '–'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className="sub">
            {win && `“In the dates shown” is each line’s own gain from ${span}. `}“Your lead” is your return less that series’ return over the dates both cover. The last column puts each of your
            deposits and withdrawals into that fund or mix on the day you made it. Fund and mix lines include dividends; the paper portfolios pay
            0.10% on every dollar traded; none allow for tax.
          </p>
        </details>
      </div>

      <div className="card">
        <h2>Falls from the high</h2>
        <span className="sub">How far the account stood below its best level so far. Deepest: {pct(s.maxDrawdown)}{s.trough ? ` on ${date(s.trough)}` : ''}.</span>
        <ZoomChart series={dd} window={zoomed} domain={domain} bar={false} format={(v) => pct(v, 0)} tip={(v) => pct(v)} zero={0} area height={200} label="Account drawdown from its running high" />
      </div>
    </>
  )
}

// WindowGain is a line's gain across the window, or a dash if it has no
// value there.
function WindowGain({ v }) {
  return v === null || v === undefined ? '–' : <Gain percent={v} />
}

// Backtest is the guide's simulated history, 2005 to 2026: its table of
// results for the portfolio as invested, then the original study month by
// month, drawn on a ratio scale so that a doubling is the same height
// anywhere on the chart.
function Backtest({ b }) {
  const [on, setOn] = useState(() => new Set(BACKTEST_ON))
  const xs = useMemo(() => b.months.map((m) => {
    const [y, mo] = m.split('-').map(Number)
    return Math.round(Date.UTC(y, mo, 0) / 86400000) // the month's last day
  }), [b.months])
  const all = useMemo(() => {
    const list = sortSeries(b.series.map((s) => ({ key: s.key, label: s.label, points: s.values.map((v, i) => ({ x: xs[i], y: v })) })))
    const st = styles(list.map((s) => s.key))
    return list.map((s) => ({ ...s, ...st[s.key] }))
  }, [b.series, xs])
  const first = monthName(b.months[0]), last = monthName(b.months[b.months.length - 1])
  const zoomed = useChartWindow()
  const domain = useMemo(() => domainOf(all), [all])
  const win = domain ? fit(zoomed[0], domain) : null
  const shown = all.filter((s) => on.has(s.key))
  const cut = useMemo(() => cropAll(shown, win, 'growth', 10000), [shown, win])
  const span = win ? `${date(fromDayNumber(win[0]))} to ${date(fromDayNumber(win[1]))}` : ''
  const [invested, original] = b.tables || []

  return (
    <>
      {invested && (
        <div className="card stack">
          <div>
            <h2>Simulated history, {first.slice(-4)}–{last.slice(-4)}</h2>
            <span className="sub">{invested.title}. {invested.note}</span>
          </div>
          <Results table={invested} />
          <p className="sub">Simulated results are not a record of real trading and say nothing certain about the future.</p>
        </div>
      )}
      {b.allocations && (
        <div className="card stack">
          <div>
            <h2>Simulated target allocation, year by year</h2>
            <span className="sub">{b.allocations.note}</span>
          </div>
          <AllocationChart bars steps={b.allocations.rows} label="Simulated target allocation by fund at each year’s final close" />
          <details>
            <summary>Table</summary>
            <TargetTable rows={b.allocations.rows} first="Close" />
          </details>
        </div>
      )}
      <div className="card stack">
        <div>
          <h2>Simulated growth, month by month</h2>
          <span className="sub">
            {b.note}
            {b.goldMissing && ` GLDM* buy and hold is not drawn: GLD’s history could not be fetched (${b.goldMissing.split('\n').pop()}).`}
            {win && ` Shown from ${span}: every line restarts at $10,000 on the first day shown.`}
          </span>
        </div>
        <Chips items={all} on={on} toggle={(k) => setOn((cur) => toggled(cur, k))} label="Backtest series shown" />
        <ZoomChart series={shown} rebase="growth" start={10000} window={zoomed} domain={domain} format={moneyCompact} tip={money} logScale height={320} legend={false} label="Simulated growth of $10,000, month-ends" />
        {win && (
          <div className="scroll">
            <table>
              <thead><tr><th className="left">{span}</th><th>Gain</th><th>A year, compounded</th><th>$10,000 became</th></tr></thead>
              <tbody>
                {cut.filter((x) => x.change !== null).map((x) => {
                  const yearly = perYear(x.change, win)
                  return (
                    <tr key={x.key}>
                      <td className="left"><Key color={x.color} dash={x.dash} />{x.label}</td>
                      <td><Gain percent={x.change} /></td>
                      <td>{yearly === null ? '–' : signedPct(yearly)}</td>
                      <td>{money0(10000 * (1 + x.change))}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
        {original && (
          <details>
            <summary>Table</summary>
            <p className="sub">{original.title}. {original.note}</p>
            <Results table={original} />
          </details>
        )}
      </div>
    </>
  )
}

// Monthly is the table of monthly returns, a calendar year to a page: the
// strategy as the guide simulates it through November 2026 and on paper
// since, beside the account itself and a chosen few comparisons.
function Monthly({ b, p }) {
  const review = useAction()
  const { session } = useApp()
  const columns = useMemo(() => {
    const sim = Object.fromEntries(b.series.map((s) => [s.key, s.returns ? fromReturns(b.months[0], s.returns) : fromValues(b.months, s.values, 10000)]))
    const curve = (key) => {
      const c = p && p.curves.find((x) => x.key === key)
      return c ? fromPoints(c.points) : null
    }
    const cols = [
      { key: 'hhf2026', label: 'HHF2026', months: merged(sim.hhf2026, curve('HHF2026')) },
      { key: 'legacy', label: 'Legacy, 70/30', months: merged(sim.legacy, curve('Legacy')) },
      { key: 'account', label: 'Your account', months: p ? fromPoints(p.points.map((x) => ({ date: x.date, value: x.index }))) : new Map() },
      b.minis && { key: 'minis', label: 'With QQQM and GLDM', months: fromReturns(b.minis.first, b.minis.returns) },
      { key: 'original', label: 'Original, 50/50', months: merged(sim.original, curve('Original')) },
      { key: 'cpiGuided', label: 'CPIGuided', months: merged(sim.cpiGuided, curve('CPIGuided')) },
      { key: 'weeklyRatio', label: 'WeeklyRatio', months: merged(sim.weeklyRatio, curve('WeeklyRatio')) },
      { key: 'vti', label: 'VTI', months: merged(sim.vti, curve('VTI')) },
      { key: 'qqq', label: 'QQQM*', months: merged(sim.qqq, curve('QQQM')) },
      { key: 'gld', label: 'GLDM*', months: merged(sim.gld, curve('GLDM')) },
    ].filter((c) => c && c.months.size > 0)
    const st = styles(cols.map((c) => c.key))
    return cols.map((c) => ({ ...c, ...(c.key === 'minis' ? { color: 'var(--s-other)', dash: '2 4' } : st[c.key]) }))
  }, [b, p])
  const years = useMemo(() => yearsOf(columns), [columns])
  const [on, setOn] = useState(() => new Set(MONTHLY_ON))
  const [picked, setYear] = useState(null)
  const year = picked && years.includes(picked) ? picked : years[years.length - 1]
  const shown = columns.filter((c) => on.has(c.key))
  const t = yearTable(shown, year)
  const at = years.indexOf(year)
  const lastSim = b.months[b.months.length - 1]
  const liveFrom = p && p.points.length ? p.points[0].date : null
  const hasLive = liveFrom && Number(liveFrom.slice(0, 4)) <= year && shown.some((c) => c.key !== 'minis' && t.rows.some((r, i) => r.key > lastSim && r.cells[shown.indexOf(c)] !== null))

  return (
    <div className="card stack">
      <div>
        <h2>Monthly returns</h2>
        <span className="sub">
          One calendar year to a page. Through {monthName(lastSim)} these are the guide’s simulation (pages 35 to 37), after modeled trading costs and before tax.
          {' '}* QQQ and GLD, the reference funds, in the simulated months.
        </span>
      </div>
      <Chips items={columns} on={on} toggle={(k) => setOn((cur) => toggled(cur, k))} label="Columns shown" />
      <div className="pager" role="group" aria-label="Year shown">
        <button type="button" className="chip" disabled={at <= 0} onClick={() => setYear(years[at - 1])} aria-label="Previous year">◀</button>
        <select value={year} onChange={(e) => setYear(Number(e.target.value))} aria-label="Year">
          {years.map((y) => <option key={y} value={y}>{y}</option>)}
        </select>
        <button type="button" className="chip" disabled={at >= years.length - 1} onClick={() => setYear(years[at + 1])} aria-label="Next year">▶</button>
        <span className="sub">{at + 1} of {years.length}</span>
      </div>
      {shown.length === 0 ? <p className="muted">Choose a column to show.</p> : (
        <div className="scroll">
          <table className="monthly">
            <thead><tr><th className="left">{year}</th>{shown.map((c) => <th key={c.key}><Key color={c.color} dash={c.dash} />{c.label}</th>)}</tr></thead>
            <tbody>
              {t.rows.map((r) => (
                <tr key={r.key}>
                  <td className="left">{r.month}{liveFrom && r.key === liveFrom.slice(0, 7) && r.key > lastSim ? ' †' : ''}</td>
                  {r.cells.map((v, j) => <td key={shown[j].key}>{v === null ? <span className="muted">–</span> : <Gain percent={v} />}</td>)}
                </tr>
              ))}
              <tr className="total">
                <td className="left">Total</td>
                {t.totals.map((x, j) => (
                  <td key={shown[j].key}>
                    {x.value === null ? '–' : <Gain percent={x.value} />}
                    {x.count > 0 && x.count < 12 && <div className="sub">{x.count} month{x.count === 1 ? '' : 's'}</div>}
                  </td>
                ))}
              </tr>
            </tbody>
          </table>
        </div>
      )}
      <p className="sub">
        Totals compound the months shown. A dash is a month the column has nothing for.
        {b.minis && on.has('minis') && ` ${b.minis.note}`}
        {hasLive && ` After ${monthName(lastSim)} the figures are live: your account’s time-weighted return, the strategy’s paper portfolio begun on ${date(liveFrom)}, and VTI, QQQM and GLDM themselves bought that day.`}
        {hasLive && liveFrom.slice(0, 4) === String(year) && ` † From ${date(liveFrom)}, not the whole month.`}
        {session.hasReview && <> <button type="button" className="plain" disabled={review.busy} onClick={() => review.run(openReview, { quiet: true })}>Open the fund review (PDF)</button></>}
      </p>
      <Status action={review} />
    </div>
  )
}

// Results is one of the guide's tables: a row per portfolio.
function Results({ table }) {
  return (
    <div className="scroll">
      <table>
        <thead>
          <tr><th className="left">Portfolio</th><th>A year, compounded</th><th>Volatility</th><th>Deepest fall</th><th>Turnover a year</th><th>$10,000 became</th></tr>
        </thead>
        <tbody>
          {table.rows.map((r, i) => (
            <tr key={r.label}>
              <td className="left">{i === 0 ? <b>{r.label}</b> : r.label}</td>
              <td>{fixed(r.cagr, 2)}%</td>
              <td>{fixed(r.volatility, 1)}%</td>
              <td>{fixed(r.drawdown, 2)}%</td>
              <td>{r.turnover ? `${fixed(r.turnover, 1)}%` : '–'}</td>
              <td>{money0(r.final)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
