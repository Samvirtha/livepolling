import { useEffect, useState } from 'react'
import { api, ApiError } from '../api/client'
import type { Poll } from '../api/types'
import { useAuth } from '../context/AuthContext'
import { CreatePollForm } from '../components/CreatePollForm'
import { MyPollRow } from '../components/MyPollRow'

export function Dashboard() {
  const { user, logout } = useAuth()
  const [polls, setPolls] = useState<Poll[] | null>(null)
  const [error, setError] = useState('')

  const load = () => {
    api<{ polls: Poll[] }>('/api/polls')
      .then((res) => setPolls(res.polls))
      .catch((err) => setError(err instanceof ApiError ? err.message : 'Could not load your polls.'))
  }

  useEffect(load, [])

  const onCreated = (poll: Poll) => {
    setPolls((ps) => (ps ? [poll, ...ps] : [poll]))
  }

  // patch=null removes the row (deleted); otherwise merge the change.
  const onChanged = (pollId: string, patch: Partial<Poll> | null) => {
    setPolls((ps) =>
      ps
        ? patch === null
          ? ps.filter((p) => p.id !== pollId)
          : ps.map((p) => (p.id === pollId ? { ...p, ...patch } : p))
        : ps,
    )
  }

  return (
    <main className="dash-page">
      <header className="topbar">
        <p className="wordmark">LIVE<span>POLLING</span></p>
        <div className="topbar-right">
          <span className="muted">{user?.email}</span>
          <button type="button" className="btn btn-ghost" onClick={logout}>
            Log out
          </button>
        </div>
      </header>

      <div className="dash-grid">
        <CreatePollForm onCreated={onCreated} />

        <section className="panel" aria-labelledby="mypolls-title">
          <h2 id="mypolls-title">Your polls</h2>
          {error && <p className="error" role="alert">{error}</p>}
          {polls === null && <p className="muted">Loading…</p>}
          {polls !== null && polls.length === 0 && (
            <div className="empty">
              <p className="empty-title">No polls yet</p>
              <p className="muted">Create your first poll on the left, share the link, and watch votes roll in live.</p>
            </div>
          )}
          {polls !== null && polls.length > 0 && (
            <ul className="poll-list" role="list">
              {polls.map((p) => (
                <MyPollRow key={p.id} poll={p} onChanged={onChanged} />
              ))}
            </ul>
          )}
        </section>
      </div>
    </main>
  )
}
