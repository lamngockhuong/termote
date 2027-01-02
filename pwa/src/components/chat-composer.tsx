import {
  ArrowRightToLine,
  FileText,
  ImagePlus,
  SendHorizontal,
  Square,
  TextQuote,
} from 'lucide-react'
import {
  type ChangeEvent,
  type ClipboardEvent,
  type KeyboardEvent,
  type SyntheticEvent,
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from 'react'
import type { ViewProps } from '../app-views'
import { agentLabel, queueShownAgent } from '../chat-agents'
import { useAgentCommands } from '../hooks/use-agent-commands'
import { useAgentActivity, useAgentPrompt } from '../hooks/use-agent-prompt'
import { useAgentStop } from '../hooks/use-agent-stop'
import { useAgentTranscript } from '../hooks/use-agent-transcript'
import {
  restoreChatAttachments,
  useChatAttachments,
} from '../hooks/use-chat-attachments'
import { useChatColumn } from '../hooks/use-chat-column'
import {
  addChatFiles,
  type ChatFile,
  clearChatFiles,
  MAX_CHAT_FILES,
  messageWithFiles,
  removeChatFile,
  restoreChatFiles,
  useChatFiles,
} from '../hooks/use-chat-files'
import { type DropSource, useFileDrop } from '../hooks/use-file-drop'
import {
  FOLLOW_NOTICES,
  followPathInFiles,
  followPathInPlaces,
  openOutsideInFiles,
  usePlaces,
} from '../hooks/use-files'
import { useMediaQuery } from '../hooks/use-media-query'
import {
  AgentRequestError,
  type PromptTemplate,
  sendAgentMessage,
  submitAgentDraft,
  type TranscriptEntry,
} from '../hooks/use-mux-api'
import { usePromptTemplates } from '../hooks/use-prompt-templates'
import { useSettings } from '../hooks/use-settings'
import type { FirstMessage } from '../hooks/use-start-agent'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { toAgentStatus } from '../types/session'
import { currentMachine } from '../utils/api-base'
import {
  isTextInsert,
  loadDraft,
  onDraftInsert,
  saveDraft,
  takeDraftInsert,
} from '../utils/chat-draft'
import {
  imageTokensIn,
  insertImageToken,
  messageWithImages,
  removeImageToken,
} from '../utils/chat-image-tokens'
import {
  addOutgoing,
  removeOutgoing,
  settleOutgoing,
} from '../utils/chat-outgoing'
import { quoteBlock } from '../utils/chat-quote'
import {
  chatSelection,
  hasChatSelection,
  onChatSelection,
  setChatSelection,
} from '../utils/chat-selection'
import { dirName, hasControlChar, serverPath } from '../utils/file-drop'
import { imeComposing } from '../utils/ime-composing'
import { matchTemplates } from '../utils/prompt-templates'
import { isSendKey } from '../utils/send-key'
import { serverErrorText } from '../utils/server-error'
import {
  applyPick,
  atMessageStart,
  awaitsArguments,
  BUILTIN_COMMANDS,
  COMMAND_ALIASES,
  CUSTOM_TRIGGER,
  closeTrailingSkill,
  commandOf,
  commandQuery,
  filterSlashCommands,
  mergeSlashCommands,
  SKILL_TRIGGER,
  SLASH_WORDS,
  type SlashCommand,
  withTriggers,
} from '../utils/slash-commands'
import { requestTemplateFill } from '../utils/template-fill-request'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { imageFromClipboard, pickImageFile } from '../utils/upload-image'
import { FILES_VIEW_ID, TERMINAL_VIEW_ID } from '../view-ids'
import { ChatAttachments } from './chat-attachments'
import { ChatFileChips } from './chat-file-chips'
import { ChatRunningChip } from './chat-running'
import { OpenTerminalButton } from './open-terminal-button'
import { mayBePartial, PromptCard, WaitingCard } from './prompt-card'
import { promptSig } from './prompt-draft'
import { ShellSendConfirm } from './shell-send-confirm'
import { SlashCommandList, slashOptionId } from './slash-command-list'
import { TemplatePicker } from './template-picker'
import { Banner, type BannerVariant } from './ui/banner'
import { Button, IconButton } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'

// The server's limit on a message, in UTF-8 bytes.
export const MAX_MESSAGE_BYTES = 16 * 1024
const MAX_ROWS = 6

// An agent without built-ins: one array, so the merged list stays memoized
const NO_COMMANDS: SlashCommand[] = []

const encoder = new TextEncoder()
export const byteLength = (s: string) => encoder.encode(s).length

interface Notice {
  variant: BannerVariant
  text: string
  // Offer the terminal: the screen needs a look there
  terminal?: boolean
  // Offer to clear the terminal's draft and send this message instead
  replace?: boolean
  // The terminal's draft, as the server read it: offer to send it as it is
  draft?: string
  // A queued message: the id of the user's last message when it was sent
  // ('' for none). A newer one is the agent taking it, and the notice goes.
  queuedAfter?: string
}

// The id of the last message the user said ('' for none): a queued message
// becomes one once the agent takes it from its queue. A user row of tool
// results only is the agent's (chatSide).
function lastUserId(entries: TranscriptEntry[]) {
  for (let i = entries.length - 1; i >= 0; i--) {
    const e = entries[i]
    if (e.role === 'user' && e.parts.some((p) => p.kind !== 'tool')) {
      return e.id
    }
  }
  return ''
}

// What to tell the user when the server refuses a message: by its code, or
// the server's own message when it sent none (serverErrorText).
function noticeFor(err: unknown, t: Translate<MessageKey>): Notice {
  if (!(err instanceof AgentRequestError)) {
    return { variant: 'danger', text: t('chat.composer.unreachable') }
  }
  const notSent = t('chat.composer.notSent', {
    message: serverErrorText(err, t),
  })
  switch (err.code) {
    // The agent waits on a dialog: answered in the terminal or on its card
    case 'agent_blocked':
    case 'input_not_ready':
      return { variant: 'warning', text: notSent, terminal: true }
    case 'input_has_draft':
      return {
        variant: 'warning',
        // The draft itself, when the server read it, so the user knows what
        // the box holds without opening the terminal
        text: err.draft
          ? t('chat.composer.hasDraft', { draft: err.draft })
          : notSent,
        terminal: true,
        replace: true,
        draft: err.draft,
      }
    case 'partial_paste':
      return {
        variant: 'danger',
        text: t('chat.composer.partialPaste'),
        terminal: true,
      }
    case 'input_busy':
      return { variant: 'warning', text: notSent }
    case 'uploads_unavailable':
      return { variant: 'warning', text: t('chat.composer.noImages') }
    case 'invalid_request':
      if (err.images?.length) {
        return { variant: 'warning', text: t('chat.composer.imageGone') }
      }
      return { variant: 'danger', text: notSent }
    case 'paste_not_confirmed':
      return {
        variant: 'warning',
        text: t('chat.composer.pasteNotConfirmed'),
        terminal: true,
      }
    case 'delivered_not_submitted':
      return {
        variant: 'danger',
        text: t('chat.composer.notSubmitted'),
        terminal: true,
      }
    case 'session_changed':
      return { variant: 'info', text: t('chat.composer.sessionChanged') }
    case 'text_too_long':
      return {
        variant: 'warning',
        text: t('chat.composer.tooLong', {
          size: Math.floor((err.limit ?? MAX_MESSAGE_BYTES) / 1024),
        }),
      }
    default:
      return { variant: 'danger', text: notSent, terminal: err.status === 409 }
  }
}

// What to tell the user when a Stop is refused: the agent was not stopped.
function stopNoticeFor(err: unknown, t: Translate<MessageKey>): Notice {
  if (!(err instanceof AgentRequestError)) {
    return { variant: 'danger', text: t('chat.composer.stopUnreachable') }
  }
  if (err.code === 'session_changed') {
    return { variant: 'info', text: t('chat.composer.stopSessionChanged') }
  }
  return {
    variant: 'warning',
    text: t('chat.composer.notStopped', { message: serverErrorText(err, t) }),
    terminal: err.code === 'agent_blocked' || err.code === 'input_not_ready',
  }
}

export function ChatComposer({
  session,
  isMobile,
  showView,
  mux,
  readOnly,
  openSettings,
  agentStart,
}: ViewProps) {
  const paneId = session.paneId ?? ''
  const agent = agentLabel(session.agentName)
  const t = useAgentTranscript(session.paneId)
  const { t: translate, locale } = useT()
  const { sentenceGap } = LANGUAGES[locale]
  const column = useChatColumn()
  const { chatSendKey, chatRunningChip } = useSettings().settings
  const enterSends = chatSendKey === 'enter'
  // On a phone Enter is a new line and only the button sends. A narrow window
  // with a mouse (a desktop app snapped to half a screen) still has a
  // keyboard: Ctrl/Cmd+Enter sends there, but Enter alone stays a new line
  const finePointer = useMediaQuery('(pointer: fine)')
  const keysSend = !isMobile || finePointer
  const enterAloneSends = enterSends && !isMobile
  const status = toAgentStatus(t.status)
  const p = useAgentPrompt(session.paneId, status)
  // A Stop of the conversation shown: stopping until the pane's status, or
  // when it began, changes
  const since = session.panes?.find((p) => p.id === paneId)?.agentSince
  const halt = useAgentStop(paneId, t.status, since)
  // Only background work left (the turn is done): Esc would stop nothing
  const { activity } = useAgentActivity(session.paneId, status)
  const background = status === 'working' && !!activity?.background
  // Blocked with no dialog the server can read. Only once a dialog read came
  // back: before it, or as an answer settles, this would flash.
  const waiting = status === 'blocked' && p.loaded && !p.prompt
  const [text, setText] = useState(() => loadDraft(paneId))
  const [sending, setSending] = useState(false)
  // The agent's proposed next message: nothing to take while sending or for
  // a view-only device
  const suggestion = readOnly || sending ? '' : p.suggestion
  // Text selected in the conversation, kept for the Quote button
  const quotable = useSyncExternalStore(onChatSelection, () =>
    hasChatSelection(paneId),
  )
  const [notice, setNotice] = useState<Notice | null>(null)
  // Counts the notices, so one that says the same as the last is told apart
  const lastNotice = useRef({ notice, n: 0 })
  if (lastNotice.current.notice !== notice) {
    lastNotice.current = { notice, n: lastNotice.current.n + 1 }
  }
  const userId = lastUserId(t.entries)
  const userIdRef = useRef(userId)
  userIdRef.current = userId
  // "Queued" holds only until the agent has taken the message
  useEffect(() => {
    setNotice((n) =>
      n?.queuedAfter !== undefined && n.queuedAfter !== userId ? null : n,
    )
  }, [userId])
  // A message waiting for the user to confirm it (/exit)
  const [confirming, setConfirming] = useState<{
    message: string
    files: ChatFile[]
  } | null>(null)
  // A "!" message waiting for the same, with what its send was asked with
  const [confirmingShell, setConfirmingShell] = useState<{
    message: string
    replaceDraft: boolean
    files: ChatFile[]
  } | null>(null)
  const limitId = useId()
  const listId = useId()
  const hintId = useId()
  const argsId = useId()
  const boxRef = useRef<HTMLTextAreaElement>(null)
  // Images go to the host first; view-only sends nothing, so none either.
  const uploadsOn = !!mux.caps.uploads && !readOnly
  const showError = useCallback(
    (text: string) => setNotice({ variant: 'danger', text }),
    [],
  )
  const images = useChatAttachments(paneId, showError)
  // The pane and its images now: a tmux window move can change the pane's
  // id while a message is sending.
  const latest = useRef({ paneId, images })
  latest.current = { paneId, images }
  // Files dropped on the box (desktop app): their paths go with the message
  const files = useChatFiles(paneId)
  // A dropped file may be in a Place: its chip opens it there
  usePlaces(!!mux.caps.places)

  // Command suggestions: open while the message is only "/name" or, for an
  // agent whose skills follow "$" or "@" (or that runs a "/" skill anywhere),
  // while the caret ends such a word; until Escape, and again as that word
  // changes. The highlighted row resets as the list changes.
  const agentName = session.agentName ?? ''
  // The server's list is read for the agent's own triggers
  const trigger = CUSTOM_TRIGGER[agentName] ?? '/'
  const word = SKILL_TRIGGER[agentName]
  const dollar = word === '$'
  // The caret, null while text is selected: followed for every agent, so it
  // is current when the pane's agent changes to one using "$"
  const [caret, setCaret] = useState<number | null>(() => text.length)
  const q = commandQuery(text, caret, word, !!SLASH_WORDS[agentName])
  // Built-ins and templates only where the agent runs them
  const atStart = q !== null && atMessageStart(q)
  const query = q?.query ?? null
  // The word being typed, as typed: another one, or more of it, opens the
  // list again after Escape
  const typing = q ? `${q.trigger}${q.start}\n${q.query}` : null
  const [dismissed, setDismissed] = useState(false)
  const listOpen = q !== null && !dismissed
  const custom = useAgentCommands(
    paneId,
    // Also for the argument hint of a draft that opens no list (one kept
    // from before a reload)
    (listOpen && (q?.trigger === trigger || q?.trigger === word)) ||
      (trigger === '/' && awaitsArguments(text)),
  )
  const builtins = BUILTIN_COMMANDS[agentName] ?? NO_COMMANDS
  // A "/" word further on runs a custom command or skill only: no built-in
  const midSlash = q?.trigger === '/' && !atStart
  const commands = useMemo(
    () =>
      mergeSlashCommands(
        midSlash ? NO_COMMANDS : builtins,
        withTriggers(agentName, custom),
      ),
    [midSlash, builtins, custom, agentName],
  )
  // The arguments of the "/" command or skill the message starts with, in
  // grey after it until one is typed, as Claude Code shows them
  const argumentHint = awaitsArguments(text)
    ? commandOf(text, commands, COMMAND_ALIASES[agentName])?.argumentHint
    : undefined
  const listTrigger = q?.trigger ?? '/'
  // Prompt templates, after the commands in the "/" list (never highlighted
  // first, so Enter does what it did) and behind the Templates button
  const templatesOn = !!mux.caps.templates
  const prompts = usePromptTemplates()
  const [pickerOpen, setPickerOpen] = useState(false)
  // The template picked, asked for once the picker is gone: its text, or
  // the fill dialog, would else open while the picker's modal makes the
  // message box unfocusable
  const picked = useRef<string | null>(null)
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs as the picker closes, with the pane and agent of that render
  useEffect(() => {
    const id = picked.current
    if (pickerOpen || id === null) return
    picked.current = null
    requestTemplateFill({ paneId, templateId: id, agent: session.agentName })
  }, [pickerOpen])
  const slashTemplates = listOpen && atStart && templatesOn
  const { refresh: refreshPrompts } = prompts
  useEffect(() => {
    if (slashTemplates) void refreshPrompts()
  }, [slashTemplates, refreshPrompts])
  const templateMatches = useMemo(
    () =>
      slashTemplates && query !== null
        ? matchTemplates(prompts.templates, query)
        : [],
    [slashTemplates, prompts.templates, query],
  )
  const matches = useMemo(
    () =>
      listOpen && query !== null
        ? filterSlashCommands(
            commands.filter((c) => (c.trigger ?? '/') === listTrigger),
            query,
            translate,
          )
        : [],
    [listOpen, commands, query, listTrigger, translate],
  )
  // Every row of the list: the commands, then the templates
  const listRows = matches.length + templateMatches.length
  // "@" also names files and agents in OpenCode, and a "/" word further on
  // a path: no list (and Escape left alone) for a word nothing matches
  const listShown = listOpen && (listTrigger === '$' || atStart || listRows > 0)
  // The highlighted row (-1: none): the one the arrows or the pointer chose
  // in this very list, else the first command. With no command nothing is,
  // so Enter does what it did; a new query or list starts again.
  const listKey = `${query}\n${matches.length}\n${templateMatches.length}`
  const [chosen, setChosen] = useState<{ key: string; i: number } | null>(null)
  const at =
    chosen?.key === listKey
      ? Math.min(chosen.i, listRows - 1)
      : matches.length
        ? 0
        : -1
  const setActive = (i: number) => setChosen({ key: listKey, i })
  // biome-ignore lint/correctness/useExhaustiveDependencies: Escape holds for one word
  useEffect(() => setDismissed(false), [typing])

  // The draft as the effects below see it: the pane's own right after a
  // move to another pane, before that render
  const textRef = useRef(text)
  textRef.current = text
  // Each pane keeps its own draft.
  useEffect(() => {
    const draft = loadDraft(paneId)
    textRef.current = draft
    setText(draft)
    setCaret(draft.length)
    setNotice(null)
    setConfirming(null)
    setConfirmingShell(null)
  }, [paneId])

  // The pane now: an image picked while the pane moved goes to its draft
  const update = (value: string) => {
    const { paneId, images } = latest.current
    setText(value)
    saveDraft(paneId, value)
    // An image goes with its token: deleting "[Image #n]" removes it
    const kept = imageTokensIn(value)
    for (const a of images.items) if (!kept.has(a.n)) images.remove(a.key)
  }

  // Follows the caret from the event itself: a phone keyboard can report it
  // a frame late through a ref read after rendering.
  const track = (e: SyntheticEvent<HTMLTextAreaElement>) => {
    const { selectionStart, selectionEnd } = e.currentTarget
    setCaret(selectionStart === selectionEnd ? selectionStart : null)
  }

  const onChange = (e: ChangeEvent<HTMLTextAreaElement>) => {
    update(e.target.value)
    track(e)
  }

  const bytes = byteLength(text)
  const tooLong = bytes > MAX_MESSAGE_BYTES
  // Every image uploaded and none refused: a message never goes without one
  // the user attached.
  const canSend =
    !sending &&
    !!t.cursor &&
    (text.trim() !== '' || images.ids.length > 0 || files.length > 0) &&
    !tooLong &&
    !images.uploading &&
    !images.failed

  // Sends message (the composer's text, or a command picked from the list).
  // A command that ends the agent is confirmed first; one that opens an
  // interactive screen, sent without arguments, shows the terminal after.
  const submit = async (
    message: string,
    confirmed = false,
    imageIds: string[] = [],
    imageAt: number[] = [],
    replaceDraft = false,
    // The dropped files whose paths message ends with: out of the box with
    // the text, back with it on a failure
    sentFiles: ChatFile[] = [],
  ) => {
    if (sending || !t.cursor) return
    // With images the agent receives "[Image #1] /cmd": text, not a command.
    const plain = imageIds.length > 0
    const cmd = plain
      ? undefined
      : commandOf(message, commands, COMMAND_ALIASES[agentName])
    if (cmd?.confirm && !confirmed) {
      setConfirming({ message, files: sentFiles })
      return
    }
    // "!" runs the rest as a shell command in the agent.
    if (!plain && !confirmed && message.trimStart().startsWith('!')) {
      setConfirmingShell({ message, replaceDraft, files: sentFiles })
      return
    }
    setSending(true)
    setNotice(null)
    // Before the send: the agent can take the message before it answers
    const queuedAfter = userIdRef.current
    // A message goes to the conversation at once, with its images, the box
    // and its images empty, as if already sent; so does one running the
    // agent's own command or skill, which its transcript shows as the user's
    // message. A built-in (it may leave no message, or end the session), a
    // command the list does not know or a shell line waits for the send.
    // The box as it was, and its images, go back on a failure.
    const attached = plain ? latest.current.images.items : []
    // Where each image goes in message, by its upload id
    const atOf = new Map<string | undefined, number>(
      imageIds.map((id, i) => [id, imageAt[i]]),
    )
    const draft = textRef.current
    const shown =
      plain || (cmd ? cmd.source !== 'builtin' : !/^\s*[/!]/.test(message))
        ? addOutgoing(
            paneId,
            message,
            queuedAfter,
            attached.map((a) => ({
              n: a.n,
              thumb: a.thumb,
              at: atOf.get(a.id),
            })),
          )
        : undefined
    if (shown !== undefined) {
      textRef.current = ''
      setText('')
      setCaret(0)
      saveDraft(paneId, '')
      if (plain) latest.current.images.clear()
      if (sentFiles.length) clearChatFiles(latest.current.paneId)
    }
    try {
      const { queued } = await sendAgentMessage(
        paneId,
        message,
        t.cursor,
        imageIds,
        imageAt,
        replaceDraft,
      )
      if (shown !== undefined) {
        // A queue the Chat view does not show: the notice below says it
        if (queued && !queueShownAgent(session.agentName)) {
          removeOutgoing(shown)
        } else settleOutgoing(shown, queued ? 'queued' : 'sent')
      }
      // Taken already while the send came back: nothing left to say. An
      // agent whose queue the Chat view shows needs no word of it here.
      if (
        queued &&
        !queueShownAgent(session.agentName) &&
        userIdRef.current === queuedAfter
      ) {
        setNotice({
          variant: 'info',
          text: translate('chat.composer.queued', { agent }),
          queuedAfter,
        })
      }
      setText('')
      setCaret(0)
      saveDraft(latest.current.paneId, '')
      if (sentFiles.length) clearChatFiles(latest.current.paneId)
      t.refresh()
      // A queued command opens its screen only after the turn: stay here
      if (!queued && cmd?.terminal && message.trim() === `/${cmd.name}`) {
        showView(TERMINAL_VIEW_ID)
      }
    } catch (err) {
      setNotice(noticeFor(err, translate))
      if (shown !== undefined) {
        // Not sent: out of the conversation, back in the box
        removeOutgoing(shown)
        const id = latest.current.paneId
        restoreChatAttachments(id, attached)
        restoreChatFiles(id, sentFiles)
        const now = textRef.current
        const back = now ? `${draft}\n\n${now}` : draft
        textRef.current = back
        setText(back)
        saveDraft(id, back)
        setCaret(back.length)
      }
      if (err instanceof AgentRequestError && err.code === 'session_changed') {
        t.refresh()
      }
      if (err instanceof AgentRequestError && err.images?.length) {
        images.markGone(err.images)
      }
    } finally {
      setSending(false)
    }
  }

  // The first message of an agent started from this page that the server
  // could not hand over as its prompt (a shell that cannot read it, images):
  // sent once the agent takes messages, its conversation and no dialog open
  // (its trust dialog first). Taken from the start first, so it never goes
  // twice; put back in the box if it fails.
  const started = agentStart?.starts[paneId]
  const firstDue =
    !readOnly &&
    !!started?.queued &&
    started.kind === session.agentName &&
    !!t.cursor &&
    // An empty conversation: a running one never gets a stale first message
    t.entries.length === 0 &&
    p.loaded &&
    !p.prompt &&
    status !== 'blocked' &&
    !sending
  const sendFirst = async (m: FirstMessage) => {
    setSending(true)
    setNotice(null)
    try {
      await sendAgentMessage(paneId, m.text, t.cursor as string, m.ids, m.at)
      t.refresh()
    } catch (err) {
      setNotice(noticeFor(err, translate))
      const { paneId: id } = latest.current
      // Back in the box: no bubble or working row above it any more
      agentStart?.clearFirst(id)
      restoreChatAttachments(id, m.items ?? [])
      const now = textRef.current
      const back = now ? `${m.draft}\n\n${now}` : m.draft
      textRef.current = back
      setText(back)
      saveDraft(id, back)
      setCaret(back.length)
      if (err instanceof AgentRequestError && err.images?.length) {
        images.markGone(err.images)
      }
      if (err instanceof AgentRequestError && err.code === 'session_changed') {
        t.refresh()
      }
    } finally {
      setSending(false)
    }
  }
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs as it falls due
  useEffect(() => {
    if (!firstDue) return
    const m = agentStart?.takeQueued(paneId)
    if (m) void sendFirst(m)
  }, [firstDue])

  // "Send it": the terminal's draft goes as it is; this message stays in
  // the box, to send once the user wants (the agent queues it meanwhile).
  // Its button shows only with a cursor, and is disabled while sending.
  const terminalDraft = notice?.draft
  const draftCursor = t.cursor
  const sendTerminalDraft = async (draft: string, cursor: string) => {
    setSending(true)
    setNotice(null)
    try {
      await submitAgentDraft(paneId, cursor, draft)
      setNotice({ variant: 'info', text: translate('chat.composer.draftSent') })
      t.refresh()
    } catch (err) {
      setNotice(noticeFor(err, translate))
      if (err instanceof AgentRequestError && err.code === 'session_changed') {
        t.refresh()
      }
    } finally {
      setSending(false)
    }
  }

  // replaceDraft: the user chose to clear the terminal's draft for it
  const send = (replaceDraft = false) => {
    if (!canSend) return
    const m = messageWithImages(
      messageWithFiles(dollar ? closeTrailingSkill(text) : text, files),
      images.ready,
    )
    submit(m.text, false, m.ids, m.at, replaceDraft, files)
  }

  // An image attached goes where the caret is, as its "[Image #n]" token
  // (at the end before the box was ever focused), the caret after it.
  const attachImage = (file: File) => {
    const draft = textRef.current
    const added = latest.current.images.add(file, imageTokensIn(draft))
    if (!added) return
    const box = boxRef.current
    const [start, end] =
      box && focusedOnce.current
        ? [box.selectionStart, box.selectionEnd]
        : [draft.length, draft.length]
    const next = insertImageToken(draft, start, end, added.n)
    caretAfterPick.current = next
    textRef.current = next.text
    update(next.text)
    setCaret(next.caret)
    return added.done
  }

  const attach = async () => {
    const file = await pickImageFile()
    if (file) await attachImage(file)
  }

  // An image pasted without text is attached; text pasted as usual.
  const onPaste = (e: ClipboardEvent<HTMLTextAreaElement>) => {
    if (!uploadsOn || sending) return
    const file = imageFromClipboard(e.clipboardData)
    if (!file) return
    e.preventDefault()
    attachImage(file)
  }

  // Files dropped on the composer. The desktop app gives their paths, as
  // this server's panes see them: a chip each, the message names them and
  // the agent reads each file where it is. A browser never learns a dropped
  // file's path: its images are attached as a paste would, any other file
  // is refused.
  const dropPaths = (paths: string[], from: DropSource) => {
    // Another machine's panes cannot see this computer's files; the Files
    // tree's are already the server's own
    if (from === 'os' && currentMachine()) {
      setNotice({
        variant: 'warning',
        text: translate('shell.drop.otherMachine'),
      })
      return
    }
    const found: string[] = []
    for (const p of paths) {
      const s = hasControlChar(p)
        ? null
        : from === 'files'
          ? p
          : serverPath(p, mux.caps)
      if (s === null) {
        setNotice({
          variant: 'warning',
          text: translate('shell.drop.unreachable', { path: p }),
        })
        return
      }
      found.push(s)
    }
    if (addChatFiles(paneId, found) > 0)
      setNotice({
        variant: 'warning',
        text: translate('chat.files.tooMany', { max: MAX_CHAT_FILES }),
      })
  }
  const dropFiles = (list: File[]) => {
    const dropped = list.filter((f) => f.type.startsWith('image/'))
    if (dropped.length < list.length)
      setNotice({ variant: 'warning', text: translate('shell.drop.notImage') })
    if (dropped.length && !uploadsOn) {
      showError(translate('dialogs.upload.unavailable'))
      return
    }
    for (const f of dropped) attachImage(f)
  }
  const drop = useFileDrop('chat', {
    enabled: !readOnly && !sending,
    onPaths: dropPaths,
    onFiles: dropFiles,
  })

  // A dropped file's chip opens it in Files: under the pane's folder or a
  // Place, else read only once the agent's transcript names it (a message
  // sent with it); otherwise it says which folder to add.
  const openDroppedFile = mux.caps.files
    ? async (path: string) => {
        let result = await followPathInFiles(paneId, path)
        if (result === 'outside')
          result = await followPathInPlaces(paneId, path)
        if (result === 'opened') {
          showView(FILES_VIEW_ID)
          return
        }
        if (result !== 'outside') {
          const key = FOLLOW_NOTICES[result]
          if (key) setNotice({ variant: 'warning', text: translate(key) })
          return
        }
        const notice = await openOutsideInFiles(paneId, path, { readOnly })
        if (notice === null) showView(FILES_VIEW_ID)
        else
          setNotice({
            variant: 'info',
            text:
              notice === 'chat.view.outside'
                ? translate('chat.files.outside', { dir: dirName(path) })
                : translate(notice),
          })
      }
    : undefined

  // An image removed takes its token out of the text.
  const removeImage = (key: number) => {
    for (const a of images.items) {
      if (a.key === key) update(removeImageToken(textRef.current, a.n))
    }
    images.remove(key)
  }

  // The caret after a pick, set in the commit that writes the picked text:
  // a frame later, typing or a select-all could already have begun, and the
  // caret moved then would split what is typed.
  // A pick that changed nothing renders nothing: the next render (typing
  // elsewhere) finds other text and leaves the caret where it is.
  const caretAfterPick = useRef<{ text: string; caret: number } | null>(null)
  useLayoutEffect(() => {
    const want = caretAfterPick.current
    const box = boxRef.current
    if (!want || !box) return
    caretAfterPick.current = null
    if (box.value === want.text) box.setSelectionRange(want.caret, want.caret)
  })

  // The box was focused once on this page: its selection is where the user
  // left the caret, read when text is put in
  const focusedOnce = useRef(false)
  const agentRef = useRef(session.agentName)
  agentRef.current = session.agentName

  // Puts text in the draft where the caret was (in place of what is
  // selected in the box), or in place of at's text when it is still there,
  // or at the end before the box was ever focused; the caret after it.
  // block: a paragraph of its own after the caret, nothing in the box
  // replaced (an "[Image #n]" there would lose its image), a blank line
  // after it for the answer and the caret there.
  const insertText = (
    text: string,
    at?: { start: number; end: number; was: string },
    block = false,
  ) => {
    const draft = textRef.current
    const box = boxRef.current
    let [start, end] =
      at && draft.slice(at.start, at.end) === at.was
        ? [at.start, at.end]
        : box && focusedOnce.current
          ? [box.selectionStart, box.selectionEnd]
          : [draft.length, draft.length]
    let before = draft.slice(0, start)
    let after = draft.slice(end)
    let add = text
    if (block) {
      start = end
      before = draft.slice(0, end)
      // A blank line before it, and one between the answer and the text after
      if (before && !before.endsWith('\n\n')) {
        add = (before.endsWith('\n') ? '\n' : '\n\n') + add
      }
      add += '\n\n'
      const rest = after.replace(/^\n+/, '')
      after = rest ? `\n\n${rest}` : ''
    }
    const next = { text: before + add + after, caret: start + add.length }
    caretAfterPick.current = next
    textRef.current = next.text
    update(next.text)
    setCaret(next.caret)
  }

  // Puts text after the whole draft, a blank line between them, the caret
  // at the end: nothing the user typed is replaced
  const appendText = (text: string) => {
    const draft = textRef.current
    const sep =
      !draft || draft.endsWith('\n\n')
        ? ''
        : draft.endsWith('\n')
          ? '\n'
          : '\n\n'
    const next = { text: draft + sep + text, caret: 0 }
    next.caret = next.text.length
    caretAfterPick.current = next
    textRef.current = next.text
    update(next.text)
    setCaret(next.caret)
  }

  // The text selected in the conversation, quoted as a paragraph of its own
  // with a line under it for the answer; nothing sent.
  // (The store keeps no selection of only whitespace: never an empty quote.)
  const quote = () => {
    const block = quoteBlock(chatSelection(paneId))
    document.getSelection()?.removeAllRanges()
    setChatSelection(paneId, null)
    insertText(block, undefined, true)
    boxRef.current?.focus()
  }

  // A command picked in the command palette goes in front of the draft, the
  // caret after it, nothing sent; the palette's Show Chat only focuses. A
  // filled template goes where the caret was (or in place of the "/name" it
  // was picked with, or at the end), nothing sent either; a reply the
  // desktop app kept goes after the draft, not sent.
  // biome-ignore lint/correctness/useExhaustiveDependencies: update and the refs read the latest state
  useEffect(() => {
    const take = () => {
      const c = takeDraftInsert(paneId, agentRef.current)
      if (c === undefined) return
      if (isTextInsert(c)) {
        if (c.append) appendText(c.text)
        else insertText(c.text, c.at)
        c.onTaken?.()
      } else if (c) {
        const at = { trigger: c.trigger ?? '/', query: '', start: 0, end: 0 }
        const next = applyPick(textRef.current, at, c)
        caretAfterPick.current = next
        textRef.current = next.text
        update(next.text)
        setCaret(next.caret)
      }
      boxRef.current?.focus()
    }
    take()
    return onDraftInsert(take)
  }, [paneId])

  // A picked command is typed in for its arguments, a picked skill in place
  // of the word being typed; a command that opens an interactive screen or
  // ends the agent is sent right away (after asking).
  const pick = (c: SlashCommand) => {
    // Only called from the open list, which has a query
    if ((c.terminal || c.confirm) && q?.end === text.length && atStart) {
      submit(`/${c.name}`)
      return
    }
    const next = applyPick(text, q as NonNullable<typeof q>, c)
    caretAfterPick.current = next
    update(next.text)
    setCaret(next.caret)
    boxRef.current?.focus()
  }

  // A template picked in the "/" list: its text replaces the "/name" once
  // filled in (Cancel leaves the draft as it is)
  const pickTemplate = (t: PromptTemplate) => {
    const typed = q as NonNullable<typeof q>
    setDismissed(true)
    requestTemplateFill({
      paneId,
      templateId: t.id,
      agent: session.agentName,
      at: {
        start: typed.start,
        end: typed.end,
        was: text.slice(typed.start, typed.end),
      },
    })
  }

  // The suggestion is offered while the box is empty; one the agent cut to
  // fit a narrow pane only shows, as taking it would send its "…"
  const suggestionShown = !!suggestion && text === ''
  const suggestionTaken = suggestionShown && !p.suggestionCut
  const takeSuggestion = () => {
    textRef.current = suggestion
    update(suggestion)
    setCaret(suggestion.length)
    boxRef.current?.focus()
  }

  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (listOpen && listRows > 0 && !e.ctrlKey && !e.metaKey) {
      const n = listRows
      switch (e.key) {
        case 'ArrowDown':
          e.preventDefault()
          setActive(at < 0 ? 0 : (at + 1) % n)
          return
        case 'ArrowUp':
          e.preventDefault()
          setActive(at < 0 ? n - 1 : (at - 1 + n) % n)
          return
        case 'Enter':
        case 'Tab':
          if (e.shiftKey || at < 0) break
          // An Enter that ends a word being composed (IME) picks nothing
          if (e.key === 'Enter' && imeComposing(e)) break
          e.preventDefault()
          if (at < matches.length) pick(matches[at])
          else pickTemplate(templateMatches[at - matches.length])
          return
      }
    }
    // Tab in an empty box takes the agent's suggestion, as in the terminal
    if (
      e.key === 'Tab' &&
      suggestionTaken &&
      !e.shiftKey &&
      !e.ctrlKey &&
      !e.metaKey &&
      !e.altKey
    ) {
      e.preventDefault()
      takeSuggestion()
      return
    }
    if (listShown && e.key === 'Escape') {
      e.preventDefault()
      setDismissed(true)
      return
    }
    // Ctrl/Cmd+Enter sends, or Enter alone when Settings says so
    if (keysSend && isSendKey(e, enterAloneSends)) {
      e.preventDefault()
      send()
    }
  }

  const rows = Math.min(MAX_ROWS, Math.max(1, text.split('\n').length))
  // One live region in every state, the first child of whatever is drawn, so
  // it stays in the page and what appears in it is read out: only the part
  // that changes. A dialog and its warning are one part, drawn again for
  // another dialog (as PromptCard tells them apart: an update of the same one
  // is not read again). The notice is a part of its own, drawn again for
  // another notice.
  const asks = p.prompt
    ? translate('chat.composer.asks', {
        agent,
        title: p.prompt.title || translate('chat.composer.aQuestion'),
      })
    : waiting && translate('chat.prompt.waitingTerminal', { agent })
  const live = (
    <p aria-live="polite" className="sr-only">
      <span key={p.prompt ? promptSig(p.prompt) : 'none'}>
        <span>{asks}</span>
        {sentenceGap}
        <span>
          {p.prompt &&
            mayBePartial(p.prompt) &&
            translate('chat.prompt.partial')}
        </span>
      </span>
      {sentenceGap}
      <span key={`notice${lastNotice.current.n}`}>{notice?.text}</span>
    </p>
  )
  // While a card takes the composer's place, the chip of what still runs
  // stays above it (empty, and so hidden, while nothing runs)
  const runningAbove = chatRunningChip && (
    <div className={`${column} flex px-3 pb-1 empty:hidden`}>
      <ChatRunningChip
        paneId={session.paneId}
        agentName={session.agentName}
        status={status}
      />
    </div>
  )
  // An open dialog takes the composer's place; the draft is kept for after.
  if (p.prompt) {
    return (
      <>
        {live}
        {runningAbove}
        <PromptCard
          // A new dialog (or another tab of one) starts without the last
          // one's notice
          key={`${p.prompt.title}\n${p.prompt.steps?.findIndex((s) => s.current) ?? ''}`}
          paneId={paneId}
          agentName={session.agentName}
          prompt={p.prompt}
          showView={showView}
          onAnswered={() => {
            p.refresh()
            t.refresh()
          }}
          onChanged={(next) => {
            p.show(next)
            if (!next) {
              setNotice({
                variant: 'info',
                text: translate('chat.composer.dialogClosed'),
              })
            }
          }}
        />
      </>
    )
  }
  if (waiting) {
    return (
      <>
        {live}
        {runningAbove}
        <WaitingCard agentName={session.agentName} showView={showView} />
      </>
    )
  }
  const extras = (
    <>
      {uploadsOn && (
        <IconButton
          aria-label={translate('chat.composer.attach')}
          title={translate('chat.composer.attach')}
          disabled={sending || images.full}
          onClick={attach}
        >
          <ImagePlus size={18} aria-hidden="true" />
        </IconButton>
      )}
      {templatesOn && (
        <IconButton
          aria-label={translate('chat.composer.templates')}
          title={translate('chat.composer.templates')}
          aria-haspopup="dialog"
          disabled={sending}
          onClick={() => setPickerOpen(true)}
        >
          <FileText size={18} aria-hidden="true" />
        </IconButton>
      )}
      {/* The Tab key's twin, for a phone keyboard that has none */}
      {suggestionTaken && (
        <IconButton
          aria-label={translate('chat.composer.useSuggestion')}
          title={translate('chat.composer.useSuggestion')}
          // The keyboard stays open: the box keeps its focus
          onPointerDown={(e) => e.preventDefault()}
          onMouseDown={(e) => e.preventDefault()}
          onClick={takeSuggestion}
        >
          <ArrowRightToLine size={18} aria-hidden="true" />
        </IconButton>
      )}
      {quotable && (
        <IconButton
          aria-label={translate('chat.composer.quote')}
          title={translate('chat.composer.quote')}
          disabled={sending}
          // The box keeps its caret: the quote goes where it is
          onPointerDown={(e) => e.preventDefault()}
          onMouseDown={(e) => e.preventDefault()}
          onClick={quote}
        >
          <TextQuote size={18} aria-hidden="true" />
        </IconButton>
      )}
      {/* What still runs (Settings → Appearance → Running work in the
        composer): opens the card above the composer */}
      {chatRunningChip && (
        <ChatRunningChip
          paneId={session.paneId}
          agentName={session.agentName}
          status={status}
        />
      )}
    </>
  )
  const box = (
    <textarea
      ref={boxRef}
      aria-label={translate('chat.composer.messageTo', { agent })}
      aria-describedby={
        [argumentHint && argsId, keysSend && hintId, tooLong && limitId]
          .filter(Boolean)
          .join(' ') || undefined
      }
      aria-autocomplete="list"
      aria-controls={listOpen && listRows > 0 ? listId : undefined}
      aria-activedescendant={
        listOpen && at >= 0 ? slashOptionId(listId, at) : undefined
      }
      value={text}
      rows={rows}
      readOnly={sending}
      aria-busy={sending}
      onChange={onChange}
      onSelect={track}
      onFocus={() => {
        focusedOnce.current = true
      }}
      onKeyDown={onKeyDown}
      onPaste={onPaste}
      placeholder={suggestion || translate('chat.composer.placeholder')}
      className="block w-full min-w-0 resize-none [grid-area:1/1] border-0 bg-transparent px-3 pt-2.5 pb-1 text-[15px] text-fg placeholder:text-fg-subtle focus:outline-hidden"
    />
  )
  // Never for a view-only device (the server refuses it too); no question
  // asked, as Esc in the terminal asks none. A conversation that changed is
  // reloaded, never stopped again by itself.
  const stopShown =
    !readOnly &&
    !!t.cursor &&
    ((status === 'working' && !background) || halt.stopping)
  const stop = async () => {
    setNotice(null)
    // Shown only with a cursor, and disabled while stopping
    const err = await halt.stop(t.cursor as string)
    if (!err) return
    setNotice(stopNoticeFor(err, translate))
    if (err instanceof AgentRequestError && err.code === 'session_changed') {
      t.refresh()
    }
  }
  // Filled red beside Send, so it reads as the button to press while the
  // agent works; Send keeps its place and still queues a message.
  const stopLabel = translate(
    halt.stopping ? 'chat.composer.stopping' : 'chat.composer.stop',
    { agent },
  )
  const stopButton = stopShown && (
    <IconButton
      variant="dangerSolid"
      aria-label={stopLabel}
      title={stopLabel}
      aria-busy={halt.stopping}
      disabled={halt.stopping}
      onClick={() => void stop()}
    >
      <Square size={16} aria-hidden="true" fill="currentColor" />
    </IconButton>
  )
  const sendButton = (
    <IconButton
      aria-label={translate('chat.composer.send')}
      title={translate('chat.composer.send')}
      variant="primary"
      disabled={!canSend}
      onClick={() => send()}
    >
      <SendHorizontal size={18} aria-hidden="true" />
    </IconButton>
  )
  const composer = (
    <div
      {...drop.props}
      className={`shrink-0 pb-safe ${drop.over ? 'file-drop-target-active' : ''}`}
    >
      {/* The column the transcript above has (Settings → Chat width). No band
        of its own across the view: the cards sit on the transcript's background,
        so a narrower column leaves no strip beside them */}
      <div data-chat-column className={column}>
        {notice && (
          <Banner
            variant={notice.variant}
            action={
              <>
                {/* Enter, as C-c, goes only to an idle agent */}
                {terminalDraft && draftCursor && status !== 'working' && (
                  <Button
                    size="sm"
                    disabled={sending}
                    onClick={() =>
                      void sendTerminalDraft(terminalDraft, draftCursor)
                    }
                  >
                    {translate('chat.composer.sendDraft')}
                  </Button>
                )}
                {/* C-c would interrupt a working agent: the server refuses */}
                {notice.replace && status !== 'working' && (
                  <Button
                    size="sm"
                    disabled={!canSend}
                    onClick={() => send(true)}
                  >
                    {translate('chat.composer.replaceDraft')}
                  </Button>
                )}
                {notice.terminal && <OpenTerminalButton showView={showView} />}
              </>
            }
          >
            {notice.text}
          </Banner>
        )}
        <TemplatePicker
          isOpen={pickerOpen}
          onClose={() => setPickerOpen(false)}
          onPick={(t) => {
            picked.current = t.id
            setPickerOpen(false)
          }}
          onManage={
            openSettings &&
            (() => {
              setPickerOpen(false)
              openSettings('templates')
            })
          }
        />
        <ConfirmDialog
          isOpen={confirming !== null}
          title={translate('chat.composer.exitTitle', { agent })}
          confirmLabel={translate('chat.composer.exit')}
          destructive
          onCancel={() => setConfirming(null)}
          onConfirm={() => {
            setConfirming(null)
            // Only open while a message waits
            const c = confirming as NonNullable<typeof confirming>
            submit(c.message, true, [], [], false, c.files)
          }}
        >
          {translate('chat.composer.exitBody')}
        </ConfirmDialog>
        <ShellSendConfirm
          message={confirmingShell?.message ?? null}
          agent={agent}
          onCancel={() => setConfirmingShell(null)}
          onConfirm={() => {
            setConfirmingShell(null)
            // Only open while a message waits
            const c = confirmingShell as NonNullable<typeof confirmingShell>
            submit(c.message, true, [], [], c.replaceDraft, c.files)
          }}
        />
        {listShown && (
          <SlashCommandList
            id={listId}
            trigger={listTrigger}
            commands={matches}
            templates={templateMatches}
            active={at}
            onActive={setActive}
            onPick={pick}
            onPickTemplate={pickTemplate}
          />
        )}
        {tooLong && (
          <p id={limitId} className="px-3 pt-2 text-[12px] text-danger">
            {translate('chat.composer.size', {
              used: Math.ceil(bytes / 1024),
              max: MAX_MESSAGE_BYTES / 1024,
            })}
          </p>
        )}
        <ChatAttachments
          items={images.items}
          onRemove={removeImage}
          disabled={sending}
        />
        <ChatFileChips
          items={files}
          onOpen={openDroppedFile && ((path) => void openDroppedFile(path))}
          onRemove={(key) => removeChatFile(paneId, key)}
          disabled={sending}
        />
        {/* One card: the box over a row of its buttons, so the text keeps the
          whole width and the buttons stay at the bottom as it grows. The card
          draws the box's focus ring; a tap on its empty space focuses the box (a pointer shortcut
          only: the box and every button are reachable by keyboard). */}
        <div
          onPointerDown={(e) => {
            if ((e.target as Element).closest('button, textarea')) return
            e.preventDefault()
            boxRef.current?.focus()
          }}
          className="m-2 flex cursor-text flex-col rounded-panel border border-border-strong bg-surface-raised focus-within:border-accent has-[textarea:focus-visible]:outline-2 has-[textarea:focus-visible]:outline-accent ui-terminal:bg-bg"
        >
          {/* The hint lies over the box, after the text it mirrors: both fill
            one grid cell, so the box grows with a hint of several lines */}
          <div className="grid grid-cols-1">
            {box}
            {argumentHint && (
              <div className="pointer-events-none min-w-0 px-3 pt-2.5 pb-1 text-[15px] text-fg-subtle [grid-area:1/1]">
                <p className="line-clamp-6 whitespace-pre-wrap break-words">
                  <span aria-hidden="true" className="invisible">
                    {text}
                  </span>
                  <span id={argsId}>{visibleUnsafe(argumentHint)}</span>
                </p>
              </div>
            )}
          </div>
          <div
            data-testid="composer-actions"
            className="flex items-center gap-1 px-1 pb-1"
          >
            {extras}
            <div className="ml-auto flex min-w-0 items-center gap-2">
              {keysSend && (
                <span
                  id={hintId}
                  className="min-w-0 truncate text-[12px] text-fg-subtle"
                >
                  {translate(
                    suggestionTaken
                      ? 'chat.composer.hintSuggestion'
                      : enterAloneSends
                        ? 'chat.composer.hintEnter'
                        : 'chat.composer.hint',
                  )}
                </span>
              )}
              {stopButton}
              {sendButton}
            </div>
          </div>
        </div>
      </div>
    </div>
  )
  return (
    <>
      {live}
      {composer}
    </>
  )
}
