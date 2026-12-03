import { accessToken } from '../settings'
import { apiUrl, authHeaders } from './client'
import type { HelperEvent } from './types'

export type StreamStatus = 'connecting' | 'open' | 'reconnecting' | 'closed' | 'error'

export interface StreamCallbacks {
  onEvent(event: HelperEvent): void
  onStatus(status: StreamStatus, detail?: string): void
}

const MAX_BACKOFF_MS = 15_000
const BASE_BACKOFF_MS = 1_000

function sleep(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const timer = setTimeout(done, ms)
    signal.addEventListener('abort', done, { once: true })
    function done() {
      clearTimeout(timer)
      signal.removeEventListener('abort', done)
      resolve()
    }
  })
}

/** Parses one SSE frame block into id/event/data, ignoring comment lines. */
function parseFrame(block: string): { id: string; event: string; data: string } | null {
  let id = ''
  let event = ''
  const data: string[] = []
  for (const rawLine of block.split('\n')) {
    if (rawLine === '' || rawLine.startsWith(':')) continue
    const colon = rawLine.indexOf(':')
    const field = colon === -1 ? rawLine : rawLine.slice(0, colon)
    let value = colon === -1 ? '' : rawLine.slice(colon + 1)
    if (value.startsWith(' ')) value = value.slice(1)
    if (field === 'id') id = value
    else if (field === 'event') event = value
    else if (field === 'data') data.push(value)
  }
  if (data.length === 0) return null
  return { id, event, data: data.join('\n') }
}

/**
 * Subscribes to /sessions/{id}/events/stream with fetch + Bearer auth.
 *
 * EventSource cannot set an Authorization header, so the SSE body is read from
 * a streaming fetch instead. Reconnects resume from the last received seq via
 * `after`, matching the helper's Last-Event-ID support, so no event is skipped.
 *
 * Returns a stop function; call it on unmount.
 */
export function streamEvents(sessionId: string, after: number, callbacks: StreamCallbacks): () => void {
  const controller = new AbortController()
  const { signal } = controller
  let cursor = after
  let stopped = false
  let delay = BASE_BACKOFF_MS

  const stop = () => {
    if (stopped) return
    stopped = true
    controller.abort()
    callbacks.onStatus('closed')
  }

  void (async () => {
    let first = true
    while (!stopped) {
      callbacks.onStatus(first ? 'connecting' : 'reconnecting')
      first = false
      let retryable = true
      try {
        const response = await fetch(apiUrl(`/sessions/${encodeURIComponent(sessionId)}/events/stream`, { after: cursor }), {
          headers: authHeaders({ Accept: 'text/event-stream' }),
          cache: 'no-store',
          credentials: 'omit',
          redirect: 'error',
          signal
        })
        if (!response.ok) {
          // Coded, non-retryable failures.
          if (response.status === 401) {
            callbacks.onStatus('error', '访问令牌无效，实时流已停止。')
            return
          }
          if (response.status === 403) {
            callbacks.onStatus('error', 'helper 拒绝了该来源，实时流已停止。')
            return
          }
          if (response.status === 404) {
            callbacks.onStatus('error', '任务不存在，实时流已停止。')
            return
          }
          if (response.status === 429) {
            callbacks.onStatus('error', '实时连接数已达上限，请关闭其他标签页。')
            return
          }
          if (response.status === 400) {
            // Stale cursor (history was trimmed/replaced): replay from the start.
            cursor = 0
            retryable = true
          }
          throw new Error(`HTTP ${response.status}`)
        }
        if (!response.body) throw new Error('no body')
        callbacks.onStatus('open')
        delay = BASE_BACKOFF_MS
        const reader = response.body.getReader()
        const decoder = new TextDecoder()
        let buffer = ''
        for (;;) {
          const { done, value } = await reader.read()
          if (done) break
          buffer += decoder.decode(value, { stream: true })
          buffer = buffer.replace(/\r\n/g, '\n')
          let boundary = buffer.indexOf('\n\n')
          while (boundary !== -1) {
            const block = buffer.slice(0, boundary)
            buffer = buffer.slice(boundary + 2)
            const frame = parseFrame(block)
            if (frame) {
              let event: HelperEvent | null = null
              try {
                event = JSON.parse(frame.data) as HelperEvent
              } catch {
                event = null
              }
              if (event) {
                if (typeof event.seq === 'number' && event.seq > cursor) cursor = event.seq
                callbacks.onEvent(event)
              }
            }
            boundary = buffer.indexOf('\n\n')
          }
        }
        // The helper closes idle streams; reconnect from the cursor.
        retryable = true
      } catch (error) {
        if (stopped || signal.aborted) return
        if (error instanceof DOMException && error.name === 'AbortError') return
        retryable = true
      }
      if (stopped) return
      if (!retryable) return
      callbacks.onStatus('reconnecting', `${Math.round(delay / 1000)} 秒后重连`)
      await sleep(delay, signal)
      if (stopped) return
      delay = Math.min(delay * 2, MAX_BACKOFF_MS)
    }
  })()

  // Touch the token accessor so an empty token is reported by the caller, not
  // silently turned into an anonymous (always-401) stream.
  if (!accessToken()) {
    callbacks.onStatus('error', '尚未设置访问令牌。')
    controller.abort()
    return () => {}
  }

  return stop
}
