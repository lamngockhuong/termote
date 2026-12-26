import type { TranscriptEntry } from '../hooks/use-mux-api'
import { leadingCorrection } from './chat-sections'

// The reader's message (a tool's result is the agent's turn going on)
const opensTurn = (e: TranscriptEntry) =>
  e.role === 'user' && e.parts.some((p) => p.kind !== 'tool')

// The part of a reply that is its first text, and the correction it opens with
function correctionOf(e: TranscriptEntry) {
  if (e.role !== 'assistant') return null
  const part = e.parts.findIndex((p) => p.kind === 'text')
  const c = part < 0 ? null : leadingCorrection(e.parts[part].text ?? '')
  return c && { ...c, part }
}

// An agent asked to reword each message first ("Corrected message: …")
// writes it again at the start of every reply of the turn: one before a
// command, the same at the head of the answer after it. Each reply whose
// first text opens with a correction already shown since the reader's last
// message is given without it (null: nothing left to show), by entry index.
// Only the entries from `from` on are read (those shown): a correction
// first said in history scrolled out of view stays on its copy in view.
export function withoutRepeatedCorrections(
  entries: TranscriptEntry[],
  from = 0,
): Map<number, TranscriptEntry | null> {
  const out = new Map<number, TranscriptEntry | null>()
  let seen = new Set<string>()
  entries.forEach((e, i) => {
    if (i < from) return
    if (opensTurn(e)) seen = new Set()
    const c = correctionOf(e)
    if (!c) return
    if (!seen.has(c.key)) {
      seen.add(c.key)
      return
    }
    const parts = e.parts.flatMap((p, j) =>
      j !== c.part ? [p] : c.rest.trim() ? [{ ...p, text: c.rest }] : [],
    )
    out.set(i, parts.length ? { ...e, parts } : null)
  })
  return out
}

// Where the correction that opens the reply at index is first said in its
// turn: the copy shown, for one said again.
export function firstCorrection(entries: TranscriptEntry[], index: number) {
  const key = correctionOf(entries[index])?.key
  let first = index
  for (let i = index - 1; key && i >= 0 && !opensTurn(entries[i]); i--)
    if (correctionOf(entries[i])?.key === key) first = i
  return first
}
