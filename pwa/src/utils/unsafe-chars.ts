// Characters that can make text read as something it is not: C0 and C1
// controls, the bidi marks (the Arabic letter mark U+061C too), embeddings,
// overrides and isolates (U+202E makes "0001" read "1000"), the line and
// paragraph separators, and the characters that show nothing: zero-width
// spaces, the soft hyphen, invisible operators, interlinear annotation
// marks, the grapheme joiner, the Khmer and Mongolian marks and the Hangul
// fillers with no shape, the supplementary variation selectors and the
// tag characters (both can spell out hidden text; it costs showing the tags of
// a subdivision flag, the black flag U+1F3F4 followed by tags). The zero-width joiner and
// non-joiner stay: they join emoji (👩‍💻) and shape Indic and Persian text. A notification strips them
// from a name (cleanName in agent-notify.ts, and public/notify-sw.js, which
// cannot import this); the table view and the agent overview show them as
// ⟨U+XXXX⟩.
const INVISIBLE =
  '\\u00ad\\u034f\\u061c\\u115f\\u1160\\u17b4\\u17b5\\u180b-\\u180f\\u200b\\u200e\\u200f\\u2028-\\u202e\\u2060-\\u206f' +
  '\\u3164\\ufeff\\uffa0\\ufff0-\\ufffb\\u{1bca0}-\\u{1bca3}\\u{1d173}-\\u{1d17a}\\u{e0000}-\\u{e0fff}'

export const UNSAFE_CHARS = new RegExp(
  `[\\u0000-\\u001f\\u007f-\\u009f${INVISIBLE}]`,
  'gu',
)

// The same, less tab and line feed, which a value may hold as text
const SHOWN = new RegExp(
  `[\\u0000-\\u0008\\u000b-\\u001f\\u007f-\\u009f${INVISIBLE}]`,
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
  return value.replace(UNSAFE_CHARS, mark)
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
