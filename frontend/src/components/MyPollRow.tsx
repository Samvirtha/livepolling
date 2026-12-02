import { useState } from 'react'
import { api, downloadFile, ApiError } from '../api/client'
import type { Poll, TimelinePoint } from '../api/types'
import { StatusBadge, pollStatus } from './PollBits'
import { TimeChart } from './TimeChart'

interface Props {
  poll: Poll
  onChanged: (pollId: string, patch: Partial<Poll> | null) => void
}

// MyPollRow shows one owned poll: counts, status, and every management
// action (copy, present, stats, close, delete) with inline confirmation.
export function MyPollRow({ poll, onChanged }: Props) {
  const [copied, setCopied] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [error, setError] = useState('')
  const [showStats, setShowStats] = useState(false)
  const [timeline, setTimeline] = useState<TimelinePoint[] | null>(null)

  const shareUrl = `${window.location.origin}/p/${poll.id}`
  const status = pollStatus(poll)

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(shareUrl)
      setCopied(true)
      setTimeout(() => setCopied(false), 1600)
    } catch {
      window.prompt('Copy this link:', shareUrl)
    }
  }

  const close = async () => {
    setError('')
    try {
      await api<Poll>(`/api/polls/${poll.id}/close`, { method: 'POST' })
      onChanged(poll.id, { closed: true })
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Could not close the poll.')
    }
  }

  const remove = async () => {
    if (!confirmDelete) {
      setConfirmDelete(true)
      setTimeout(() => setConfirmDelete(false), 4000) // disarm after 4s
      return
    }
    try {
      await api<void>(`/api/polls/${poll.id}`, { method: 'DELETE' })
      onChanged(poll.id, null)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Could not delete the poll.')
      setConfirmDelete(false)
    }
  }

  const toggleStats = async () => {
    setShowStats((s) => !s)
    if (!timeline) {
      try {
        const res = await api<{ timeline: TimelinePoint[] }>(`/api/polls/${poll.id}/timeline`)
        setTimeline(res.timeline)
      } catch {
        setTimeline([])
      }
    }
  }

  return (
    <li className="poll-row">
      <div className="poll-row-main">
        <div className="poll-row-info">
          <p className="poll-question">{poll.question}</p>
          <p className="poll-meta">
            <StatusBadge poll={poll} />
            <span>{poll.results?.total ?? 0} votes</span>
            <span className="muted">created {new Date(poll.created_at).toLocaleDateString()}</span>
            {poll.expires_at && <span className="muted">expires {new Date(poll.expires_at).toLocaleString()}</span>}
          </p>
        </div>
        <div className="poll-row-actions">
          <button type="button" className="btn btn-ghost" onClick={copy}>
            {copied ? 'Copied!' : 'Copy link'}
          </button>
          <a className="btn btn-ghost" href={`/p/${poll.id}`}>
            Open
          </a>
          <a className="btn btn-ghost" href={`/p/${poll.id}/present`}>
            Present
          </a>
          <button type="button" className="btn btn-ghost" onClick={toggleStats} aria-expanded={showStats}>
            {showStats ? 'Hide stats' : 'Stats'}
          </button>
          {status === 'live' && (
            <button type="button" className="btn btn-warn" onClick={close}>
              Close poll
            </button>
          )}
          <button
            type="button"
            className={confirmDelete ? 'btn btn-danger btn-confirm' : 'btn btn-danger'}
            onClick={remove}
          >
            {confirmDelete ? 'Really delete?' : 'Delete'}
          </button>
        </div>
      </div>
      {error && <p className="error" role="alert">{error}</p>}
      {showStats && (
        <div className="poll-stats">
          <TimeChart points={timeline ?? []} />
          <button
            type="button"
            className="btn btn-ghost"
            onClick={() => downloadFile(`/api/polls/${poll.id}/votes.csv`, `poll-${poll.id}-votes.csv`)}
          >
            Download CSV
          </button>
        </div>
      )}
    </li>
  )
}
