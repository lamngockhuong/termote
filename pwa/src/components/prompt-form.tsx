import { useEffect, useId, useRef, useState } from 'react'
import {
  type FormValue,
  MAX_FREE_TEXT_BYTES,
  type PromptField,
} from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import { visibleUnsafe } from '../utils/unsafe-chars'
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

const INPUT =
  'min-h-touch w-full rounded-control border border-border bg-bg px-3 py-2 text-[15px] text-fg focus-visible:border-accent focus-visible:outline-none aria-invalid:border-danger'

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
  // notes: the notes of the fields that take one (non-empty only)
  onSend: (
    answer: Record<string, FormValue>,
    notes: Record<string, string>,
  ) => void
}

export function PromptForm({ fields, busy, tabs, onSend }: Props) {
  const { t } = useT()
  const id = useId()
  const [draft, setDraft] = useState(() => initialDraft(fields))
  // Problems show once a send was tried, not while the form is filled in
  const [tried, setTried] = useState(false)
  const [notes, setNotes] = useState<Record<string, string>>({})
  // The tab shown: a question's position, or the send tab after the last
  const [step, setStep] = useState(0)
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
  // An answer as the summary words it: the options' labels, or the text
  const answerOf = (f: PromptField, v: FormValue) =>
    (Array.isArray(v) ? v : [String(v)])
      .map((x) =>
        visibleUnsafe(f.options?.find((o) => o.value === x)?.label || x),
      )
      .join(', ')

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

  if (!tabs) {
    return (
      <form
        noValidate
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault()
          send()
        }}
      >
        {visible.map(fieldBox)}
        {problemsLine}
        <Button type="submit" variant="primary" disabled={busy}>
          {t('chat.prompt.send')}
        </Button>
      </form>
    )
  }

  const tab = (i: number, label: React.ReactNode, done: boolean) => (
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
          : 'border-border text-fg-muted hover:text-fg'
      }`}
    >
      {done && (
        <span aria-hidden="true" className="mr-1">
          ✓
        </span>
      )}
      <span className="truncate">{label}</span>
      {done && (
        <>
          {' '}
          <span className="sr-only">{t('chat.prompt.answered')}</span>
        </>
      )}
    </button>
  )
  const done = (f: PromptField) =>
    values[f.key] !== undefined && !problems.has(f.key)

  return (
    <form
      noValidate
      className="space-y-3"
      onSubmit={(e) => {
        e.preventDefault()
        // Enter in a question's text moves on; on the last tab it sends
        if (current < last) go(current + 1, true)
        else send()
      }}
      onKeyDown={(e) => {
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
        className="-mx-1 flex gap-1.5 overflow-x-auto px-1 pb-1"
      >
        {visible.map((f, i) => tab(i, titleOf(f), done(f)))}
        {tab(last, t('chat.form.submitTab'), false)}
      </div>
      {visible.map((f, i) => (
        <div
          key={f.key}
          id={`${id}-panel-${i}`}
          role="tabpanel"
          aria-labelledby={tabId(i)}
          // Every panel stays in the tree: text typed in one is kept
          hidden={i !== current}
          className="space-y-3"
        >
          {fieldBox(f, i)}
          <Button
            variant="secondary"
            disabled={busy}
            onClick={() => go(i + 1, true)}
          >
            {t('common.next')}
          </Button>
        </div>
      ))}
      <div
        id={`${id}-panel-${last}`}
        role="tabpanel"
        aria-labelledby={tabId(last)}
        hidden={current !== last}
        className="space-y-3"
      >
        <p className="text-sm font-medium text-fg">{t('chat.form.review')}</p>
        <ul className="space-y-1">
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
                  className="w-full rounded-control px-1 py-1.5 text-left text-sm hover:bg-surface"
                >
                  <span className="block font-medium text-fg">
                    {titleOf(f)}
                  </span>
                  {v === undefined ? (
                    // Only a warning when an answer is required
                    <span
                      className={`block text-[13px] ${problem ? 'text-warning' : 'text-fg-muted'}`}
                    >
                      {t('chat.form.notAnswered')}
                    </span>
                  ) : (
                    <span className="block break-words text-[13px] text-fg-muted">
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
                      {t('chat.form.noteShown', { note: visibleUnsafe(note) })}
                    </span>
                  )}
                </button>
              </li>
            )
          })}
        </ul>
        {problemsLine}
        <Button type="submit" variant="primary" disabled={busy}>
          {t('chat.prompt.send')}
        </Button>
      </div>
    </form>
  )
}

// A tab of the questions' row; tall enough to tap (24px), never wrapped
const TAB =
  'inline-flex min-h-6 max-w-[12rem] shrink-0 items-center whitespace-nowrap rounded-full border px-2.5 py-1 text-[12px]'

// Text is typed there: the arrows move its caret, not the tabs
function typing(el: HTMLElement) {
  if (el.tagName === 'TEXTAREA') return true
  if (el.tagName !== 'INPUT') return false
  return !['radio', 'checkbox', 'button', 'submit'].includes(
    (el as HTMLInputElement).type,
  )
}

// A field's note, behind a button until it is asked for (or holds text)
function NoteField({
  label,
  note,
  busy,
  onChange,
}: {
  label: string
  note: string
  busy: boolean
  onChange: (note: string) => void
}) {
  const { t } = useT()
  const [open, setOpen] = useState(note !== '')
  if (!open)
    return (
      <Button
        size="sm"
        variant="ghost"
        aria-expanded={false}
        disabled={busy}
        onClick={() => setOpen(true)}
      >
        {t('chat.form.addNote')}
      </Button>
    )
  return (
    <textarea
      value={note}
      aria-label={label}
      placeholder={t('chat.form.note')}
      rows={1}
      // Opened by its button: typed into at once
      autoFocus
      disabled={busy}
      onChange={(e) => onChange(e.target.value)}
      className={INPUT}
    />
  )
}

interface FieldProps {
  field: PromptField
  id: string
  held: Draft[string]
  busy: boolean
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
    return (
      <fieldset
        id={id}
        className="space-y-1"
        aria-invalid={props.invalid || undefined}
        aria-describedby={props.describedBy}
      >
        <legend className="text-sm font-medium text-fg">
          {title}
          {required}
          {description}
        </legend>
        <Choices {...props} />
        {children}
      </fieldset>
    )
  }
  return (
    <div className="space-y-1">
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
// field's own text when it takes other answers (custom).
function Choices({ field: f, id, held, busy, onChange, onPicked }: FieldProps) {
  const { t } = useT()
  const multi = f.type === 'multiselect'
  // Only a field with options has them listed
  const options = f.options as NonNullable<PromptField['options']>
  const listed = (v: string) => options.some((o) => o.value === v)
  const picked = multi ? (held as string[]) : [held as string]
  // Text typed for "Other": for a single choice it is the value itself
  const [other, setOther] = useState(() =>
    multi ? '' : listed(held as string) ? '' : (held as string),
  )
  const [otherOn, setOtherOn] = useState(other !== '')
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
  // Other text added to a multiselect, shown so it can be taken off again
  const extra = multi ? picked.filter((v) => !listed(v)) : []
  return (
    <div className="flex flex-col gap-1">
      {options.map((o) => (
        <label
          key={o.value}
          className="flex items-start gap-2 rounded-control px-1 py-1.5 text-sm text-fg hover:bg-surface"
        >
          <input
            type={multi ? 'checkbox' : 'radio'}
            name={id}
            checked={picked.includes(o.value) && (multi || !otherOn)}
            disabled={busy}
            onChange={() => toggle(o.value)}
            onKeyDown={(e) => {
              arrow.current = e.key.startsWith('Arrow')
            }}
            onKeyUp={() => {
              arrow.current = false
            }}
            // A click, also on the option already picked; Space clicks too
            onClick={() => {
              if (!multi && !arrow.current) onPicked?.()
              arrow.current = false
            }}
            className="mt-1 accent-accent"
          />
          <span className="min-w-0 break-words">
            {visibleUnsafe(o.label || o.value)}
            {o.detail && (
              <span className="block break-words text-[12px] text-fg-muted">
                {visibleUnsafe(o.detail)}
              </span>
            )}
            {o.preview && <OptionPreview text={o.preview} />}
          </span>
        </label>
      ))}
      {extra.map((v) => (
        <label
          key={v}
          className="flex items-start gap-2 rounded-control px-1 py-1.5 text-sm text-fg"
        >
          <input
            type="checkbox"
            checked
            disabled={busy}
            onChange={() => toggle(v)}
            className="mt-1 accent-accent"
          />
          <span className="min-w-0 break-words">{visibleUnsafe(v)}</span>
        </label>
      ))}
      {f.custom && (
        <div className="flex items-center gap-2">
          {!multi && (
            <input
              type="radio"
              name={id}
              aria-label={t('chat.prompt.other')}
              checked={otherOn}
              disabled={busy}
              onChange={() => {
                setOtherOn(true)
                onChange(other)
              }}
              className="accent-accent"
            />
          )}
          <input
            type="text"
            value={other}
            aria-label={t('chat.form.otherAnswer')}
            placeholder={t('chat.prompt.other')}
            disabled={busy}
            onChange={(e) => {
              setOther(e.target.value)
              if (!multi) {
                setOtherOn(true)
                onChange(e.target.value)
              }
            }}
            className={INPUT}
          />
          {multi && (
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={busy || !other.trim() || picked.includes(other)}
              onClick={() => {
                onChange([...picked, other])
                setOther('')
              }}
            >
              {t('chat.form.add')}
            </Button>
          )}
        </div>
      )}
    </div>
  )
}

// What an option would look like, as the agent drew it: kept in a block of
// its own, monospace, scrolled sideways rather than wrapped
export function OptionPreview({ text }: { text: string }) {
  return (
    <pre className="mt-1 max-h-48 overflow-auto rounded-control bg-surface p-2 font-mono text-[12px] leading-snug text-fg">
      {visibleUnsafe(text)}
    </pre>
  )
}
