import { CircleAlert, CircleCheck, CircleDot, CircleStop } from 'lucide-react'
import type { SubagentNode, Subagents } from '../hooks/use-mux-api'
import { LANGUAGES, type Locale } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { FOCUS_RING } from './ui/button'
import { IconMotion } from './ui/icon-motion'
import { Skeleton } from './ui/skeleton'

// At most this many subagents are drawn; the rest are counted.
export const SUBAGENT_TREE_MAX = 20

// Each status has its own icon. A running one glows slowly (opacity only,
// IconMotion), still when the user asks for reduced motion, so it is not
// shaped like a spinner: one that never turns reads as frozen.
export const SUBAGENT_STATUS = {
  running: {
    Icon: CircleDot,
    className: 'text-warning',
    word: 'chat.subagent.running',
    motion: 'pulse',
  },
  done: {
    Icon: CircleCheck,
    className: 'text-success',
    word: 'chat.subagent.done',
  },
  stopped: {
    Icon: CircleStop,
    className: 'text-fg-muted',
    word: 'chat.subagent.stopped',
  },
  error: {
    Icon: CircleAlert,
    className: 'text-danger',
    word: 'chat.subagent.failed',
  },
} as const

// A subagent's status icon: read out as label when one is given, else
// hidden from a screen reader (the row says it)
export function SubagentStatusIcon({
  status,
  size,
  label,
}: {
  status: keyof typeof SUBAGENT_STATUS
  size: number
  label?: string
}) {
  const style = SUBAGENT_STATUS[status]
  const icon = (
    <style.Icon
      size={size}
      {...(label
        ? { role: 'img', 'aria-label': label }
        : { 'aria-hidden': true })}
      className={`mt-0.5 shrink-0 ${style.className}`}
    />
  )
  return 'motion' in style ? (
    <IconMotion motion={style.motion}>{icon}</IconMotion>
  ) : (
    icon
  )
}

// Every node of nodes, depth first, in the order they are drawn.
export function flattenSubagents(nodes: readonly SubagentNode[]) {
  const out: SubagentNode[] = []
  const walk = (list: readonly SubagentNode[]) => {
    for (const n of list) {
      out.push(n)
      walk(n.children)
    }
  }
  walk(nodes)
  return out
}

// "3 subagents, 1 running", or undefined when there are none.
export function subagentSummary(
  tree: Subagents | undefined,
  t: Translate<MessageKey>,
): string | undefined {
  const all = flattenSubagents(tree?.nodes ?? [])
  if (!all.length) return undefined
  const running = all.filter((n) => n.status === 'running').length
  return running
    ? t('chat.subagent.countRunning', { count: all.length, running })
    : t('chat.subagent.count', { count: all.length })
}

// How long a subagent ran, or has been running: "42 s", "3 min", "2 h".
export function subagentDuration(
  n: SubagentNode,
  now: number,
  t: Translate<MessageKey>,
): string | undefined {
  const start = n.startTs ? Date.parse(n.startTs) : Number.NaN
  const end = n.endTs ? Date.parse(n.endTs) : n.status === 'running' ? now : NaN
  if (!Number.isFinite(start) || !Number.isFinite(end)) return undefined
  const s = Math.max(0, Math.round((end - start) / 1000))
  if (s < 60) return t('chat.subagent.seconds', { n: s })
  if (s < 3600) return t('chat.subagent.minutes', { n: Math.floor(s / 60) })
  return t('chat.subagent.hours', { n: Math.floor(s / 3600) })
}

// What a row says of a subagent after its type: "running · 3 min · 12k
// tokens".
export function subagentFacts(
  n: SubagentNode,
  now: number,
  t: Translate<MessageKey>,
  locale: Locale,
): string {
  const { word } = SUBAGENT_STATUS[n.status]
  const took = subagentDuration(n, now, t)
  const tokens =
    n.tokens && t('chat.activity.tokens', { tokens: formatTokens(n.tokens) })
  return [
    n.statusGuessed
      ? `${t(word)}${LANGUAGES[locale].sentenceGap}${t('chat.subagent.guessed')}`
      : t(word),
    took,
    tokens,
  ]
    .filter(Boolean)
    .join(' · ')
}

// A token count the way a card has room for it: 950, 12.3k, 184k, 1.2M.
export function formatTokens(n: number): string {
  if (n < 1000) return String(n)
  if (n < 10_000) return `${(n / 1000).toFixed(1)}k`
  if (n < 1_000_000) return `${Math.round(n / 1000)}k`
  return `${(n / 1_000_000).toFixed(1)}M`
}

interface Props {
  tree?: Subagents
  error: boolean
  // Server time (ms)
  now: number
  // Opens a subagent's conversation: each row is then a button
  onOpen?: (node: SubagentNode) => void
}

// The subagents of a Claude session, indented by depth.
export function SubagentTree({ tree, error, now, onOpen }: Props) {
  const { t, locale } = useT()
  if (!tree) {
    return error ? (
      <p className="text-[12px] text-fg-muted">
        {t('chat.subagent.readFailed')}
      </p>
    ) : (
      <Skeleton className="h-4 w-1/2" />
    )
  }
  const all = flattenSubagents(tree.nodes)
  if (!all.length) {
    return (
      <p className="text-[12px] text-fg-muted">{t('chat.subagent.none')}</p>
    )
  }
  const shown = all.slice(0, SUBAGENT_TREE_MAX)
  const more = all.length - shown.length
  return (
    <div className="flex flex-col gap-1">
      <ul aria-label={t('chat.subagent.list')} className="flex flex-col gap-1">
        {shown.map((n) => {
          const row = (
            <>
              <SubagentStatusIcon status={n.status} size={13} />
              <span className="flex min-w-0 flex-col">
                <span className="flex min-w-0 items-center gap-1">
                  <span className="truncate font-semibold text-fg">
                    {visibleUnsafe(n.type)}
                  </span>
                  <span className="shrink-0 text-fg-muted">
                    · {subagentFacts(n, now, t, locale)}
                  </span>
                </span>
                {n.description && (
                  <span className="truncate text-fg-muted">
                    {visibleUnsafe(n.description)}
                  </span>
                )}
                {n.lastTool && (
                  <span className="truncate font-mono text-[11px] text-fg-subtle">
                    {visibleUnsafe(n.lastTool)}
                  </span>
                )}
              </span>
            </>
          )
          return (
            <li
              key={n.id}
              data-status={n.status}
              className="flex min-w-0 items-start gap-1.5 border-l border-border pl-2 text-[12px]"
              style={{ marginLeft: `${(n.depth - 1) * 12}px` }}
            >
              {onOpen ? (
                <button
                  type="button"
                  onClick={() => onOpen(n)}
                  aria-label={
                    n.description
                      ? t('chat.subagent.open', {
                          type: visibleUnsafe(n.type),
                          description: visibleUnsafe(n.description),
                        })
                      : t('chat.subagent.openNoDesc', {
                          type: visibleUnsafe(n.type),
                        })
                  }
                  className={`flex w-full min-w-0 cursor-pointer items-start gap-1.5 rounded-sm pr-1 text-left transition-colors duration-(--duration-fast) ease-standard hover:bg-surface-raised ${FOCUS_RING}`}
                >
                  {row}
                </button>
              ) : (
                row
              )}
            </li>
          )
        })}
      </ul>
      {(more > 0 || tree.truncated) && (
        <p className="text-[12px] text-fg-subtle">
          {more > 0
            ? t('chat.subagent.more', { count: more })
            : t('chat.subagent.truncated')}
        </p>
      )}
    </div>
  )
}
