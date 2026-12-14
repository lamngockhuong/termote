// The interface size of the desktop app (Settings → Appearance): the zoom of
// its window, as a browser's Ctrl+- and Ctrl+= would set it. The app's Go
// side takes only these (ZoomPercents in desktop/internal/core/zoom.go); a
// browser keeps its own zoom keys, so the setting shows in the app only.

import { isDesktop } from './desktop'

export const UI_SCALES = [75, 80, 90, 100, 110, 125] as const
export type UiScale = (typeof UI_SCALES)[number]
export const DEFAULT_UI_SCALE: UiScale = 100
export const ZOOM_PATH = '/desktop/zoom'

export function resolveUiScale(value: unknown): UiScale {
  return UI_SCALES.find((s) => s === value) ?? DEFAULT_UI_SCALE
}

// Kept for the window (sessionStorage) once it was asked for a size: until
// then 100 is the webview's own size and nothing is sent. Also kept in memory,
// so a page whose storage is blocked still sets a zoomed window back to 100.
const ZOOMED_KEY = 'termote-ui-scale-sent'
let zoomedHere = false

function zoomedBefore(): boolean {
  if (zoomedHere) return true
  try {
    return sessionStorage.getItem(ZOOMED_KEY) === '1'
  } catch {
    return false
  }
}

function markZoomed(): void {
  zoomedHere = true
  try {
    sessionStorage.setItem(ZOOMED_KEY, '1')
  } catch {}
}

// One request at a time, in the order the sizes were picked, so the last
// size picked is the one the window ends at
let queue: Promise<unknown> = Promise.resolve()

// Asks the app to zoom this window; a failure is dropped (the page stays at
// the size it has), and a browser does nothing. At the default 100, a window
// never zoomed is left alone: no request.
export function applyUiScale(percent: UiScale): void {
  if (!isDesktop()) return
  const size = resolveUiScale(percent)
  if (size === DEFAULT_UI_SCALE && !zoomedBefore()) return
  markZoomed()
  queue = queue.then(() =>
    fetch(ZOOM_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ percent: size }),
    }).catch(() => {}),
  )
}

export function resetUiScaleForTest(): void {
  zoomedHere = false
  queue = Promise.resolve()
}
