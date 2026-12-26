import {
  type CSSProperties,
  type MouseEvent as ReactMouseEvent,
  type ReactNode,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { useTheme } from '../contexts/theme-context'
import { useActiveTheme } from '../hooks/use-active-theme'
import {
  highlightsSupported,
  paintedWindow,
  useFindHighlights,
} from '../hooks/use-find-highlights'
import type { ScreenPoint } from '../hooks/use-go-to-definition'
import { useLinePick } from '../hooks/use-line-pick'
import { BLOCK_LINES, useLineWindow } from '../hooks/use-line-window'
import { useMediaQuery } from '../hooks/use-media-query'
import type { FileBlame } from '../hooks/use-mux-api'
import { formatNumber } from '../i18n/format'
import { useT } from '../i18n/i18n-context'
import { parseCode } from '../utils/definition-find'
import {
  definitionClick,
  definitionModifier,
  nameAround,
} from '../utils/definition-langs'
import { nameNodeAt } from '../utils/definition-local'
import { type DomTextIndex, indexText, rangeOf } from '../utils/dom-text-index'
import type { LineMark } from '../utils/file-position'
import { highlight, type Token } from '../utils/highlight'
import { inPick, pickSpan, type TextLines } from '../utils/line-range'
import { swallowMiddleClick } from '../utils/middle-click'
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

// The highlight that underlines the name under the pointer while Ctrl
// (Cmd on Apple platforms) is held: a click there goes to its definition
export const DEFINITION_HIGHLIGHT = 'termote-definition'

type CaretDocument = Document & {
  caretPositionFromPoint?: (
    x: number,
    y: number,
  ) => { offsetNode: Node; offset: number } | null
  caretRangeFromPoint?: (x: number, y: number) => Range | null
}

// The text node and offset under a point of the screen
function caretAt(doc: Document, x: number, y: number) {
  const d = doc as CaretDocument
  if (d.caretPositionFromPoint) {
    const p = d.caretPositionFromPoint(x, y)
    return p ? { node: p.offsetNode, offset: p.offset } : null
  }
  const r = d.caretRangeFromPoint?.(x, y)
  return r ? { node: r.startContainer, offset: r.startOffset } : null
}

// The line (1-based) and the column in it under a point, on a row's code
// (never its number or blame), with that code's text index
function placeAt(frame: HTMLElement, x: number, y: number, lines: string[]) {
  const caret = caretAt(frame.ownerDocument, x, y)
  if (!caret) return null
  const el =
    caret.node instanceof Element ? caret.node : caret.node.parentElement
  const code = el?.closest('code')
  const row = code?.closest<HTMLElement>('[data-line]')
  if (!code || !row || !frame.contains(row)) return null
  const line = Number(row.dataset.line)
  const idx = indexText(code)
  // An empty line shows a space
  if (idx.text !== lines[line - 1]) return null
  const i = idx.nodes.indexOf(caret.node as Text)
  if (i < 0) return null
  return { line, col: idx.starts[i] + caret.offset, idx }
}

// A name under the pointer: its line (1-based), the column and offset
// pointed at, the name's columns [from, to) and the code's text index
interface DefinitionPlace {
  line: number
  col: number
  offset: number
  name: [number, number]
  idx: DomTextIndex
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
  // Ctrl/Cmd+click on a name (a mouse only): where (line 1-based, col and
  // offset in the lines shown joined with '\n') and the point clicked;
  // newTab for Ctrl/Cmd+Shift+click and a middle click
  onDefinition?: (
    at: { line: number; col: number; offset: number },
    point: ScreenPoint,
    newTab: boolean,
  ) => void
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
  onDefinition,
}: Props) {
  const { resolvedTheme } = useTheme()
  // A color theme's tokens are variables: another theme paints them again
  // without tokenizing
  const colors = useActiveTheme() ? 'termote' : resolvedTheme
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
      if (now) scrollToRange(now, frame.current as Element)
      else nowRow?.scrollIntoView?.({ block: 'center' })
      win?.sync()
    }
  })

  useEffect(() => {
    let live = true
    setTokens(null)
    highlight(text, path, colors).then((t) => {
      if (live) setTokens(t)
    })
    return () => {
      live = false
    }
  }, [text, path, colors])

  // Go to definition: the name under the pointer underlined while the
  // modifier is held, a click there asks for its definition
  const fine = useMediaQuery('(pointer: fine)')
  const definable = !!onDefinition && fine
  // The name under a point, and where it is: set while definable
  const definitionAt =
    useRef<(x: number, y: number) => DefinitionPlace | null>(undefined)
  useEffect(() => {
    const box = frame.current
    if (!definable || !box) return
    let live = true
    const starts = lineStarts(lines)
    // The file's tree, read the first time a name is looked for: a name is
    // then one of its name nodes (never a keyword, a string, a comment);
    // until it is read, or when it cannot be, any word
    let reading = false
    let parsed: Awaited<ReturnType<typeof parseCode>> = null
    const read = () => {
      if (reading) return
      reading = true
      parseCode(path, text).then(
        (p) => {
          if (!live) return
          parsed = p
          update(held)
        },
        () => {},
      )
    }
    const at = (x: number, y: number): DefinitionPlace | null => {
      read()
      const place = placeAt(box, x, y, lines)
      if (!place) return null
      const line = lines[place.line - 1]
      const start = starts[place.line - 1]
      let name = nameAround(line, place.col)
      if (parsed) {
        const node = nameNodeAt(
          parsed.tree,
          parsed.lang,
          start + place.col,
          (a, b) => text.slice(a, b),
        )
        name =
          node && node.to <= start + line.length
            ? [node.from - start, node.to - start]
            : null
      }
      if (!name) return null
      return { ...place, offset: start + place.col, name }
    }
    definitionAt.current = at
    let pointer: { x: number; y: number } | null = null
    let held = false
    let painted: Range | null = null
    const clear = () => {
      if (painted && highlightsSupported()) {
        const h = CSS.highlights.get(DEFINITION_HIGHLIGHT)
        h?.delete(painted)
        if (h?.size === 0) CSS.highlights.delete(DEFINITION_HIGHLIGHT)
      }
      painted = null
      box.style.cursor = ''
    }
    const update = (now: boolean) => {
      held = now
      clear()
      const place = held && pointer && at(pointer.x, pointer.y)
      if (!place) return
      box.style.cursor = 'pointer'
      if (!highlightsSupported()) return
      // A name found is never empty
      painted = rangeOf(place.idx, place.name[0], place.name[1]) as Range
      let h = CSS.highlights.get(DEFINITION_HIGHLIGHT)
      if (!h) {
        h = new Highlight()
        CSS.highlights.set(DEFINITION_HIGHLIGHT, h)
      }
      h.add(painted)
    }
    const onMove = (e: MouseEvent) => {
      pointer = { x: e.clientX, y: e.clientY }
      // Read before a middle click, which no key held announces
      read()
      update(definitionModifier(e))
    }
    const onLeave = () => {
      pointer = null
      clear()
    }
    const onKey = (e: KeyboardEvent) => update(definitionModifier(e))
    const onBlur = () => update(false)
    box.addEventListener('mousemove', onMove)
    box.addEventListener('mouseleave', onLeave)
    box.addEventListener('scroll', clear)
    window.addEventListener('keydown', onKey)
    window.addEventListener('keyup', onKey)
    window.addEventListener('blur', onBlur)
    return () => {
      live = false
      definitionAt.current = undefined
      clear()
      box.removeEventListener('mousemove', onMove)
      box.removeEventListener('mouseleave', onLeave)
      box.removeEventListener('scroll', clear)
      window.removeEventListener('keydown', onKey)
      window.removeEventListener('keyup', onKey)
      window.removeEventListener('blur', onBlur)
    }
  }, [definable, lines, text, path])
  const defineAt = (e: ReactMouseEvent) => {
    const box = frame.current
    const at = definitionAt.current
    const how = definitionClick(e)
    if (!onDefinition || !box || !at || !how) return
    // A selection made: the left click is the browser's
    const sel = box.ownerDocument.getSelection()
    if (e.button === 0 && sel && !sel.isCollapsed) return
    const place = at(e.clientX, e.clientY)
    if (!place) return
    e.preventDefault()
    if (e.button === 1) swallowMiddleClick()
    onDefinition(
      { line: place.line, col: place.col, offset: place.offset },
      { x: e.clientX, y: e.clientY },
      how === 'newTab',
    )
  }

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
        onMouseDown={definable ? defineAt : undefined}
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
