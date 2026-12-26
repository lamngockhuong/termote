import {
  type ReactNode,
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'
import { createPortal } from 'react-dom'
import { historyImageAgent } from '../chat-agents'
import { useChatCommands } from '../hooks/use-chat-commands'
import { type ChatFindStart, useChatFind } from '../hooks/use-chat-find'
import { useHistoryTranscript } from '../hooks/use-history-transcript'
import type { HistoryAgent, TranscriptEntry } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import { entriesAfter } from '../utils/chat-find'
import { ChatFileLinkContext } from './chat-file-link'
import { ChatFindBar, ChatFindButton } from './chat-find-bar'
import { ChatImageViewer } from './chat-image-viewer'
import {
  ChatCommandsContext,
  ChatFoundContext,
  ChatMarkdownContext,
} from './chat-message'
import {
  keepRun,
  keepRunAt,
  type RunMode,
  type RunState,
} from './chat-tool-run'
import { ChatTranscriptList, useChatMarkdown } from './chat-transcript-list'
import { Button } from './ui/button'

interface Props {
  paneId: string
  agent: HistoryAgent
  sessionId: string
  notify: (message: string) => void
  // A path the agent wrote, opened in the Files view of the pane
  openFile?: (path: string, line?: number) => Promise<void>
  // Where the button that opens find goes: the header over the conversation
  findSlot?: Element | null
  // A message found in it: shown first, with find open on it
  at?: HistoryPlace
}

export interface HistoryPlace extends ChatFindStart {
  // Where to read the transcript (HistoryHit.open)
  open?: string
}

// An old session's conversation, read once (TranscriptReader).
export function HistoryTranscriptView({
  paneId,
  agent,
  sessionId,
  notify,
  openFile,
  findSlot,
  at,
}: Props) {
  const { t } = useT()
  // Asked for the end instead of the place found
  const [toEnd, setToEnd] = useState(false)
  const start = toEnd ? undefined : at
  const h = useHistoryTranscript(paneId, agent, sessionId, start?.open)
  const commands = useChatCommands(undefined, agent)
  // The button pressed went away: the header's find button is next to it
  useEffect(() => {
    if (toEnd && h.loaded && document.activeElement === document.body)
      findSlot?.querySelector('button')?.focus()
  }, [toEnd, h.loaded, findSlot])
  if (!h.loaded) {
    return (
      <p className="p-6 text-center text-fg-muted">{t('chat.view.loading')}</p>
    )
  }
  if (h.error) {
    return (
      <p role="alert" className="p-6 text-center text-fg-muted">
        {h.error === 'gone'
          ? t('chat.history.gone')
          : t('chat.view.readFailed')}
      </p>
    )
  }
  // An image chip opens the image where the server serves an old session's
  // images; elsewhere it stays plain text.
  return (
    <ChatCommandsContext.Provider value={commands}>
      {h.partial && (
        <div className="flex shrink-0 items-center justify-between gap-2 border-b border-border bg-surface py-1 pr-2 pl-3 text-[12px] text-fg-muted ui-terminal:bg-bg">
          <p className="m-0">{t('chat.history.partial')}</p>
          <Button size="sm" variant="ghost" onClick={() => setToEnd(true)}>
            {t('chat.history.toEnd')}
          </Button>
        </div>
      )}
      <TranscriptReader
        entries={h.entries}
        hasOlder={h.hasOlder}
        loadingOlder={h.loadingOlder}
        loadOlder={h.loadOlder}
        scroll="end"
        working={false}
        notify={notify}
        openFile={openFile}
        findSlot={findSlot}
        findStart={start}
        imagePane={historyImageAgent(agent) ? paneId : ''}
        testId="history-transcript"
      />
    </ChatCommandsContext.Provider>
  )
}

// Within this many pixels of the bottom, a following reader stays there.
const STICK_DISTANCE = 48
const nearBottom = (el: HTMLElement) =>
  el.scrollHeight - el.scrollTop - el.clientHeight <= STICK_DISTANCE
// Entries shown by one press of Show earlier, of those find read
const SHOW_STEP = 150

interface ReaderProps {
  entries: TranscriptEntry[]
  hasOlder: boolean
  loadingOlder: boolean
  loadOlder: () => void
  // end: opens at the end (a conversation read once); follow:
  // new entries keep the end in view only for a reader already there
  scroll: 'end' | 'follow'
  // The agent is working: its last run is open on its newest steps
  working: boolean
  notify: (message: string) => void
  // A path the agent wrote, opened in the Files view of the pane
  openFile?: (path: string, line?: number) => Promise<void>
  // The pane whose server serves the entries' images ('': plain chips)
  imagePane: string
  testId: string
  // Shown above the entries (why no more come)
  notice?: ReactNode
  // Shown in place of the entries when there are none
  empty?: string
  // Where the button that opens find goes
  findSlot?: Element | null
  // Find open from the start
  findStart?: ChatFindStart
}

// A conversation read only, drawn as the Chat view draws a running one. It
// opens at its end; older entries load on request, the entry being read
// staying in place.
export function TranscriptReader({
  entries,
  hasOlder,
  loadingOlder,
  loadOlder,
  scroll,
  working,
  notify,
  openFile,
  imagePane,
  testId,
  notice,
  empty,
  findSlot,
  findStart,
}: ReaderProps) {
  const { t } = useT()
  const listRef = useRef<HTMLDivElement>(null)
  const [modes, setModes] = useState<Record<string, RunMode>>({})
  const held = useRef(new Set<string>())
  const tails = useRef(new Map<string, string>())
  // The height before older entries went above, to keep the place; read:
  // they come from loadOlder
  const before = useRef<{ height: number; read: boolean } | null>(null)
  // The reader is at the end (follow), as of its last scroll
  const [atBottom, setAtBottom] = useState(true)
  const markdown = useChatMarkdown(listRef, notify)

  // Entries drawn, from the end; null: all. Only those find read for itself
  // are left out, until shown.
  const [shown, setShown] = useState<number | null>(null)
  const hidden = shown === null ? 0 : Math.max(0, entries.length - shown)
  // One that comes in at the end leaves out none of those drawn
  const lastId = entries.at(-1)?.id
  const [end, setEnd] = useState(lastId)
  if (end !== lastId) {
    setEnd(lastId)
    const added = entriesAfter(entries, end)
    setShown((n) => (n === null || added === undefined ? null : n + added))
  }

  const drawnEnd = useRef<string>(undefined)
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs as entries arrive or show
  useLayoutEffect(() => {
    const el = listRef.current as HTMLElement
    if (before.current) el.scrollTop += el.scrollHeight - before.current.height
    // An old session opens at its end; what find reads leaves it alone
    else if (scroll === 'end' ? drawnEnd.current !== lastId : atBottom)
      el.scrollTop = el.scrollHeight
    before.current = null
    drawnEnd.current = lastId
  }, [entries])
  // Those left out, drawn above by Show earlier
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs as more of them show
  useLayoutEffect(() => {
    if (!before.current || before.current.read) return
    const el = listRef.current as HTMLElement
    el.scrollTop += el.scrollHeight - before.current.height
    before.current = null
  }, [shown])

  const loadForFind = useCallback(() => {
    setShown((n) => n ?? entries.length)
    loadOlder()
  }, [entries.length, loadOlder])
  const find = useChatFind({
    listRef,
    of: undefined,
    entries,
    hidden,
    draw: (from) => setShown(entries.length - from),
    hasOlder,
    loadingOlder,
    loadOlder: loadForFind,
    onMoved: () => setAtBottom(nearBottom(listRef.current as HTMLElement)),
    start: findStart,
  })

  const runs: RunState = {
    modes,
    held: held.current,
    tails: tails.current,
    follow: scroll === 'follow' && atBottom,
    setMode: (ids, mode) =>
      setModes((m) => ({
        ...m,
        ...Object.fromEntries(ids.map((id) => [id, mode])),
      })),
    keep: (id) => setModes((m) => keepRun(m, id)),
  }
  const showEarlier = () => {
    before.current = {
      height: (listRef.current as HTMLElement).scrollHeight,
      read: hidden === 0,
    }
    if (hidden > 0) {
      // While find reads a page, that one stays out
      setShown(
        hidden > SHOW_STEP || loadingOlder
          ? entries.length - Math.max(0, hidden - SHOW_STEP)
          : null,
      )
      return
    }
    setShown(null)
    loadOlder()
  }
  const onScroll =
    scroll === 'follow'
      ? () => setAtBottom(nearBottom(listRef.current as HTMLElement))
      : undefined
  return (
    <>
      {findSlot && createPortal(<ChatFindButton find={find} />, findSlot)}
      <ChatFindBar find={find} />
      <section
        ref={listRef}
        aria-label={t('chat.view.conversation')}
        data-testid={testId}
        className="min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 py-3"
        onScroll={onScroll}
        onFocusCapture={(e) => keepRunAt(e, runs)}
        onClickCapture={(e) => keepRunAt(e, runs)}
        data-native-menu
      >
        <ChatFileLinkContext.Provider value={openFile}>
          <ChatImageViewer paneId={imagePane} notify={notify}>
            <ChatMarkdownContext.Provider value={markdown}>
              <ChatFoundContext.Provider value={find.foundId}>
                <div className="space-y-3">
                  {notice}
                  {(hidden > 0 || hasOlder) && (
                    <div className="flex justify-center">
                      <Button
                        size="sm"
                        variant="ghost"
                        disabled={hidden === 0 && loadingOlder}
                        onClick={showEarlier}
                      >
                        {hidden === 0 && loadingOlder
                          ? t('chat.view.loadingOlder')
                          : t('chat.view.showEarlier')}
                      </Button>
                    </div>
                  )}
                  {entries.length === 0 && (
                    <p className="text-center text-fg-muted">
                      {empty ?? t('chat.view.empty')}
                    </p>
                  )}
                  <ChatTranscriptList
                    entries={entries}
                    hidden={hidden}
                    runs={runs}
                    working={working}
                    settled={!working}
                  />
                </div>
              </ChatFoundContext.Provider>
            </ChatMarkdownContext.Provider>
          </ChatImageViewer>
        </ChatFileLinkContext.Provider>
      </section>
    </>
  )
}
