import {
  type Ref,
  type RefObject,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { useChunkTexts } from '../hooks/use-chunk-texts'
import { MAX_PAINTED, useFindHighlights } from '../hooks/use-find-highlights'
import { useT } from '../i18n/i18n-context'
import { type DomTextIndex, indexText, rangeOf } from '../utils/dom-text-index'
import type { MarkdownDoc } from '../utils/markdown-chunks'
import type { MarkdownTextOptions } from '../utils/markdown-text'
import {
  comparePage,
  type FileText,
  frontMatterText,
  joinParts,
  movePlace,
  type PageText,
  partAt,
  partEnd,
  placeInPage,
} from '../utils/markdown-text-parts'
import { scrollWithin } from '../utils/scroll-within'
import { rangeFrom } from '../utils/text-find'
import {
  PREVIEW_FIND_ROOT,
  PreviewFindBar,
  type PreviewFindHandle,
  scrollToRange,
  useFindControls,
  usePreviewFind,
} from './preview-find'

// Find in a Markdown file drawn in chunks (markdown-chunks.tsx): its text is
// read in a worker (hooks/use-chunk-texts.ts) and searched as it is read,
// without drawing it. Only the chunk of the current match is drawn, and the
// view brings those around it, so a file of some MB takes no more of the
// page while find is open than while it is read.

// What the preview does for find
export interface ChunksHandle {
  // Draws chunk i before it returns
  draw: (i: number) => void
  // Calls restore as what is drawn changes, until the user scrolls
  hold: (restore: () => void) => void
}

const FRONT = '[data-find-part="front"]'
const PARTS = `${FRONT}, [data-chunk]`
// In the page of a part, not in the text read of it: a diagram's source, the
// name of a picture, a table's tools and its copy in full screen
const NOT_TEXT = '[data-find-part="none"], dialog'

// What the page of a part shows, against the text read of it
interface Page {
  index: DomTextIndex
  file: FileText
  text: PageText
}

// How far a box is from the middle of the view
function distance(el: Element, view: DOMRect) {
  const rect = el.getBoundingClientRect()
  const middle = view.top + view.height / 2
  return Math.max(rect.top - middle, middle - rect.bottom, 0)
}

export function MarkdownChunkFind({
  scope,
  doc,
  text,
  path,
  images,
  chunks,
  onClose,
  ref,
}: {
  // The viewer the preview is in
  scope: RefObject<HTMLElement | null>
  doc: MarkdownDoc
  // The file's, which doc was cut from
  text: string
  path: string
  // The preview reads the file's relative images
  images: boolean
  chunks: RefObject<ChunksHandle | null>
  onClose: () => void
  ref?: Ref<PreviewFindHandle>
}) {
  const { t } = useT()
  const image = t('files.markdown.image')
  const imageMissing = t('files.markdown.imageMissing')
  const unavailable = t('files.markdown.unavailable')
  const opts = useMemo<MarkdownTextOptions>(
    () => ({ path, images, image, imageMissing, unavailable }),
    [path, images, image, imageMissing, unavailable],
  )
  const read = useChunkTexts(doc, opts)
  const front = useMemo(() => frontMatterText(text), [text])
  const latest = useMemo(
    () => joinParts(doc, front, read.texts),
    [doc, front, read.texts],
  )
  // The text searched: more of it once the search of what there was is done
  const [file, setFile] = useState(latest)
  const core = usePreviewFind(file.text, file.doc)
  const { anchor, current, moved, searching } = core
  const { ranges, status } = core.found
  const settled = read.done || !!read.failed
  useEffect(() => {
    if (file === latest) return
    if (file.doc !== latest.doc) {
      // The file changed: once it is all read, find stays where it was
      if (!settled) return
      if (anchor.current >= 0)
        anchor.current = movePlace(file, latest, anchor.current)
    } else if (searching || status !== 'ready') return
    setFile(latest)
  }, [file, latest, settled, searching, status, anchor])

  const barRef = useRef<HTMLDivElement>(null)
  const paint = useFindHighlights()
  const focusBack = useFindControls(core, ref)
  // The text of each part's page, read once until it changes
  const pages = useRef(new WeakMap<Element, Page>())
  // The matches of what the page shows: none of the file as it was before
  const matches = file.doc === doc ? ranges : undefined
  const shown = useRef({ file, matches, current })
  shown.current = { file, matches, current }

  const rootOf = () =>
    scope.current?.querySelector<HTMLElement>(`[${PREVIEW_FIND_ROOT}]`)
  const partOf = (el: Element, { front }: FileText) =>
    el.matches(FRONT) ? 0 : Number((el as HTMLElement).dataset.chunk) + front
  // Match m of a part, in its page: null when it does not show there (or the
  // chunk is not drawn)
  const rangeIn = (el: Element, m: number): Range | null => {
    const { file, matches } = shown.current
    const found = matches as Int32Array
    if (!el.firstChild) return null
    const i = partOf(el, file)
    const from = file.starts[i]
    const to = partEnd(file, i)
    let page = pages.current.get(el)
    if (page?.file !== file) {
      const index = page?.index ?? indexText(el, NOT_TEXT)
      const text = comparePage(file.text.slice(from, to), index.text)
      page = { index, file, text }
      pages.current.set(el, page)
    }
    const start = found[2 * m] - from
    // A regex may match into the next part
    const end = Math.min(found[2 * m + 1], to) - from
    const at = placeInPage(page.text, start, end)
    return at && rangeOf(page.index, ...at)
  }
  // The current match's part, once drawn, and the match there
  const place = () => {
    const { file, matches, current } = shown.current
    const root = rootOf()
    if (!root || !matches?.length) return
    const part = partAt(file, matches[2 * current])
    const el = Array.from(root.querySelectorAll(PARTS)).find(
      (e) => partOf(e, file) === part,
    )
    if (!el) return
    return {
      root,
      el,
      chunk: part - file.front,
      range: () => rangeIn(el, current),
    }
  }
  // The matches of what is drawn, the nearest to the view first
  const paintDrawn = () => {
    const { file, matches } = shown.current
    const root = rootOf()
    if (!root || !matches?.length) {
      paint([], null)
      return
    }
    const view = root.getBoundingClientRect()
    const drawn = Array.from(root.querySelectorAll(PARTS))
      .filter((el) => el.firstChild)
      .map((el) => ({ el, away: distance(el, view) }))
      .sort((a, b) => a.away - b.away)
    const all: Range[] = []
    for (const { el } of drawn) {
      const i = partOf(el, file)
      // Not read yet
      if (i >= file.starts.length) continue
      const end = partEnd(file, i)
      for (
        let m = rangeFrom(matches, file.starts[i]);
        matches[2 * m] < end && all.length < MAX_PAINTED;
        m++
      ) {
        // One from the part before that runs into this one is that part's
        if (matches[2 * m] < file.starts[i]) continue
        const range = rangeIn(el, m)
        if (range) all.push(range)
      }
    }
    const now = place()
    paint(all, now ? now.range() : null)
  }
  // Paints, and scrolls to the current match once it moved, its chunk drawn
  // first. Never while React commits: it draws nothing at once then.
  const scrolled = useRef(0)
  const settle = () => {
    const now = scrolled.current !== moved && place()
    if (now) {
      scrolled.current = moved
      if (!now.el.firstChild) {
        chunks.current?.draw(now.chunk)
        pages.current.delete(now.el)
      }
    }
    paintDrawn()
    if (!now) return
    const range = now.range()
    if (range) scrollToRange(range, now.root)
    else scrollWithin(now.root, now.el, 'center')
    chunks.current?.hold(() => {
      const at = place()
      const range = at?.range()
      if (at && range) scrollToRange(range, at.root)
    })
  }
  const latestSettle = useRef(settle)
  latestSettle.current = settle

  // Painted again as chunks are drawn and emptied, and as what they show
  // changes; not for changes in the bar itself
  useEffect(() => {
    const el = scope.current
    if (!el) return
    let frame = 0
    const mo = new MutationObserver((records) => {
      const others = records.filter((r) => !barRef.current?.contains(r.target))
      if (!others.length) return
      for (const { target } of others) {
        const at = target instanceof Element ? target : target.parentElement
        const part = at?.closest(PARTS)
        if (part) pages.current.delete(part)
      }
      if (frame) return
      frame = requestAnimationFrame(() => {
        frame = 0
        latestSettle.current()
      })
    })
    mo.observe(el, { childList: true, subtree: true, characterData: true })
    return () => {
      cancelAnimationFrame(frame)
      mo.disconnect()
    }
  }, [scope])

  // Before the browser paints the count, never after it
  // biome-ignore lint/correctness/useExhaustiveDependencies: what is painted, and where it goes
  useLayoutEffect(() => {
    let gone = false
    queueMicrotask(() => {
      if (!gone) latestSettle.current()
    })
    return () => {
      gone = true
    }
  }, [matches, current, moved])

  const close = () => {
    paint([], null)
    focusBack()
    onClose()
  }
  return (
    <PreviewFindBar
      core={core}
      onClose={close}
      barRef={barRef}
      reading={!read.done || file !== latest || searching}
      failed={read.failed}
    />
  )
}
