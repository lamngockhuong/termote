import { isDesktop } from './desktop'

// The desktop app's server control (desktop/internal/core/server_page.go):
// GET reads the status of the Termote the app reaches, POST asks the app to
// start, stop or restart it. The app asks the user in a native dialog before
// a stop or a restart, and answers once the action ended. desktop-net.ts
// adds the app's token to both.
export const SERVER_STATUS_PATH = '/desktop/server-status'
export const SERVER_ACTION_PATH = '/desktop/server'

export type ServerAction = 'start' | 'stop' | 'restart'

// The part of `termote status --json` the section shows, with the kind of
// change holding the server ('' for none)
export interface DesktopServerStatus {
  running: boolean
  status: string
  version: string
  backend: string
  port: number
  web: boolean
  supervisor: string
  busy: string
}

// What the app did: ran it (with a warning when the user's PATH could not
// be read), the user said no, another change holds the server, or it failed
// with the CLI's first line (message)
export type ServerActionResult =
  | { kind: 'done'; warning?: string }
  | { kind: 'cancelled' }
  | { kind: 'busy' }
  | { kind: 'failed'; message?: string }

function str(v: unknown): string {
  return typeof v === 'string' ? v : ''
}

// Reads the status; null outside the desktop app or when the app cannot
// tell (its CLI did not answer)
export async function fetchServerStatus(): Promise<DesktopServerStatus | null> {
  if (!isDesktop()) return null
  try {
    const res = await fetch(SERVER_STATUS_PATH)
    if (!res.ok) return null
    const d = (await res.json()) as Record<string, unknown>
    return {
      running: d.running === true,
      status: str(d.status),
      version: str(d.version),
      backend: str(d.backend),
      port: typeof d.port === 'number' ? d.port : 0,
      web: d.web === true,
      supervisor: str(d.supervisor),
      busy: str(d.busy),
    }
  } catch {
    return null
  }
}

// Asks the app to take action; failed outside the desktop app
export async function runServerAction(
  action: ServerAction,
): Promise<ServerActionResult> {
  if (!isDesktop()) return { kind: 'failed' }
  try {
    const res = await fetch(SERVER_ACTION_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action }),
    })
    const d = (await res.json().catch(() => ({}))) as Record<string, unknown>
    if (res.status === 409) return { kind: 'busy' }
    if (!res.ok) return { kind: 'failed', message: str(d.error) || undefined }
    if (d.started !== true) return { kind: 'cancelled' }
    return { kind: 'done', warning: str(d.warning) || undefined }
  } catch {
    return { kind: 'failed' }
  }
}
