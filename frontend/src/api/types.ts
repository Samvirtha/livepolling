// Shared API shapes. Kept in one place so pages and components agree on
// what the backend sends (see backend/internal/handlers/polls.go).

export interface PollOption {
  index: number
  label: string
}

export interface Results {
  counts: Record<string, number>
  total: number
}

export interface Poll {
  id: string
  question: string
  options: PollOption[]
  created_at: string
  expires_at: string | null
  closed: boolean
  results?: Results
  viewers?: number
}

export interface TimelinePoint {
  minute: string
  count: number
}

// StreamEvent is the JSON payload pushed over SSE (see redisx.Event).
export interface StreamEvent {
  type: 'snapshot' | 'vote' | 'viewers' | 'closed' | 'deleted'
  counts?: Record<string, number>
  total?: number
  viewers?: number
}

export interface User {
  id: string
  email: string
  created_at: string
}
