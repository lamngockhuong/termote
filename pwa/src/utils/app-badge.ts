import type { Session } from '../types/session'
import { isDesktop } from './desktop'
import { LOCALE_CACHE } from './notify-locale'

// The number on the installed app's icon (Badging API): how many agents wait
// on you, blocked or with a finished turn no one has seen. public/notify-sw.js
// counts the same way from a snapshot when no page is open.

// Where the badge setting is kept for public/notify-sw.js (Cache Storage,
// shared with the worker, as the locale is). Equal to BADGE_URL there.
export const BADGE_URL = '/__badge'

// Counts the panes whose agent is blocked or done, each once. A tab without
// its panes listed counts by its own status.
export function badgeCount(sessions: Session[]): number {
  let n = 0
  for (const s of sessions) {
    if (s.panes?.length) {
      for (const p of s.panes) if (waiting(p.agentStatus)) n++
    } else if (waiting(s.agentStatus)) {
      n++
    }
  }
  return n
}

function waiting(status: string | undefined): boolean {
  return status === 'blocked' || status === 'done'
}

// Where the desktop app takes the count: its webview has no Badging API, so
// its Go side shows the number on the dock or taskbar icon.
export const DESKTOP_BADGE_PATH = '/desktop/badge'

// The largest count the app takes (maxBadge in desktop/internal/core/badge.go)
export const DESKTOP_BADGE_MAX = 9999

// The browser can set the app's badge, or the desktop app does it.
export function badgeSupported(): boolean {
  if (isDesktop()) return true
  return typeof navigator !== 'undefined' && 'setAppBadge' in navigator
}

// The count the desktop app was last sent: the page sets the badge after
// every poll, and the app needs only a change.
let desktopSent: number | undefined

// Shows n on the app's icon, or clears it at 0. Without the API nothing
// happens; a refusal (no permission, not installed) is ignored.
export function applyBadge(n: number): void {
  if (isDesktop()) {
    postDesktopBadge(n)
    return
  }
  if (!badgeSupported()) return
  const done = n > 0 ? navigator.setAppBadge(n) : navigator.clearAppBadge()
  done.catch(() => {})
}

// Tells the desktop app's Go side, once per change. A failure is forgotten,
// so the next poll sends the count again.
function postDesktopBadge(n: number): void {
  const count = Number.isFinite(n)
    ? Math.min(DESKTOP_BADGE_MAX, Math.max(0, Math.trunc(n)))
    : 0
  if (count === desktopSent) return
  desktopSent = count
  const forget = () => {
    if (desktopSent === count) desktopSent = undefined
  }
  fetch(DESKTOP_BADGE_PATH, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ count }),
  })
    .then((res) => {
      if (!res.ok) forget()
    })
    .catch(forget)
}

export function resetDesktopBadgeForTest() {
  desktopSent = undefined
}

export function clearBadge(): void {
  applyBadge(0)
}

// Keeps the setting for the worker. Nothing happens where Cache Storage is
// missing or refused: the worker then counts (its default is on).
export async function writeBadgePref(enabled: boolean): Promise<void> {
  if (typeof caches === 'undefined') return
  try {
    const cache = await caches.open(LOCALE_CACHE)
    await cache.put(BADGE_URL, new Response(enabled ? '1' : '0'))
  } catch {
    // A private window may refuse storage
  }
}
