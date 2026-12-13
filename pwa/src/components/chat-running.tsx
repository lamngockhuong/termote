import { CircleDot, X } from 'lucide-react'
import { useEffect } from 'react'
import { useChatColumn } from '../hooks/use-chat-column'
import { useChatRunning, useChatRunningOpen } from '../hooks/use-chat-running'
import type { BackgroundCommand, SubagentNode } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { AgentStatus } from '../types/session'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { formatElapsed } from './chat-activity-row'
import { useServerSeconds } from './chat-subagents'
import { SubagentTree } from './subagent-tree'
import { IconButton } from './ui/button'

// Settings → Appearance → Running work in the composer: what runs beside the
// conversation (background commands a finished turn left running, running
// subagents) as one chip in the composer's row of buttons, which opens a
// card above the composer listing them. Off, the conversation's last row
// says what still runs in the background and a strip lists the subagents.

export const CHAT_RUNNING_CARD_ID = 'chat-running-card'

interface Where {
  paneId: string | undefined
  agentName: string | undefined
  status: AgentStatus | undefined
}

// The chip: "● 1 shell · 2 subagents"; nothing while nothing runs
export function ChatRunningChip({ paneId, agentName, status }: Where) {
  const { t } = useT()
  const { what, subagentCount } = useChatRunning(paneId, agentName, status)
  const [open, setOpen] = useChatRunningOpen(paneId)
  if (!what && !subagentCount) return null
  const parts = [
    what && visibleUnsafe(what),
    subagentCount > 0 && t('chat.running.subagents', { count: subagentCount }),
  ].filter(Boolean)
  const label = parts.join(' · ')
  return (
    <>
      {/* The count is read out as it changes; a live region inside the
        button would leave the button without a name */}
      <span role="status" className="sr-only">
        {t('chat.running.status', { what: label })}
      </span>
      <button
        type="button"
        data-testid="chat-running-chip"
        aria-expanded={open}
        aria-controls={CHAT_RUNNING_CARD_ID}
        title={t('chat.running.open')}
        onClick={() => setOpen(!open)}
        className={`flex h-8 min-w-0 max-w-[60%] items-center gap-1.5 rounded-full border px-2.5 text-[12px] focus-visible:outline-2 focus-visible:outline-accent ${open ? 'border-accent text-fg' : 'border-border text-fg-muted hover:text-fg'}`}
      >
        <span
          aria-hidden="true"
          className="size-1.5 shrink-0 rounded-full bg-warning motion-safe:animate-pulse"
        />
        <span className="min-w-0 truncate">{label}</span>
      </button>
    </>
  )
}

const KIND: Record<BackgroundCommand['kind'], MessageKey> = {
  shell: 'chat.running.shell',
  monitor: 'chat.running.monitor',
  workflow: 'chat.running.workflow',
}

// The card the chip opens, above the composer: the background commands the
// server read (each its description or command, then its kind and how long
// it has run), then the running subagents (each opens its conversation when
// onOpen is given). It closes with Esc, its button or the chip, and by
// itself once nothing runs.
export function ChatRunningCard({
  paneId,
  agentName,
  status,
  clockOffset = 0,
  onOpen,
}: Where & {
  // The server's clock minus this device's (ms)
  clockOffset?: number
  onOpen?: (node: SubagentNode) => void
}) {
  const { t } = useT()
  const column = useChatColumn()
  const { what, commands, subagents, subagentCount } = useChatRunning(
    paneId,
    agentName,
    status,
  )
  const [open, setOpen] = useChatRunningOpen(paneId)
  const any = !!what || subagentCount > 0
  useEffect(() => {
    if (open && !any) setOpen(false)
  }, [open, any, setOpen])
  const now = useServerSeconds(open && any, clockOffset)
  if (!open || !any) return null
  return (
    <div className="shrink-0 px-2 pt-1">
      <section
        id={CHAT_RUNNING_CARD_ID}
        aria-label={t('chat.running.title')}
        data-chat-running=""
        onKeyDown={(e) => {
          if (e.key === 'Escape') {
            e.stopPropagation()
            setOpen(false)
          }
        }}
        className={`${column} max-h-[40vh] overflow-y-auto rounded-panel border border-border bg-surface-raised px-3 py-2 shadow-md`}
      >
        <div className="flex items-center justify-between gap-2">
          <h2 className="font-medium text-[11px] text-fg-muted uppercase tracking-wide">
            {t('chat.running.title')}
          </h2>
          <IconButton
            size="sm"
            aria-label={t('common.close')}
            title={t('common.close')}
            onClick={() => setOpen(false)}
          >
            <X size={14} aria-hidden="true" />
          </IconButton>
        </div>
        {what && (
          <div className="mt-1">
            <h3 className="text-[12px] text-fg-muted">
              {t('chat.background.running', { what: visibleUnsafe(what) })}
            </h3>
            {commands.length > 0 && (
              <ul className="mt-1 flex flex-col gap-1.5">
                {commands.map((c) => (
                  <CommandRow key={c.id} command={c} now={now} />
                ))}
              </ul>
            )}
          </div>
        )}
        {subagentCount > 0 && (
          <div className="mt-2">
            <h3 className="mb-1 text-[12px] text-fg-muted">
              {t('chat.subagent.runningCount', { count: subagentCount })}
            </h3>
            <SubagentTree
              tree={{ nodes: subagents }}
              error={false}
              now={now}
              onOpen={onOpen}
            />
          </div>
        )}
      </section>
    </div>
  )
}

function CommandRow({
  command,
  now,
}: {
  command: BackgroundCommand
  now: number
}) {
  const { t } = useT()
  const kind = t(KIND[command.kind] ?? KIND.shell)
  const since = command.startTs ? Date.parse(command.startTs) : Number.NaN
  const elapsed = Number.isNaN(since)
    ? undefined
    : formatElapsed(Math.max(0, Math.floor((now - since) / 1000)))
  return (
    <li className="flex min-w-0 items-start gap-2">
      <CircleDot
        size={14}
        aria-hidden="true"
        className="mt-0.5 shrink-0 text-accent"
      />
      <div className="min-w-0 flex-1">
        <p className="truncate text-[13px] text-fg">
          {visibleUnsafe(command.title) || t('chat.running.untitled')}
        </p>
        <p className="text-[11.5px] text-fg-muted tabular-nums">
          {elapsed ? `${kind} · ${elapsed}` : kind}
        </p>
      </div>
    </li>
  )
}
