// An agent's reply cut where its subject changes, for the bubbles layout of
// the Chat view (each part a box of its own): after a leading "Corrected
// message: …" (a rewording of the reader's message, before the answer), at
// a heading, at a short lead-in that ends with ":" ("What's still needed:",
// the list or table under it going with it), and before a closing
// question. Paragraphs of one subject stay together, and a code block is
// never cut, whatever blank lines it holds.

const FENCE = /^\s*(```|~~~)/
export const CORRECTED = /^(?:\*\*|__)?corrected message\b/i
const HEADING = /^#{1,6}\s/
// A lead-in: one row, short, ending with ":" (bold or not)
const LEAD = /:(?:\*\*|__)?\s*$/
const LEAD_MAX = 120

// The blocks of a Markdown text: runs of rows between blank rows, a fenced
// block whole
function blocks(text: string): string[][] {
  const out: string[][] = []
  let cur: string[] = []
  let fence = false
  for (const row of text.split('\n')) {
    if (FENCE.test(row)) fence = !fence
    if (!fence && row.trim() === '') {
      if (cur.length) out.push(cur)
      cur = []
    } else {
      cur.push(row)
    }
  }
  if (cur.length) out.push(cur)
  return out
}

const isLead = (b: string[]) =>
  b.length === 1 && b[0].trim().length <= LEAD_MAX && LEAD.test(b[0])

const isQuestion = (b: string[]) =>
  b.length <= 3 && !FENCE.test(b[0]) && b.join(' ').trim().endsWith('?')

export function splitReply(text: string): string[] {
  const bs = blocks(text)
  if (bs.length < 2) return [text]
  const parts: string[][][] = [[bs[0]]]
  bs.slice(1).forEach((b, k) => {
    const i = k + 1
    const first = b[0].trim()
    const cut =
      (i === 1 && CORRECTED.test(bs[0][0].trim())) ||
      HEADING.test(first) ||
      isLead(b) ||
      (i === bs.length - 1 && isQuestion(b))
    if (cut) parts.push([b])
    else parts[parts.length - 1].push(b)
  })
  return parts.map((p) => p.map((b) => b.join('\n')).join('\n\n'))
}

// A reply's leading "Corrected message: …" block and the text after it, or
// null when it does not start with one
export function leadingCorrection(
  text: string,
): { key: string; rest: string } | null {
  const bs = blocks(text)
  if (!bs.length || !CORRECTED.test(bs[0][0].trim())) return null
  return {
    key: bs[0]
      .join(' ')
      .toLowerCase()
      .replace(/[^\p{L}\p{N}]+/gu, ''),
    rest: bs
      .slice(1)
      .map((b) => b.join('\n'))
      .join('\n\n'),
  }
}
