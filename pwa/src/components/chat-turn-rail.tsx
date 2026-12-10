import {
  type KeyboardEvent,
  type RefObject,
  useEffect,
  useRef,
  useState,
} from 'react'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import { chatSide } from './chat-message'
import { FOCUS_RING } from './ui/button'

// The rail shows from this many messages of the reader's own
export const RAIL_MIN_TURNS = 4
// Pixels between two ticks while they all fit
const SPACING_PX = 8
// The closest two ticks get before some messages share one
const TICK_MIN_PX = 4
// Room left above and below the rail in the list
const MARGIN_PX = 160
// The room it needs between the list's edge and the column's
export const RAIL_GUTTER_PX = 24
const PREVIEW_CHARS = 120

export interface RailTurn {
  id: string
  // Its place among the entries held
  index: number
  preview: string
}

// The reader's own messages, each a tick on the rail, with the start of its
// text (a message of images only has none)
export function railTurns(entries: TranscriptEntry[]): RailTurn[] {
  const turns: RailTurn[] = []
  entries.forEach((e, index) => {
    if (chatSide(e) !== 'user') return
    const text = e.parts
      .filter((p) => p.kind === 'text' && p.text)
      .map((p) => p.text)
      .join(' ')
      .replace(/\s+/g, ' ')
      .trim()
    turns.push({
      id: e.id,
      index,
      preview:
        text.length > PREVIEW_CHARS
          ? `${text.slice(0, PREVIEW_CHARS - 1)}…`
          : text,
    })
  })
  return turns
}

// How many ticks a rail this tall holds: one per message while they fit,
// else as many as stay TICK_MIN_PX apart
export function railSlots(count: number, railPx: number) {
  if (!(railPx > 0)) return count
  return Math.min(count, Math.floor(railPx / TICK_MIN_PX) + 1)
}

// The message a tick leads to (the last tick always the newest)
export function slotTurn(slot: number, slots: number, count: number) {
  if (slots >= count) return slot
  if (slot === slots - 1) return count - 1
  return Math.floor((slot * count) / slots)
}

// The tick that stands for a message
export function turnSlot(turn: number, slots: number, count: number) {
  if (slots >= count) return turn
  return Math.min(slots - 1, Math.floor(((turn + 1) * slots - 1) / count))
}

// The tick keys move focus to, or null for a key the rail leaves alone
export function railStep(from: number, slots: number, key: string) {
  if (key === 'ArrowUp') return Math.max(0, from - 1)
  if (key === 'ArrowDown') return Math.min(slots - 1, from + 1)
  if (key === 'Home') return 0
  if (key === 'End') return slots - 1
  return null
}

// The message being read: the last one that starts above the middle of the
// list. A message not drawn (earlier than the entries shown) is above it.
export function railCurrent(tops: (number | null)[], middle: number) {
  let current: number | null = null
  tops.forEach((top, i) => {
    if (top === null || top <= middle) current = i
  })
  return current
}

// The drawn message of the reader's own with this id (an id from the agent's
// transcript, compared as it is rather than put into a selector)
export function entryElement(list: Element, id: string) {
  for (const el of list.querySelectorAll<HTMLElement>('[data-entry-id]')) {
    if (el.dataset.entryId === id) return el
  }
  return null
}

interface Props {
  turns: RailTurn[]
  // The list the conversation scrolls in
  listRef: RefObject<HTMLElement | null>
  onJump: (turn: RailTurn) => void
}

// A tick per message of the reader's own along the left edge of the list:
// pointing at one shows the start of the message, pressing it scrolls there.
// Only where the column leaves room beside it (not on a phone).
export function ChatTurnRail({ turns, listRef, onJump }: Props) {
  const { t } = useT()
  const [current, setCurrent] = useState<number | null>(null)
  const [railPx, setRailPx] = useState(0)
  const [fits, setFits] = useState(false)
  const [focusSlot, setFocusSlot] = useState<number | null>(null)
  // Focus from the keyboard shows the message's start; a tick clicked keeps
  // focus too, but its preview goes with the pointer
  const [keyFocus, setKeyFocus] = useState(false)
  const [hoverSlot, setHoverSlot] = useState<number | null>(null)
  const ticks = useRef<(HTMLButtonElement | null)[]>([])

  useEffect(() => {
    const list = listRef.current
    if (!list) return
    let frame = 0
    const measure = () => {
      frame = 0
      const box = list.getBoundingClientRect()
      const drawn = new Map<string, number>()
      for (const el of list.querySelectorAll<HTMLElement>('[data-entry-id]')) {
        drawn.set(
          el.dataset.entryId as string,
          el.getBoundingClientRect().top - box.top,
        )
      }
      const tops = turns.map((turn) => drawn.get(turn.id) ?? null)
      const next = railCurrent(tops, list.clientHeight / 2)
      setCurrent(next)
      const px = Math.max(
        0,
        Math.min(
          (turns.length - 1) * SPACING_PX,
          list.clientHeight - MARGIN_PX,
        ),
      )
      setRailPx(px)
      const column = list.querySelector('[data-chat-column]')
      const gutter = column ? column.getBoundingClientRect().left - box.left : 0
      setFits(gutter >= RAIL_GUTTER_PX)
    }
    const schedule = () => {
      if (!frame) frame = requestAnimationFrame(measure)
    }
    measure()
    list.addEventListener('scroll', schedule, { passive: true })
    const ro =
      typeof ResizeObserver === 'undefined'
        ? null
        : new ResizeObserver(schedule)
    ro?.observe(list)
    return () => {
      if (frame) cancelAnimationFrame(frame)
      list.removeEventListener('scroll', schedule)
      ro?.disconnect()
    }
  }, [listRef, turns])

  const count = turns.length
  if (count < RAIL_MIN_TURNS || railPx <= 0 || !fits) return null
  const slots = railSlots(count, railPx)
  if (slots < RAIL_MIN_TURNS) return null
  const currentSlot = current === null ? null : turnSlot(current, slots, count)
  // The one tick Tab reaches: the focused one, else the message being read
  const stop = Math.min(focusSlot ?? currentSlot ?? slots - 1, slots - 1)
  const top = (slot: number) => `${(slot / (slots - 1)) * 100}%`
  const onKeyDown = (e: KeyboardEvent) => {
    const next = railStep(stop, slots, e.key)
    if (next === null) return
    e.preventDefault()
    setFocusSlot(next)
    setKeyFocus(true)
    ticks.current[next]?.focus()
  }
  const previewSlot = hoverSlot ?? (keyFocus ? focusSlot : null)
  const preview =
    previewSlot === null ? null : turns[slotTurn(previewSlot, slots, count)]

  return (
    <nav
      aria-label={t('chat.rail.label')}
      className="absolute top-1/2 left-1 z-10 w-4 -translate-y-1/2"
      style={{ height: railPx }}
      onKeyDown={onKeyDown}
      onPointerLeave={() => setHoverSlot(null)}
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget)) setFocusSlot(null)
      }}
      // Scrolling over the rail scrolls the conversation
      onWheel={(e) => listRef.current?.scrollBy({ top: e.deltaY })}
    >
      {Array.from({ length: slots }, (_, slot) => {
        const n = slotTurn(slot, slots, count)
        const turn = turns[n]
        const on = slot === currentSlot
        return (
          <button
            key={turn.id}
            ref={(el) => {
              ticks.current[slot] = el
            }}
            type="button"
            tabIndex={slot === stop ? 0 : -1}
            aria-label={
              turn.preview
                ? t('chat.rail.goToText', { n: n + 1, text: turn.preview })
                : t('chat.rail.goTo', { n: n + 1 })
            }
            aria-current={on ? 'true' : undefined}
            className={`group/tick absolute left-0 h-2 w-full -translate-y-1/2 cursor-pointer rounded-sm ${FOCUS_RING}`}
            style={{ top: top(slot) }}
            onPointerEnter={(e) => {
              if (e.pointerType !== 'touch') setHoverSlot(slot)
            }}
            onFocus={(e) => {
              setFocusSlot(slot)
              setKeyFocus(e.currentTarget.matches(':focus-visible'))
            }}
            onClick={() => onJump(turn)}
          >
            <span
              aria-hidden="true"
              className={`absolute top-1/2 left-0 h-px w-2 origin-left transition-[scale,background-color] duration-(--duration-fast) ease-standard motion-reduce:transition-none ${
                on
                  ? 'scale-x-150 bg-fg'
                  : 'bg-fg-subtle group-hover/tick:scale-x-150 group-hover/tick:bg-fg-muted'
              }`}
            />
          </button>
        )
      })}
      {preview && previewSlot !== null && (
        <div
          aria-hidden="true"
          className="pointer-events-none absolute left-full ml-2 flex w-60 max-w-[32vw] -translate-y-1/2 flex-col gap-0.5 rounded-panel border border-border-strong bg-surface-raised px-3 py-2 shadow-md"
          style={{ top: top(previewSlot) }}
        >
          <span className="font-semibold text-[11px] text-fg-muted">
            {t('chat.rail.turn', { n: turns.indexOf(preview) + 1 })}
          </span>
          {preview.preview && (
            <span className="line-clamp-2 text-[12px] text-fg [overflow-wrap:anywhere]">
              {preview.preview}
            </span>
          )}
        </div>
      )}
    </nav>
  )
}
