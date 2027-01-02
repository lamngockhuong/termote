import { isDesktop } from './desktop'
import { reportUnsaved } from './desktop-unsaved'

// Changes of files that leaving the page loses. The browser asks by itself
// (beforeunload), but not everywhere: the desktop app's web view on macOS
// leaves at once. So whatever in the app itself leaves the page asks first
// with confirmLeave, drawn by components/leave-dialog.tsx; beforeunload stays
// for what the app does not start (a closed tab, the browser's reload).

// The desktop app asked itself and is about to replace the page
// (letGoScript in desktop/unsaved.go)
export const LEAVE_EVENT = 'termote-desktop-leave'

// keep: what this device keeps stays; clear: it goes too, and the drafts
// kept there with it
export type Leaving = 'keep' | 'clear'

// Drafts with changes, and those the device does not keep
let dirty = false
let lost = false
// The user agreed: the page is on its way out
let agreed = false
let answer: ((yes: boolean) => void) | undefined
// Dialogs mounted: without one (the sign-in page) nothing could answer
let hosts = 0
const listeners = new Set<() => void>()

const askBeforeUnload = (e: BeforeUnloadEvent) => e.preventDefault()

function guard() {
  if (lost && !agreed) window.addEventListener('beforeunload', askBeforeUnload)
  else window.removeEventListener('beforeunload', askBeforeUnload)
}

function changed() {
  for (const fn of listeners) fn()
}

function letGo() {
  agreed = true
  guard()
}

export function setUnsavedDrafts(next: { dirty: boolean; lost: boolean }) {
  // Added once, however often
  if (isDesktop()) window.addEventListener(LEAVE_EVENT, letGo)
  dirty = next.dirty
  lost = next.lost
  guard()
  reportUnsaved(lost)
}

export function leavingLoses(leaving: Leaving = 'keep'): boolean {
  return hosts > 0 && !agreed && (leaving === 'clear' ? dirty : lost)
}

/**
 * Asks before leaving the page loses changes: true when it may leave, which
 * the caller then does (beforeunload no longer asks). Asked again while the
 * question is open: false.
 */
export async function confirmLeave(leaving: Leaving = 'keep') {
  if (!leavingLoses(leaving)) return true
  if (answer) return false
  const yes = await new Promise<boolean>((resolve) => {
    answer = resolve
    changed()
  })
  if (yes) letGo()
  return yes
}

export function answerLeave(yes: boolean) {
  const resolve = answer
  answer = undefined
  changed()
  resolve?.(yes)
}

// The page did not leave after all (a sign-out the server refused): what it
// holds is asked about again
export function stayedOnPage() {
  agreed = false
  guard()
}

export const isAskingLeave = () => answer !== undefined

// The dialog is mounted: fn runs as the question opens or closes. One that
// goes away unanswered keeps the page
export function subscribeLeave(fn: () => void): () => void {
  listeners.add(fn)
  hosts++
  return () => {
    listeners.delete(fn)
    hosts--
    if (hosts === 0) answerLeave(false)
  }
}

export function resetLeaveForTest() {
  answer = undefined
  dirty = lost = agreed = false
  window.removeEventListener(LEAVE_EVENT, letGo)
  guard()
}
