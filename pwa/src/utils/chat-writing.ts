import type { TranscriptEntry } from '../hooks/use-mux-api'

// The reply an agent is writing, as its terminal shows it (activity.writing,
// read by the server off the screen it already captures for the working
// line). Only the terminal is read; nothing is asked of the agent.

// A list item's marker and the spaces after it: its text starts after them
const ITEM = /^\s*(?:[-*•]|\d+[.)])\s+/

// The screen wraps a paragraph at the terminal's width: its rows join again,
// so the preview wraps at the view's. A list item or an indented row starts
// a row of its own, and a blank row ends a paragraph; a row indented to the
// text of the item over it is that item's, wrapped (a nested item, a code row
// indented otherwise and the next item stay apart).
export function unwrapRows(text: string): string {
  const out: string[] = []
  for (const row of text.split('\n')) {
    const prev = out.length ? out[out.length - 1] : ''
    const own = ITEM.test(row) || /^\s{2,}\S/.test(row)
    const item = ITEM.exec(prev)?.[0]
    const wrapped =
      !!item &&
      !ITEM.test(row) &&
      row.length - row.trimStart().length === item.length
    if (prev.trim() && row.trim() && (!own || wrapped)) {
      out[out.length - 1] = `${prev} ${row.trim()}`
    } else {
      out.push(row)
    }
  }
  return out.join('\n')
}

// Letters and digits only: the screen draws Markdown (no "**", "#" or "`"),
// the transcript holds it
function letters(text: string): string {
  return text.replace(/[^\p{L}\p{N}]+/gu, '').toLowerCase()
}

// A Markdown link or image: the screen shows its label, not its URL
const LINK = /!?\[([^\]]*)\]\([^)]*\)/g

// The agent's texts since the reader's last message (a tool's result is the
// agent's turn going on)
export function turnTexts(entries: TranscriptEntry[]): string[] {
  let start = 0
  entries.forEach((e, i) => {
    if (e.role === 'user' && e.parts.some((p) => p.kind !== 'tool'))
      start = i + 1
  })
  return entries
    .slice(start)
    .filter((e) => e.role === 'assistant')
    .map((e) =>
      e.parts
        .filter((p) => p.kind === 'text' && p.text)
        .map((p) => p.text)
        .join('\n'),
    )
}

// Whether the transcript has the block already: one of the turn's texts
// holds all of it, not only its start (two replies can open alike). Then the
// preview goes, the reply shows in its place.
export function inTranscript(writing: string, texts: string[]): boolean {
  const key = letters(writing.replace(/^…/, ''))
  if (!key) return true
  return texts.some((t) => letters(t.replace(LINK, '$1')).includes(key))
}

// The block's letters, the key two reads of it are compared by
export function writingKey(writing: string): string {
  return letters(writing.replace(/^…/, ''))
}

// What the turn's texts have new since the last read: a text added, or what
// a text grown by a block (an entry's texts are joined) has after its old
// end, so the block that came in is what opens it
export function newTexts(prev: string[], next: string[]): string[] {
  return next.flatMap((t, i) => {
    const old = prev[i]
    if (old === t) return []
    return old !== undefined && t.startsWith(old) ? [t.slice(old.length)] : [t]
  })
}

// How many letters of a block's start a new text must open with
const OPENING = 32

// Whether a text that just reached the transcript opens as the block shown
// does: the screen can draw a block too unlike its transcript text for
// inTranscript to find it, so its arrival takes the preview away. A clipped
// block is looked for anywhere in the text.
export function opensAlike(writing: string, text: string): boolean {
  const key = writingKey(writing).slice(0, OPENING)
  const t = letters(text.replace(LINK, '$1'))
  if (!key) return false
  return writing.startsWith('…') ? t.includes(key) : t.startsWith(key)
}
