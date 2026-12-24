import { useEffect, useMemo, useState } from 'react'
import { api, openGuide } from '../api.js'
import { useApp, useLoad, useAction } from '../hooks.js'
import { Load, PageHead, Notice, Status, Field, Gain, Key, Tile } from '../ui/bits.jsx'
import ZoomChart from '../charts/ZoomChart.jsx'
import { REFERENCE_NOTE } from '../series.js'
import GapBars from '../charts/GapBars.jsx'
import AllocationChart from '../charts/AllocationChart.jsx'
import { stocksOf } from '../charts/stack.js'
import { money, points, num, fixed, signedPct, date, shortDate, monthName, dayNumber, weights, parseNumber } from '../format.js'

const WHY = {
  week: 'the week’s last close',
  'month-end': 'the month’s last close',
  'month-open': 'the month’s first session',
  'ex-date': 'a distribution’s ex-date',
}
const ACTION = { hold: 'Hold', switch: 'Switch', rebalance: 'Rebalance', rotate: 'New winner' }

export default function Strategy() {
  const { asOf, session } = useApp()
  const state = useLoad(`/api/strategy?asOf=${asOf}`)
  const guide = useAction()
  return (
    <>
      <PageHead title="Strategy" sub="HHF2026 runs two rule-based models on paper and holds whichever led over the last twelve months. Of its stocks, 70% are in QQQM, 5% in VTI and 25% in the quarter’s momentum winner; its gold is in GLDM.">
        {session.hasGuide && (
          <button type="button" className="plain" disabled={guide.busy} onClick={() => guide.run(openGuide, { quiet: true })}>Open the guide (PDF)</button>
        )}
      </PageHead>
      <Status action={guide} />
      <Notice>{REFERENCE_NOTE} The models’ gold ratio is VTI ÷ GLD: a GLDM price there, about a fifth of GLD’s, would switch every gold step on.</Notice>
      <Load state={state}>
        {(s) => (
          <>
            <Standing s={s} />
            <Now s={s} />
            <Momentum s={s} />
            <Targets m={s.models} />
            <MonthEnds m={s.models} />
            <Weekly s={s} />
            <Rebalance s={s} asOf={asOf} />
            <Calculators s={s} />
            <div className="grid2">
              <Calendar events={s.events} />
              <GovernanceCard g={s.governance} />
            </div>
          </>
        )}
      </Load>
    </>
  )
}

// Standing says how far the models have been run and what they need next.
function Standing({ s }) {
  const m = s.models
  const need = m.need
  const wants = need && [
    need.why.map((w) => WHY[w] || w).join(' and '),
    need.opens ? 'opening prices for VTI, QQQ and GLD are needed too' : null,
    need.cpiMonth && !need.cpiHave ? `and the CPI level for ${monthName(need.cpiMonth)}` : null,
  ].filter(Boolean).join('; ')
  if (m.halt) {
    return (
      <Notice level="action" link={<a href="#/prices">Enter prices ›</a>}>
        The models are run through {date(m.through)} and are waiting on {date(m.halt.date)}: {m.halt.reason}.
      </Notice>
    )
  }
  return (
    <>
      <Notice link={<a href="#/prices">Prices ›</a>}>
        The models are run through {date(m.through)}.
        {need ? ` Next session to record: ${date(need.date)} (${wants}).` : ''}
      </Notice>
      {m.sleeveHalt && (
        <Notice level="warn" link={<a href="#/prices">Enter prices ›</a>}>
          The paper portfolios that hold the momentum sleeve stop at {date(m.sleeveHalt.date)}: {m.sleeveHalt.reason}. The two models and the selection are not affected.
        </Notice>
      )}
    </>
  )
}

function Now({ s }) {
  const m = s.models
  const a = s.active
  const p = m.pending
  const r = m.ready
  return (
    <div className="grid2">
      <div className="card stack">
        <div>
          <h2>In force</h2>
          <span className="sub">What the strategy says to hold now.</span>
        </div>
        <dl className="facts">
          <dt>Selected model</dt>
          <dd><b>{a.model}</b>{a.since ? ` since ${date(a.since)}` : ''}</dd>
          <dt>Target</dt>
          <dd><b>{weights(a.target)}</b></dd>
          <dt>The model’s own</dt>
          <dd>{weights(a.modelTarget)} <span className="muted">stock funds equal, on paper</span></dd>
          <dt>Momentum winner</dt>
          <dd>{a.winner ? <><b>{a.winner}</b> <span className="muted">holds 25% of the stocks{a.winner === 'QQQM' || a.winner === 'VTI' ? ', on top of its core share' : ''}</span></> : <span className="muted">none yet: the sleeve stays in VTI</span>}</dd>
          {a.targetAsOf && <><dt>Target set</dt><dd>{date(a.targetAsOf)}</dd></>}
        </dl>
        {p && (
          <Notice level={p.action === 'hold' ? 'info' : 'action'}>
            <b>{date(p.date)} month-end:</b>{' '}
            {p.action === 'switch' && <>switch from {p.previous} to {p.model} at the {date(p.effective)} open. New target {weights(p.invest)}.</>}
            {p.action === 'rebalance' && <>CPIGuided’s stock target moved to {points(p.stockTarget)}. Rebalance at the {date(p.effective)} open to {weights(p.invest)}.</>}
            {p.action === 'rotate' && <>keep {p.model}; the momentum sleeve moves to {p.winner}. Rebalance at the {date(p.effective)} open to {weights(p.invest)}.</>}
            {p.action === 'hold' && <>keep {p.model}. Nothing to trade at the {date(p.effective)} open.</>}
            {p.winnerChanged && p.action !== 'rotate' && p.action !== 'hold' && <> The momentum sleeve moves to {p.winner} at the same open.</>}
            {' '}Gap {p.gap > 0 ? '+' : ''}{fixed(p.gap, 4)} points.
            {p.borderline && ' The gap is close to a hurdle: check the inputs before trading.'}
          </Notice>
        )}
        {r && (
          <Notice level={r.changed && r.model === 'WeeklyRatio' ? 'action' : 'info'}>
            <b>{date(r.date)} close:</b> WeeklyRatio’s scheduled review, on the {date(r.signal)} signal.{' '}
            {r.changed ? <>Its target becomes {weights(r.invest)}.</> : 'Its target does not change.'}
            {r.model === 'WeeklyRatio' ? (r.changed ? ' You hold WeeklyRatio, so trade at that close.' : '')
              : r.model ? ` You hold ${r.model}, so there is nothing to trade.` : ' Which model you will hold then depends on a month-end still to come.'}
          </Notice>
        )}
      </div>

      <div className="card stack">
        <div>
          <h2>The two models on paper</h2>
          <span className="sub">
            The two accounts the selection is made from, carried on from the guide’s snapshot. They hold VTI and QQQ (the reference fund) equally and pay 0.10% on every dollar traded.
          </span>
        </div>
        <div className="scroll">
          <table>
            <thead><tr><th>Model</th><th>Value</th><th className="left">Its target</th><th className="left">Invested as</th></tr></thead>
            <tbody>
              <tr>
                <td><Key color="var(--s-cpi)" /><b>CPIGuided</b></td>
                <td>{fixed(m.cpiGuided, 4)}</td>
                <td className="left">{weights(m.cpiGuidedTarget)}</td>
                <td className="left">{weights(m.cpiGuidedInvest)}</td>
              </tr>
              <tr>
                <td><Key color="var(--s-weekly)" /><b>WeeklyRatio</b></td>
                <td>{fixed(m.weeklyRatio, 4)}</td>
                <td className="left">{weights(m.weeklyRatioTarget)}</td>
                <td className="left">{weights(m.weeklyRatioInvest)}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <dl className="facts">
          <dt>CPIGuided stock target</dt><dd>{points(m.stockTarget)} <span className="muted">adopted</span></dd>
          <dt>CPIGuided holds</dt><dd>{weights(roundAll(m.cpiGuidedHeld))}</dd>
          <dt>WeeklyRatio holds</dt><dd>{weights(roundAll(m.weeklyRatioHeld))}</dd>
          <dt>Snapshot</dt><dd>{date(m.seeded)} <span className="muted">from the agent manual</span></dd>
        </dl>
      </div>
    </div>
  )
}

// Momentum is the sleeve: a quarter of the stocks, held in whichever of
// five funds returned most over the 126 sessions to the quarter's end.
function Momentum({ s }) {
  const list = (s.sleeve && s.sleeve.decisions) || []
  const last = list[list.length - 1]
  if (!last) return null
  const ranked = list.slice().reverse().find((d) => d.ranking && d.ranking.length)
  const next = s.nextRank
  const order = (s.candidates || []).map((c) => c.signal).join(', ')
  return (
    <div className="card stack">
      <div>
        <h2>Momentum sleeve</h2>
        <span className="sub">
          A quarter of the stocks goes to the fund that returned most, dividends included, over the 126 sessions to the quarter’s last close. The winner is bought at the next open and kept until the next quarter-end, even if every fund fell. It changes the stock funds only: the model, the stock total, gold and the defense are untouched.
        </span>
      </div>
      {last.missing && (
        <Notice level="action" link={<a href="#/prices">Enter prices ›</a>}>
          <b>The {date(last.close)} ranking cannot be made:</b> {last.missing}. {last.winner} stays the winner until it can; the ranking is then made on the original cutoff.
        </Notice>
      )}
      <div className="tiles">
        <Tile label="Winner" value={last.winner} note={last.missing ? 'carried forward' : `${last.effective > s.asOf ? 'from' : 'since'} the ${date(last.effective)} ${last.atClose ? 'close' : 'open'}`} />
        <Tile label="Ranked at" value={ranked ? date(ranked.close) : '–'} note={ranked && ranked.launch ? 'the one-time launch ranking' : 'the quarter’s last close'} />
        <Tile label="Next ranking" value={next && next.close ? date(next.close) : '–'} note={next && next.nextOpen ? `traded at the ${date(next.nextOpen)} open` : ''} />
      </div>
      {ranked && (
        <div className="scroll">
          <table>
            <thead><tr><th>Rank</th><th className="left">Ranked on</th><th className="left">Bought as</th><th>126-session return</th></tr></thead>
            <tbody>
              {ranked.ranking.map((r) => (
                <tr key={r.signal} className={r.rank === 1 ? 'total' : undefined}>
                  <td>{r.rank}</td>
                  <td className="left">{r.signal}</td>
                  <td className="left">{r.trade}{r.rank === 1 && <> <span className="badge">winner</span></>}</td>
                  <td><Gain percent={r.return} places={4} /></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <p className="sub">
        A QQQ win puts the sleeve in QQQM (95% of the stocks, with 5% in VTI); a VTI win puts 30% of the stocks in VTI. An exact tie goes to the first of {order}.
      </p>
      {list.length > 1 && (
        <details>
          <summary>Rankings so far</summary>
          <div className="scroll">
            <table>
              <thead><tr><th>Ranking close</th><th>Traded</th><th className="left">Winner</th><th className="left">Changed</th><th className="left">Returns</th></tr></thead>
              <tbody>
                {list.slice().reverse().map((d) => (
                  <tr key={d.close}>
                    <td>{date(d.close)}</td>
                    <td>{date(d.effective)} {d.atClose ? 'close' : 'open'}</td>
                    <td className="left"><b>{d.winner}</b></td>
                    <td className="left">{d.missing ? <span className="badge warn">data required</span> : d.changed ? <span className="badge">Changed</span> : <span className="muted">No</span>}</td>
                    <td className="left">{(d.ranking || []).map((r) => `${r.signal} ${signedPct(r.return)}`).join(' · ') || '–'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </details>
      )}
    </div>
  )
}

// Targets is the invested target through time: one step for every change
// of model, of the model's own target, or of the momentum winner.
function Targets({ m }) {
  const steps = m.targets || []
  if (!steps.length) return null
  return (
    <div className="card stack">
      <div>
        <h2>Target allocation over time</h2>
        <span className="sub">
          What the strategy said to hold at each session’s close since the {date(m.seeded)} snapshot, through {date(m.through)}. Every column adds to 100%. A target takes effect on the session shown, never before it.
        </span>
      </div>
      <AllocationChart steps={steps} end={m.through} label="Target allocation by fund over time, as a share of the portfolio" />
      <details>
        <summary>Table</summary>
        <TargetTable rows={steps.slice().reverse()} first="From" />
      </details>
    </div>
  )
}

export function TargetTable({ rows, first = 'Date' }) {
  const funds = ['QQQM', 'VTI', 'SOXX', 'XLK', 'QUAL', 'GLDM', 'TLT', 'BOXX'].filter((f) => rows.some((r) => r.target[f] > 0))
  return (
    <div className="scroll" style={{ maxHeight: 420 }}>
      <table>
        <thead><tr><th>{first}</th><th className="left">Model</th><th className="left">Winner</th>{funds.map((f) => <th key={f}>{f}</th>)}<th>Stocks</th></tr></thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.date}>
              <td>{date(r.date)}</td>
              <td className="left">{r.model}</td>
              <td className="left">{r.winner || '–'}</td>
              {funds.map((f) => <td key={f}>{r.target[f] > 0 ? fixed(r.target[f], 1) : <span className="muted">–</span>}</td>)}
              <td>{fixed(stocksOf(r.target), 1)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

const roundAll = (w) => Object.fromEntries(Object.entries(w || {}).map(([k, v]) => [k, Math.round(v * 10) / 10]))

// MonthEnds is the record of every month-end decision: the two twelve-month
// returns, their gap, and what the rule did with it.
function MonthEnds({ m }) {
  const rows = m.monthEnds || []
  if (!rows.length) return null
  return (
    <div className="card stack">
      <div>
        <h2>Month-end decisions</h2>
        <span className="sub">
          The gap is CPIGuided’s twelve-month return less WeeklyRatio’s, in points. Above +1 selects CPIGuided, below −1 selects WeeklyRatio, in between keeps the current model.
        </span>
      </div>
      <GapBars rows={rows} />
      <div className="scroll" style={{ maxHeight: 420 }}>
        <table>
          <thead>
            <tr>
              <th>Month-end</th><th>CPIGuided 12 mo</th><th>WeeklyRatio 12 mo</th><th>Gap</th><th className="left">Selected</th><th className="left">Winner</th><th className="left">Action</th>
              <th>VTI/GLD</th><th>18-mo mean</th><th>Inflation</th><th>Formula</th><th>Stock target</th>
            </tr>
          </thead>
          <tbody>
            {rows.slice().reverse().map((r) => (
              <tr key={r.date}>
                <td>{date(r.date)}</td>
                <td><Gain percent={r.retCPIGuided} /></td>
                <td><Gain percent={r.retWeeklyRatio} /></td>
                <td>{r.gap > 0 ? '+' : ''}{fixed(r.gap, 4)}{r.borderline && <> <span className="badge warn">close</span></>}</td>
                <td className="left"><Key color={r.model === 'CPIGuided' ? 'var(--s-cpi)' : 'var(--s-weekly)'} />{r.model}</td>
                <td className="left">{r.winner || '–'}{r.winnerChanged && <> <span className="badge">new</span></>}</td>
                <td className="left">
                  {r.action === 'hold' ? <span className="muted">Hold</span> : <span className="badge">{ACTION[r.action] || r.action}</span>}
                </td>
                <td>{fixed(r.ratio, 4)}</td>
                <td>{fixed(r.mean, 4)}</td>
                <td>{r.fromSeed ? '–' : <>{fixed(r.inflation, 2)}%{r.cpiCarried && ' *'}</>}</td>
                <td>{r.fromSeed ? '–' : points(r.candidate)}</td>
                <td>{points(r.stockTarget)}{r.adopted && <> <span className="badge">new</span></>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="sub">
        “Formula” is CPIGuided’s stock share for the month; it becomes the stock target only when it differs from the current one by 10 points or more.
        {rows.some((r) => r.cpiCarried) && ' * The CPI level a year earlier was never published, so the last complete reading was carried forward.'}
      </p>
    </div>
  )
}

// Weekly is WeeklyRatio's reading: where the VTI/GLD ratio stands against
// the five gold steps, and whether the stock and bond trends hold.
function Weekly({ s }) {
  const w = s.models.week
  const weeks = s.models.weeks || []
  const cycles = s.models.cycles || []
  const series = useMemo(() => [{
    key: 'ratio', label: 'VTI ÷ GLD', color: 'var(--s-weekly)',
    points: weeks.map((x) => ({ x: dayNumber(x.date), y: x.ratio })),
  }], [weeks])
  if (!w || !w.date) return null
  const steps = s.goldSteps || []
  const on = w.flags.filter(Boolean).length
  return (
    <div className="card stack">
      <div>
        <h2>WeeklyRatio’s reading</h2>
        <span className="sub">Week ending {date(w.date)}. Gold is added in five steps of 10% as stocks grow expensive against gold, and removed as the ratio falls back.</span>
      </div>
      <div className="tiles">
        <Tile label="VTI ÷ GLD" value={fixed(w.ratio, 4)} note={`${on} of 5 gold steps on`} />
        <Tile label="Stocks" value={w.weak ? 'Weak' : 'Holding'} note={`VTI ${money(w.vti)} vs 40-week mean ${money(w.vtiAvg)}`} />
        <Tile label="Bonds" value={w.bondsQualify ? 'Qualify' : 'Do not qualify'} note="TLT against its 40-week mean" />
        <Tile label="Signal" value={<span style={{ fontSize: 16 }}>{weights(w.invest)}</span>} note="as invested; applies at the next scheduled review" />
      </div>
      <div>
        <h3>Gold steps</h3>
        <p className="sub" style={{ marginBottom: 6 }}>A step turns on when the ratio closes at or above its upper number, and off at or below its lower one.</p>
        <div className="steps" role="list">
          {steps.map((st, i) => (
            <div key={i} role="listitem" className={`step ${w.flags[i] ? 'on' : ''}`}>
              <b>{w.flags[i] ? 'On' : 'Off'}</b>
              ≥ {fixed(st.on, 3)}<br />≤ {fixed(st.off, 3)}
            </div>
          ))}
        </div>
      </div>
      {series[0].points.length > 1 && (
        <ZoomChart
          series={series} format={(v) => fixed(v, 2)} tip={(v) => fixed(v, 4)} height={220}
          refs={steps.length ? [{ y: steps[0].on, label: `first step on ${fixed(steps[0].on, 2)}` }, { y: steps[steps.length - 1].on, label: `fifth step on ${fixed(steps[steps.length - 1].on, 2)}` }] : []}
          label="Weekly VTI to GLD price ratio"
        />
      )}
      {cycles.length > 0 && (
        <details>
          <summary>Scheduled reviews so far</summary>
          <div className="scroll">
            <table>
              <thead><tr><th>Review close</th><th>Signal week</th><th className="left">WeeklyRatio target, as invested</th><th className="left">Changed</th><th className="left">You held</th></tr></thead>
              <tbody>
                {cycles.slice().reverse().map((c) => (
                  <tr key={c.date}>
                    <td>{date(c.date)}</td>
                    <td>{c.signal ? date(c.signal) : '–'}</td>
                    <td className="left">{weights(c.invest)}</td>
                    <td className="left">{c.changed ? <span className="badge">Changed</span> : <span className="muted">No</span>}</td>
                    <td className="left">{c.active}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </details>
      )}
    </div>
  )
}

// Rebalance turns a target into orders for the real account, with the tax
// each sale would add.
function Rebalance({ s, asOf }) {
  const m = s.models
  const choices = useMemo(() => {
    const out = [{ id: 'active', label: `In force now (${s.active.model})`, target: null }]
    if (m.pending && m.pending.action !== 'hold') out.push({ id: 'pending', label: `From the ${shortDate(m.pending.effective)} open (${m.pending.model})`, target: m.pending.invest })
    if (m.ready && m.ready.changed && m.ready.model === 'WeeklyRatio') out.push({ id: 'ready', label: `From the ${shortDate(m.ready.date)} close (WeeklyRatio)`, target: m.ready.invest })
    out.push({ id: 'cpi', label: 'CPIGuided’s target', target: m.cpiGuidedInvest })
    out.push({ id: 'weekly', label: 'WeeklyRatio’s target', target: m.weeklyRatioInvest })
    return out
  }, [s, m])
  const [choice, setChoice] = useState('active')
  const [reserve, setReserve] = useState('')
  const [plan, setPlan] = useState(null)
  const act = useAction()
  const { version } = useApp()

  useEffect(() => {
    const c = choices.find((x) => x.id === choice) || choices[0]
    const body = { asOf }
    if (c.target) body.target = c.target
    const r = parseNumber(reserve)
    if (reserve.trim() !== '') {
      if (r === null || r < 0) return
      body.reserve = r
    }
    let live = true
    act.run(async () => {
      const out = await api.post('/api/rebalance', body)
      if (live) setPlan(out)
    }, { quiet: true })
    return () => { live = false }
    // act.run is stable; choices change with the strategy payload.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [choice, reserve, asOf, version, choices])

  return (
    <div className="card stack" id="rebalance">
      <div>
        <h2>Rebalance</h2>
        <span className="sub">Orders that would bring the account to a target at the latest prices on file. Nothing is recorded; enter the fills on the Trades page.</span>
      </div>
      <div className="form">
        <Field label="Target" double>
          <select value={choice} onChange={(e) => setChoice(e.target.value)}>
            {choices.map((c) => <option key={c.id} value={c.id}>{c.label}</option>)}
          </select>
        </Field>
        <Field label="Cash to leave uninvested" hint="Blank uses the reserve in Settings.">
          <input inputMode="decimal" value={reserve} onChange={(e) => setReserve(e.target.value)} />
        </Field>
      </div>
      <Status action={act} />
      {plan && plan.problem && <Notice level="warn">{plan.problem}</Notice>}
      {plan && !plan.problem && plan.plan.investable <= 0 && (
        <p className="muted">There is nothing to invest yet. Record a deposit on the Trades page and the orders appear here.</p>
      )}
      {plan && !plan.problem && plan.plan.investable > 0 && (
        <>
          <p className="sub">Target: {weights(plan.target)} of {money(plan.plan.investable)} to invest.</p>
          <div className="scroll">
            <table>
              <thead><tr><th>Fund</th><th>Trade</th><th>Shares</th><th>Price</th><th>Now</th><th>Target</th><th>Est. tax</th></tr></thead>
              <tbody>
                {plan.lines.map((l) => (
                  <tr key={l.symbol}>
                    <td><b>{l.symbol}</b>{l.includes && <span className="muted"> beside the {l.includes} held</span>}{l.countsAs && <span className="muted"> counts as {l.countsAs}; never bought</span>}{l.wash && <> <span className="badge bad">wash risk</span></>}</td>
                    <td>{Math.abs(l.delta) < 0.005 ? '–' : <b>{l.delta > 0 ? 'Buy' : 'Sell'} {money(Math.abs(l.delta))}</b>}</td>
                    <td>{l.price ? num(Math.abs(l.shares), 4) : '–'}</td>
                    <td>{l.price ? money(l.price) : 'no price'}</td>
                    <td>{money(l.current)}</td>
                    <td>{money(l.target)} <span className="muted">({points(l.weight, 1)})</span></td>
                    <td>{l.delta < 0 ? money(l.tax) : '–'}{l.disallowed ? <div className="sub">{money(l.disallowed)} loss deferred</div> : null}</td>
                  </tr>
                ))}
                <tr className="total">
                  <td>Total</td><td>Buy {money(plan.plan.buys)} · Sell {money(plan.plan.sells)}</td><td /><td /><td /><td /><td>{money(plan.tax)}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p className="sub">Cash left after these orders: {money(plan.plan.cashAfter)}. Tax is the estimated addition to this year’s bill under your lot method.</p>
        </>
      )}
    </div>
  )
}

// Calculators work either model's rule from numbers typed in, starting
// from the latest readings on file. They are for checking a decision by
// hand, as the guide describes.
function Calculators({ s }) {
  const m = s.models
  const last = (m.monthEnds || []).filter((r) => !r.fromSeed).slice(-1)[0]
  const w = m.week || {}
  const [c, setC] = useState(() => ({
    ratio: last ? fixed(last.ratio, 4) : '', mean: last ? fixed(last.mean, 4) : '',
    inflation: last ? fixed(last.inflation, 2) : '', prior: fixed(m.stockTarget, 2),
  }))
  const [cOut, setCOut] = useState(null)
  const [q, setQ] = useState(() => ({
    ratio: w.ratio ? fixed(w.ratio, 4) : '', flags: w.flags ? [...w.flags] : [false, false, false, false, false],
    stocksWeak: Boolean(w.weak), bondsQualify: w.bondsQualify !== false,
  }))
  const [qOut, setQOut] = useState(null)
  const cAct = useAction()
  const qAct = useAction()

  const number = (text, name) => {
    const v = parseNumber(text)
    if (v === null) throw new Error(`Enter ${name}.`)
    return v
  }
  const runC = (e) => {
    e.preventDefault()
    cAct.run(async () => {
      setCOut(await api.post('/api/calc/cpiguided', {
        ratio: number(c.ratio, 'the VTI ÷ GLD ratio'), mean: number(c.mean, 'the 18-month mean'),
        inflation: number(c.inflation, 'inflation'), prior: number(c.prior, 'the current stock target'),
      }))
    }, { quiet: true })
  }
  const runQ = (e) => {
    e.preventDefault()
    qAct.run(async () => {
      setQOut(await api.post('/api/calc/weeklyratio', {
        ratio: number(q.ratio, 'the VTI ÷ GLD ratio'), flags: q.flags, stocksWeak: q.stocksWeak, bondsQualify: q.bondsQualify,
      }))
    }, { quiet: true })
  }

  return (
    <div className="grid2">
      <form className="card stack" onSubmit={runC}>
        <div>
          <h2>CPIGuided calculator</h2>
          <span className="sub">Stock share = 70 − 100·ln(R) ± 25 for trend + 20·(3 − C), kept between 50% and 100%.</span>
        </div>
        <div className="form">
          <Field label="R: VTI ÷ GLD"><input inputMode="decimal" value={c.ratio} onChange={(e) => setC({ ...c, ratio: e.target.value })} /></Field>
          <Field label="M: 18-month mean of R"><input inputMode="decimal" value={c.mean} onChange={(e) => setC({ ...c, mean: e.target.value })} /></Field>
          <Field label="C: inflation, %"><input inputMode="decimal" value={c.inflation} onChange={(e) => setC({ ...c, inflation: e.target.value })} /></Field>
          <Field label="Stock target now, %"><input inputMode="decimal" value={c.prior} onChange={(e) => setC({ ...c, prior: e.target.value })} /></Field>
        </div>
        <div className="row end"><button type="submit" disabled={cAct.busy}>Work it out</button></div>
        <Status action={cAct} />
        {cOut && (
          <dl className="facts" aria-live="polite">
            <dt>Trend</dt><dd>{cOut.trend > 0 ? '+25 (R above M)' : '−25 (R at or below M)'}</dd>
            <dt>Formula, before limits</dt><dd>{points(cOut.raw)}</dd>
            <dt>Within 50–100%</dt><dd>{points(cOut.target)}</dd>
            <dt>Change from current</dt><dd>{cOut.change > 0 ? '+' : ''}{fixed(cOut.change, 2)} points</dd>
            <dt>Result</dt>
            <dd><b>{cOut.changed ? `Adopt ${points(cOut.adopted)} stocks` : `Keep ${points(cOut.adopted)} stocks`}</b> <span className="muted">(a change needs 10 points)</span></dd>
            <dt>The model’s own</dt><dd>{weights(cOut.weights)}</dd>
            <dt>To invest</dt><dd><b>{weights(cOut.invest)}</b></dd>
          </dl>
        )}
      </form>

      <form className="card stack" onSubmit={runQ}>
        <div>
          <h2>WeeklyRatio calculator</h2>
          <span className="sub">Start from last week’s steps; the ratio switches steps on and off, and weak stocks add a 5% defense.</span>
        </div>
        <div className="form">
          <Field label="VTI ÷ GLD at the week’s close"><input inputMode="decimal" value={q.ratio} onChange={(e) => setQ({ ...q, ratio: e.target.value })} /></Field>
        </div>
        <fieldset style={{ border: 0, padding: 0, margin: 0 }}>
          <legend style={{ fontSize: 13, fontWeight: 600, padding: 0, marginBottom: 6 }}>Gold steps on before this week</legend>
          <div className="row">
            {q.flags.map((f, i) => (
              <label className="check" key={i}>
                <input type="checkbox" checked={f} onChange={(e) => setQ({ ...q, flags: q.flags.map((x, j) => (j === i ? e.target.checked : x)) })} />
                {i + 1}
              </label>
            ))}
          </div>
        </fieldset>
        <label className="check"><input type="checkbox" checked={q.stocksWeak} onChange={(e) => setQ({ ...q, stocksWeak: e.target.checked })} />Stocks are weak (VTI below its 40-week mean)</label>
        <label className="check"><input type="checkbox" checked={q.bondsQualify} onChange={(e) => setQ({ ...q, bondsQualify: e.target.checked })} />Bonds qualify (TLT at or above its 40-week mean)</label>
        <div className="row end"><button type="submit" disabled={qAct.busy}>Work it out</button></div>
        <Status action={qAct} />
        {qOut && (
          <dl className="facts" aria-live="polite">
            <dt>Steps on after</dt><dd>{qOut.flags.map((f, i) => (f ? i + 1 : null)).filter(Boolean).join(', ') || 'none'}</dd>
            <dt>The model’s own</dt><dd>{weights(qOut.weights)}</dd>
            <dt>To invest</dt><dd><b>{weights(qOut.invest)}</b></dd>
          </dl>
        )}
      </form>
    </div>
  )
}

function Calendar({ events }) {
  if (!events || !events.length) return null
  return (
    <div className="card">
      <h2>Calendar</h2>
      <span className="sub">The sessions the rules run on. Prices for these dates must be on file.</span>
      <div className="scroll" style={{ maxHeight: 360 }}>
        <table>
          <tbody>
            {events.map((e, i) => (
              <tr key={i}>
                <td>{date(e.date)}</td>
                <td className="left">{e.label}{e.early && <> <span className="badge plain">early close</span></>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}

const VERDICT = {
  retain: 'Ahead of the original CPIGuided benchmark: the revised portfolio has earned its keep so far.',
  simplify: 'Level with or behind the original CPIGuided benchmark: the guide’s answer is to review a move to that simpler rule.',
  pending: 'The comparison cannot be made yet.',
}

// GovernanceCard is the review fixed before investing: at 36 months or five
// model changes, compare the account with the portfolios the guide names,
// each run on paper from the day the account was funded.
function GovernanceCard({ g }) {
  const checks = g.checks || []
  return (
    <div className="card stack">
      <div>
        <h2>Review</h2>
        <span className="sub">Decided in advance: look again at the portfolio after 36 months or five model changes, whichever comes first. The momentum sleeve’s launch and its changes of winner do not count.</span>
      </div>
      {!g.launch ? <p className="muted">The clock starts with your first transaction.</p> : (
        <>
          <dl className="facts">
            <dt>Started</dt><dd>{date(g.launch)}</dd>
            <dt>Months so far</dt><dd>{g.months} of 36</dd>
            <dt>Model changes</dt><dd>{g.switches} of 5</dd>
            <dt>Review by</dt><dd>{date(g.reviewBy)}</dd>
          </dl>
          {checks.map((c) => (
            <div key={c.key}>
              <h3>Against {c.label}</h3>
              <p className="sub" style={{ marginBottom: 4 }}>{c.tests}</p>
              <dl className="facts">
                <dt>It made</dt><dd><Gain percent={c.benchmark} /></dd>
                <dt>You made</dt><dd><Gain percent={c.account} /></dd>
                <dt>Your lead</dt><dd><Gain percent={c.lead} /></dd>
              </dl>
            </div>
          ))}
          {checks.length > 0 && <p className="sub">Each is run on paper from the day you started, through {date(checks[0].asOf)}, paying 0.10% on every dollar traded and no tax.</p>}
          {g.due
            ? <Notice level="action"><b>The review is due</b>{g.reason ? ` (${g.reason})` : ''}. {VERDICT[g.status] || ''}{g.stockSplit && ' It is also behind the original strategy with equal stock funds, so the stock split is to be reviewed too.'}</Notice>
            : checks.length === 0 && <p className="sub">The comparisons appear once prices are on file from your start date.</p>}
        </>
      )}
    </div>
  )
}
