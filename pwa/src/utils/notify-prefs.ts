import type { NotifyDoneMode } from './agent-notify'
import { postDesktopPrefs } from './desktop-prefs'
import { LOCALE_CACHE } from './notify-locale'

// Where the page keeps this device's notification choices for
// public/notify-sw.js (Cache Storage, which the worker and the page share).
// Equal to NOTIFY_DONE_URL there.
export const NOTIFY_DONE_URL = '/__notify-done'

// Keeps mode for the worker, which sends it with a subscription it makes
// again (pushsubscriptionchange), and in the desktop app for its Go side,
// which notifies. Nothing happens where Cache Storage is
// missing or refused: the worker then sends no mode, and the server keeps
// the one it has.
export async function keepNotifyDoneForWorker(
  mode: NotifyDoneMode,
): Promise<void> {
  if (postDesktopPrefs({ notifyDone: mode })) return
  if (typeof caches === 'undefined') return
  try {
    const cache = await caches.open(LOCALE_CACHE)
    await cache.put(NOTIFY_DONE_URL, new Response(mode))
  } catch {
    // A private window may refuse storage
  }
}
