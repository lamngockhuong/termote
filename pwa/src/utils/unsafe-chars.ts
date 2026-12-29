// Characters that can make text read as something it is not: C0 and C1
// controls, the bidi marks (the Arabic letter mark U+061C too), embeddings,
// overrides and isolates (U+202E makes "0001" read "1000"), the line and
// paragraph separators, and the characters that show nothing: zero-width
// spaces, the soft hyphen, invisible operators, interlinear annotation
// marks, the Hangul fillers and the tag characters (which can spell out
// hidden text, at the cost of showing the tags of a subdivision flag, the
// black flag U+1F3F4 followed by tags). The zero-width joiner and
// non-joiner stay: they join emoji (👩‍💻) and shape Indic and Persian text. A notification strips them
// from a name (cleanName in agent-notify.ts, and public/notify-sw.js, which
// cannot import this); the table view and the agent overview show them as
// ⟨U+XXXX⟩.
const INVISIBLE =
  '\\u00ad\\u061c\\u115f\\u1160\\u180e\\u200b\\u200e\\u200f\\u2028-\\u202e\\u2060-\\u2064' +
  '\\u2066-\\u2069\\u3164\\ufeff\\uffa0\\ufff9-\\ufffb\\u{e0000}-\\u{e007f}'

export const UNSAFE_CHARS = new RegExp(
  `[\\u0000-\\u001f\\u007f-\\u009f${INVISIBLE}]`,
  'gu',
)

// The other characters Unicode shows as nothing (the grapheme joiner, the
// Khmer, Mongolian and supplementary variation marks, unassigned ones). Some
// shape the letter before them, so a name or a file name keeps them; text
// shown to be checked marks them, since a run of them can spell out hidden
// words.
const SHAPING =
  '\\u034f\\u17b4\\u17b5\\u180b-\\u180d\\u180f\\u2065\\u206a-\\u206f\\ufff0-\\ufff8' +
  '\\u{1bca0}-\\u{1bca3}\\u{1d173}-\\u{1d17a}\\u{e0080}-\\u{e0fff}'

const MARKED = new RegExp(
  `[\\u0000-\\u001f\\u007f-\\u009f${INVISIBLE}${SHAPING}]`,
  'gu',
)

// The same, less tab and line feed, which a value may hold as text
const SHOWN = new RegExp(
  `[\\u0000-\\u0008\\u000b-\\u001f\\u007f-\\u009f${INVISIBLE}${SHAPING}]`,
  'gu',
)

function mark(c: string): string {
  return `⟨U+${Number(c.codePointAt(0)).toString(16).toUpperCase().padStart(4, '0')}⟩`
}

// value with every unsafe character written as ⟨U+XXXX⟩. On one line (a
// table cell) a line break is ↵; multiline keeps it, CRLF as one break.
export function visibleUnsafe(value: string, multiline = false): string {
  const lines = multiline
    ? value.replace(/\r\n/g, '\n')
    : value.replace(/\r?\n/g, '↵')
  return lines.replace(SHOWN, mark)
}

// value with every unsafe character written as ⟨U+XXXX⟩, tab and line feed
// too: a line copied to be pasted, where a shell runs what follows a line
// break
export function markAllUnsafe(value: string): string {
  return value.replace(MARKED, mark)
}

// value cut into plain runs and the unsafe characters between them (tab and
// line feed count as plain), each with its ⟨U+XXXX⟩ mark, so a view can show
// the mark and still copy the character itself
export function splitUnsafe(
  value: string,
): Array<{ text: string; mark?: string }> {
  const parts: Array<{ text: string; mark?: string }> = []
  let last = 0
  for (const m of value.matchAll(SHOWN)) {
    if (m.index > last) parts.push({ text: value.slice(last, m.index) })
    parts.push({ text: m[0], mark: mark(m[0]) })
    last = m.index + m[0].length
  }
  if (last < value.length) parts.push({ text: value.slice(last) })
  return parts
}

// What the server refuses in an agent's proposal, one character at a time
// (hidesText in server/pr_trigger_proposal.go): every format character but
// the joiners, those above, and the variation selectors no emoji uses
const HIDDEN = new RegExp(
  `[\\p{Cf}\\u0000-\\u0008\\u000b-\\u001f\\u007f-\\u009f\\ufe00-\\ufe0d${INVISIBLE}${SHAPING}]`,
  'u',
)

// The joiners and variation selectors
const QUIET = /^(?:\u200c|\u200d|[\ufe00-\ufe0f])$/

// Nothing to mark: most prompts, and one is read again at each render
const PLAIN = /^[\t\n -~]*$/

// value with every character its reader would not see written as ⟨U+XXXX⟩,
// and how many there are: visibleUnsafe's, and the joiners and variation
// selectors that no emoji or script needs, right after another one (but for
// a joiner after U+FE0F), since runs of them can spell out hidden words. Line
// breaks and tabs stay. For a text the user approves, and for one in a field,
// which shows none of them.
export function markHidden(value: string): { text: string; count: number } {
  if (PLAIN.test(value)) return { text: value, count: 0 }
  let text = ''
  let count = 0
  let last = ''
  for (const c of value) {
    const joiner = c === '\u200c' || c === '\u200d'
    const hidden =
      (!joiner && HIDDEN.test(c)) ||
      (QUIET.test(c) && QUIET.test(last) && !(joiner && last === '\ufe0f'))
    text += hidden ? mark(c) : c
    if (hidden) count++
    last = c
  }
  return { text, count }
}

// markHidden for a name, a path or a command approved with the prompt, on one
// line: a line break is ↵
export function markHiddenLine(value: string): string {
  return visibleUnsafe(markHidden(value).text)
}
