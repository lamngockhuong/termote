import {
  ChevronRight,
  MessageSquarePlus,
  Pencil,
  Plus,
  SendHorizontal,
} from 'lucide-react'
import { useEffect, useId, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import {
  type FormValue,
  MAX_FREE_TEXT_BYTES,
  type PromptField,
} from '../hooks/use-mux-api'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import { imeComposing } from '../utils/ime-composing'
import { visibleUnsafe } from '../utils/unsafe-chars'
import {
  CHOICE_ROW,
  ChoiceKey,
  ChoiceMark,
  ChoiceText,
  choiceState,
  type DotState,
  PRIMARY_ACTION,
  StepDot,
  TAB,
  TABLIST,
  tabLabel,
} from './prompt-choice'
import { useKept } from './prompt-draft'
import { Button } from './ui/button'

// An OpenCode form (a question it asks, or a form a tool or MCP server
// opened) answered all at once. The server checks every value again and
// OpenCode checks the rest (formats, lengths), so the checks here are for
// the user: what is missing or out of range shows before anything is sent.
// Several questions (Claude Code's held for its hook, OpenCode's from its
// question tool) come as tabs instead, one question at a time and a last
// tab to send them, as Claude Code's terminal dialog asks them; what is
// sent is the same.

const encoder = new TextEncoder()

// What a field holds while it is filled in: text as typed (numbers too), a
// checkbox's state, or the options picked.
type Draft = Record<string, string | boolean | string[]>

// A tab's question, held right under the row of tabs (as tall as a tab: 36px,
// 44px for a finger) over the answers scrolled beneath it
const STUCK_QUESTION =
  'sticky top-9 z-20 bg-surface-raised pt-1 pb-2 ui-terminal:bg-bg pointer-coarse:top-11'
// A question too tall to hold there scrolls with its answers
const QUESTION = 'pt-1 pb-2'

// At most this share of the box its answers scroll in may be a question held
// over them: a long one on a phone would leave its answers a sliver to show
// through
const MAX_STUCK_SHARE = 0.4

function scrollBox(el: HTMLElement): HTMLElement | null {
  for (let p = el.parentElement; p; p = p.parentElement) {
    if (/^(auto|scroll)$/.test(getComputedStyle(p).overflowY)) return p
  }
  return null
}

// Whether the question in ref is short enough to hold under the tabs, as
// both it and the box around it change size (a tab shown, the screen turned)
function useStickable() {
  const ref = useRef<HTMLDivElement>(null)
  const [fits, setFits] = useState(true)
  useEffect(() => {
    const el = ref.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const box = scrollBox(el)
    if (!box) return
    const measure = () =>
      setFits(el.offsetHeight <= box.clientHeight * MAX_STUCK_SHARE)
    measure()
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    ro.observe(box)
    return () => ro.disconnect()
  }, [])
  return { ref, fits }
}

const INPUT =
  'min-h-touch w-full rounded-control border border-border bg-bg px-3 py-2 text-[15px] text-fg focus-visible:border-accent focus-visible:outline-none aria-invalid:border-danger'

// Text typed inside an answer's row ("Other…"): a step shorter than a field
const ROW_INPUT =
  'relative z-10 -my-1 min-h-8 w-full min-w-0 flex-1 rounded-control border border-border bg-bg px-2.5 py-1 text-[15px] text-fg focus-visible:border-accent focus-visible:outline-none pointer-coarse:min-h-10'

// An answer's input, over its whole row: a tap anywhere on the row is a tap
// on the input, and the row draws it
const OVERLAY =
  'absolute inset-0 z-0 size-full cursor-pointer appearance-none rounded-control opacity-0 disabled:cursor-default'

const INPUT_TYPES: Record<string, string> = {
  email: 'email',
  uri: 'url',
  date: 'date',
  'date-time': 'datetime-local',
}

function initialDraft(fields: PromptField[]): Draft {
  const draft: Draft = {}
  for (const f of fields) {
    const d = f.default
    if (f.type === 'boolean') draft[f.key] = d === true
    else if (f.type === 'multiselect')
      draft[f.key] = Array.isArray(d) ? d.map(String) : []
    else draft[f.key] = d === undefined ? '' : String(d)
  }
  return draft
}

// The value a field sends, undefined when it is left empty
function fieldValue(
  f: PromptField,
  held: Draft[string],
): FormValue | undefined {
  if (f.type === 'boolean') return held === true
  if (f.type === 'multiselect') {
    const list = held as string[]
    return list.length > 0 ? list : undefined
  }
  const text = held as string
  if (text.trim() === '') return undefined
  return f.type === 'string' ? text : Number(text)
}

// A field shows while every one of its conditions holds; on a multiselect
// "eq" is one of the options picked (as OpenCode 2.3.0 checks it)
function shown(f: PromptField, values: Record<string, FormValue | undefined>) {
  return (f.when ?? []).every((w) => {
    const v = values[w.key]
    const eq = Array.isArray(v) ? v.includes(w.value as string) : v === w.value
    return w.op === 'eq' ? eq : !eq
  })
}

type Problem =
  | { key: 'required' }
  | { key: 'integer' }
  | { key: 'range'; min?: number; max?: number }
  | { key: 'items'; min?: number; max?: number }
  | { key: 'length' }
  | { key: 'chars'; min?: number; max?: number }

function problemOf(f: PromptField, v: FormValue | undefined): Problem | null {
  if (v === undefined) return f.required ? { key: 'required' } : null
  if (f.type === 'number' || f.type === 'integer') {
    // A number input holds a number or nothing (the browser drops the rest)
    const n = v as number
    if (f.type === 'integer' && !Number.isInteger(n)) return { key: 'integer' }
    if (
      (f.minimum !== undefined && n < f.minimum) ||
      (f.maximum !== undefined && n > f.maximum)
    )
      return { key: 'range', min: f.minimum, max: f.maximum }
    return null
  }
  const texts = Array.isArray(v) ? v : [String(v)]
  if (texts.some((s) => encoder.encode(s).length > MAX_FREE_TEXT_BYTES))
    return { key: 'length' }
  // In characters as OpenCode counts them (UTF-16 units)
  if (
    typeof v === 'string' &&
    ((f.minLength !== undefined && v.length < f.minLength) ||
      (f.maxLength !== undefined && v.length > f.maxLength))
  )
    return { key: 'chars', min: f.minLength, max: f.maxLength }
  if (
    Array.isArray(v) &&
    ((f.minItems !== undefined && v.length < f.minItems) ||
      (f.maxItems !== undefined && v.length > f.maxItems))
  )
    return { key: 'items', min: f.minItems, max: f.maxItems }
  return null
}

// The messages of a bound, by what is bounded
const WHICH = { range: 'Range', items: 'Items', chars: 'Chars' } as const

interface Props {
  fields: PromptField[]
  busy: boolean
  // One question at a time behind a row of tabs, a last one to send them
  // (several questions of Claude Code or OpenCode)
  tabs?: boolean
  // Where the main button (Next, Send) goes: the card's row of actions, so
  // it stays in one place whatever the question. In the form without one.
  actions?: HTMLElement | null
  // The question shown changed: its words (the card names it folded)
  onShown?: (question: string) => void
  // notes: the notes of the fields that take one (non-empty only)
  onSend: (
    answer: Record<string, FormValue>,
    notes: Record<string, string>,
  ) => void
}

export function PromptForm({
  fields,
  busy,
  tabs,
  actions,
  onShown,
  onSend,
}: Props) {
  const { t, locale } = useT()
  const id = useId()
  const formId = `${id}-form`
  // Kept in the card's draft: shown again, the form is as it was left
  const [draft, setDraft] = useKept('form', () => initialDraft(fields))
  // Problems show once a send was tried, not while the form is filled in
  const [tried, setTried] = useKept('tried', false)
  const [notes, setNotes] = useKept('notes', (): Record<string, string> => ({}))
  // The tab shown: a question's position, or the send tab after the last
  const [step, setStep] = useKept('step', 0)
  // Focus to move once the tab asked for is shown
  const focusAfter = useRef<string | null>(null)
  const set = (key: string, v: Draft[string]) =>
    setDraft((d) => ({ ...d, [key]: v }))

  const values: Record<string, FormValue | undefined> = {}
  for (const f of fields) values[f.key] = fieldValue(f, draft[f.key])
  const visible = fields.filter((f) => shown(f, values))
  const problems = new Map<string, Problem>()
  for (const f of visible) {
    const p = problemOf(f, values[f.key])
    if (p) problems.set(f.key, p)
    // A note is bounded as typed text is
    else if (
      f.notes &&
      encoder.encode(notes[f.key] ?? '').length > MAX_FREE_TEXT_BYTES
    )
      problems.set(f.key, { key: 'length' })
  }
  const last = visible.length
  const current = Math.min(step, last)
  const tabId = (i: number) => `${id}-tab-${i}`

  // To tab i (kept in range); focus its tab when asked, as the panel left
  // may have held the focus
  const go = (i: number, focus: boolean) => {
    const to = Math.max(0, Math.min(i, last))
    focusAfter.current = focus ? tabId(to) : null
    setStep(to)
  }
  // Once another tab is shown, not at each key typed in a field
  const shownTab = useRef(current)
  useEffect(() => {
    if (shownTab.current === current) return
    shownTab.current = current
    const tab = document.getElementById(tabId(current)) as HTMLElement
    // On a phone the row scrolls sideways: keep the tab shown in view
    tab.scrollIntoView?.({ block: 'nearest', inline: 'nearest' })
    if (focusAfter.current === tab.id) tab.focus()
    focusAfter.current = null
  })

  const say = (p: Problem) => {
    switch (p.key) {
      case 'range':
      case 'items':
      case 'chars': {
        const which = WHICH[p.key]
        if (p.min !== undefined && p.max !== undefined)
          return t(`chat.form.between${which}`, { min: p.min, max: p.max })
        if (p.min !== undefined)
          return t(`chat.form.atLeast${which}`, { min: p.min })
        return t(`chat.form.atMost${which}`, { max: p.max as number })
      }
      case 'length':
        return t('chat.prompt.limit', { limit: MAX_FREE_TEXT_BYTES })
      default:
        return t(`chat.form.${p.key}`)
    }
  }

  const titleOf = (f: PromptField) => visibleUnsafe(f.title || f.key)
  // The question of the tab shown, as the card names it folded
  const shownField = tabs ? visible[current] : undefined
  const shownQuestion = shownField
    ? shownField.description
      ? visibleUnsafe(shownField.description)
      : titleOf(shownField)
    : tabs
      ? t('chat.form.review')
      : ''
  useEffect(() => {
    if (shownQuestion) onShown?.(shownQuestion)
  }, [shownQuestion, onShown])
  // An answer as the summary words it: the options' labels, or the text
  const answerOf = (f: PromptField, v: FormValue) =>
    (Array.isArray(v) ? v : [String(v)])
      .map((x) =>
        visibleUnsafe(f.options?.find((o) => o.value === x)?.label || x),
      )
      .join(LANGUAGES[locale].listComma)

  const send = () => {
    setTried(true)
    const first = visible.findIndex((f) => problems.has(f.key))
    if (first >= 0) {
      // The send tab lists what is missing; a form goes to the first field
      // to fix: a group's first input, or the input
      if (tabs) return
      const el = document.getElementById(`${id}-${first}`) as HTMLElement
      const input =
        el.tagName === 'INPUT'
          ? el
          : (el.querySelector('input') as HTMLInputElement)
      input.focus()
      return
    }
    const answer: Record<string, FormValue> = {}
    const said: Record<string, string> = {}
    for (const f of visible) {
      const v = values[f.key]
      if (v !== undefined) answer[f.key] = v
      const note = notes[f.key]?.trim()
      if (f.notes && note) said[f.key] = notes[f.key]
    }
    onSend(answer, said)
  }

  // A digit picks the answer of that number: of the question shown, or of
  // the group that holds the focus. Not while text is typed.
  const pickByKey = (e: React.KeyboardEvent<HTMLFormElement>) => {
    const target = e.target as HTMLElement
    if (
      !/^[1-9]$/.test(e.key) ||
      e.altKey ||
      e.ctrlKey ||
      e.metaKey ||
      typing(target)
    )
      return
    const box = tabs
      ? document.getElementById(`${id}-panel-${current}`)
      : (target.closest('fieldset') ??
        (visible.length === 1 ? document.getElementById(`${id}-0`) : null))
    const el = box?.querySelector<HTMLElement>(`[data-choice="${e.key}"]`)
    if (!el) return
    e.preventDefault()
    el.click()
  }

  const fieldBox = (f: PromptField, i: number) => {
    // By position: a key may hold a space, which would split an id list
    const fid = `${id}-${i}`
    const problem = tried ? problems.get(f.key) : undefined
    const problemId = `${fid}-problem`
    return (
      <FieldBox
        key={f.key}
        field={f}
        id={fid}
        held={draft[f.key]}
        busy={busy}
        tabs={!!tabs}
        invalid={!!problem}
        describedBy={problem ? problemId : undefined}
        onChange={(v) => set(f.key, v)}
        // A tab's single choice picked moves on, as the terminal does
        onPicked={tabs ? () => go(i + 1, true) : undefined}
      >
        {problem && (
          <p id={problemId} className="text-[12px] text-danger">
            {say(problem)}
          </p>
        )}
        {f.notes && (
          <NoteField
            name={f.key}
            label={t('chat.form.noteFor', { field: titleOf(f) })}
            note={notes[f.key] ?? ''}
            busy={busy}
            onChange={(v) => setNotes((n) => ({ ...n, [f.key]: v }))}
          />
        )}
      </FieldBox>
    )
  }

  // Read out when a send finds fields to fix; focus goes to the first.
  // Kept in the tree while empty (sr-only, not hidden), so the first
  // summary is read out too
  const problemsLine = (
    <p aria-live="polite" className="text-[12px] text-danger empty:sr-only">
      {tried && problems.size > 0
        ? t(tabs ? 'chat.form.toFix' : 'chat.form.problems', {
            count: problems.size,
          })
        : ''}
    </p>
  )

  // One main button, Next on a question's tab and Send at the end: the
  // form's own submit, from wherever it is drawn
  const next = tabs && current < last
  const primary = (
    <Button
      type="submit"
      form={formId}
      variant="primary"
      disabled={busy}
      className={PRIMARY_ACTION}
    >
      {next ? t('common.next') : t('chat.prompt.send')}
      {next ? (
        <ChevronRight size={16} aria-hidden="true" className="-mr-1" />
      ) : (
        <SendHorizontal size={14} aria-hidden="true" />
      )}
    </Button>
  )
  const primaryShown = actions ? (
    createPortal(primary, actions)
  ) : (
    <div className="flex justify-end">{primary}</div>
  )

  if (!tabs) {
    return (
      <form
        id={formId}
        noValidate
        className="space-y-4"
        onKeyDown={pickByKey}
        onSubmit={(e) => {
          e.preventDefault()
          send()
        }}
      >
        {visible.map(fieldBox)}
        {problemsLine}
        {primaryShown}
      </form>
    )
  }

  const done = (f: PromptField) =>
    values[f.key] !== undefined && !problems.has(f.key)
  const stateOf = (f: PromptField): DotState =>
    done(f) ? 'done' : tried && problems.has(f.key) ? 'missing' : 'todo'
  const tab = (i: number, label: React.ReactNode, state: DotState) => (
    <button
      key={i}
      id={tabId(i)}
      type="button"
      role="tab"
      aria-selected={i === current}
      aria-controls={`${id}-panel-${i}`}
      // One tab in the Tab order; the arrows move between them
      tabIndex={i === current ? 0 : -1}
      onClick={() => go(i, false)}
      className={`${TAB} ${
        i === current
          ? 'border-accent text-fg'
          : 'border-transparent text-fg-muted hover:text-fg'
      }`}
    >
      <StepDot
        n={i + 1}
        state={state}
        current={i === current}
        send={i === last}
      />
      <span className={tabLabel(i === current)}>{label}</span>
      {state === 'done' && (
        <>
          {' '}
          <span className="sr-only">{t('chat.prompt.answered')}</span>
        </>
      )}
    </button>
  )

  return (
    <form
      id={formId}
      noValidate
      className="space-y-3"
      onSubmit={(e) => {
        e.preventDefault()
        // Enter in a question's text moves on; on the last tab it sends
        if (current < last) go(current + 1, true)
        else send()
      }}
      onKeyDown={(e) => {
        pickByKey(e)
        if (
          (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') ||
          e.altKey ||
          e.ctrlKey ||
          e.metaKey ||
          e.shiftKey ||
          typing(e.target as HTMLElement)
        )
          return
        // Not a radio's own arrow, which would pick its neighbour
        e.preventDefault()
        go(current + (e.key === 'ArrowRight' ? 1 : -1), true)
      }}
    >
      <div
        role="tablist"
        aria-label={t('chat.prompt.questions')}
        // Kept in sight while a long question scrolls, its question under
        // it (above whatever scrolls)
        className={`${TABLIST} sticky top-0 z-30`}
      >
        {visible.map((f, i) => tab(i, titleOf(f), stateOf(f)))}
        {tab(last, t('chat.form.submitTab'), 'todo')}
      </div>
      {visible.map((f, i) => (
        <div
          key={f.key}
          id={`${id}-panel-${i}`}
          role="tabpanel"
          aria-labelledby={tabId(i)}
          // Every panel stays in the tree: text typed in one is kept
          hidden={i !== current}
          className="space-y-3 pt-1"
        >
          {fieldBox(f, i)}
        </div>
      ))}
      <div
        id={`${id}-panel-${last}`}
        role="tabpanel"
        aria-labelledby={tabId(last)}
        hidden={current !== last}
        className="space-y-2 pt-1"
      >
        <p className="text-[13px] font-medium text-fg-muted">
          {t('chat.form.review')}
        </p>
        <ul className="divide-y divide-border overflow-hidden rounded-control border border-border">
          {visible.map((f, i) => {
            const v = values[f.key]
            const problem = problems.get(f.key)
            const note = f.notes ? notes[f.key]?.trim() : ''
            return (
              <li key={f.key}>
                {/* To the question, to answer or change it */}
                <button
                  type="button"
                  onClick={() => go(i, true)}
                  className="flex w-full items-start gap-3 px-3 py-2 text-left text-sm transition-colors duration-(--duration-fast) hover:bg-surface focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent pointer-coarse:min-h-touch"
                >
                  <StepDot
                    n={i + 1}
                    state={
                      v !== undefined && !problem
                        ? 'done'
                        : problem
                          ? 'missing'
                          : 'todo'
                    }
                  />
                  {/* The question, and beside it (under it on a phone)
                  what was answered */}
                  <span className="min-w-0 flex-1 sm:grid sm:grid-cols-[minmax(0,11rem)_minmax(0,1fr)] sm:gap-x-4">
                    <span className="block break-words text-fg-muted">
                      {titleOf(f)}
                    </span>
                    <span className="block min-w-0">
                      {v === undefined ? (
                        // Only a warning when an answer is required
                        <span
                          className={`block ${problem ? 'text-warning' : 'text-fg-muted'}`}
                        >
                          {t('chat.form.notAnswered')}
                        </span>
                      ) : (
                        <span className="block break-words font-medium text-fg">
                          {answerOf(f, v)}
                        </span>
                      )}
                      {v !== undefined && problem && (
                        <span className="block text-[12px] text-danger">
                          {say(problem)}
                        </span>
                      )}
                      {note && (
                        <span className="block break-words text-[12px] text-fg-muted">
                          {t('chat.form.noteShown', {
                            note: visibleUnsafe(note),
                          })}
                        </span>
                      )}
                    </span>
                  </span>
                  <Pencil
                    size={14}
                    aria-hidden="true"
                    className="mt-0.5 shrink-0 text-fg-subtle"
                  />
                </button>
              </li>
            )
          })}
        </ul>
        {problemsLine}
      </div>
      {primaryShown}
    </form>
  )
}

// Text is typed there: the arrows move its caret, not the tabs
function typing(el: HTMLElement) {
  if (el.tagName === 'TEXTAREA') return true
  if (el.tagName !== 'INPUT') return false
  return !['radio', 'checkbox', 'button', 'submit'].includes(
    (el as HTMLInputElement).type,
  )
}

// A field's note, behind a small link until it is asked for (or holds text)
function NoteField({
  name,
  label,
  note,
  busy,
  onChange,
}: {
  name: string
  label: string
  note: string
  busy: boolean
  onChange: (note: string) => void
}) {
  const { t } = useT()
  const [open, setOpen] = useKept(`note-open:${name}`, note !== '')
  // Opened by its button: shown whole, not cut by the card's actions
  const ref = useRef<HTMLTextAreaElement>(null)
  const [opened, setOpened] = useState(false)
  useEffect(() => {
    if (opened) ref.current?.scrollIntoView?.({ block: 'nearest' })
  }, [opened])
  if (!open)
    return (
      <button
        type="button"
        aria-expanded={false}
        disabled={busy}
        onClick={() => {
          setOpen(true)
          setOpened(true)
        }}
        className="inline-flex min-h-8 items-center gap-1.5 rounded-control px-1 text-[13px] font-medium text-accent-text hover:underline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent disabled:opacity-50 pointer-coarse:min-h-touch"
      >
        <MessageSquarePlus size={14} aria-hidden="true" />
        {t('chat.form.addNote')}
      </button>
    )
  return (
    <textarea
      ref={ref}
      value={note}
      aria-label={label}
      placeholder={t('chat.form.note')}
      rows={2}
      // Opened by its button: typed into at once
      autoFocus
      disabled={busy}
      onChange={(e) => onChange(e.target.value)}
      className="block w-full resize-y rounded-control border border-border bg-bg px-3 py-2 text-[15px] text-fg focus-visible:border-accent focus-visible:outline-none sm:text-sm"
    />
  )
}

interface FieldProps {
  field: PromptField
  id: string
  held: Draft[string]
  busy: boolean
  // Shown behind its tab, which names it
  tabs: boolean
  invalid: boolean
  describedBy?: string
  onChange: (v: Draft[string]) => void
  // One of a single choice's options was picked (not other text)
  onPicked?: () => void
  children: React.ReactNode
}

function FieldBox(props: FieldProps) {
  const { field: f, id, children } = props
  const { t } = useT()
  const stuck = useStickable()
  const title = visibleUnsafe(f.title || f.key)
  const required = f.required && (
    <span className="text-fg-muted"> ({t('chat.form.requiredMark')})</span>
  )
  const description = f.description && (
    <span className="block whitespace-pre-wrap break-words text-[12px] font-normal text-fg-muted">
      {visibleUnsafe(f.description)}
    </span>
  )
  // A list of options is a group with its title as legend; one input has a
  // label of its own
  if (f.options?.length) {
    // The question in large type; its short title above it (or only in its
    // tab), and how many answers it takes under it
    const question = 'block text-[15px] font-medium leading-snug text-fg'
    const hint =
      t(f.type === 'multiselect' ? 'chat.form.pickMany' : 'chat.form.pickOne') +
      (f.required ? ` · ${t('chat.form.requiredMark')}` : '')
    const heading = (
      <>
        {f.description ? (
          <>
            <span
              className={
                props.tabs
                  ? 'sr-only'
                  : 'mb-0.5 block text-[12px] font-medium text-fg-muted'
              }
            >
              {title}
            </span>
            <span className={`${question} whitespace-pre-wrap break-words`}>
              {visibleUnsafe(f.description)}
            </span>
          </>
        ) : (
          <span className={`${question} break-words`}>{title}</span>
        )}
        <span className="mt-0.5 block text-[12px] text-fg-muted">{hint}</span>
      </>
    )
    const headingId = `${id}-question`
    return (
      <fieldset
        id={id}
        className="min-w-0 space-y-2"
        // Behind a tab the question stays in sight under the tabs, which a
        // legend cannot: the group is named by it instead
        aria-labelledby={props.tabs ? headingId : undefined}
        aria-invalid={props.invalid || undefined}
        aria-describedby={props.describedBy}
      >
        {props.tabs ? (
          <div
            ref={stuck.ref}
            id={headingId}
            className={stuck.fits ? STUCK_QUESTION : QUESTION}
          >
            {heading}
          </div>
        ) : (
          <legend className="mb-2 w-full">{heading}</legend>
        )}
        <Choices {...props} />
        {children}
      </fieldset>
    )
  }
  return (
    <div className="space-y-1.5">
      {f.type === 'boolean' ? (
        <label className="flex items-start gap-2 text-sm text-fg">
          <input
            id={id}
            type="checkbox"
            checked={props.held === true}
            disabled={props.busy}
            aria-invalid={props.invalid || undefined}
            aria-describedby={props.describedBy}
            onChange={(e) => props.onChange(e.target.checked)}
            className="mt-1 accent-accent"
          />
          <span>
            <span className="font-medium">{title}</span>
            {required}
            {description}
          </span>
        </label>
      ) : (
        <>
          <label htmlFor={id} className="block text-sm font-medium text-fg">
            {title}
            {required}
            {description}
          </label>
          <input
            id={id}
            type={
              f.type === 'string'
                ? (INPUT_TYPES[f.format ?? ''] ?? 'text')
                : 'number'
            }
            inputMode={
              f.type === 'integer'
                ? 'numeric'
                : f.type === 'number'
                  ? 'decimal'
                  : undefined
            }
            step={
              f.type === 'integer' ? 1 : f.type === 'number' ? 'any' : undefined
            }
            min={f.minimum}
            max={f.maximum}
            value={props.held as string}
            placeholder={
              f.placeholder ? visibleUnsafe(f.placeholder) : undefined
            }
            disabled={props.busy}
            aria-invalid={props.invalid || undefined}
            aria-describedby={props.describedBy}
            onChange={(e) => props.onChange(e.target.value)}
            className={INPUT}
          />
        </>
      )}
      {children}
    </div>
  )
}

// A field's options: one of them (string) or several (multiselect), and the
// field's own text when it takes other answers (custom). Each is a row with
// its number; "Other…" is a row too, and a field to type in once chosen.
function Choices({ field: f, id, held, busy, onChange, onPicked }: FieldProps) {
  const { t } = useT()
  const multi = f.type === 'multiselect'
  // Only a field with options has them listed
  const options = f.options as NonNullable<PromptField['options']>
  const listed = (v: string) => options.some((o) => o.value === v)
  const picked = multi ? (held as string[]) : [held as string]
  // Text typed for "Other": for a single choice it is the value itself
  const [other, setOther] = useKept(`other:${f.key}`, () =>
    multi ? '' : listed(held as string) ? '' : (held as string),
  )
  const [otherOn, setOtherOn] = useKept(`other-on:${f.key}`, other !== '')
  // A multiselect's field to add other text, shut until asked for
  const [adding, setAdding] = useKept(`adding:${f.key}`, false)
  // The other text's field takes the focus when the user opens it, not when
  // a default opens it with the card
  const otherRef = useRef<HTMLInputElement>(null)
  const [focusOther, setFocusOther] = useState(0)
  useEffect(() => {
    if (focusOther) otherRef.current?.focus()
  }, [focusOther])
  // An arrow moves a radio group's pick (a click comes with it): that is
  // looking through the options, not picking one
  const arrow = useRef(false)
  const toggle = (v: string) => {
    if (!multi) {
      setOtherOn(false)
      onChange(v)
      return
    }
    const list = held as string[]
    onChange(list.includes(v) ? list.filter((x) => x !== v) : [...list, v])
  }
  const arrowKeys = {
    onKeyDown: (e: React.KeyboardEvent) => {
      arrow.current = e.key.startsWith('Arrow')
    },
    onKeyUp: () => {
      arrow.current = false
    },
  }
  const canAdd = !busy && !!other.trim() && !picked.includes(other)
  const add = () => {
    onChange([...picked, other])
    setOther('')
  }
  // Other text added to a multiselect, shown so it can be taken off again
  const extra = multi ? picked.filter((v) => !listed(v)) : []
  const otherN = options.length + extra.length + 1
  const row = (on: boolean) =>
    `${CHOICE_ROW} ${choiceState(on, busy)} text-fg ${busy ? '' : 'cursor-pointer'}`
  return (
    <div className="flex flex-col gap-1.5">
      {options.map((o, i) => {
        const on = picked.includes(o.value) && (multi || !otherOn)
        return (
          <label key={o.value} className={row(on)}>
            <input
              type={multi ? 'checkbox' : 'radio'}
              name={id}
              data-choice={i + 1}
              checked={on}
              disabled={busy}
              onChange={() => toggle(o.value)}
              {...arrowKeys}
              // A click, also on the option already picked; Space clicks too
              onClick={() => {
                if (!multi && !arrow.current) onPicked?.()
                arrow.current = false
              }}
              className={OVERLAY}
            />
            <ChoiceKey n={i + 1} on={on} />
            <ChoiceText
              label={visibleUnsafe(o.label || o.value)}
              detail={o.detail && visibleUnsafe(o.detail)}
            >
              {o.preview && <OptionPreview text={o.preview} />}
            </ChoiceText>
            <ChoiceMark on={on} box={multi} />
          </label>
        )
      })}
      {extra.map((v, i) => (
        <label key={v} className={row(true)}>
          <input
            type="checkbox"
            data-choice={options.length + i + 1}
            checked
            disabled={busy}
            onChange={() => toggle(v)}
            className={OVERLAY}
          />
          <ChoiceKey n={options.length + i + 1} on />
          <ChoiceText label={visibleUnsafe(v)} />
          <ChoiceMark on box />
        </label>
      ))}
      {f.custom && !multi && (
        <div className={row(otherOn)}>
          <input
            type="radio"
            name={id}
            data-choice={otherN}
            aria-label={t('chat.prompt.other')}
            checked={otherOn}
            disabled={busy}
            onChange={() => {
              setOtherOn(true)
              onChange(other)
            }}
            {...arrowKeys}
            // Chosen, not reached with an arrow: typed into at once
            onClick={() => {
              if (!arrow.current) setFocusOther((n) => n + 1)
              arrow.current = false
            }}
            className={OVERLAY}
          />
          <ChoiceKey n={otherN} on={otherOn} />
          {otherOn ? (
            <input
              ref={otherRef}
              type="text"
              value={other}
              aria-label={t('chat.form.otherAnswer')}
              placeholder={t('chat.prompt.typeAnswer')}
              disabled={busy}
              onChange={(e) => {
                setOther(e.target.value)
                onChange(e.target.value)
              }}
              className={ROW_INPUT}
            />
          ) : (
            <ChoiceText label={t('chat.prompt.other')} />
          )}
          <ChoiceMark on={otherOn} box={false} />
        </div>
      )}
      {f.custom &&
        multi &&
        (adding ? (
          <div className={`${CHOICE_ROW} ${choiceState(false, busy)} text-fg`}>
            <ChoiceKey n={<Plus size={12} strokeWidth={2.5} />} />
            <input
              ref={otherRef}
              type="text"
              value={other}
              aria-label={t('chat.form.otherAnswer')}
              placeholder={t('chat.prompt.typeAnswer')}
              disabled={busy}
              onChange={(e) => setOther(e.target.value)}
              onKeyDown={(e) => {
                // Enter adds the text, rather than leave the question
                if (e.key !== 'Enter' || imeComposing(e) || !canAdd) return
                e.preventDefault()
                add()
              }}
              className={ROW_INPUT}
            />
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={!canAdd}
              onClick={add}
              className="relative z-10 -my-1"
            >
              {t('chat.form.add')}
            </Button>
          </div>
        ) : (
          <button
            type="button"
            data-choice={otherN}
            aria-expanded={false}
            disabled={busy}
            onClick={() => {
              setAdding(true)
              setFocusOther((n) => n + 1)
            }}
            className={row(false)}
          >
            <ChoiceKey n={otherN} />
            <ChoiceText label={t('chat.prompt.other')} />
            <Plus
              size={16}
              aria-hidden="true"
              className="mt-1 shrink-0 text-fg-subtle"
            />
          </button>
        ))}
    </div>
  )
}

// What an option would look like, as the agent drew it: kept in a block of
// its own, monospace, scrolled sideways rather than wrapped. Over its row's
// input, so it scrolls rather than picks.
export function OptionPreview({ text }: { text: string }) {
  return (
    <pre className="relative z-10 mt-1.5 max-h-48 cursor-auto overflow-auto rounded-control border border-border bg-bg p-2 font-mono text-[12px] leading-snug text-fg">
      {visibleUnsafe(text)}
    </pre>
  )
}
