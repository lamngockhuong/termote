import { agentLabel } from '../chat-agents'
import type { OverviewAccount } from '../hooks/use-mux-api'
import { useSettings } from '../hooks/use-settings'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { formatAgo } from '../utils/format-ago'
import {
  accountStale,
  type PlanLimitsMode,
  resetIn,
  shownPercent,
  windowName,
} from '../utils/plan-limits'
import { visibleUnsafe } from '../utils/unsafe-chars'
import {
  percentLabel,
  resetLabel,
  usageLevel,
  windowRunning,
} from '../utils/usage-format'
import { Skeleton } from './ui/skeleton'
import { UsageMeter } from './usage-meter'

interface Props {
  accounts: readonly OverviewAccount[]
  // Server time (ms)
  now: number
  // row: one line per account (the overview); stack: a block each, one line
  // per window (the plan limits popover)
  layout?: 'row' | 'stack'
  // The agents whose accounts the server is still asking a provider for: a
  // loading row each, unless an account of that agent is already shown
  loading?: readonly OverviewAccount['agent'][]
}

const STATE_TEXT: Record<string, MessageKey> = {
  expired: 'shell.planLimits.state.expired',
  unreadable: 'shell.planLimits.state.unreadable',
  unavailable: 'shell.planLimits.state.unavailable',
}

const SOURCE_TEXT: Record<string, MessageKey> = {
  api: 'shell.planLimits.source.api',
  statusline: 'shell.planLimits.source.statusline',
  transcript: 'shell.planLimits.source.transcript',
}

// The rate limits of every Claude and Codex account: a bar per window with
// when it resets, the share used or left as Settings says (nothing when it
// is off), what went wrong reading them and how old they are. Numbers older
// than USAGE_STALE_MS are dimmed; a window past its reset is left out.
// Nothing without an account, unless one is still loading.
export function AccountUsageStrip({
  accounts,
  now,
  layout = 'row',
  loading = [],
}: Props) {
  const { t, locale } = useT()
  const { settings } = useSettings()
  const mode: PlanLimitsMode = settings.planLimitsMode
  const waiting = loading.filter(
    (agent) => !accounts.some((a) => a.agent === agent),
  )
  if ((accounts.length === 0 && waiting.length === 0) || mode === 'off')
    return null
  const stack = layout === 'stack'
  return (
    <section
      aria-label={t('shell.accounts')}
      className="mb-3 flex flex-col gap-2 rounded-panel border border-border bg-surface px-3 py-2 text-[12px] ui-terminal:bg-bg"
    >
      {accounts.map((a) => {
        const updated = a.updatedAt ? Date.parse(a.updatedAt) : Number.NaN
        const known = Number.isFinite(updated)
        const stale = accountStale(a, now)
        const agent = agentLabel(a.agent)
        const state = a.state && STATE_TEXT[a.state]
        const windows = a.windows.filter((w) => windowRunning(w.resetsAt, now))
        return (
          <div
            key={a.key}
            data-stale={stale || undefined}
            data-agent={a.agent}
            data-state={a.state}
            className={`flex min-w-0 ${stack ? 'flex-col gap-1.5' : 'flex-wrap items-center gap-x-4 gap-y-1.5'} ${stale ? 'opacity-60' : ''}`}
          >
            <span className="min-w-0 shrink-0 truncate">
              <span className="font-semibold text-fg">{agent}</span>
              {a.plan && (
                <span className="text-fg-muted">
                  {' '}
                  · {visibleUnsafe(a.plan)}
                </span>
              )}
              {a.email && (
                <span className="text-fg-subtle">
                  {' '}
                  {visibleUnsafe(a.email)}
                </span>
              )}
            </span>
            {state && (
              <span role="note" className="text-warning">
                {t(state, { agent })}
              </span>
            )}
            {windows.map((w, i) => {
              const name = windowName(w, t)
              const shown = shownPercent(w.usedPercent, mode)
              const pct = percentLabel(shown)
              const reset = stack
                ? (resetIn(w.resetsAt, now, t) ??
                  resetLabel(w.resetsAt, now, t, locale))
                : resetLabel(w.resetsAt, now, t, locale)
              const left = mode === 'remaining'
              const value = reset
                ? t(
                    left
                      ? 'shell.accounts.leftReset'
                      : 'shell.accounts.usedReset',
                    { percent: pct, reset },
                  )
                : t(left ? 'shell.accounts.left' : 'shell.accounts.used', {
                    percent: pct,
                  })
              return (
                <span
                  // biome-ignore lint/suspicious/noArrayIndexKey: two windows may share a name; the spans hold no state
                  key={`${i}-${name}`}
                  data-window={w.kind ?? w.windowMinutes}
                  className={`flex min-w-0 items-center gap-1.5 ${stack ? 'w-full' : ''}`}
                >
                  <span
                    className={`shrink-0 text-fg-muted ${stack ? 'w-28 truncate' : ''}`}
                  >
                    {name}
                  </span>
                  <UsageMeter
                    percent={shown}
                    level={usageLevel(w.usedPercent)}
                    label={t('shell.accounts.limit', { agent, name })}
                    valueText={value}
                    className={`${stack ? 'min-w-12 flex-1' : 'w-16'} shrink-0`}
                  />
                  <span className="shrink-0 tabular-nums text-fg">
                    {left ? t('shell.accounts.left', { percent: pct }) : pct}
                  </span>
                  {reset && (
                    <span className="truncate text-fg-subtle">{reset}</span>
                  )}
                </span>
              )
            })}
            {(known || (stack && a.source)) && (
              <span className="shrink-0 text-fg-subtle">
                {[
                  known &&
                    t('shell.accounts.updated', {
                      ago: formatAgo(Math.max(0, now - updated), t),
                    }),
                  stack && a.source && SOURCE_TEXT[a.source]
                    ? t(SOURCE_TEXT[a.source])
                    : '',
                ]
                  .filter(Boolean)
                  .join(' · ')}
              </span>
            )}
          </div>
        )
      })}
      {waiting.map((agent) => (
        <div
          key={`loading-${agent}`}
          role="status"
          aria-label={t('shell.planLimits.loading')}
          data-agent={agent}
          data-loading="true"
          className={`flex min-w-0 ${stack ? 'flex-col gap-1.5' : 'items-center gap-4'}`}
        >
          <span className="shrink-0 font-semibold text-fg">
            {agentLabel(agent)}
          </span>
          <span aria-hidden="true" className="flex items-center gap-1.5">
            <Skeleton className={`h-3 ${stack ? 'w-28' : 'w-12'}`} />
            <Skeleton className={`h-1 ${stack ? 'flex-1' : 'w-16'}`} />
          </span>
        </div>
      ))}
    </section>
  )
}
