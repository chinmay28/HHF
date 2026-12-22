import { useState } from 'react'
import { arcPath } from './scale.js'

// Donut shows how a whole is divided: one ring segment per slice, in the
// order given, starting at twelve o'clock. Slices are { key, label, value,
// color }; values are in any unit and are shown as shares of their sum.
// The center names the ring, or the slice under the pointer with its share.
// Identity never rests on color alone: the caller lists the slices by name
// beside the ring, and the ring carries the same list as its label.
export default function Donut({ slices, title, size = 148, format = (share) => `${(share * 100).toFixed(1)}%` }) {
  const [over, setOver] = useState(null)
  const shown = slices.filter((s) => s.value > 0)
  const total = shown.reduce((a, s) => a + s.value, 0)
  const r = size / 2
  const inner = r * 0.62
  let at = 0
  const arcs = shown.map((s) => {
    const share = s.value / total
    const arc = { ...s, share, d: arcPath(r, r, r - 1, inner, at, at + share) }
    at += share
    return arc
  })
  const focus = arcs.find((a) => a.key === over)
  const label = arcs.map((a) => `${a.label} ${format(a.share)}`).join(', ')
  return (
    <figure className="donut">
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} role="img" aria-label={`${title}: ${label || 'nothing'}`}>
        {total > 0
          ? arcs.map((a) => (
            <path
              key={a.key} d={a.d} fill={a.color} stroke="var(--surface)" strokeWidth="2" strokeLinejoin="round"
              opacity={focus && focus.key !== a.key ? 0.35 : 1}
              onPointerEnter={() => setOver(a.key)} onPointerLeave={() => setOver(null)}
            ><title>{`${a.label} ${format(a.share)}`}</title></path>
          ))
          : <circle cx={r} cy={r} r={(r - 1 + inner) / 2} fill="none" stroke="var(--surface-2)" strokeWidth={r - 1 - inner} />}
        <text x={r} y={r - 3} textAnchor="middle" className="donut-name">{focus ? focus.label : title}</text>
        <text x={r} y={r + 15} textAnchor="middle" className="donut-value">{focus ? format(focus.share) : total > 0 ? '' : 'none'}</text>
      </svg>
    </figure>
  )
}
