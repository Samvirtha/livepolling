import { useState } from 'react'
import type { FormEvent } from 'react'
import { api, ApiError } from '../api/client'
import type { Poll } from '../api/types'

interface Props {
  onCreated: (poll: Poll) => void
}

const MIN_OPTIONS = 2
const MAX_OPTIONS = 8

// CreatePollForm mirrors the server rules (3-200 question, 2-8 unique
// options, optional expiry <= 30 days) purely for fast feedback; the API
// validates for real.
export function CreatePollForm({ onCreated }: Props) {
  const [question, setQuestion] = useState('')
  const [options, setOptions] = useState<string[]>(['', ''])
  const [expiresLocal, setExpiresLocal] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const setOption = (i: number, v: string) =>
    setOptions((opts) => opts.map((o, j) => (j === i ? v : o)))

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setError('')

    const q = question.trim()
    if (q.length < 3 || q.length > 200) {
      return setError('Question must be 3–200 characters.')
    }
    const cleaned = options.map((o) => o.trim()).filter((o) => o.length > 0)
    if (cleaned.length < MIN_OPTIONS) return setError('Add at least 2 options.')
    if (cleaned.length > MAX_OPTIONS) return setError(`At most ${MAX_OPTIONS} options.`)
    const lower = new Set(cleaned.map((o) => o.toLowerCase()))
    if (lower.size !== cleaned.length) return setError('Options must be unique.')

    let expires_at: string | undefined
    if (expiresLocal) {
      const d = new Date(expiresLocal)
      if (Number.isNaN(d.getTime()) || d <= new Date()) {
        return setError('Expiry must be a future date and time.')
      }
      if (d > new Date(Date.now() + 30 * 24 * 3600 * 1000)) {
        return setError('Expiry can be at most 30 days ahead.')
      }
      expires_at = d.toISOString()
    }

    setBusy(true)
    try {
      const poll = await api<Poll>('/api/polls', {
        method: 'POST',
        body: { question: q, options: cleaned, expires_at },
      })
      onCreated(poll)
      setQuestion('')
      setOptions(['', ''])
      setExpiresLocal('')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Could not create the poll.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="panel" aria-labelledby="create-title">
      <h2 id="create-title">Create a poll</h2>
      <form onSubmit={submit} className="form">
        <label className="field">
          <span>Question</span>
          <input
            value={question}
            onChange={(e) => setQuestion(e.target.value)}
            placeholder="e.g. Which feature should we build next?"
            maxLength={200}
            required
          />
        </label>

        <fieldset className="field">
          <legend>Options ({options.length}/{MAX_OPTIONS})</legend>
          {options.map((o, i) => (
            <div className="option-row" key={i}>
              <input
                value={o}
                onChange={(e) => setOption(i, e.target.value)}
                placeholder={`Option ${i + 1}`}
                maxLength={100}
              />
              <button
                type="button"
                className="btn btn-ghost btn-icon"
                onClick={() => setOptions((opts) => opts.filter((_, j) => j !== i))}
                disabled={options.length <= MIN_OPTIONS}
                aria-label={`Remove option ${i + 1}`}
              >
                ×
              </button>
            </div>
          ))}
          <button
            type="button"
            className="btn btn-ghost"
            onClick={() => setOptions((opts) => [...opts, ''])}
            disabled={options.length >= MAX_OPTIONS}
          >
            + Add option
          </button>
        </fieldset>

        <label className="field">
          <span>Expiry <em className="muted">(optional)</em></span>
          <input
            type="datetime-local"
            value={expiresLocal}
            onChange={(e) => setExpiresLocal(e.target.value)}
          />
        </label>

        {error && (
          <p className="error" role="alert">
            {error}
          </p>
        )}
        <button type="submit" className="btn btn-primary" disabled={busy}>
          {busy ? 'Creating…' : 'Create poll'}
        </button>
      </form>
    </section>
  )
}
