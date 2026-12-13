import { ChevronDown, ChevronRight, CircleDot, History, X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useChatColumn } from '../hooks/use-chat-column'
import {
  type ChatEnded,
  useChatRunning,
  useChatRunningOpen,
} from '../hooks/use-chat-running'
import type { BackgroundCommand, SubagentNode } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { AgentStatus } from '../types/session'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { formatElapsed } from './chat-activity-row'
import { useServerSeconds } from './chat-subagents'
import {
  formatTokens,
  SUBAGENT_STATUS,
  SubagentStatusIcon,
  SubagentTree,
} from './subagent-tree'
import { FOCUS_RING, IconButton } from './ui/button'
import { IconMotion } from './ui/icon-motion'

// Settings → Appearance → Running work in the composer: what runs beside the
// conversation (background commands a finished turn left running, running
// subagents) as one chip in the composer's row of buttons, which opens a
// card above the composer listing them, then the last ones to end. With only
// ended ones left the chip stays, dimmed, to open them. Off, the
// conversation's last row says what still runs in the background and a strip
// lists the subagents.

export const CHAT_RUNNING_CARD_ID = 'chat-running-card'

interface Where {
  paneId: string | undefined
  agentName: string | undefined
  status: AgentStatus | undefined
}

// The chip: "● 1 shell · 2 subagents"; dimmed, "3 ended", while only ended
// ones are left; nothing before anything ran
export function ChatRunningChip({ paneId, agentName, status }: Where) {
  const { t } = useT()
  const { what, subagentCount, running, ended } = useChatRunning(
    paneId,
    agentName,
    status,
  )
  const [open, setOpen] = useChatRunningOpen(paneId)
  if (!running && !ended.length) return null
  const parts = [
    what && visibleUnsafe(what),
    subagentCount > 0 && t('chat.running.subagents', { count: subagentCount }),
  ].filter(Boolean)
  const label = running
    ? parts.join(' · ')
    : t('chat.running.endedChip', { count: ended.length })
  const tone = open
    ? 'border-accent text-fg'
    : running
      ? 'border-border text-fg-muted hover:text-fg'
      : 'border-border/60 text-fg-subtle hover:text-fg-muted'
  return (
    <>
      {/* The count is read out as it changes; a live region inside the
        button would leave the button without a name */}
      {running && (
        <span role="status" className="sr-only">
          {t('chat.running.status', { what: label })}
        </span>
      )}
      <button
        type="button"
        data-testid="chat-running-chip"
        data-running={running ? '' : undefined}
        aria-expanded={open}
        aria-controls={CHAT_RUNNING_CARD_ID}
        title={t(running ? 'chat.running.open' : 'chat.running.openEnded')}
        onClick={() => setOpen(!open)}
        className={`flex h-8 min-w-0 max-w-[60%] items-center gap-1.5 rounded-full border px-2.5 text-[12px] focus-visible:outline-2 focus-visible:outline-accent ${tone}`}
      >
        {running ? (
          <IconMotion motion="pulse">
            <span
              aria-hidden="true"
              className="size-1.5 shrink-0 rounded-full bg-warning"
            />
          </IconMotion>
        ) : (
          <History size={12} aria-hidden="true" className="shrink-0" />
        )}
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
// onOpen is given), then what ended last, folded while something runs. It
// closes with Esc, its button, the chip, a tap outside it, and by itself once
// there is nothing to show.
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
  const { what, commands, subagents, subagentCount, running, ended } =
    useChatRunning(paneId, agentName, status)
  const [open, setOpen] = useChatRunningOpen(paneId)
  // The ended ones' fold: open while nothing runs, unless the user chose
  const [unfold, setUnfold] = useState<boolean | null>(null)
  const showEnded = unfold ?? !running
  const any = running || ended.length > 0
  useEffect(() => {
    if (open && !any) setOpen(false)
  }, [open, any, setOpen])
  const cardRef = useRef<HTMLElement>(null)
  // A tap outside closes it; not one on the chip, whose own click toggles it
  useEffect(() => {
    if (!open) return
    const onDown = (e: PointerEvent) => {
      const target = e.target as Element | null
      if (cardRef.current?.contains(target)) return
      if (target?.closest?.(`[aria-controls="${CHAT_RUNNING_CARD_ID}"]`)) return
      setOpen(false)
    }
    document.addEventListener('pointerdown', onDown)
    return () => document.removeEventListener('pointerdown', onDown)
  }, [open, setOpen])
  const now = useServerSeconds(open && running, clockOffset)
  if (!open || !any) return null
  return (
    <div className="shrink-0 px-2 pt-1">
      <section
        ref={cardRef}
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
        {!running && (
          <p className="mt-1 text-[12px] text-fg-muted">
            {t('chat.running.nothing')}
          </p>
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
        {ended.length > 0 && (
          <div className="mt-2">
            <h3>
              <button
                type="button"
                aria-expanded={showEnded}
                onClick={() => setUnfold(!showEnded)}
                className={`flex items-center gap-1 rounded-sm text-[12px] text-fg-muted hover:text-fg ${FOCUS_RING}`}
              >
                {showEnded ? (
                  <ChevronDown size={14} aria-hidden="true" />
                ) : (
                  <ChevronRight size={14} aria-hidden="true" />
                )}
                {t('chat.running.ended', { count: ended.length })}
              </button>
            </h3>
            {showEnded && (
              <ul className="mt-1 flex flex-col gap-1.5">
                {ended.map((e) => (
                  <EndedRow key={e.key} item={e} onOpen={onOpen} />
                ))}
              </ul>
            )}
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

// How long something ran, "5m 25s", from its start and end times
function took(startTs?: string, endTs?: string) {
  const start = startTs ? Date.parse(startTs) : Number.NaN
  const end = endTs ? Date.parse(endTs) : Number.NaN
  if (Number.isNaN(start) || Number.isNaN(end)) return undefined
  return formatElapsed(Math.max(0, Math.floor((end - start) / 1000)))
}

// An ended command or subagent: its status icon, its description (or
// command, or type), then its kind or type, how long it ran and, for a
// subagent, the tokens of its last request. A subagent's row opens its
// conversation when onOpen is given.
function EndedRow({
  item,
  onOpen,
}: {
  item: ChatEnded
  onOpen?: (node: SubagentNode) => void
}) {
  const { t } = useT()
  const { word } = SUBAGENT_STATUS[item.status]
  const { command, node } = item
  const title = command
    ? visibleUnsafe(command.title) || t('chat.running.untitled')
    : visibleUnsafe(item.node.description || item.node.type)
  const facts = [
    command
      ? t(KIND[command.kind] ?? KIND.shell)
      : visibleUnsafe(item.node.type),
    took(item.startTs, item.endTs),
    node?.tokens &&
      t('chat.activity.tokens', { tokens: formatTokens(node.tokens) }),
  ]
    .filter(Boolean)
    .join(' · ')
  const row = (
    <>
      <SubagentStatusIcon status={item.status} size={14} label={t(word)} />
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="truncate text-[13px] text-fg">{title}</span>
        <span className="truncate text-[11.5px] text-fg-muted tabular-nums">
          {facts}
        </span>
      </span>
    </>
  )
  return (
    <li className="flex min-w-0 items-start gap-2">
      {node && onOpen ? (
        <button
          type="button"
          onClick={() => onOpen(node)}
          aria-label={
            node.description
              ? t('chat.subagent.open', {
                  type: visibleUnsafe(node.type),
                  description: visibleUnsafe(node.description),
                })
              : t('chat.subagent.openNoDesc', {
                  type: visibleUnsafe(node.type),
                })
          }
          className={`flex w-full min-w-0 cursor-pointer items-start gap-2 rounded-sm text-left hover:bg-surface ${FOCUS_RING}`}
        >
          {row}
        </button>
      ) : (
        row
      )}
    </li>
  )
}
