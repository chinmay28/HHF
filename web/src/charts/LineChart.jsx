import { useMemo, useState } from 'react'
import { useWidth } from './useWidth.js'
import { linear, log, niceTicks, logTicks, dateTicks, nearestIndex, valueAt, labelsFit } from './scale.js'
import { date as fmtDate, fromDayNumber } from '../format.js'

// LineChart draws one or more series over dates on a single y axis.
//
//   series    [{ key, label, color, dash?, points: [{ x: dayNumber, y }] }]
//   format    y value → text for axis ticks; tip → text for the tooltip
//   logScale  equal distances are equal percentage changes (needs y > 0)
//   area      wash under the first series (use for a single series)
//   refs      [{ y, label }] dashed reference lines, named at their end
//   zero      keep this y value inside the axis (0 for returns, say)
//   legend    false when the caller draws its own (toggle chips, say)
//   onSelect  called with [x0, x1] when a span is dragged over with a mouse
//   onReset   called on a double click
//
// The pointer never has to find a line: a crosshair snaps to the nearest
// date and one tooltip lists every series there. Arrow keys do the same
// from the keyboard. Several series are named at their ends when the ends
// sit far enough apart to label without collisions, and by a legend under
// the chart otherwise; a single series is named by the chart's title.
export default function LineChart({ series, format, tip, logScale = false, area = false, refs = [], zero, height = 280, label, legend = true, onSelect, onReset }) {
  const [ref, width] = useWidth()
  const [hover, setAt] = useState(null) // index into xs, or null
  const [drag, setDrag] = useState(null) // { a, b } in pixels while a span is dragged over

  const model = useMemo(() => {
    const drawn = series.filter((s) => s.points.length > 0)
    const xs = [...new Set(drawn.flatMap((s) => s.points.map((p) => p.x)))].sort((a, b) => a - b)
    let lo = Infinity, hi = -Infinity
    for (const s of drawn) for (const p of s.points) { if (p.y < lo) lo = p.y; if (p.y > hi) hi = p.y }
    for (const r of refs) { lo = Math.min(lo, r.y); hi = Math.max(hi, r.y) }
    if (zero !== undefined) { lo = Math.min(lo, zero); hi = Math.max(hi, zero) }
    return { drawn, xs, lo, hi }
  }, [series, refs, zero])

  const { drawn, xs, lo, hi } = model
  // The dates can change under the pointer (a new window, a series hidden),
  // so the index is held to what is drawn now.
  const at = hover === null || !xs.length ? null : Math.min(hover, xs.length - 1)
  if (!drawn.length || xs.length < 2) {
    return <div className="chart" ref={ref}><p className="empty">Not enough data to draw yet.</p></div>
  }

  const compact = width < 520
  const H = compact ? Math.min(height, 230) : height
  const top = 12, bottom = 26

  // The y scale does not depend on the side margins, so it is settled
  // first: where the lines end decides whether they can be named there.
  let ticks, y
  if (logScale) {
    const a = lo * 0.95, b = hi * 1.05
    ticks = logTicks(a, b)
    y = log(a, b, H - bottom, top)
  } else {
    const t = niceTicks(lo, hi, compact ? 4 : 5)
    ticks = t.ticks
    y = linear(t.min, t.max, H - bottom, top)
  }
  const ends = drawn.map((s) => y(s.points[s.points.length - 1].y))
  // One series is named by the chart's title. Several are named at their
  // ends when there is room, and by a legend when there is not.
  const showNames = drawn.length > 1 && drawn.length <= 4 && !compact && !refs.length && labelsFit(ends)
  const showLegend = legend && drawn.length > 1 && !showNames
  const refsOutside = refs.length > 0 && !compact
  const longest = (list) => Math.max(...list.map((t) => t.length))
  const m = {
    top, bottom, left: compact ? 44 : 54,
    right: showNames ? Math.min(170, 14 + longest(drawn.map((s) => s.label)) * 6.6)
      : refsOutside ? 12 + longest(refs.map((r) => r.label)) * 6.2 : 14,
  }
  const x = linear(xs[0], xs[xs.length - 1], m.left, width - m.right)
  const xt = dateTicks(xs[0], xs[xs.length - 1], compact ? 3 : 6)

  const path = (pts) => pts.map((p, i) => `${i ? 'L' : 'M'}${x(p.x).toFixed(1)} ${y(p.y).toFixed(1)}`).join('')

  const px = (e) => {
    const box = e.currentTarget.getBoundingClientRect()
    return Math.max(m.left, Math.min(width - m.right, e.clientX - box.left))
  }
  const move = (e) => {
    setAt(nearestIndex(xs, x.invert(px(e))))
    if (drag) setDrag({ a: drag.a, b: px(e) })
  }
  // Only a mouse drags out a span: a finger dragging across a chart is
  // reading it, or scrolling the page.
  const down = (e) => {
    move(e)
    if (onSelect && e.pointerType === 'mouse' && e.button === 0) {
      e.currentTarget.setPointerCapture?.(e.pointerId)
      setDrag({ a: px(e), b: px(e) })
    }
  }
  const up = () => {
    if (!drag) return
    setDrag(null)
    if (Math.abs(drag.b - drag.a) < 8) return // a click, not a drag
    const a = xs[nearestIndex(xs, x.invert(Math.min(drag.a, drag.b)))]
    const b = xs[nearestIndex(xs, x.invert(Math.max(drag.a, drag.b)))]
    if (b > a) onSelect([a, b])
  }
  const key = (e) => {
    if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
      e.preventDefault()
      const cur = at ?? xs.length - 1
      setAt(Math.max(0, Math.min(xs.length - 1, cur + (e.key === 'ArrowLeft' ? -1 : 1))))
    } else if (e.key === 'Escape') setAt(null)
  }
  const cx = at === null ? null : x(xs[at])
  const rows = at === null ? [] : drawn.map((s) => ({ s, v: valueAt(s.points, xs[at]) })).filter((r) => r.v !== null)
  const base = y(logScale ? ticks[0] ?? lo : Math.max(Math.min(0, hi), lo))

  return (
    <div className="chart" ref={ref}>
      <svg
        width={width} height={H} viewBox={`0 0 ${width} ${H}`} role="img" tabIndex={0}
        aria-label={`${label}. Use the left and right arrow keys to read values.`}
        onPointerMove={move} onPointerDown={down} onPointerUp={up} onPointerCancel={() => setDrag(null)}
        onPointerLeave={() => { if (!drag) setAt(null) }} onDoubleClick={onReset}
        style={onSelect ? { cursor: 'crosshair' } : undefined}
        onKeyDown={key} onFocus={() => setAt((v) => v ?? xs.length - 1)} onBlur={() => setAt(null)}
      >
        {ticks.map((t) => (
          <g key={t}>
            <line className="grid" x1={m.left} x2={width - m.right} y1={y(t)} y2={y(t)} />
            <text x={m.left - 8} y={y(t) + 4} textAnchor="end">{format(t)}</text>
          </g>
        ))}
        <line className="axis" x1={m.left} x2={width - m.right} y1={H - m.bottom} y2={H - m.bottom} />
        {xt.length > 0
          ? xt.map((t) => <text key={t.x} x={x(t.x)} y={H - 8} textAnchor="middle">{t.label}</text>)
          : [xs[0], xs[xs.length - 1]].map((d, i) => (
            <text key={d} x={x(d)} y={H - 8} textAnchor={i ? 'end' : 'start'}>{fmtDate(fromDayNumber(d))}</text>
          ))}
        {refs.map((r) => (
          <g key={r.label}>
            <line className="ref" x1={m.left} x2={width - m.right} y1={y(r.y)} y2={y(r.y)} />
            {refsOutside && <text x={width - m.right + 6} y={y(r.y) + 4}>{r.label}</text>}
          </g>
        ))}
        {area && (
          <path
            d={`${path(drawn[0].points)}L${x(drawn[0].points[drawn[0].points.length - 1].x).toFixed(1)} ${base}L${x(drawn[0].points[0].x).toFixed(1)} ${base}Z`}
            fill={drawn[0].color} opacity="0.1"
          />
        )}
        {drawn.map((s) => (
          <path
            key={s.key} d={path(s.points)} fill="none" stroke={s.color} strokeWidth="2"
            strokeLinejoin="round" strokeLinecap="round" strokeDasharray={s.dash || undefined}
          />
        ))}
        {drawn.map((s, i) => {
          const p = s.points[s.points.length - 1]
          return (
            <g key={s.key}>
              <circle className="ring" cx={x(p.x)} cy={ends[i]} r="4" fill={s.color} />
              {showNames && <text className="endlabel" x={x(p.x) + 9} y={ends[i] + 4}>{s.label}</text>}
            </g>
          )
        })}
        {drag && Math.abs(drag.b - drag.a) >= 2 && (
          <rect className="brush" x={Math.min(drag.a, drag.b)} y={m.top} width={Math.abs(drag.b - drag.a)} height={H - m.bottom - m.top} />
        )}
        {cx !== null && (
          <g>
            <line className="cross" x1={cx} x2={cx} y1={m.top} y2={H - m.bottom} />
            {rows.map(({ s, v }) => <circle key={s.key} className="ring" cx={cx} cy={y(v)} r="4.5" fill={s.color} />)}
          </g>
        )}
      </svg>
      {refs.length > 0 && !refsOutside && (
        // On a narrow chart there is no margin to name the dashed lines in.
        <div className="legend"><span><span className="linekey" style={{ borderColor: 'var(--ink-2)', borderTopStyle: 'dashed' }} />{refs.map((r) => r.label).join(' · ')}</span></div>
      )}
      {showLegend && (
        <div className="legend">
          {drawn.map((s) => (
            <span key={s.key}><span className="linekey" style={{ borderColor: s.color, borderTopStyle: s.dash ? 'dashed' : 'solid' }} />{s.label}</span>
          ))}
        </div>
      )}
      {cx !== null && (
        <div className="tip" style={cx > width / 2 ? { right: width - cx + 12 } : { left: cx + 12 }} role="status">
          <div className="when">{fmtDate(fromDayNumber(xs[at]))}</div>
          {rows.map(({ s, v }) => (
            <div className="line" key={s.key}>
              <span className="linekey" style={{ borderColor: s.color, borderTopStyle: s.dash ? 'dashed' : 'solid' }} />
              <b>{(tip || format)(v)}</b>
              <span className="name">{s.label}</span>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
