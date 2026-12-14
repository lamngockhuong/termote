import type { TranscriptEntry } from '../hooks/use-mux-api'
import { leadingCorrection } from './chat-sections'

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
    if (e.role === 'user') {
      // The reader's message (a tool's result is the agent's turn going on)
      if (e.parts.some((p) => p.kind !== 'tool')) seen = new Set()
      return
    }
    if (e.role !== 'assistant') return
    const k = e.parts.findIndex((p) => p.kind === 'text')
    if (k < 0) return
    const c = leadingCorrection(e.parts[k].text ?? '')
    if (!c) return
    if (!seen.has(c.key)) {
      seen.add(c.key)
      return
    }
    const parts = e.parts.flatMap((p, j) =>
      j !== k ? [p] : c.rest.trim() ? [{ ...p, text: c.rest }] : [],
    )
    out.set(i, parts.length ? { ...e, parts } : null)
  })
  return out
}
