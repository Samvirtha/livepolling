import { useCallback, useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { api, ApiError, getVotedOption, getVoterId, markVoted } from '../api/client'
import type { Poll, StreamEvent } from '../api/types'
import { usePollStream } from '../hooks/usePollStream'
import { Results } from '../components/Results'
import { ShareCard } from '../components/ShareCard'
import { pollStatus, Watching } from '../components/PollBits'

type Phase = 'loading' | 'ready' | 'deleted'

export function PollPage() {
  const { id = '' } = useParams()
  const [poll, setPoll] = useState<Poll | null>(null)
  const [phase, setPhase] = useState<Phase>('loading')
  const [loadError, setLoadError] = useState('')
  const [votedFor, setVotedFor] = useState<number | null>(() => getVotedOption(id))
  const [voteError, setVoteError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    api<Poll>(`/api/polls/${id}`)
      .then((p) => {
        setPoll(p)
        setPhase('ready')
      })
      .catch((err) => {
        setLoadError(err instanceof ApiError ? err.message : 'Could not load this poll.')
        setPhase('ready')
      })
  }, [id])

  // SSE handler: apply live events to local state without any refetch.
  const onEvent = useCallback(
    (ev: StreamEvent) => {
      if (ev.type === 'deleted') {
        setPhase('deleted')
        return
      }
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
    },
    [],
  )

  const status = usePollStream(phase === 'ready' ? id : '', onEvent)

  const vote = async (optionIndex: number) => {
    if (!poll || busy) return
    setBusy(true)
    setVoteError('')
    try {
      const res = await api<{ results: NonNullable<Poll['results']> }>(
        `/api/polls/${id}/vote`,
        { method: 'POST', body: { option_index: optionIndex, voter_id: getVoterId() } },
      )
      markVoted(id, optionIndex)
      setVotedFor(optionIndex)
      setPoll((p) => (p ? { ...p, results: res.results } : p))
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        // Already voted (other device/tab): the server is the truth.
        markVoted(id, optionIndex)
        setVotedFor(optionIndex)
        setVoteError('')
      } else if (err instanceof ApiError && err.status === 403) {
        setPoll((p) => (p ? { ...p, closed: true } : p))
      } else {
        setVoteError(err instanceof ApiError ? err.message : 'Could not record your vote.')
      }
    } finally {
      setBusy(false)
    }
  }

  if (phase === 'loading') {
    return (
      <main className="poll-page"><p className="muted">Loading poll…</p></main>
    )
  }

  if (phase === 'deleted') {
    return (
      <main className="poll-page">
        <div className="panel state-card">
          <h1>This poll was deleted</h1>
          <p className="muted">The owner removed it. Nothing to see here anymore.</p>
          <Link className="btn btn-primary" to="/">Go to LivePolling</Link>
        </div>
      </main>
    )
  }

  if (!poll) {
    return (
      <main className="poll-page">
        <div className="panel state-card">
          <h1>Poll not found</h1>
          <p className="muted">{loadError || 'Check the link you were sent.'}</p>
          <Link className="btn btn-primary" to="/">Go to LivePolling</Link>
        </div>
      </main>
    )
  }

  const state = pollStatus(poll)
  const hasVoted = votedFor !== null

  return (
    <main className="poll-page">
      <header className="topbar">
        <Link to="/" className="wordmark wordmark-link">LIVE<span>POLLING</span></Link>
        <div className="topbar-right">
          {state !== 'live' && <span className={`chip chip-${state}`}>{state === 'closed' ? 'Closed' : 'Expired'}</span>}
          <Watching viewers={poll.viewers ?? 0} status={status} />
        </div>
      </header>

      <div className="poll-grid">
        <section className="panel poll-main" aria-live="polite">
          <h1 className="poll-title">{poll.question}</h1>
          {status !== 'open' && (
            <p className="reconnect" role="status">Reconnecting to live updates…</p>
          )}

          {voteError && <p className="error" role="alert">{voteError}</p>}

          {!hasVoted && state === 'live' && (
            <div className="vote-options" role="group" aria-label="Cast your vote">
              {poll.options.map((o) => (
                <button
                  key={o.index}
                  type="button"
                  className="vote-btn"
                  onClick={() => vote(o.index)}
                  disabled={busy}
                >
                  <span className="vote-key" aria-hidden="true">{o.index + 1}</span>
                  {o.label}
                </button>
              ))}
              <p className="muted vote-hint">One vote per person. Results update live for everyone watching.</p>
            </div>
          )}

          {(hasVoted || state !== 'live') && poll.results && (
            <>
              {!hasVoted && state !== 'live' && (
                <p className="closed-note" role="status">
                  {state === 'closed' ? 'Voting is closed — here are the final results.' : 'This poll has expired — here are the final results.'}
                </p>
              )}
              {hasVoted && state !== 'live' && (
                <p className="closed-note" role="status">Voting has ended — here are the results.</p>
              )}
              <Results poll={poll} results={poll.results} votedFor={votedFor} />
              <p className="total-line">
                <strong>{poll.results.total}</strong> {poll.results.total === 1 ? 'vote' : 'votes'} so far
              </p>
            </>
          )}

          {state === 'live' && !hasVoted && poll.results && poll.results.total > 0 && (
            <p className="total-line muted">
              <strong>{poll.results.total}</strong> {poll.results.total === 1 ? 'person has' : 'people have'} voted — results appear after you vote.
            </p>
          )}
        </section>

        <ShareCard pollId={poll.id} />
      </div>
    </main>
  )
}
