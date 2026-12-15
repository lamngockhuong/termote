import { useEffect } from 'react'
import { currentMachine } from '../utils/api-base'
import { requestDraftInsert } from '../utils/chat-draft'
import { parseDeepLink } from '../utils/deep-link'

// A reply typed in a done notification of the desktop app that could not be
// sent (a draft in the agent's box, another session, a "!"...) is kept by
// the app's Go side, in memory, for its pane (desktop/internal/core/
// held_reply.go). The page asks for it when a pane's Chat opens, however it
// was opened (the notification, the sidebar, a reload for another machine),
// and when the app tells it (HELD_REPLY_EVENT, after opening a pane's Chat
// from a notification); it puts the reply after the composer's draft, never
// sends it, and confirms once the composer took it: only then does the app
// drop it.

// The page event the app sends after opening a pane's Chat (heldReplyEvent
// in desktop/main.go): it carries no data.
export const HELD_REPLY_EVENT = 'termote-desktop-held-reply'

export const HELD_REPLY_PATH = '/desktop/held-reply'

interface Held {
  text: string
  id: string
}

// The ids given to a composer already: two asks for one reply put it once
const placed = new Set<string>()

export function resetHeldRepliesForTest() {
  placed.clear()
}

async function readHeld(pane: string): Promise<Held | null> {
  const q = new URLSearchParams({ pane })
  const machine = currentMachine()
  if (machine) q.set('machine', machine)
  const res = await fetch(`${HELD_REPLY_PATH}?${q}`, { cache: 'no-store' })
  if (res.status !== 200) return null
  const body = (await res.json()) as Partial<Held>
  if (typeof body.text !== 'string' || !body.text) return null
  if (typeof body.id !== 'string') return null
  return { text: body.text, id: body.id }
}

function confirmTaken(id: string) {
  fetch(HELD_REPLY_PATH, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ id }),
  }).catch(() => {})
}

// Gives pane's composer its kept reply; focus: the composer is focused
// when none is kept too (the Reply button of a Linux notification). A
// failed ask leaves the reply with the app until it expires.
async function take(pane: string, focus: boolean) {
  let held: Held | null = null
  try {
    held = await readHeld(pane)
  } catch {
    return
  }
  if (!held) {
    if (focus) requestDraftInsert(pane, null)
    return
  }
  if (placed.has(held.id)) return
  placed.add(held.id)
  const { id } = held
  requestDraftInsert(pane, {
    text: held.text,
    append: true,
    onTaken: () => confirmTaken(id),
  })
}

interface Options {
  // The desktop app only
  enabled: boolean
  // The pane on screen, and whether its Chat is
  paneId?: string
  chat: boolean
}

export function useDesktopHeldReply({ enabled, paneId, chat }: Options) {
  useEffect(() => {
    if (!enabled || !chat || !paneId) return
    void take(paneId, false)
  }, [enabled, chat, paneId])

  useEffect(() => {
    if (!enabled) return
    // The pane the app just opened: the link is in place already, the
    // page may not show it yet
    const onEvent = () => {
      const pane = parseDeepLink(window.location.hash)?.pane
      if (pane) void take(pane, true)
    }
    window.addEventListener(HELD_REPLY_EVENT, onEvent)
    return () => window.removeEventListener(HELD_REPLY_EVENT, onEvent)
  }, [enabled])
}
