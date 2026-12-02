// Tiny fetch wrapper: JSON in/out, Bearer token attached, typed errors.
// VITE_API_URL is empty in the Docker/nginx setup (same origin, proxied)
// and http://localhost:8080 during Vite dev.

export const API: string = import.meta.env.VITE_API_URL ?? ''

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

const TOKEN_KEY = 'lp_token'
const VOTER_KEY = 'lp_voter'

export function getToken(): string {
  return localStorage.getItem(TOKEN_KEY) ?? ''
}

export function setToken(token: string): void {
  if (token) localStorage.setItem(TOKEN_KEY, token)
  else localStorage.removeItem(TOKEN_KEY)
}

// getVoterId returns a stable random id per browser so anonymous visitors
// can only vote once per poll (the DB unique index enforces it for real).
export function getVoterId(): string {
  let id = localStorage.getItem(VOTER_KEY)
  if (!id) {
    id = crypto.randomUUID().replaceAll('-', '').slice(0, 24)
    localStorage.setItem(VOTER_KEY, id)
  }
  return id
}

export function markVoted(pollId: string, optionIndex: number): void {
  localStorage.setItem(`lp_voted_${pollId}`, String(optionIndex))
}

export function getVotedOption(pollId: string): number | null {
  const v = localStorage.getItem(`lp_voted_${pollId}`)
  return v === null ? null : Number(v)
}

interface Opts {
  method?: string
  body?: unknown
}

export async function api<T>(path: string, opts: Opts = {}): Promise<T> {
  const headers: Record<string, string> = {}
  if (opts.body !== undefined) headers['Content-Type'] = 'application/json'
  const token = getToken()
  if (token) headers['Authorization'] = `Bearer ${token}`

  let res: Response
  try {
    res = await fetch(`${API}${path}`, {
      method: opts.method ?? 'GET',
      headers,
      body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
    })
  } catch {
    throw new ApiError(0, 'Network error — is the API reachable?')
  }

  if (res.status === 204) return undefined as T

  const text = await res.text()
  let payload: unknown = null
  try {
    payload = text ? JSON.parse(text) : null
  } catch {
    // non-JSON (e.g. CSV) — handled by callers that need raw text
  }

  if (!res.ok) {
    const msg =
      payload && typeof payload === 'object' && 'error' in payload
        ? String((payload as { error: unknown }).error)
        : `Request failed (${res.status})`
    throw new ApiError(res.status, msg)
  }
  return payload as T
}

// downloadFile fetches an authenticated file (CSV export) and saves it,
// because plain <a href> links cannot carry the Authorization header.
export async function downloadFile(path: string, filename: string): Promise<void> {
  const res = await fetch(`${API}${path}`, {
    headers: { Authorization: `Bearer ${getToken()}` },
  })
  if (!res.ok) throw new ApiError(res.status, 'Download failed')
  const blob = await res.blob()
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}
