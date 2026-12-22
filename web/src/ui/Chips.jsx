// Chips is a row of toggles that doubles as a chart's legend: each chip
// shows its series' line key, and pressing it shows or hides that series.
// It sits above the chart it scopes.
export default function Chips({ items, on, toggle, label }) {
  return (
    <div className="chips" role="group" aria-label={label}>
      {items.map((it) => (
        <button key={it.key} type="button" className="chip" aria-pressed={on.has(it.key)} onClick={() => toggle(it.key)}>
          <span className="key" style={{ borderTopColor: it.color, borderTopStyle: it.dash ? 'dashed' : 'solid' }} />
          {it.label}
        </button>
      ))}
    </div>
  )
}

// toggled returns a copy of a Set with one key flipped.
export function toggled(set, key) {
  const next = new Set(set)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  return next
}
