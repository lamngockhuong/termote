import { Gauge, RefreshCw } from 'lucide-react'
import {
  type KeyboardEvent,
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
} from 'react'
import { agentLabel } from '../chat-agents'
import { useAgentOverview } from '../hooks/use-agent-overview'
import {
  fetchPlanLimits,
  type OverviewAccount,
  PlanLimitsError,
  type PlanLimitsStatus,
  refreshPlanLimits,
  setPlanLimitsConsent,
} from '../hooks/use-mux-api'
import { useSettings } from '../hooks/use-settings'
import { useT } from '../i18n/i18n-context'
import {
  accountStale,
  pickWindow,
  shownPercent,
  windowName,
} from '../utils/plan-limits'
import { errorKey } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { percentLabel, usageLevel } from '../utils/usage-format'
import { AccountUsageStrip } from './account-usage-strip'
import { FOCUS_RING } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'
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
  // Opens Settings, for the popover's empty state
  onOpenSettings?: () => void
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

// The plan limits of every Claude and Codex account: a chip with the chosen
// window (Settings: weekly or session) of each agent, used or left, that
// opens a popover with every account's windows, a refresh, and the panes'
// directories waiting for a confirm. Hidden when plan limits are off or no
// account has any.
export function PlanLimitsChip({
  variant,
  pollInterval,
  onOpenSettings,
}: Props) {
  const { t } = useT()
  const { settings } = useSettings()
  const { accounts } = useAgentOverview(pollInterval)
  const mode = settings.planLimitsMode
  const [open, setOpen] = useState(false)
  const [rect, setRect] = useState<DOMRect | null>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const now = Date.now()
  if (mode === 'off' || accounts.length === 0) return null
  const shown = chipAccounts(accounts, now).map((a) => {
    const w = pickWindow(a, settings.planLimitsWindow, now)
    return { a, w, stale: accountStale(a, now) }
  })
  const worst = Math.max(
    0,
    ...shown.filter((s) => s.w && !s.stale).map((s) => s.w?.usedPercent ?? 0),
  )
  const level = usageLevel(worst)
  const summary =
    shown
      .filter((s) => s.w)
      .map((s) =>
        t(
          mode === 'remaining'
            ? 'shell.planLimits.chipPartLeft'
            : 'shell.planLimits.chipPartUsed',
          {
            agent: agentLabel(s.a.agent),
            window: s.w ? windowName(s.w, t) : '',
            percent: percentLabel(shownPercent(s.w?.usedPercent ?? 0, mode)),
          },
        ),
      )
      .join(', ') || t('shell.planLimits.chipNone')
  const label = t('shell.planLimits.chipLabel', { summary })
  const toggle = () => {
    setRect(buttonRef.current?.getBoundingClientRect() ?? null)
    setOpen((v) => !v)
  }
  const close = () => {
    setOpen(false)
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
        data-testid="plan-limits-chip"
        data-level={level}
        className={`relative flex size-10 items-center justify-center rounded-control text-fg-muted hover:bg-surface-raised pointer-coarse:size-touch ${FOCUS_RING}`}
      >
        <Gauge size={18} aria-hidden="true" />
        <span
          aria-hidden="true"
          className={`absolute right-1.5 top-1.5 size-2 rounded-full ${DOT[level]}`}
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
        data-testid="plan-limits-chip"
        data-level={level}
        className={`flex h-8 shrink-0 items-center gap-1.5 rounded-control border border-border bg-surface px-2 text-[12px] tabular-nums text-fg-muted hover:bg-surface-raised pointer-coarse:h-9 ${FOCUS_RING}`}
      >
        <Gauge size={14} aria-hidden="true" />
        {shown
          .filter((s) => s.w)
          .map((s) => (
            <span key={s.a.key} className={s.stale ? 'opacity-60' : ''}>
              {percentLabel(shownPercent(s.w?.usedPercent ?? 0, mode))}
            </span>
          ))}
      </button>
    ) : (
      <button
        ref={buttonRef}
        type="button"
        onClick={toggle}
        aria-label={label}
        aria-expanded={open}
        aria-haspopup="dialog"
        data-testid="plan-limits-chip"
        data-level={level}
        className={`flex w-full flex-col gap-1 rounded-control px-2 py-1.5 text-left text-[12px] hover:bg-surface-raised ${FOCUS_RING}`}
      >
        {shown.map(({ a, w, stale }) => (
          <span
            key={a.key}
            data-agent={a.agent}
            className={`flex min-w-0 flex-col gap-0.5 ${stale ? 'opacity-60' : ''}`}
          >
            <span className="flex min-w-0 items-baseline justify-between gap-2">
              <span className="truncate text-fg-muted">
                {agentLabel(a.agent)}
                {w && (
                  <span className="text-fg-subtle"> · {windowName(w, t)}</span>
                )}
              </span>
              <span className="shrink-0 tabular-nums text-fg">
                {w
                  ? mode === 'remaining'
                    ? t('shell.accounts.left', {
                        percent: percentLabel(
                          shownPercent(w.usedPercent, mode),
                        ),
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
        ))}
      </button>
    )
  return (
    <>
      {button}
      {open && (
        <PlanLimitsPopover
          accounts={accounts}
          anchor={rect}
          placement={variant === 'header' ? 'below' : 'above'}
          onClose={close}
          onOpenSettings={onOpenSettings}
        />
      )}
    </>
  )
}

interface PopoverProps {
  accounts: readonly OverviewAccount[]
  anchor: DOMRect | null
  placement: 'above' | 'below'
  onClose: () => void
  onOpenSettings?: () => void
}

const FOCUSABLE =
  'button:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])'

// The popover: fixed beside its button (a sidebar clips what overflows it),
// focus kept inside it until Escape or a tap outside closes it.
function PlanLimitsPopover({
  accounts,
  anchor,
  placement,
  onClose,
  onOpenSettings,
}: PopoverProps) {
  const { t } = useT()
  const id = useId()
  const panelRef = useRef<HTMLDivElement>(null)
  const [status, setStatus] = useState<PlanLimitsStatus | null>(null)
  const [refreshing, setRefreshing] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [confirmDir, setConfirmDir] = useState<{
    key: string
    name: string
  } | null>(null)
  const now = Date.now()

  const load = useCallback(() => {
    fetchPlanLimits()
      .then(setStatus)
      .catch(() => setStatus(null))
  }, [])
  useEffect(() => {
    load()
    panelRef.current?.focus({ preventScroll: true })
  }, [load])
  useEffect(() => {
    const onDown = (e: PointerEvent) => {
      if (confirmDir) return
      const target = e.target as Node
      if (panelRef.current?.contains(target)) return
      onClose()
    }
    document.addEventListener('pointerdown', onDown)
    return () => document.removeEventListener('pointerdown', onDown)
  }, [onClose, confirmDir])

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      onClose()
      return
    }
    if (e.key !== 'Tab') return
    const items = [
      ...(panelRef.current?.querySelectorAll<HTMLElement>(FOCUSABLE) ?? []),
    ]
    if (items.length === 0) {
      e.preventDefault()
      return
    }
    const first = items[0]
    const last = items[items.length - 1]
    const active = document.activeElement
    if (e.shiftKey && (active === first || active === panelRef.current)) {
      e.preventDefault()
      last.focus()
    } else if (!e.shiftKey && active === last) {
      e.preventDefault()
      first.focus()
    }
  }

  const refresh = async () => {
    setRefreshing(true)
    setError(null)
    try {
      await refreshPlanLimits()
    } catch (err) {
      const code = err instanceof PlanLimitsError ? err.code : ''
      setError(
        code && code !== 'plan_limits_throttled' ? t(errorKey(code)) : null,
      )
    } finally {
      setRefreshing(false)
    }
  }

  const style: React.CSSProperties = anchor
    ? placement === 'above'
      ? {
          left: Math.max(8, anchor.left),
          bottom: Math.max(8, window.innerHeight - anchor.top + 6),
        }
      : {
          right: Math.max(8, window.innerWidth - anchor.right),
          top: anchor.bottom + 6,
        }
    : { left: 8, bottom: 8 }
  const full = status?.full ?? false
  const pending = status?.consent.pendingDirs ?? []
  return (
    <div
      ref={panelRef}
      id={id}
      role="dialog"
      aria-modal="false"
      aria-label={t('shell.planLimits.title')}
      tabIndex={-1}
      onKeyDown={onKeyDown}
      data-testid="plan-limits-popover"
      style={style}
      className="fixed z-50 flex max-h-[min(70vh,32rem)] w-[min(24rem,calc(100vw-16px))] flex-col gap-2.5 overflow-y-auto rounded-panel border border-border bg-surface p-3.5 text-[12px] shadow-xl outline-none ui-terminal:bg-bg"
    >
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
      {accounts.length > 0 ? (
        <div className="[&>section]:mb-0 [&>section]:border-0 [&>section]:bg-transparent [&>section]:p-0 [&>section]:gap-3">
          <AccountUsageStrip accounts={accounts} now={now} layout="stack" />
        </div>
      ) : (
        <p className="m-0 text-fg-subtle">{t('shell.planLimits.empty')}</p>
      )}
      {pending.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-1.5 border-t border-border p-0 pt-2.5">
          {pending.map((d) => (
            <li
              key={d.key}
              data-testid="plan-limits-pending"
              className="flex min-w-0 items-center justify-between gap-2"
            >
              <span className="min-w-0 truncate text-fg-muted">
                {d.name
                  ? t('shell.planLimits.pending', {
                      name: visibleUnsafe(d.name),
                    })
                  : t('shell.planLimits.pendingHidden', {
                      agent: agentLabel(d.agent),
                    })}
              </span>
              {full && d.name && (
                <button
                  type="button"
                  onClick={() =>
                    setConfirmDir({ key: d.key, name: d.name ?? '' })
                  }
                  className={`h-7 shrink-0 rounded-control border border-border px-2 text-fg hover:bg-surface-raised ${FOCUS_RING}`}
                >
                  {t('shell.planLimits.confirm')}
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      {accounts.length === 0 && onOpenSettings && (
        <button
          type="button"
          onClick={() => {
            onClose()
            onOpenSettings()
          }}
          className={`h-8 self-start rounded-control border border-border px-2.5 text-fg hover:bg-surface-raised ${FOCUS_RING}`}
        >
          {t('shell.planLimits.openSettings')}
        </button>
      )}
      <ConfirmDialog
        isOpen={!!confirmDir}
        title={t('shell.planLimits.confirmDir.title', {
          name: visibleUnsafe(confirmDir?.name ?? ''),
        })}
        confirmLabel={t('shell.planLimits.confirmDir.confirm')}
        defaultAction="cancel"
        onCancel={() => setConfirmDir(null)}
        onConfirm={() => {
          const key = confirmDir?.key
          setConfirmDir(null)
          if (!key) return
          setPlanLimitsConsent(true, [key])
            .then(setStatus)
            .catch((err) =>
              setError(
                t(
                  errorKey(
                    err instanceof PlanLimitsError
                      ? err.code
                      : 'plan_limits_failed',
                  ),
                ),
              ),
            )
        }}
      >
        {t('shell.planLimits.confirmDir.body')}
      </ConfirmDialog>
    </div>
  )
}
