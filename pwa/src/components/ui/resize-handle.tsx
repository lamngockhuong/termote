import {
  type KeyboardEvent,
  type PointerEvent,
  useEffect,
  useRef,
  useState,
} from 'react'
import { useT } from '../../i18n/i18n-context'

interface Props {
  // The edge of the resized element the handle sits on: moving away from the
  // element widens it (left for the side panel, right for a column on the left)
  edge: 'left' | 'right'
  // Accessible name, e.g. "Resize Files"
  label: string
  // The width shown now
  value: number
  min: number
  // Infinity while the row is not measured: no maximum, End does nothing
  max: number
  // One arrow key press
  step: number
  // The width shown for a wanted one, within the limits of the row
  clamp: (width: number) => number
  // While dragging: the width that follows the pointer, null when it ends
  onPreview: (width: number | null) => void
  // On release (when it changed) and on each key press
  onCommit: (width: number) => void
  // Double-click: back to the default width
  onReset: () => void
  // True while dragged; false too when an unmount cuts a drag short
  onDraggingChange?: (dragging: boolean) => void
}

// A vertical handle that resizes the element it sits on the edge of: dragged
// with a pointer (no text selection), stepped with the arrow keys, Home/End
// to the limits, double-clicked back to the default. The element must be
// positioned (relative).
export function ResizeHandle({
  edge,
  label,
  value,
  min,
  max,
  step,
  clamp,
  onPreview,
  onCommit,
  onReset,
  onDraggingChange,
}: Props) {
  const { t } = useT()
  const [dragging, setDragging] = useState(false)
  const drag = useRef<{ x: number; width: number; last: number } | null>(null)
  // Moving the pointer this way widens the element
  const dir = edge === 'left' ? -1 : 1

  const latest = useRef({ onDraggingChange, onPreview })
  latest.current = { onDraggingChange, onPreview }
  useEffect(
    () => () => {
      if (!drag.current) return
      latest.current.onPreview(null)
      latest.current.onDraggingChange?.(false)
    },
    [],
  )

  const onPointerDown = (e: PointerEvent<HTMLDivElement>) => {
    if (e.button !== 0) return
    // No text selection while dragging
    e.preventDefault()
    e.currentTarget.setPointerCapture?.(e.pointerId)
    drag.current = { x: e.clientX, width: value, last: value }
    setDragging(true)
    onPreview(value)
    onDraggingChange?.(true)
  }
  const onPointerMove = (e: PointerEvent<HTMLDivElement>) => {
    const d = drag.current
    if (!d) return
    d.last = clamp(d.width + dir * (e.clientX - d.x))
    onPreview(d.last)
  }
  const endDrag = () => {
    const d = drag.current
    if (!d) return
    drag.current = null
    if (d.last !== d.width) onCommit(d.last)
    setDragging(false)
    onPreview(null)
    onDraggingChange?.(false)
  }

  // Arrow keys step, Home/End go to the limits. Each step is saved at once.
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const wider = edge === 'left' ? 'ArrowLeft' : 'ArrowRight'
    const narrower = edge === 'left' ? 'ArrowRight' : 'ArrowLeft'
    let next: number
    if (e.key === wider) next = value + step
    else if (e.key === narrower) next = value - step
    else if (e.key === 'Home') next = min
    else if (e.key === 'End' && Number.isFinite(max)) next = max
    else return
    e.preventDefault()
    const clamped = clamp(next)
    if (clamped !== value) onCommit(clamped)
  }

  return (
    // biome-ignore lint/a11y/useSemanticElements: an <hr> cannot be focused or dragged
    <div
      role="separator"
      aria-orientation="vertical"
      aria-label={label}
      aria-valuenow={value}
      aria-valuemin={min}
      aria-valuemax={Number.isFinite(max) ? max : undefined}
      tabIndex={0}
      title={t('shell.panel.resizeHint')}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={endDrag}
      onPointerCancel={endDrag}
      onLostPointerCapture={endDrag}
      onDoubleClick={onReset}
      onKeyDown={onKeyDown}
      className={`absolute inset-y-0 ${
        edge === 'left' ? '-left-1' : '-right-1'
      } z-20 w-2 cursor-col-resize touch-none outline-none before:absolute before:inset-y-0 before:left-1/2 before:w-0.5 before:-translate-x-1/2 hover:before:bg-accent focus-visible:before:bg-accent ${
        dragging ? 'before:bg-accent' : ''
      }`}
    />
  )
}
