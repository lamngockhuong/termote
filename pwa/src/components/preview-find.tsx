import {
  type Ref,
  type RefObject,
  useEffect,
  useImperativeHandle,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import type { FindStatus } from '../hooks/use-csv-find'
import { paintedWindow, useFindHighlights } from '../hooks/use-find-highlights'
import { type TextFindState, useTextFind } from '../hooks/use-text-find'
import { useT } from '../i18n/i18n-context'
import {
  type DomTextIndex,
  indexText,
  moveOffset,
  rangeOf,
} from '../utils/dom-text-index'
import { rangeFrom, type TextFindOptions } from '../utils/text-find'
import { type FindFlags, TableFindBar } from './table-find-bar'

// What the file's viewer drives: Ctrl/Cmd+F again focuses the box, F3 steps
export interface PreviewFindHandle {
  focus: () => void
  step: (step: 1 | -1) => void
}

// The element of a preview whose text is searched (a Markdown file's, a
// Word document's)
export const PREVIEW_FIND_ROOT = 'data-preview-find-root'

// How long the page stays the same before its text is read again (a
// diagram drawn, an image loaded, the file read again)
export const REINDEX_DEBOUNCE = 150

const NO_FLAGS: FindFlags = { matchCase: false, wholeCell: false, regex: false }

export interface PreviewFindCore {
  input: string
  setInput: (input: string) => void
  flags: FindFlags
  setFlags: (flags: FindFlags) => void
  found: TextFindState
  // A search is running, or about to
  searching: boolean
  // The current match, among found.ranges
  current: number
  step: (step: 1 | -1) => void
  // Changes each time the current match should be scrolled to: a step, or
  // the first matches of what was typed (not the same ones found again)
  moved: number
  // Where the current match starts in the text: a source moves it when its
  // text changes before it
  anchor: RefObject<number>
  inputRef: RefObject<HTMLInputElement | null>
}

// What to find, the matches in text and the current one, kept on the same
// match (by where it starts) when the text changes under it. of: the file
// text is the start of, when more of it is added at its end as it is read:
// the matches found so far stay while a longer text is searched.
export function usePreviewFind(text: string, of?: unknown): PreviewFindCore {
  const [input, setInput] = useState('')
  const [flags, setFlags] = useState<FindFlags>(NO_FLAGS)
  const opts = useMemo<TextFindOptions>(
    () => ({ query: input, matchCase: flags.matchCase, regex: flags.regex }),
    [input, flags.matchCase, flags.regex],
  )
  const now = useTextFind(text, opts)
  const [current, setCurrent] = useState(0)
  const [moved, setMoved] = useState(0)
  const inputRef = useRef<HTMLInputElement>(null)
  // Where the current match starts in the text
  const anchor = useRef(-1)
  const [seen, setSeen] = useState<{
    ranges: Int32Array
    opts: unknown
    of: unknown
  }>()
  // Found in a shorter text of the same file, with the same query
  const shorter =
    of !== undefined && seen?.of === of && seen.opts === opts ? seen : undefined
  const searching = now.status === 'busy'
  const found: TextFindState =
    searching && shorter ? { ranges: shorter.ranges, status: 'ready' } : now
  const { ranges, status } = found
  const n = ranges.length >> 1
  if (status === 'ready' && seen?.ranges !== ranges) {
    const same = seen?.opts === opts
    setSeen({ ranges, opts, of })
    setCurrent(
      same && anchor.current >= 0
        ? Math.min(rangeFrom(ranges, anchor.current), Math.max(n - 1, 0))
        : 0,
    )
    if (!same) setMoved((m) => m + 1)
  }
  // Not while a search runs: the text changed under it, and the place
  // moved with it (a source's moveOffset) is what the new matches keep
  useEffect(() => {
    if (status !== 'ready') return
    anchor.current = current < n ? ranges[2 * current] : -1
  }, [ranges, current, n, status])

  const step = (s: 1 | -1) => {
    if (!n) return
    setCurrent((c) => (c + s + n) % n)
    setMoved((m) => m + 1)
  }
  return {
    input,
    setInput,
    flags,
    setFlags,
    found,
    searching,
    current: Math.min(current, Math.max(n - 1, 0)),
    step,
    moved,
    anchor,
    inputRef,
  }
}

// The bar of a preview's find: what to find, how, where among the matches
export function PreviewFindBar({
  core,
  onClose,
  barRef,
  reading = false,
  failed,
}: {
  core: PreviewFindCore
  onClose: () => void
  // More of the file's text is still to be read and searched
  reading?: boolean
  // Why the rest of it never will be
  failed?: FindStatus
  barRef?: Ref<HTMLDivElement>
}) {
  const { t } = useT()
  return (
    <div ref={barRef} className="contents">
      <TableFindBar
        label={t('files.previewFind.label')}
        toggles={['matchCase', 'regex']}
        input={core.input}
        onInput={core.setInput}
        flags={core.flags}
        onFlags={core.setFlags}
        status={failed ?? core.found.status}
        searching={reading}
        count={core.found.ranges.length >> 1}
        current={core.current}
        hidden={0}
        onStep={core.step}
        onClose={onClose}
        inputRef={core.inputRef}
      />
    </div>
  )
}

// Set on a disclosure find opened: the user did not (markdown-chunks.tsx)
export const FIND_OPENED = 'data-find-opened'

// Opens the closed disclosures a node is in, then scrolls it to the middle
// of the view (along an inner scroller first: a wide table, a code block)
export function scrollToRange(range: Range) {
  const el = range.startContainer.parentElement
  if (!el) return
  for (
    let d = el.closest('details');
    d;
    d = d.parentElement?.closest('details') ?? null
  ) {
    if (!d.open) d.setAttribute(FIND_OPENED, '')
    d.open = true
  }
  el.scrollIntoView?.({ block: 'center', inline: 'nearest' })
  // A long paragraph: the match itself to the middle, not its element
  const rect = range.getBoundingClientRect?.()
  if (!rect || rect.height === 0) return
  for (let s = el.parentElement; s; s = s.parentElement) {
    const { overflowY } = getComputedStyle(s)
    if (overflowY !== 'auto' && overflowY !== 'scroll') continue
    const box = s.getBoundingClientRect()
    s.scrollTop += rect.top + rect.height / 2 - (box.top + box.height / 2)
    return
  }
}

// What the viewer drives (PreviewFindHandle), the box focused as find
// opens, and what gives the focus back as it closes: to what had it before,
// else nothing (a preview takes no focus of its own)
export function useFindControls(
  core: PreviewFindCore,
  ref?: Ref<PreviewFindHandle>,
) {
  const opener = useRef<Element | null>(null)
  if (opener.current === null && typeof document !== 'undefined')
    opener.current = document.activeElement
  useImperativeHandle(ref, () => ({
    focus: () => {
      core.inputRef.current?.focus()
      core.inputRef.current?.select()
    },
    step: core.step,
  }))
  // biome-ignore lint/correctness/useExhaustiveDependencies: once, as it opens
  useEffect(() => {
    core.inputRef.current?.focus()
  }, [])
  return () => {
    const el = opener.current
    if (el instanceof HTMLElement && el.isConnected && el !== document.body) {
      el.focus({ preventScroll: true })
      return
    }
    ;(document.activeElement as HTMLElement | null)?.blur()
  }
}

// Find in the text of a preview's DOM (scope's [data-preview-find-root]):
// the matches painted where they are, without changing the page. The text
// is read again whenever the page changes (a diagram drawn, the file read
// again), keeping the current match.
export function PreviewFind({
  scope,
  onClose,
  ref,
}: {
  // The viewer the preview is in; its root is found when it shows
  scope: RefObject<HTMLElement | null>
  onClose: () => void
  ref?: Ref<PreviewFindHandle>
}) {
  const [index, setIndex] = useState<DomTextIndex | null>(null)
  const indexRef = useRef<DomTextIndex | null>(null)
  const barRef = useRef<HTMLDivElement>(null)
  const core = usePreviewFind(index?.text ?? '')
  const paint = useFindHighlights()
  const anchor = core.anchor
  const focusBack = useFindControls(core, ref)

  // The text, read now and again after the page changed; not for changes
  // in the bar itself
  useEffect(() => {
    const el = scope.current
    if (!el) return
    let timer: ReturnType<typeof setTimeout> | undefined
    const read = () => {
      const root = el.querySelector<HTMLElement>(`[${PREVIEW_FIND_ROOT}]`)
      const old = indexRef.current
      const next = root ? indexText(root) : null
      if (
        old &&
        next &&
        old.text === next.text &&
        old.nodes.length === next.nodes.length &&
        old.nodes.every((node, i) => node === next.nodes[i])
      )
        return
      // The current match stays where its text went
      if (old && next && anchor.current >= 0)
        anchor.current = moveOffset(old, next, anchor.current)
      indexRef.current = next
      setIndex(next)
    }
    read()
    const mo = new MutationObserver((records) => {
      const bar = barRef.current
      if (bar && records.every((r) => bar.contains(r.target))) return
      clearTimeout(timer)
      timer = setTimeout(read, REINDEX_DEBOUNCE)
    })
    mo.observe(el, { childList: true, subtree: true, characterData: true })
    return () => {
      clearTimeout(timer)
      mo.disconnect()
    }
  }, [scope, anchor])

  // The matches painted, around the current one; scrolled to when it moved.
  // In the commit that shows the count, not a task after it: the bar never
  // says "1 of 3" while the page still shows the old matches or none
  const scrolled = useRef(0)
  const { ranges } = core.found
  const { current, moved } = core
  useLayoutEffect(() => {
    const n = ranges.length >> 1
    if (!index || !n) {
      paint([], null)
      return
    }
    const [from, to] = paintedWindow(n, current)
    const all: Range[] = []
    let now: Range | null = null
    for (let i = from; i < to; i++) {
      // Found in this index's text (a newer text is searched before its
      // matches show): never empty
      const r = rangeOf(index, ranges[2 * i], ranges[2 * i + 1]) as Range
      all.push(r)
      if (i === current) now = r
    }
    paint(all, now)
    if (now && scrolled.current !== moved) {
      scrolled.current = moved
      scrollToRange(now)
    }
  }, [index, ranges, current, moved, paint])

  const close = () => {
    paint([], null)
    focusBack()
    onClose()
  }
  return <PreviewFindBar core={core} onClose={close} barRef={barRef} />
}

// The matches of a find in a text the view paints itself (CodeBlock), and
// which is current; moved changes each time it should be scrolled to
export interface TextFind {
  ranges: Int32Array
  current: number
  moved: number
}

// Find in a text the view draws only in part (the code view of a long
// file): the matches go to the view (onFind), which shows and paints them
export function TextPreviewFind({
  text,
  onFind,
  onClose,
  ref,
}: {
  text: string
  onFind: (find: TextFind | undefined) => void
  onClose: () => void
  ref?: Ref<PreviewFindHandle>
}) {
  const core = usePreviewFind(text)
  const focusBack = useFindControls(core, ref)
  const { ranges } = core.found
  const { current, moved } = core
  const report = useRef(onFind)
  report.current = onFind
  useEffect(() => {
    report.current({ ranges, current, moved })
  }, [ranges, current, moved])
  useEffect(() => () => report.current(undefined), [])
  const close = () => {
    focusBack()
    onClose()
  }
  return <PreviewFindBar core={core} onClose={close} />
}
