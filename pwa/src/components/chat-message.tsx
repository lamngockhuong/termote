import { BookOpen, ChevronRight, ImageIcon, SquareSlash } from 'lucide-react'
import {
  type ComponentProps,
  createContext,
  memo,
  type ReactNode,
  useContext,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import Markdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import type { TranscriptEntry, TranscriptPart } from '../hooks/use-mux-api'
import { formatDateTime, formatTime } from '../i18n/format'
import { useT } from '../i18n/i18n-context'
import { fileRefFromHref, parseFileRef } from '../utils/chat-file-links'
import { imageSegments, imageTokensIn } from '../utils/chat-image-tokens'
import { CORRECTED, splitReply } from '../utils/chat-sections'
import { splitTrailingPaths } from '../utils/file-drop'
import { keepLineBreaks } from '../utils/markdown-breaks'
import { type HastNode, rehypeMermaidIndex } from '../utils/markdown-links'
import { htmlAsText, safeUrl } from '../utils/markdown-safety'
import { exportName } from '../utils/mermaid-export'
import { commandDescription, type SlashCommand } from '../utils/slash-commands'
import { tableCsv, tableMarkdown } from '../utils/table-copy'
import { isSkillCall } from '../utils/tool-part'
import { userMessageTokens } from '../utils/user-message-tokens'
import { CopyButton } from './chat-copy-button'
import { SentFileChips } from './chat-file-chips'
import { FileRef } from './chat-file-link'
import { ChatImageThumb } from './chat-image-thumb'
import { ChatImageContext } from './chat-image-viewer'
import { STEP_ROW, ToolCard, ToolStep, toolDot } from './chat-tool-card'
import { CodeFence } from './fenced-code'

// One entry of an agent's transcript. Agent text is untrusted (a prompt
// injection can write anything), so markdown is rendered without raw HTML,
// links open only for http(s), and images never load: an image URL can carry
// data out without a click. A relative link, or inline code that names a
// file, opens that file in the Files view, where the server checks it like
// any other.

// Inside a link: its inline code is not a link of its own
const InLink = createContext(false)

function MdLink({ href, children }: ComponentProps<'a'>) {
  const u = safeUrl(href)
  if (!u) {
    const file = fileRefFromHref(href)
    if (!file) return <span>{children}</span>
    return (
      <FileRef
        path={file.path}
        line={file.line}
        marks={file.marks}
        className="inline"
      >
        <InLink.Provider value>{children}</InLink.Provider>
      </FileRef>
    )
  }
  return (
    <a
      href={href}
      // The text of a link can name another host than it goes to.
      title={u.host}
      target="_blank"
      rel="noopener noreferrer"
      className="text-accent underline underline-offset-2"
    >
      <InLink.Provider value>{children}</InLink.Provider>
    </a>
  )
}

function MdImage({ src, alt }: ComponentProps<'img'>) {
  const inLink = useContext(InLink)
  const { t } = useT()
  const u = safeUrl(src)
  const label = t('chat.message.image', {
    where: u ? u.host : alt || t('chat.message.imageUnavailable'),
  })
  // Inside a link, a link of its own would take the click too
  if (!u || inLink) return <span className="text-fg-muted">[{label}]</span>
  return (
    <a
      href={u.href}
      target="_blank"
      rel="noopener noreferrer"
      className="inline-flex items-center gap-1 text-accent underline underline-offset-2"
    >
      <ImageIcon size={13} aria-hidden="true" />
      {label}
    </a>
  )
}

// What a message's code blocks need from the Chat view around it: where the
// list scrolls (a diagram is drawn once near it) and its notices
export const ChatMarkdownContext = createContext<{
  scrollRoot: () => Element | null
  notify: (message: string) => void
}>({ scrollRoot: () => null, notify: () => {} })

// A code block, or a Mermaid diagram. Copy reports on the button itself.
function MdPre({ node }: { node?: unknown }) {
  const { scrollRoot, notify } = useContext(ChatMarkdownContext)
  const { t } = useT()
  return (
    <CodeFence
      node={node}
      wrap={false}
      notify={notify}
      scrollRoot={scrollRoot}
      exportName={(index) => exportName('chat', index)}
      copyButton={(text) => (
        <CopyButton text={() => text} label={t('chat.message.copyCode')} />
      )}
    />
  )
}

// Inline code; a code block is MdPre's
function MdCode({ children }: ComponentProps<'code'>) {
  const inLink = useContext(InLink)
  const file =
    !inLink && typeof children === 'string' ? parseFileRef(children) : null
  if (!file) return <code>{children}</code>
  return (
    <FileRef
      path={file.path}
      line={file.line}
      marks={file.marks}
      className="inline"
    >
      <code>{children}</code>
    </FileRef>
  )
}

// A table, with buttons under it that copy the table as a Markdown table or
// as CSV, to paste into a spreadsheet. As with a message's copy button
// (REVEAL), a mouse shows them on a hover or focus on the table, a touch
// screen always; hidden they keep their room, so the text below stays put.
function MdTable({
  node,
  children,
}: ComponentProps<'table'> & { node?: unknown }) {
  const { t } = useT()
  return (
    <div className="group/table my-3 w-fit max-w-full">
      <table>{children}</table>
      <div className="mt-1 flex justify-end gap-1 opacity-0 transition-opacity group-hover/table:opacity-100 group-focus-within/table:opacity-100 pointer-coarse:opacity-100">
        <CopyButton
          text={() => tableMarkdown(node as HastNode | undefined)}
          label={t('chat.message.copyTableMarkdown')}
          caption="MD"
        />
        <CopyButton
          text={() => tableCsv(node as HastNode | undefined)}
          label={t('chat.message.copyTableCsv')}
          caption="CSV"
        />
      </div>
    </div>
  )
}

const MD_COMPONENTS = {
  a: MdLink,
  img: MdImage,
  pre: MdPre,
  code: MdCode,
  table: MdTable,
}

// How a message's Markdown reads: headings a step above the text, each with
// room around it; tables with a header row and space for their cells;
// inline code on a plain background (no frame: an answer often holds many);
// a quote set off by a bar at its left, as the terminal draws it
const MARKDOWN_CLASSES = [
  'md-styled min-w-0 break-words leading-relaxed [&>:first-child]:mt-0',
  '[&_:not(pre)>code]:rounded [&_:not(pre)>code]:box-decoration-clone [&_:not(pre)>code]:bg-fg/[0.07] [&_:not(pre)>code]:px-1 [&_:not(pre)>code]:font-mono [&_:not(pre)>code]:text-[0.88em]',
  '[&_h1]:mt-5 [&_h1]:mb-2 [&_h1]:text-[1.3em] [&_h1]:leading-snug [&_h1]:font-semibold',
  '[&_h2]:mt-5 [&_h2]:mb-2 [&_h2]:text-[1.18em] [&_h2]:leading-snug [&_h2]:font-semibold',
  '[&_h3]:mt-4 [&_h3]:mb-1.5 [&_h3]:text-[1.06em] [&_h3]:leading-snug [&_h3]:font-semibold',
  '[&_h4]:mt-3 [&_h4]:mb-1 [&_h4]:font-semibold',
  '[&_li]:ml-5 [&_li+li]:mt-1 [&_ol]:my-2 [&_ol]:list-decimal [&_p+p]:mt-2 [&_ul]:my-2 [&_ul]:list-disc',
  '[&_table]:block [&_table]:max-w-full [&_table]:w-fit [&_table]:overflow-x-auto [&_table]:border-collapse',
  '[&_th]:border [&_th]:border-border [&_th]:bg-fg/[0.05] [&_th]:px-2.5 [&_th]:py-1.5 [&_th]:text-left [&_th]:align-bottom [&_th]:font-semibold',
  '[&_td]:border [&_td]:border-border [&_td]:px-2.5 [&_td]:py-1.5 [&_td]:align-top',
  '[&_blockquote]:my-2 [&_blockquote]:border-l-4 [&_blockquote]:border-border [&_blockquote]:pl-3 [&_blockquote]:text-fg-muted',
].join(' ')

export function MarkdownText({ text }: { text: string }) {
  return (
    <div data-chat-text="" className={MARKDOWN_CLASSES}>
      <Markdown
        remarkPlugins={[remarkGfm, htmlAsText, keepLineBreaks]}
        rehypePlugins={[rehypeMermaidIndex]}
        components={MD_COMPONENTS}
      >
        {text}
      </Markdown>
    </div>
  )
}

function Clipped({ show }: { show?: boolean }) {
  const { t } = useT()
  if (!show) return null
  return (
    <p className="mt-1 text-[12px] text-fg-subtle">
      {t('chat.message.shortened')}
    </p>
  )
}

function Disclosure({
  summary,
  children,
}: {
  summary: ReactNode
  children?: ReactNode
}) {
  return (
    <details className="group rounded-control border border-border bg-surface text-[13px]">
      <summary className="flex min-h-touch cursor-pointer list-none items-center gap-1.5 px-2 text-fg-muted [&::-webkit-details-marker]:hidden">
        <ChevronRight
          size={14}
          aria-hidden="true"
          className="shrink-0 transition-transform group-open:rotate-90"
        />
        {summary}
      </summary>
      <div className="border-t border-border px-2 py-1.5">{children}</div>
    </details>
  )
}

// The number each image part of an entry shows, so a reader can tell which
// image the text's "[Image #N]" means. The agent's own numbers when the text
// names one per image (Claude Code keeps counting across a session), else
// the order in the entry when there is more than one image.
export function imageNumbers(parts: TranscriptPart[]): (number | undefined)[] {
  const tokens = parts.flatMap((p) =>
    p.kind === 'text' && p.text
      ? [...p.text.matchAll(/\[Image #(\d+)\]/g)].map((m) => Number(m[1]))
      : [],
  )
  const count = parts.filter((p) => p.kind === 'image').length
  let i = 0
  return parts.map((p) => {
    if (p.kind !== 'image') return undefined
    const n = i++
    if (tokens.length === count) return tokens[n]
    return count > 1 ? n + 1 : undefined
  })
}

// The signed references of an entry's images, in order: the ones its
// viewer goes through
function imageSrcs(parts: TranscriptPart[]): string[] {
  return parts.flatMap((p) => (p.kind === 'image' && p.image ? [p.image] : []))
}

type UserRun =
  | { kind: 'text'; text: string }
  | { kind: 'tool'; part: number }
  | { kind: 'images'; parts: number[] }

// A user message's parts in the order shown: each image where its
// "[Image #N]" token is in the text, the token not shown (Claude Code writes
// the images after the text, the tokens marking their places), and the images
// next to each other in one run. Images numbered by order keep their place.
export function userRuns(
  parts: TranscriptPart[],
  numbers: (number | undefined)[],
): UserRun[] {
  // Only when the text names each image by its own token (imageNumbers took
  // them): a number by order may not be the one a token means
  const tokens = parts.flatMap((p) =>
    p.kind === 'text' && p.text ? [...imageTokensIn(p.text)] : [],
  )
  const images = parts.filter((p) => p.kind === 'image').length
  const byN = new Map<number, number>()
  if (tokens.length === images) {
    parts.forEach((p, i) => {
      const n = numbers[i]
      if (p.kind === 'image' && n !== undefined && !byN.has(n)) byN.set(n, i)
    })
  }
  const runs: UserRun[] = []
  const addImage = (i: number) => {
    const last = runs[runs.length - 1]
    if (last?.kind === 'images') last.parts.push(i)
    else runs.push({ kind: 'images', parts: [i] })
  }
  const placed = new Set<number>()
  const texts = parts.map((p) =>
    p.kind === 'text'
      ? imageSegments(p.text ?? '', (n) => byN.has(n) && !placed.has(n)).map(
          (seg) => {
            if (seg.kind === 'image') placed.add(seg.n)
            return seg
          },
        )
      : [],
  )
  parts.forEach((p, i) => {
    if (p.kind === 'image') {
      const n = numbers[i]
      if (n === undefined || !placed.has(n) || byN.get(n) !== i) addImage(i)
    } else if (p.kind === 'tool') {
      runs.push({ kind: 'tool', part: i })
    } else {
      for (const seg of texts[i]) {
        if (seg.kind === 'text') runs.push(seg)
        else addImage(byN.get(seg.n) as number)
      }
    }
  })
  return runs
}

// An image of the entry: shown small, its chip (a click opens it full screen)
// when it could not be read; a plain chip without a reference or a pane
export function ImageChip({
  src,
  n,
  srcs,
}: {
  src?: string
  n?: number
  srcs: string[]
}) {
  const { t } = useT()
  const images = useContext(ChatImageContext)
  const label =
    n === undefined
      ? t('chat.message.imageChip')
      : t('chat.message.imageChipNumbered', { n: String(n) })
  if (!src || !images) {
    return (
      <span className="inline-flex items-center gap-1 text-fg-muted">
        <ImageIcon size={13} aria-hidden="true" />
        {label}
      </span>
    )
  }
  const open = () => images.open(srcs, Math.max(0, srcs.indexOf(src)))
  return (
    <ChatImageThumb
      url={images.url(src)}
      alt={
        n === undefined
          ? t('chat.image.title')
          : t('chat.image.numbered', { n: String(n) })
      }
      badge={n}
      title={t('chat.message.imageOpen')}
      onOpen={open}
      fallback={
        <button
          type="button"
          title={t('chat.message.imageOpen')}
          onClick={open}
          className="inline-flex cursor-pointer items-center gap-1 text-accent underline decoration-dotted underline-offset-2 hover:decoration-solid"
        >
          <ImageIcon size={13} aria-hidden="true" />
          {label}
        </button>
      }
    />
  )
}

// The commands and skills the pane's agent knows, each after its trigger:
// a user message names one as a chip. None outside the Chat view.
export const ChatCommandsContext = createContext<SlashCommand[]>([])

// What the user typed, as typed (never markdown), its links opening in a new
// tab and the commands and skills it names shown as chips; the files it ends
// with (dropped on the composer) as file chips under it
export function UserText({ text: message }: { text: string }) {
  const { text, paths } = splitTrailingPaths(message)
  return (
    <>
      {text && <UserWords text={text} />}
      <SentFileChips paths={paths} />
    </>
  )
}

function UserWords({ text }: { text: string }) {
  const commands = useContext(ChatCommandsContext)
  const { t } = useT()
  return (
    <p data-chat-text="" className="whitespace-pre-wrap break-words">
      {userMessageTokens(text, commands).map((tok, i) => {
        if (tok.kind === 'link') {
          return (
            <a
              // biome-ignore lint/suspicious/noArrayIndexKey: tokens of one text
              key={i}
              href={tok.href}
              // The text of a link can name another host than it goes to.
              title={new URL(tok.href).host}
              target="_blank"
              rel="noopener noreferrer"
              className="text-accent underline underline-offset-2 [overflow-wrap:anywhere]"
            >
              {tok.text}
            </a>
          )
        }
        if (tok.kind === 'command') {
          const Icon = tok.command.kind === 'skill' ? BookOpen : SquareSlash
          return (
            <span
              // biome-ignore lint/suspicious/noArrayIndexKey: tokens of one text
              key={i}
              data-command={tok.text}
              title={commandDescription(tok.command, t)}
              className="inline-flex items-center gap-1 rounded border border-border bg-surface-raised px-1.5 align-baseline font-mono text-[0.9em]"
            >
              <Icon size={12} aria-hidden="true" className="shrink-0" />
              {tok.text}
            </span>
          )
        }
        return tok.text
      })}
    </p>
  )
}

// The message find went to, if any (use-chat-find.ts)
export const ChatFoundContext = createContext<string | null>(null)

// A long message of the reader's own, cut to USER_LINES lines until opened:
// when its text holds more lines, or overflows the cut (a long line wraps
// over several). The cut is on while closed, so the overflow can be measured
// against it; the last line shown fades out over the button that opens it.
const USER_LINES = 12

function UserFold({
  id,
  lines,
  children,
}: {
  // The message's entry: opened when find goes to it
  id: string
  lines: number
  children: ReactNode
}) {
  const { t } = useT()
  const found = useContext(ChatFoundContext) === id
  const [wasFound, setWasFound] = useState(false)
  const [open, setOpen] = useState(false)
  if (found !== wasFound) {
    setWasFound(found)
    if (found) setOpen(true)
  }
  const [tall, setTall] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  // biome-ignore lint/correctness/useExhaustiveDependencies: measured again when the content changes
  useLayoutEffect(() => {
    const el = ref.current
    if (!el || open) return
    const measure = () => setTall(el.scrollHeight > el.clientHeight + 1)
    measure()
    // A narrower list (a phone turned, a panel opened) wraps a line more
    // often: measured again, or what the cut hides would have no way out.
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [children, open])
  const capped = lines > USER_LINES || tall
  const folded = capped && !open
  return (
    <>
      <div
        ref={ref}
        data-user-fold={folded ? '' : undefined}
        className={`space-y-1.5 ${open ? '' : 'max-h-[18em] overflow-hidden'} ${folded ? '[mask-image:linear-gradient(to_bottom,black_calc(100%-3em),transparent)]' : ''}`}
        // Folded, a quote takes only the lines shown (chat-quote.ts)
        data-quote-clip={folded ? USER_LINES : undefined}
      >
        {children}
      </div>
      {capped && (
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="flex items-center gap-1 text-[12px] text-fg-muted hover:text-fg pointer-coarse:min-h-touch"
        >
          <ChevronRight
            size={13}
            aria-hidden="true"
            className={`shrink-0 transition-transform ${open ? '-rotate-90' : 'rotate-90'}`}
          />
          {open ? t('chat.showLess') : t('chat.message.showMore')}
        </button>
      )}
    </>
  )
}

function Part({
  part,
  n,
  srcs,
  steps,
}: {
  part: TranscriptPart
  n?: number
  srcs: string[]
  steps?: boolean
}) {
  const { t } = useT()
  switch (part.kind) {
    case 'tool':
      return <ToolStep part={part} steps={steps} />
    case 'image':
      return <ImageChip src={part.image} n={n} srcs={srcs} />
    case 'thinking':
      if (steps) return <StepThinking part={part} />
      return (
        <Disclosure summary={t('chat.message.thinking')}>
          <p className="whitespace-pre-wrap text-fg-muted">{part.text}</p>
          <Clipped show={part.clipped} />
        </Disclosure>
      )
    default:
      return (
        <>
          <ReplyText text={part.text ?? ''} />
          <Clipped show={part.clipped} />
        </>
      )
  }
}

// Whether the messages are drawn in the bubbles layout: set once by the list
// that draws them (chat-transcript-list.tsx), so a text part does not read
// the settings itself and draw again on any other setting's change
export const ChatBubbles = createContext(false)

// A reply's text: in the bubbles layout cut where its subject changes, each
// part a box of its own (chat-sections.ts, chat-cards.css)
function ReplyText({ text }: { text: string }) {
  const bubbles = useContext(ChatBubbles)
  const parts = useMemo(
    () => (bubbles ? splitReply(text) : [text]),
    [bubbles, text],
  )
  if (parts.length < 2) return <MarkdownText text={text} />
  return (
    <div data-chat-parts="" className="flex flex-col items-start gap-2">
      {parts.map((p, i) => (
        <div
          // biome-ignore lint/suspicious/noArrayIndexKey: the parts of one text, in order
          key={i}
          data-chat-part={
            i === 0 && CORRECTED.test(p.trim()) ? 'corrected' : ''
          }
        >
          <MarkdownText text={p} />
        </div>
      ))}
    </div>
  )
}

// Thinking among the lines of a run: a line of its own, its text under it
function StepThinking({ part }: { part: TranscriptPart }) {
  const { t } = useT()
  const [open, setOpen] = useState(false)
  return (
    <div className="min-w-0">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
        className={STEP_ROW}
      >
        <ChevronRight
          size={14}
          aria-hidden="true"
          className={`shrink-0 transition-transform ${open ? 'rotate-90' : ''}`}
        />
        <span className="min-w-0 truncate">{t('chat.message.thinking')}</span>
      </button>
      {open && (
        <div className="pb-2 pl-5 text-[12px]">
          <p className="whitespace-pre-wrap text-fg-muted">{part.text}</p>
          <Clipped show={part.clipped} />
        </div>
      )}
    </div>
  )
}

// One step of the agent's side, on a line down the left: a dot coloured by
// what the step is (a tool by how it ended), and the line on to the next
// step when there is one. A line of an open run has no dot of its own (the
// run's header has it), its line drawn from its top. row: the dot centred
// on a 28px line (a run's header).
export function Step({
  dot,
  line,
  row,
  children,
}: {
  dot?: string
  line: boolean
  row?: boolean
  children: ReactNode
}) {
  return (
    <div data-chat-step="" className="relative min-w-0 pl-5">
      {dot && (
        <span
          aria-hidden="true"
          data-chat-dot=""
          className={`absolute ${row ? 'top-[10.5px]' : 'top-[7px]'} left-0 size-[7px] rounded-full ${dot}`}
        />
      )}
      {line && (
        <span
          aria-hidden="true"
          data-chat-line=""
          className={`absolute ${!dot ? 'top-0' : row ? 'top-[21.5px]' : 'top-[18px]'} -bottom-3 left-[3px] w-px bg-border`}
        />
      )}
      {children}
    </div>
  )
}

// With a mouse a message's time and copy button wait for a hover or focus
// on it; a touch screen has no hover, so there they always show
export const REVEAL =
  'opacity-0 transition-opacity group-hover/msg:opacity-100 group-focus-within/msg:opacity-100 pointer-coarse:opacity-100'

export function Time({
  ts,
  className = '',
}: {
  ts?: string
  className?: string
}) {
  const { locale } = useT()
  if (!ts) return null
  const d = new Date(ts)
  if (Number.isNaN(d.getTime())) return null
  return (
    <time
      dateTime={ts}
      title={formatDateTime(d, locale)}
      className={`text-[11px] text-fg-subtle ${className}`}
    >
      {formatTime(d, locale)}
    </time>
  )
}

// Whose side an entry is on. A user row holding only tool results (whose
// calls are not in this read) is the agent's.
export function chatSide(entry: TranscriptEntry): 'user' | 'agent' | 'other' {
  if (entry.role === 'user') {
    return entry.parts.some((p) => p.kind !== 'tool') ? 'user' : 'agent'
  }
  return entry.role === 'assistant' ? 'agent' : 'other'
}

// Memoised: a poll that brings new entries leaves the others (and their
// parsed markdown) alone. showTime: the entry starts a run of its own;
// joinsNext: the agent's next entry follows, so the line goes on. A
// message with text has its time and a copy button under it (beside it, the
// reader's own; at the right, taking no room, when the agent goes on), shown
// on hover with a mouse; a touch screen shows them at the end of a turn, the
// time only where showTime asks for it. className: motion
// on its root (a message that just came in). steps: the entry is in an open
// run, each tool call a line. data-run-entry, on an entry of steps only: the
// list keeps a run open once the reader pressed or focused inside one of
// its entries, before the run formed too.
export const ChatMessage = memo(function ChatMessage({
  entry,
  showTime,
  joinsNext,
  steps,
  step,
  className = '',
}: {
  entry: TranscriptEntry
  showTime?: boolean
  joinsNext?: boolean
  steps?: boolean
  // The reply's title in the bubbles layout: its step in the turn and what
  // the run before it did (chat-transcript-list.tsx, chat-cards.css)
  step?: string
  className?: string
}) {
  const { t } = useT()
  if (entry.role === 'summary') {
    return (
      <div
        data-role="summary"
        className={`my-2 flex items-center gap-2 ${className}`}
      >
        <span className="h-px flex-1 bg-border" />
        <Disclosure summary={t('chat.message.compacted')}>
          <p className="whitespace-pre-wrap text-fg-muted">
            {entry.parts.map((p) => p.text).join('\n')}
          </p>
        </Disclosure>
        <span className="h-px flex-1 bg-border" />
      </div>
    )
  }
  if (entry.role === 'note') {
    return (
      <div className={`pl-5 text-[12px] text-fg-subtle italic ${className}`}>
        {entry.parts.map((p, i) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: parts never reorder
          <p key={i} className="whitespace-pre-wrap">
            {p.clipped && !p.text ? t('chat.message.lineTooLarge') : p.text}
          </p>
        ))}
      </div>
    )
  }
  const user = chatSide(entry) === 'user'
  const numbers = imageNumbers(entry.parts)
  const srcs = imageSrcs(entry.parts)
  // A touch screen shows the time only where a run starts
  const timeTouch = showTime ? '' : 'pointer-coarse:hidden'
  if (user) {
    const said = entry.parts
      .filter((p) => p.kind === 'text' && p.text)
      .map((p) => p.text)
      .join('\n\n')
    return (
      // The reader's own messages sit on the right, as wide as their text up
      // to 85% of the column, the time and copy button on their left
      <div
        data-role="user"
        data-chat-own=""
        data-entry-id={entry.id}
        data-message-id={entry.id}
        className={`group/msg flex items-end justify-end gap-2 ${className}`}
      >
        <div className={`flex shrink-0 items-center gap-1 ${REVEAL}`}>
          <Time ts={entry.ts} className={timeTouch} />
          {said && (
            // Not on a touch screen: always shown there, beside every
            // message of the reader's own
            <CopyButton
              text={() => said}
              label={t('chat.message.copyMessage')}
              className="pointer-coarse:hidden"
            />
          )}
        </div>
        <div
          data-chat-bubble=""
          className="w-fit min-w-0 max-w-[85%] space-y-1.5 rounded-control border border-border bg-surface px-3 py-2"
        >
          <UserFold id={entry.id} lines={said.split('\n').length}>
            {userRuns(entry.parts, numbers).map((run, k) => {
              if (run.kind === 'images') {
                // Images side by side, wrapping
                return (
                  // biome-ignore lint/suspicious/noArrayIndexKey: runs of one entry
                  <div key={k} className="flex flex-wrap items-end gap-1.5">
                    {run.parts.map((j) => (
                      <ImageChip
                        key={j}
                        src={entry.parts[j].image}
                        n={numbers[j]}
                        srcs={srcs}
                      />
                    ))}
                  </div>
                )
              }
              return run.kind === 'tool' ? (
                // biome-ignore lint/suspicious/noArrayIndexKey: runs of one entry
                <ToolCard key={k} part={entry.parts[run.part]} />
              ) : (
                // biome-ignore lint/suspicious/noArrayIndexKey: runs of one entry
                <UserText key={k} text={run.text} />
              )
            })}
          </UserFold>
        </div>
      </div>
    )
  }
  const last = entry.parts.length - 1
  const onlySteps =
    entry.parts.every((p) => p.kind === 'tool' || p.kind === 'thinking') &&
    !entry.parts.some(isSkillCall)
  const answer = entry.parts
    .filter((p) => p.kind === 'text' && p.text)
    .map((p) => p.text)
    .join('\n\n')
  return (
    // In an open run its lines sit flush, with no dot of their own
    <div
      data-role={entry.role}
      data-run-entry={onlySteps ? entry.id : undefined}
      data-step={step}
      data-message-id={entry.id}
      className={`group/msg relative flex flex-col ${steps ? '' : 'gap-3'} ${className}`}
    >
      {!answer && showTime && (
        <Time ts={entry.ts} className={`self-end ${REVEAL}`} />
      )}
      {answer && joinsNext && showTime && (
        // Where a touch screen shows the time of a message the agent goes
        // on from: it has no row of its own there
        <Time ts={entry.ts} className="hidden self-end pointer-coarse:inline" />
      )}
      {entry.parts.map((part, i) => (
        <Step
          // biome-ignore lint/suspicious/noArrayIndexKey: parts never reorder
          key={i}
          dot={
            steps
              ? undefined
              : part.kind === 'tool'
                ? toolDot(part)
                : 'bg-fg-subtle'
          }
          line={i < last || !!joinsNext}
        >
          <Part part={part} n={numbers[i]} srcs={srcs} steps={steps} />
        </Step>
      ))}
      {answer && !joinsNext && (
        <div
          data-chat-actions="under"
          className={`-mt-2 flex items-center gap-1 pl-4 ${REVEAL}`}
        >
          <CopyButton
            text={() => answer}
            label={t('chat.message.copyAnswer')}
          />
          <Time ts={entry.ts} className={timeTouch} />
        </div>
      )}
      {answer && joinsNext && (
        // The agent goes on: the row takes no room, at the top right of the
        // message it belongs to, over the end of its first line on the
        // page's background (under it, it sat beside the next entry and
        // read as that one's). Unseen it lets clicks through to the text; a
        // touch screen does not have it, as the row would always show there
        <div
          data-chat-actions="over"
          className={`pointer-events-none absolute top-0 right-0 z-10 flex items-center gap-1 rounded-control bg-bg/90 pl-2 group-focus-within/msg:pointer-events-auto group-hover/msg:pointer-events-auto pointer-coarse:hidden ${REVEAL}`}
        >
          <Time ts={entry.ts} />
          <CopyButton
            text={() => answer}
            label={t('chat.message.copyAnswer')}
          />
        </div>
      )}
    </div>
  )
})
