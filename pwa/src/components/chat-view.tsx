import { ArrowDown, History } from 'lucide-react'
import {
  type CSSProperties,
  type ReactNode,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { shellChatOffered, type ViewProps } from '../app-views'
import {
  agentLabel,
  chatAgent,
  chatInputAgent,
  queueShownAgent,
  subagentAgent,
} from '../chat-agents'
import { useAgentPrompt } from '../hooks/use-agent-prompt'
import { useAgentTranscript } from '../hooks/use-agent-transcript'
import { useChatColumn } from '../hooks/use-chat-column'
import { useChatCommands } from '../hooks/use-chat-commands'
import { useChatFind } from '../hooks/use-chat-find'
import { useDomSelection } from '../hooks/use-dom-selection'
import {
  FOLLOW_NOTICES,
  followPathInFiles,
  openOutsideInFiles,
} from '../hooks/use-files'
import { useHiddenScroll } from '../hooks/use-hidden-scroll'
import { useOrchestrators } from '../hooks/use-jobs'
import type {
  ResumeWhere,
  StartAgentKind,
  SubagentNode,
} from '../hooks/use-mux-api'
import { useNewKeys } from '../hooks/use-new-keys'
import { useResumeSession } from '../hooks/use-resume-session'
import { useSettings } from '../hooks/use-settings'
import { startUnderWay } from '../hooks/use-start-agent'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import { toAgentStatus } from '../types/session'
import { agentModesOf } from '../utils/agent-modes'
import { canResumeHere, canStartAgent, paneCommand } from '../utils/agent-start'
import { entriesAfter } from '../utils/chat-find'
import {
  matchOutgoing,
  removeOutgoing,
  useOutgoing,
} from '../utils/chat-outgoing'
import { selectionText } from '../utils/chat-quote'
import { setChatSelection } from '../utils/chat-selection'
import type { LineMark } from '../utils/file-position'
import {
  rememberPrompt,
  shellChatMode,
  shellRunsGeneration,
} from '../utils/shell-chat'
import { isShell } from '../utils/shells'
import { tabName } from '../utils/tab-auto-name'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { FILES_VIEW_ID } from '../view-ids'
import { AgentStatusBadge } from './agent-status-badge'
import {
  ChatActivity,
  ChatActivityRow,
  ChatBackground,
} from './chat-activity-row'
import { ChatAsks } from './chat-asks'
import { ChatFileLinkContext } from './chat-file-link'
import { ChatFindBar, ChatFindButton, ChatFound } from './chat-find-bar'
import { ChatImageViewer } from './chat-image-viewer'
import { ChatCommandsContext, ChatMarkdownContext } from './chat-message'
import { ChatOutgoing } from './chat-outgoing'
import { ChatPendingFirst } from './chat-pending-first'
import { ChatQueued } from './chat-queued'
import { ChatRunningCard } from './chat-running'
import { ChatSubagents } from './chat-subagents'
import { keepRun, keepRunAt, type RunMode, useFoundRun } from './chat-tool-run'
import { ChatTranscriptList, useChatMarkdown } from './chat-transcript-list'
import {
  ChatTurnRail,
  entryElement,
  RAIL_MIN_TURNS,
  type RailTurn,
  railTurns,
} from './chat-turn-rail'
import { ChatWriting } from './chat-writing'
import { OpenTerminalButton } from './open-terminal-button'
import { OrchestratorChip, orchestratorSummary } from './orchestrator-icon'
import { PromptCard } from './prompt-card'
import { RecentSessions } from './recent-sessions'
import {
  runShellCommand,
  ShellChat,
  typeInPane,
  useShellRuns,
} from './shell-chat'
import { runSimpleCommand, SimpleShellChat } from './shell-chat-simple'
import { StartComposer } from './start-composer'
import {
  type SubagentTarget,
  SubagentTranscriptSheet,
} from './subagent-transcript-sheet'
import { Button, IconButton } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'

// Entries rendered at once; scrolling to the top shows more.
export const RENDER_WINDOW = 150
// Within this many pixels of the bottom, the list follows new entries.
const STICK_DISTANCE = 48
const nearBottom = (el: HTMLElement) =>
  el.scrollHeight - el.scrollTop - el.clientHeight < STICK_DISTANCE
// Room left above a message the rail jumped to
const JUMP_MARGIN = 12

// Where the reader was in each conversation left on screen, by pane and
// session: switching tabs or views and coming back finds it there again.
interface ChatPlace {
  shown: number
  atBottom: boolean
  unseen: boolean
  top: number
  lastId?: string
  runModes: Record<string, RunMode>
  held: Set<string>
  tails: Map<string, string>
}
const MAX_PLACES = 100
const places = new Map<string, ChatPlace>()

export function resetChatPlaces() {
  places.clear()
}

function keepPlace(key: string, place: ChatPlace) {
  places.delete(key) // re-inserted last: the oldest goes first
  places.set(key, place)
  if (places.size > MAX_PLACES) {
    places.delete(places.keys().next().value as string)
  }
}
// How far below the top of the list an element is
function offsetIn(list: Element, el: Element) {
  return el.getBoundingClientRect().top - list.getBoundingClientRect().top
}

// The first entry of the list still on screen, and where
function firstOnScreen(list: Element) {
  const content = list.firstElementChild as Element
  for (const entry of content.children) {
    const top = offsetIn(list, entry)
    if (top + entry.getBoundingClientRect().height > 0) return { entry, top }
  }
  return null
}

export function ChatView(props: ViewProps) {
  if (!props.session.hasAgent) {
    // Commands run from here keep their Chat while one runs
    if (props.chatHeld && !shellChatOffered(props)) {
      return <HeldChat {...props} />
    }
    return <NoAgentChat {...props} />
  }
  return <AgentChat {...props} />
}

// The Chat held while the snapshot catches up with an agent's start or exit
// (useChatHold): no start composer, no "no agent" yet. A start names the
// agent the pane runs when its command is one (a Claude Code installed
// through npm runs as node); an exit, whose command may still read as the
// agent, gets the neutral line.
function HeldChat({ session, chatHeld, agentStart, showView }: ViewProps) {
  const { t } = useT()
  const command = paneCommand(session)
  const record = agentStart?.starts[session.paneId ?? '']
  if (chatHeld === 'starting' && record?.first !== undefined) {
    return <ChatPendingFirst record={record} showView={showView} />
  }
  return (
    <Centered>
      <p role="status">
        {chatHeld === 'starting' && chatAgent(command)
          ? t('chat.view.starting', { agent: agentLabel(command) })
          : t('chat.view.switching')}
      </p>
    </Centered>
  )
}

// What Chat says when a command was not run
const RUN_REFUSAL = {
  pending: 'chat.shell.inputPending',
  failed: 'chat.shell.notSent',
  unknown: 'chat.shell.unknown',
  tooLong: 'chat.shell.tooLong',
  dash: 'chat.shell.dash',
} as const

// What Chat says when the simple mode did not type a command
const SIMPLE_REFUSAL = {
  secret: 'chat.shell.secret',
  multiline: 'chat.shell.multiline',
  tooLong: 'chat.shell.tooLong',
  failed: 'chat.shell.notSent',
  unknown: 'chat.shell.unknown',
} as const

// A pane with no agent (yet): start one, follow the start, or say there is
// none.
function NoAgentChat(props: ViewProps) {
  const { mux, session, showView, agentStart, readOnly, isMobile } = props
  const { t } = useT()
  const paneId = session.paneId ?? ''
  const record = agentStart?.starts[paneId]
  const runs = useShellRuns(paneId)
  // Commands from Chat: typed into the pane through the server, read back
  // from its text (a full client only, a backend that reads it), strict on
  // tmux and simple on Herdr and herdr-core (shellChatMode). Off by default
  // (Settings → Chat → Run commands from Chat)
  const mode = shellChatMode(mux.backend, paneId)
  const shellOn =
    !!props.shellChat &&
    !readOnly &&
    !!mux.caps.paneText &&
    paneId !== '' &&
    mode !== null
  const simple = shellOn && mode === 'simple'
  const type = (data: string) => typeInPane(paneId, data)
  const idle = canStartAgent(mux, session) || isShell(paneCommand(session))
  // A command line Chat does not know as empty, shown to the user to say
  // whether it is: answer resolves with their choice
  const [ask, setAsk] = useState<{
    line: string
    answer: (empty: boolean) => void
  } | null>(null)
  const askRef = useRef(ask)
  askRef.current = ask
  // Another pane shown (or Chat closed): the question was about the one
  // left, so it ends unanswered there, nothing typed
  // biome-ignore lint/correctness/useExhaustiveDependencies: ends on a pane change
  useEffect(() => () => askRef.current?.answer(false), [paneId])
  const askEmpty = (line: string) =>
    new Promise<boolean>((resolve) => {
      setAsk({
        line,
        answer: (empty) => {
          setAsk(null)
          resolve(empty)
        },
      })
    })
  const runSimple = async (command: string, typed?: () => void) => {
    const refused = await runSimpleCommand(paneId, command, typed)
    return refused === null ? null : t(SIMPLE_REFUSAL[refused])
  }
  const runCommand = simple
    ? runSimple
    : shellOn
      ? async (command: string) => {
          let result = await runShellCommand(paneId, command)
          if (result !== null && typeof result === 'object') {
            // Only the user, looking at it, can say it holds nothing typed
            const { confirm: line } = result
            const gen = shellRunsGeneration()
            if (!(await askEmpty(line))) return t('chat.shell.inputPending')
            // The device cleared meanwhile: the answer is not kept, nothing typed
            if (gen !== shellRunsGeneration())
              return t('chat.shell.inputPending')
            rememberPrompt(paneId, line)
            // Only at that very line
            result = await runShellCommand(paneId, command, line)
            // The line changed since it was shown: not typed, asked again
            if (result !== null && typeof result === 'object') {
              return t('chat.shell.inputPending')
            }
          }
          if (result === null) return null
          return t(RUN_REFUSAL[result])
        }
      : undefined
  // A start with its first message: the bubble and the working row at once
  if (record?.first !== undefined && startUnderWay(record)) {
    return <ChatPendingFirst record={record} showView={showView} />
  }
  // A start whose first message is no longer shown apart (its conversation
  // showed, clearFirst) while the snapshot has not shown its agent yet
  if (startUnderWay(record) && record) {
    return (
      <Centered>
        <p role="status">
          {t('chat.view.starting', { agent: agentLabel(record.kind) })}
        </p>
      </Centered>
    )
  }
  const kinds: StartAgentKind[] = mux.caps.agentStartCodex
    ? ['claude', 'codex', 'opencode']
    : ['claude', 'opencode']
  const startable = !!agentStart && !readOnly && canStartAgent(mux, session)
  // Commands can be sent: in the simple mode whatever runs in the pane (a
  // keyboard types there too), else only at the shell
  const commands = !!runCommand && (idle || simple)
  // An agent to start, or only commands where none can be started here
  const composer = (compact: boolean, fill = false) =>
    startable || commands ? (
      <StartComposer
        // Its own per pane: its choice and draft never go with another
        // pane's commands
        key={paneId}
        paneId={paneId}
        kinds={startable ? kinds : []}
        record={record}
        uploads={!!mux.caps.uploads}
        isMobile={isMobile}
        modes={agentModesOf(mux.caps)}
        onStart={
          agentStart
            ? (kind, message, choice) =>
                agentStart.start(paneId, kind, message, choice)
            : noStart
        }
        onRunCommand={runCommand}
        shellNote={simple ? t('chat.shell.simpleNote') : undefined}
        compact={compact}
        fill={fill}
      />
    ) : null
  const askDialog = (
    <ConfirmDialog
      isOpen={ask !== null}
      title={t('chat.shell.confirmTitle')}
      confirmLabel={t('chat.shell.confirmEmpty')}
      // The user stops and reads the line: Enter never confirms it
      defaultAction="cancel"
      onConfirm={() => ask?.answer(true)}
      onCancel={() => ask?.answer(false)}
    >
      <p>{t('chat.shell.confirmBody')}</p>
      <pre className="mt-2 whitespace-pre-wrap break-all rounded-panel bg-surface-raised p-2 font-mono text-[12px]">
        {ask?.line}
      </pre>
    </ConfirmDialog>
  )
  if (simple && runs.length > 0) {
    return (
      <SimpleShellChat
        {...props}
        paneId={paneId}
        composer={composer(true, true)}
      />
    )
  }
  if (shellOn && runs.length > 0) {
    return (
      <ShellChat
        {...props}
        paneId={paneId}
        idle={idle}
        type={type}
        composer={
          <>
            {composer(true)}
            {askDialog}
          </>
        }
      />
    )
  }
  if (startable || commands) {
    return (
      <Centered below={<Recent {...props} />}>
        {composer(false)}
        {askDialog}
      </Centered>
    )
  }
  return (
    <Centered below={<Recent {...props} />}>
      <p>{t('chat.view.noAgent')}</p>
      <OpenTerminalButton showView={showView} />
    </Centered>
  )
}

// No agent can be started from this composer: it offers only commands, so
// StartComposer never calls it
/* v8 ignore next */
const noStart = () => Promise.resolve(false)

// The latest sessions of the pane's folder, to resume: in the pane itself
// when it is an idle shell, else in a new tab.
function Recent({
  mux,
  session,
  readOnly,
  notify,
  openHistory,
  onSessionResumed,
}: ViewProps) {
  const paneId = session.paneId
  const { pending, resume } = useResumeSession({
    notify,
    onResumed: (result, where) => onSessionResumed?.(result, where),
    modes: agentModesOf(mux.caps),
  })
  if (!paneId || !openHistory || !mux.caps.files) return null
  const where: ResumeWhere | undefined =
    readOnly || !mux.caps.tasks
      ? undefined
      : canResumeHere(mux, session)
        ? 'here'
        : 'tab'
  return (
    <RecentSessions
      paneId={paneId}
      where={where}
      pending={pending}
      onResume={(s, w) => resume(paneId, s, w)}
      onOpen={(s) => openHistory(paneId, s)}
      modes={agentModesOf(mux.caps)}
    />
  )
}

function AgentChat({
  mux,
  session,
  showView,
  readOnly,
  agentStart,
  notify,
  isMobile,
  clockOffset,
  openHistory,
  hiddenGroupIds,
  openOrchestratorPlan,
}: ViewProps) {
  const t = useAgentTranscript(session.paneId)
  // Whether this pane's agent had a session on screen: kept across the
  // no-session read that clears t.sessionId, dropped on another pane
  const [hadSession, setHadSession] = useState({
    pane: session.paneId,
    had: false,
  })
  if (hadSession.pane !== session.paneId || (t.sessionId && !hadSession.had)) {
    setHadSession({ pane: session.paneId, had: !!t.sessionId })
  }
  const sessionShown = hadSession.pane === session.paneId && hadSession.had
  const commands = useChatCommands(session.paneId, session.agentName)
  const { t: translate } = useT()
  // Settings → Appearance → Running work in the composer: what runs beside
  // the conversation in the composer's chip and the card it opens, instead
  // of the list's last row and the subagents' strip
  const { chatRunningChip: runningChip, chatLayout } = useSettings().settings
  // A message that came in after the conversation showed fades in: not its
  // history, nor older messages loaded above it (before the first one known)
  const isNew = useNewKeys(
    t.entries.map((e) => e.id),
    session.paneId,
  )
  const firstKnown = t.entries.findIndex((e) => !isNew(e.id))
  // The messages just sent from the composer: drawn at once, each until the
  // transcript has it. The transcript's message that takes one's place does
  // not fade in again.
  const outgoing = useOutgoing(session.paneId)
  const sent = useMemo(
    () => matchOutgoing(outgoing, t.entries),
    [outgoing, t.entries],
  )
  const tookPlace = useRef({ pane: session.paneId, ids: new Set<string>() })
  if (tookPlace.current.pane !== session.paneId) {
    tookPlace.current = { pane: session.paneId, ids: new Set() }
  }
  for (const id of sent.shownAs) tookPlace.current.ids.add(id)
  useEffect(() => {
    for (const o of sent.arrived) removeOutgoing(o.key)
  }, [sent.arrived])
  const queueShown = queueShownAgent(session.agentName)
  const sentHere = sent.waiting.filter(
    (o) => o.state !== 'queued' || !queueShown,
  )
  const sentQueued = queueShown
    ? sent.waiting.filter((o) => o.state === 'queued')
    : []
  const status = toAgentStatus(t.status)
  // View-only has no composer: the dialog is shown here, without buttons.
  // An agent without input has no dialog reader on the server. One with no
  // session yet can only show its trust dialog at start. A full client reads
  // it too, for the questions above the composer, which wait while a dialog
  // is open. One poll shared with the composer, at its pace.
  const noSession = t.error === 'no-session' && t.entries.length === 0
  const p = useAgentPrompt(
    chatInputAgent(session.agentName) ? session.paneId : undefined,
    status,
  )
  const agent = agentLabel(session.agentName)
  // The first message this agent was started with from this page, shown
  // apart until its conversation shows it
  const started = agentStart?.starts[session.paneId ?? '']
  const pendingFirst =
    started?.first !== undefined && started.kind === session.agentName
      ? started
      : undefined
  const conversationShown = t.entries.length > 0
  const clearFirst = agentStart?.clearFirst
  useEffect(() => {
    if (conversationShown && pendingFirst && session.paneId) {
      clearFirst?.(session.paneId)
    }
  }, [conversationShown, pendingFirst, session.paneId, clearFirst])
  const listRef = useRef<HTMLDivElement>(null)
  const column = useChatColumn()
  // Off by default: no preview, and the prompt reads ask for none
  const { chatWritingPreview } = useSettings().settings
  // Text selected in the conversation, for a template's {{selection}} and
  // the composer's Quote button (kept as shown, until quoted or touched
  // again)
  // (called only with a pane, inside the list)
  useDomSelection(listRef, session.paneId, 'chat.fill.from.chat', (range) =>
    setChatSelection(
      session.paneId as string,
      selectionText(range, listRef.current as HTMLElement),
    ),
  )
  // The pane left (another one, the view closed) forgets its selection
  useEffect(() => {
    const id = session.paneId
    return () => {
      if (id) setChatSelection(id, null)
    }
  }, [session.paneId])
  const contentRef = useRef<HTMLDivElement>(null)
  // The first entry on screen while reading above the bottom, and how far
  // below the list's top it was
  const readingRef = useRef<{ entry: Element; top: number } | null>(null)
  const markdown = useChatMarkdown(listRef, notify)
  const paneId = session.paneId ?? ''
  // The subagent whose conversation is open: held here, so it stays open
  // when the last running one ends and the strip it was opened from goes
  const [subagent, setSubagent] = useState<SubagentTarget>()
  const openSubagent = useCallback(
    (node: SubagentNode) => setSubagent({ paneId, node }),
    [paneId],
  )
  // A path the agent wrote, opened in the Files view; none without one
  const openFile = useMemo(
    () =>
      mux.caps.files && paneId
        ? async (path: string, line?: number, marks?: LineMark[]) => {
            const result = await followPathInFiles(paneId, path, line, marks)
            if (result === 'opened') showView(FILES_VIEW_ID)
            else if (result === 'outside') {
              const notice = await openOutsideInFiles(paneId, path, {
                readOnly,
              })
              if (notice) notify(translate(notice))
              else showView(FILES_VIEW_ID)
            } else if (FOLLOW_NOTICES[result])
              notify(translate(FOLLOW_NOTICES[result]))
          }
        : undefined,
    [mux.caps.files, paneId, showView, notify, translate, readOnly],
  )
  const [shown, setShown] = useState(RENDER_WINDOW)
  const [atBottom, setAtBottom] = useState(true)
  const atBottomRef = useRef(true)
  atBottomRef.current = atBottom
  const [unseen, setUnseen] = useState(false)
  const lastId = t.entries[t.entries.length - 1]?.id
  // What the reader opened or folded of each run, and the runs that were
  // live on screen, by entry id
  const [runModes, setRunModes] = useState<Record<string, RunMode>>({})
  const heldRef = useRef(new Set<string>())
  const tailsRef = useRef(new Map<string, string>())

  // Where the list was before older entries were put above it, so the entry
  // being read stays in place. fromServer: waiting for loadOlder's entries.
  const anchorRef = useRef<{
    height: number
    top: number
    length: number
    fromServer: boolean
  } | null>(null)

  // The reader's place as of the last commit, and the scroll position the
  // list last reported: kept when the conversation is left
  const placeRef = useRef<ChatPlace | null>(null)
  const topRef = useRef(0)
  // A place to scroll back to once the list shows the window it was in
  const [restore, setRestore] = useState<{ top: number } | null>(null)
  // The list's own scrolls wait for a hidden page to show: a scroll there
  // would keep the list in memory after it is left
  const scrollList = useHiddenScroll(listRef, (el) => {
    readingRef.current = atBottomRef.current ? null : firstOnScreen(el)
  })
  const placeKey = t.sessionId ? `${paneId}\n${t.sessionId}` : undefined

  // Another conversation (another tab, or this one shown again) opens where
  // it was left, a new one at its end. Runs before the effect below, so that
  // one already follows the last entry of a conversation left at its end.
  // biome-ignore lint/correctness/useExhaustiveDependencies: reset on conversation change only
  useLayoutEffect(() => {
    const p = placeKey ? places.get(placeKey) : undefined
    setShown(p?.shown ?? RENDER_WINDOW)
    setAtBottom(p?.atBottom ?? true)
    // Entries that came in while away are news to a reader above them
    setUnseen(!!p && !p.atBottom && (p.unseen || p.lastId !== lastId))
    setRunModes(p?.runModes ?? {})
    heldRef.current = p?.held ?? new Set()
    tailsRef.current = p?.tails ?? new Map()
    atBottomRef.current = p?.atBottom ?? true
    anchorRef.current = null
    readingRef.current = null
    topRef.current = p?.top ?? 0
    setRestore(p && !p.atBottom ? { top: p.top } : null)
    return () => {
      if (placeKey && placeRef.current) {
        keepPlace(placeKey, { ...placeRef.current, top: topRef.current })
      }
    }
  }, [placeKey])

  // Declared after the effect above: its cleanup still reads the place of
  // the conversation being left.
  useLayoutEffect(() => {
    placeRef.current = {
      shown,
      atBottom,
      unseen,
      top: 0,
      lastId,
      runModes,
      held: heldRef.current,
      tails: tailsRef.current,
    }
  })

  // Back where the reader was, once the restored window is drawn (and the
  // list is, for a conversation still loading)
  // biome-ignore lint/correctness/useExhaustiveDependencies: the list mounts once loaded
  useLayoutEffect(() => {
    const el = listRef.current
    if (!restore || !el) return
    scrollList(el, restore.top)
    readingRef.current = firstOnScreen(el)
    setRestore(null)
  }, [restore, t.loaded])

  // New entries: follow them at the bottom, else offer a jump (one that came
  // in while away is the effect above's).
  // null: none followed yet, so a restored place offers no jump on mount
  const followedRef = useRef<string | undefined | null>(null)
  useLayoutEffect(() => {
    const el = listRef.current
    const same = followedRef.current === placeKey
    followedRef.current = placeKey
    if (!el || !lastId) return
    if (atBottomRef.current) scrollList(el, el.scrollHeight)
    else if (same) setUnseen(true)
  }, [lastId, placeKey, scrollList])

  // A message just sent: the conversation goes to its end to show it, from
  // wherever the reader was
  const lastSent = outgoing[outgoing.length - 1]?.key
  useLayoutEffect(() => {
    const el = listRef.current
    if (!el || lastSent === undefined) return
    scrollList(el, el.scrollHeight)
    setAtBottom(true)
    setUnseen(false)
  }, [lastSent, scrollList])

  // Older entries above: show the ones loadOlder brought, then put the
  // scroll position back by the height they added.
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs when the list grows or loading ends
  useLayoutEffect(() => {
    const a = anchorRef.current
    const el = listRef.current
    if (!a || !el) return
    if (a.fromServer) {
      if (t.entries.length > a.length) {
        a.fromServer = false
        setShown((n) => n + t.entries.length - a.length)
      } else if (!t.loadingOlder) {
        anchorRef.current = null // nothing came back
      }
      return
    }
    scrollList(el, a.top + el.scrollHeight - a.height)
    anchorRef.current = null
  }, [shown, t.entries.length, t.loadingOlder])

  // The list gets shorter when a notice or a taller composer appears under
  // it, its content taller when a diagram or highlighted code arrives late:
  // one that was at the bottom stays there, else the entry being read stays
  // in place (a browser without scroll anchoring would move it).
  // biome-ignore lint/correctness/useExhaustiveDependencies: the list mounts once loaded
  useEffect(() => {
    const el = listRef.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(() => {
      if (atBottomRef.current) {
        scrollList(el, el.scrollHeight)
        return
      }
      const r = readingRef.current
      if (r?.entry.isConnected) {
        scrollList(el, el.scrollTop + offsetIn(el, r.entry) - r.top)
      }
    })
    ro.observe(el)
    ro.observe(contentRef.current as HTMLDivElement)
    return () => ro.disconnect()
  }, [t.loaded, t.error])

  const onScroll = () => {
    const el = listRef.current
    /* v8 ignore next */
    if (!el) return
    const bottom = nearBottom(el)
    topRef.current = el.scrollTop
    setAtBottom(bottom)
    if (bottom) setUnseen(false)
    readingRef.current = bottom ? null : firstOnScreen(el)
    if (el.scrollTop === 0) showEarlier()
  }

  const jumpToBottom = () => {
    const el = listRef.current
    /* v8 ignore next */
    if (!el) return
    el.scrollTop = el.scrollHeight
    setAtBottom(true)
    setUnseen(false)
  }

  const hidden = Math.max(0, t.entries.length - shown)
  const showEarlier = () => {
    const el = listRef.current
    if (anchorRef.current || (hidden === 0 && !t.before) || !el) return
    anchorRef.current = {
      height: el.scrollHeight,
      top: el.scrollTop,
      length: t.entries.length,
      fromServer: hidden === 0,
    }
    if (hidden > 0) setShown((n) => n + RENDER_WINDOW)
    else loadOlder()
  }

  const { loadOlder } = t
  const loadForFind = useCallback(() => {
    // Those it brings stay out of the page, which then does not move
    setShown((n) => Math.min(n, t.entries.length))
    loadOlder()
  }, [t.entries.length, loadOlder])
  // One that comes in takes none away from a reader above the end, who may be
  // at the first one drawn, nor while fewer than the usual are drawn
  const [end, setEnd] = useState(lastId)
  if (end !== lastId) {
    setEnd(lastId)
    const added = entriesAfter(t.entries, end)
    setShown((n) =>
      added !== undefined && !atBottom
        ? n + added
        : Math.max(n, Math.min(RENDER_WINDOW, n + (added ?? RENDER_WINDOW))),
    )
  }
  // Find draws a message not drawn yet, and leaves the end of the list for
  // it, as a reader scrolling up does
  const find = useChatFind({
    listRef,
    of: placeKey,
    entries: t.entries,
    hidden,
    draw: (from) => setShown(t.entries.length - from),
    hasOlder: !!t.before,
    loadingOlder: t.loadingOlder,
    loadOlder: loadForFind,
    onMoved: () => {
      const el = listRef.current as HTMLElement
      atBottomRef.current = nearBottom(el)
      onScroll()
    },
  })

  const foundRun = useFoundRun(t.entries, find.foundTool)

  // The rail's ticks: pressing one brings that message to the top of the
  // list, drawing the entries from it on first when it is not drawn yet
  const turns = useMemo(() => railTurns(t.entries), [t.entries])
  const jumpRef = useRef<string | null>(null)
  const scrollToEntry = (id: string) => {
    const el = listRef.current
    const target = el && entryElement(el, id)
    if (!el || !target) return
    el.scrollTop += offsetIn(el, target) - JUMP_MARGIN
  }
  const jumpToTurn = (turn: RailTurn) => {
    if (turn.index < hidden) {
      jumpRef.current = turn.id
      setShown(t.entries.length - turn.index)
    } else scrollToEntry(turn.id)
  }
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs once the message pressed is drawn
  useLayoutEffect(() => {
    const id = jumpRef.current
    if (!id) return
    jumpRef.current = null
    scrollToEntry(id)
  }, [shown])

  // View-only: the dialog without buttons, as no composer shows it
  const viewCard = readOnly && p.prompt && (
    <PromptCard
      readOnly
      paneId={session.paneId ?? ''}
      agentName={session.agentName}
      prompt={p.prompt}
      showView={showView}
      onAnswered={p.refresh}
      onChanged={p.show}
    />
  )
  // The agent asks at start (its trust dialog): the composer under the view
  // shows the card with its buttons; view-only has none, so it is shown
  // here. Either way, not "no session", and no working row over it.
  const trustAsked = noSession && p.prompt?.kind === 'trust'
  if (
    pendingFirst &&
    t.entries.length === 0 &&
    (!t.loaded || !t.error || noSession)
  ) {
    if (!trustAsked) {
      return <ChatPendingFirst record={pendingFirst} showView={showView} />
    }
    if (!readOnly) {
      return (
        <ChatPendingFirst
          record={pendingFirst}
          working={false}
          showView={showView}
        />
      )
    }
  }
  if (!t.loaded) {
    return <Centered>{translate('chat.view.loading')}</Centered>
  }
  // A session that showed and is gone while the snapshot still has the
  // agent: it is quitting (/exit ends the session before the process), not
  // starting. Its own line, with the terminal in reach should it stay.
  if (t.error === 'no-session' && sessionShown) {
    return (
      <Centered>
        <p role="status">{translate('chat.view.switching')}</p>
        <OpenTerminalButton showView={showView} />
      </Centered>
    )
  }
  if (trustAsked) {
    if (!readOnly) return <div className="h-full" />
    return <div className="flex h-full flex-col justify-end">{viewCard}</div>
  }
  if (t.error && t.entries.length === 0) {
    return (
      <Centered>
        <p>
          {t.error === 'no-session'
            ? translate('chat.view.noSession', { agent })
            : translate('chat.view.readFailed')}
        </p>
        <OpenTerminalButton showView={showView} />
      </Centered>
    )
  }

  const visible = t.entries.slice(hidden)
  const runs = foundRun({
    modes: runModes,
    held: heldRef.current,
    tails: tailsRef.current,
    follow: atBottom,
    clockOffset: clockOffset ?? 0,
    setMode: (ids, mode) =>
      setRunModes((m) => ({
        ...m,
        ...Object.fromEntries(ids.map((id) => [id, mode])),
      })),
    keep: (id) => setRunModes((m) => keepRun(m, id)),
  })
  // A call left without a result (an interrupted one) keeps nothing open
  // once the agent says it is done.
  const settled = status === 'idle' || status === 'done'
  // A split tab names the pane too, and so does a one-pane tab whose pane
  // the user named.
  const shownPane = session.panes?.find((p) => p.id === session.paneId)
  const paneLabel =
    session.panes && session.panes.length > 1
      ? shownPane?.label
      : shownPane?.name
  return (
    <div data-chat-view="" className="relative flex h-full flex-col">
      <header className="@container flex shrink-0 items-center gap-2 border-b border-border px-3 py-1 text-[12px]">
        <AgentStatusBadge status={status} />
        <span className="flex min-w-0 flex-1 items-center gap-2">
          <span className="min-w-0 truncate font-medium">
            {/* The session's tab names it on a desktop; a phone has no tabs */}
            {[agent, isMobile ? tabName(session) : undefined, paneLabel]
              .filter((part): part is string => !!part)
              .map((part) => visibleUnsafe(part))
              .join(' · ')}
          </span>
          {paneId && (
            <ChatOrchestratorChip
              paneId={paneId}
              hidden={hiddenGroupIds}
              onOpen={openOrchestratorPlan}
            />
          )}
        </span>
        {t.error && (
          <span className="text-warning">
            {translate('chat.view.reconnecting')}
          </span>
        )}
        <ChatFindButton find={find} />
        {openHistory && mux.caps.files && paneId && (
          <IconButton
            size="sm"
            aria-label={translate('chat.history.title')}
            title={translate('chat.history.title')}
            onClick={() => openHistory(paneId)}
          >
            <History size={14} aria-hidden="true" />
          </IconButton>
        )}
      </header>
      <ChatFindBar find={find} />
      {/* The jump to the end sits on the list's bottom edge, above the
          subagents and questions under it */}
      <div className="relative flex min-h-0 flex-1 flex-col">
        <section
          ref={listRef}
          onScroll={onScroll}
          // A run clicked or focused inside stays open once the agent is done
          onFocusCapture={(e) => keepRunAt(e, runs)}
          onClickCapture={(e) => keepRunAt(e, runs)}
          // A click or tap that leaves nothing selected: the selection kept is
          // not quoted (a right click, a tap on the selected text keep it; a
          // new selection replaces it)
          onClick={() => {
            if (session.paneId && document.getSelection()?.isCollapsed) {
              setChatSelection(session.paneId, null)
            }
          }}
          aria-label={translate('chat.view.conversation')}
          // A scrollbar that takes room takes it on both sides: the column
          // stays centered, in line with the composer's under it
          // The full width leaves the rail no room beside the column: a
          // wide screen gives it some on the left
          className={`min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 py-3 ${column ? '[scrollbar-gutter:stable_both-edges]' : turns.length >= RAIL_MIN_TURNS ? 'md:pl-7' : ''}`}
          data-native-menu
          // Cards or bubbles (chat-cards.css); Classic, the default, adds
          // nothing. The agent's name titles their replies.
          data-chat-layout={chatLayout === 'classic' ? undefined : chatLayout}
          style={
            chatLayout === 'classic'
              ? undefined
              : ({ '--chat-agent': JSON.stringify(agent) } as CSSProperties)
          }
        >
          <ChatFileLinkContext.Provider value={openFile}>
            <ChatImageViewer paneId={paneId} notify={notify}>
              <ChatMarkdownContext.Provider value={markdown}>
                <ChatCommandsContext.Provider value={commands}>
                  <ChatFound find={find}>
                    <div
                      ref={contentRef}
                      data-chat-column
                      className={`space-y-3 ${column}`}
                    >
                      {(hidden > 0 || t.before) && (
                        <div className="flex justify-center">
                          <Button
                            size="sm"
                            variant="ghost"
                            disabled={t.loadingOlder}
                            onClick={showEarlier}
                          >
                            {t.loadingOlder
                              ? translate('chat.view.loadingOlder')
                              : translate('chat.view.showEarlier')}
                          </Button>
                        </div>
                      )}
                      {visible.length === 0 && sent.waiting.length === 0 && (
                        <p className="text-center text-fg-muted">
                          {translate('chat.view.empty')}
                        </p>
                      )}
                      <ChatTranscriptList
                        entries={t.entries}
                        hidden={hidden}
                        runs={runs}
                        working={status === 'working'}
                        waiting={status === 'blocked'}
                        settled={settled}
                        enters={(id, index) =>
                          isNew(id) &&
                          index > firstKnown &&
                          !tookPlace.current.ids.has(id)
                        }
                      />
                      <ChatOutgoing list={sentHere} />
                      {/* The messages waiting in its queue, as the terminal
                        shows them above the working line */}
                      {queueShown && session.paneId && (
                        <ChatQueued
                          paneId={session.paneId}
                          status={status}
                          agent={agent}
                          entries={t.entries}
                          sent={sentQueued}
                        />
                      )}
                      {chatWritingPreview &&
                        status === 'working' &&
                        chatInputAgent(session.agentName) && (
                          <ChatWriting
                            paneId={session.paneId}
                            status={status}
                            agent={agent}
                            entries={t.entries}
                          />
                        )}
                      {status === 'working' ? (
                        <ChatActivity
                          paneId={
                            chatInputAgent(session.agentName)
                              ? session.paneId
                              : undefined
                          }
                          status={status}
                          agent={agent}
                        />
                      ) : sentHere.some((o) => o.state === 'sent') ? (
                        // Sent, the agent not working yet: it starts reading
                        // it, so its working row shows at once
                        <ChatActivityRow activity={null} agent={agent} />
                      ) : (
                        !runningChip &&
                        chatInputAgent(session.agentName) &&
                        session.paneId && (
                          <ChatBackground
                            paneId={session.paneId}
                            status={status}
                          />
                        )
                      )}
                    </div>
                  </ChatFound>
                </ChatCommandsContext.Provider>
              </ChatMarkdownContext.Provider>
            </ChatImageViewer>
          </ChatFileLinkContext.Provider>
        </section>
        <ChatTurnRail turns={turns} listRef={listRef} onJump={jumpToTurn} />
        {unseen ? (
          <div className="pointer-events-none absolute inset-x-0 bottom-3 flex justify-center">
            <Button
              size="sm"
              variant="primary"
              className="pointer-events-auto shadow-md"
              onClick={jumpToBottom}
            >
              <ArrowDown size={14} aria-hidden="true" />
              {translate('chat.view.newMessages')}
            </Button>
          </div>
        ) : (
          // Scrolled up with nothing new: a round button back to the end
          !atBottom && (
            <div className="pointer-events-none absolute inset-x-0 bottom-3 flex justify-center">
              <IconButton
                size="sm"
                variant="secondary"
                className="pointer-events-auto rounded-full! shadow-md"
                aria-label={translate('chat.view.scrollToBottom')}
                title={translate('chat.view.scrollToBottom')}
                onClick={jumpToBottom}
              >
                <ArrowDown size={16} aria-hidden="true" />
              </IconButton>
            </div>
          )
        )}
      </div>
      {/* What runs beside the conversation: the card the composer's chip
          opens, or (the setting off) the strip of the running subagents.
          Only Claude Code's and OpenCode's sessions have a subagent tree;
          only Claude Code's subagents have a conversation to read, and a
          view-only device does not read it (their task and report are plain
          text there) */}
      {runningChip && chatInputAgent(session.agentName) ? (
        <ChatRunningCard
          paneId={paneId}
          agentName={session.agentName}
          status={status}
          clockOffset={clockOffset}
          onOpen={
            session.agentName === 'claude' && !readOnly
              ? openSubagent
              : undefined
          }
        />
      ) : (
        subagentAgent(session.agentName) &&
        paneId && (
          <ChatSubagents
            paneId={paneId}
            clockOffset={clockOffset}
            onOpen={
              session.agentName === 'claude' && !readOnly
                ? openSubagent
                : undefined
            }
          />
        )
      )}
      {!readOnly && paneId && (
        <ChatAsks
          paneId={paneId}
          session={session}
          clockOffset={clockOffset ?? 0}
          hiddenGroupIds={hiddenGroupIds}
          dialogOpen={p.prompt !== null}
        />
      )}
      <SubagentTranscriptSheet
        target={subagent?.paneId === paneId ? subagent : undefined}
        onClose={() => setSubagent(undefined)}
        notify={notify}
        clockOffset={clockOffset}
      />
      {viewCard}
    </div>
  )
}

// below: what hangs under the centred content without moving it (the
// recent sessions, which show only once they loaded): the content keeps the
// middle of the view while the space under it has room for them
function Centered({
  children,
  below,
}: {
  children: ReactNode
  below?: ReactNode
}) {
  if (below === undefined) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 p-6 text-center text-fg-muted">
        {children}
      </div>
    )
  }
  // One column as wide as the view: an auto one grows to the widest line
  // that never wraps (a recent session's title cut short with an ellipsis
  // still asks its whole width), pushing the composer off a phone's screen
  return (
    <div className="grid h-full grid-cols-[minmax(0,1fr)] grid-rows-[1fr_auto_1fr] overflow-y-auto p-6 text-center text-fg-muted">
      <div aria-hidden="true" />
      <div className="flex flex-col items-center gap-3">{children}</div>
      <div className="flex flex-col items-center pt-3">{below}</div>
    </div>
  )
}

export default ChatView

// The Chat header's chip while its pane orchestrates (owns a job not
// finished, a question waiting or a machine's job): what it holds, in full
// where the header has room (28rem), else the number of its jobs. It opens
// the Plan filtered to the pane, as the pane's mark in the sidebar does.
function ChatOrchestratorChip({
  paneId,
  hidden,
  onOpen,
}: {
  paneId: string
  hidden?: ReadonlySet<string>
  onOpen?: (paneId: string) => void
}) {
  const { t, locale } = useT()
  const o = useOrchestrators(hidden).get(paneId)
  if (!o) return null
  const summary = orchestratorSummary(o, t, locale)
  const jobs = o.jobs.length + o.remote
  return (
    <OrchestratorChip
      testId="chat-orchestrator-chip"
      label={
        onOpen
          ? `${summary}${LANGUAGES[locale].stop}${t('shell.orchestrator.open')}`
          : summary
      }
      onOpen={onOpen ? () => onOpen(paneId) : undefined}
      className="shrink-0"
    >
      <span className="hidden truncate @md:inline">{summary}</span>
      {jobs > 0 && <span className="@md:hidden">{jobs}</span>}
    </OrchestratorChip>
  )
}
