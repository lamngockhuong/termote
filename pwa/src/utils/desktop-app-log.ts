import { desktopRequest } from './desktop-phone'
import type { Read, ToolError } from './desktop-tools'

// The desktop app's own log (desktop/internal/core/app_log_page.go): read
// from the app itself, so it works when no Termote is reached. The page
// sends no path: the app opens its own logs folder.
export const APP_LOG_PATH = '/desktop/app-log'
export const APP_LOG_OPEN_PATH = '/desktop/app-log/open'

export interface AppLogText {
  text: string
  // Longer than the app reads: its end is shown
  cut: boolean
  // The app crashed once: crash.txt in the folder holds the trace
  crash: boolean
  // The logs folder, shown to the user
  dir: string
}

export async function fetchAppLog(): Promise<Read<AppLogText>> {
  const r = await desktopRequest(APP_LOG_PATH)
  if (!r.ok) return r.e
  const d = r.d
  return {
    kind: 'ok',
    value: {
      text: typeof d.text === 'string' ? d.text : '',
      cut: d.cut === true,
      crash: d.crash === true,
      dir: typeof d.dir === 'string' ? d.dir : '',
    },
  }
}

// Opens the logs folder with the system's file manager; null once it did
export async function openAppLogFolder(): Promise<ToolError | null> {
  const r = await desktopRequest(APP_LOG_OPEN_PATH, {})
  return r.ok ? null : r.e
}
