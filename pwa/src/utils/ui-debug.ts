// The UI debug mode: while it is on, this device sends its layout
// measurements to its Termote server (POST /api/mux/debug/ui), which writes
// them to client-debug.log for `termote logs client`. It stays on for two
// hours from the last time it was turned on, kept in localStorage so a
// reload or a tab opened again keeps it.

export const UI_DEBUG_KEY = 'termote-ui-debug-until'
export const UI_DEBUG_DURATION_MS = 2 * 60 * 60 * 1000
// The page parameter that turns it on: ?debug-ui
export const UI_DEBUG_PARAM = 'debug-ui'

const changes = new EventTarget()
// The value when storage refuses (a private window), reading or writing:
// kept for this page only, and read instead of storage from then on, so a
// write refused does not leave an older stored value in charge
let inMemory = 0
let storageFailed = false

function read(): number {
  if (storageFailed) return inMemory
  try {
    const v = Number(localStorage.getItem(UI_DEBUG_KEY))
    return Number.isFinite(v) && v > 0 ? v : 0
  } catch {
    return inMemory
  }
}

function store(until: number) {
  inMemory = until
  try {
    if (until) localStorage.setItem(UI_DEBUG_KEY, String(until))
    else localStorage.removeItem(UI_DEBUG_KEY)
    storageFailed = false
  } catch {
    storageFailed = true
  }
  changes.dispatchEvent(new Event('change'))
}

// When the mode ends, in ms since the epoch; 0 while it is off. A time
// past, or one further than two hours ahead (a clock set back), is off.
export function uiDebugUntil(now = Date.now()): number {
  const until = read()
  return until > now && until <= now + UI_DEBUG_DURATION_MS ? until : 0
}

// Turns the mode on, or extends it, for two hours from now.
export function turnUiDebugOn(now = Date.now()): number {
  const until = now + UI_DEBUG_DURATION_MS
  store(until)
  return until
}

export function turnUiDebugOff() {
  store(0)
}

// Calls listener when the mode changes, in this page or another tab.
export function subscribeUiDebug(listener: () => void): () => void {
  const onStorage = (e: StorageEvent) => {
    if (e.key === UI_DEBUG_KEY || e.key === null) listener()
  }
  changes.addEventListener('change', listener)
  window.addEventListener('storage', onStorage)
  return () => {
    changes.removeEventListener('change', listener)
    window.removeEventListener('storage', onStorage)
  }
}

// Whether the page was opened with ?debug-ui; the parameter is taken out
// of the address, so a link copied later does not carry it.
export function takeUiDebugParam(): boolean {
  const url = new URL(window.location.href)
  if (!url.searchParams.has(UI_DEBUG_PARAM)) return false
  url.searchParams.delete(UI_DEBUG_PARAM)
  window.history.replaceState(window.history.state, '', url)
  return true
}

// An id for this page load, so the lines of two loads (or of a load before
// and after a server restart) can be told apart: 16 hex digits.
export const UI_DEBUG_PAGE_ID = Array.from(
  crypto.getRandomValues(new Uint8Array(8)),
  (b) => b.toString(16).padStart(2, '0'),
).join('')
