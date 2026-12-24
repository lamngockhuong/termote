import {
  type MouseEvent,
  type PointerEvent,
  useCallback,
  useLayoutEffect,
  useRef,
} from 'react'

// How long a key is held before it repeats, and the time between repeats
// (12 a second)
export const KEY_REPEAT_DELAY_MS = 400
export const KEY_REPEAT_INTERVAL_MS = 1000 / 12
// Repeats wait once nothing has answered them for this long
export const KEY_REPEAT_UNANSWERED_MS = 500

// Handlers for an on-screen key that repeats while it is held, as a physical
// one does. onHold runs once the press lasts KEY_REPEAT_DELAY_MS: it sends the
// key and returns what each repeat then runs. A shorter press runs only onTap,
// on its click; the click that ends a repeated press is swallowed.
//
// The repeat stops when the pointer is released anywhere, leaves the key or is
// cancelled (the key row starts to scroll), when the page is hidden or loses
// the focus, when `enabled` or `target` (what the key goes to) changes, and on
// unmount. It never starts again without a new press.
//
// lastOutputAt is when what the key goes to last answered (performance.now()).
// A stalled network leaves the stream open and keeps what is sent, to deliver
// it all at once later: with no answer for KEY_REPEAT_UNANSWERED_MS, repeats
// are left out, not kept, until the next one.
export function useKeyRepeat({
  onTap,
  onHold,
  enabled,
  target,
  lastOutputAt,
}: {
  onTap: () => void
  onHold: () => () => void
  enabled: boolean
  target?: string
  lastOutputAt?: () => number
}) {
  const release = useRef<() => void>(undefined)
  // The press repeated: the click after it is not a tap
  const repeated = useRef(false)
  const hold = useRef(onHold)
  hold.current = onHold
  const answered = useRef(lastOutputAt)
  answered.current = lastOutputAt

  const stop = useCallback(() => {
    release.current?.()
    release.current = undefined
  }, [])

  // A layout effect: no repeat can run between the commit that changes the
  // pane and this cleanup
  // biome-ignore lint/correctness/useExhaustiveDependencies: a change of either stops the repeat
  useLayoutEffect(() => stop, [stop, enabled, target])

  return {
    onPointerDown(e: PointerEvent) {
      // A second finger neither starts a repeat nor ends the first one's
      if (!e.isPrimary) return
      stop()
      repeated.current = false
      if (!enabled || e.button !== 0) return

      // A touch is captured by the element under it (the key's icon, maybe),
      // which would hide the finger sliding off the key
      const touched = e.target as Element
      if (touched.hasPointerCapture?.(e.pointerId))
        touched.releasePointerCapture(e.pointerId)

      const { pointerId } = e
      const listeners = new AbortController()
      let interval: ReturnType<typeof setInterval> | undefined
      const delay = setTimeout(() => {
        repeated.current = true
        const startedAt = performance.now()
        // Set first, so a stop during the first send ends it too
        interval = setInterval(() => {
          const now = performance.now()
          const last = Math.max(startedAt, answered.current?.() ?? now)
          if (now - last <= KEY_REPEAT_UNANSWERED_MS) repeat()
        }, KEY_REPEAT_INTERVAL_MS)
        const repeat = hold.current()
      }, KEY_REPEAT_DELAY_MS)
      release.current = () => {
        clearTimeout(delay)
        clearInterval(interval)
        listeners.abort()
      }

      // On the window: a dialog opened over the key takes the pointerup
      const onEnd = (ev: globalThis.PointerEvent) => {
        if (ev.pointerId === pointerId) stop()
      }
      // Its end never reached the page: a new press means it is over. (This
      // one's own pointerdown has already passed the window.)
      const onPress = (ev: globalThis.PointerEvent) => {
        if (ev.isPrimary) stop()
      }
      const options = { capture: true, signal: listeners.signal }
      window.addEventListener('pointerdown', onPress, options)
      window.addEventListener('pointerup', onEnd, options)
      window.addEventListener('pointercancel', onEnd, options)
      window.addEventListener('blur', stop, { signal: listeners.signal })
      document.addEventListener('visibilitychange', stop, options)
    },
    onPointerLeave: stop,
    onClick(e: MouseEvent) {
      // Not every browser sends a click after a long touch, so the next one
      // may come from a keyboard or a screen reader: detail 0, always a tap
      const ended = repeated.current && e.detail > 0
      repeated.current = false
      if (!ended) onTap()
    },
  }
}
