import { isDesktop } from './desktop'

// Where the desktop app's own updater lives: POST asks the app to update
// its target's Termote, and the app itself with it when it can (it asks the
// user first, in a native dialog), GET is its details page: the Updater's
// output, and the restart once the app's new version is ready
// (desktop/internal/core/update_page.go). The update runs in the
// background; the PWA shows it in its update bar (update-progress-bar.tsx).
export const APP_UPDATE_PATH = '/desktop/update'
const STATUS_PATH = '/desktop/update-status'
const RESTART_PATH = '/desktop/update-restart'
const CANCEL_PATH = '/desktop/update-cancel'

// The app's answer once the user did: started after a yes, with how the
// server's part runs (the app's own updater, or none when only the app is
// updated); ready when the app's new version already waits for a restart
// (the app then shows it in the bar again).
export interface AppUpdateAnswer {
  started: boolean
  ready?: boolean
  choice?: string
  serverStep?: 'updater' | 'none'
}

// Asks the app; null outside the desktop app, when it refused or cannot be
// reached. One already asked or running (409) reads as started by the app,
// one waiting for its restart (409 update_ready) as ready.
export async function askAppUpdate(): Promise<AppUpdateAnswer | null> {
  if (!isDesktop()) return null
  try {
    const res = await fetch(APP_UPDATE_PATH, { method: 'POST' })
    if (res.status === 409) {
      const data = (await res.json().catch(() => ({}))) as { code?: unknown }
      if (data.code === 'update_ready') return { started: false, ready: true }
      return { started: true, serverStep: 'updater' }
    }
    if (res.status !== 200 && res.status !== 202) return null
    const data = (await res.json().catch(() => ({}))) as AppUpdateAnswer
    if (res.status === 200) return { started: false }
    return {
      started: true,
      choice: typeof data.choice === 'string' ? data.choice : undefined,
      serverStep: data.serverStep === 'none' ? 'none' : 'updater',
    }
  } catch {
    return null
  }
}

// Opens the app's details page (a full navigation: it is the app's own
// page, without script).
export function openAppUpdatePage(
  go: (url: string) => void = (url) => window.location.assign(url),
) {
  go(APP_UPDATE_PATH)
}

// The task's refusals the desktop app's own updater stands in for (a
// backend's update, which the app does not run itself).
export const APP_UPDATE_CODES = new Set(['unsupported_shell', 'no_client'])

export type DesktopUpdateState =
  | 'idle'
  | 'confirming'
  | 'server'
  | 'app'
  | 'cancelling'
  | 'ready'
  | 'restarting'
  | 'done'
  | 'failed'

// The update as the app tells it: done and total are the bytes of the app's
// download (total -1 when unknown), or of the server's while its Termote tells
// them, message the end of an update that ended (or why a ready one did not
// restart), details whether its page has more to show.
export interface DesktopUpdateStatus {
  state: DesktopUpdateState
  to?: string
  done?: number
  total?: number
  message?: string
  details?: boolean
}

const STATES = new Set<DesktopUpdateState>([
  'idle',
  'confirming',
  'server',
  'app',
  'cancelling',
  'ready',
  'restarting',
  'done',
  'failed',
])

export const IDLE_UPDATE: DesktopUpdateStatus = { state: 'idle' }

// Reads the update's status; null outside the desktop app or when the app
// cannot be reached. A state this page does not know reads as idle.
export async function readUpdateStatus(): Promise<DesktopUpdateStatus | null> {
  if (!isDesktop()) return null
  try {
    const res = await fetch(STATUS_PATH)
    if (!res.ok) return null
    const data = (await res.json()) as Record<string, unknown>
    const state = STATES.has(data.state as DesktopUpdateState)
      ? (data.state as DesktopUpdateState)
      : 'idle'
    const num = (v: unknown) =>
      typeof v === 'number' && Number.isFinite(v) ? v : undefined
    return {
      state,
      to: typeof data.to === 'string' ? data.to : undefined,
      done: num(data.done),
      total: num(data.total),
      message: typeof data.message === 'string' ? data.message : undefined,
      details: data.details === true,
    }
  } catch {
    return null
  }
}

async function post(path: string): Promise<boolean> {
  if (!isDesktop()) return false
  try {
    const res = await fetch(path, { method: 'POST' })
    return res.status === 204
  } catch {
    return false
  }
}

// Swaps the ready version in: the app quits and opens again as it. False
// outside the desktop app or when nothing waits ready.
export function restartForUpdate(): Promise<boolean> {
  return post(RESTART_PATH)
}

// Cancels the app's download, hides a ready update (it still installs when
// the app quits), or clears an update that ended. False during the server's
// part, which is never stopped.
export function cancelUpdate(): Promise<boolean> {
  return post(CANCEL_PATH)
}
