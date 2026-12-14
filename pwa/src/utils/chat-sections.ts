// An agent's reply cut where its subject changes, for the bubbles layout of
// the Chat view (each part a box of its own): after a leading "Corrected
// message: …" (a rewording of the reader's message, before the answer), at
// a heading, at a short lead-in that ends with ":" ("What's still needed:",
// the list or table under it going with it), and before a closing
// question. Paragraphs of one subject stay together, and a code block is
// never cut, whatever blank lines it holds.

// A fence: its run of backticks or tildes, and what follows it
const FENCE = /^\s*(`{3,}|~{3,})(.*)$/
export const CORRECTED = /^(?:\*\*|__)?corrected message\b/i
const HEADING = /^#{1,6}\s/
// A lead-in: one row, short, ending with ":" (bold or not)
const LEAD = /:(?:\*\*|__)?\s*$/
const LEAD_MAX = 120

// A link's reference definition ("[d]: https://…")
const DEFINITION = /^ {0,3}\[[^\]]+\]:\s*\S/

// Each row of a Markdown text, and whether it is in a fenced block, its
// fences included. A block closes only on a fence of its opener's character,
// at least as long, with nothing after it: a shorter one inside is its text.
function fenced(text: string): [string, boolean][] {
  let open = ''
  return text.split('\n').map((row) => {
    const m = FENCE.exec(row)
    if (!open) {
      if (m) open = m[1]
      return [row, !!m]
    }
    if (
      m &&
      m[1][0] === open[0] &&
      m[1].length >= open.length &&
      !m[2].trim()
    ) {
      open = ''
    }
    return [row, true]
  })
}

// The blocks of a Markdown text: runs of rows between blank rows, a fenced
// block whole
function blocks(text: string): string[][] {
  const out: string[][] = []
  let cur: string[] = []
  for (const [row, fence] of fenced(text)) {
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
  const out = parts.map((p) => p.map((b) => b.join('\n')).join('\n\n'))
  // Each part is read on its own: a link's reference definitions, wherever
  // the reply puts them, go with every part so its links still resolve
  const defs = fenced(text)
    .filter(([row, fence]) => !fence && DEFINITION.test(row))
    .map(([row]) => row)
  if (!defs.length || out.length < 2) return out
  return out.map((p) => {
    const own = new Set(p.split('\n'))
    const add = defs.filter((d) => !own.has(d))
    return add.length ? `${p}\n\n${add.join('\n')}` : p
  })
}

// A reply's leading "Corrected message: …" block and the text after it, or
// null when it does not start with one
export function leadingCorrection(
  text: string,
): { key: string; rest: string } | null {
  const bs = blocks(text)
  if (!bs.length || !CORRECTED.test(bs[0][0].trim())) return null
  return {
    // Its words and punctuation, without the emphasis or spacing ("1.5
    // seconds" is not "15 seconds")
    key: bs[0]
      .join(' ')
      .toLowerCase()
      .replace(/[*_`]/g, '')
      .replace(/\s+/g, ' ')
      .trim(),
    rest: bs
      .slice(1)
      .map((b) => b.join('\n'))
      .join('\n\n'),
  }
}
