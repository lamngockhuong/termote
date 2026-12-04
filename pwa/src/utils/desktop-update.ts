import { isDesktop } from './desktop'

// Where the desktop app's own updater lives: POST asks the app to update
// its target's termote (it asks the user first, in a native dialog), GET is
// its progress page (desktop/internal/core/update_page.go).
export const APP_UPDATE_PATH = '/desktop/update'

// The task that types the update into a new tab cannot run here (a shell it
// cannot type into, a Zellij session without a client): the desktop app
// runs the update itself. The app answers once the user did in its dialog:
// after Update (or when one already runs) this opens its progress page,
// after Cancel (200) the page stays where it was. False outside the desktop
// app or when it refused.
export async function startAppUpdate(
  go: (url: string) => void = (url) => window.location.assign(url),
): Promise<boolean> {
  if (!isDesktop()) return false
  try {
    const res = await fetch(APP_UPDATE_PATH, { method: 'POST' })
    if (res.status === 200) return true
    if (!res.ok && res.status !== 409) return false
  } catch {
    return false
  }
  go(APP_UPDATE_PATH)
  return true
}

// The task's refusals the desktop app's own updater stands in for.
export const APP_UPDATE_CODES = new Set(['unsupported_shell', 'no_client'])
