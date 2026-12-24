import { useApp, useLoad } from '../hooks.js'
import { Load, Notice, PageHead, Tile, Gain, toneOf, Key } from '../ui/bits.jsx'
import ZoomChart from '../charts/ZoomChart.jsx'
import { pageHref } from '../App.jsx'
import Donut from '../charts/Donut.jsx'
import { sliceStyle, byAllocation } from '../series.js'
import { money, money0, moneyCompact, signedMoney, signedPct, pct, points, num, date, shortDate, dayNumber, weights, fixed, humanDates } from '../format.js'

export default function Dashboard() {
  const { asOf } = useApp()
  const overview = useLoad(`/api/overview?asOf=${asOf}`)
  const perf = useLoad(`/api/performance?asOf=${asOf}`)
  return (
    <Load state={overview}>
      {(o) => (o.empty ? <Welcome o={o} /> : <Account o={o} perf={perf.data} />)}
    </Load>
  )
}

function Welcome({ o }) {
  return (
    <>
      <PageHead title="Your HHF2026 portfolio" sub="Record what you put in and what you bought. Everything else here is worked out from that record." />
      <Alerts alerts={o.alerts} />
      <div className="card empty">
        <h2>Nothing recorded yet</h2>
        <p>Add your first deposit and purchases, or import a CSV of your trades.</p>
        <p style={{ marginTop: 14 }}><a href="#/trades"><button type="button">Add a trade</button></a></p>
      </div>
      <div className="grid2">
        <ModelCard o={o} />
        <Upcoming next={o.next} />
      </div>
    </>
  )
}

function Account({ o, perf }) {
  const s = o.stats
  return (
    <>
      <div className="card">
        <div className="sub">Portfolio value · {date(o.asOf)}</div>
        <div className="hero">{money(o.value)}</div>
        <div className="row" style={{ marginTop: 6 }}>
          <span className={`delta ${toneOf(o.totalGain)}`}>{signedMoney(o.totalGain)} total gain</span>
          <span className="muted">on {money0(o.netDeposits)} net deposits since {date(s.start)}</span>
        </div>
      </div>

      <div className="tiles">
        <Tile label="Return (time-weighted)" value={signedPct(s.return)} tone={toneOf(s.return)}
          note={s.hasAnnualized ? `${signedPct(s.annualized)} a year` : `over ${s.days} days`} />
        {s.hasMoneyWeighted && <Tile label="Return on your money" value={signedPct(s.moneyWeighted)} tone={toneOf(s.moneyWeighted)} note="annualized, money-weighted" />}
        <Tile label="Unrealized gain" value={signedMoney(o.unrealized)} tone={toneOf(o.unrealized)} note={`cost basis ${money0(o.basis)}`} />
        <Tile label="Realized this year" value={signedMoney(o.realizedYTD)} tone={toneOf(o.realizedYTD)} note="from sales" />
        <Tile label="Income this year" value={money(o.incomeYTD)} note="dividends and interest" />
        <Tile label="Deepest fall" value={pct(s.maxDrawdown)} note={s.trough ? `low on ${date(s.trough)}` : 'from a high'} />
      </div>

      <Alerts alerts={o.alerts} />

      <div className="card">
        <h2>Value over time</h2>
        <span className="sub">What the account was worth at each close, against what you had put in.</span>
        {perf ? <ValueChart points={perf.points} /> : <p className="muted">Loading…</p>}
      </div>

      <Holdings o={o} />

      <div className="grid2">
        <ModelCard o={o} />
        <Upcoming next={o.next} />
      </div>
    </>
  )
}

function Alerts({ alerts }) {
  if (!alerts || !alerts.length) return null
  return (
    <div className="stack" style={{ gap: 8 }}>
      {alerts.map((a, i) => (
        <Notice key={i} level={a.level} link={a.page ? <a href={pageHref(a.page)}>Open ›</a> : null}>{humanDates(a.text)}</Notice>
      ))}
    </div>
  )
}

function ValueChart({ points: pts }) {
  const series = [
    { key: 'value', label: 'Value', color: 'var(--s-account)', points: pts.map((p) => ({ x: dayNumber(p.date), y: p.value })) },
    { key: 'in', label: 'Net deposits', color: 'var(--s-other)', dash: '6 4', points: pts.map((p) => ({ x: dayNumber(p.date), y: p.netInvested })) },
  ]
  return <ZoomChart series={series} format={moneyCompact} tip={money} area label="Account value and net deposits over time" />
}

// Holdings sets what is held beside what the active model's target asks
// for: a ring for each, then one bar per fund for the share held, with a
// tick for the target. A fund has the same color in all three.
function Holdings({ o }) {
  const target = (o.active && o.active.target) || {}
  // The server lists every holding and every fund the target wants, each
  // with the target it is held against (QQQ or GLD bought before orders
  // moved to QQQM and GLDM count toward those funds' targets).
  const listed = o.holdings.filter((h) => h.shares > 0 || h.target > 0).map((h) => ({ sym: h.symbol, weight: h.weight || 0, target: h.target || 0 }))
  if (o.cashPct > 0.05) listed.push({ sym: 'Cash', weight: o.cashPct, target: 0 })
  // Largest holding first, in the list and around each ring.
  const lines = byAllocation(listed, 'weight', 'target')
  const top = Math.min(100, Math.max(10, ...lines.map((l) => Math.max(l.weight, l.target))) * 1.08)
  const hasTarget = lines.some((l) => l.target > 0)
  const slices = (field) => byAllocation(lines, field).map((l) => ({ key: l.sym, label: l.sym, value: l[field], color: sliceStyle(l.sym).color }))
  return (
    <div className="card">
      <h2>Holdings</h2>
      <span className="sub">
        {hasTarget
          ? <>Share of the account in each fund, beside {o.active.model}’s target: {weights(target)}. The tick on each bar marks the target. Orders use QQQM and GLDM; QQQ and GLD are for signals and backtests only.</>
          : 'Share of the account in each fund.'}
      </span>
      <div className="pies">
        <Donut title="Held now" slices={slices('weight')} />
        {hasTarget && <Donut title="Target" slices={slices('target')} />}
        <div className="alloc">
          {lines.map((l) => (
            <div className="line" key={l.sym}>
              <b><span className="swatch" style={{ background: sliceStyle(l.sym).color }} />{l.sym}</b>
              <div className="track">
                <div className="fill" style={{ width: `${(l.weight / top) * 100}%`, background: sliceStyle(l.sym).color }} />
                {hasTarget && <div className="target" style={{ left: `calc(${(l.target / top) * 100}% - 1px)` }} />}
              </div>
              <div className="vals">
                <b>{points(l.weight, 1)}</b>
                {hasTarget && <> · target {points(l.target, 1)} · {l.weight - l.target >= 0.05 ? '+' : ''}{fixed(l.weight - l.target, 1)} pts</>}
              </div>
            </div>
          ))}
        </div>
      </div>
      <div className="scroll" style={{ marginTop: 14 }}>
        <table>
          <thead>
            <tr><th>Fund</th><th>Shares</th><th>Price</th><th>Value</th><th>Cost basis</th><th>Gain</th><th>Return</th></tr>
          </thead>
          <tbody>
            {byAllocation(o.holdings.filter((h) => h.shares > 0).map((h) => ({ ...h, sym: h.symbol })), 'value').map((h) => (
              <tr key={h.symbol}>
                <td><b>{h.symbol}</b></td>
                <td>{num(h.shares, 4)}</td>
                <td title={h.priceFromTrade ? 'Your last trade price' : `Close of ${date(h.priceDate)}`}>
                  {money(h.price)}{h.priceFromTrade ? ' *' : ''}
                </td>
                <td>{money(h.value)}</td>
                <td>{money(h.basis)}</td>
                <td><Gain value={h.gain} /></td>
                <td><Gain percent={h.basis > 0 ? h.gain / h.basis : 0} /></td>
              </tr>
            ))}
            <tr><td><b>Cash</b></td><td /><td /><td>{money(o.cash)}</td><td /><td /><td /></tr>
            <tr className="total">
              <td>Total</td><td /><td /><td>{money(o.value)}</td><td>{money(o.basis)}</td>
              <td><Gain value={o.unrealized} /></td><td><Gain percent={o.basis > 0 ? o.unrealized / o.basis : 0} /></td>
            </tr>
          </tbody>
        </table>
      </div>
      {o.holdings.some((h) => h.priceFromTrade) && <p className="sub">* Valued at your last trade price: no market close is on file since.</p>}
      <p className="row end" style={{ marginTop: 10 }}><a href="#/strategy">Work out a rebalance ›</a></p>
    </div>
  )
}

// ModelCard is the strategy in brief: which model is selected, what it
// holds, and where the two paper accounts stand.
function ModelCard({ o }) {
  const m = o.models
  const a = o.active
  return (
    <div className="card">
      <h2>Strategy</h2>
      <span className="sub">HHF2026 follows whichever of its two models led over the last twelve months, with 70% of its stocks in QQQM, 5% in VTI and 25% in the quarter’s momentum winner, and its gold in GLDM.</span>
      <dl className="facts">
        <dt>Selected</dt>
        <dd><b>{a.model}</b>{a.since ? ` since ${date(a.since)}` : ''}</dd>
        <dt>Target</dt>
        <dd>{weights(a.target)}</dd>
        {a.winner && <><dt>Momentum winner</dt><dd>{a.winner}</dd></>}
        <dt><Key color="var(--s-cpi)" />CPIGuided</dt>
        <dd>{fixed(m.cpiGuided, 2)} <span className="muted">paper value</span></dd>
        <dt><Key color="var(--s-weekly)" />WeeklyRatio</dt>
        <dd>{fixed(m.weeklyRatio, 2)} <span className="muted">paper value</span></dd>
        <dt>Models through</dt>
        <dd>{date(m.through)}</dd>
      </dl>
      <p className="row end" style={{ marginTop: 10 }}><a href="#/strategy">Strategy details ›</a></p>
    </div>
  )
}

function Upcoming({ next }) {
  if (!next || !next.length) return null
  return (
    <div className="card">
      <h2>Coming up</h2>
      <span className="sub">The dates the strategy’s rules run on.</span>
      <table>
        <tbody>
          {next.slice(0, 6).map((e, i) => (
            <tr key={i}><td>{e.label}</td><td>{shortDate(e.date)}</td></tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
