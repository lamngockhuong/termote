import {
  type CSSProperties,
  type ReactNode,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { useTheme } from '../contexts/theme-context'
import { paintedWindow, useFindHighlights } from '../hooks/use-find-highlights'
import { useLinePick } from '../hooks/use-line-pick'
import { BLOCK_LINES, useLineWindow } from '../hooks/use-line-window'
import type { FileBlame } from '../hooks/use-mux-api'
import { formatNumber } from '../i18n/format'
import { useT } from '../i18n/i18n-context'
import { type DomTextIndex, indexText, rangeOf } from '../utils/dom-text-index'
import type { LineMark } from '../utils/file-position'
import { highlight, type Token } from '../utils/highlight'
import { inPick, pickSpan, type TextLines } from '../utils/line-range'
import { lineText } from '../utils/review-message'
import { rangeFrom } from '../utils/text-find'
import { BlameCell, BlamePopover, blameWidth, lineOwners } from './blame-gutter'
import { LineCommentBar, LineGutterButton } from './line-comment-bar'
import { scrollToRange, type TextFind } from './preview-find'

// The code frame shared by Files and Changes: a gutter of line numbers that
// stays put while the code scrolls sideways (or wraps), in the terminal font.
export const CODE_FRAME =
  'min-h-0 flex-1 overflow-auto bg-bg font-term text-[12px] leading-[1.6] text-fg'

export function codeText(wrap: boolean) {
  return wrap
    ? 'min-w-0 flex-1 whitespace-pre-wrap break-all'
    : 'whitespace-pre pr-4'
}

// A line number column; the caller gives its colour (subtler on plain lines
// than on diff backgrounds)
export const GUTTER_CELL = 'shrink-0 select-none px-2 text-right tabular-nums'
export const GUTTER = `sticky left-0 bg-inherit ${GUTTER_CELL}`

// The lines of a file; a final newline does not open an empty last line.
export function splitLines(text: string): string[] {
  const lines = text.split('\n')
  if (lines.length > 1 && lines[lines.length - 1] === '') lines.pop()
  return lines
}

// Past this many lines only the lines near the view are in the page (a few
// DOM nodes a row: tens of thousands stall a tablet for seconds). Up to it
// every line is, so the browser's find and a selection see the whole file.
export const WINDOW_FROM_LINES = 2000
// Lines shown at most: browsers cap an element's height (Firefox near 17.9
// million px, about 930,000 rows), and 4 MiB of short lines is millions
export const MAX_LINES = 400_000

// The part of text the view shows (its first MAX_LINES lines): what Find in
// file searches, in the same offsets as the lines joined
export function shownCodeText(text: string) {
  let at = -1
  for (let n = 0; n < MAX_LINES; n++) {
    at = text.indexOf('\n', at + 1)
    if (at < 0) return text
  }
  return text.slice(0, at)
}

// Where each line starts in the lines joined with '\n'
export function lineStarts(lines: string[]): Int32Array {
  const out = new Int32Array(lines.length)
  let at = 0
  for (let i = 0; i < lines.length; i++) {
    out[i] = at
    at += lines[i].length + 1
  }
  return out
}

// The line (0-based) an offset of the lines joined is on
export function lineAt(starts: Int32Array, offset: number) {
  let lo = 0
  let hi = starts.length - 1
  while (lo < hi) {
    const mid = (lo + hi + 1) >> 1
    if (starts[mid] <= offset) lo = mid
    else hi = mid - 1
  }
  return lo
}

// fontStyle bits from Shiki
const ITALIC = 1
const BOLD = 2
const UNDERLINE = 4

export function tokenStyle([, color, font = 0]: Token): CSSProperties {
  return {
    color,
    fontStyle: font & ITALIC ? 'italic' : undefined,
    fontWeight: font & BOLD ? 'bold' : undefined,
    textDecoration: font & UNDERLINE ? 'underline' : undefined,
  }
}

interface Props {
  text: string
  // Picks the language
  path: string
  wrap: boolean
  // Where it starts scrolled to (a tab shown again)
  scrollTop?: number
  // A line (1-based) to show in the middle and highlight instead, each
  // time jump changes (a search result picked, the same one again too);
  // marks: the lines highlighted with it (a range, a list of lines)
  line?: number
  marks?: LineMark[]
  jump?: number
  // Lines may be picked by their numbers for a review comment
  onLineComment?: (lines: TextLines) => void
  // The lines a comment is on
  commentedLines?: Set<number>
  // Who last changed each line: a column before the line numbers, left out
  // (with a note) when git blamed another number of lines than are shown
  blame?: BlameView
  // Find in file's matches, in the lines shown joined with '\n'
  // (shownCodeText): painted on the lines in the page, the current one
  // brought into it each time moved changes. Never the line numbers.
  find?: TextFind
}

export interface BlameView {
  data: FileBlame
  // Initials instead of names: a narrow screen
  compact: boolean
  // Tells the user something (the hash copied)
  notify: (msg: string) => void
}

// A text file with line numbers, highlighted once the worker answers; plain
// until then and whenever it does not.
export function CodeBlock({
  text,
  path,
  wrap,
  scrollTop,
  line,
  marks,
  jump,
  onLineComment,
  commentedLines,
  blame,
  find,
}: Props) {
  const { resolvedTheme } = useTheme()
  const { t, locale } = useT()
  const all = useMemo(() => splitLines(text), [text])
  const lines = useMemo(
    () => (all.length > MAX_LINES ? all.slice(0, MAX_LINES) : all),
    [all],
  )
  const [tokens, setTokens] = useState<Token[][] | null>(null)
  const frame = useRef<HTMLDivElement>(null)
  const win = useLineWindow(
    frame,
    lines,
    wrap,
    lines.length > WINDOW_FROM_LINES,
  )
  // A line asked for, scrolled to once its rows are in the page
  const pending = useRef<number>(undefined)
  // The line (or the lines marked with it) picked last, highlighted until
  // the next pick
  const [marked, setMarked] = useState<LineMark[]>()
  const { pick, press, clear } = useLinePick()
  // Lines picked in a file read again may hold something else now. Dropped
  // while rendering the new text, not in an effect: a mount effect still
  // pending would drop a line picked right after the file showed.
  const [pickedIn, setPickedIn] = useState(text)
  if (pickedIn !== text) {
    setPickedIn(text)
    clear()
  }

  // biome-ignore lint/correctness/useExhaustiveDependencies: only where it opens
  useLayoutEffect(() => {
    if (line) return
    if (scrollTop && frame.current) frame.current.scrollTop = scrollTop
    win?.sync()
  }, [])

  // The rows are there before the tokens (plain text first): once per pick
  // biome-ignore lint/correctness/useExhaustiveDependencies: once per pick
  useLayoutEffect(() => {
    if (!line) return
    // Lines past the file's last one have no row: nothing shows for them
    setMarked(marks?.length ? marks : [{ from: line, to: line }])
    pending.current = line
    win?.reveal(line)
  }, [jump])
  // After every render: the line asked for, once it is there
  useLayoutEffect(() => {
    const at = pending.current
    if (!at) return
    const row = frame.current?.querySelector(`[data-line="${at}"]`)
    if (!row && win && at <= lines.length) return
    pending.current = undefined
    row?.scrollIntoView?.({ block: 'center' })
    win?.sync()
  })

  // Find in file: the line of the current match brought into the page
  // each time it moves, then scrolled to once its row is there (below)
  const finding = !!find
  const starts = useMemo(
    () => (finding ? lineStarts(lines) : undefined),
    [finding, lines],
  )
  // Each move asked, numbered for this view's life (find closed and opened
  // again counts its moves from the start)
  const findSeq = useRef(0)
  const findWanted = useRef(0)
  const findDone = useRef(0)
  // biome-ignore lint/correctness/useExhaustiveDependencies: once per move
  useLayoutEffect(() => {
    // moved 0: none asked yet
    if (!find?.moved || !starts || find.current >= find.ranges.length >> 1)
      return
    findWanted.current = ++findSeq.current
    win?.reveal(lineAt(starts, find.ranges[2 * find.current]) + 1)
  }, [find?.moved])
  const paint = useFindHighlights()
  // What the matches were last painted for: a render that changes none of
  // it (a hover, a line picked) paints nothing again
  const paintedFor = useRef<unknown[]>([])
  // After a render that moved the window, brought the tokens or changed the
  // matches: the matches on the rows in the page, made in each line's code
  // only
  useLayoutEffect(() => {
    const key = [
      find?.ranges,
      find?.current,
      findWanted.current,
      win?.first,
      win?.last,
      tokens,
      wrap,
      lines,
    ]
    if (key.every((k, i) => k === paintedFor.current[i])) return
    paintedFor.current = key
    const box = frame.current
    const n = find ? find.ranges.length >> 1 : 0
    if (!find || !starts || !box || !n) {
      paint([], null)
      return
    }
    const { ranges, current } = find
    const [from, to] = paintedWindow(n, current)
    const all: Range[] = []
    let now: Range | null = null
    // The current match's row, when it has no text to make a range in (a
    // line break matched on an empty line)
    let nowRow: HTMLElement | null = null
    for (const row of box.querySelectorAll<HTMLElement>('[data-line]')) {
      const i = Number(row.dataset.line) - 1
      const start = starts[i]
      const end = start + lines[i].length
      // Every row has its code
      const code = row.querySelector('code') as HTMLElement
      let idx: DomTextIndex | undefined
      // A match that starts at the line's break is on the line
      for (
        let k = Math.max(rangeFrom(ranges, start), from);
        k < to && ranges[2 * k] <= end;
        k++
      ) {
        idx ??= indexText(code)
        // Not the line's text (an empty line shows a space): nothing there
        if (idx.text !== lines[i]) {
          if (k === current) nowRow = row
          break
        }
        const a = Math.max(ranges[2 * k], start) - start
        const b = Math.min(ranges[2 * k + 1], end) - start
        // In the line's text, which is there; empty for its break alone
        const r = rangeOf(idx, a, b, true) as Range
        if (b > a) all.push(r)
        if (k === current && !now) now = r
      }
    }
    paint(all, now)
    if ((now || nowRow) && findDone.current !== findWanted.current) {
      findDone.current = findWanted.current
      if (now) scrollToRange(now)
      else nowRow?.scrollIntoView?.({ block: 'center' })
      win?.sync()
    }
  })

  useEffect(() => {
    let live = true
    setTokens(null)
    highlight(text, path, resolvedTheme).then((t) => {
      if (live) setTokens(t)
    })
    return () => {
      live = false
    }
  }, [text, path, resolvedTheme])

  // Blamed lines are the file's: none for an empty one, which still shows one
  const blamed = blame?.data
  const owners = useMemo(
    () =>
      blamed && blamed.lines === (text === '' ? 0 : all.length)
        ? lineOwners(blamed)
        : null,
    [blamed, text, all],
  )
  const [opened, setOpened] = useState<{ hash: string; anchor: HTMLElement }>()
  const openedCommit = opened && owners && blame?.data.commits[opened.hash]
  const blameW = owners ? blameWidth(!!blame?.compact) : ''

  const gutter = `${String(lines.length).length + 1}ch`
  const span = pick && pickSpan(pick)
  // Unwrapped, the rows in the page are as wide as the widest line, not
  // only the widest of those shown
  const wide = !!win && !wrap
  const widest = useMemo(() => {
    let n = 0
    if (wide) for (const l of lines) n = Math.max(n, l.length)
    return n
  }, [wide, lines])
  const row = (i: number) => {
    const parts = tokens?.[i]
    let content: ReactNode = lines[i]
    if (parts) {
      content = parts.map((t, j) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: tokens of one line never move
        <span key={j} style={tokenStyle(t)}>
          {t[0]}
        </span>
      ))
    }
    const number = onLineComment ? (
      <LineGutterButton
        line={i + 1}
        commented={!!commentedLines?.has(i + 1)}
        onPress={(shift) => press(0, i + 1, shift)}
      >
        <span
          className={`${GUTTER_CELL} text-fg-subtle`}
          style={{ minWidth: gutter }}
        >
          {i + 1}
        </span>
      </LineGutterButton>
    ) : (
      <span
        aria-hidden="true"
        className={`${GUTTER} text-fg-subtle`}
        style={{ minWidth: gutter }}
      >
        {i + 1}
      </span>
    )
    return (
      <div
        key={i}
        data-line={i + 1}
        className={`flex ${marked?.some((m) => i + 1 >= m.from && i + 1 <= m.to) || inPick(pick, 0, i + 1) ? 'bg-accent/15' : 'bg-bg'}`}
      >
        {owners ? (
          // One sticky box: the blame and the number stay put together
          <div className="sticky left-0 z-[1] flex shrink-0 bg-inherit">
            <BlameCell
              owner={owners[i]}
              first={i === 0 || owners[i - 1] !== owners[i]}
              line={i + 1}
              commit={blame?.data.commits[owners[i]]}
              compact={!!blame?.compact}
              onOpen={(hash, anchor) => setOpened({ hash, anchor })}
            />
            {number}
          </div>
        ) : (
          number
        )}
        <code className={codeText(wrap)}>{content || ' '}</code>
      </div>
    )
  }
  const blocks: ReactNode[] = []
  if (win) {
    for (let b = win.first; b <= win.last; b++) {
      const rows: ReactNode[] = []
      const end = Math.min(lines.length, (b + 1) * BLOCK_LINES)
      for (let i = b * BLOCK_LINES; i < end; i++) rows.push(row(i))
      blocks.push(
        <div key={b} data-block={b} ref={win.measure(b)}>
          {rows}
        </div>,
      )
    }
  }
  return (
    <>
      {blame && !owners && (
        <p className="shrink-0 border-b border-border px-3 py-1 font-sans text-[12px] text-fg-subtle">
          {t('files.blame.mismatch')}
        </p>
      )}
      <div
        ref={frame}
        className={CODE_FRAME}
        // The window keeps the view in place itself when a block above it
        // is measured
        style={win ? { overflowAnchor: 'none' } : undefined}
        data-testid="code-block"
        data-scroll-restore
        data-native-menu
      >
        <div
          className={wrap ? '' : 'w-max min-w-full'}
          style={
            widest
              ? {
                  minWidth: `max(100%, calc(${blameW || '0px'} + ${gutter} + ${widest}ch + 2rem))`,
                }
              : undefined
          }
        >
          {win ? (
            <>
              <div style={{ height: win.before }} />
              {blocks}
              <div style={{ height: win.after }} />
            </>
          ) : (
            lines.map((_, i) => row(i))
          )}
        </div>
        {all.length > lines.length && (
          <p className="px-4 py-2 font-sans text-fg-subtle">
            {t('files.viewer.moreLines', {
              n: formatNumber(all.length - lines.length, locale),
            })}
          </p>
        )}
      </div>
      {onLineComment && span && (
        <LineCommentBar
          label={capitalized(lineText({ start: span[0], end: span[1] }, t))}
          onComment={() => {
            onLineComment({
              from: span[0],
              to: span[1],
              lines: lines.slice(span[0] - 1, span[1]),
            })
            clear()
          }}
          onClear={clear}
        />
      )}
      {opened && openedCommit && blame && (
        <BlamePopover
          hash={opened.hash}
          commit={openedCommit}
          anchor={opened.anchor}
          notify={blame.notify}
          onClose={() => setOpened(undefined)}
        />
      )}
    </>
  )
}

export const capitalized = (s: string) => s[0].toUpperCase() + s.slice(1)
