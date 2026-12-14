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

// A link's reference definition ("[d]: https://…"), its destination on
// that row or the next, its title maybe over several rows
const DEFINITION = /^ {0,3}\[[^\]]+\]:/
// A row that starts a block of its own, ending a paragraph or a title left
// open: a heading, a thematic break, a quote or a list item
const INTERRUPTS =
  /^ {0,3}(?:#{1,6}(?:\s|$)|>|([-*_])(?: *\1){2,} *$|[-+*]\s+\S|1[.)]\s+\S)/

// A block of one row, after which a new block starts: a heading or a
// thematic break
const ONE_ROW = /^ {0,3}(?:#{1,6}(?:\s|$)|([-*_])(?: *\1){2,} *$)/

// What closes a title that opens with each mark
const TITLE_CLOSE: Record<string, string> = { '"': '"', "'": "'", '(': ')' }

// Whether a definition's rows so far wait for the next: no destination yet,
// or a title not closed
function unfinished(def: string): boolean {
  const after = def.slice(def.indexOf(']:') + 2).trim()
  if (!after) return true
  const title = after.replace(/^(?:<[^>]*>|\S+)/, '').trim()
  const close = TITLE_CLOSE[title[0]]
  return !!close && (title.length < 2 || !title.endsWith(close))
}
// A row of an indented code block: text at column 4 or more, a tab moving
// to the next multiple of 4 ("  \t" is 4 too)
function isIndented(row: string): boolean {
  let col = 0
  for (const ch of row) {
    if (ch === ' ') col++
    else if (ch === '\t') col += 4 - (col % 4)
    else return col >= 4
  }
  return false
}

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

// Each row of a Markdown text, and whether it is code: in a fenced block,
// or in an indented one (after a blank row, it goes on over blank rows while
// the rows after them are indented too)
function code(text: string): [string, boolean][] {
  const rows = fenced(text)
  const blank = (i: number) => !rows[i][1] && rows[i][0].trim() === ''
  const indented = (i: number) => !rows[i][1] && isIndented(rows[i][0])
  let open = false
  // The first row after the blank run being read, and whether it is
  // indented: each run scanned and its next row read once
  let runEnd = 0
  let runIndented = false
  return rows.map(([row, fence], i) => {
    if (fence) {
      open = false
      return [row, true]
    }
    if (indented(i) && (open || i === 0 || blank(i - 1))) {
      open = true
      return [row, true]
    }
    if (!blank(i)) {
      open = false
      return [row, false]
    }
    if (i >= runEnd) {
      runEnd = i + 1
      while (runEnd < rows.length && blank(runEnd)) runEnd++
      runIndented = runEnd < rows.length && indented(runEnd)
    }
    return [row, open && runIndented]
  })
}

// The blocks of a Markdown text: runs of rows between blank rows, a code
// block whole
function blocks(text: string): string[][] {
  const out: string[][] = []
  let cur: string[] = []
  for (const [row, fence] of code(text)) {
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
  b.length <= 3 && b.join(' ').trim().endsWith('?')

// A block that starts with code: never a heading, lead-in or question
const isCode = (b: string[]) => FENCE.test(b[0]) || isIndented(b[0])

// The reference definitions of a Markdown text, outside code, each whole:
// with the rows its destination and title go on to, up to a blank row. One
// left unfinished there is none.
function definitions(text: string): string[] {
  const rows = code(text)
  const out: string[] = []
  // A definition only starts a block: after a blank row, code, a heading, a
  // thematic break or another definition. A row under a paragraph, a list
  // item or a quote goes on with it (a lazy continuation), and so do the
  // rows a definition took (its destination, its title's) or those of one
  // left unfinished, which is a paragraph.
  let next = 0
  let starts = true
  rows.forEach(([row, isCodeRow], i) => {
    if (i < next) return
    if (isCodeRow || !row.trim()) {
      starts = true
      return
    }
    if (!starts || !DEFINITION.test(row)) {
      starts = ONE_ROW.test(row)
      return
    }
    let def = row
    for (
      next = i + 1;
      unfinished(def) &&
      next < rows.length &&
      !rows[next][1] &&
      rows[next][0].trim() &&
      !INTERRUPTS.test(rows[next][0]);
      next++
    ) {
      def += `\n${rows[next][0]}`
    }
    starts = !unfinished(def)
    if (starts) out.push(def)
  })
  return out
}

export function splitReply(text: string): string[] {
  const bs = blocks(text)
  if (bs.length < 2) return [text]
  const parts: string[][][] = [[bs[0]]]
  bs.slice(1).forEach((b, k) => {
    const i = k + 1
    const cut =
      (i === 1 && CORRECTED.test(bs[0][0].trim())) ||
      (!isCode(b) &&
        (HEADING.test(b[0].trim()) ||
          isLead(b) ||
          (i === bs.length - 1 && isQuestion(b))))
    if (cut) parts.push([b])
    else parts[parts.length - 1].push(b)
  })
  const out = parts.map((p) => p.map((b) => b.join('\n')).join('\n\n'))
  // Each part is read on its own: a link's reference definitions, wherever
  // the reply puts them, go with every part so its links still resolve
  const defs = definitions(text)
  if (!defs.length || out.length < 2) return out
  return out.map((p) => {
    // A definition the part holds as rows of its own, not words in a row
    const own = `\n${p}\n`
    const add = defs.filter((d) => !own.includes(`\n${d}\n`))
    return add.length ? `${p}\n\n${add.join('\n')}` : p
  })
}

// A correction's words and punctuation, without its formatting: bold (a
// pair of "**" or of "__" around text, not inside a word), code marks and
// spacing. "1.5 seconds" is not "15 seconds", nor "user__id" "userid", and
// inline code keeps all it holds.
function correctionKey(text: string): string {
  // Inline code is set aside while the bold around it goes ("**`x`**" is
  // "`x`"), then put back as it is
  const codes: string[] = []
  return text
    .toLowerCase()
    .replace(/`([^`]*)`/g, (_, c: string) => `\uE000${codes.push(c) - 1}\uE001`)
    .replace(/\*\*(.+?)\*\*/g, '$1')
    .replace(/(?<![\p{L}\p{N}_])__(.+?)__(?![\p{L}\p{N}_])/gu, '$1')
    .replace(/`/g, '')
    .replace(/\uE000(\d+)\uE001/g, (_, i: string) => codes[Number(i)])
    .replace(/\s+/g, ' ')
    .trim()
}

// A reply's leading "Corrected message: …" block and the text after it, or
// null when it does not start with one
export function leadingCorrection(
  text: string,
): { key: string; rest: string } | null {
  const bs = blocks(text)
  if (!bs.length || !CORRECTED.test(bs[0][0].trim())) return null
  return {
    key: correctionKey(bs[0].join(' ')),
    rest: bs
      .slice(1)
      .map((b) => b.join('\n'))
      .join('\n\n'),
  }
}
