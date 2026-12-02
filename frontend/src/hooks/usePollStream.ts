import { useEffect, useRef, useState } from 'react'
import { API } from '../api/client'
import type { StreamEvent } from '../api/types'

export type StreamStatus = 'connecting' | 'open' | 'reconnecting'

// usePollStream subscribes to the poll's SSE feed. The browser's EventSource
// reconnects automatically; on every (re)connect the server sends a fresh
// `snapshot` event, so no state is lost across reconnects. The onEvent
// callback lives in a ref so changing closures don't resubscribe.
export function usePollStream(
  pollId: string,
  onEvent: (ev: StreamEvent) => void,
): StreamStatus {
  const [status, setStatus] = useState<StreamStatus>('connecting')
  const cbRef = useRef(onEvent)
  useEffect(() => {
    cbRef.current = onEvent
  })

  useEffect(() => {
    if (!pollId) return
    const es = new EventSource(`${API}/api/polls/${pollId}/stream`)

    es.onopen = () => setStatus('open')
    es.onerror = () => setStatus('reconnecting') // fires between retries too
    es.onmessage = (m) => {
      try {
        cbRef.current(JSON.parse(m.data) as StreamEvent)
      } catch {
        // ignore malformed frames; next snapshot will resync
      }
    }
    return () => es.close()
  }, [pollId])

  return status
}
