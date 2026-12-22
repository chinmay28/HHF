import { useMemo, useState } from 'react'
import { useApp, useLoad } from '../hooks.js'
import { Load, PageHead, Notice, Gain, Key, Tile, toneOf } from '../ui/bits.jsx'
import Chips, { toggled } from '../ui/Chips.jsx'
import ZoomChart, { useChartWindow } from '../charts/ZoomChart.jsx'
import { cropAll, domainOf, fit, perYear } from '../charts/window.js'
import { sortSeries, styles } from '../series.js'
import { money, money0, moneyCompact, pct, signedPct, fixed, date, dayNumber, fromDayNumber, monthName } from '../format.js'

// The guide's monthly comparison: the original portfolio, both models alone
// and VTI.
const DEFAULT_ON = ['account', 'HHF2026', 'WeeklyRatio', 'CPIGuided', 'VTI', 'GLD', 'Original']
const BACKTEST_ON = ['hhf2026', 'weeklyRatio', 'cpiGuided', 'vti', 'qqq', 'gld']

export default function Compare() {
  const { asOf } = useApp()
  const perf = useLoad(`/api/performance?asOf=${asOf}`)
  const backtest = useLoad('/api/backtest')
  return (
    <>
      <PageHead title="Compare" sub="Your account against the strategy on paper, the original equal-weight version, each model alone, and simply holding the funds." />
      <div className="stack">
        <Load state={perf}>
          {(p) => (p.points.length < 2
            ? <div className="card empty"><h2>Nothing to compare yet</h2><p>Comparisons start once the account has been open for two market days.</p></div>
            : <Live p={p} />)}
        </Load>
        <Load state={backtest}>{(b) => <Backtest b={b} />}</Load>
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
            {paper && ' The strategy lines are paper portfolios begun that day: 70% of stocks in QQQ unless the name says 50/50.'}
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
      <div className="card stack">
        <div>
          <h2>The original study, month by month</h2>
          <span className="sub">
            {b.note} The line named Original HHF2026 is the strategy itself with the stock funds equal; for HHF2026 as invested the guide
            gives only the totals in the table above.
            {b.goldMissing && ` GLD buy and hold is not drawn: its history could not be fetched (${b.goldMissing.split('\n').pop()}).`}
            {win && ` Shown from ${span}: every line restarts at $10,000 on the first day shown.`}
          </span>
        </div>
        <Chips items={all} on={on} toggle={(k) => setOn((cur) => toggled(cur, k))} label="Backtest series shown" />
        <ZoomChart series={shown} rebase="growth" start={10000} window={zoomed} domain={domain} format={moneyCompact} tip={money} logScale height={320} legend={false} label="Simulated growth of $10,000 with the stock funds equal, month-ends" />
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
