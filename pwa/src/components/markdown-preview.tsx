import { ImageIcon } from 'lucide-react'
import {
  type ComponentProps,
  type ReactNode,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import Markdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { useElementWidth } from '../hooks/use-element-width'
import { useLongPress } from '../hooks/use-long-press'
import {
  type Anchor,
  lineToOffset,
  offsetToLine,
  orderAnchors,
  type SyncSide,
} from '../hooks/use-scroll-sync'
import { useSettings } from '../hooks/use-settings'
import { useT } from '../i18n/i18n-context'
import {
  findAnchor,
  type LinkPath,
  rehypeHeadingIds,
  rehypeMermaidIndex,
  rehypeSourceLines,
  resolveLink,
  splitFrontMatter,
} from '../utils/markdown-links'
import {
  detailsBlocks,
  htmlAsText,
  tableCellTags,
} from '../utils/markdown-safety'
import { exportName } from '../utils/mermaid-export'
import { LINK, PROSE } from '../utils/prose'
import { CodeFence, FencedCode } from './fenced-code'
import {
  activeHeading,
  MarkdownOutline,
  type OutlineControl,
  type OutlineHeading,
  readHeadings,
} from './markdown-outline'
import { PreviewContext, type PreviewCtx } from './markdown-preview-context'
import { MdTable, MdTd, MdTh } from './markdown-table'

// A Markdown file of the Files (or Changes) view, rendered. The file is
// untrusted like an agent's text: raw HTML and MDX JSX show as text (only a
// <details> block folds, and a table cell's <br>, lists and disclosures
// show, rebuilt from markdown nodes), no image
// ever loads, only http(s) links leave the app. Relative links stay inside
// the pane's root and open in the Files view.

interface Props {
  text: string
  // The file's path under the root: links resolve from its directory
  path: string
  wrap: boolean
  // Where to start: a heading, else an offset to restore
  anchor?: string
  scrollTop?: number
  // A link to another file or a directory, followed from scrollTop; newTab
  // for Ctrl/Cmd+click, a middle click or a long press
  onFollow: (
    target: LinkPath,
    scrollTop: number,
    opts: { newTab: boolean },
  ) => void
  notify: (message: string) => void
  // The text is a draft being edited beside (or behind) it: it starts at
  // the top, is not where the viewer keeps the file's scroll, and a diagram
  // keeps its last image while its source changes
  editing?: boolean
  // Where a link followed from the draft is left at (the editor's offset,
  // which Back restores), in place of the preview's own
  followScrollTop?: () => number
  // Given how to read and set the line at its top, by the lines its blocks
  // start on (a draft being edited); null once it is gone
  onSyncSide?: (side: SyncSide | null) => void
  // Told how to show or hide the outline of its headings (the viewer's
  // header button), null while it lists fewer than two
  onOutline?: (control: OutlineControl | null) => void
}

// Narrower than this, the outline shows over the preview, opened by hand,
// instead of beside it
const OUTLINE_MIN_WIDTH = 768

// Both lists of headings the same (a draft retyped without changing one)
const sameHeadings = (a: OutlineHeading[], b: OutlineHeading[]) =>
  a.length === b.length &&
  a.every(
    (h, i) =>
      h.id === b[i].id && h.level === b[i].level && h.text === b[i].text,
  )

// How long a diagram drawn late may still move the start back into place
const RESTORE_FOR = 10_000

// A link inside the app: a button, so it never navigates the page.
// Ctrl/Cmd+click, a middle click or a long press ask for a new tab.
function LinkButton({
  id,
  label,
  onClick,
  children,
}: {
  id?: string
  // A footnote's back link is only an arrow: its label names it
  label?: string
  onClick: (newTab: boolean) => void
  children: ReactNode
}) {
  const press = useLongPress(() => onClick(true))
  return (
    <button
      type="button"
      id={id}
      aria-label={label}
      {...press}
      onClick={(e) => onClick(e.ctrlKey || e.metaKey)}
      onMouseDown={(e) => {
        // No autoscroll: a middle click opens the link
        if (e.button === 1) e.preventDefault()
      }}
      onAuxClick={(e) => {
        if (e.button !== 1) return
        e.preventDefault()
        onClick(true)
      }}
      className={`${LINK} inline cursor-pointer text-left [-webkit-touch-callout:none]`}
    >
      {children}
    </button>
  )
}

function MdLink({
  href,
  id,
  'aria-label': label,
  children,
}: ComponentProps<'a'>) {
  const { path, go } = useContext(PreviewContext)
  const t = resolveLink(href, path)
  switch (t.kind) {
    case 'external':
      return (
        <a
          id={id}
          href={t.url.href}
          // The text of a link can name another host than it goes to.
          title={t.url.host}
          target="_blank"
          rel="noopener noreferrer"
          className={LINK}
        >
          {children}
        </a>
      )
    case 'anchor':
      return (
        <LinkButton
          id={id}
          label={label}
          onClick={() => go({ path, anchor: t.anchor })}
        >
          {children}
        </LinkButton>
      )
    case 'path':
      return (
        <LinkButton id={id} label={label} onClick={(n) => go(t, n)}>
          {children}
        </LinkButton>
      )
    default:
      return <span id={id}>{children}</span>
  }
}

// Never loaded: a relative image opens as a file, an external one is a link
function MdImage({ src, alt }: ComponentProps<'img'>) {
  const { t } = useT()
  const { path, go } = useContext(PreviewContext)
  // Always a string from markdown (React also types a Blob)
  const link = resolveLink(src as string | undefined, path)
  if (link.kind === 'external') {
    return (
      <a
        href={link.url.href}
        title={link.url.host}
        target="_blank"
        rel="noopener noreferrer"
        className={`inline-flex items-center gap-1 ${LINK}`}
      >
        <ImageIcon size={13} aria-hidden="true" />
        {t('files.markdown.image', { name: link.url.host })}
      </a>
    )
  }
  if (link.kind === 'path') {
    const name = link.path.slice(link.path.lastIndexOf('/') + 1)
    return (
      <LinkButton onClick={(n) => go(link, n)}>
        <ImageIcon size={13} aria-hidden="true" className="mr-1 inline" />
        {t('files.markdown.image', { name: alt || name })}
      </LinkButton>
    )
  }
  return (
    <span className="text-fg-muted">
      {t('files.markdown.imageMissing', {
        name: alt || t('files.markdown.unavailable'),
      })}
    </span>
  )
}

// A code block, or a Mermaid diagram, of the file
function MdPre({
  node,
  'data-line': dataLine,
}: {
  node?: unknown
  'data-line'?: number
}) {
  const { scroller, path, wrap, editing, notify } = useContext(PreviewContext)
  return (
    <CodeFence
      node={node}
      dataLine={dataLine}
      wrap={wrap}
      live={editing}
      notify={notify}
      scrollRoot={scroller}
      exportName={(index) => exportName(path, index)}
    />
  )
}

const COMPONENTS = {
  a: MdLink,
  img: MdImage,
  pre: MdPre,
  table: MdTable,
  th: MdTh,
  td: MdTd,
}

export default function MarkdownPreview({
  text,
  path,
  wrap,
  anchor,
  scrollTop,
  onFollow,
  notify,
  editing = false,
  followScrollTop,
  onSyncSide,
  onOutline,
}: Props) {
  const { t } = useT()
  const ref = useRef<HTMLDivElement>(null)
  const outer = useRef<HTMLDivElement>(null)
  const { frontMatter, body, lines } = useMemo(
    () => splitFrontMatter(text),
    [text],
  )

  // Only called once the preview is on screen
  const box = () => ref.current as HTMLDivElement
  const scrollTo = (a: string) => {
    const el = findAnchor(box(), a)
    // A heading inside closed disclosures: open them first
    for (
      let d = el?.closest('details');
      d;
      d = d.parentElement?.closest('details')
    ) {
      d.open = true
    }
    if (el) el.scrollIntoView({ block: 'start' })
    else notify(t('files.markdown.headingMissing'))
  }

  // Where the file starts, once its content is on screen
  // biome-ignore lint/correctness/useExhaustiveDependencies: only where it opens
  useLayoutEffect(() => {
    if (anchor) scrollTo(anchor)
    else if (scrollTop) box().scrollTop = scrollTop
  }, [])

  // A diagram drawn after that changes the height above where the file
  // starts: put it back there, until the user scrolls or for 10 s.
  // biome-ignore lint/correctness/useExhaustiveDependencies: only where it opens
  useEffect(() => {
    if ((!anchor && !scrollTop) || typeof ResizeObserver === 'undefined') {
      return
    }
    const el = box()
    const restore = () => {
      if (!anchor) el.scrollTop = scrollTop as number
      else findAnchor(el, anchor)?.scrollIntoView({ block: 'start' })
    }
    const ro = new ResizeObserver(restore)
    ro.observe(el.firstElementChild as Element)
    const events = ['wheel', 'touchstart', 'keydown', 'pointerdown']
    const stop = () => {
      ro.disconnect()
      clearTimeout(timer)
      for (const e of events) el.removeEventListener(e, stop)
    }
    const timer = setTimeout(stop, RESTORE_FOR)
    for (const e of events) el.addEventListener(e, stop, { passive: true })
    return stop
  }, [])

  // The blocks that show, measured in one pass, with the top of the content
  // as line 1 and its end as the line after the last
  const lineCount = useRef(0)
  lineCount.current = text.split('\n').length
  const anchors = (): Anchor[] => {
    const el = box()
    const origin = el.getBoundingClientRect().top - el.scrollTop
    const list: Anchor[] = [{ line: 1, top: 0 }]
    for (const n of el.querySelectorAll<HTMLElement>('[data-line]')) {
      // Inside a closed disclosure: not laid out
      if (n.parentElement?.closest('details:not([open])')) continue
      list.push({
        line: Number(n.dataset.line),
        top: n.getBoundingClientRect().top - origin,
      })
    }
    list.push({ line: lineCount.current + 1, top: el.scrollHeight })
    return orderAnchors(list)
  }
  // biome-ignore lint/correctness/useExhaustiveDependencies: given once, for the preview's life
  useEffect(() => {
    if (!onSyncSide) return
    onSyncSide({
      el: box(),
      topLine: () => offsetToLine(anchors(), box().scrollTop),
      scrollToLine: (line) => {
        box().scrollTop = lineToOffset(anchors(), line)
      },
    })
    return () => onSyncSide(null)
  }, [])

  // The outline of the headings: beside the preview where there is room
  // (shown as the setting says), else over it while opened
  const { settings, updateSetting } = useSettings()
  const roomy = useElementWidth(outer) >= OUTLINE_MIN_WIDTH
  const [overlayOpen, setOverlayOpen] = useState(false)
  const [headings, setHeadings] = useState<OutlineHeading[]>([])
  const [active, setActive] = useState<string>()
  const listed = headings.length >= 2
  const column = listed && roomy && settings.markdownOutline
  const overlay = listed && !roomy && overlayOpen
  const outlineShown = column || overlay

  // biome-ignore lint/correctness/useExhaustiveDependencies: read again when the text rendered changes
  useLayoutEffect(() => {
    const next = readHeadings(box())
    setHeadings((prev) => (sameHeadings(prev, next) ? prev : next))
  }, [body])

  // The heading being read, followed while the outline shows
  // biome-ignore lint/correctness/useExhaustiveDependencies: box is the scroller, the same for the preview's life
  useEffect(() => {
    if (!outlineShown) return
    const el = box()
    let frame = 0
    const update = () => {
      frame = 0
      setActive(activeHeading(el, headings))
    }
    const onScroll = () => {
      if (!frame) frame = requestAnimationFrame(update)
    }
    update()
    el.addEventListener('scroll', onScroll, { passive: true })
    return () => {
      el.removeEventListener('scroll', onScroll)
      cancelAnimationFrame(frame)
    }
  }, [outlineShown, headings])

  const toggle = () => {
    if (roomy) updateSetting('markdownOutline', !settings.markdownOutline)
    else setOverlayOpen((o) => !o)
  }
  const toggleOutline = useRef(toggle)
  toggleOutline.current = toggle
  // biome-ignore lint/correctness/useExhaustiveDependencies: onOutline is the viewer's state setter
  useEffect(() => {
    onOutline?.(
      listed
        ? {
            count: headings.length,
            shown: outlineShown,
            toggle: () => toggleOutline.current(),
          }
        : null,
    )
  }, [listed, headings.length, outlineShown])
  // biome-ignore lint/correctness/useExhaustiveDependencies: only when it goes
  useEffect(() => () => onOutline?.(null), [])

  const closeOverlay = () => {
    setOverlayOpen(false)
    box().focus({ preventScroll: true })
  }

  // Parsed again only when the text does, not when the outline changes
  const rendered = useMemo(
    () => (
      <Markdown
        remarkPlugins={[remarkGfm, detailsBlocks, tableCellTags, htmlAsText]}
        rehypePlugins={
          editing
            ? [rehypeHeadingIds, rehypeMermaidIndex, [rehypeSourceLines, lines]]
            : [rehypeHeadingIds, rehypeMermaidIndex]
        }
        components={COMPONENTS}
      >
        {body}
      </Markdown>
    ),
    [body, editing, lines],
  )

  const ctx: PreviewCtx = {
    path,
    wrap,
    editing,
    notify,
    scroller: () => ref.current,
    go: (target, newTab = false) => {
      if (target.path === path) {
        if (target.anchor) scrollTo(target.anchor)
        else box().scrollTop = 0
        return
      }
      onFollow(target, followScrollTop?.() ?? box().scrollTop, { newTab })
    },
  }

  return (
    <PreviewContext.Provider value={ctx}>
      <div ref={outer} className="relative flex min-h-0 min-w-0 flex-1">
        <div
          ref={ref}
          className="min-h-0 min-w-0 flex-1 overflow-auto bg-bg"
          data-testid="markdown-preview"
          data-native-menu
          data-scroll-restore={editing ? undefined : ''}
          // Focused when the editor hides (MarkdownEditLayout)
          tabIndex={editing ? -1 : undefined}
          // A tap on the text closes the outline over it
          onPointerDown={overlay ? () => setOverlayOpen(false) : undefined}
        >
          <div className={PROSE}>
            {frontMatter !== undefined && (
              <FencedCode
                text={frontMatter}
                lang="yaml"
                label={t('files.markdown.frontMatter')}
                wrap={wrap}
                notify={notify}
                dataLine={editing ? 1 : undefined}
              />
            )}
            {rendered}
          </div>
        </div>
        {outlineShown && (
          <MarkdownOutline
            headings={headings}
            active={active}
            overlay={overlay}
            onClose={closeOverlay}
            onPick={(id) => {
              scrollTo(id)
              setActive(id)
              if (overlay) closeOverlay()
            }}
          />
        )}
      </div>
    </PreviewContext.Provider>
  )
}
