import {
  memo,
  type ReactNode,
  type RefObject,
  startTransition,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { flushSync } from 'react-dom'
import {
  anchorChunks,
  type ChunkHeading,
  type MarkdownDoc,
} from '../utils/markdown-chunks'

// A Markdown file too large to render at once (utils/markdown-chunks.ts),
// drawn as the user reads: each chunk is an empty box about as tall as it
// will be until it comes near the visible part. The last ones read stay
// drawn; those further away are empty boxes again, as tall as they were.

// How far outside the scroll box a chunk is drawn
const NEAR = '800px 0px'

// Chunks drawn at most once they are not near: a page of all of them, for a
// file of some MB, takes too much memory
export const MAX_DRAWN = 40

// How tall the chunks of the files read last were, so that a file opened
// again starts where it was left. Only numbers, by the file's path: another
// file with that path starts from a worse guess.
const KEPT_FILES = 20
const kept = new Map<string, number[]>()

// Cannot tell what is near: all are drawn at once
const everything = () => typeof IntersectionObserver === 'undefined'

const anchorsScroll = () =>
  typeof CSS !== 'undefined' && CSS.supports('overflow-anchor', 'auto')

// What the user did in a chunk that drawing it again would lose: selected
// text, the focus, a table row or a disclosure opened
function inUse(el: Element): boolean {
  const picked = window.getSelection()
  return (
    el.contains(document.activeElement) ||
    (!!picked &&
      !picked.isCollapsed &&
      picked.getRangeAt(0).intersectsNode(el)) ||
    !!el.querySelector('tr[data-open], details[open]')
  )
}

export interface ChunkDrawing {
  // Of each chunk's box while it is empty
  heights: number[]
  drawn: ReadonlySet<number>
  isDrawn: (i: number) => boolean
  // Draws them before it returns
  drawNow: (chunks: number[]) => void
  // Which chunks came near or went away: draws those near when there is time
  // for it, and empties the furthest past MAX_DRAWN
  moved: (near: Map<number, boolean>) => void
  // The first chunk still empty, -1 when there is none
  nextEmpty: number
  // Draws the next few of those still empty, when there is time for it
  drawMore: () => void
  // The element that holds the chunks
  list: RefObject<HTMLDivElement | null>
}

// Drawn at a time by drawMore: each time lays the page out and paints it
const MORE = 4

const boxesOf = (list: RefObject<HTMLDivElement | null>) =>
  Array.from(list.current?.children ?? []) as HTMLElement[]

const heightOf = (el: Element) => el.getBoundingClientRect().height

interface Drawn {
  doc: MarkdownDoc | undefined
  heights: number[]
  chunks: ReadonlySet<number>
}

// The chunks that show from an offset
function showing(heights: number[], from: number) {
  const shown = new Set<number>()
  let top = 0
  heights.forEach((h, i) => {
    if (top + h > from && top < from + window.innerHeight) shown.add(i)
    top += h
  })
  return shown
}

// The file read again and cut into next: what did not change keeps its
// height, and only what is near is drawn again
function redrawn(
  prev: Drawn,
  next: MarkdownDoc,
  sizes: number[],
  near: Set<number>,
) {
  // Small until now, and rendered whole
  if (!prev.doc) {
    const heights = next.chunks.map((c) => c.height)
    return { doc: next, heights, chunks: showing(heights, 0) }
  }
  const before = prev.doc.chunks
  const place = new Map(next.chunks.map((c, i) => [c.text, i]))
  const heightBy = new Map(before.map((c, i) => [c.text, sizes[i]]))
  const same = (i: number) =>
    before[i].text === next.chunks[i]?.text
      ? i
      : (place.get(before[i].text) ?? i)
  return {
    doc: next,
    heights: next.chunks.map((c) => heightBy.get(c.text) || c.height),
    chunks: new Set(
      // Not told yet what is near: what was drawn first
      [...(near.size ? near : prev.chunks)].slice(0, MAX_DRAWN).map(same),
    ),
  }
}

// Which chunks of doc are drawn. First those of the anchor the file opens at,
// else those that show from scrollTop. all: none is emptied (find searches
// what is drawn).
export function useChunkDrawing(
  doc: MarkdownDoc | undefined,
  headings: ChunkHeading[],
  path: string,
  start: { anchor?: string; scrollTop?: number },
  all: boolean,
): ChunkDrawing {
  const list = useRef<HTMLDivElement>(null)
  const near = useRef(new Set<number>())
  const [state, setState] = useState<Drawn>(() => {
    if (!doc) return { doc, heights: [], chunks: new Set() }
    const last = kept.get(path)
    const heights =
      last?.length === doc.chunks.length
        ? [...last]
        : doc.chunks.map((c) => c.height)
    const at = start.anchor ? anchorChunks(doc, headings, start.anchor) : []
    if (at.length) return { doc, heights, chunks: new Set(at) }
    return { doc, heights, chunks: showing(heights, start.scrollTop ?? 0) }
  })
  let now = state
  if (now.doc !== doc) {
    now = doc
      ? redrawn(state, doc, boxesOf(list).map(heightOf), near.current)
      : { doc, heights: [], chunks: new Set() }
    setState(now)
  }
  const { heights, chunks: drawn } = now
  const whole = everything()

  const change = (add: number[], drop: number[] = []) =>
    setState((prev) => {
      if (!drop.length && add.every((i) => prev.chunks.has(i))) return prev
      const chunks = new Set([...prev.chunks, ...add])
      for (const i of drop) chunks.delete(i)
      return { ...prev, chunks }
    })
  const draw = (add: number[], drop?: number[]) =>
    startTransition(() => change(add, drop))
  // The furthest drawn past MAX_DRAWN, their height kept
  const tooFar = (): number[] => {
    const close = [...near.current]
    if (all || !close.length) return []
    const from = Math.min(...close)
    const to = Math.max(...close)
    const away = (i: number) => Math.max(from - i, i - to)
    const boxes = boxesOf(list)
    const far = [...drawn]
      .filter((i) => away(i) > 0)
      .sort((a, b) => away(b) - away(a))
      .slice(0, Math.max(0, new Set([...drawn, ...close]).size - MAX_DRAWN))
      .filter((i) => heightOf(boxes[i]) > 0 && !inUse(boxes[i]))
    for (const i of far) heights[i] = heightOf(boxes[i])
    return far
  }
  const empty = heights.flatMap((_, i) => (whole || drawn.has(i) ? [] : [i]))
  return {
    heights,
    drawn,
    isDrawn: (i) => whole || drawn.has(i),
    drawNow: (chunks) => flushSync(() => change(chunks)),
    moved: (entries) => {
      for (const [i, isNear] of entries) {
        if (isNear) near.current.add(i)
        else near.current.delete(i)
      }
      // Of the file as it was before, with more of them
      for (const i of near.current)
        if (i >= heights.length) near.current.delete(i)
      draw([...near.current], tooFar())
    },
    nextEmpty: empty[0] ?? -1,
    drawMore: () => draw(empty.slice(0, MORE)),
    list,
  }
}

const Chunk = memo(function Chunk({
  index,
  height,
  drawn,
  joins,
  joined,
  render,
}: {
  index: number
  height: number
  drawn: boolean
  // The list it starts in goes on from the chunk before, or into the next
  joins: boolean
  joined: boolean
  render: (index: number) => ReactNode
}) {
  const content = useMemo(
    () => (drawn ? render(index) : null),
    [drawn, render, index],
  )
  return (
    <div
      data-chunk={index}
      // Its margins are part of its height, as they are of the guess
      className={`flow-root ${index ? '' : '[&>*:first-child]:mt-0'} ${joins ? '[&>ul:first-child]:mt-0' : ''} ${joined ? '[&>ul:last-child]:mb-0' : ''}`}
      style={drawn ? undefined : { height }}
    >
      {content}
    </div>
  )
})

export function MarkdownChunks({
  doc,
  path,
  drawing,
  all,
  scroller,
  render,
}: {
  doc: MarkdownDoc
  path: string
  drawing: ChunkDrawing
  // None is emptied (useChunkDrawing's)
  all: boolean
  // The scroll box, once mounted
  scroller: () => HTMLElement
  // Chunk i, rendered; the same function while doc is
  render: (index: number) => ReactNode
}) {
  const { heights, isDrawn, list } = drawing
  const moved = useRef(drawing.moved)
  moved.current = drawing.moved

  // Those coming near are drawn, those left far behind emptied
  // biome-ignore lint/correctness/useExhaustiveDependencies: the boxes are doc's; the scroll box never changes
  useEffect(() => {
    if (everything()) return
    const io = new IntersectionObserver(
      (entries) =>
        moved.current(
          new Map(
            entries.map((e) => [
              Number((e.target as HTMLElement).dataset.chunk),
              e.isIntersecting,
            ]),
          ),
        ),
      { root: scroller(), rootMargin: NEAR },
    )
    for (const el of boxesOf(list)) io.observe(el)
    return () => io.disconnect()
  }, [doc])
  // Those find drew
  useEffect(() => {
    if (!all) moved.current(new Map())
  }, [all])

  // One drawn above the visible part, taller or shorter than its box: what
  // is read stays in place. Browsers with scroll anchoring do it themselves.
  const before = useRef<boolean[]>([])
  useLayoutEffect(() => {
    const was = before.current
    before.current = heights.map((_, i) => isDrawn(i))
    if (!was.length || anchorsScroll()) return
    const box = scroller()
    boxesOf(list).forEach((el, i) => {
      if (was[i] || !before.current[i]) return
      const top = box.getBoundingClientRect().top
      const rect = el.getBoundingClientRect()
      if (rect.top + heights[i] <= top)
        box.scrollTop += rect.height - heights[i]
    })
  })

  // biome-ignore lint/correctness/useExhaustiveDependencies: measured as the file goes
  useLayoutEffect(
    () => () => {
      const now = boxesOf(list).map(heightOf)
      // Not laid out: nothing to learn
      if (!now.some((h) => h > 0)) return
      kept.delete(path)
      kept.set(path, now)
      if (kept.size > KEPT_FILES) kept.delete([...kept.keys()][0])
    },
    [doc, path],
  )

  return (
    <div ref={list}>
      {doc.chunks.map((c, i) => (
        <Chunk
          // biome-ignore lint/suspicious/noArrayIndexKey: a chunk is its place in the file
          key={i}
          index={i}
          height={heights[i]}
          drawn={isDrawn(i)}
          joins={c.joins}
          joined={!!doc.chunks[i + 1]?.joins}
          render={render}
        />
      ))}
    </div>
  )
}
