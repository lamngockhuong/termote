import { isDesktop } from './desktop'
import { TOKEN_EVENT } from './desktop-net'

// Tells the desktop app whether this window's page holds changes of files
// that closing it would lose: its web view runs no beforeunload as the app
// quits or the window closes, so the app's Go side asks instead, in a native
// dialog (desktop/unsaved.go). Only yes or no goes, never a file's name.

export const DESKTOP_UNSAVED_PATH = '/desktop/unsaved'
const RETRY_MS = 1000

let wanted = false
// What the app was last told, undefined when a request failed: it may have
// reached the app all the same. A page starts as one without changes
let told: boolean | undefined = false
let sending = false
let retry: ReturnType<typeof setTimeout> | undefined
let listening = false

export function reportUnsaved(unsaved: boolean): void {
  if (!isDesktop()) return
  if (!listening) {
    listening = true
    // The app forgets what it was told as it gives the token
    window.addEventListener(TOKEN_EVENT, onToken)
  }
  wanted = unsaved
  void send()
}

function onToken() {
  told = false
  void send()
}

// One request at a time, so the app's last word is the newest state; one
// that failed is sent again
async function send() {
  if (sending || wanted === told) return
  clearTimeout(retry)
  sending = true
  const unsaved = wanted
  let ok = false
  try {
    const res = await fetch(DESKTOP_UNSAVED_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ unsaved }),
    })
    ok = res.ok
  } catch {
    // Sent again below
  }
  sending = false
  if (ok) {
    told = unsaved
    void send()
  } else {
    told = undefined
    retry = setTimeout(() => void send(), RETRY_MS)
  }
}

export function resetUnsavedForTest() {
  clearTimeout(retry)
  window.removeEventListener(TOKEN_EVENT, onToken)
  wanted = told = sending = listening = false
}
