import { useSyncExternalStore } from 'react'
import { pasteablePath } from '../utils/file-drop'
import { onPaneRemap, remapEntries } from '../utils/pane-remap'

// At most this many files on one message
export const MAX_CHAT_FILES = 20

// A file dropped on the Chat composer (desktop app): its path as the
// server's panes see it. Nothing is uploaded; the message names the path
// and the agent reads the file there.
export interface ChatFile {
  key: number
  path: string
}

// Each pane's files, out of the composer so they survive its remount and
// follow their pane when its id shifts, as its images do.
const lists = new Map<string, ChatFile[]>()
const listeners = new Set<() => void>()
const NONE: ChatFile[] = []
let seq = 0

function notify() {
  for (const fn of listeners) fn()
}

function subscribe(fn: () => void) {
  listeners.add(fn)
  return () => {
    listeners.delete(fn)
  }
}

function setList(paneId: string, update: (list: ChatFile[]) => ChatFile[]) {
  const next = update(lists.get(paneId) ?? NONE)
  if (next.length) lists.set(paneId, next)
  else lists.delete(paneId)
  notify()
}

onPaneRemap((shift) => {
  remapEntries(lists, shift)
  notify()
})

// Adds paths to paneId's files, each once, up to the limit: how many did
// not fit.
export function addChatFiles(paneId: string, paths: string[]): number {
  let left = 0
  setList(paneId, (list) => {
    const have = new Set(list.map((f) => f.path))
    const out = [...list]
    for (const path of paths) {
      if (have.has(path)) continue
      if (out.length >= MAX_CHAT_FILES) {
        left++
        continue
      }
      have.add(path)
      out.push({ key: ++seq, path })
    }
    return out
  })
  return left
}

// Puts files back (a message that did not go), after the ones there now
export function restoreChatFiles(paneId: string, items: ChatFile[]) {
  if (items.length === 0) return
  setList(paneId, (list) => {
    const have = new Set(list.map((f) => f.path))
    return [...list, ...items.filter((f) => !have.has(f.path))].slice(
      0,
      MAX_CHAT_FILES,
    )
  })
}

export function removeChatFile(paneId: string, key: number) {
  setList(paneId, (list) => list.filter((f) => f.key !== key))
}

export function clearChatFiles(paneId: string) {
  setList(paneId, () => [])
}

// For tests: forget every pane's files.
export function resetChatFiles() {
  lists.clear()
  seq = 0
}

// text with the files' paths after it, a space apart, each quoted when it
// holds whitespace: what the agent receives
export function messageWithFiles(text: string, files: ChatFile[]): string {
  if (files.length === 0) return text
  const paths = files.map((f) => pasteablePath(f.path)).join(' ')
  const body = text.trimEnd()
  return body ? `${body} ${paths}` : paths
}

// The files dropped on paneId's Chat composer
export function useChatFiles(paneId: string): ChatFile[] {
  return useSyncExternalStore(subscribe, () => lists.get(paneId) ?? NONE)
}
