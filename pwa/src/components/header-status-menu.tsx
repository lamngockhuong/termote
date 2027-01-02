import { ChevronRight, Gauge } from 'lucide-react'
import { type MouseEvent, useCallback, useRef, useState } from 'react'
import { useOverviewAccounts } from '../hooks/use-agent-overview'
import { useHostStats } from '../hooks/use-host-stats'
import type { OverviewAccount } from '../hooks/use-mux-api'
import { usePaneOverview } from '../hooks/use-pane-overview'
import { useSettings } from '../hooks/use-settings'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { UsageLevel } from '../utils/usage-format'
import { hostSummary } from './host-chip'
import { HostSheet } from './host-sheet'
import {
  HeaderPopover,
  PlanLimitsBody,
  planChipParts,
} from './plan-limits-chip'
import { FOCUS_RING } from './ui/button'
import { usageParts, usageSummary } from './usage-chip'

const DOT: Record<UsageLevel, string> = {
  normal: 'bg-fg-muted',
  warning: 'bg-warning',
  danger: 'bg-danger',
}

const RANK: Record<UsageLevel, number> = { normal: 0, warning: 1, danger: 2 }

const NO_ACCOUNTS: readonly OverviewAccount[] = []

interface Props {
  // The pane the header shows, and whether an agent runs in it
  paneId?: string
  hasAgent?: boolean
  // Milliseconds between reads of the overview
  pollInterval: number
  // Opens the overview on this pane's card
  onOpenPane?: (paneId: string) => void
}

// A phone's header has no room for the host, agent usage and plan limits
// chips side by side: one gauge button, its dot coloured by the fullest of
// them, opens a popover with each. Plan limits off, nothing reads them (no
// overview poll asking the providers for this browser).
export function HeaderStatusMenu(props: Props) {
  const { settings } = useSettings()
  return settings.planLimitsMode === 'off' ? (
    <StatusMenu {...props} accounts={NO_ACCOUNTS} />
  ) : (
    <WithPlanLimits {...props} />
  )
}

function WithPlanLimits(props: Props) {
  const { accounts } = useOverviewAccounts(props.pollInterval)
  return <StatusMenu {...props} accounts={accounts} />
}

function StatusMenu({
  paneId,
  hasAgent,
  pollInterval,
  onOpenPane,
  accounts,
}: Props & { accounts: readonly OverviewAccount[] }) {
  const { t, locale } = useT()
  const { settings } = useSettings()
  const mode = settings.planLimitsMode
  const [hostOpen, setHostOpen] = useState(false)
  // Where the open popover hangs from; null while it is closed
  const [anchor, setAnchor] = useState<DOMRect | null>(null)
  const [hold, setHold] = useState(false)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const stats = useHostStats(settings.showHostChip || hostOpen)
  const usageOn = settings.showUsageChip && !!hasAgent && !!paneId
  const overview = usePaneOverview(
    paneId,
    pollInterval,
    usageOn,
    mode !== 'off',
  )
  const close = useCallback(() => {
    setAnchor(null)
    setHold(false)
    buttonRef.current?.focus()
  }, [])
  const now = Date.now()

  const host =
    settings.showHostChip && stats ? hostSummary(stats, t, locale) : null
  const parts =
    usageOn && overview
      ? usageParts(
          overview.panes.find((p) => p.paneId === paneId),
          overview.accounts ?? [],
          now,
          mode,
        )
      : []
  const usage = parts.length > 0 ? usageSummary(parts, t, locale) : null
  const plan =
    mode !== 'off' && accounts.length > 0
      ? planChipParts(accounts, settings.planLimitsWindow, now)
      : null
  const sheet = (
    <HostSheet
      isOpen={hostOpen}
      onClose={() => setHostOpen(false)}
      stats={stats}
    />
  )
  if (!host && !usage && !plan) return sheet

  const level = [host?.level, usage?.level, plan?.level].reduce<UsageLevel>(
    (a, l) => (l && RANK[l] > RANK[a] ? l : a),
    'normal',
  )
  const summary = [
    host && t('shell.host.label', { stats: host.all }),
    usage && t('shell.usage.label', { usage: usage.spoken }),
    plan && t('shell.planLimits.title'),
  ]
    .filter(Boolean)
    .join(LANGUAGES[locale].semicolon)
  const label = t('shell.statusMenu.label', { summary })
  const toggle = (e: MouseEvent<HTMLButtonElement>) => {
    const rect = e.currentTarget.getBoundingClientRect()
    setAnchor((a) => (a ? null : rect))
  }
  const row = `flex min-h-9 w-full items-center gap-2 rounded-control px-2 text-left hover:bg-surface-raised ${FOCUS_RING}`
  return (
    <>
      <button
        ref={buttonRef}
        type="button"
        onClick={toggle}
        aria-label={label}
        title={label}
        aria-expanded={anchor !== null}
        aria-haspopup="dialog"
        data-testid="header-status-menu"
        data-level={level}
        className={`group flex shrink-0 rounded-control border border-border bg-surface p-0.5 ui-native:rounded-full ui-native:border-0 ${FOCUS_RING}`}
      >
        <span className="relative flex h-7 items-center rounded-[calc(var(--radius-control)-2px)] px-2 text-fg-muted group-hover:bg-surface-raised pointer-coarse:h-9 ui-native:rounded-full">
          <Gauge size={16} aria-hidden="true" />
          <span
            aria-hidden="true"
            className={`absolute right-1 top-1 size-2 rounded-full ${DOT[level]} pointer-coarse:top-1.5`}
          />
        </span>
      </button>
      {anchor && (
        <HeaderPopover
          anchor={anchor}
          placement="below"
          label={t('shell.statusMenu.title')}
          hold={hold}
          trigger={buttonRef}
          testId="header-status-popover"
          onClose={close}
        >
          {(host || usage) && (
            <div
              className={`-mx-2 flex flex-col gap-0.5 ${plan ? 'border-b border-border pb-2' : ''}`}
            >
              {host && (
                <button
                  type="button"
                  onClick={() => {
                    setAnchor(null)
                    setHostOpen(true)
                  }}
                  aria-label={t('shell.host.openLabel', { stats: host.all })}
                  className={row}
                >
                  <span className="shrink-0 font-semibold text-fg-muted">
                    {t('shell.host.title')}
                  </span>
                  <span className="min-w-0 flex-1 truncate text-right tabular-nums text-fg">
                    {host.all}
                  </span>
                  <ChevronRight
                    size={14}
                    aria-hidden="true"
                    className="shrink-0 text-fg-subtle"
                  />
                </button>
              )}
              {usage &&
                (onOpenPane && paneId ? (
                  <button
                    type="button"
                    onClick={() => {
                      setAnchor(null)
                      onOpenPane(paneId)
                    }}
                    aria-label={t('shell.usage.openLabel', {
                      usage: usage.spoken,
                    })}
                    className={row}
                  >
                    <UsageRow text={usage.text} />
                    <ChevronRight
                      size={14}
                      aria-hidden="true"
                      className="shrink-0 text-fg-subtle"
                    />
                  </button>
                ) : (
                  <div
                    role="note"
                    aria-label={t('shell.usage.label', {
                      usage: usage.spoken,
                    })}
                    className="flex min-h-9 items-center gap-2 px-2"
                  >
                    <UsageRow text={usage.text} />
                  </div>
                ))}
            </div>
          )}
          {plan && <PlanLimitsBody accounts={accounts} onHold={setHold} />}
        </HeaderPopover>
      )}
      {sheet}
    </>
  )
}

function UsageRow({ text }: { text: string }) {
  const { t } = useT()
  return (
    <>
      <span className="shrink-0 font-semibold text-fg-muted">
        {t('shell.statusMenu.pane')}
      </span>
      <span className="min-w-0 flex-1 truncate text-right tabular-nums text-fg">
        {text}
      </span>
    </>
  )
}
