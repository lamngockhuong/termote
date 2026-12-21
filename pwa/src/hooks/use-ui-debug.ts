import { useCallback, useEffect, useRef, useState } from 'react'
import { LOCAL_API } from '../utils/api-base'
import {
  subscribeUiDebug,
  turnUiDebugOff,
  turnUiDebugOn,
  UI_DEBUG_PAGE_ID,
  uiDebugUntil,
} from '../utils/ui-debug'
import {
  blockedOf,
  clip,
  displayMode,
  fieldKind,
  measureLayout,
  messageOf,
  removeUiDebugProbe,
  sourceOf,
  type UiDebugNumbers,
  type UiDebugStrings,
} from '../utils/ui-debug-measure'
import { type RequestError, requestError } from './use-mux-api'

export type UiDebugEvent =
  | 'on'
  | 'extend'
  | 'off'
  | 'snapshot'
  | 'vv-resize'
  | 'vv-scroll'
  | 'resize'
  | 'orientation'
  | 'kb-shown'
  | 'kb-hidden'
  | 'focus-in'
  | 'focus-out'
  | 'error'
  | 'rejection'
  | 'csp'

interface Entry {
  t: number
  ev: UiDebugEvent
  m: UiDebugNumbers
  s?: UiDebugStrings
}

// Sent every 2 s, at most 50 entries at a time (the server's limit); at
// most 200 wait, the oldest dropped first and counted in the next entry.
export const UI_DEBUG_FLUSH_MS = 2000
const BATCH = 50
const QUEUE = 200
// A burst of the same event (a scroll) is kept to one entry each 200 ms,
// and its last one.
export const UI_DEBUG_THROTTLE_MS = 200

// Sends entries to this server, whatever machine the page has open.
export async function sendUiDebug(entries: Entry[]): Promise<void> {
  const res = await fetch(`${LOCAL_API}/debug/ui`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ page: UI_DEBUG_PAGE_ID, entries }),
  })
  if (!res.ok) throw await requestError(res)
}

interface Options {
  keyboardVisible: boolean
  keyboardHeight: number
  // The server refused the entries for good (view_only, signed out, the
  // mode not available there): the mode is turned off, and this tells why.
  onRefused: (err: RequestError) => void
}

export interface UiDebug {
  // When the mode ends, in ms since the epoch; 0 while it is off
  until: number
  // Turns it on, or extends it, for two hours from now
  turnOn: () => void
  turnOff: () => void
}

export function useUiDebug({
  keyboardVisible,
  keyboardHeight,
  onRefused,
}: Options): UiDebug {
  const [until, setUntil] = useState(() => uiDebugUntil())
  const on = until > 0
  const queue = useRef<Entry[]>([])
  const dropped = useRef(0)
  const refused = useRef(onRefused)
  refused.current = onRefused

  // Entries that will not be sent are counted, with the ones they told of.
  const lost = useCallback((entries: Entry[]) => {
    for (const e of entries) dropped.current += 1 + (e.m.dropped ?? 0)
  }, [])

  const record = useCallback(
    (ev: UiDebugEvent, m: UiDebugNumbers = {}, s?: UiDebugStrings) => {
      const entry: Entry = {
        t: Math.round(performance.now() * 100) / 100,
        ev,
        m: { ...measureLayout(), ...m },
      }
      if (s) entry.s = s
      if (dropped.current) {
        entry.m.dropped = dropped.current
        dropped.current = 0
      }
      queue.current.push(entry)
      if (queue.current.length > QUEUE) {
        lost(queue.current.splice(0, queue.current.length - QUEUE))
      }
    },
    [lost],
  )

  // One batch, after the one before it has gone: two never overlap, so
  // the lines reach the log in their order.
  const sending = useRef<Promise<void>>(Promise.resolve())
  const sendBatch = useCallback(async () => {
    const batch = queue.current.splice(0, BATCH)
    if (batch.length === 0) return
    try {
      await sendUiDebug(batch)
    } catch (e) {
      const err = e as RequestError
      if ([401, 403, 503].includes(err.status)) {
        queue.current = []
        turnUiDebugOff()
        refused.current(err)
        return
      }
      // Rate limited, or the network: these entries are lost, and counted.
      lost(batch)
    }
  }, [lost])
  const flush = useCallback(() => {
    sending.current = sending.current.then(sendBatch)
    return sending.current
  }, [sendBatch])

  // Follows the mode, here and in other tabs, and ends it on time.
  useEffect(() => subscribeUiDebug(() => setUntil(uiDebugUntil())), [])
  useEffect(() => {
    if (!on) return
    const timer = setTimeout(
      () => turnUiDebugOff(),
      Math.max(0, until - Date.now()),
    )
    return () => clearTimeout(timer)
  }, [on, until])

  // While on: the events, and the entries sent every 2 s.
  useEffect(() => {
    if (!on) return
    const last = new Map<UiDebugEvent, number>()
    const pending = new Map<UiDebugEvent, ReturnType<typeof setTimeout>>()
    const throttled = (ev: UiDebugEvent) => () => {
      if (pending.has(ev)) return
      const wait =
        (last.get(ev) ?? -Infinity) + UI_DEBUG_THROTTLE_MS - Date.now()
      const fire = () => {
        pending.delete(ev)
        last.set(ev, Date.now())
        record(ev)
      }
      if (wait <= 0) fire()
      else pending.set(ev, setTimeout(fire, wait))
    }
    const vv = window.visualViewport
    const onVvResize = throttled('vv-resize')
    const onVvScroll = throttled('vv-scroll')
    const onResize = throttled('resize')
    const onOrientation = () => record('orientation')
    const onFocus = (ev: 'focus-in' | 'focus-out') => (e: FocusEvent) => {
      const field = fieldKind(e.target)
      if (field) record(ev, {}, { field: clip('field', field) })
    }
    const onFocusIn = onFocus('focus-in')
    const onFocusOut = onFocus('focus-out')
    const onError = (e: ErrorEvent) =>
      record(
        'error',
        { line: e.lineno || 0, col: e.colno || 0 },
        {
          msg: clip('msg', messageOf(String(e.message ?? ''))),
          src: clip('src', sourceOf(e.filename ?? '')),
        },
      )
    const onRejection = (e: PromiseRejectionEvent) =>
      record(
        'rejection',
        {},
        {
          msg: clip(
            'msg',
            messageOf(
              e.reason instanceof Error ? e.reason.message : String(e.reason),
            ),
          ),
        },
      )
    const onCsp = (e: SecurityPolicyViolationEvent) =>
      record(
        'csp',
        { line: e.lineNumber || 0, col: e.columnNumber || 0 },
        {
          dir: clip('dir', e.violatedDirective ?? ''),
          blocked: clip('blocked', blockedOf(e.blockedURI ?? '')),
          src: clip('src', sourceOf(e.sourceFile ?? '')),
        },
      )
    vv?.addEventListener('resize', onVvResize)
    vv?.addEventListener('scroll', onVvScroll)
    window.addEventListener('resize', onResize)
    window.addEventListener('orientationchange', onOrientation)
    document.addEventListener('focusin', onFocusIn)
    document.addEventListener('focusout', onFocusOut)
    window.addEventListener('error', onError)
    window.addEventListener('unhandledrejection', onRejection)
    document.addEventListener('securitypolicyviolation', onCsp)
    const timer = setInterval(() => void flush(), UI_DEBUG_FLUSH_MS)
    return () => {
      vv?.removeEventListener('resize', onVvResize)
      vv?.removeEventListener('scroll', onVvScroll)
      window.removeEventListener('resize', onResize)
      window.removeEventListener('orientationchange', onOrientation)
      document.removeEventListener('focusin', onFocusIn)
      document.removeEventListener('focusout', onFocusOut)
      window.removeEventListener('error', onError)
      window.removeEventListener('unhandledrejection', onRejection)
      document.removeEventListener('securitypolicyviolation', onCsp)
      for (const p of pending.values()) clearTimeout(p)
      clearInterval(timer)
      removeUiDebugProbe()
      // What is still queued when the mode ends (an "off" too) goes now,
      // a batch at a time (at most 4: the queue holds 200).
      void (async () => {
        while (queue.current.length) await flush()
      })()
    }
  }, [on, record, flush])

  // The first entry of a page with the mode on: what it runs in.
  useEffect(() => {
    if (on)
      record(
        'snapshot',
        {},
        { ua: clip('ua', navigator.userAgent), mode: displayMode() },
      )
  }, [on, record])

  // The keyboard as useKeyboardVisible sees it, from its first change on.
  const kbSeen = useRef(keyboardVisible)
  // A change while the mode was off is not one at the moment it turns on.
  useEffect(() => {
    if (kbSeen.current === keyboardVisible) return
    kbSeen.current = keyboardVisible
    if (!on) return
    record(keyboardVisible ? 'kb-shown' : 'kb-hidden', { kbH: keyboardHeight })
  }, [on, keyboardVisible, keyboardHeight, record])

  const turnOn = useCallback(() => {
    record(uiDebugUntil() > 0 ? 'extend' : 'on')
    turnUiDebugOn()
  }, [record])

  const turnOff = useCallback(() => {
    record('off')
    turnUiDebugOff()
  }, [record])

  return { until, turnOn, turnOff }
}
