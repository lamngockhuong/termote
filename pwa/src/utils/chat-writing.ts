// The reply an agent is writing, as its terminal shows it (activity.writing,
// read by the server off the screen it already captures for the working
// line). Only the terminal is read; nothing is asked of the agent.

// The screen wraps a paragraph at the terminal's width: its rows join again,
// so the preview wraps at the view's. A list item or an indented row starts
// a row of its own, and a blank row ends a paragraph.
export function unwrapRows(text: string): string {
  const out: string[] = []
  for (const row of text.split('\n')) {
    const prev = out.length ? out[out.length - 1] : ''
    const own = /^\s*(?:[-*•]|\d+[.)])\s|^\s{2,}\S/.test(row)
    if (prev.trim() && row.trim() && !own) {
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

// Whether the transcript has the block already: one of its last texts
// starts the same way. Then the preview goes, the reply shows in its place.
export function inTranscript(writing: string, texts: string[]): boolean {
  const key = letters(writing.replace(/^…/, '')).slice(0, 60)
  if (!key) return true
  return texts.some((t) => letters(t).includes(key))
}
