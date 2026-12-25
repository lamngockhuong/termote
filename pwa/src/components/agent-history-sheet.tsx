import { ArrowLeft, ChevronDown, TextSearch } from 'lucide-react'
import {
  type KeyboardEvent,
  type ReactNode,
  useCallback,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import type { NotifyOptions } from '../app-views'
import {
  agentLabel,
  reportedCostAgent,
  sessionFilesAgent,
} from '../chat-agents'
import { HISTORY_AGENTS, useAgentHistory } from '../hooks/use-agent-history'
import { useHistoryClose } from '../hooks/use-history-close'
import {
  historySearchWords,
  useHistorySearch,
} from '../hooks/use-history-search'
import type {
  HistoryAgent,
  HistoryHit,
  HistorySession,
  ResumeWhere,
} from '../hooks/use-mux-api'
import { useResumeSession } from '../hooks/use-resume-session'
import { useSessionUsage } from '../hooks/use-session-usage'
import { useUsageSummary } from '../hooks/use-usage-summary'
import { useT } from '../i18n/i18n-context'
import type { AgentModes } from '../utils/agent-modes'
import { AgentHistoryRow, HistoryTitle } from './agent-history-row'
import { AgentLogo } from './agent-logo'
import { ResumeModeBadge } from './agent-mode-chip'
import { HistorySearchResults } from './history-search-results'
import {
  type HistoryPlace,
  HistoryTranscriptView,
} from './history-transcript-view'
import { ReadOnlyBar } from './read-only-bar'
import { SessionSearchField } from './session-search-field'
import { SessionUsageLine } from './session-usage-line'
import { TouchedFilesSection, type TouchedTarget } from './touched-files-list'
import { Button, IconButton } from './ui/button'
import { Menu, MenuItemRadio } from './ui/menu'
import { Sheet } from './ui/sheet'
import { UsageTotalsStrip } from './usage-totals-strip'

// What the history is opened on: a pane, and a session to show at once
export interface HistoryTarget {
  paneId: string
  // Resume here is offered: the page stands on this pane, an idle shell
  // or an agent waiting at its prompt
  here: boolean
  // That agent: Resume here opens only a session of its kind
  hereAgent?: HistoryAgent
  open?: HistorySession
}

export interface LiveTab {
  tabId: string
  paneId: string
}

export interface AgentHistorySheetProps {
  target: HistoryTarget | null
  readOnly: boolean
  // The server can resume a session (it runs tasks)
  canResume: boolean
  // A resume takes a permission mode (caps.agentStartModes)
  resumeModes?: AgentModes
  onClose: () => void
  notify: (message: string, options?: NotifyOptions) => void
  // Resumed: the tab and pane it runs in, and where it was asked to
  onResumed: (result: LiveTab, where: ResumeWhere) => void
  // Shows the tab a session runs in
  onOpenLive: (live: LiveTab) => void
  // Opens a path of a transcript in the Files view of the pane; session:
  // the one read, whose transcript may name a file outside the folder
  openFile?: (
    paneId: string,
    path: string,
    line: number | undefined,
    session: { agent: string; id: string },
  ) => Promise<void>
  // Opens a file a session changed: its diff in Changes, or the file in
  // Files, of the pane's root
  openTouched?: (paneId: string, target: TouchedTarget, root: string) => void
}

// The sessions of Claude Code and Codex that ran in a pane's folder: a
// list to filter and search, each read as the Chat view reads one, then resumed in a
// new tab, in the pane itself, or (running elsewhere) opened or forked.
export function AgentHistorySheet({
  target,
  onClose,
  ...rest
}: AgentHistorySheetProps) {
  const { t } = useT()
  return (
    <Sheet
      isOpen={!!target}
      onClose={onClose}
      title={t('chat.history.title')}
      className="max-w-2xl!"
    >
      {target && (
        <HistoryContent
          key={`${target.paneId}\0${target.open?.id ?? ''}`}
          target={target}
          onClose={onClose}
          {...rest}
        />
      )}
    </Sheet>
  )
}

function HistoryContent({
  target,
  readOnly,
  canResume,
  resumeModes,
  onClose,
  notify,
  onResumed,
  onOpenLive,
  openFile,
  openTouched,
}: Omit<AgentHistorySheetProps, 'target'> & { target: HistoryTarget }) {
  const { t } = useT()
  // One agent's sessions are read from the server, page by page: a filter
  // of the pages read would hide an agent's behind another's newer ones
  const [agent, setAgent] = useState<HistoryAgent>()
  const history = useAgentHistory(target.paneId, agent)
  // The folder's totals; hidden when this device may not read them
  const usage = useUsageSummary(target.paneId)
  const [query, setQuery] = useState('')
  const [selected, setSelected] = useState<HistorySession | undefined>(
    target.open,
  )
  // The message the open session is shown at
  const [place, setPlace] = useState<HistoryPlace>()
  // A search of what was said; the results stand in for the list until the
  // words typed change
  const search = useHistorySearch(target.paneId)
  // The row last opened and where the sheet was scrolled, for coming back
  const lastOpened = useRef<{ key: string; top: number }>(undefined)
  const rootRef = useRef<HTMLDivElement>(null)
  // What the sheet scrolls its content in
  const scroller = () =>
    (rootRef.current as HTMLElement).parentElement as HTMLElement
  const listRef = useRef<HTMLDivElement>(null)
  const now = useMemo(() => Date.now(), [])

  const q = query.trim().toLowerCase()
  const shown = history.sessions.filter(
    (s) =>
      !q ||
      s.title.toLowerCase().includes(q) ||
      !!s.branch?.toLowerCase().includes(q),
  )
  // Something was listed: the search and the filter stay while another
  // agent's sessions load
  const listed = history.agents.length > 0 || history.sessions.length > 0

  // Back on the list: where it was, the row that was open with focus
  // biome-ignore lint/correctness/useExhaustiveDependencies: only on coming back
  useLayoutEffect(() => {
    if (selected || !lastOpened.current) return
    const { key, top } = lastOpened.current
    scroller().scrollTop = top
    const row = listRef.current?.querySelector<HTMLElement>(
      `[data-history-id="${key}"]`,
    )
    row?.focus({ preventScroll: true })
    // Opened with Enter from the box, it may be far above
    row?.scrollIntoView({ block: 'nearest' })
  }, [selected])

  const open = (s: HistorySession, key = s.id, hit?: HistoryHit) => {
    lastOpened.current = {
      key,
      top: scroller().scrollTop,
    }
    setPlace(
      hit && {
        query: search.query,
        role: hit.role,
        ts: hit.ts,
        open: hit.open,
      },
    )
    setSelected(s)
  }
  // Only a full device searches what was said
  const words = readOnly ? '' : historySearchWords(query)
  const found = !!search.query
  const find = words && !found ? () => search.start(words, agent) : undefined
  const type = (value: string) => {
    setQuery(value)
    if (found && historySearchWords(value) !== search.query) search.clear()
  }
  const pickAgent = (a?: HistoryAgent) => {
    setAgent(a)
    if (found) search.start(search.query, a)
  }
  const openFirst = () => {
    const first = found ? search.sessions[0] : shown[0]
    if (!first) find?.()
    else if (found) open(first, first.id, search.sessions[0].hits[0])
    else open(first)
  }
  const onListKey = (e: KeyboardEvent) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    const rows = [
      ...e.currentTarget.querySelectorAll<HTMLElement>('[data-history-id]'),
    ]
    const at = rows.indexOf(document.activeElement as HTMLElement)
    const next = rows[at + (e.key === 'ArrowDown' ? 1 : -1)] ?? rows[0]
    next?.focus()
    e.preventDefault()
  }

  const done = useCallback(
    (result: LiveTab, where: ResumeWhere) => {
      onClose()
      onResumed(result, where)
    },
    [onClose, onResumed],
  )
  const { pending, resume } = useResumeSession({
    notify,
    onResumed: done,
    // The list's row is what the open session reads from
    onLive: (id, live) => {
      history.setLive(id, live)
      search.setLive(id, live)
      setSelected((s) => (s?.id === id ? { ...s, live } : s))
    },
    modes: resumeModes,
  })

  if (selected) {
    // The newest copy says whether it runs: a search's, read after the list
    const same = (x: HistorySession) => x.id === selected.id
    const s =
      search.sessions.find(same) ?? history.sessions.find(same) ?? selected
    return (
      <SessionScreen
        session={s}
        paneId={target.paneId}
        place={place}
        onBack={() => setSelected(undefined)}
        notify={notify}
        openFile={openFile}
        openTouched={openTouched}
        actions={
          readOnly ? (
            <ReadOnlyBar label={t('chat.history.readOnly')} />
          ) : canResume ? (
            <ResumeBar
              session={s}
              here={
                target.here &&
                (!target.hereAgent || target.hereAgent === s.agent)
              }
              pending={pending === s.id}
              modes={resumeModes}
              onResume={(where, fork) => resume(target.paneId, s, where, fork)}
              onOpenLive={(live) => {
                onClose()
                onOpenLive(live)
              }}
            />
          ) : undefined
        }
      />
    )
  }

  const loading = (
    <p className="p-6 text-center text-fg-muted" role="status">
      {t('chat.history.loading')}
    </p>
  )
  const failed = (
    <div className="flex flex-col items-center gap-3 p-6 text-center text-fg-muted">
      <p role="alert">
        {history.error === 'view-only'
          ? t('chat.history.viewOnly')
          : t('chat.history.failed')}
      </p>
      {history.error === 'failed' && (
        <Button size="sm" onClick={history.retry}>
          {t('chat.history.retry')}
        </Button>
      )}
    </div>
  )
  if (!listed) {
    if (!history.loaded) return loading
    if (history.error) return failed
    return (
      <p className="p-6 text-center text-fg-muted">{t('chat.history.empty')}</p>
    )
  }
  const filters = HISTORY_AGENTS.filter(
    (a) => history.agents.includes(a) || a === agent,
  )
  return (
    <div
      ref={rootRef}
      // Clear of the box, which stays on top
      className="flex flex-col [&_[data-history-id]]:scroll-mt-20"
    >
      <div className="sticky top-0 z-10 border-b border-border bg-bg px-4 py-3 ui-native:bg-surface">
        <div className="flex items-center gap-2">
          <div className="min-w-0 flex-1">
            <SessionSearchField
              id="history-search"
              label={t('chat.history.search')}
              value={query}
              onChange={type}
              onClose={() => type('')}
              onSubmit={openFirst}
              onModSubmit={words ? () => find?.() : undefined}
              onArrowDown={() =>
                listRef.current
                  ?.querySelector<HTMLElement>('[data-history-id]')
                  ?.focus()
              }
              autoFocus={false}
            />
          </div>
          {filters.length > 1 && (
            <Menu
              label={t('chat.history.agentChoice', {
                agent: agent ? agentLabel(agent) : t('chat.history.all'),
              })}
              menuLabel={t('chat.history.agent')}
              align="end"
              textTrigger="inline-flex h-8 max-w-44 shrink-0 items-center gap-1.5 rounded-control border border-border bg-bg px-2.5 text-[13px] text-fg hover:bg-surface aria-expanded:border-accent pointer-coarse:h-touch"
              trigger={
                <>
                  {agent && <AgentLogo agent={agent} className="text-[14px]" />}
                  <span className="truncate">
                    {agent ? agentLabel(agent) : t('chat.history.all')}
                  </span>
                  <ChevronDown
                    size={14}
                    aria-hidden="true"
                    className="shrink-0 text-fg-subtle"
                  />
                </>
              }
            >
              <MenuItemRadio checked={!agent} onSelect={() => pickAgent()}>
                {t('chat.history.all')}
              </MenuItemRadio>
              {filters.map((a) => (
                <MenuItemRadio
                  key={a}
                  checked={a === agent}
                  icon={<AgentLogo agent={a} className="text-[16px]" />}
                  onSelect={() => pickAgent(a)}
                >
                  {agentLabel(a)}
                </MenuItemRadio>
              ))}
            </Menu>
          )}
        </div>
      </div>
      {!found && (
        <UsageTotalsStrip
          summary={usage.summary}
          now={now}
          className="mx-4 mt-3"
        />
      )}
      {find && (
        <button
          type="button"
          onClick={find}
          className="flex min-h-11 w-full items-center gap-3 border-b border-border px-4 py-2 text-left text-[13px] text-accent hover:bg-surface-hover focus-visible:bg-surface-hover focus-visible:outline-none"
        >
          <TextSearch size={18} aria-hidden="true" className="shrink-0" />
          <span className="min-w-0 truncate">
            {t('chat.history.find.start', { words })}
          </span>
        </button>
      )}
      {found ? (
        <div ref={listRef} onKeyDown={onListKey}>
          <HistorySearchResults search={search} now={now} onOpen={open} />
        </div>
      ) : !history.loaded && history.sessions.length === 0 ? (
        loading
      ) : history.error && history.sessions.length === 0 ? (
        failed
      ) : (
        <>
          {/* Arrow keys move between the row buttons; another agent's
              rows stay, dimmed, until its first page replaces them */}
          <div
            ref={listRef}
            onKeyDown={onListKey}
            aria-busy={!history.loaded || undefined}
            className={`divide-y divide-border transition-opacity duration-(--duration-fast) ${history.loaded ? '' : 'pointer-events-none opacity-50'}`}
          >
            {shown.map((s) => (
              <AgentHistoryRow
                key={s.id}
                session={s}
                now={now}
                onOpen={(x) => open(x)}
              />
            ))}
          </div>
          {shown.length === 0 && (
            <p className="p-6 text-center text-fg-muted">
              {t('chat.history.noMatch')}
            </p>
          )}
          {(history.hasMore || history.truncated) && (
            <div className="flex flex-col items-center gap-2 p-4 text-[12px] text-fg-muted">
              {history.hasMore && (
                <Button
                  size="sm"
                  disabled={history.loadingMore}
                  onClick={history.loadMore}
                >
                  {history.loadingMore
                    ? t('chat.view.loadingOlder')
                    : t('chat.history.loadMore')}
                </Button>
              )}
              {history.truncated && !history.hasMore && (
                <p>{t('chat.history.truncated')}</p>
              )}
            </div>
          )}
        </>
      )}
    </div>
  )
}

// One session read: a header with the way back, its transcript, and the
// actions under it. Back (the browser's, a gesture) returns to the list.
function SessionScreen({
  session,
  paneId,
  place,
  onBack,
  notify,
  openFile,
  openTouched,
  actions,
}: {
  session: HistorySession
  place?: HistoryPlace
  paneId: string
  onBack: () => void
  notify: (message: string) => void
  openFile?: AgentHistorySheetProps['openFile']
  openTouched?: AgentHistorySheetProps['openTouched']
  actions?: ReactNode
}) {
  const { t } = useT()
  const back = useHistoryClose(onBack)
  const usage = useSessionUsage(paneId, session.agent, session.id)
  const [findSlot, setFindSlot] = useState<HTMLElement | null>(null)
  const open = useMemo(
    () =>
      openFile
        ? (path: string, line?: number) =>
            openFile(paneId, path, line, {
              agent: session.agent,
              id: session.id,
            })
        : undefined,
    [openFile, paneId, session.agent, session.id],
  )
  return (
    <div className="flex h-[min(75vh,48rem)] flex-col">
      <div className="flex shrink-0 items-center gap-1 border-b border-border px-2 py-1">
        <IconButton
          size="sm"
          aria-label={t('chat.history.back')}
          onClick={back}
        >
          <ArrowLeft size={16} aria-hidden="true" />
        </IconButton>
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="truncate text-[13px] font-medium">
            <HistoryTitle session={session} />
          </span>
          {usage && (
            <SessionUsageLine
              tokens={usage.tokens.total}
              costUsd={usage.costUsd}
              unpricedTokens={usage.unpricedTokens}
              unpricedModels={usage.unpricedModels}
              subTokens={usage.sub?.tokens}
              subCostUsd={usage.sub?.costUsd}
              pricesUpdated={usage.pricesUpdated}
              history
              reported={reportedCostAgent(session.agent)}
              className="text-[12px] text-fg-muted"
            />
          )}
        </span>
        <span ref={setFindSlot} className="shrink-0" />
      </div>
      {openTouched && sessionFilesAgent(session.agent) && (
        <TouchedFilesSection
          paneId={paneId}
          agent={session.agent}
          sessionId={session.id}
          onOpen={(target, root) => openTouched(paneId, target, root)}
        />
      )}
      <HistoryTranscriptView
        paneId={paneId}
        agent={session.agent}
        sessionId={session.id}
        notify={notify}
        openFile={open}
        findSlot={findSlot}
        at={place}
      />
      {actions}
    </div>
  )
}

// What can be done with a session read: resume a stopped one (a new tab,
// or this pane when it is an idle shell or an agent of the session's kind
// waiting at its prompt), or open or fork a running one.
function ResumeBar({
  session,
  here,
  pending,
  modes,
  onResume,
  onOpenLive,
}: {
  session: HistorySession
  here: boolean
  pending: boolean
  // A resume takes a permission mode: one that loosens is named here
  modes?: AgentModes
  onResume: (where: ResumeWhere, fork?: boolean) => void
  onOpenLive: (live: LiveTab) => void
}) {
  const { t } = useT()
  const live = session.live
  return (
    <div className="shrink-0 space-y-2 border-t border-border bg-surface px-3 py-2 ui-terminal:bg-bg">
      <div className="flex flex-wrap items-center justify-end gap-2">
        {pending ? (
          <span role="status" className="mr-auto text-[13px] text-fg-muted">
            {t('chat.history.resuming')}
          </span>
        ) : (
          modes && (
            <ResumeModeBadge
              agent={session.agent}
              modes={modes}
              className="mr-auto"
            />
          )
        )}
        {live ? (
          <>
            <Button
              size="sm"
              disabled={pending}
              onClick={() => onResume('tab', true)}
            >
              {t('chat.history.fork')}
            </Button>
            <Button
              size="sm"
              variant="primary"
              disabled={pending}
              onClick={() => onOpenLive(live)}
            >
              {t('chat.history.openLive')}
            </Button>
          </>
        ) : (
          <>
            {here && (
              <Button
                size="sm"
                disabled={pending}
                onClick={() => onResume('here')}
              >
                {t('chat.history.resumeHere')}
              </Button>
            )}
            <Button
              size="sm"
              variant="primary"
              disabled={pending}
              onClick={() => onResume('tab')}
            >
              {t('chat.history.resumeTab')}
            </Button>
          </>
        )}
      </div>
      {live && (
        <p className="text-right text-[12px] text-fg-muted">
          {t('chat.history.forkHint')}
        </p>
      )}
    </div>
  )
}
