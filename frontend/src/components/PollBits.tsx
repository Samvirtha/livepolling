import type { Poll } from '../api/types'

// pollStatus derives the display state from closed + expiry.
export type PollStatus = 'live' | 'closed' | 'expired'

export function pollStatus(poll: Poll): PollStatus {
  if (poll.closed) return 'closed'
  if (poll.expires_at && new Date(poll.expires_at) < new Date()) return 'expired'
  return 'live'
}

export function StatusBadge({ poll }: { poll: Poll }) {
  const s = pollStatus(poll)
  const label = s === 'live' ? 'Live' : s === 'closed' ? 'Closed' : 'Expired'
  return <span className={`chip chip-${s}`}>{label}</span>
}

export function Watching({ viewers, status }: { viewers: number; status?: string }) {
  return (
    <span className="watching" title="People watching this page right now">
      <span className="watching-dot" data-status={status ?? 'open'} aria-hidden="true" />
      {viewers} watching
    </span>
  )
}
