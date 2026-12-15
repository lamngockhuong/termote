import {
  Children,
  cloneElement,
  isValidElement,
  type ReactNode,
  type RefObject,
  useId,
  useLayoutEffect,
  useRef,
} from 'react'
import {
  describedBy,
  RowHintId,
  type RowHintMode,
  useRowHint,
} from '../hooks/use-row-hint'
import { Button } from './ui/button'

// Space between the row and its card, and the card's widest
const GAP = 4
const MAX_WIDTH = 448

// The nearest ancestor that scrolls, or none (the page itself)
function scrollParent(el: HTMLElement): HTMLElement | null {
  for (let p = el.parentElement; p; p = p.parentElement) {
    const { overflowY } = getComputedStyle(p)
    if (overflowY === 'auto' || overflowY === 'scroll') return p
  }
  return null
}

// The fields a row may hold directly; a Switch or a SegmentedControl reads
// the id from RowHintId itself
const FIELDS = new Set<unknown>([
  'select',
  'input',
  'textarea',
  'button',
  Button,
])

// A row's own field (a select, a text field, a button) given straight as its
// child, described by the row's line next to what describes it already
export function describeFields(
  children: ReactNode,
  id: string | undefined,
): ReactNode {
  // Mapped with or without an id: a line that comes and goes keeps the
  // children's keys, so the field is not mounted again
  return Children.map(children, (child) => {
    if (!id || !isValidElement<{ 'aria-describedby'?: string }>(child))
      return child
    if (!FIELDS.has(child.type)) return child
    return cloneElement(child, {
      'aria-describedby': describedBy(child.props['aria-describedby'], id),
    })
  })
}

// Where the card goes: over the row, its bottom just above the row's name
// and controls (clear), so it stays next to the name and never covers the
// row below, where the pointer goes on; under the row when there is no room
// over it inside the view that scrolls (top)
export function placeRowHint(
  row: DOMRect,
  text: DOMRect,
  clear: number,
  height: number,
  view: { width: number; height: number; top?: number },
) {
  const width = Math.max(
    0,
    Math.min(MAX_WIDTH, row.right - text.left, view.width - text.left - GAP),
  )
  const above = clear - GAP - height
  const top = above >= (view.top ?? 0) ? above : row.bottom + GAP
  return { top, left: text.left, width }
}

// The line explaining a settings row. It is always in the page under `id`,
// which its control names in aria-describedby: hidden for screen readers
// only, as a line under the name (inline), or hidden with a copy of it in a
// card over the row that takes no pointer and is never read twice (float).
export function RowHint({
  id,
  mode,
  rowRef,
  onLeaveView,
  children,
}: {
  id: string
  mode: RowHintMode
  rowRef: RefObject<HTMLElement | null>
  // The row scrolled out of view under its card
  onLeaveView: () => void
  children: string
}) {
  if (mode === 'inline')
    return (
      <p id={id} className="m-0 w-full text-[12px] text-fg-muted">
        {children}
      </p>
    )
  return (
    <>
      <span id={id} className="sr-only">
        {children}
      </span>
      {mode === 'float' && (
        <FloatingHint rowRef={rowRef} onLeaveView={onLeaveView}>
          {children}
        </FloatingHint>
      )}
    </>
  )
}

// Drawn inside the row, so inside Settings' dialog and its top layer (a
// popover outside a modal dialog takes no pointer); fixed, so the row's
// overflow does not cut it
function FloatingHint({
  rowRef,
  onLeaveView,
  children,
}: {
  rowRef: RefObject<HTMLElement | null>
  onLeaveView: () => void
  children: string
}) {
  const cardRef = useRef<HTMLDivElement>(null)
  const leaveRef = useRef(onLeaveView)
  leaveRef.current = onLeaveView
  useLayoutEffect(() => {
    const row = rowRef.current
    const card = cardRef.current
    if (!row || !card) return
    const scroller = scrollParent(row)
    const place = () => {
      const r = row.getBoundingClientRect()
      const text = row.querySelector('[data-row-text]')?.getBoundingClientRect()
      const s = scroller?.getBoundingClientRect()
      if (s && (r.bottom <= s.top || r.top >= s.bottom)) {
        leaveRef.current()
        return
      }
      // The highest of what the row shows: its name, or a control taller
      // than it beside it (the card is fixed: its parent's box leaves it out)
      const tops = [...row.children]
        .filter((child) => child !== card)
        .map((child) => child.getBoundingClientRect())
        .filter((box) => box.height > 0)
        .map((box) => box.top)
      const clear = Math.min(text?.top ?? r.top, ...tops)
      const view = {
        width: window.innerWidth,
        height: window.innerHeight,
        top: Math.max(0, s?.top ?? 0),
      }
      // Its width first: a narrower card wraps to more lines, and the
      // height that puts it over the name is the wrapped one
      const { width } = placeRowHint(r, text ?? r, clear, 0, view)
      card.style.width = `${width}px`
      const at = placeRowHint(r, text ?? r, clear, card.offsetHeight, view)
      card.style.top = `${at.top}px`
      card.style.left = `${at.left}px`
    }
    place()
    window.addEventListener('scroll', place, true)
    window.addEventListener('resize', place)
    return () => {
      window.removeEventListener('scroll', place, true)
      window.removeEventListener('resize', place)
    }
  }, [rowRef])
  return (
    <div
      ref={cardRef}
      aria-hidden="true"
      data-row-hint-card=""
      className="pointer-events-none fixed z-10 m-0 rounded-control border border-border bg-surface-raised px-3 py-2 text-[12px] text-fg shadow-lg ui-native:border-0 ui-terminal:font-label ui-terminal:shadow-none motion-safe:transition-opacity motion-safe:duration-(--duration-fast) motion-safe:starting:opacity-0"
    >
      {children}
    </div>
  )
}

// A row of a section that is not a settings row: its title, its hint out of
// sight (RowHint), a note that shows always (why it is held, what it last
// did), its control. A function as children is given the hint's id, for a
// field it holds deeper down.
export function HintRow({
  title,
  titleId,
  desc,
  note,
  className,
  children,
}: {
  title: ReactNode
  titleId?: string
  desc?: string
  // A string shows as a line; anything else as it is
  note?: ReactNode
  className: string
  children: ReactNode | ((hintId: string | undefined) => ReactNode)
}) {
  const hint = useRowHint({ hasHint: !!desc })
  const id = useId()
  const hintId = desc ? `${id}-hint` : undefined
  return (
    <div ref={hint.rowRef} {...hint.rowEvents} className={className}>
      <div data-row-text="" className="min-w-0 flex-1 basis-40">
        <p
          id={titleId}
          className="m-0 block text-[15px] text-fg ui-terminal:font-label ui-terminal:text-[13px]"
        >
          {title}
        </p>
        {desc && hintId && (
          <RowHint
            id={hintId}
            mode={hint.mode}
            rowRef={hint.rowRef}
            onLeaveView={hint.close}
          >
            {desc}
          </RowHint>
        )}
        {typeof note === 'string' && note ? (
          <p className="m-0 text-[12px] text-fg-muted">{note}</p>
        ) : (
          note
        )}
      </div>
      <RowHintId.Provider value={hintId}>
        {typeof children === 'function'
          ? children(hintId)
          : describeFields(children, hintId)}
      </RowHintId.Provider>
    </div>
  )
}
