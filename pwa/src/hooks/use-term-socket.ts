import { useCallback, useEffect, useRef, useState } from 'react'
import type { ConnectionState } from '../components/connection-indicator'
import { apiBase } from '../utils/api-base'
import { reportLargePacketLoss } from '../utils/large-packet-loss'
import { refill, takeToken } from '../utils/spare-stream-token'
import {
  OPEN,
  openTermTransport,
  type TermTransport,
} from '../utils/term-transport'

// Server → client text frame on /api/mux/stream.
export type StreamControl =
  | {
      type: 'size'
      cols: number
      rows: number
      // herdr: whether this client now drives the pane size.
      driving?: boolean
      // Why driving stopped when the client did not ask it to.
      reason?: 'taken-over' | 'failed'
    }
  // herdr: the layout of the pane's tab changed (a split, a swap, a zoom).
  | { type: 'layout' }
  | { type: 'exit'; code?: number }
  | { type: 'error'; message?: string }

export interface TermSize {
  cols: number
  rows: number
}

interface Options {
  // Pane to stream. No connection is opened while it is undefined.
  paneId: string | undefined
  // Reconnect when paneId changes (herdr streams one pane per connection).
  // tmux attaches the whole session, so a new pane id is only used on the
  // next connect.
  followPane: boolean
  // Without followPane, reconnect when this changes (tmux: the session the
  // stream attaches to).
  streamKey?: string
  // A new value each time a snapshot still lists paneId. A stream that ended
  // with an exit frame (tmux: its session was closed, then made again)
  // reconnects once at the next value.
  paneSeen?: unknown
  // Size requested when the stream opens.
  getSize: () => TermSize | null
  // Waited for before getSize: the terminal's cell size may still change
  // (its renderer loading), and a size measured before would open a herdr
  // stream that drives the pane at a size the terminal then refits away from.
  sizeReady?: () => Promise<void> | undefined
  // Open already driving the pane size (herdr), so a reconnect does not start
  // at the desktop size only to switch at once.
  drive?: () => boolean
  // A person has the pane on screen here (a full client, the pane drawn, not
  // covered). Sent as a visible frame while the page is also in the
  // foreground: herdr-core marks the agent seen for every client.
  visible?: boolean
  onOutput: (data: Uint8Array) => void
  onControl?: (msg: StreamControl) => void
  // Called on every successful open, after the state becomes 'connected'.
  onOpen?: () => void
  // Fetch a token for the next stream once this one opens: only where the
  // role is known to be full (utils/spare-stream-token.ts).
  spareToken?: boolean
}

// Close code the server sends to a stream pushed out by a newer one. Not
// reconnecting stops two devices from evicting each other in a loop.
export const CLOSE_EVICTED = 4001
// A hidden page keeps its stream this long before closing it.
export const HIDDEN_CLOSE_MS = 30_000
// A stream that shows no output this long after it was created is dropped
// and retried. Every stream starts with a full redraw, so silence means the
// connection stalled; an open socket with no output means the small
// handshake got through and the large redraw did not.
export const STREAM_START_TIMEOUT_MS = 15_000
const BACKOFF_BASE_MS = 1000
export const BACKOFF_MAX_MS = 30_000

// Exponential backoff with jitter in [0.5, 1) of the step, capped.
export function backoffDelay(attempt: number): number {
  const step = Math.min(BACKOFF_MAX_MS, BACKOFF_BASE_MS * 2 ** attempt)
  return Math.round(step * (0.5 + Math.random() / 2))
}

export function streamURL(
  token: string,
  pane: string,
  size: TermSize | null,
  drive = false,
) {
  const proto = window.location.protocol === 'https:' ? 'wss' : 'ws'
  const q = new URLSearchParams({ token, pane })
  if (size) {
    q.set('cols', String(size.cols))
    q.set('rows', String(size.rows))
  }
  if (drive) q.set('drive', '1')
  return `${proto}://${window.location.host}${apiBase()}/stream?${q}`
}

const encoder = new TextEncoder()

export function useTermSocket({
  paneId,
  followPane,
  streamKey,
  paneSeen,
  getSize,
  sizeReady,
  drive,
  visible = false,
  onOutput,
  onControl,
  onOpen,
  spareToken = false,
}: Options) {
  // Which stream this is: a change of it, and only that, opens another one.
  // tmux's is the session, not the pane: its window indexes shift.
  const connectKey = followPane
    ? paneId
    : paneId
      ? `pane:${streamKey ?? ''}`
      : undefined
  // The state and the stream it is about
  const [live, setLive] = useState<{ stream?: string; state: ConnectionState }>(
    { state: 'connecting' },
  )
  // The stream the sockets are opened for, set as they are, not in the render
  const streamRef = useRef<string | undefined>(undefined)
  const setState = useCallback((state: ConnectionState) => {
    const stream = streamRef.current
    setLive((l) =>
      l.stream === stream && l.state === state ? l : { stream, state },
    )
  }, [])
  // Until the new stream's connect has run, live is still the old one's
  const state = live.stream === connectKey ? live.state : 'connecting'
  const wsRef = useRef<TermTransport | null>(null)
  // Bumped on every connect/teardown; callbacks of an older socket are ignored.
  const genRef = useRef(0)
  const attemptRef = useRef(0)
  const retryTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const hiddenTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const startTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  // Why the stream is closed on purpose: 'hidden' reopens when the page is
  // shown again; 'stopped' (process exited, evicted) waits for reconnect().
  const stopRef = useRef<'hidden' | 'stopped' | null>(null)
  // Set when the last stream ended with an exit frame; cleared by the next
  // connect, so each exit is retried at most once.
  const exitedRef = useRef(false)
  const paneRef = useRef(paneId)
  paneRef.current = paneId
  const visibleRef = useRef(visible)
  visibleRef.current = visible
  const spareTokenRef = useRef(spareToken)
  spareTokenRef.current = spareToken
  // What the current socket was last told; a new socket starts unseen.
  const sentVisibleRef = useRef(false)

  // Tell the server whether the pane is on screen, when that changed.
  const syncVisible = useCallback(() => {
    const ws = wsRef.current
    if (!ws || ws.readyState !== OPEN) return
    const on = visibleRef.current && document.visibilityState === 'visible'
    if (on === sentVisibleRef.current) return
    sentVisibleRef.current = on
    ws.send(JSON.stringify({ type: 'visible', on }))
  }, [])

  // Callbacks change every render; the socket reads the latest through a ref.
  const cbRef = useRef({
    getSize,
    sizeReady,
    drive,
    onOutput,
    onControl,
    onOpen,
  })
  cbRef.current = { getSize, sizeReady, drive, onOutput, onControl, onOpen }

  const clearStartTimer = useCallback(() => {
    if (startTimerRef.current) {
      clearTimeout(startTimerRef.current)
      startTimerRef.current = null
    }
  }, [])

  const teardown = useCallback(() => {
    genRef.current++
    if (retryTimerRef.current) {
      clearTimeout(retryTimerRef.current)
      retryTimerRef.current = null
    }
    clearStartTimer()
    const ws = wsRef.current
    wsRef.current = null
    if (ws) {
      ws.onopen = ws.onmessage = ws.onclose = ws.onerror = null
      ws.close()
    }
  }, [clearStartTimer])

  // fresh: a token fetched now, not the spare (a spare was just refused)
  const connect = useCallback(
    async (fresh = false) => {
      teardown()
      if (!paneRef.current) return
      stopRef.current = null
      exitedRef.current = false
      const gen = genRef.current
      setState('connecting')

      // teardown clears this timer, so it only fires for the current socket.
      const scheduleRetry = (next: ConnectionState) => {
        setState(next)
        retryTimerRef.current = setTimeout(
          connect,
          backoffDelay(attemptRef.current++),
        )
      }

      let token: string
      let usedSpare: boolean
      try {
        ;({ token, spare: usedSpare } = await takeToken(fresh !== true))
      } catch {
        if (gen === genRef.current) scheduleRetry('error')
        return
      }
      if (gen !== genRef.current) return
      const sized = cbRef.current.sizeReady?.()
      if (sized) {
        await sized
        if (gen !== genRef.current) return
      }
      // The pane is read once the token is in, not before: tmux's stream is
      // kept per session, so a window picked meanwhile (a link opened as the
      // page loads) reconnects nothing, and attaching the pane read before
      // would select its window again over that pick.
      const pane = paneRef.current
      // A pane gone meanwhile, before the effect that tears this connect down
      // has run: nothing opens, and the pane coming back connects again
      /* v8 ignore next */
      if (!pane) return

      const cb = cbRef.current
      const ws = openTermTransport(
        streamURL(token, pane, cb.getSize(), cb.drive?.() ?? false),
      )
      ws.binaryType = 'arraybuffer'
      wsRef.current = ws
      sentVisibleRef.current = false
      // Set by an exit frame so the following close does not reconnect.
      let exited = false
      let opened = false
      // teardown clears this timer, so it only fires for the current socket.
      startTimerRef.current = setTimeout(() => {
        startTimerRef.current = null
        const opened = ws.readyState === OPEN
        teardown()
        if (opened) reportLargePacketLoss()
        scheduleRetry('error')
      }, STREAM_START_TIMEOUT_MS)

      ws.onopen = () => {
        opened = true
        attemptRef.current = 0
        setState('connected')
        syncVisible()
        cbRef.current.onOpen?.()
        if (spareTokenRef.current) refill()
      }
      ws.onmessage = (ev: MessageEvent) => {
        if (typeof ev.data !== 'string') {
          clearStartTimer()
          cbRef.current.onOutput(new Uint8Array(ev.data as ArrayBuffer))
          return
        }
        let msg: StreamControl
        try {
          msg = JSON.parse(ev.data)
        } catch {
          return
        }
        if (msg.type === 'exit') exited = true
        cbRef.current.onControl?.(msg)
      }
      // teardown detaches these handlers, so they only run for the current socket.
      ws.onclose = (ev: CloseEvent) => {
        wsRef.current = null
        clearStartTimer()
        // A spare refused (expired, or the server restarted and forgot it)
        // looks like any failed handshake: try once at once with a fresh
        // token. Only an open fetches a spare, so a server that stays down
        // costs one request more than before, not one per retry.
        if (!opened && usedSpare) {
          connect(true)
          return
        }
        if (ev.code === CLOSE_EVICTED || exited) {
          stopRef.current = 'stopped'
          exitedRef.current = exited
          setState(exited ? 'exited' : 'evicted')
          return
        }
        scheduleRetry('disconnected')
      }
    },
    [teardown, clearStartTimer, syncVisible, setState],
  )

  // Open on mount and when the pane first becomes known; follow pane changes
  // only when asked.
  useEffect(() => {
    streamRef.current = connectKey
    if (!connectKey) {
      setState('connecting')
      return
    }
    attemptRef.current = 0
    connect()
    return teardown
  }, [connectKey, connect, teardown, setState])

  // An exited stream whose pane is still listed reconnects, once per exit.
  useEffect(() => {
    if (paneSeen === undefined || !exitedRef.current) return
    attemptRef.current = 0
    connect()
  }, [paneSeen, connect])

  // Close a stream hidden for a while; reopen it when the page is shown again
  // or the network comes back. A socket can look open after it died: mobile
  // browsers freeze timers in the background (the close timer never fires)
  // and a network switch leaves the old connection half-open. Both cases
  // reconnect unconditionally.
  useEffect(() => {
    let hiddenAt: number | null = null
    let wentOffline = false
    const clearHidden = () => {
      if (hiddenTimerRef.current) {
        clearTimeout(hiddenTimerRef.current)
        hiddenTimerRef.current = null
      }
    }
    const reopen = () => {
      attemptRef.current = 0
      connect()
    }
    const onVisibility = () => {
      syncVisible()
      if (document.visibilityState === 'hidden') {
        clearHidden()
        hiddenAt = Date.now()
        hiddenTimerRef.current = setTimeout(() => {
          if (stopRef.current === 'stopped') return
          teardown()
          stopRef.current = 'hidden'
          setState('disconnected')
        }, HIDDEN_CLOSE_MS)
        return
      }
      clearHidden()
      const longHidden =
        hiddenAt !== null && Date.now() - hiddenAt >= HIDDEN_CLOSE_MS
      hiddenAt = null
      if (stopRef.current === 'stopped') return
      if (longHidden || !wsRef.current) reopen()
    }
    const onOffline = () => {
      wentOffline = true
    }
    const onOnline = () => {
      const forced = wentOffline
      wentOffline = false
      if (
        document.visibilityState === 'hidden' ||
        stopRef.current === 'stopped'
      )
        return
      if (forced || !wsRef.current) reopen()
    }
    document.addEventListener('visibilitychange', onVisibility)
    window.addEventListener('offline', onOffline)
    window.addEventListener('online', onOnline)
    return () => {
      clearHidden()
      document.removeEventListener('visibilitychange', onVisibility)
      window.removeEventListener('offline', onOffline)
      window.removeEventListener('online', onOnline)
    }
  }, [connect, teardown, syncVisible, setState])

  // The pane shown or hidden on the page (another view, another pane)
  // biome-ignore lint/correctness/useExhaustiveDependencies: visibleRef carries it
  useEffect(() => {
    syncVisible()
  }, [visible, syncVisible])

  const send = useCallback((data: string | Uint8Array<ArrayBuffer>) => {
    const ws = wsRef.current
    if (!ws || ws.readyState !== OPEN) return false
    ws.send(typeof data === 'string' ? encoder.encode(data) : data)
    return true
  }, [])

  const sendResize = useCallback((size: TermSize) => {
    const ws = wsRef.current
    if (!ws || ws.readyState !== OPEN) return
    ws.send(JSON.stringify({ type: 'resize', ...size }))
  }, [])

  // Ask to drive the pane size (herdr), or give it back.
  const sendDrive = useCallback((on: boolean) => {
    const ws = wsRef.current
    if (!ws || ws.readyState !== OPEN) return
    ws.send(JSON.stringify({ type: 'drive', on }))
  }, [])

  const reconnect = useCallback(() => {
    attemptRef.current = 0
    connect()
  }, [connect])

  return { state, stream: connectKey, send, sendResize, sendDrive, reconnect }
}
