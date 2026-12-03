import { isDesktop } from './desktop'

// The desktop app's Go side shows the notifications (desktop.ts), so it
// needs the choices the web build keeps for its service worker: the app's
// language, the workspaces hidden on this device, and which finished turns
// notify. The page posts each one here when it changes, as it keeps it
// for the worker (notify-locale.ts, hidden-workspaces.ts, notify-prefs.ts).

export const PREFS_PATH = '/desktop/prefs'

export interface DesktopPrefs {
  locale?: string
  hidden?: readonly string[]
  notifyDone?: string
}

// Tells the app's Go side; false outside the desktop app, where the worker's
// copy is the one that counts. A failure is dropped: the next change or
// load posts again.
export function postDesktopPrefs(prefs: DesktopPrefs): boolean {
  if (!isDesktop()) return false
  fetch(PREFS_PATH, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(prefs),
  }).catch(() => {})
  return true
}
