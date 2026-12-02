import type { TimelinePoint } from '../api/types'

interface Props {
  points: TimelinePoint[]
}

// TimeChart is a hand-rolled SVG area chart of cumulative votes over time.
// Deliberately dependency-free: the shape is simple and a chart library
// would outweigh the feature.
export function TimeChart({ points }: Props) {
  if (points.length === 0) {
    return <p className="muted">No votes yet — the chart appears once votes arrive.</p>
  }

  const W = 560
  const H = 180
  const PAD = { l: 34, r: 10, t: 10, b: 24 }

  // Build the cumulative series in one pure pass over the points.
  const series = points.reduce<{ t: number; v: number }[]>((acc, p) => {
    const prev = acc.length === 0 ? 0 : acc[acc.length - 1].v
    acc.push({ t: new Date(p.minute).getTime(), v: prev + p.count })
    return acc
  }, [])
  const t0 = series[0].t
  const t1 = series[series.length - 1].t || t0 + 1
  const vMax = Math.max(series[series.length - 1].v, 1)

  const x = (t: number) => PAD.l + ((t - t0) / Math.max(t1 - t0, 1)) * (W - PAD.l - PAD.r)
  const y = (v: number) => H - PAD.b - (v / vMax) * (H - PAD.t - PAD.b)

  const path = series.map((s, i) => `${i === 0 ? 'M' : 'L'}${x(s.t).toFixed(1)},${y(s.v).toFixed(1)}`).join(' ')
  const area = `${path} L${x(series[series.length - 1].t).toFixed(1)},${H - PAD.b} L${x(t0).toFixed(1)},${H - PAD.b} Z`

  const fmt = (t: number) =>
    new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  const labelEvery = Math.max(1, Math.floor(series.length / 5))

  return (
    <figure className="timechart">
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label="Cumulative votes over time">
        {[0.25, 0.5, 0.75].map((f) => (
          <line key={f} x1={PAD.l} x2={W - PAD.r} y1={y(vMax * f)} y2={y(vMax * f)} className="grid" />
        ))}
        <line x1={PAD.l} x2={W - PAD.r} y1={H - PAD.b} y2={H - PAD.b} className="axis" />
        <path d={area} className="area" />
        <path d={path} className="line" />
        {series.map((s, i) =>
          i % labelEvery === 0 ? (
            <text key={s.t} x={x(s.t)} y={H - 6} className="tick" textAnchor="middle">
              {fmt(s.t)}
            </text>
          ) : null,
        )}
        <text x={PAD.l - 6} y={PAD.t + 8} className="tick" textAnchor="end">
          {vMax}
        </text>
      </svg>
      <figcaption className="muted">Cumulative votes over time (UTC minutes)</figcaption>
    </figure>
  )
}
