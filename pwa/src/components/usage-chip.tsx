import type { OverviewAccount, OverviewPane } from '../hooks/use-mux-api'
import { usePaneOverview } from '../hooks/use-pane-overview'
import { useSettings } from '../hooks/use-settings'
import { LANGUAGES, type Locale } from '../i18n'
import { useT } from '../i18n/i18n-context'
import {
  accountStale,
  type PlanLimitsMode,
  shownPercent,
} from '../utils/plan-limits'
import {
  percentLabel,
  type UsageLevel,
  usageLevel,
  windowLabel,
  windowRunning,
} from '../utils/usage-format'
import { FOCUS_RING } from './ui/button'

const LEVEL_CHIP: Record<UsageLevel, string> = {
  normal: 'border-border text-fg-muted',
  warning: 'border-warning/60 text-warning',
  danger: 'border-danger/60 text-danger',
}

interface Part {
  // "ctx", or the limit window ("7d")
  name: string
  // What it measures: the context, or a rate limit window (read aloud as
  // "Codex 7d limit")
  kind: 'context' | 'limit'
  // What is shown: the share used, or of a limit in remaining mode the
  // share left
  percent: number
  // The share used, which colours the chip
  used: number
  // A limit shown as the share left
  left?: boolean
  exact: boolean
}

// What the chip has to say about a pane: its context share, and the fullest
// rate limit window of the account it uses, left out when its numbers are
// stale, every window has reset since, or plan limits are off.
export function usageParts(
  pane: OverviewPane | undefined,
  accounts: readonly OverviewAccount[],
  now: number,
  mode: PlanLimitsMode = 'used',
): Part[] {
  const parts: Part[] = []
  const u = pane?.usage
  if (u?.contextWindow && u.contextPercent !== undefined) {
    parts.push({
      name: 'ctx',
      kind: 'context',
      percent: u.contextPercent,
      used: u.contextPercent,
      exact: u.exact !== false,
    })
  }
  const account =
    pane?.accountKey && mode !== 'off'
      ? accounts.find((a) => a.key === pane.accountKey)
      : undefined
  const fresh = account && !accountStale(account, now)
  const running = fresh
    ? account.windows.filter((w) => windowRunning(w.resetsAt, now))
    : []
  const fullest = running.reduce<(typeof running)[number] | undefined>(
    (a, b) => (!a || b.usedPercent > a.usedPercent ? b : a),
    undefined,
  )
  if (fullest) {
    const name = windowLabel(fullest.windowMinutes)
    parts.push({
      name,
      kind: 'limit',
      percent: shownPercent(fullest.usedPercent, mode),
      used: fullest.usedPercent,
      ...(mode === 'remaining' && { left: true }),
      exact: true,
    })
  }
  return parts
}

type T = ReturnType<typeof useT>['t']

// What the chip says about its parts: the level of the fuller one, the
// text it shows ("ctx 72% · 7d 95%") and the text read aloud.
export function usageSummary(parts: Part[], t: T, locale: Locale) {
  const level = usageLevel(Math.max(...parts.map((p) => p.used)))
  const shown = (p: Part) =>
    p.left
      ? t('shell.accounts.left', { percent: percentLabel(p.percent) })
      : percentLabel(p.percent, p.exact)
  const text = parts.map((p) => `${p.name} ${shown(p)}`).join(' · ')
  const spoken = parts
    .map((p) =>
      t(p.kind === 'context' ? 'shell.usage.context' : 'shell.usage.limit', {
        name: p.name,
        percent: shown(p),
      }),
    )
    .join(LANGUAGES[locale].comma)
  return { level, text, spoken }
}

interface Props {
  pane: OverviewPane | undefined
  accounts: readonly OverviewAccount[]
  // Mobile: only the fuller of the two, the header has no room for both
  isMobile: boolean
  // Opens the overview; unset, the chip only shows
  onOpen?: () => void
}

// A small chip of how full the open pane's agent is: "ctx 72% · 7d 95%",
// coloured by the fuller part. Nothing until the overview has read it.
export function UsageChip({ pane, accounts, isMobile, onOpen }: Props) {
  const { t, locale } = useT()
  const { settings } = useSettings()
  const all = usageParts(pane, accounts, Date.now(), settings.planLimitsMode)
  if (all.length === 0) return null
  const { level, text, spoken } = usageSummary(
    isMobile ? [all.reduce((a, b) => (b.used > a.used ? b : a))] : all,
    t,
    locale,
  )
  // The frame and size of the view switcher beside it, so both line up
  const frame = `flex shrink-0 rounded-control border bg-surface p-0.5 ui-native:rounded-full ui-native:border-0 ${LEVEL_CHIP[level]}`
  const inner =
    'flex h-7 items-center rounded-[calc(var(--radius-control)-2px)] px-2.5 text-[12px] tabular-nums pointer-coarse:h-9 ui-native:rounded-full ui-terminal:font-label'
  return onOpen ? (
    <button
      type="button"
      onClick={onOpen}
      aria-label={t('shell.usage.openLabel', { usage: spoken })}
      title={t('shell.usage.openTitle')}
      data-level={level}
      className={`group ${frame} ${FOCUS_RING}`}
    >
      <span className={`${inner} group-hover:bg-surface-raised`}>{text}</span>
    </button>
  ) : (
    <span
      role="note"
      aria-label={t('shell.usage.label', { usage: spoken })}
      data-level={level}
      className={frame}
    >
      <span className={inner}>{text}</span>
    </span>
  )
}

interface HeaderProps {
  // The pane the header shows, and whether an agent runs in it
  paneId?: string
  hasAgent?: boolean
  // The setting: off, nothing is shown or read
  enabled: boolean
  // Milliseconds between reads of the overview
  pollInterval: number
  isMobile: boolean
  // Opens the overview on this pane's card
  onOpen?: (paneId: string) => void
}

// The chip for the header: reads its pane's overview only while it is on
// and the pane runs an agent.
export function HeaderUsageChip({
  paneId,
  hasAgent,
  enabled,
  pollInterval,
  isMobile,
  onOpen,
}: HeaderProps) {
  const { settings } = useSettings()
  const on = enabled && !!hasAgent && !!paneId
  const overview = usePaneOverview(
    paneId,
    pollInterval,
    on,
    settings.planLimitsMode !== 'off',
  )
  if (!overview) return null
  return (
    <UsageChip
      pane={overview.panes.find((p) => p.paneId === paneId)}
      accounts={overview.accounts ?? []}
      isMobile={isMobile}
      onOpen={onOpen && paneId ? () => onOpen(paneId) : undefined}
    />
  )
}
