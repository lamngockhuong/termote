import { type CSSProperties, type PointerEvent, useRef, useState } from 'react'

// A swipe this far up (or to either side, where allowed) dismisses; a
// shorter one springs back.
export const SWIPE_PX = 40
// A dismissing swipe carries on this many times as far while it fades.
export const FLING = 3
// A finger that moved further than this made a drag, not a tap.
const TAP_SLOP_PX = 6

export type Offset = { x: number; y: number }

interface Options {
  // Sideways too (a toast); up only otherwise (the agent banner)
  sideways: boolean
  // Nothing to drag (it is leaving already)
  disabled?: boolean
  // A press that starts here keeps its own click (a button in the toast)
  ignore?: (target: Element) => boolean
  // Swiped far enough: where it carries on to while it fades
  onSwipe: (fling: Offset) => void
}

// Dragging a card up (or aside) to dismiss it, shared by the toast and the
// agent banner. offset: where the finger has pulled it, null when it is not
// held. A click that ends a drag is no tap (wasDrag).
export function useSwipeDismiss({
  sideways,
  disabled,
  ignore,
  onSwipe,
}: Options) {
  const [offset, setOffset] = useState<Offset | null>(null)
  const drag = useRef<{ id: number; x: number; y: number } | null>(null)
  const dragged = useRef(false)

  // Up (or sideways) only: down would push it over what it sits above.
  const pull = (e: PointerEvent, d: { x: number; y: number }) => ({
    x: sideways ? e.clientX - d.x : 0,
    y: Math.min(0, e.clientY - d.y),
  })
  const onPointerDown = (e: PointerEvent<HTMLElement>) => {
    // One finger at a time
    if (e.button !== 0 || drag.current || disabled) return
    if (e.target instanceof Element && ignore?.(e.target)) return
    e.currentTarget.setPointerCapture?.(e.pointerId)
    drag.current = { id: e.pointerId, x: e.clientX, y: e.clientY }
    dragged.current = false
    setOffset({ x: 0, y: 0 })
  }
  const onPointerMove = (e: PointerEvent<HTMLElement>) => {
    const d = drag.current
    if (d?.id !== e.pointerId) return
    if (Math.hypot(e.clientX - d.x, e.clientY - d.y) > TAP_SLOP_PX)
      dragged.current = true
    setOffset(pull(e, d))
  }
  // An interrupted gesture springs back; only a release can dismiss.
  const endDrag = (e: PointerEvent<HTMLElement>, release: boolean) => {
    const d = drag.current
    if (d?.id !== e.pointerId) return
    drag.current = null
    setOffset(null)
    // A cancelled press ends in no click: nothing is left for the next one
    if (!release) dragged.current = false
    const { x, y } = pull(e, d)
    if (!release || Math.max(Math.abs(x), -y) < SWIPE_PX) return
    onSwipe(Math.abs(x) > -y ? { x: x * FLING, y: 0 } : { x: 0, y: y * FLING })
  }

  return {
    offset,
    handlers: {
      onPointerDown,
      onPointerMove,
      onPointerUp: (e: PointerEvent<HTMLElement>) => endDrag(e, true),
      onPointerCancel: (e: PointerEvent<HTMLElement>) => endDrag(e, false),
      onLostPointerCapture: (e: PointerEvent<HTMLElement>) => endDrag(e, false),
    },
    // Whether the press that ends in this click dragged; read once.
    wasDrag: () => {
      const was = dragged.current
      dragged.current = false
      return was
    },
  }
}

// The card's style while held (follows the finger at once, fading as it
// nears the threshold) or flung (moved): undefined when neither.
export function swipeStyle(
  offset: Offset | null,
  moved: Offset | null,
): CSSProperties | undefined {
  const at = offset ?? moved
  if (!at) return undefined
  return {
    translate: `${at.x}px ${at.y}px`,
    transition: offset ? 'none' : undefined,
    opacity: offset
      ? 1 - Math.min(Math.hypot(offset.x, offset.y) / SWIPE_PX, 1) / 2
      : undefined,
  }
}
