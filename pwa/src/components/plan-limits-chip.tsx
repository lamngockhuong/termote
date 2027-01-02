import { Gauge, RefreshCw } from 'lucide-react'
import {
  type CSSProperties,
  type KeyboardEvent,
  type MouseEvent,
  type ReactNode,
  type RefObject,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'
import { agentLabel } from '../chat-agents'
import { useOverviewAccounts } from '../hooks/use-agent-overview'
import {
  fetchPlanLimits,
  type OverviewAccount,
  type PlanLimitsStatus,
  refreshPlanLimits,
  setPlanLimitsConsent,
} from '../hooks/use-mux-api'
import { useSettings } from '../hooks/use-settings'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import {
  accountStale,
  type PlanLimitsMode,
  pickWindow,
  planLimitsErrorText,
  shownPercent,
  windowName,
} from '../utils/plan-limits'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { percentLabel, usageLevel } from '../utils/usage-format'
import { AccountUsageStrip } from './account-usage-strip'
import { FOCUS_RING } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'
import { Skeleton } from './ui/skeleton'
import { UsageMeter } from './usage-meter'

const DOT: Record<string, string> = {
  normal: 'bg-fg-muted',
  warning: 'bg-warning',
  danger: 'bg-danger',
}

interface Props {
  // full: the expanded sidebar's footer, one bar per agent; rail: the
  // collapsed sidebar's icon with a dot; header: a compact chip where there
  // is no sidebar (a phone, focus mode, a panel over the whole window)
  variant: 'full' | 'rail' | 'header'
  // Milliseconds between reads of the overview (the session list's)
  pollInterval: number
}

// One account per agent for the chip: the fresh one with the fullest
// window, else the first.
function chipAccounts(accounts: readonly OverviewAccount[], now: number) {
  const out: OverviewAccount[] = []
  for (const agent of ['claude', 'codex'] as const) {
    const of = accounts.filter((a) => a.agent === agent)
    const fresh = of.filter((a) => !accountStale(a, now))
    const pick = (fresh.length ? fresh : of)[0]
    if (pick) out.push(pick)
  }
  return out
}

// The chip's parts, the agents with a window to show, and its level: the
// fullest fresh window's.
export function planChipParts(
  accounts: readonly OverviewAccount[],
  windowSetting: Parameters<typeof pickWindow>[1],
  now: number,
) {
  const shown = chipAccounts(accounts, now).map((a) => ({
    a,
    w: pickWindow(a, windowSetting, now),
    stale: accountStale(a, now),
  }))
  const parts = shown.flatMap(({ a, w, stale }) => (w ? [{ a, w, stale }] : []))
  const level = usageLevel(
    Math.max(0, ...parts.filter((p) => !p.stale).map((p) => p.w.usedPercent)),
  )
  return { shown, parts, level }
}

// The plan limits of every Claude and Codex account: a chip with the chosen
// window (Settings: weekly or session) of each agent, used or left, that
// opens a popover with every account's windows, a refresh, and the panes'
// directories waiting for a confirm. While the server is still asking a
// provider for an agent's account, a loading frame stands in for it. Hidden
// when plan limits are off or no account has any; off, it reads nothing either (no overview poll, so the
// server never asks the providers for this browser).
export function PlanLimitsChip(props: Props) {
  const { settings } = useSettings()
  if (settings.planLimitsMode === 'off') return null
  return <ShownPlanLimitsChip {...props} />
}

function ShownPlanLimitsChip({ variant, pollInterval }: Props) {
  const { t, locale } = useT()
  const { settings } = useSettings()
  const { accounts, accountsLoading } = useOverviewAccounts(pollInterval)
  const mode = settings.planLimitsMode
  // The agents still being asked for, with no account of theirs to show yet
  const loading = accountsLoading.filter(
    (agent) => !accounts.some((a) => a.agent === agent),
  )
  const busy = loading.length > 0
  // Where the open popover hangs from; null while it is closed
  const [anchor, setAnchor] = useState<DOMRect | null>(null)
  const open = anchor !== null
  const buttonRef = useRef<HTMLButtonElement>(null)
  const now = Date.now()
  if (accounts.length === 0 && !busy) return null
  const { shown, parts, level } = planChipParts(
    accounts,
    settings.planLimitsWindow,
    now,
  )
  const summary =
    parts
      .map((p) =>
        t(
          mode === 'remaining'
            ? 'shell.planLimits.chipPartLeft'
            : 'shell.planLimits.chipPartUsed',
          {
            agent: agentLabel(p.a.agent),
            window: windowName(p.w, t),
            percent: percentLabel(shownPercent(p.w.usedPercent, mode)),
          },
        ),
      )
      .join(LANGUAGES[locale].comma) ||
    t(busy ? 'shell.planLimits.chipLoading' : 'shell.planLimits.chipNone')
  const label = t('shell.planLimits.chipLabel', { summary })
  // One row per agent in the full chip: its account, else a loading frame
  const rows = (['claude', 'codex'] as const).flatMap(
    (
      agent,
    ): { agent: OverviewAccount['agent']; row?: (typeof shown)[number] }[] => {
      const row = shown.find((s) => s.a.agent === agent)
      if (row) return [{ agent, row }]
      return loading.includes(agent) ? [{ agent }] : []
    },
  )
  const toggle = (e: MouseEvent<HTMLButtonElement>) => {
    const rect = e.currentTarget.getBoundingClientRect()
    setAnchor((a) => (a ? null : rect))
  }
  const close = () => {
    setAnchor(null)
    buttonRef.current?.focus()
  }

  const button =
    variant === 'rail' ? (
      <button
        ref={buttonRef}
        type="button"
        onClick={toggle}
        aria-label={label}
        title={label}
        aria-expanded={open}
        aria-haspopup="dialog"
        aria-busy={busy || undefined}
        data-testid="plan-limits-chip"
        data-level={level}
        className={`relative flex size-10 items-center justify-center rounded-control text-fg-muted hover:bg-surface-raised pointer-coarse:size-touch ${FOCUS_RING}`}
      >
        <Gauge size={18} aria-hidden="true" />
        <span
          aria-hidden="true"
          className={`absolute right-1.5 top-1.5 size-2 rounded-full ${DOT[level]} ${busy && parts.length === 0 ? 'motion-safe:animate-pulse' : ''}`}
        />
      </button>
    ) : variant === 'header' ? (
      <button
        ref={buttonRef}
        type="button"
        onClick={toggle}
        aria-label={label}
        title={label}
        aria-expanded={open}
        aria-haspopup="dialog"
        aria-busy={busy || undefined}
        data-testid="plan-limits-chip"
        data-level={level}
        // The frame and size of the usage chip beside it, so both line up
        className={`group flex shrink-0 rounded-control border border-border bg-surface p-0.5 ui-native:rounded-full ui-native:border-0 ${FOCUS_RING}`}
      >
        <span className="flex h-7 items-center gap-1.5 rounded-[calc(var(--radius-control)-2px)] px-2 text-[12px] tabular-nums text-fg-muted group-hover:bg-surface-raised pointer-coarse:h-9 ui-native:rounded-full">
          <Gauge size={14} aria-hidden="true" />
          {parts.map((p) => (
            <span key={p.a.key} className={p.stale ? 'opacity-60' : ''}>
              {percentLabel(shownPercent(p.w.usedPercent, mode))}
            </span>
          ))}
          {loading.map((agent) => (
            <Skeleton key={agent} className="h-3 w-7" />
          ))}
        </span>
      </button>
    ) : (
      <button
        ref={buttonRef}
        type="button"
        onClick={toggle}
        aria-label={label}
        aria-expanded={open}
        aria-haspopup="dialog"
        aria-busy={busy || undefined}
        data-testid="plan-limits-chip"
        data-level={level}
        className={`flex w-full flex-col gap-1 rounded-control px-2 py-1.5 text-left text-[12px] hover:bg-surface-raised ${FOCUS_RING}`}
      >
        {rows.map(({ agent, row }) =>
          row ? (
            <ChipRow key={row.a.key} {...row} mode={mode} />
          ) : (
            <span
              key={`loading-${agent}`}
              data-agent={agent}
              data-loading="true"
              className="flex min-w-0 flex-col gap-0.5"
            >
              <span className="flex min-w-0 items-baseline justify-between gap-2">
                <span className="truncate text-fg-muted">
                  {agentLabel(agent)}
                </span>
                <Skeleton className="h-3 w-8 shrink-0" />
              </span>
              <Skeleton className="h-1" />
            </span>
          ),
        )}
      </button>
    )
  return (
    <>
      {button}
      {anchor && (
        <PlanLimitsPopover
          accounts={accounts}
          loading={loading}
          anchor={anchor}
          placement={variant === 'header' ? 'below' : 'above'}
          trigger={buttonRef}
          onClose={close}
        />
      )}
    </>
  )
}

// One agent's row in the full chip: its window used or left, and a bar.
function ChipRow({
  a,
  w,
  stale,
  mode,
}: ReturnType<typeof planChipParts>['shown'][number] & {
  mode: PlanLimitsMode
}) {
  const { t } = useT()
  return (
    <span
      data-agent={a.agent}
      className={`flex min-w-0 flex-col gap-0.5 ${stale ? 'opacity-60' : ''}`}
    >
      <span className="flex min-w-0 items-baseline justify-between gap-2">
        <span className="truncate text-fg-muted">
          {agentLabel(a.agent)}
          {w && <span className="text-fg-subtle"> · {windowName(w, t)}</span>}
        </span>
        <span className="shrink-0 tabular-nums text-fg">
          {w
            ? mode === 'remaining'
              ? t('shell.accounts.left', {
                  percent: percentLabel(shownPercent(w.usedPercent, mode)),
                })
              : percentLabel(w.usedPercent)
            : '—'}
        </span>
      </span>
      {w && (
        <span aria-hidden="true">
          <UsageMeter
            percent={shownPercent(w.usedPercent, mode)}
            level={usageLevel(w.usedPercent)}
            label=""
            valueText=""
          />
        </span>
      )}
    </span>
  )
}

interface PopoverProps {
  accounts: readonly OverviewAccount[]
  loading: readonly OverviewAccount['agent'][]
  anchor: DOMRect
  placement: 'above' | 'below'
  trigger: RefObject<HTMLElement | null>
  onClose: () => void
}

// The chip's popover: every account's windows, a refresh, and the panes'
// directories waiting for a confirm.
function PlanLimitsPopover({
  accounts,
  loading,
  onClose,
  ...at
}: PopoverProps) {
  const { t } = useT()
  const [hold, setHold] = useState(false)
  return (
    <HeaderPopover
      {...at}
      label={t('shell.planLimits.title')}
      hold={hold}
      testId="plan-limits-popover"
      onClose={onClose}
    >
      <PlanLimitsBody accounts={accounts} loading={loading} onHold={setHold} />
    </HeaderPopover>
  )
}

const FOCUSABLE =
  'button:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])'

interface HeaderPopoverProps {
  anchor: DOMRect
  placement: 'above' | 'below'
  label: string
  // A dialog of its own is open over it: a tap outside does not close it
  hold?: boolean
  // The button that opens it: a tap there is left to its own toggle, which
  // closes the popover, instead of closing it here first and opening it again
  trigger?: RefObject<HTMLElement | null>
  testId: string
  onClose: () => void
  children: ReactNode
}

// A popover fixed beside its button (a sidebar clips what overflows it),
// kept inside the window, focus kept inside it until Escape or a tap
// outside closes it.
export function HeaderPopover({
  anchor,
  placement,
  label,
  hold = false,
  trigger,
  testId,
  onClose,
  children,
}: HeaderPopoverProps) {
  const id = useId()
  const panelRef = useRef<HTMLDivElement>(null)
  // The panel's rendered width, measured before it paints
  const [width, setWidth] = useState<number | null>(null)
  useLayoutEffect(() => {
    setWidth(panelRef.current?.offsetWidth || null)
  }, [])
  useEffect(() => {
    panelRef.current?.focus({ preventScroll: true })
  }, [])
  useEffect(() => {
    const onDown = (e: PointerEvent) => {
      if (hold) return
      if (panelRef.current?.contains(e.target as Node)) return
      if (trigger?.current?.contains(e.target as Node)) return
      onClose()
    }
    document.addEventListener('pointerdown', onDown)
    return () => document.removeEventListener('pointerdown', onDown)
  }, [onClose, hold, trigger])

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      onClose()
      return
    }
    if (e.key !== 'Tab') return
    const items = [...e.currentTarget.querySelectorAll<HTMLElement>(FOCUSABLE)]
    if (items.length === 0) return
    const first = items[0]
    const last = items[items.length - 1]
    const active = document.activeElement
    if (e.shiftKey && (active === first || active === e.currentTarget)) {
      e.preventDefault()
      last.focus()
    } else if (!e.shiftKey && active === last) {
      e.preventDefault()
      first.focus()
    }
  }

  // Kept inside the window: on a phone the header chip sits left of the
  // middle, and a panel hung from its right edge would run off the left one
  const vw = window.innerWidth
  const w = width ?? Math.min(384, vw - 16)
  const left = Math.max(
    8,
    Math.min(
      placement === 'above' ? anchor.left : anchor.right - w,
      vw - 8 - w,
    ),
  )
  const style: CSSProperties =
    placement === 'above'
      ? { left, bottom: Math.max(8, window.innerHeight - anchor.top + 6) }
      : { left, top: anchor.bottom + 6 }
  return (
    <div
      ref={panelRef}
      id={id}
      role="dialog"
      aria-modal="false"
      aria-label={label}
      tabIndex={-1}
      onKeyDown={onKeyDown}
      data-testid={testId}
      style={style}
      className="fixed z-50 flex max-h-[min(70vh,32rem)] w-[min(24rem,calc(100vw-16px))] flex-col gap-2.5 overflow-y-auto rounded-panel border border-border bg-surface p-3.5 text-[12px] shadow-xl outline-none ui-terminal:bg-bg"
    >
      {children}
    </div>
  )
}

interface BodyProps {
  accounts: readonly OverviewAccount[]
  // The agents still being asked for, with no account to show yet
  loading?: readonly OverviewAccount['agent'][]
  // A confirm dialog opened or closed over the popover
  onHold: (hold: boolean) => void
}

// Every account's windows, a refresh, and the panes' directories waiting for
// a confirm. Reads the plan limits status when it mounts.
export function PlanLimitsBody({ accounts, loading, onHold }: BodyProps) {
  const { t } = useT()
  const [status, setStatus] = useState<PlanLimitsStatus | null>(null)
  const [refreshing, setRefreshing] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [confirmDir, setConfirmDir] = useState<{
    key: string
    name: string
  } | null>(null)
  const now = Date.now()

  useEffect(() => {
    fetchPlanLimits()
      .then(setStatus)
      .catch(() => setStatus(null))
  }, [])
  useEffect(() => {
    onHold(confirmDir !== null)
  }, [confirmDir, onHold])

  const refresh = async () => {
    setRefreshing(true)
    setError(null)
    try {
      await refreshPlanLimits()
    } catch (err) {
      setError(planLimitsErrorText(err, t))
    } finally {
      setRefreshing(false)
    }
  }

  const full = status?.full ?? false
  const pending = status?.consent.pendingDirs ?? []
  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <span className="font-semibold text-fg-muted">
          {t('shell.planLimits.title')}
        </span>
        <button
          type="button"
          onClick={() => void refresh()}
          disabled={refreshing}
          aria-busy={refreshing || undefined}
          className={`flex h-7 items-center gap-1.5 rounded-control px-2 text-fg-muted hover:bg-surface-raised disabled:opacity-60 ${FOCUS_RING}`}
        >
          <RefreshCw
            size={14}
            aria-hidden="true"
            className={refreshing ? 'animate-spin' : ''}
          />
          {refreshing
            ? t('shell.planLimits.refreshing')
            : t('shell.planLimits.refresh')}
        </button>
      </div>
      {error && (
        <p role="alert" className="m-0 text-danger">
          {error}
        </p>
      )}
      <div className="[&>section]:mb-0 [&>section]:border-0 [&>section]:bg-transparent [&>section]:p-0 [&>section]:gap-3">
        <AccountUsageStrip
          accounts={accounts}
          now={now}
          layout="stack"
          loading={loading}
        />
      </div>
      {pending.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-1.5 border-t border-border p-0 pt-2.5">
          {pending.map(({ key, agent, name }) => (
            <li
              key={key}
              data-testid="plan-limits-pending"
              className="flex min-w-0 items-center justify-between gap-2"
            >
              <span className="min-w-0 truncate text-fg-muted">
                {name
                  ? t('shell.planLimits.pending', {
                      name: visibleUnsafe(name),
                    })
                  : t('shell.planLimits.pendingHidden', {
                      agent: agentLabel(agent),
                    })}
              </span>
              {full && name && (
                <button
                  type="button"
                  onClick={() => setConfirmDir({ key: key, name: name })}
                  className={`h-7 shrink-0 rounded-control border border-border px-2 text-fg hover:bg-surface-raised ${FOCUS_RING}`}
                >
                  {t('shell.planLimits.confirm')}
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      {confirmDir && (
        <ConfirmDialog
          isOpen
          title={t('shell.planLimits.confirmDir.title', {
            name: visibleUnsafe(confirmDir.name),
          })}
          confirmLabel={t('shell.planLimits.confirmDir.confirm')}
          defaultAction="cancel"
          onCancel={() => setConfirmDir(null)}
          onConfirm={() => {
            setConfirmDir(null)
            setPlanLimitsConsent(true, [confirmDir.key])
              .then(setStatus)
              .catch((err) => setError(planLimitsErrorText(err, t)))
          }}
        >
          {t('shell.planLimits.confirmDir.body')}
        </ConfirmDialog>
      )}
    </>
  )
}
