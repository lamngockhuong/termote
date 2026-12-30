import { ArrowDown } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useChatColumn } from '../hooks/use-chat-column'
import { useOpenAsks } from '../hooks/use-jobs'
import { useT } from '../i18n/i18n-context'
import type { Session } from '../types/session'
import { asksWithShownPanes } from '../utils/pane-ref'
import { OverviewAsks } from './overview-asks'
import { FOCUS_RING } from './ui/button'

interface Props {
  paneId: string
  // The tab of that pane, for the name it shows
  session?: Session
  // Server time minus this device's (ms)
  clockOffset: number
  // Workspaces hidden from what is drawn: the asks about their jobs are left
  // out
  hiddenGroupIds?: ReadonlySet<string>
  // The agent in this pane has a dialog open: its own question (Claude
  // Code's AskUserQuestion) is answered there, and an answer from a card
  // would be refused while it is open, so the cards wait until it closes
  dialogOpen?: boolean
}

// How far from the end still counts as the end (px)
const END_SLACK = 4

// The questions the orchestrator in this pane asked that wait for the user,
// above the composer of its chat: answered here as in the overview's Plan.
// Only the asks whose orchestrator still runs in this pane; a view-only
// device reads no pane of an ask, and shows none. None while the agent has a
// dialog open: the Plan still lists them. The box stays mounted
// while its pane's asks come and go (hidden while empty), so the note that
// an answer went out outlives the ask it answered. Only the oldest ask shows
// until the user unfolds the others, so the conversation keeps its height.
// The box hides its scrollbar, a second one beside the conversation's: an
// arrow over its bottom edge says more is below, and scrolls to it. The box
// itself is positioned: an absolute descendant (a card's sr-only label) would
// otherwise belong to the chat's root, escape this box's clip and make the
// whole chat scroll by the height of the cards hidden below.
export function ChatAsks({
  paneId,
  session,
  clockOffset,
  hiddenGroupIds,
  dialogOpen = false,
}: Props) {
  const { t } = useT()
  const column = useChatColumn()
  const { open, answered, readOnly, canReview } = useOpenAsks(hiddenGroupIds)
  const box = useRef<HTMLDivElement>(null)
  const [below, setBelow] = useState(false)
  // With this pane's answers still on their way to its agent, or given up
  // on, so the chat says so after the note that an answer went out is gone
  const mine =
    readOnly || dialogOpen
      ? []
      : [
          ...open.filter(
            (a) => a.live?.status === 'running' && a.live.paneId === paneId,
          ),
          ...answered.filter((a) => a.agent?.paneId === paneId),
        ]

  // In a hidden workspace neither the tab's title nor the server's name of
  // the pane, which starts with the workspace's
  const named = !session
    ? mine
    : session.groupId && hiddenGroupIds?.has(session.groupId)
      ? mine.map((a) =>
          a.live
            ? { ...a, live: { ...a.live, ref: t('shell.hidden.label') } }
            : a,
        )
      : asksWithShownPanes(mine, [session])

  const measure = useCallback((el: HTMLElement) => {
    setBelow(el.scrollHeight - el.scrollTop - el.clientHeight > END_SLACK)
  }, [])

  // The content grows when the list unfolds or an ask arrives, and the box
  // shrinks with the window: either may hide or reveal its end
  useEffect(() => {
    const el = box.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(() => measure(el))
    ro.observe(el)
    for (const child of el.children) ro.observe(child)
    return () => ro.disconnect()
  })

  return (
    <div className="relative shrink-0">
      <div
        ref={box}
        onScroll={(e) => measure(e.currentTarget)}
        className="scrollbar-hide relative max-h-[40vh] overflow-y-auto border-t border-border px-3 py-2 empty:hidden"
      >
        {/* Keyed by the pane: the chat view stays mounted while another
            pane opens in it, and the note that an answer went out, the
            unfolded list and the hidden asks belong to this pane only */}
        <OverviewAsks
          key={paneId}
          asks={named}
          readOnly={false}
          canReview={canReview}
          collapsible
          hideable
          now={Date.now() + clockOffset}
          className={column}
        />
      </div>
      {below && (
        <div className="pointer-events-none absolute inset-x-0 bottom-0 flex h-12 items-end justify-center bg-linear-to-t from-bg to-transparent pb-1.5">
          <button
            type="button"
            aria-label={t('jobs.asks.scrollMore')}
            title={t('jobs.asks.scrollMore')}
            onClick={() =>
              box.current?.scrollBy({
                top: box.current.clientHeight * 0.8,
                behavior: 'smooth',
              })
            }
            className={`pointer-events-auto flex size-8 items-center justify-center rounded-full border border-border bg-surface text-fg-muted shadow-sm hover:text-fg pointer-coarse:size-touch ${FOCUS_RING}`}
          >
            <ArrowDown size={16} aria-hidden="true" />
          </button>
        </div>
      )}
    </div>
  )
}
