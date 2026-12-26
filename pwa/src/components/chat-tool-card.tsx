import { BookOpen, Check, ChevronRight } from 'lucide-react'
import { type ReactNode, useLayoutEffect, useRef, useState } from 'react'
import { EDIT_TOOLS } from '../hooks/use-agent-transcript'
import type { ToolQuestion, TranscriptPart } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { type DiffRow, diffSummary } from '../utils/line-diff'
import { safeUrl } from '../utils/markdown-safety'
import {
  editHunks,
  hunkText,
  isEditCall,
  isSkillCall,
  toolOutput,
} from '../utils/tool-part'
import { FileRef } from './chat-file-link'
import { stopIn, useFoundOpen, useFoundTool } from './chat-found-tool'

// A tool call of the Chat view, as a card: its name and what it is about,
// then the command it ran and, folded until asked for, what it returned; or
// for an edit the lines it changed. Each block stays a few lines tall until
// opened. Long lines wrap: on a phone a block scrolling sideways would carry
// the whole list with it.

// Lines a block shows before "Show all": a command only says what ran, its
// output is a tap away
const COMMAND_LINES = 3
const DIFF_LINES = 12
// Lines of an opened result shown first, from its end: where a command
// says how it went
const OUT_TAIL = 10

const ROW: Record<DiffRow['kind'], string> = {
  ctx: '',
  add: 'bg-diff-add',
  del: 'bg-diff-del',
}
const SIGN: Record<DiffRow['kind'], string> = { ctx: ' ', add: '+', del: '-' }

function lineCount(text: string) {
  return text.replace(/\n$/, '').split('\n').length
}

// Tools whose input is the file they read or changed, opened in Files from
// the card
const FILE_TOOLS = new Set([...EDIT_TOOLS, 'Read', 'ViewImage'])

// The file a call is about: a Codex move names both, the file is where it
// went. None from an input the server shortened ("…"): the path is cut.
function toolFile(part: TranscriptPart) {
  const input = part.input
  if (part.orphan || !input || !FILE_TOOLS.has(part.tool ?? '')) return
  if (input.endsWith('…')) return
  return input.split(' → ').pop()
}

function basename(path: string) {
  const name = path.split(/[\\/]/).pop()
  return name || path
}

// A path in the session's scratchpad, from the scratchpad on, as Claude
// Code's terminal names an Artifact's file
function scratchpadPath(path: string) {
  const m = /[\\/]scratchpad[\\/](.+)$/.exec(path)
  return m ? m[1] : path
}

// The Artifact a call published, as Claude Code's terminal says it:
// created or updated, the version, and its page. A link the server would
// not send (another host) is not drawn.
function ArtifactLine({ part }: { part: TranscriptPart }) {
  const { t } = useT()
  const a = part.artifact
  const u = a && safeUrl(a.url)
  if (!a || !u || u.protocol !== 'https:' || u.host !== 'claude.ai') return null
  const label = [
    t(
      a.action === 'updated'
        ? 'chat.tool.artifactUpdated'
        : 'chat.tool.artifactCreated',
    ),
    a.version ? t('chat.tool.artifactVersion', { version: a.version }) : '',
  ]
    .filter(Boolean)
    .join(' · ')
  return (
    <p
      className="flex min-w-0 items-baseline gap-1.5 text-[12px] text-fg-subtle"
      data-artifact={a.action}
    >
      <span className="shrink-0">{label}</span>
      <a
        href={u.href}
        title={u.href}
        target="_blank"
        rel="noopener noreferrer"
        className="min-w-0 truncate font-mono text-accent underline underline-offset-2"
      >
        {u.host + u.pathname}
      </a>
    </p>
  )
}

// A block cut to maxClass's height until opened: when it holds more than
// lines, or overflows the cut (a long line wraps over several). The cut is
// on while closed, so the overflow can be measured against it.
function Capped({
  lines,
  limit,
  maxClass,
  className,
  stop,
  children,
}: {
  lines: number
  limit: number
  maxClass: string
  className: string
  // Find went to words in it
  stop?: object
  children: ReactNode
}) {
  const { t } = useT()
  const [open, setOpen, forced] = useFoundOpen(stop)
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
  const capped = lines > limit || tall
  return (
    <>
      <div
        ref={ref}
        className={`${className} ${open ? '' : maxClass}`}
        onClickCapture={forced ? () => setOpen(true) : undefined}
        // Folded, a quote takes only the lines shown (chat-quote.ts)
        data-quote-clip={capped && !open ? limit : undefined}
      >
        {children}
      </div>
      {capped && (
        <button
          type="button"
          onClick={() => setOpen(!open)}
          className="w-full border-t border-border px-2 py-1 text-left font-sans text-[12px] text-fg-muted hover:text-fg pointer-coarse:min-h-touch"
        >
          {open
            ? t('chat.showLess')
            : lines > limit
              ? t('chat.showAllLines', { count: lines })
              : t('chat.showAll')}
        </button>
      )}
    </>
  )
}

function CommandRow({ command, stop }: { command: string; stop?: object }) {
  return (
    <Capped
      stop={stop}
      lines={lineCount(command)}
      limit={COMMAND_LINES}
      // The lines and the block's own padding (py-1.5)
      maxClass="max-h-[calc(4.8em+0.75rem)]"
      className="overflow-hidden px-2 py-1.5 leading-[1.6]"
    >
      <pre data-tool-text="" className="whitespace-pre-wrap break-all">
        <span data-find-skip="" className="select-none text-success">
          ${' '}
        </span>
        {command}
      </pre>
    </Capped>
  )
}

const FOLD_ROW =
  'flex flex-1 items-center gap-1.5 px-2 py-1 font-sans text-[12px] text-fg-muted tabular-nums hover:text-fg pointer-coarse:min-h-touch'

// What a call returned, behind one row until opened; a failure opens at
// once. Opened, it shows its last lines, and all of them on request, or
// when find went to words in it (stop).
function OutputFold({
  text,
  danger,
  stop,
}: {
  text: string
  danger?: boolean
  stop?: object
}) {
  const { t } = useT()
  const [open, setOpen, forced] = useFoundOpen(stop, !!danger)
  const [all, setAll] = useFoundOpen(stop)
  const hold = () => {
    setOpen(true)
    setAll(true)
  }
  const lines = text.replace(/\n+$/, '').split('\n')
  const shown = all ? lines : lines.slice(-OUT_TAIL)
  return (
    <div
      className="border-t border-border first:border-t-0"
      onClickCapture={forced ? hold : undefined}
    >
      {open && (
        <pre
          data-tool-text=""
          className={`whitespace-pre-wrap break-all px-2 py-1.5 leading-[1.6] ${danger ? 'text-danger' : ''}`}
        >
          {shown.join('\n')}
        </pre>
      )}
      <div className={`flex ${open ? 'border-t border-border' : ''}`}>
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className={FOLD_ROW}
        >
          <ChevronRight
            size={14}
            aria-hidden="true"
            className={`shrink-0 transition-transform ${open ? 'rotate-90' : ''}`}
          />
          {open
            ? t('chat.tool.hideOutput')
            : t('chat.tool.output', { count: lines.length })}
        </button>
        {open && lines.length > OUT_TAIL && (
          <button
            type="button"
            aria-expanded={all}
            onClick={() => setAll(!all)}
            className={`${FOLD_ROW} justify-center border-l border-border`}
          >
            {all
              ? t('chat.tool.showLast', { count: OUT_TAIL })
              : t('chat.showAllLines', { count: lines.length })}
          </button>
        )}
      </div>
    </div>
  )
}

function Frame({ children }: { children: ReactNode }) {
  return (
    <div className="mt-1.5 overflow-hidden rounded-control border border-border bg-surface font-mono text-[12px]">
      {children}
    </div>
  )
}

// The lines of an edit; several replacements are parted by a dashed line.
function DiffBlock({ hunks, stop }: { hunks: DiffRow[][]; stop?: object }) {
  return (
    <Frame>
      <Capped
        stop={stop}
        lines={hunks.reduce((n, h) => n + h.length, 0)}
        limit={DIFF_LINES}
        maxClass="max-h-[19.2em]"
        className="overflow-hidden bg-bg leading-[1.6]"
      >
        {hunks.map((rows, h) => (
          <div
            // biome-ignore lint/suspicious/noArrayIndexKey: hunks never reorder
            key={h}
            data-tool-text=""
            className={h > 0 ? 'border-t border-dashed border-border' : ''}
          >
            {rows.map((r, i) => (
              <div
                // biome-ignore lint/suspicious/noArrayIndexKey: rows never reorder
                key={i}
                data-diff={r.kind}
                className={`flex pr-2 ${ROW[r.kind]}`}
              >
                <span
                  data-find-skip=""
                  className="w-5 shrink-0 select-none text-center text-fg-subtle"
                >
                  {SIGN[r.kind]}
                </span>
                <span className="min-w-0 flex-1 whitespace-pre-wrap break-all">
                  {r.text}
                </span>
              </div>
            ))}
          </div>
        ))}
      </Capped>
    </Frame>
  )
}

// The options of q the answer names: the whole answer when it is one
// label, else the labels its ", "-joined parts make (several picked), the
// longest run of parts first, as a label may hold ", " itself; the rest is
// what the user typed in.
export function answeredOptions(q: ToolQuestion, answer: string) {
  const labels = new Set((q.options ?? []).map((o) => o.label))
  const parts = answer.split(', ')
  const picked = new Set<string>()
  const rest: string[] = []
  for (let i = 0; i < parts.length; ) {
    let j = parts.length
    while (j > i && !labels.has(parts.slice(i, j).join(', '))) j--
    if (j > i) {
      picked.add(parts.slice(i, j).join(', '))
      i = j
    } else {
      rest.push(parts[i++])
    }
  }
  return { picked, other: rest.join(', ') }
}

// What a question tool asked: each question under its header, with its
// options; once answered the picked ones are marked and an answer typed in
// shown under them.
function QuestionsBlock({
  part,
  questions,
}: {
  part: TranscriptPart
  questions: ToolQuestion[]
}) {
  const { t } = useT()
  const answers = new Map(part.answers?.map((a) => [a.question, a.answer]))
  return (
    <div
      className="mt-1 space-y-2 text-[12px]"
      data-questions
      data-tool-text=""
    >
      {questions.map((q, i) => {
        const answer = answers.get(q.question)
        const { picked, other } =
          answer === undefined
            ? { picked: new Set<string>(), other: '' }
            : answeredOptions(q, answer)
        return (
          // biome-ignore lint/suspicious/noArrayIndexKey: questions never reorder
          <div key={i} data-question className="min-w-0 break-words">
            <p className="whitespace-pre-wrap text-fg">
              {q.header && (
                <span className="mr-1.5 rounded-control border border-border px-1 text-[11px] text-fg-muted">
                  {q.header}
                </span>
              )}
              {q.question}
            </p>
            {!!q.options?.length && (
              <ul className="mt-0.5 space-y-0.5 pl-1">
                {q.options.map((o, j) => {
                  const on = picked.has(o.label)
                  return (
                    <li
                      // biome-ignore lint/suspicious/noArrayIndexKey: options never reorder
                      key={j}
                      data-picked={on || undefined}
                      className={`flex gap-1.5 ${on ? 'font-medium text-fg' : 'text-fg-muted'}`}
                    >
                      <span className="flex w-3.5 shrink-0 justify-center pt-0.5">
                        {on ? (
                          <Check size={12} aria-hidden="true" />
                        ) : (
                          <span aria-hidden="true">·</span>
                        )}
                      </span>
                      <span className="min-w-0">
                        {o.label}
                        {o.description && (
                          <span className="font-normal text-fg-subtle">
                            {' '}
                            — {o.description}
                          </span>
                        )}
                      </span>
                    </li>
                  )
                })}
              </ul>
            )}
            {other && (
              <p
                data-answer
                className="mt-0.5 whitespace-pre-wrap pl-1 font-medium text-fg"
              >
                {t('chat.tool.answer', { answer: other })}
              </p>
            )}
          </div>
        )
      })}
    </div>
  )
}

export function ToolCard({ part }: { part: TranscriptPart }) {
  const { t } = useT()
  const found = useFoundTool(part)
  const d = part.detail
  const name = part.orphan ? t('chat.tool.result') : part.tool
  const edit = isEditCall(part)
  const hunks = editHunks(part)
  const command = d?.command
  const artifact = !part.orphan && part.tool === 'Artifact'
  const questions = d?.questions?.length ? d.questions : undefined
  // The questions shown whole, the line does not repeat the first
  // Find went to words in the file or input: shown whole, not cut
  const whole = !!stopIn(found, part.input)
  const about =
    d?.description ||
    (questions
      ? undefined
      : artifact && part.input && !whole
        ? scratchpadPath(part.input)
        : part.input)
  const cut =
    whole || stopIn(found, d?.description) ? 'break-words' : 'truncate'
  const file = toolFile(part)
  const clipped = part.clipped || d?.clipped
  const out = toolOutput(part, hunks)
  return (
    <div
      className="min-w-0 text-[13px]"
      data-tool={part.orphan ? 'Result' : part.tool}
    >
      <div data-tool-text="" className="flex min-w-0 items-baseline gap-2">
        <span
          data-find-skip=""
          className={`min-w-0 shrink-[0.5] truncate font-semibold ${part.isError ? 'text-danger' : ''}`}
          title={name}
        >
          {name}
        </span>
        {part.declined && <Declined />}
        {edit && part.input ? (
          <FileRef
            path={file}
            title={part.input}
            className={`min-w-0 flex-1 ${cut} font-mono text-[12px] text-accent`}
          >
            {whole ? part.input : basename(part.input)}
          </FileRef>
        ) : file && !d?.description ? (
          <FileRef
            path={file}
            className={`min-w-0 flex-1 ${cut} font-mono text-[12px]`}
            plainClassName="text-fg-muted"
          >
            {part.input}
          </FileRef>
        ) : (
          about && (
            <span
              className={`min-w-0 flex-1 ${cut} text-fg-muted ${d?.description ? '' : 'font-mono text-[12px]'}`}
              title={d?.description ? about : part.input}
            >
              {about}
            </span>
          )
        )}
      </div>
      {part.orphan && (
        <p className="text-[12px] text-fg-subtle">{t('chat.tool.orphan')}</p>
      )}
      {artifact && <ArtifactLine part={part} />}
      {questions && <QuestionsBlock part={part} questions={questions} />}
      {hunks && (
        <>
          <p className="text-[12px] text-fg-subtle">
            {diffSummary(hunks.flat(), t)}
          </p>
          <DiffBlock
            hunks={hunks}
            stop={found ? stopIn(found, hunkText(hunks)) : undefined}
          />
        </>
      )}
      {d?.hidden && (
        <p className="text-[12px] text-fg-subtle">
          {t('chat.tool.hiddenEdit')}
        </p>
      )}
      {(command || out) && (
        <Frame>
          {command && (
            <CommandRow command={command} stop={stopIn(found, command)} />
          )}
          {out && (
            <OutputFold
              text={out}
              danger={part.isError}
              stop={stopIn(found, out)}
            />
          )}
        </Frame>
      )}
      {clipped && (
        <p className="mt-1 text-[12px] text-fg-subtle">
          {t('chat.message.shortened')}
        </p>
      )}
    </div>
  )
}

// A call the user declined in the agent's dialog: said plainly, not as
// an error
function Declined() {
  const { t } = useT()
  return (
    <span
      data-declined
      data-find-skip=""
      className="shrink-0 text-[12px] text-fg-subtle"
    >
      {t('chat.step.declined')}
    </span>
  )
}

// The colour of a part's dot on the timeline: a tool by how it ended, a
// call still without a result hollow.
export function toolDot(part: TranscriptPart) {
  if (part.isError) return 'bg-danger'
  if (part.declined) return 'bg-fg-subtle'
  if (part.result || part.orphan) return 'bg-success'

  return 'border border-fg-subtle bg-transparent'
}

export type StepKind = 'command' | 'edit' | 'read' | 'search' | 'other'

export function stepKind(p: TranscriptPart): StepKind {
  const tool = p.tool ?? ''
  if (p.detail?.command || tool === 'Bash') return 'command'
  if (EDIT_TOOLS.has(tool)) return 'edit'
  if (tool === 'Read' || tool === 'ViewImage') return 'read'
  if (/grep|glob|search|fetch/i.test(tool)) return 'search'
  return 'other'
}

// A step in a few words: what the model said it does, else the command it
// ran, else the tool and what it acted on
export function stepLine(p: TranscriptPart, t: Translate<MessageKey>) {
  if (p.detail?.description) return p.detail.description
  if (p.detail?.command) {
    return t('chat.step.ran', { command: p.detail.command.split('\n')[0] })
  }
  return [p.orphan ? t('chat.tool.result') : p.tool, p.input]
    .filter(Boolean)
    .join(' ')
}

export function SkillChip({ part }: { part: TranscriptPart }) {
  const { t } = useT()
  const args = part.detail?.description
  // A failed skill says why ("Unknown skill") under its args
  const error = part.isError ? part.result : undefined
  const found = useFoundTool(part)
  const [open, setOpen] = useFoundOpen(
    stopIn(found, args) ?? stopIn(found, error),
  )
  const label = t('chat.tool.skillInvoked')
  const body = (
    <>
      <BookOpen size={14} aria-hidden="true" className="shrink-0" />
      <span
        data-tool-text=""
        className="min-w-0 truncate font-mono font-medium text-fg"
      >
        {part.input}
      </span>
      <span className="shrink-0 text-fg-subtle">{label}</span>
      {part.isError && (
        <span className="shrink-0 text-danger">{t('chat.step.failed')}</span>
      )}
      {part.declined && <Declined />}
    </>
  )
  const chip =
    'inline-flex max-w-full min-w-0 items-center gap-1.5 rounded-control border border-border bg-surface-raised px-2 py-1 text-[12px] text-fg-muted'
  if (!args && !error) {
    return (
      <span data-skill={part.input} className={chip}>
        {body}
      </span>
    )
  }
  return (
    <div className="min-w-0">
      <button
        type="button"
        data-skill={part.input}
        aria-expanded={open}
        title={args || error}
        onClick={() => setOpen(!open)}
        className={`${chip} hover:border-border-strong hover:text-fg`}
      >
        {body}
        <ChevronRight
          size={14}
          aria-hidden="true"
          className={`shrink-0 transition-transform ${open ? 'rotate-90' : ''}`}
        />
      </button>
      {open && (
        <div
          data-tool-text=""
          className="space-y-1 pt-1.5 pl-1 text-[12px] break-words"
        >
          {args && <p className="text-fg-muted">{args}</p>}
          {error && <p className="whitespace-pre-wrap text-danger">{error}</p>}
        </div>
      )}
    </div>
  )
}

// A line of a run: as tall as its text, the rows of a run flush one under
// the other; on a touch screen an invisible edge around it (::before) makes
// the 44px a finger needs without spacing the lines out
export const STEP_ROW =
  "relative flex h-7 w-full min-w-0 items-center gap-1.5 text-left text-[12px] text-fg-muted hover:text-fg pointer-coarse:before:absolute pointer-coarse:before:inset-x-0 pointer-coarse:before:-inset-y-2 pointer-coarse:before:content-['']"

// A tool call: its card, or in a run (steps) one line whose tap shows the
// card. The card keeps its place in the tree either way, so a card the
// reader clicked or focused in (an output opened) stays open, and shown,
// when its entry becomes part of a run. "failed" sits after the line,
// outside what a narrow screen cuts.
export function ToolStep({
  part,
  steps,
}: {
  part: TranscriptPart
  steps?: boolean
}) {
  const { t } = useT()
  const [open, setOpen, forced] = useFoundOpen(useFoundTool(part)?.stop)
  if (isSkillCall(part)) return <SkillChip part={part} />
  const hold = () => {
    if (forced || (!steps && !open)) setOpen(true)
  }
  return (
    <div className="min-w-0" onClickCapture={hold} onFocusCapture={hold}>
      {steps ? (
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className={STEP_ROW}
        >
          <ChevronRight
            size={14}
            aria-hidden="true"
            className={`shrink-0 transition-transform ${open ? 'rotate-90' : ''}`}
          />
          <span
            className={`min-w-0 truncate ${part.detail?.description ? '' : 'font-mono text-[11px]'}`}
          >
            {stepLine(part, t)}
          </span>
          {part.isError && (
            <>
              {' '}
              <span className="shrink-0 text-danger">
                {t('chat.step.failed')}
              </span>
            </>
          )}
          {part.declined && (
            <>
              {' '}
              <Declined />
            </>
          )}
        </button>
      ) : null}
      {(!steps || open) && (
        // Under its line, at the line's text
        <div className={steps ? 'pt-0.5 pb-2 pl-5' : undefined}>
          <ToolCard part={part} />
        </div>
      )}
    </div>
  )
}
