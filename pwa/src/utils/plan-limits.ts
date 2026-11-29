import {
  type OverviewAccount,
  PlanLimitsError,
  type UsageWindow,
} from '../hooks/use-mux-api'
import type { Locale } from '../i18n'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { errorKey } from './server-error'
import { visibleUnsafe } from './unsafe-chars'
import { USAGE_STALE_MS, windowLabel, windowRunning } from './usage-format'

// How the plan limits read, on this device (Settings → Plan limits): every
// place showing a limit (the sidebar's chip, its popover, the overview's
// accounts, the header chip) shows the share used or the share left, or
// nothing (off hides them; it takes no consent back). The sidebar's chip
// shows the weekly or the session window.

export const PLAN_LIMITS_MODES = ['off', 'used', 'remaining'] as const
export type PlanLimitsMode = (typeof PLAN_LIMITS_MODES)[number]
export const DEFAULT_PLAN_LIMITS_MODE: PlanLimitsMode = 'used'

export const PLAN_LIMITS_WINDOWS = ['weekly', 'session'] as const
export type PlanLimitsWindow = (typeof PLAN_LIMITS_WINDOWS)[number]
export const DEFAULT_PLAN_LIMITS_WINDOW: PlanLimitsWindow = 'weekly'

export function resolvePlanLimitsMode(value: unknown): PlanLimitsMode {
  return PLAN_LIMITS_MODES.find((m) => m === value) ?? DEFAULT_PLAN_LIMITS_MODE
}

export function resolvePlanLimitsWindow(value: unknown): PlanLimitsWindow {
  return (
    PLAN_LIMITS_WINDOWS.find((w) => w === value) ?? DEFAULT_PLAN_LIMITS_WINDOW
  )
}

// The share a mode shows: used, or what is left of the window.
export function shownPercent(usedPercent: number, mode: PlanLimitsMode) {
  const used = Math.min(100, Math.max(0, usedPercent))
  return mode === 'remaining' ? 100 - used : used
}

// A window's kind: the server's, else told by its length (a transcript's
// Codex windows carry none).
export function windowKind(w: UsageWindow): 'session' | 'weekly' | 'monthly' {
  if (w.kind) return w.kind
  if (w.windowMinutes <= 24 * 60) return 'session'
  if (w.windowMinutes <= 8 * 24 * 60) return 'weekly'
  return 'monthly'
}

const KIND_LABEL: Record<
  'session' | 'weekly' | 'monthly',
  MessageKey & `shell.planLimits.window.${string}`
> = {
  session: 'shell.planLimits.window.session',
  weekly: 'shell.planLimits.window.weekly',
  monthly: 'shell.planLimits.window.monthly',
}

// A window's name: "Session", "Weekly", "Weekly · Fable", a provider's own
// label ("GPT-5.3-Codex-Spark · 5h"). A model and a label come from a
// provider or a status line report: their invisible and bidi characters
// show as ⟨U+XXXX⟩.
export function windowName(w: UsageWindow, t: Translate<MessageKey>): string {
  if (w.label)
    return `${visibleUnsafe(w.label)} · ${windowLabel(w.windowMinutes)}`
  const kind = t(KIND_LABEL[windowKind(w)])
  return w.model ? `${kind} · ${visibleUnsafe(w.model)}` : kind
}

// The window the sidebar's chip shows: the account's weekly window of all
// models (else its fullest weekly one, else a monthly one), or its session
// window; undefined when it has none still running.
export function pickWindow(
  a: OverviewAccount,
  which: PlanLimitsWindow,
  now: number,
): UsageWindow | undefined {
  const running = a.windows.filter(
    (w) => windowRunning(w.resetsAt, now) && !w.label,
  )
  const of = (k: string) => running.filter((w) => windowKind(w) === k)
  const fullest = (ws: UsageWindow[]) =>
    ws.reduce<UsageWindow | undefined>(
      (a, b) => (!a || b.usedPercent > a.usedPercent ? b : a),
      undefined,
    )
  if (which === 'session') return fullest(of('session'))
  const weekly = of('weekly')
  return (
    weekly.find((w) => !w.model) ?? fullest(weekly) ?? fullest(of('monthly'))
  )
}

// An account's numbers are stale: read longer ago than USAGE_STALE_MS, or
// never.
export function accountStale(a: OverviewAccount, now: number): boolean {
  const at = a.updatedAt ? Date.parse(a.updatedAt) : Number.NaN
  return !Number.isFinite(at) || now - at > USAGE_STALE_MS
}

// "in 3h 12m", "in 2d 4h", "in 5m": how long until a window resets;
// undefined when unknown or past.
export function resetIn(
  iso: string | undefined,
  now: number,
  t: Translate<MessageKey>,
): string | undefined {
  const at = iso ? Date.parse(iso) : Number.NaN
  if (!Number.isFinite(at) || at <= now) return undefined
  const minutes = Math.max(1, Math.round((at - now) / 60_000))
  const d = Math.floor(minutes / 1440)
  const h = Math.floor((minutes % 1440) / 60)
  const m = minutes % 60
  const span =
    d > 0
      ? t('shell.planLimits.span.dh', { d, h })
      : h > 0
        ? t('shell.planLimits.span.hm', { h, m })
        : t('shell.planLimits.span.m', { m })
  return t('shell.planLimits.resetsIn', { span })
}

// The docs section on plan limits: what is read, where, and the risks. The
// anchor is an explicit id in both pages (plan-limits.test.ts checks it).
export const PLAN_LIMITS_DOCS_URL = {
  en: 'https://termote.ohnice.app/usage/overview/#plan-limits',
  vi: 'https://termote.ohnice.app/vi/usage/overview/#plan-limits',
}

// The docs section in the page's language
export function planLimitsDocsUrl(locale: Locale): string {
  return PLAN_LIMITS_DOCS_URL[locale === 'vi' ? 'vi' : 'en']
}

// What a refused plan limits write tells the user: errors.<code>, the
// generic failure for anything but a coded refusal, nothing for a refresh
// asked again too soon (the numbers shown are a minute old at most).
export function planLimitsErrorText(
  err: unknown,
  t: Translate<MessageKey>,
): string | null {
  const code = err instanceof PlanLimitsError ? err.code : 'plan_limits_failed'
  return code === 'plan_limits_throttled' ? null : t(errorKey(code))
}
