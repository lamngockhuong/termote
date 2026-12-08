import { useCallback, useSyncExternalStore } from 'react'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import { onSignedOutElsewhere, onSignedOutHere } from './files-persist'
import { onPaneRemap, remapEntries } from './pane-remap'

// The messages the composer sent that the pane's transcript does not show
// yet: the Chat view draws them as the user's own at once, instead of after
// the send comes back and the next transcript read finds them (a second or
// more). Each goes once its transcript has a user message after the one that
// was last when it was sent, on an error (back in the box), or after
// OUTGOING_EXPIRE_MS should the agent never write it down. Held in memory
// only, never stored.

export type OutgoingState = 'sending' | 'sent' | 'queued'

// An image sent with it: its number in the message, the composer's preview
// of it (null when it could not be drawn) and where it goes in the text, a
// UTF-8 byte offset (none: after the text)
export interface OutgoingImage {
  n: number
  thumb: string | null
  at?: number
}

export interface Outgoing {
  key: number
  text: string
  // The id of the user's last message when it was sent ('' for none)
  after: string
  state: OutgoingState
  images: OutgoingImage[]
  // Queued, and the agent's screen showed it in its queue: drawn there with
  // its images until the transcript has it
  seen?: boolean
}

// A sent message the transcript has not shown by then is dropped: the
// conversation shows it once it comes, as any other.
export const OUTGOING_EXPIRE_MS = 60_000

const EMPTY: Outgoing[] = []
const outgoing = new Map<string, Outgoing[]>()
const listeners = new Set<() => void>()
const timers = new Map<number, ReturnType<typeof setTimeout>>()
let nextKey = 1

const tell = () => {
  for (const fn of listeners) fn()
}

function subscribe(fn: () => void) {
  listeners.add(fn)
  return () => {
    listeners.delete(fn)
  }
}

// Changes the message with key, wherever its pane is now (a tmux window move
// changes the id); fn returning null drops it.
function change(key: number, fn: (o: Outgoing) => Outgoing | null) {
  for (const [paneId, list] of outgoing) {
    const i = list.findIndex((o) => o.key === key)
    if (i === -1) continue
    const next = fn(list[i])
    if (next === list[i]) return
    const rest = next
      ? list.map((o, j) => (j === i ? next : o))
      : list.filter((_, j) => j !== i)
    if (rest.length > 0) outgoing.set(paneId, rest)
    else outgoing.delete(paneId)
    tell()
    return
  }
}

// Adds text and its images as sent to paneId's agent, sending; returns its
// key.
export function addOutgoing(
  paneId: string,
  text: string,
  after: string,
  images: OutgoingImage[] = [],
): number {
  const key = nextKey++
  const list = outgoing.get(paneId) ?? EMPTY
  outgoing.set(paneId, [
    ...list,
    { key, text, after, state: 'sending', images },
  ])
  tell()
  return key
}

// The send came back: sent, or queued by the agent. Either is dropped after
// OUTGOING_EXPIRE_MS if still here.
export function settleOutgoing(key: number, state: 'sent' | 'queued') {
  change(key, (o) => ({ ...o, state }))
  clearTimeout(timers.get(key))
  timers.set(
    key,
    setTimeout(() => removeOutgoing(key), OUTGOING_EXPIRE_MS),
  )
}

// The agent's screen shows the queued message in its queue: kept, without
// the time it would be dropped after, for as long as the screen shows it.
export function seeOutgoing(key: number) {
  clearTimeout(timers.get(key))
  timers.delete(key)
  change(key, (o) => (o.seen ? o : { ...o, seen: true }))
}

// A message seen in the queue is gone from it: the agent took it (the
// transcript has it soon) or the user took it out. Dropped after
// OUTGOING_EXPIRE_MS if still here.
export function leftQueue(key: number) {
  if (timers.has(key)) return
  timers.set(
    key,
    setTimeout(() => removeOutgoing(key), OUTGOING_EXPIRE_MS),
  )
}

export function removeOutgoing(key: number) {
  clearTimeout(timers.get(key))
  timers.delete(key)
  change(key, () => null)
}

// paneId's messages not shown yet, in the order sent
export function useOutgoing(paneId: string | undefined): Outgoing[] {
  const get = useCallback(
    () => (paneId ? (outgoing.get(paneId) ?? EMPTY) : EMPTY),
    [paneId],
  )
  return useSyncExternalStore(subscribe, get)
}

// Which messages the transcript shows now, each by the user message that is
// it: the first one after the message that was last when it was sent, not
// already another's. The rest still wait. A user row of tool results only is
// the agent's.
export function matchOutgoing(
  list: Outgoing[],
  entries: TranscriptEntry[],
): { waiting: Outgoing[]; arrived: Outgoing[]; shownAs: string[] } {
  if (list.length === 0) return { waiting: EMPTY, arrived: EMPTY, shownAs: [] }
  const said = entries
    .filter((e) => e.role === 'user' && e.parts.some((p) => p.kind !== 'tool'))
    .map((e) => e.id)
  const waiting: Outgoing[] = []
  const arrived: Outgoing[] = []
  const shownAs: string[] = []
  let next = 0
  for (const o of list) {
    const start = Math.max(next, o.after ? said.indexOf(o.after) + 1 : 0)
    if (start < said.length) {
      arrived.push(o)
      shownAs.push(said[start])
      next = start + 1
    } else {
      waiting.push(o)
    }
  }
  return { waiting, arrived, shownAs }
}

function forget() {
  if (outgoing.size === 0) return
  for (const t of timers.values()) clearTimeout(t)
  timers.clear()
  outgoing.clear()
  tell()
}

// A message follows its pane to the id it has now.
onPaneRemap((shift) => {
  remapEntries(outgoing, shift)
  tell()
})

onSignedOutHere(forget)
onSignedOutElsewhere(forget)

// For tests: forget every message, and forget them again on sign-out
// (resetFilesPersist drops the listeners).
export function resetOutgoing() {
  forget()
  onSignedOutHere(forget)
  onSignedOutElsewhere(forget)
}
