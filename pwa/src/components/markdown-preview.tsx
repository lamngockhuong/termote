import { ImageIcon, ImagePlus } from 'lucide-react'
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
  type MarkdownImages,
  useMarkdownImage,
} from '../hooks/use-markdown-image'
import { useNearViewport } from '../hooks/use-near-viewport'
import {
  type Anchor,
  lineToOffset,
  offsetToLine,
  orderAnchors,
  type SyncSide,
} from '../hooks/use-scroll-sync'
import { useSettings } from '../hooks/use-settings'
import { useT } from '../i18n/i18n-context'
import { isDesktop } from '../utils/desktop'
import { filesHtmlPlugins } from '../utils/markdown-html'
import {
  findAnchor,
  type LinkPath,
  rehypeHeadingIds,
  rehypeMermaidIndex,
  rehypeSourceLines,
  resolveLink,
  splitFrontMatter,
} from '../utils/markdown-links'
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
import {
  InLinkContext,
  PreviewContext,
  type PreviewCtx,
} from './markdown-preview-context'
import { MdTable, MdTd, MdTh } from './markdown-table'

// A Markdown file of the Files (or Changes) view, rendered. The file is
// untrusted like an agent's text: its raw HTML is parsed with its markdown
// and only an allow list of tags and attributes is kept
// (utils/markdown-html.ts); React builds the elements, never innerHTML.
// An image under the pane's root is read through files/raw and shown from
// a blob: (or, for an SVG, data:) URL; one on another host stays a link.
// Only http(s) links leave the app. Relative links stay inside the pane's
// root and open in the Files view.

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
  // Where its relative images are read; none: they stay links
  images?: MarkdownImages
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
  name,
  label,
  dataLine,
  onClick,
  children,
}: {
  id?: string
  // The name of an <a name> of the file, where a link to "#name" goes
  // (findAnchor reads it as data-name)
  name?: string
  // A footnote's back link is only an arrow: its label names it
  label?: string
  dataLine?: number
  onClick: (newTab: boolean) => void
  children: ReactNode
}) {
  const press = useLongPress(() => onClick(true))
  return (
    <button
      type="button"
      id={id}
      data-name={name}
      aria-label={label}
      data-line={dataLine}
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
  name,
  title,
  'aria-label': label,
  'data-line': dataLine,
  children,
}: ComponentProps<'a'> & {
  node?: unknown
  // An <a name> of the file (not in React's types)
  name?: string
  'data-line'?: number
}) {
  const { path, go } = useContext(PreviewContext)
  const t = resolveLink(href, path)
  const inner = (
    <InLinkContext.Provider value={true}>{children}</InLinkContext.Provider>
  )
  switch (t.kind) {
    case 'external':
      return (
        <a
          id={id}
          data-name={name}
          href={t.url.href}
          // The text of a link can name another host than it goes to.
          title={t.url.host}
          target="_blank"
          rel="noopener noreferrer"
          className={LINK}
          data-line={dataLine}
        >
          {inner}
        </a>
      )
    case 'anchor':
      return (
        <LinkButton
          id={id}
          name={name}
          label={label}
          dataLine={dataLine}
          onClick={() => go({ path, anchor: t.anchor })}
        >
          {inner}
        </LinkButton>
      )
    case 'path':
      return (
        <LinkButton
          id={id}
          name={name}
          label={label}
          dataLine={dataLine}
          onClick={(n) => go(t, n)}
        >
          {inner}
        </LinkButton>
      )
    default:
      // <a name="top"> with no link: only where "#top" goes
      return (
        <span id={id} data-name={name} title={title} data-line={dataLine}>
          {children}
        </span>
      )
  }
}

// A relative image is read through files/raw once near the screen and shown
// (a click opens it as a file), or a link to it until then or when it cannot
// be read; an external one is a link and never loads, except in the desktop
// app once the user asked for this file's (remoteImages): the app reads it.
// Inside a link of the file, it is only the picture: a click follows that
// link.
function MdImage({
  id,
  src,
  alt,
  width,
  height,
  'data-line': dataLine,
}: ComponentProps<'img'> & { node?: unknown; 'data-line'?: number }) {
  const { t } = useT()
  const { path, go, images, remoteImages, scroller } =
    useContext(PreviewContext)
  const inLink = useContext(InLinkContext)
  const ref = useRef<HTMLSpanElement>(null)
  const near = useNearViewport(ref, scroller)
  // Always a string from markdown (React also types a Blob)
  const link = resolveLink(src as string | undefined, path)
  // Of another host: only an https one, which the desktop app reads
  const remote = link.kind === 'external' && link.url.protocol === 'https:'
  const url = useMarkdownImage(
    link.kind === 'path' && images
      ? { kind: 'file', images, path: link.path }
      : remote && remoteImages
        ? { kind: 'remote', url: link.url.href }
        : null,
    near,
  )
  const loaded = url && url !== 'error'
  let shown: ReactNode
  if (link.kind === 'external') {
    const label = loaded ? (
      <img
        src={url}
        alt={alt || link.url.host}
        width={width}
        height={height}
        className="inline-block max-w-full align-middle"
      />
    ) : (
      <>
        <ImageIcon size={13} aria-hidden="true" className="mr-1 inline" />
        {t('files.markdown.image', { name: link.url.host })}
      </>
    )
    shown = inLink ? (
      label
    ) : (
      <a
        href={link.url.href}
        title={link.url.host}
        target="_blank"
        rel="noopener noreferrer"
        className={`inline-flex items-center gap-1 ${LINK}`}
      >
        {label}
      </a>
    )
  } else if (link.kind === 'path') {
    const name = link.path.slice(link.path.lastIndexOf('/') + 1)
    const picture = loaded ? (
      <img
        src={url}
        alt={alt || name}
        width={width}
        height={height}
        className="inline-block max-w-full align-middle"
      />
    ) : (
      <>
        <ImageIcon size={13} aria-hidden="true" className="mr-1 inline" />
        {t('files.markdown.image', { name: alt || name })}
      </>
    )
    shown = inLink ? (
      picture
    ) : (
      <LinkButton onClick={(n) => go(link, n)}>{picture}</LinkButton>
    )
  } else {
    shown = (
      <span className="text-fg-muted">
        {t('files.markdown.imageMissing', {
          name: alt || t('files.markdown.unavailable'),
        })}
      </span>
    )
  }
  return (
    <span
      ref={ref}
      id={id}
      data-line={dataLine}
      // An image of another host: the desktop app offers to show them
      data-remote-image={remote ? '' : undefined}
    >
      {shown}
    </span>
  )
}

// A <picture>: its <img> (MdImage) shows; its sources choose nothing
function MdPicture({
  id,
  children,
  'data-line': dataLine,
}: {
  node?: unknown
  id?: string
  children?: ReactNode
  'data-line'?: number
}) {
  return (
    <span id={id} data-line={dataLine}>
      {children}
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

const REMARK = [remarkGfm]
const REMARK_REHYPE = { clobberPrefix: '' }

const COMPONENTS = {
  a: MdLink,
  img: MdImage,
  picture: MdPicture,
  source: () => null,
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
  images,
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

  // Whether the file names an image of another host, and whether the user
  // asked the desktop app to show them: for this file in this tab, kept
  // nowhere
  const desktop = useMemo(isDesktop, [])
  const [hasRemote, setHasRemote] = useState(false)
  const [remoteImages, setRemoteImages] = useState(false)
  // biome-ignore lint/correctness/useExhaustiveDependencies: read again when the text rendered changes
  useLayoutEffect(() => {
    if (desktop) setHasRemote(!!box().querySelector('[data-remote-image]'))
  }, [body, desktop])

  const closeOverlay = () => {
    setOverlayOpen(false)
    box().focus({ preventScroll: true })
  }

  // Parsed again only when the text does, not when the outline changes
  const rendered = useMemo(
    () => (
      <Markdown
        remarkPlugins={REMARK}
        // rehype-sanitize prefixes every id once (user-content-)
        remarkRehypeOptions={REMARK_REHYPE}
        rehypePlugins={
          editing
            ? [
                ...filesHtmlPlugins,
                rehypeHeadingIds,
                rehypeMermaidIndex,
                [rehypeSourceLines, lines],
              ]
            : [...filesHtmlPlugins, rehypeHeadingIds, rehypeMermaidIndex]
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
    images,
    remoteImages,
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
          // Its text is what Find in file searches (not a draft's: the
          // editor beside it has its own)
          data-preview-find-root={editing ? undefined : ''}
          // Focused when the editor hides (MarkdownEditLayout)
          tabIndex={editing ? -1 : undefined}
          // A tap on the text closes the outline over it
          onPointerDown={overlay ? () => setOverlayOpen(false) : undefined}
        >
          <div className={PROSE}>
            {hasRemote && !remoteImages && (
              <div className="mb-3 flex flex-wrap items-center gap-2 rounded-control border border-border px-3 py-2 text-[13px] text-fg-muted">
                <button
                  type="button"
                  onClick={() => setRemoteImages(true)}
                  className={`inline-flex items-center gap-1.5 font-medium ${LINK}`}
                >
                  <ImagePlus size={14} aria-hidden="true" />
                  {t('files.markdown.remoteImages')}
                </button>
                <span>{t('files.markdown.remoteImagesNote')}</span>
              </div>
            )}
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
