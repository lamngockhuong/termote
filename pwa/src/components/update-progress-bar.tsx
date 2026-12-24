import { Download, X } from 'lucide-react'
import { type MouseEvent, useRef, useState } from 'react'
import type { DesktopUpdate } from '../hooks/use-desktop-update-status'
import { useT } from '../i18n/i18n-context'
import { APP_UPDATE_PATH } from '../utils/desktop-update'
import { HeaderPopover } from './plan-limits-chip'
import { FOCUS_RING } from './ui/button'

interface Props {
  // full: the expanded sidebar's footer, one row with its bar; rail: the
  // collapsed sidebar's icon; header: a chip where there is no sidebar (a
  // narrow window, a focus window). rail and header open the full row in a
  // popover.
  variant: 'full' | 'rail' | 'header'
  update: DesktopUpdate
}

// The percentage of the download under way, the app's or the server's; null
// while its size is unknown and in every other step. The app leaves out a
// done of 0.
function percentOf({
  state,
  done = 0,
  total,
}: DesktopUpdate['status']): number | null {
  if (state !== 'app' && state !== 'server') return null
  if (!total || total <= 0) return null
  return Math.max(0, Math.min(100, Math.floor((done * 100) / total)))
}

// The desktop app's update in the background: the server's part and the app's,
// each with the percentage of its download, the restart once ready, and how it
// ended. Nothing while no update shows.
export function UpdateProgressBar({ variant, update }: Props) {
  const { t } = useT()
  const [anchor, setAnchor] = useState<DOMRect | null>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const { status } = update
  const shown =
    status.state === 'server' ||
    status.state === 'app' ||
    status.state === 'cancelling' ||
    status.state === 'ready' ||
    status.state === 'restarting' ||
    status.state === 'done' ||
    status.state === 'failed'
  if (!shown) return null
  if (variant === 'full') return <UpdateRow update={update} />

  const percent = percentOf(status)
  const summary = rowLabel(status, t)
  const label = t('desktop.update.label', {
    summary: percent === null ? summary : `${summary} ${percent}%`,
  })
  const dot =
    status.state === 'ready'
      ? 'bg-accent'
      : status.state === 'failed'
        ? 'bg-danger'
        : status.state === 'done'
          ? 'bg-fg-muted'
          : ''
  const toggle = (e: MouseEvent<HTMLButtonElement>) => {
    const rect = e.currentTarget.getBoundingClientRect()
    setAnchor((a) => (a ? null : rect))
  }
  const close = () => {
    setAnchor(null)
    buttonRef.current?.focus()
  }
  const icon = (
    <span className="relative flex items-center justify-center">
      <Download size={variant === 'rail' ? 18 : 14} aria-hidden="true" />
      {dot && (
        <span
          aria-hidden="true"
          className={`absolute -right-1 -top-1 size-2 rounded-full ${dot}`}
        />
      )}
    </span>
  )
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
        data-testid="update-progress-chip"
        data-state={status.state}
        className={
          variant === 'rail'
            ? `relative flex size-10 items-center justify-center rounded-control text-fg-muted hover:bg-surface-raised pointer-coarse:size-touch ${FOCUS_RING}`
            : `group flex shrink-0 rounded-control border border-border bg-surface p-0.5 ui-native:rounded-full ui-native:border-0 ${FOCUS_RING}`
        }
      >
        {variant === 'rail' ? (
          icon
        ) : (
          <span className="flex h-7 items-center gap-1.5 rounded-[calc(var(--radius-control)-2px)] px-2 text-[12px] tabular-nums text-fg-muted group-hover:bg-surface-raised pointer-coarse:h-9 ui-native:rounded-full">
            {icon}
            {percent !== null && <span>{percent}%</span>}
          </span>
        )}
      </button>
      {anchor && (
        <HeaderPopover
          anchor={anchor}
          placement={variant === 'header' ? 'below' : 'above'}
          label={t('desktop.update.progress')}
          trigger={buttonRef}
          testId="update-progress-popover"
          onClose={close}
        >
          <UpdateRow update={update} />
        </HeaderPopover>
      )}
    </>
  )
}

type T = ReturnType<typeof useT>['t']

// What a state says in one line.
function rowLabel(status: DesktopUpdate['status'], t: T): string {
  const version = status.to ?? ''
  switch (status.state) {
    case 'server':
      return t('desktop.update.server')
    case 'app':
      return t('desktop.update.app', { version })
    case 'cancelling':
      return t('desktop.update.cancelling')
    case 'ready':
      return t('desktop.update.ready', { version })
    case 'restarting':
      return t('desktop.update.restarting')
    case 'failed':
      return status.message || t('desktop.update.failed')
    default:
      return status.message || ''
  }
}

// One row: what goes on, its bar, and what the user can do about it.
function UpdateRow({ update }: { update: DesktopUpdate }) {
  const { t } = useT()
  const { status, restart, cancel } = update
  const [busy, setBusy] = useState(false)
  const percent = percentOf(status)
  const label = rowLabel(status, t)
  const withBar =
    status.state === 'server' ||
    status.state === 'app' ||
    status.state === 'cancelling' ||
    status.state === 'restarting'
  // ✕: cancels the download, hides the server's part or a ready update,
  // clears an end; none while it cannot be stopped
  const closeLabel =
    status.state === 'app'
      ? t('desktop.update.cancel')
      : status.state === 'server' || status.state === 'ready'
        ? t('desktop.update.hide')
        : status.state === 'done' || status.state === 'failed'
          ? t('desktop.update.dismiss')
          : ''
  const act = async (fn: () => Promise<void>) => {
    setBusy(true)
    try {
      await fn()
    } finally {
      setBusy(false)
    }
  }
  return (
    <div
      data-testid="update-progress-bar"
      data-state={status.state}
      className="flex w-full min-w-0 flex-col gap-1 px-2 py-1.5 text-[12px]"
    >
      <div className="flex min-h-5 min-w-0 items-center gap-1.5">
        <Download size={14} aria-hidden="true" className="shrink-0" />
        <span
          className={`min-w-0 flex-1 truncate ${status.state === 'failed' ? 'text-danger' : 'text-fg'}`}
          title={label}
        >
          {label}
        </span>
        {percent !== null && (
          <span className="shrink-0 tabular-nums text-fg-muted">
            {percent}%
          </span>
        )}
        {status.state === 'ready' && (
          <button
            type="button"
            disabled={busy}
            onClick={() => void act(restart)}
            title={t('desktop.update.onQuit')}
            className={`shrink-0 rounded-control bg-accent px-2 py-0.5 text-[12px] font-medium text-accent-fg hover:opacity-90 disabled:opacity-60 ${FOCUS_RING}`}
          >
            {t('desktop.update.restart')}
          </button>
        )}
        {status.state === 'failed' && status.details && (
          <a
            href={APP_UPDATE_PATH}
            className={`shrink-0 text-accent hover:underline ${FOCUS_RING}`}
          >
            {t('desktop.update.details')}
          </a>
        )}
        {closeLabel && (
          <button
            type="button"
            disabled={busy}
            onClick={() => void act(cancel)}
            aria-label={closeLabel}
            title={closeLabel}
            className={`flex size-5 shrink-0 items-center justify-center rounded-control text-fg-muted hover:bg-surface-raised hover:text-fg disabled:opacity-60 ${FOCUS_RING}`}
          >
            <X size={12} aria-hidden="true" />
          </button>
        )}
      </div>
      {withBar && (
        <div
          role="progressbar"
          aria-label={label}
          aria-valuemin={percent === null ? undefined : 0}
          aria-valuemax={percent === null ? undefined : 100}
          aria-valuenow={percent ?? undefined}
          className="relative h-1 w-full overflow-hidden rounded-full bg-border"
        >
          {percent === null ? (
            <div className="absolute inset-y-0 left-0 w-1/3 rounded-full bg-accent motion-safe:animate-pulse" />
          ) : (
            <div
              className="h-full rounded-full bg-accent transition-[width]"
              style={{ width: `${percent}%` }}
            />
          )}
        </div>
      )}
      {status.state === 'ready' && status.message && (
        <span role="status" className="text-warning">
          {status.message}
        </span>
      )}
      {status.state === 'ready' && (
        <span className="text-fg-subtle">{t('desktop.update.onQuit')}</span>
      )}
    </div>
  )
}
