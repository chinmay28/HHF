import { useState } from 'react'
import { useWidth } from './useWidth.js'
import { linear } from './scale.js'
import { layers, spans, runs, stocksOf, STACK, SLEEVE } from './stack.js'
import { sliceStyle } from '../series.js'
import { date as fmtDate, dayNumber, points } from '../format.js'

// AllocationChart shows what the portfolio was to hold over time: every
// column adds to 100%, split by fund. Steps are { date, model, winner,
// target }, oldest first.
//
// With `bars`, each step is a snapshot (a year-end, say) and gets a column
// of its own. Without, each step is a change: its target holds from its
// date until the next one's, and the last until `end`.
//
// The three momentum funds share a hue, since at most one is held at a
// time; the band under the plot names the winner, so color never carries
// that alone. The caller puts a table beside the chart.
export default function AllocationChart({ steps, end, bars = false, height = 280, label }) {
  const [ref, width] = useWidth()
  const [at, setAt] = useState(null)
  if (!steps || !steps.length) return <div className="chart" ref={ref} />

  const compact = width < 520
  const m = { top: 10, right: 12, bottom: 58, left: compact ? 38 : 44 }
  const plotW = width - m.left - m.right
  const y = linear(0, 100, height - m.bottom, m.top)

  // Where each step's column sits.
  let cols
  if (bars) {
    const band = plotW / steps.length
    cols = steps.map((step, i) => ({ from: m.left + band * i, to: m.left + band * (i + 1), step }))
  } else {
    const first = dayNumber(steps[0].date)
    const last = Math.max(dayNumber(end || steps[steps.length - 1].date), dayNumber(steps[steps.length - 1].date) + 1)
    const x = linear(first, last, m.left, m.left + plotW)
    cols = spans(steps, dayNumber, last).map((s) => ({ from: x(s.from), to: x(s.to), step: s.step }))
  }
  // Columns of a bar chart stand 2px apart; a step's column runs on into
  // the next one, so only a change of holdings draws an edge.
  const gap = bars ? Math.min(2, (cols[0].to - cols[0].from) / 4) : 0

  const winners = runs(cols, (s) => s.winner || '')
  const models = runs(cols, (s) => s.model || '')
  const used = STACK.filter((f) => steps.some((s) => (s.target?.[f] || 0) > 0))
  const sleeveUsed = SLEEVE.filter((f) => used.includes(f))
  const cur = at === null ? null : cols[at]
  const mid = cur ? (cur.from + cur.to) / 2 : 0

  // Year labels: for bars, as many as fit; for steps, the two ends.
  const every = bars ? Math.ceil(steps.length / Math.max(2, Math.floor(plotW / 44))) : 1
  const bandY = height - m.bottom + 22

  return (
    <div className="chart" ref={ref}>
      <svg width={width} height={height} viewBox={`0 0 ${width} ${height}`} role="group" aria-label={label}>
        {[0, 25, 50, 75, 100].map((v) => (
          <g key={v}>
            <line className={v === 0 ? 'axis' : 'grid'} x1={m.left} x2={width - m.right} y1={y(v)} y2={y(v)} />
            <text x={m.left - 8} y={y(v) + 4} textAnchor="end">{v}%</text>
          </g>
        ))}
        {cols.map((c, i) => (
          <g key={c.step.date} opacity={at === null || at === i ? 1 : 0.6}>
            {layers(c.step.target).map((l) => {
              // A 2px gap of surface between stacked fills.
              const top = y(l.to), bottom = y(l.from)
              const h = Math.max(0.5, bottom - top - (l.from > 0 ? 2 : 0))
              return <rect key={l.fund} x={c.from + gap / 2} y={top} width={Math.max(0.5, c.to - c.from - gap)} height={h} fill={sliceStyle(l.fund).color} />
            })}
          </g>
        ))}
        {cols.map((c, i) => (
          <rect
            key={c.step.date} x={c.from} y={m.top} width={Math.max(1, c.to - c.from)} height={height - m.top - m.bottom} fill="transparent" tabIndex={0}
            aria-label={`${fmtDate(c.step.date)}: ${describe(c.step)}`}
            onPointerEnter={() => setAt(i)} onPointerLeave={() => setAt(null)} onFocus={() => setAt(i)} onBlur={() => setAt(null)}
          />
        ))}
        {bars
          ? cols.map((c, i) => i % every === 0 && <text key={c.step.date} x={(c.from + c.to) / 2} y={height - m.bottom + 14} textAnchor="middle">{`’${c.step.date.slice(2, 4)}`}</text>)
          : (
            <>
              <text x={m.left} y={height - m.bottom + 14}>{fmtDate(steps[0].date)}</text>
              <text x={width - m.right} y={height - m.bottom + 14} textAnchor="end">{fmtDate(end || steps[steps.length - 1].date)}</text>
            </>
          )}
        <Band title="Winner" list={winners} y={bandY} left={m.left} compact={compact} />
        <Band title="Model" list={models} y={bandY + 16} left={m.left} compact={compact} short={(v) => (v === 'CPIGuided' ? 'CPI' : v === 'WeeklyRatio' ? 'WR' : v)} />
      </svg>
      {cur && (
        <div className="tip" style={mid > width / 2 ? { right: width - mid + 14 } : { left: mid + 14 }} role="status">
          <div className="when">{bars ? fmtDate(cur.step.date) : `From ${fmtDate(cur.step.date)}`}</div>
          {layers(cur.step.target).slice().reverse().map((l) => (
            <div className="line" key={l.fund}>
              <span className="swatch" style={{ background: sliceStyle(l.fund).color }} />
              <b>{points(l.weight, 1)}</b><span className="name">{l.fund}</span>
            </div>
          ))}
          <div className="line"><span className="name">{points(stocksOf(cur.step.target), 1)} stocks · {cur.step.model}{cur.step.winner ? ` · winner ${cur.step.winner}` : ''}</span></div>
        </div>
      )}
      <div className="legend">
        {used.filter((f) => !SLEEVE.includes(f)).reverse().map((f) => (
          <span key={f}><span className="swatch" style={{ background: sliceStyle(f).color }} />{f}</span>
        ))}
        {sleeveUsed.length > 0 && (
          <span><span className="swatch" style={{ background: sliceStyle(sleeveUsed[0]).color }} />Momentum winner ({sleeveUsed.join(', ')})</span>
        )}
      </div>
    </div>
  )
}

function describe(step) {
  const held = layers(step.target).slice().reverse().map((l) => `${points(l.weight, 1)} ${l.fund}`).join(', ')
  return `${held}; ${step.model}${step.winner ? `, winner ${step.winner}` : ''}`
}

// Band is a row of names under the plot, one per run of columns that share
// a value, with a tick where the value changes. A name is left out where
// its run is too narrow to hold it, and the whole band where most are.
function Band({ title, list, y, left, compact, short = (v) => v }) {
  const fits = (r) => r.to - r.from >= short(r.value).length * 7 + 4
  // Mostly ticks and few names is noise: the tooltip and the table carry
  // it instead.
  if (list.filter(fits).length * 2 < list.length) return null
  return (
    <g>
      {!compact && <text x={left - 8} y={y + 4} textAnchor="end">{title}</text>}
      {list.map((r, i) => {
        const w = r.to - r.from
        const name = w >= r.value.length * 7 + 6 ? r.value : w >= short(r.value).length * 7 + 4 ? short(r.value) : ''
        return (
          <g key={i}>
            {i > 0 && <line className="axis" x1={r.from} x2={r.from} y1={y - 6} y2={y + 6} />}
            {name && <text x={(r.from + r.to) / 2} y={y + 4} textAnchor="middle">{name}</text>}
          </g>
        )
      })}
    </g>
  )
}
