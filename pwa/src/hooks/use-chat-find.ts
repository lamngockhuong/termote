import {
  type RefObject,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import type { FoundTool } from '../components/chat-found-tool'
import { scrollToRange } from '../components/preview-find'
import {
  firstCorrection,
  withoutRepeatedCorrections,
} from '../utils/chat-corrections'
import {
  type ChatFindMatch,
  type ChatFindOptions,
  type ChatFindQuery,
  chatFindMatches,
  compileChatFind,
} from '../utils/chat-find'
import { indexText, rangeOf } from '../utils/dom-text-index'
import { isApplePlatform } from '../utils/platform'
import { scrollWithin } from '../utils/scroll-within'
import { findRanges } from '../utils/text-find'
import { useDebouncedValue } from './use-debounced-value'
import {
  FIND_CURRENT_ATTR,
  MAX_PAINTED,
  useFindHighlights,
} from './use-find-highlights'
import type { TranscriptEntry } from './use-mux-api'
import { useSettings } from './use-settings'

// Entries read by themselves while finding; past them, on request
export const CHAT_FIND_MAX = 2000
// How long the words stay the same before they are searched
export const CHAT_FIND_DEBOUNCE = 150
// How long the page stays the same before it is painted again
const REPAINT_DEBOUNCE = 150
// Parts of a message's text that are not its words: a long message's
// "Show more", a code block's buttons
const NOT_TEXT = 'button[aria-expanded]'
const NO_MATCHES: ChatFindMatch[] = []

// Find open from the start: its words, and the message to stand on
export interface ChatFindStart {
  query: string
  id: string
}

interface Options {
  // The box the messages scroll in
  listRef: RefObject<HTMLElement | null>
  // The conversation: find closes when another one shows
  of: string | undefined
  entries: TranscriptEntry[]
  // Entries at the start not drawn
  hidden: number
  // Draws the entries from this index on
  draw: (from: number) => void
  hasOlder: boolean
  loadingOlder: boolean
  // Reads older entries, without moving what is on screen
  loadOlder: () => void
  // The list was scrolled to a match
  onMoved?: () => void
  // Read once, as the conversation is first shown. The message may come with
  // older ones: it is gone to then, unless the reader moved or typed first.
  start?: ChatFindStart
}

export interface ChatFind {
  open: boolean
  // Opens find, or goes back to its box
  show: () => void
  close: () => void
  input: string
  setInput: (input: string) => void
  matchCase: boolean
  setMatchCase: (on: boolean) => void
  // Whether tool calls are searched too
  tools: boolean
  setTools: (on: boolean) => void
  // The conversation has some to search: never on a view-only device, whose
  // server leaves them out
  hasTools: boolean
  count: number
  // The place of the current message, from the newest
  current: number
  // To an older message (1) or a newer one (-1)
  step: (step: 1 | -1) => void
  // The words typed are not searched yet
  busy: boolean
  // Older messages are being read and searched
  searching: boolean
  // Reads and searches older ones; undefined when there are none, or while
  // they are read anyway
  searchOlder?: () => void
  inputRef: RefObject<HTMLInputElement | null>
  // The button that opens find: takes focus on closing when nothing opened it
  buttonRef: RefObject<HTMLButtonElement | null>
  // Opened by the reader: its box takes focus. Not when it was open from the
  // start, where a phone would raise its keyboard over the message.
  focus: boolean
  // The message gone to: a long one of the reader's own unfolds
  foundId: string | null
  // Its tool calls, when they are searched. They stay after find closes, so
  // what it opened does not fold under the reader.
  foundTool: FoundTool | null
}

const shows = (el: HTMLElement) =>
  !el.closest('[hidden], [inert]') &&
  (typeof el.checkVisibility !== 'function' || el.checkVisibility())

// A change in a message, or that adds or removes some
const inMessages = ({ target, addedNodes, removedNodes }: MutationRecord) =>
  !!(target instanceof Element ? target : target.parentElement)?.closest(
    '[data-message-id]',
  ) ||
  [...addedNodes, ...removedNodes].some(
    (n) =>
      n instanceof Element &&
      (n.matches('[data-message-id]') || n.querySelector('[data-message-id]')),
  )

// Whether a key pressed at target is for the conversation in list: from
// anywhere in its sheet, else in the Chat view or its message box, or from
// nowhere (the page itself) with no dialog open
function forList(target: Element, list: HTMLElement) {
  const dialogs = document.querySelectorAll('dialog[open]')
  const host = list.closest('dialog')
  const nowhere = target === document.body
  if (host)
    return (
      dialogs[dialogs.length - 1] === host && (nowhere || host.contains(target))
    )
  if (nowhere) return dialogs.length === 0
  // A sheet opened from the Chat view is inside it, with keys of its own
  return (
    !target.closest('dialog') &&
    !!target.closest('[data-chat-view], [data-chat-column]')
  )
}

// Find in a conversation: searched in its entries, newest first, older ones
// read as needed; the current message is drawn and scrolled to, and the
// words painted in every message drawn.
export function useChatFind({
  listRef,
  of,
  entries,
  hidden,
  draw,
  hasOlder,
  loadingOlder,
  loadOlder,
  onMoved,
  start,
}: Options): ChatFind {
  const [open, setOpen] = useState(!!start)
  const [focus, setFocus] = useState(!start)
  const [input, setInput] = useState(start?.query ?? '')
  const [matchCase, setMatchCase] = useState(false)
  const [tools, setTools] = useState(false)
  const [awaited, setAwaited] = useState(start)
  const inputRef = useRef<HTMLInputElement>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const opener = useRef<Element | null>(null)

  const typed = useMemo<ChatFindOptions>(
    () => ({ query: input, matchCase, tools }),
    [input, matchCase, tools],
  )
  const settled = useDebouncedValue(typed, CHAT_FIND_DEBOUNCE)
  const compiled = useMemo(() => compileChatFind(settled), [settled])
  const query = open ? compiled : null
  // The bubbles layout leaves out a correction said again
  const bubbles = useSettings().settings.chatLayout === 'bubbles'
  const replaced = useMemo(
    () => (query && bubbles ? withoutRepeatedCorrections(entries) : undefined),
    [query, entries, bubbles],
  )
  // The message asked for at the start, where its words are not found here
  const [pinned, setPinned] = useState<{ query: ChatFindQuery; id: string }>()
  const matches = useMemo(() => {
    if (!query) return NO_MATCHES
    const out = chatFindMatches(entries, query, replaced)
    if (pinned?.query === query && !out.some((m) => m.id === pinned.id)) {
      const index = entries.findIndex((e) => e.id === pinned.id)
      if (index >= 0) {
        out.push({ id: pinned.id, index })
        out.sort((a, b) => b.index - a.index)
      }
    }
    return out
  }, [query, entries, replaced, pinned])

  // The message gone to, kept by its id as others come in around it; move
  // changes each time the list should scroll to it
  const [at, setAt] = useState<{
    query: ChatFindQuery
    id: string
    move: number
  }>()
  const move = at?.move ?? 0
  const found =
    at?.query === query ? matches.findIndex((m) => m.id === at?.id) : -1
  const wanted =
    query && awaited ? entries.findIndex((e) => e.id === awaited.id) : -1
  // The match of the entry at index. A correction said again is not drawn:
  // that of the copy shown.
  const matchOf = (index: number) =>
    matches.find((m) => m.index === index) ??
    (replaced?.has(index)
      ? matches.find((m) => m.index === firstCorrection(entries, index))
      : undefined)
  if (query && wanted >= 0) {
    const id = matchOf(wanted)?.id
    if (!id) setPinned({ query, id: entries[wanted].id })
    setAwaited(undefined)
    setAt({ query, id: id ?? entries[wanted].id, move: move + 1 })
  } else if (query && matches.length && found < 0) {
    // Older entries read may show the message gone to to be said again
    const left =
      at?.query === query ? entries.findIndex((e) => e.id === at.id) : -1
    const { id } = matchOf(left) ?? matches[0]
    setAt({ query, id, move: move + 1 })
  }
  const current = Math.max(found, 0)
  const stop = at && at.query === compiled && at.query.tools ? at : null
  const foundTool = useMemo<FoundTool | null>(() => {
    const e = stop && entries.find(({ id }) => id === stop.id)
    const parts = e?.parts.filter((p) => p.kind === 'tool')
    return stop && parts?.length
      ? { stop, id: stop.id, parts, query: stop.query }
      : null
  }, [stop, entries])
  const hasTools = useMemo(
    () => open && entries.some((e) => e.parts.some((p) => p.kind === 'tool')),
    [open, entries],
  )
  const step = useCallback(
    (s: 1 | -1) => {
      const n = matches.length
      if (!n || !query) return
      setAwaited(undefined)
      const { id } = matches[(current + s + n) % n]
      setAt({ query, id, move: move + 1 })
    },
    [matches, current, query, move],
  )

  // Older entries, a page at a time. One that failed to load, or the limit,
  // stops it until asked again.
  const [limit, setLimit] = useState(CHAT_FIND_MAX)
  const [stalled, setStalled] = useState<TranscriptEntry[]>()
  const [conversation, setConversation] = useState(of)
  if (conversation !== of) {
    setConversation(of)
    setOpen(false)
    setLimit(CHAT_FIND_MAX)
    setStalled(undefined)
  }
  const asked = useRef<{ entries: TranscriptEntry[]; loading: boolean }>(null)
  const searching =
    !!query && hasOlder && entries.length < limit && stalled !== entries
  useEffect(() => {
    if (loadingOlder) {
      if (asked.current) asked.current.loading = true
      return
    }
    const last = asked.current
    if (last?.entries === entries) {
      // Asked, and nothing came back
      if (last.loading) {
        asked.current = null
        setStalled(entries)
      }
      return
    }
    asked.current = null
    if (!searching) return
    asked.current = { entries, loading: false }
    loadOlder()
  }, [searching, entries, loadingOlder, loadOlder])
  const searchOlder =
    query && hasOlder && !searching
      ? () => {
          setStalled(undefined)
          setLimit(entries.length + CHAT_FIND_MAX)
          // The button pressed goes away
          inputRef.current?.focus()
        }
      : undefined

  // The page changed (a message came in, a code block was coloured): its
  // text is read and painted again
  const [painted, setPainted] = useState(0)
  useEffect(() => {
    const el = listRef.current
    if (!query || !el) return
    let timer: ReturnType<typeof setTimeout> | undefined
    const mo = new MutationObserver((changes) => {
      // The running time or the reply being written: no message searched
      if (!changes.some(inMessages)) return
      clearTimeout(timer)
      timer = setTimeout(() => setPainted((n) => n + 1), REPAINT_DEBOUNCE)
    })
    mo.observe(el, { childList: true, subtree: true, characterData: true })
    return () => {
      clearTimeout(timer)
      mo.disconnect()
    }
  }, [listRef, query])

  const paint = useFindHighlights()
  const boxed = useRef<Element>(undefined)
  const box = useCallback((el?: Element) => {
    boxed.current?.removeAttribute(FIND_CURRENT_ATTR)
    el?.setAttribute(FIND_CURRENT_ATTR, '')
    boxed.current = el
  }, [])
  const latest = useRef({ draw, onMoved })
  latest.current = { draw, onMoved }
  const moved = useRef(0)
  // biome-ignore lint/correctness/useExhaustiveDependencies: painted: the page changed
  useLayoutEffect(() => {
    const list = listRef.current
    const target = matches[found]
    if (!list || !query || !target) {
      paint([], null)
      box()
      return
    }
    if (target.index < hidden) {
      // Drawn first; this runs again once it is
      if (moved.current !== move) latest.current.draw(target.index)
      return
    }
    const drawn = new Map<string, HTMLElement>()
    for (const el of list.querySelectorAll<HTMLElement>('[data-message-id]'))
      drawn.set(el.dataset.messageId as string, el)
    const all: Range[] = []
    const read = (id: string) => {
      const el = drawn.get(id)
      if (!el) return
      for (const text of el.querySelectorAll(
        query.tools ? '[data-chat-text], [data-tool-text]' : '[data-chat-text]',
      )) {
        const room = MAX_PAINTED - all.length
        if (room <= 0) return
        const index = indexText(text, NOT_TEXT)
        const ranges = findRanges(index.text, query.all, room)
        for (let i = 0; i < ranges.length; i += 2)
          all.push(rangeOf(index, ranges[i], ranges[i + 1]) as Range)
      }
    }
    // The current message first: painted however many others there are
    read(target.id)
    const now = all[0] ?? null
    for (const m of matches) if (m.id !== target.id) read(m.id)
    paint(all, now)
    const el = drawn.get(target.id)
    // Words the page does not show (a link's address): the message itself
    if (!now) box(el)
    else if (boxed.current) box()
    if (moved.current === move) return
    moved.current = move
    if (now) scrollToRange(now, list)
    else if (el) scrollWithin(list, el, 'center')
    latest.current.onMoved?.()
  }, [listRef, query, matches, found, move, hidden, painted, paint, box])

  const show = useCallback(() => {
    const el = inputRef.current
    if (el) {
      el.focus()
      el.select()
      return
    }
    opener.current = document.activeElement
    setOpen(true)
  }, [])
  const close = useCallback(() => {
    setOpen(false)
    setFocus(true)
    setAwaited(undefined)
    const el = opener.current ?? buttonRef.current
    opener.current = null
    if (el instanceof HTMLElement && el.isConnected && el !== document.body)
      el.focus({ preventScroll: true })
  }, [])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const list = listRef.current
      if (e.defaultPrevented || e.isComposing || e.altKey) return
      if (!list || !(e.target instanceof Element)) return
      const f3 = e.key === 'F3' && !e.ctrlKey && !e.metaKey
      // Ctrl+F moves the cursor on a Mac
      const mod = isApplePlatform()
        ? e.metaKey && !e.ctrlKey
        : e.ctrlKey && !e.metaKey
      if (!f3 && !(mod && !e.shiftKey && e.key.toLowerCase() === 'f')) return
      if (f3 && !query) return
      if (!shows(list) || !forList(e.target, list)) return
      e.preventDefault()
      if (f3) step(e.shiftKey ? -1 : 1)
      else show()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [listRef, query, step, show])

  return {
    open,
    show,
    close,
    input,
    setInput: (words) => {
      setAwaited(undefined)
      setInput(words)
    },
    matchCase,
    setMatchCase,
    tools,
    setTools,
    hasTools,
    count: matches.length,
    current,
    step,
    busy: typed !== settled && !!input.trim(),
    searching,
    searchOlder,
    inputRef,
    buttonRef,
    focus,
    foundId: query && found >= 0 ? matches[found].id : null,
    foundTool,
  }
}
