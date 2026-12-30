import { ChevronDown, ChevronUp, MessageCircleQuestion } from 'lucide-react'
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
import { useChatColumn } from '../hooks/use-chat-column'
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
import {
  CHOICE_ROW,
  ChoiceKey,
  ChoiceMark,
  ChoiceText,
  choiceState,
  PRIMARY_ACTION,
  StepDot,
  TAB,
  TABLIST,
  tabLabel,
} from './prompt-choice'
import { DraftContext, draftFor, promptSig, useKeptIn } from './prompt-draft'
import { OptionPreview, PromptForm } from './prompt-form'
import { Banner } from './ui/banner'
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

// A held message's options, by number
const HELD_OPTION: Record<number, MessageKey> = {
  1: 'chat.prompt.held.deny',
  2: 'chat.prompt.held.deliver',
}

// A permission dialog the card may not show whole. A held message says it in
// its own words.
export const mayBePartial = (p: AgentPrompt) =>
  p.kind === 'permission' && !!p.cut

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
  const column = useChatColumn()
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState<string | null>(null)
  // This card sent the answer: a dialog without an id is that answer settling
  const [sent, setSent] = useState(false)
  const promptId = prompt.promptId
  // What is chosen and typed here, kept for the pane while its question
  // stays: the card leaves with the composer when the pane shows its
  // terminal. A new id while shown is another dialog, maybe asking the same
  // again: it starts afresh. (Shown again later, the same question may have
  // a new id: its id lapses while nobody reads it.)
  const sig = promptSig(prompt)
  const lastId = useRef(promptId)
  const draft = useMemo(() => {
    if (readOnly) return null
    const another =
      promptId !== undefined &&
      lastId.current !== undefined &&
      promptId !== lastId.current
    if (promptId !== undefined) lastId.current = promptId
    const d = draftFor(paneId, sig)
    if (another) d.clear()
    return d
  }, [readOnly, paneId, sig, promptId])
  // The free-text answer being typed; null while the field is closed
  const [text, setText] = useKeptIn<string | null>(draft, 'text', null)
  // Folded to its header, the conversation above in sight
  const [folded, setFolded] = useKeptIn(draft, 'folded', false)
  // The trusting option tapped once, asked again before it is sent
  const [confirming, setConfirming] = useState<number | null>(null)
  const shownId = useRef(promptId)
  useEffect(() => {
    if (promptId === undefined || promptId === shownId.current) return
    shownId.current = promptId
    setText(null)
    setConfirming(null)
  }, [promptId, setText])
  const { trigger } = useHaptic()
  const titleId = useId()
  const bodyId = useId()
  const textId = useId()
  const lockedId = useId()
  const fromId = useId()
  const cutId = useId()
  const partialId = useId()
  const answerable =
    !readOnly && prompt.kind !== 'unsupported' && !!prompt.promptId
  // Said wherever the dialog can be accepted. It asks for no step more: the
  // options work as on any card.
  const partial = answerable && mayBePartial(prompt)
  const multi = prompt.kind === 'multiselect'
  // Several questions, answered one tab at a time: Claude Code's held for
  // its hook, or OpenCode's from its question tool
  const tabbed =
    answerable &&
    !!prompt.fields &&
    (!!prompt.hook || (!!prompt.question && prompt.fields.length > 1))
  // The body was read whole: it fits, was opened or scrolled to its end
  const [bodySeen, setBodySeen] = useState(true)
  const held = prompt.kind === 'held' ? prompt.held : undefined
  // A command is not approved unread, nor a message delivered: until then
  // only refusing is offered
  const locked =
    (prompt.kind === 'permission' || !!held) && !!prompt.body && !bodySeen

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
      // Answered: nothing of it is kept for the next question
      draft?.clear()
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
              : err instanceof AgentRequestError &&
                  err.code === 'held_same_dialog'
                ? 'chat.prompt.held.sameDialog'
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
    const key = opencode
      ? OPENCODE_OPTION[o.index]
      : prompt.kind === 'held'
        ? HELD_OPTION[o.index]
        : undefined
    return key ? t(key) : o.label
  }
  const title =
    opencode && prompt.action
      ? t('chat.prompt.opencode.allow', { action: prompt.action })
      : prompt.kind === 'held'
        ? t('chat.prompt.held.title')
        : prompt.title
  // A held message is delivered only where the server takes it from
  const options = prompt.options?.filter(
    (o) => prompt.kind !== 'held' || !o.grants || held?.deliver,
  )
  const free = prompt.freeText
  const confirmingOption = prompt.options?.find(
    (o) => o.grants && o.index === confirming,
  )
  // Each option a row with its number, as the form's answers are; the
  // number keeps its dot for a screen reader ("1. Yes")
  const option = (o: NonNullable<AgentPrompt['options']>[number]) => {
    const refusing = REFUSING.test(o.label)
    const ticks = multi && !isChat(o.label)
    return (
      <button
        key={o.index}
        type="button"
        disabled={busy || (locked && !refusing)}
        // A screen reader hears why it cannot be pressed yet, and that the
        // card may not show all it accepts
        aria-describedby={
          refusing
            ? undefined
            : idList(partial && partialId, locked && lockedId)
        }
        // A trusting option is asked again; a held message was just read
        onClick={() =>
          o.grants && prompt.kind !== 'held'
            ? setConfirming(o.index)
            : answer(o.index)
        }
        // On a multiSelect tab a digit toggles the option
        aria-pressed={ticks ? !!o.checked : undefined}
        className={`${CHOICE_ROW} ${choiceState(ticks && !!o.checked)} disabled:opacity-50 ${refusing ? 'text-danger' : 'text-fg'}`}
      >
        <ChoiceKey n={o.index} on={ticks && !!o.checked} danger={refusing} />
        <ChoiceText
          label={
            <>
              <Numbered n={o.index} />
              {visibleUnsafe(labelOf(o))}
            </>
          }
          detail={o.detail && visibleUnsafe(o.detail)}
        >
          {o.preview && <OptionPreview text={o.preview} />}
        </ChoiceText>
        {ticks && <ChoiceMark on={!!o.checked} box />}
      </button>
    )
  }
  const other = (f: NonNullable<AgentPrompt['freeText']>) =>
    text === null ? (
      <button
        type="button"
        disabled={busy}
        onClick={() => setText('')}
        className={`${CHOICE_ROW} ${choiceState(false)} text-fg disabled:opacity-50`}
      >
        <ChoiceKey n={f.index} />
        <ChoiceText
          label={
            <>
              <Numbered n={f.index} />
              {t('chat.prompt.other')}
            </>
          }
        />
      </button>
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

  // Where a form puts its main button: the row of actions
  const [actions, setActions] = useState<HTMLElement | null>(null)
  // The question a tab of the form shows, named while the card is folded
  const [shownQuestion, setShownQuestion] = useState('')
  // In the composer's place the card folds; the overview's queue lists the
  // questions whole, and view-only has no button at all
  const foldable = layout === 'stack' && !readOnly
  const isFolded = foldable && folded
  const partsId = useId()
  const asking = t('chat.prompt.asking', { agent: agentLabel(agentName) })
  // What waits, above the question and its tabs; folded, the question
  // shown on the same line
  const header = (tabbed || foldable) && (
    <div className="flex min-h-8 shrink-0 items-center gap-2">
      <p
        aria-hidden="true"
        className="flex shrink-0 items-center gap-1.5 text-[13px] font-medium text-accent-text"
      >
        <MessageCircleQuestion size={16} />
        {asking}
      </p>
      <p
        aria-hidden="true"
        className="min-w-0 flex-1 truncate text-[13px] text-fg"
      >
        {isFolded && ((tabbed && shownQuestion) || visibleUnsafe(title))}
      </p>
      {foldable && (
        <button
          type="button"
          aria-expanded={!folded}
          aria-controls={partsId}
          aria-label={t(folded ? 'chat.prompt.unfold' : 'chat.prompt.fold')}
          title={t(folded ? 'chat.prompt.unfold' : 'chat.prompt.fold')}
          onClick={() => setFolded(!folded)}
          className="-my-1 -mr-1 inline-flex size-8 shrink-0 items-center justify-center rounded-control text-fg-muted transition-colors duration-(--duration-fast) hover:bg-surface hover:text-fg focus-visible:outline-2 focus-visible:outline-accent pointer-coarse:size-touch"
        >
          {folded ? (
            <ChevronUp size={18} aria-hidden="true" />
          ) : (
            <ChevronDown size={18} aria-hidden="true" />
          )}
        </button>
      )}
    </div>
  )
  const label = {
    'aria-labelledby': titleId,
    'aria-describedby': idList(
      partial && partialId,
      held && fromId,
      prompt.body && bodyId,
      held?.truncated && cutId,
    ),
    // A card in the composer's place, framed as the composer is; in the
    // overview's queue, whose own card frames it, a part of that card. At
    // most most of the screen: the rest scrolls, the actions stay.
    className: layout === 'wide' ? PART : CARD,
  }
  const content = (
    <>
      {header}
      <div
        id={partsId}
        // Folded: still there, so nothing chosen in it is lost
        hidden={isFolded}
        className={PARTS}
      >
        {partial && (
          // Above the part that scrolls, so it stays in sight beside the
          // options
          <div className="shrink-0 overflow-hidden rounded-control">
            <Banner
              variant="warning"
              live={false}
              action={<OpenTerminalButton showView={showView} />}
            >
              <span id={partialId}>{t('chat.prompt.partial')}</span>
            </Banner>
          </div>
        )}
        <div
          className={`${SCROLLED} ${
            layout === 'wide'
              ? 'md:grid md:grid-cols-[minmax(0,1fr)_minmax(15rem,20rem)] md:items-start md:gap-x-5 md:space-y-0'
              : ''
          }`}
        >
          {/* The question */}
          <div className="min-w-0 space-y-2">
            {prompt.steps && prompt.steps.length > 0 && (
              <ol aria-label={t('chat.prompt.questions')} className={TABLIST}>
                {prompt.steps.map((s, i, all) => (
                  <li
                    // biome-ignore lint/suspicious/noArrayIndexKey: tabs can share a header
                    key={i}
                    aria-current={s.current ? 'step' : undefined}
                    className="flex shrink-0"
                  >
                    {answerable && !s.current ? (
                      // Another tab: the server moves there one arrow at a time
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => answer({ step: i })}
                        className={`${TAB} border-transparent text-fg-muted hover:text-fg disabled:opacity-50`}
                      >
                        <StepLabel
                          step={s}
                          n={i + 1}
                          send={i === all.length - 1}
                        />
                      </button>
                    ) : (
                      <span
                        className={`${TAB} ${s.current ? 'border-accent text-fg' : 'border-transparent text-fg-muted'}`}
                      >
                        <StepLabel
                          step={s}
                          n={i + 1}
                          current={s.current}
                          send={i === all.length - 1}
                        />
                      </span>
                    )}
                  </li>
                ))}
              </ol>
            )}
            <p
              id={titleId}
              // A hook's questions name themselves in their tabs: the headers
              // joined are only read out. A dialog without a title is named by
              // who asks, which the header already shows.
              className={
                tabbed || (!visibleUnsafe(title) && header)
                  ? 'sr-only'
                  : 'text-[15px] font-medium leading-snug text-fg'
              }
            >
              {visibleUnsafe(title) || asking}
            </p>
            {held && (
              // The sender's words, each under its own label: plain text
              <>
                <p className="text-[12px] text-fg-muted">
                  {t('chat.prompt.held.from')}
                </p>
                <p
                  id={fromId}
                  className="max-h-24 overflow-y-auto whitespace-pre-wrap break-words font-mono text-[12px] text-fg"
                >
                  {visibleUnsafe(held.from, true)}
                </p>
                {held.reason && (
                  <p className="text-[12px] text-fg-muted">
                    {visibleUnsafe(held.reason)}
                  </p>
                )}
                <p className="text-[12px] text-fg-muted">
                  {t('chat.prompt.held.message')}
                </p>
              </>
            )}
            {prompt.body && (
              // A new body is read from its start, shut again
              <PromptBody
                key={prompt.body}
                id={bodyId}
                body={prompt.body}
                onSeen={setBodySeen}
              />
            )}
            {held?.truncated && (
              <p id={cutId} className="text-[12px] text-warning">
                {t('chat.prompt.held.truncated')}
              </p>
            )}
            {answerable && held && !held.deliver && (
              <p className="text-[12px] text-fg-muted">
                {t('chat.prompt.held.terminalOnly')}
              </p>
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
                actions={actions}
                onShown={setShownQuestion}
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
                {options
                  ?.filter((o) => !free || o.index < free.index)
                  .map(option)}
                {free && other(free)}
                {free &&
                  options?.filter((o) => o.index > free.index).map(option)}
              </div>
            )}
          </div>
        </div>
      </div>
      {answerable ? (
        <div
          hidden={isFolded}
          className="flex shrink-0 flex-wrap items-center gap-2 border-t border-border pt-3"
        >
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
          {/* The warning has it when there is one */}
          {!partial && <OpenTerminalButton showView={showView} />}
          {/* A form's Next or Send, always here */}
          {prompt.fields && <span ref={setActions} className="contents" />}
          {multi && !prompt.fields && !confirmingOption && (
            <Button
              variant="primary"
              disabled={busy}
              onClick={() => answer('next')}
              className={PRIMARY_ACTION}
            >
              {/* One multiSelect question without tabs (Claude Code
              2.1.339): "next" sends the ticks from its Submit row */}
              {prompt.steps?.length ? t('common.next') : t('chat.prompt.send')}
            </Button>
          )}
        </div>
      ) : (
        <div hidden={isFolded} className="flex shrink-0 items-center gap-2">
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
  const card = readOnly ? (
    <section {...label}>{content}</section>
  ) : (
    <div role="alertdialog" {...label}>
      {content}
    </div>
  )
  return (
    <DraftContext.Provider value={draft}>
      {layout === 'wide' ? (
        card
      ) : (
        <div className={FRAME}>
          <div className={column}>{card}</div>
        </div>
      )}
    </DraftContext.Provider>
  )
}

// Where the composer was: its strip, and a card in it framed as the composer
// is. The card is at most most of the screen.
const FRAME =
  'shrink-0 border-t border-border bg-surface pb-safe ui-terminal:bg-bg'
const BOX =
  'flex max-h-[70dvh] flex-col gap-3 bg-surface-raised p-3 ui-terminal:bg-bg'
// The card between its header and its foot: a warning, then the question and
// its answers, which scroll. On a low screen (a phone on its side) the warning
// scrolls with them, or it would leave the answers no room.
const PARTS =
  'flex min-h-0 flex-col gap-3 [@media(max-height:30rem)]:overflow-y-auto'
const SCROLLED =
  'min-h-0 space-y-2 overflow-y-auto [@media(max-height:30rem)]:shrink-0 [@media(max-height:30rem)]:overflow-y-visible'
const CARD = `${BOX} m-2 rounded-panel border border-border-strong`
const PART = `${BOX} border-t border-border`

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
            className="pointer-events-none absolute inset-x-0 bottom-0 h-8 bg-linear-to-t from-surface-raised to-transparent ui-terminal:from-bg"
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

// The ids an element is described by, in order; undefined when there is none
const idList = (...ids: (string | false | undefined)[]) =>
  ids.filter(Boolean).join(' ') || undefined

const scrolledToEnd = (el: HTMLElement) =>
  el.scrollTop + el.clientHeight >= el.scrollHeight - 2

// An option's number as a screen reader hears it ("1. Yes"), the key drawn
// beside it being hidden: one text node, so no space is put inside it
function Numbered({ n }: { n: number }) {
  return <span className="sr-only">{`${n}.`}</span>
}

// "Chat about this" ends the questions, on a multiSelect tab as well (Claude
// Code's words: never translated)
const isChat = (label: string) => label === 'Chat about this'

function StepLabel({
  step,
  n,
  current,
  send,
}: {
  step: NonNullable<AgentPrompt['steps']>[0]
  n: number
  current?: boolean
  send: boolean
}) {
  const { t } = useT()
  return (
    <>
      <StepDot
        n={n}
        state={step.answered ? 'done' : 'todo'}
        current={current}
        send={send}
      />
      <span className={tabLabel(!!current)}>{visibleUnsafe(step.label)}</span>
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
  const column = useChatColumn()
  return (
    <div className={FRAME}>
      <div className={column}>
        <div className="m-2 flex items-center gap-2 rounded-panel border border-border-strong bg-surface-raised p-3 ui-terminal:bg-bg">
          <p className="flex-1 text-[13px] text-fg">
            {t('chat.prompt.waitingTerminal', { agent: agentLabel(agentName) })}
          </p>
          <OpenTerminalButton showView={showView} />
        </div>
      </div>
    </div>
  )
}
