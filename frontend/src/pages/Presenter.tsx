import { useCallback, useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { api, ApiError } from '../api/client'
import type { Poll, StreamEvent } from '../api/types'
import { usePollStream } from '../hooks/usePollStream'
import { Results } from '../components/Results'
import { ShareCard } from '../components/ShareCard'
import { Watching } from '../components/PollBits'

// Presenter mode: a projection-friendly full-screen view with a large QR
// code and oversized animated bars. Reads the same SSE stream as the poll
// page, just with bigger type.
export function Presenter() {
  const { id = '' } = useParams()
  const [poll, setPoll] = useState<Poll | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    api<Poll>(`/api/polls/${id}`)
      .then(setPoll)
      .catch((err) => setError(err instanceof ApiError ? err.message : 'Could not load this poll.'))
  }, [id])

  const onEvent = useCallback((ev: StreamEvent) => {
    setPoll((p) => {
      if (!p) return p
      const next = { ...p }
      if (ev.type === 'closed') next.closed = true
      if (ev.viewers !== undefined) next.viewers = ev.viewers
      if (ev.counts !== undefined && ev.total !== undefined) {
        next.results = { counts: ev.counts, total: ev.total }
      }
      return next
    })
  }, [])

  const status = usePollStream(poll ? id : '', onEvent)

  if (error || !poll) {
    return (
      <main className="presenter">
        <div className="state-card">
          <h1>{error || 'Loading…'}</h1>
          <Link className="btn btn-primary" to="/">Back</Link>
        </div>
      </main>
    )
  }

  return (
    <main className="presenter">
      <header className="presenter-top">
        <Link to="/" className="wordmark wordmark-link">LIVE<span>POLLING</span></Link>
        {poll.closed && <span className="chip chip-closed">Closed</span>}
        <Watching viewers={poll.viewers ?? 0} status={status} />
        <Link className="btn btn-ghost" to={`/p/${id}`}>Exit presenter</Link>
      </header>

      <h1 className="presenter-question">{poll.question}</h1>

      <div className="presenter-body">
        <div className="presenter-results">
          {poll.results && <Results poll={poll} results={poll.results} votedFor={null} compact />}
          {poll.results && (
            <p className="presenter-total">
              <strong>{poll.results.total}</strong> {poll.results.total === 1 ? 'vote' : 'votes'}
            </p>
          )}
        </div>
        <ShareCard pollId={poll.id} large />
      </div>
    </main>
  )
}
