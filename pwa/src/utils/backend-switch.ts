import { isDesktop } from './desktop'
import { paneInstance } from './pane-remap'

// The backends' names as their projects write them
export const BACKEND_NAMES: Record<string, string> = {
  tmux: 'tmux',
  psmux: 'psmux',
  herdr: 'Herdr',
  zellij: 'Zellij',
  hc: 'herdr-core',
}

// The desktop app's backend change (desktop/internal/core/backend_switch.go):
// GET reads what the Termote the app reaches can move to, POST asks the app
// to move it. The app shows what moves and asks in a native dialog, and
// answers once the move ended. desktop-net.ts adds the app's token to both.
export const BACKEND_PATH = '/desktop/backend'

// What that Termote offers: the backends to move to (the preferred first),
// the one to go back to ('' for none), and whether the last move was cut
// short
export interface BackendOffer {
  saved: string
  savedName: string
  to: string[]
  back: string
  backName: string
  resume: boolean
}

// Moved, or started again on the old backend (rolledBack), or moved with
// something missing (unfinished); or the user said no, another change holds
// the server, or it failed with the CLI's first line (message)
export type SwitchResult =
  | { kind: 'done' | 'cancelled' | 'busy' }
  | { kind: 'rolledBack' | 'unfinished' | 'failed'; message?: string }

const str = (v: unknown) => (typeof v === 'string' ? v : '')

// Reads the offer; null outside the desktop app, in an app without the
// route, and for a Termote without the command
export async function fetchBackendOffer(): Promise<BackendOffer | null> {
  if (!isDesktop()) return null
  try {
    const res = await fetch(BACKEND_PATH)
    if (!res.ok) return null
    const d = (await res.json()) as Record<string, unknown>
    const saved = str(d.saved)
    if (!saved) return null
    return {
      saved,
      savedName: str(d.savedName) || saved,
      to: Array.isArray(d.to)
        ? d.to.filter((id): id is string => Object.hasOwn(BACKEND_NAMES, id))
        : [],
      back: str(d.back),
      backName: str(d.backName) || str(d.back),
      resume: d.resume === true,
    }
  } catch {
    return null
  }
}

// Asks the app to move to backend to; failed outside the desktop app
export async function switchBackend(to: string): Promise<SwitchResult> {
  if (!isDesktop()) return { kind: 'failed' }
  try {
    const res = await fetch(BACKEND_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ to }),
    })
    const d = (await res.json().catch(() => ({}))) as Record<string, unknown>
    const message = str(d.message) || undefined
    if (res.status === 409) return { kind: 'busy' }
    if (!res.ok) return { kind: 'failed', message: str(d.error) || undefined }
    switch (d.state) {
      case 'done':
      case 'cancelled':
        return { kind: d.state }
      case 'rolled_back':
        return { kind: 'rolledBack', message }
      case 'unfinished':
        return { kind: 'unfinished', message }
    }
    return { kind: 'failed' }
  } catch {
    return { kind: 'failed' }
  }
}

// "Not now", kept on this device per server and backend suggested
export const SWITCH_LATER_KEY = 'termote-backend-switch-later'
const LATER_MAX = 50
const laterId = (to: string) => `${paneInstance() ?? ''}:${to}`

function readLater(): string[] {
  try {
    const v: unknown = JSON.parse(
      localStorage.getItem(SWITCH_LATER_KEY) ?? '[]',
    )
    return Array.isArray(v) ? v.filter((id) => typeof id === 'string') : []
  } catch {
    return []
  }
}

export const switchPutOff = (to: string) => readLater().includes(laterId(to))

export function putOffSwitch(to: string) {
  const id = laterId(to)
  try {
    localStorage.setItem(
      SWITCH_LATER_KEY,
      JSON.stringify(
        [...readLater().filter((x) => x !== id), id].slice(-LATER_MAX),
      ),
    )
  } catch {
    // Storage full or blocked: it shows again after a reload
  }
}
