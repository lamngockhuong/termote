import {
  createContext,
  type FocusEvent,
  type MouseEvent,
  type PointerEvent,
  useContext,
  useEffect,
  useRef,
  useState,
} from 'react'

// Where the line explaining a settings row shows: nowhere (kept for screen
// readers only), in a card floating over the row (a mouse resting on it, or
// focus moved in with the keyboard), or as a line under its name (a tap on
// the name, or a search that found the row by that line)
export type RowHintMode = 'hidden' | 'float' | 'inline'

// A mouse resting this long on a row opens its card
export const ROW_HINT_REST_MS = 450
// Within this long of a card closing, the next row's opens at once: the
// pointer moving down a list reads each row without waiting again
export const ROW_HINT_FOLLOW_MS = 400

// The id of the row's hidden line, for its control's aria-describedby
export const RowHintId = createContext<string | undefined>(undefined)

export function useRowHintId(): string | undefined {
  return useContext(RowHintId)
}

// Joins ids of aria-describedby, leaving out the missing ones
export function describedBy(
  ...ids: (string | undefined)[]
): string | undefined {
  const joined = ids.filter(Boolean).join(' ')
  return joined || undefined
}

// One row's line open at a time: the close of the one open, and when the
// last one closed
let closeOpen: (() => void) | null = null
let closedAt = Number.NEGATIVE_INFINITY
// Counts opens, so a rest timer of a row left behind never opens over a
// newer one
let opens = 0

// Closes the line open, if one is; Settings' Escape calls it first, so the
// key closes the line before it empties the search or closes Settings
export function closeOpenRowHint(): boolean {
  const close = closeOpen
  if (!close) return false
  closeOpen = null
  close()
  return true
}

// Whether the last focus move came from Tab: a click, a tap, a search
// landing on a row (Enter) or a field focused by code opens no card
let tabMoved = false
let watching = false
function watchModality() {
  if (watching || typeof document === 'undefined') return
  watching = true
  document.addEventListener(
    'keydown',
    (e) => {
      tabMoved = e.key === 'Tab'
    },
    true,
  )
  document.addEventListener(
    'pointerdown',
    () => {
      tabMoved = false
    },
    true,
  )
}

// What a tap on the name never toggles: the row's own controls
const CONTROLS =
  'input, select, textarea, button, a, [role="switch"], [role="radio"], [tabindex]'

export function useRowHint({
  hasHint,
  forceInline = false,
}: {
  hasHint: boolean
  forceInline?: boolean
}) {
  const rowRef = useRef<HTMLDivElement>(null)
  const [shown, setShown] = useState<'hover' | 'focus' | null>(null)
  const [opened, setOpened] = useState(false)
  const rest = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  // Closed with Escape (or by typing) while focus stays in the row: moving
  // between its controls does not open it again
  const dismissed = useRef(false)
  // The last press on the row was not a mouse's
  const finger = useRef(false)

  useEffect(() => {
    watchModality()
    return () => clearTimeout(rest.current)
  }, [])

  const active = shown !== null || opened
  useEffect(() => {
    if (!active) return
    opens += 1
    closeOpenRowHint()
    const close = () => {
      dismissed.current = true
      setShown(null)
      setOpened(false)
    }
    closeOpen = close
    return () => {
      if (closeOpen === close) closeOpen = null
      closedAt = Date.now()
    }
  }, [active])

  // A row whose line goes away keeps none open, and one found by a search
  // shows its line inline already
  const idle = !hasHint || forceInline
  useEffect(() => {
    if (!idle) return
    clearTimeout(rest.current)
    setShown(null)
    setOpened(false)
  }, [idle])

  const mode: RowHintMode = !hasHint
    ? 'hidden'
    : forceInline || opened
      ? 'inline'
      : shown
        ? 'float'
        : 'hidden'

  if (idle) return { rowRef, mode, rowEvents: {}, close: () => {} }

  const close = () => {
    clearTimeout(rest.current)
    setShown(null)
    setOpened(false)
  }

  const rowEvents = {
    onPointerEnter: (e: PointerEvent) => {
      if (e.pointerType !== 'mouse' || opened) return
      clearTimeout(rest.current)
      dismissed.current = false
      if (shown !== null) return
      // Another row's card still open (its leave not rendered yet), or one
      // closed just now
      if (closeOpen !== null || Date.now() - closedAt < ROW_HINT_FOLLOW_MS) {
        setShown('hover')
        return
      }
      const asked = opens
      rest.current = setTimeout(() => {
        if (opens === asked) setShown('hover')
      }, ROW_HINT_REST_MS)
    },
    onPointerLeave: () => {
      clearTimeout(rest.current)
      dismissed.current = false
      if (shown !== 'hover') return
      // Now, not when the card's effect cleans up: the next row's enter
      // comes before that render
      closedAt = Date.now()
      setShown(null)
    },
    onPointerDown: (e: PointerEvent) => {
      finger.current = e.pointerType !== 'mouse'
      clearTimeout(rest.current)
      if (shown === 'hover') setShown(null)
    },
    onFocus: () => {
      if (opened || dismissed.current || !tabMoved) return
      clearTimeout(rest.current)
      setShown('focus')
    },
    onBlur: (e: FocusEvent) => {
      if (rowRef.current?.contains(e.relatedTarget as Node | null)) return
      dismissed.current = false
      if (shown === 'focus') setShown(null)
    },
    onInput: () => {
      if (shown === null) return
      dismissed.current = true
      setShown(null)
    },
    onClick: (e: MouseEvent) => {
      if (!finger.current) return
      const target = e.target as Element
      // A control of this row; Settings' dialog itself has a tabindex
      const control = target.closest(CONTROLS)
      if (
        !target.closest('[data-row-text]') ||
        (control && e.currentTarget.contains(control))
      )
        return
      // The name as a label would focus its field and raise the keyboard
      if (target.closest('label')) e.preventDefault()
      setOpened((was) => !was)
    },
  }

  return { rowRef, mode, rowEvents, close }
}
