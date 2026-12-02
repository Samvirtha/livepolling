import type { Poll, Results } from '../api/types'

const BAR_COLORS = ['#ff5c39', '#3ddc97', '#4f8cff', '#ffd23f', '#b388ff', '#ff7ac3', '#2ee6d6', '#ff9457']

interface Props {
  poll: Poll
  results: Results
  votedFor: number | null
  compact?: boolean
}

// Results renders one animated horizontal bar per option. Width transitions
// make updates feel alive; prefers-reduced-motion users get instant bars.
export function Results({ poll, results, votedFor, compact }: Props) {
  const total = Math.max(results.total, 1)
  return (
    <ul className={`results${compact ? ' results-compact' : ''}`} role="list">
      {poll.options.map((o) => {
        const count = results.counts[String(o.index)] ?? 0
        const pct = Math.round((count / total) * 100)
        const mine = votedFor === o.index
        const leader = count === Math.max(...poll.options.map((x) => results.counts[String(x.index)] ?? 0)) && count > 0
        return (
          <li key={o.index} className={`result-row${mine ? ' is-mine' : ''}`}>
            <div className="result-head">
              <span className="result-label">
                {o.label}
                {mine && <span className="chip chip-mine">Your vote</span>}
                {leader && !mine && <span className="chip chip-lead">Leading</span>}
              </span>
              <span className="result-num">
                <strong>{count}</strong> · {pct}%
              </span>
            </div>
            <div
              className="result-track"
              role="meter"
              aria-valuenow={pct}
              aria-valuemin={0}
              aria-valuemax={100}
              aria-label={`${o.label}: ${pct} percent, ${count} votes`}
            >
              <div
                className="result-bar"
                style={{
                  width: `${pct}%`,
                  background: BAR_COLORS[o.index % BAR_COLORS.length],
                }}
              />
            </div>
          </li>
        )
      })}
    </ul>
  )
}
