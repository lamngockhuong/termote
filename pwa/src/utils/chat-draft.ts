import {
  clearedAt,
  onSignedOutElsewhere,
  onSignedOutHere,
  sessionKeys,
} from './files-persist'
import { type PaneShift, remapEntries } from './pane-remap'
import type { SlashCommand } from './slash-commands'

// The Chat view's unsent message, per pane, for this tab of the browser.

const draftKey = (paneId: string) => `termote-chat-draft:${paneId}`
// When that draft was last written (ms), beside it: its text stays as every
// version reads it
const atKey = (paneId: string) => `termote-chat-draft-at:${paneId}`

interface KeptDraft {
  text: string
  // 0: not known (a version that kept no time wrote it)
  at: number
}

// What storage holds for paneId. A draft not written after this device was
// last cleared is dropped: one of an unknown time too, so what an older
// version kept stays only while no clear is known.
function readDraft(paneId: string): KeptDraft {
  try {
    const text = sessionStorage.getItem(draftKey(paneId)) ?? ''
    const at = Number(sessionStorage.getItem(atKey(paneId))) || 0
    const since = clearedAt()
    if (!text || !since || at > since) return { text, at }
    writeDraft(paneId, { text: '', at: 0 })
  } catch {
    // No storage: nothing kept
  }
  return { text: '', at: 0 }
}

// Both or neither: a text without its time would be dropped as one of before
// the last clear. False when storage refused it (a private window, no room
// left): what was kept before stays, with its own time.
function writeDraft(paneId: string, { text, at }: KeptDraft): boolean {
  let was: string | null = null
  try {
    if (!text) {
      sessionStorage.removeItem(draftKey(paneId))
      sessionStorage.removeItem(atKey(paneId))
      return true
    }
    was = sessionStorage.getItem(atKey(paneId))
    sessionStorage.setItem(atKey(paneId), String(at))
    sessionStorage.setItem(draftKey(paneId), text)
    return true
  } catch {
    try {
      if (was === null) sessionStorage.removeItem(atKey(paneId))
      else sessionStorage.setItem(atKey(paneId), was)
    } catch {
      // No storage: the draft is in memory only
    }
    return false
  }
}

export function loadDraft(paneId: string): string {
  return readDraft(paneId).text
}

export function saveDraft(paneId: string, text: string, at = Date.now()) {
  writeDraft(paneId, { text, at })
}

// Every draft of this tab, and what waits to be put in one: when this device
// is cleared at sign-out, since a draft may hold a template filled with a
// selection or a path.
export function clearChatDrafts() {
  inserts.clear()
  for (const prefix of [draftKey(''), atKey('')])
    for (const key of sessionKeys(prefix)) sessionStorage.removeItem(key)
}

// Drops the drafts of before the last clear, as the PWA loads: a pane that
// is never opened again would keep its own
function dropClearedDrafts() {
  const prefix = draftKey('')
  for (const key of sessionKeys(prefix)) readDraft(key.slice(prefix.length))
}
dropClearedDrafts()

// Each draft follows its pane to the id it has now, all at once (a shifted
// run is a chain); one whose pane is gone, or whose id now names another
// pane, is dropped. Called on every applied snapshot, since the Chat view
// (which reads them) may not be loaded. A moved draft keeps its time; one
// storage refuses is dropped, never leaving its pane another's.
export function remapChatDrafts(shift: PaneShift) {
  const moved = new Map<string, KeptDraft>()
  for (const [from, to] of shift.moved) {
    const draft = readDraft(from)
    if (draft.text) moved.set(to, draft)
  }
  for (const id of [...shift.stale, ...moved.keys()]) saveDraft(id, '')
  for (const [id, draft] of moved) writeDraft(id, draft)
  remapEntries(inserts, shift)
}

// Each draft kept under a key in moves goes to its value, unless a draft is
// already kept there (tabPaneMoves), with its time. The old key is emptied
// first, so the move needs no room of its own, and takes it back if refused.
export function adoptChatDrafts(moves: Map<string, string>) {
  for (const [from, to] of moves) {
    const draft = readDraft(from)
    if (!draft.text) continue
    const taken = loadDraft(to)
    saveDraft(from, '')
    if (!taken && !writeDraft(to, draft)) writeDraft(from, draft)
  }
}

// Text for the draft (a filled prompt template), put where the caret is.
// at: the "/name" typed in the draft that it replaces, when the draft
// still holds was between start and end.
export interface TextInsert {
  text: string
  at?: { start: number; end: number; was: string }
  // After the whole draft instead, a blank line between them, the caret at
  // the end (a reply the desktop app kept: nothing of the draft replaced)
  append?: true
  // Runs once the composer put it in its draft
  onTaken?: () => void
}

// What the command palette or a template asks paneId's Chat composer to put
// in its draft: a command (in front of the draft), text, or nothing (null:
// focus only).
export type DraftInsert = SlashCommand | TextInsert | null

export const isTextInsert = (i: DraftInsert): i is TextInsert =>
  i !== null && 'text' in i

// Held in memory, so it reaches a composer that mounts later, and one whose
// storage fails; it follows its pane when ids shift. agent: the pane's agent
// when it was asked, so another agent started there since never gets it.
const inserts = new Map<string, { item: DraftInsert; agent?: string }>()
const insertListeners = new Set<() => void>()

export function requestDraftInsert(
  paneId: string,
  item: DraftInsert = null,
  agent?: string,
) {
  inserts.set(paneId, { item, agent })
  for (const fn of insertListeners) fn()
}

// What waits for paneId's composer, taken (once): undefined when nothing,
// or when it was asked for another agent than agent
export function takeDraftInsert(
  paneId: string,
  agent?: string,
): DraftInsert | undefined {
  const c = inserts.get(paneId)
  inserts.delete(paneId)
  if (!c || (c.agent !== undefined && c.agent !== agent)) return undefined
  return c.item
}

// Runs fn when a command is asked for; returns the unregister
export function onDraftInsert(fn: () => void): () => void {
  insertListeners.add(fn)
  return () => {
    insertListeners.delete(fn)
  }
}

const clearIfCleared = (cleared: boolean) => {
  if (cleared) clearChatDrafts()
}

// Signing out and clearing this device clears them (a plain sign-out keeps
// them for the next sign-in); tests call it again after resetFilesPersist.
export function clearChatDraftsOnSignOut() {
  onSignedOutHere(clearIfCleared)
  onSignedOutElsewhere(clearIfCleared)
}
clearChatDraftsOnSignOut()
