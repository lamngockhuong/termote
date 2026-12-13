import { ChevronDown, Hourglass } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useAgentActivity } from '../hooks/use-agent-prompt'
import { useChatColumn } from '../hooks/use-chat-column'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import { useSubagents } from '../hooks/use-subagents'
import { useT } from '../i18n/i18n-context'
import type { AgentStatus } from '../types/session'
import { backgroundCount, backgroundJobs } from '../utils/chat-background'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { formatElapsed } from './chat-activity-row'
import { useServerSeconds } from './chat-subagents'

// A slim bar between the conversation and the input while the agent's turn
// is done and what it started still runs (a shell, a monitor, an agent):
// kept in view whatever is scrolled, one line, the newest job named and how
// long it runs; pressed, every job. The terminal says how many still run,
// the transcript which they are, the server which have ended
// (chat-background.ts): until it has answered, none is named.
export function ChatBackgroundBar({
  paneId,
  status,
  entries,
  clockOffset = 0,
}: {
  paneId: string
  status: AgentStatus | undefined
  entries: TranscriptEntry[]
  clockOffset?: number
}) {
  const { activity, dialog } = useAgentActivity(paneId, status)
  const what = dialog ? undefined : activity?.background
  // Read only while something runs
  const { tree } = useSubagents(paneId, !!what)
  const jobs = useMemo(
    () =>
      what && tree
        ? backgroundJobs(
            entries,
            backgroundCount(what),
            new Set(tree.endedCalls ?? []),
          )
        : [],
    [entries, what, tree],
  )
  if (!what) return null
  return (
    <ChatBackgroundBarView what={what} jobs={jobs} clockOffset={clockOffset} />
  )
}

export function ChatBackgroundBarView({
  what,
  jobs,
  clockOffset = 0,
}: {
  what: string
  jobs: ReturnType<typeof backgroundJobs>
  clockOffset?: number
}) {
  const { t } = useT()
  const column = useChatColumn()
  const [open, setOpen] = useState(false)
  const now = useServerSeconds(true, clockOffset)
  const since = (ms: number) =>
    formatElapsed(Math.max(0, Math.floor((now - ms) / 1000)))
  const first = jobs[0]
  const more = jobs.length - 1
  return (
    <div
      data-chat-background=""
      className="shrink-0 border-t border-border bg-surface px-3 text-[12px] text-fg-muted"
    >
      <div className={column}>
        <span role="status" className="sr-only">
          {t('chat.activity.background', { what: visibleUnsafe(what) })}
        </span>
        <button
          type="button"
          aria-expanded={jobs.length > 1 ? open : undefined}
          disabled={jobs.length < 2}
          onClick={() => setOpen((o) => !o)}
          title={
            jobs.map((j) => visibleUnsafe(j.label)).join('\n') || undefined
          }
          className="flex h-7 w-full min-w-0 items-center gap-2 text-left disabled:cursor-default"
        >
          <span className="relative flex size-2 shrink-0" aria-hidden="true">
            <span className="absolute inline-flex size-full rounded-full bg-warning opacity-60 motion-safe:animate-ping" />
            <span className="relative inline-flex size-2 rounded-full bg-warning" />
          </span>
          <span className="shrink-0 font-medium text-fg">
            {t('chat.background.running', { what: visibleUnsafe(what) })}
          </span>
          {first && (
            <span className="min-w-0 flex-1 truncate font-mono text-[11.5px]">
              {visibleUnsafe(first.label)}
            </span>
          )}
          {!first && <span className="flex-1" />}
          {first?.since !== undefined && (
            <span className="shrink-0 tabular-nums">{since(first.since)}</span>
          )}
          {more > 0 && (
            <span className="flex shrink-0 items-center gap-0.5">
              {t('chat.background.more', { n: more })}
              <ChevronDown
                size={12}
                aria-hidden="true"
                className={open ? 'rotate-180' : ''}
              />
            </span>
          )}
        </button>
        {open && more > 0 && (
          <ul className="flex flex-col gap-0.5 pb-1.5">
            {jobs.map((j) => (
              <li key={j.id} className="flex min-w-0 items-center gap-2 pl-4">
                <Hourglass size={11} aria-hidden="true" className="shrink-0" />
                <span className="min-w-0 flex-1 truncate font-mono text-[11.5px]">
                  {visibleUnsafe(j.label)}
                </span>
                {j.since !== undefined && (
                  <span className="shrink-0 tabular-nums">
                    {since(j.since)}
                  </span>
                )}
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  )
}
