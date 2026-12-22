import { useState } from 'react'
import { useWidth } from './useWidth.js'
import { linear, niceTicks } from './scale.js'
import { date as fmtDate, fixed, monthName } from '../format.js'

// GapBars draws one column per month-end: the twelve-month return of
// CPIGuided less WeeklyRatio's, in points. A column wears the color of the
// model that led, so color is identity here and the sign says the same
// thing. The two hurdles that change the selection are dashed reference
// lines. Each column is its own hover and focus target.
export default function GapBars({ rows }) {
  const [ref, width] = useWidth()
  const [at, setAt] = useState(null)
  if (!rows.length) return <div className="chart" ref={ref} />

  const compact = width < 520
  const m = { top: 14, right: 84, bottom: 26, left: compact ? 40 : 48 }
  const H = 220
  const lo = Math.min(-1.5, ...rows.map((r) => r.gap)), hi = Math.max(1.5, ...rows.map((r) => r.gap))
  const t = niceTicks(lo, hi, 4)
  const y = linear(t.min, t.max, H - m.bottom, m.top)
  const band = (width - m.left - m.right) / rows.length
  const bw = Math.max(3, Math.min(24, band - 2))
  const x = (i) => m.left + band * i + band / 2
  const zero = y(0)
  const every = Math.ceil(rows.length / (compact ? 4 : 8))

  // A column grows from the zero line; its far end is rounded, its base square.
  const column = (i, gap) => {
    const top = y(gap), r = Math.min(4, Math.abs(top - zero), bw / 2)
    const l = x(i) - bw / 2, rt = x(i) + bw / 2, dir = gap >= 0 ? 1 : -1
    return `M${l} ${zero}V${top + r * dir}Q${l} ${top} ${l + r} ${top}H${rt - r}Q${rt} ${top} ${rt} ${top + r * dir}V${zero}Z`
  }
  const cur = at === null ? null : rows[at]

  return (
    <div className="chart" ref={ref}>
      <svg width={width} height={H} viewBox={`0 0 ${width} ${H}`} role="group" aria-label="Twelve-month return gap at each month-end, CPIGuided less WeeklyRatio, in points">
        {t.ticks.map((v) => (
          <g key={v}>
            <line className={v === 0 ? 'axis' : 'grid'} x1={m.left} x2={width - m.right} y1={y(v)} y2={y(v)} />
            <text x={m.left - 8} y={y(v) + 4} textAnchor="end">{v > 0 ? '+' : v < 0 ? '−' : ''}{Math.abs(v)}</text>
          </g>
        ))}
        {rows.map((r, i) => (
          <g key={r.date}>
            <path d={column(i, r.gap)} fill={r.gap >= 0 ? 'var(--s-cpi)' : 'var(--s-weekly)'} opacity={at === null || at === i ? 1 : 0.55} />
            <rect
              x={x(i) - band / 2} y={m.top} width={band} height={H - m.top - m.bottom} fill="transparent" tabIndex={0}
              aria-label={`${fmtDate(r.date)}: gap ${fixed(r.gap, 2)} points, ${r.model} selected`}
              onPointerEnter={() => setAt(i)} onPointerLeave={() => setAt(null)} onFocus={() => setAt(i)} onBlur={() => setAt(null)}
            />
            {i % every === 0 && <text x={x(i)} y={H - 8} textAnchor="middle">{monthName(r.date.slice(0, 7)).replace(/ 20/, " '")}</text>}
          </g>
        ))}
        {[1, -1].map((h) => <line key={h} className="ref" x1={m.left} x2={width - m.right} y1={y(h)} y2={y(h)} />)}
        <text x={width - m.right + 6} y={zero + 4}>switch at ±1</text>
      </svg>
      {cur && (
        <div className="tip" style={x(at) > width / 2 ? { right: width - x(at) + 14 } : { left: x(at) + 14 }} role="status">
          <div className="when">{fmtDate(cur.date)}</div>
          <div className="line"><b>{cur.gap > 0 ? '+' : ''}{fixed(cur.gap, 4)}</b><span className="name">points</span></div>
          <div className="line"><span className="name">{cur.model} selected</span></div>
        </div>
      )}
      <div className="legend">
        <span><span className="swatch" style={{ background: 'var(--s-cpi)' }} />CPIGuided ahead</span>
        <span><span className="swatch" style={{ background: 'var(--s-weekly)' }} />WeeklyRatio ahead</span>
      </div>
    </div>
  )
}
