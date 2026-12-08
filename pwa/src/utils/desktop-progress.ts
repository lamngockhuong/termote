// What the desktop app's Go side runs now for a menu item (main.go
// pageProgress): it dispatches PROGRESS_EVENT on the main window with one
// of the phases below, or '' once it ended, so the page can show it while
// the CLI it runs takes its time. Anything else is ignored.

export const PROGRESS_EVENT = 'termote-desktop-progress'

export type DesktopProgress = 'web-checking' | 'web-restarting'

const PHASES: ReadonlySet<string> = new Set<DesktopProgress>([
  'web-checking',
  'web-restarting',
])

// Calls cb with each phase the app reports (null: nothing runs any more);
// returns what stops listening.
export function onDesktopProgress(
  cb: (phase: DesktopProgress | null) => void,
  win: Window = window,
): () => void {
  const listener = (e: Event) => {
    const detail = (e as CustomEvent<unknown>).detail
    if (detail === '') cb(null)
    else if (typeof detail === 'string' && PHASES.has(detail))
      cb(detail as DesktopProgress)
  }
  win.addEventListener(PROGRESS_EVENT, listener)
  return () => win.removeEventListener(PROGRESS_EVENT, listener)
}
