import {
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import type { ViewProps } from '../app-views'
import { agentLabel } from '../chat-agents'
import { useHaptic } from '../hooks/use-haptic'
import {
  type AgentChoice,
  type AgentPrompt,
  AgentRequestError,
  answerAgentPrompt,
  MAX_FREE_TEXT_BYTES,
} from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { OpenTerminalButton } from './open-terminal-button'
import { OptionPreview, PromptForm } from './prompt-form'
import { Button } from './ui/button'

// A dialog the agent has open, as a card in place of the composer. Only
// one answer per dialog reaches the pane: the server consumes the promptId,
// so locking the buttons here is for the user, not for safety.

// Labels that refuse or stop: shown as such so they are not tapped by habit.
// Claude Code's own words, matched in English whatever the app's language.
const REFUSING = /^(no|cancel|deny|reject)\b/i

const encoder = new TextEncoder()

// An OpenCode permission's options, by number: the server words them in
// English for a client that cannot
const OPENCODE_OPTION: Record<number, MessageKey> = {
  1: 'chat.prompt.opencode.once',
  2: 'chat.prompt.opencode.always',
  3: 'chat.prompt.opencode.reject',
}

interface Props {
  paneId: string
  // The pane's agent, named while the card waits for it
  agentName?: string
  prompt: AgentPrompt
  // A view-only role sees the dialog but has no buttons
  readOnly?: boolean
  showView: ViewProps['showView']
  // The dialog was answered: poll again now
  onAnswered: () => void
  // A choice is on its way: its keys may reach the pane even when the reply
  // fails or comes after the agent stopped waiting
  onSending?: () => void
  // The answer reached the pane (onAnswered also follows a doubtful one)
  onSent?: () => void
  // The server refused with the dialog now on screen (or none)
  onChanged: (prompt: AgentPrompt | null) => void
  // wide: from a medium screen on, the answers beside the question rather
  // than under it (the overview's queue, as wide as the page)
  layout?: 'stack' | 'wide'
}

export function PromptCard({
  paneId,
  agentName,
  prompt,
  readOnly,
  showView,
  onAnswered,
  onSending,
  layout = 'stack',
  onSent,
  onChanged,
}: Props) {
  const { t } = useT()
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState<string | null>(null)
  // This card sent the answer: a dialog without an id is that answer settling
  const [sent, setSent] = useState(false)
  // The free-text answer being typed; null while the field is closed
  const [text, setText] = useState<string | null>(null)
  // A new id is another dialog, maybe asking the same again: the text was
  // typed for the last one
  const promptId = prompt.promptId
  // The trusting option tapped once, asked again before it is sent
  const [confirming, setConfirming] = useState<number | null>(null)
  useEffect(() => {
    if (promptId !== undefined) {
      setText(null)
      setConfirming(null)
    }
  }, [promptId])
  const { trigger } = useHaptic()
  const titleId = useId()
  const bodyId = useId()
  const textId = useId()
  const lockedId = useId()
  const answerable =
    !readOnly && prompt.kind !== 'unsupported' && !!prompt.promptId
  const multi = prompt.kind === 'multiselect'
  // Several questions, answered one tab at a time: Claude Code's held for
  // its hook, or OpenCode's from its question tool
  const tabbed =
    answerable &&
    !!prompt.fields &&
    (!!prompt.hook || (!!prompt.question && prompt.fields.length > 1))
  // The body was read whole: it fits, was opened or scrolled to its end
  const [bodySeen, setBodySeen] = useState(true)
  // A command is not approved unread: until then only refusing is offered
  const locked = prompt.kind === 'permission' && !!prompt.body && !bodySeen

  // The button pressed is disabled while the answer is sent, which drops
  // its focus: give it back, so ticking several options of a multiSelect
  // tab from the keyboard or a screen reader does not restart each time.
  const pressed = useRef<HTMLElement | null>(null)
  useEffect(() => {
    if (!busy && pressed.current?.isConnected) pressed.current.focus()
    if (!busy) pressed.current = null
  }, [busy])

  const answer = async (choice: AgentChoice) => {
    /* v8 ignore next */
    if (!prompt.promptId) return
    // Any focused element can take the focus back (SVG ones too)
    pressed.current = document.activeElement as HTMLElement | null
    setBusy(true)
    setNotice(null)
    onSending?.()
    try {
      await answerAgentPrompt(paneId, prompt.promptId, choice)
      trigger('light')
      setSent(true)
      setText(null)
      onAnswered()
      onSent?.()
    } catch (err) {
      if (err instanceof AgentRequestError && err.code === 'invalid_choice') {
        // Refused before or by the agent; nothing was taken: fix the answer
        setNotice(
          t('chat.prompt.invalidAnswer', { agent: agentLabel(agentName) }),
        )
      } else if (
        err instanceof AgentRequestError &&
        err.code === 'invalid_text'
      ) {
        // Nothing was sent and the dialog is the same: fix the text
        setNotice(t('chat.prompt.invalidText'))
      } else if (
        err instanceof AgentRequestError &&
        err.code === 'text_too_long'
      ) {
        setNotice(
          t('chat.prompt.tooLong', {
            limit: err.limit ?? MAX_FREE_TEXT_BYTES,
          }),
        )
      } else if (
        err instanceof AgentRequestError &&
        err.code === 'text_not_confirmed'
      ) {
        setNotice(t('chat.prompt.textNotConfirmed'))
        onAnswered()
      } else if (
        err instanceof AgentRequestError &&
        err.code === 'prompt_changed'
      ) {
        setNotice(t('chat.prompt.changed'))
        onChanged(err.prompt ?? null)
      } else if (
        err instanceof AgentRequestError &&
        err.code === 'step_not_confirmed'
      ) {
        setNotice(t('chat.prompt.stepNotConfirmed'))
        onChanged(err.prompt ?? null)
      } else if (err instanceof AgentRequestError && err.code === 'busy') {
        // Zellij could not place a client on the pane, maybe after a step
        // of the answer went in: read the dialog again before a retry
        setNotice(t('chat.prompt.zellijBusy'))
        onAnswered()
      } else if (
        err instanceof AgentRequestError &&
        err.code === 'prompt_answered_elsewhere'
      ) {
        // A Claude Code question answered in the terminal first
        setNotice(t('chat.prompt.answeredElsewhere'))
        onAnswered()
      } else if (
        err instanceof AgentRequestError &&
        err.code === 'prompt_expired'
      ) {
        setNotice(t('chat.prompt.expired'))
        onAnswered()
      } else {
        // The key may have reached the pane even when the reply did not:
        // read the dialog again rather than claim either way.
        setNotice(
          t(
            err instanceof AgentRequestError &&
              err.code === 'answer_not_confirmed'
              ? 'chat.prompt.answerNotConfirmed'
              : 'chat.prompt.unconfirmed',
          ),
        )
        onAnswered()
      }
    } finally {
      setBusy(false)
      // Asked once: whatever came of it, the next tap asks again
      setConfirming(null)
    }
  }

  // An OpenCode permission is worded in the app's language
  const opencode = agentName === 'opencode' && prompt.kind === 'permission'
  const labelOf = (o: NonNullable<AgentPrompt['options']>[number]) => {
    const key = opencode ? OPENCODE_OPTION[o.index] : undefined
    return key ? t(key) : o.label
  }
  const title =
    opencode && prompt.action
      ? t('chat.prompt.opencode.allow', { action: prompt.action })
      : prompt.title
  const free = prompt.freeText
  const confirmingOption = prompt.options?.find(
    (o) => o.grants && o.index === confirming,
  )
  const option = (o: NonNullable<AgentPrompt['options']>[number]) => (
    <Button
      key={o.index}
      variant={REFUSING.test(o.label) ? 'danger' : 'secondary'}
      disabled={busy || (locked && !REFUSING.test(o.label))}
      // A screen reader hears why it cannot be pressed yet
      aria-describedby={
        locked && !REFUSING.test(o.label) ? lockedId : undefined
      }
      onClick={() => (o.grants ? setConfirming(o.index) : answer(o.index))}
      // On a multiSelect tab a digit toggles the option
      aria-pressed={multi && !isChat(o.label) ? !!o.checked : undefined}
      size="grow"
      className="justify-start text-left"
    >
      <span className="shrink-0 text-fg-subtle">{o.index}.</span>
      {multi && !isChat(o.label) && (
        <span aria-hidden="true" className="shrink-0">
          {o.checked ? '☑' : '☐'}
        </span>
      )}
      <span className="min-w-0 break-words">
        {visibleUnsafe(labelOf(o))}
        {o.detail && (
          <span className="block break-words text-[12px] font-normal text-fg-muted">
            {visibleUnsafe(o.detail)}
          </span>
        )}
        {o.preview && <OptionPreview text={o.preview} />}
      </span>
    </Button>
  )
  const other = (f: NonNullable<AgentPrompt['freeText']>) =>
    text === null ? (
      <Button
        variant="secondary"
        disabled={busy}
        onClick={() => setText('')}
        size="grow"
        className="justify-start text-left"
      >
        <span className="shrink-0 text-fg-subtle">{f.index}.</span>
        {t('chat.prompt.other')}
      </Button>
    ) : (
      <FreeTextField
        id={textId}
        text={text}
        busy={busy}
        onChange={setText}
        onSend={() => answer({ text })}
        onCancel={() => {
          setText(null)
          setNotice(null)
        }}
      />
    )

  const label = {
    'aria-labelledby': titleId,
    'aria-describedby': prompt.body ? bodyId : undefined,
    // At most most of the screen: the rest scrolls, the actions stay
    className:
      'flex max-h-[70dvh] flex-col gap-2 border-t border-border bg-surface p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] ui-terminal:bg-bg',
  }
  const content = (
    <>
      <div
        className={`min-h-0 space-y-2 overflow-y-auto ${
          layout === 'wide'
            ? 'md:grid md:grid-cols-[minmax(0,1fr)_minmax(15rem,20rem)] md:items-start md:gap-x-5 md:space-y-0'
            : ''
        }`}
      >
        {/* The question */}
        <div className="min-w-0 space-y-2">
          {prompt.steps && prompt.steps.length > 0 && (
            <ol
              aria-label={t('chat.prompt.questions')}
              className="flex flex-wrap gap-1.5"
            >
              {prompt.steps.map((s, i) => (
                <li
                  // biome-ignore lint/suspicious/noArrayIndexKey: tabs can share a header
                  key={i}
                  aria-current={s.current ? 'step' : undefined}
                  className="flex"
                >
                  {answerable && !s.current ? (
                    // Another tab: the server moves there one arrow at a time
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => answer({ step: i })}
                      className={`${STEP} border-border text-fg-muted hover:text-fg disabled:opacity-50`}
                    >
                      <StepLabel step={s} />
                    </button>
                  ) : (
                    <span
                      className={`${STEP} ${s.current ? 'border-accent text-fg' : 'border-border text-fg-muted'}`}
                    >
                      <StepLabel step={s} />
                    </span>
                  )}
                </li>
              ))}
            </ol>
          )}
          <p
            id={titleId}
            // A hook's questions name themselves in their tabs: the headers
            // joined are only read out
            className={tabbed ? 'sr-only' : 'font-medium text-fg'}
          >
            {visibleUnsafe(title) ||
              t('chat.prompt.asking', { agent: agentLabel(agentName) })}
          </p>
          {prompt.body && (
            // A new body is read from its start, shut again
            <PromptBody
              key={prompt.body}
              id={bodyId}
              body={prompt.body}
              onSeen={setBodySeen}
            />
          )}
          {prompt.autoBlock && (
            <p className="text-[12px] text-warning">
              {t('chat.prompt.autoBlock')}
            </p>
          )}
          {locked && answerable && (
            <p id={lockedId} className="text-[12px] text-warning">
              {t('chat.prompt.readWhole')}
            </p>
          )}
          <p
            aria-live="polite"
            className="text-[13px] text-warning empty:hidden"
          >
            {notice ??
              (prompt.kind === 'unsupported' && !readOnly
                ? t('chat.prompt.inTerminal')
                : '')}
          </p>
          {prompt.fields && !answerable && (
            // A form shown only: what it asks
            <ul className="list-inside list-disc text-[13px] text-fg-muted">
              {prompt.fields.map((f) => (
                <li key={f.key}>{visibleUnsafe(f.title || f.key)}</li>
              ))}
            </ul>
          )}
        </div>
        {/* The answers: under the question, or beside it when wide */}
        <div className="min-w-0 empty:hidden">
          {answerable && prompt.fields && (
            <PromptForm
              // Another form, or the same asked again, starts afresh
              key={prompt.promptId}
              fields={prompt.fields}
              busy={busy}
              tabs={tabbed}
              onSend={(a, notes) =>
                answer(
                  Object.keys(notes).length > 0
                    ? { answer: a, notes }
                    : { answer: a },
                )
              }
            />
          )}
          {answerable && !prompt.fields && confirmingOption && (
            <div className="flex flex-col gap-1.5">
              <p className="text-[13px] text-warning">
                {t('chat.prompt.trustConfirm', {
                  option: visibleUnsafe(confirmingOption.label),
                  agent: agentLabel(agentName),
                })}
              </p>
              <Button
                variant="danger"
                disabled={busy}
                onClick={() => answer(confirmingOption.index)}
              >
                {t('chat.prompt.trustYes')}
              </Button>
              <Button
                variant="secondary"
                disabled={busy}
                autoFocus
                onClick={() => setConfirming(null)}
              >
                {t('chat.prompt.trustBack')}
              </Button>
            </div>
          )}
          {answerable && !prompt.fields && !confirmingOption && (
            <div className="flex flex-col gap-1.5">
              {/* "Type something" sits where the terminal draws it, above
              "Chat about this" */}
              {prompt.options
                ?.filter((o) => !free || o.index < free.index)
                .map(option)}
              {free && other(free)}
              {free &&
                prompt.options?.filter((o) => o.index > free.index).map(option)}
              {multi && (
                <Button
                  variant="primary"
                  disabled={busy}
                  onClick={() => answer('next')}
                >
                  {/* One multiSelect question without tabs (Claude Code
                  2.1.339): "next" sends the ticks from its Submit row */}
                  {prompt.steps?.length
                    ? t('common.next')
                    : t('chat.prompt.send')}
                </Button>
              )}
            </div>
          )}
        </div>
      </div>
      {answerable ? (
        <div className="flex shrink-0 gap-2">
          <Button
            variant="ghost"
            disabled={busy}
            onClick={() => answer('cancel')}
          >
            {/* OpenCode's dialogs are answered through its API, not keys; a
            Claude Code question held for its hook stays in the terminal */}
            {prompt.hook
              ? t('chat.prompt.answerInTerminal')
              : agentName === 'opencode'
                ? t('common.cancel')
                : t('chat.prompt.cancelEsc')}
          </Button>
          <span className="flex-1" />
          <OpenTerminalButton showView={showView} />
        </div>
      ) : (
        <div className="flex shrink-0 items-center gap-2">
          {!readOnly && prompt.kind !== 'unsupported' && (
            <span className="text-[13px] text-fg-muted">
              {sent
                ? t('chat.prompt.sent')
                : t('chat.prompt.waitingFor', {
                    agent: agentLabel(agentName),
                  })}
            </span>
          )}
          <span className="flex-1" />
          {!readOnly && <OpenTerminalButton showView={showView} />}
        </div>
      )}
    </>
  )
  // A dialog only to look at is not one to answer: a region, not an
  // alertdialog.
  return readOnly ? (
    <section {...label}>{content}</section>
  ) : (
    <div role="alertdialog" {...label}>
      {content}
    </div>
  )
}

// The answer typed for a question's free-text option. Cancel only closes
// it: Esc in the terminal would leave the whole dialog.
function FreeTextField({
  id,
  text,
  busy,
  onChange,
  onSend,
  onCancel,
}: {
  id: string
  text: string
  busy: boolean
  onChange: (text: string) => void
  onSend: () => void
  onCancel: () => void
}) {
  const { t } = useT()
  const tooLong = encoder.encode(text).length > MAX_FREE_TEXT_BYTES
  const limitId = `${id}-limit`
  return (
    <form
      className="space-y-1.5"
      onSubmit={(e) => {
        e.preventDefault()
        if (!busy && !tooLong && text.trim()) onSend()
      }}
    >
      <label htmlFor={id} className="sr-only">
        {t('chat.prompt.yourAnswer')}
      </label>
      <input
        id={id}
        type="text"
        value={text}
        autoFocus
        enterKeyHint="send"
        placeholder={t('chat.prompt.typeAnswer')}
        aria-invalid={tooLong || undefined}
        aria-describedby={tooLong ? limitId : undefined}
        onChange={(e) => onChange(e.target.value)}
        className="min-h-touch w-full rounded-control border border-border bg-bg px-3 py-2 text-[15px] text-fg focus-visible:border-accent focus-visible:outline-none"
      />
      {tooLong && (
        <p id={limitId} className="text-[12px] text-danger">
          {t('chat.prompt.limit', { limit: MAX_FREE_TEXT_BYTES })}
        </p>
      )}
      <div className="flex gap-2">
        <Button
          type="submit"
          variant="primary"
          disabled={busy || tooLong || !text.trim()}
        >
          {t('chat.prompt.send')}
        </Button>
        <Button
          type="button"
          variant="ghost"
          disabled={busy}
          onClick={onCancel}
        >
          {t('common.cancel')}
        </Button>
      </div>
    </form>
  )
}

// A dialog's body, a command or a question. Taller than its box, it shows
// a fade and "Show all"; it counts as seen once it fits, is opened, or is
// scrolled to its end.
function PromptBody({
  id,
  body,
  onSeen,
}: {
  id: string
  body: string
  onSeen: (seen: boolean) => void
}) {
  const { t } = useT()
  const ref = useRef<HTMLParagraphElement>(null)
  const [expanded, setExpanded] = useState(false)
  const [overflows, setOverflows] = useState(false)
  const [atEnd, setAtEnd] = useState(false)
  // Hidden characters as ⟨U+XXXX⟩, worked out once per body, not per scroll
  const shown = useMemo(() => visibleUnsafe(body, true), [body])
  // Measured before paint, so a long command never shows its buttons
  // enabled for a frame. Opened, the box has no height to overflow.
  useLayoutEffect(() => {
    const el = ref.current
    /* v8 ignore next */
    if (!el || expanded) return
    const measure = () => {
      setOverflows(el.scrollHeight > el.clientHeight + 1)
      setAtEnd(scrolledToEnd(el))
    }
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [expanded])
  // Read once is read: shutting it again does not lock the answer
  const [read, setRead] = useState(false)
  const seen = read || !overflows || expanded || atEnd
  useLayoutEffect(() => {
    if (seen && overflows) setRead(true)
    onSeen(seen)
  }, [seen, overflows, onSeen])

  return (
    <div className="space-y-1">
      <div className="relative">
        <p
          ref={ref}
          id={id}
          onScroll={(e) => setAtEnd(scrolledToEnd(e.currentTarget))}
          className={`whitespace-pre-wrap break-words font-mono text-[12px] text-fg-muted ${expanded ? '' : 'max-h-40 overflow-y-auto'}`}
        >
          {shown}
        </p>
        {overflows && !expanded && !atEnd && (
          <div
            aria-hidden="true"
            className="pointer-events-none absolute inset-x-0 bottom-0 h-8 bg-linear-to-t from-surface to-transparent ui-terminal:from-bg"
          />
        )}
      </div>
      {overflows && (
        <Button
          size="sm"
          variant="ghost"
          aria-expanded={expanded}
          aria-controls={id}
          onClick={() => setExpanded(!expanded)}
        >
          {expanded ? t('chat.showLess') : t('chat.showAll')}
        </Button>
      )}
    </div>
  )
}

const scrolledToEnd = (el: HTMLElement) =>
  el.scrollTop + el.clientHeight >= el.scrollHeight - 2

// A step of a question in several parts; tall enough to tap (24px)
const STEP =
  'inline-flex min-h-6 items-center rounded-full border px-2.5 py-1 text-[12px]'

// "Chat about this" ends the questions, on a multiSelect tab as well (Claude
// Code's words: never translated)
const isChat = (label: string) => label === 'Chat about this'

function StepLabel({ step }: { step: NonNullable<AgentPrompt['steps']>[0] }) {
  const { t } = useT()
  return (
    <>
      {step.answered && (
        <span aria-hidden="true" className="mr-1">
          ✓
        </span>
      )}
      {visibleUnsafe(step.label)}
      {step.answered && (
        <>
          {' '}
          <span className="sr-only">{t('chat.prompt.answered')}</span>
        </>
      )}
    </>
  )
}

// The agent waits for an answer the server cannot read (a dialog this
// version does not know): the terminal is the way.
export function WaitingCard({
  agentName,
  showView,
}: Pick<ViewProps, 'showView'> & { agentName?: string }) {
  const { t } = useT()
  return (
    <div className="flex items-center gap-2 border-t border-border bg-surface p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] ui-terminal:bg-bg">
      <p className="flex-1 text-[13px] text-fg">
        {t('chat.prompt.waitingTerminal', { agent: agentLabel(agentName) })}
      </p>
      <OpenTerminalButton showView={showView} />
    </div>
  )
}
