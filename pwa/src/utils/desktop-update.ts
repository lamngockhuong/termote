import { isDesktop } from './desktop'

// Where the desktop app's own updater lives: POST asks the app to update
// its target's Termote, and the app itself with it when it can (it asks the
// user first, in a native dialog), GET is its progress page
// (desktop/internal/core/update_page.go).
export const APP_UPDATE_PATH = '/desktop/update'

// What the page tells the app: it can run the update task in a tab itself
// (task), or the task could not run there (fallback).
export interface AppUpdateRequest {
  task?: boolean
  fallback?: boolean
}

// The app's answer once the user did: started after a yes, with how the
// server's part runs (the page's task, the app's own updater, or none when
// only the app is updated).
export interface AppUpdateAnswer {
  started: boolean
  choice?: string
  serverStep?: 'task' | 'updater' | 'none'
}

// Asks the app; null outside the desktop app, when it refused or cannot be
// reached. One already asked or running (409) reads as started by the app.
export async function askAppUpdate(
  body?: AppUpdateRequest,
): Promise<AppUpdateAnswer | null> {
  if (!isDesktop()) return null
  try {
    const res = await fetch(
      APP_UPDATE_PATH,
      body
        ? {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(body),
          }
        : { method: 'POST' },
    )
    if (res.status === 409) return { started: true, serverStep: 'updater' }
    if (res.status !== 200 && res.status !== 202) return null
    const data = (await res.json().catch(() => ({}))) as AppUpdateAnswer
    if (res.status === 200) return { started: false }
    const step = data.serverStep
    return {
      started: true,
      choice: typeof data.choice === 'string' ? data.choice : undefined,
      serverStep:
        step === 'task' || step === 'none' || step === 'updater'
          ? step
          : 'updater',
    }
  } catch {
    return null
  }
}

// The task that types the update into a new tab cannot run here (a shell it
// cannot type into, a Zellij session without a client), or the app updates
// itself: the desktop app runs the update. The app answers once the user did
// in its dialog: after a yes (or when one already runs) this opens its
// progress page, after Cancel (200) the page stays where it was. False
// outside the desktop app or when it refused.
export async function startAppUpdate(
  go: (url: string) => void = (url) => window.location.assign(url),
  body?: AppUpdateRequest,
): Promise<boolean> {
  const answer = await askAppUpdate(body)
  if (!answer) return false
  if (answer.started) openAppUpdatePage(go)
  return true
}

// Opens the app's progress page.
export function openAppUpdatePage(
  go: (url: string) => void = (url) => window.location.assign(url),
) {
  go(APP_UPDATE_PATH)
}

// The task's refusals the desktop app's own updater stands in for.
export const APP_UPDATE_CODES = new Set(['unsupported_shell', 'no_client'])
