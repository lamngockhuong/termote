// A large Markdown file cut into chunks that render on their own, for the
// preview to draw only those near the screen. One scan of its lines, no
// markdown parser: it cuts at the start of a block of the top level (a
// heading first) or between two bulleted items there, never inside an item, a
// numbered list, a code block, a table, a footnote or an HTML element closed
// further down, and gathers what a chunk needs from the rest of the file: link
// and footnote definitions, the headings, how many diagrams come before. Its
// time grows with the file's size, whatever the file holds.
import {
  type HastNode,
  headingSlug,
  ID_PREFIX,
  isMermaidInfo,
  splitFrontMatter,
  textOf,
} from './markdown-links'

// A chunk ends at the first heading past the one, or at any block past the
// other (characters): small enough that drawing one is short
export const CHUNK_AT_HEADING = 4 * 1024
export const CHUNK_AT_BLOCK = 8 * 1024

export interface MarkdownChunk {
  text: string
  // A guess of how tall it draws, in pixels
  height: number
  // Mermaid diagrams of the file before it
  mermaid: number
  // Goes on with the list the chunk before ends in
  joins: boolean
}

export interface HeadingSource {
  // Its Markdown (or HTML), alone
  source: string
  chunk: number
}

export interface MarkdownDoc {
  // The body, without its front matter; the last one is the list of
  // footnotes when the text refers to any
  chunks: MarkdownChunk[]
  headings: HeadingSource[]
  // Link definitions ("[x]: url") by label, the first one of each
  links: Map<string, string>
  // Labels of the footnotes the text refers to, in the order of their
  // numbers, and each reference in order
  notes: string[]
  noteRefs: { label: string; chunk: number }[]
}

// An HTML element open across blocks; closed once its end is found
interface OpenTag {
  tag: string
  closed: boolean
}

interface Fence {
  char: string
  length: number
}

const FENCE = /^(`{3,}(?=[^`]*$)|~{3,})(.*)$/
const ATX = /^#{1,6}(?:[ \t]|$)/
const RULE = /^(?:(?:\*[ \t]*){3,}|(?:-[ \t]*){3,}|(?:_[ \t]*){3,})$/
const SETEXT = /^(?:=+|-+)[ \t]*$/
const ITEM = /^([-*+]|\d{1,9}[.)])([ \t]+|$)/
const NOTE = /^\[\^([^\]\s]{1,999})\]:[ \t]*/
const NOTE_REF = /\[\^([^[\]\s]{1,999})\]/g
const LABEL = String.raw`\[((?!\^)(?:[^\[\]\\]|\\.){1,999})\]`
const TITLE = String.raw`(?:"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|\((?:[^()\\]|\\.)*\))`
const LINK_DEF = new RegExp(
  String.raw`^${LABEL}:\s*(?:<[^<>]*>|[^\s<]\S*)(\s+${TITLE})?\s*$`,
)
const LINK_DEF_ALONE = new RegExp(String.raw`^${LABEL}:\s*$`)
const TITLE_ALONE = new RegExp(String.raw`^\s*${TITLE}\s*$`)
const LABELS = new RegExp(LABEL, 'g')

// HTML that runs over blank lines until its end
const RAW_HTML: [RegExp, RegExp][] = [
  [
    /^<(?:script|pre|style|textarea)(?:[\s>]|$)/i,
    /<\/(?:script|pre|style|textarea)>/i,
  ],
  [/^<!--/, /-->/],
  [/^<\?/, /\?>/],
  [/^<!\[CDATA\[/, /\]\]>/],
  [/^<![a-z]/i, />/],
]
// HTML that runs to the next blank line: a tag of a block, or any tag alone
const HTML_BLOCK =
  /^<\/?(?:address|article|aside|base|basefont|blockquote|body|caption|center|col|colgroup|dd|details|dialog|dir|div|dl|dt|fieldset|figcaption|figure|footer|form|frame|frameset|h[1-6]|head|header|hr|html|iframe|legend|li|link|main|menu|menuitem|nav|noframes|ol|optgroup|option|p|param|search|section|summary|table|tbody|td|tfoot|th|thead|title|tr|track|ul)(?:\s|\/?>|$)/i
const HTML_ALONE = /^<\/?[a-z][\w-]*(?:\s[^<>]*)?\/?>\s*$/i
// The elements that may hold blocks of Markdown between their tags
const HOLDERS =
  /<(\/?)(details|div|table|section|ul|ol|blockquote|picture|a|h[1-6])(?=[\s/>]|$)/gi
const HTML_HEADING = /<h[1-6](?=[\s>])/gi
const HTML_HEADING_END = /<\/h[1-6]\s*>/i
// Lines an HTML heading may take
const HTML_HEADING_LINES = 20

// Without the spaces and tabs around it: only they are blank to Markdown, not
// a no-break space
function trimBlank(s: string): string {
  const blank = (at: number) => s[at] === ' ' || s[at] === '\t'
  let from = 0
  let to = s.length
  while (from < to && blank(from)) from++
  while (to > from && blank(to - 1)) to--
  return s.slice(from, to)
}

// A label as CommonMark compares them
const normalizeLabel = (label: string) =>
  trimBlank(label.replace(/[ \t\r\n]+/g, ' '))
    .toLowerCase()
    .toUpperCase()

// The column a line starts at, a tab going to the next stop of 4
function indentOf(line: string): number {
  let n = 0
  for (const c of line) {
    if (c === ' ') n++
    else if (c === '\t') n += 4 - (n % 4)
    else break
  }
  return n
}

// A line without its code spans and escaped characters
function withoutCode(s: string): string {
  if (!/[`\\]/.test(s)) return s
  const marks = [...s.matchAll(/\\[^\n]|`+/g)]
  let out = ''
  let from = 0
  for (let i = 0; i < marks.length; i++) {
    const { 0: mark, index } = marks[i]
    if (index < from) continue
    let end = index + mark.length
    if (mark[0] === '`') {
      const close = marks.slice(i + 1, i + 200).find((m) => m[0] === mark)
      // Not closed: only backticks
      if (!close) continue
      end = close.index + mark.length
    }
    out += `${s.slice(from, index)} `
    from = end
  }
  return out + s.slice(from)
}

// The list markers an item starts with ("- 1. text")
function withoutMarkers(content: string): string {
  let s = content
  for (let m = ITEM.exec(s); m && !RULE.test(s); m = ITEM.exec(s))
    s = s.slice(m[0].length)
  return s
}

// Whether a line starts a block, or makes a heading of the one before it,
// instead of going on with its paragraph
const startsBlock = (content: string) =>
  content[0] === '>' ||
  RULE.test(content) ||
  SETEXT.test(content) ||
  ATX.test(content) ||
  ITEM.test(content) ||
  NOTE.test(content) ||
  FENCE.test(content) ||
  HTML_BLOCK.test(content) ||
  RAW_HTML.some(([from]) => from.test(content))

function closesFence(f: Fence, content: string) {
  const s = trimBlank(content)
  return s.length >= f.length && s === f.char.repeat(s.length)
}

function guessHeight(lines: string[]): number {
  let height = 0
  for (const l of lines) height += l.trim() ? 23 * Math.ceil(l.length / 90) : 10
  return height
}

export function splitMarkdown(
  text: string,
  atHeading = CHUNK_AT_HEADING,
  atBlock = CHUNK_AT_BLOCK,
): MarkdownDoc {
  const lines = splitFrontMatter(text)
    .body.replace(/^\ufeff/, '')
    .split(/\r\n|\n|\r/)
  const cuts: {
    line: number
    heading: boolean
    joins: boolean
    inside?: OpenTag
  }[] = []
  const headings: { line: number; source: string }[] = []
  const diagrams: number[] = []
  const refs: { line: number; label: string }[] = []
  const links = new Map<string, string>()
  const noteText = new Map<string, string>()

  const open: OpenTag[] = []
  // How many of each tag are in it
  const openTags = new Map<string, number>()
  const count = (tag: string, by: number) =>
    openTags.set(tag, (openTags.get(tag) ?? 0) + by)
  let blank = true
  // The lines before this one in the same paragraph
  let para: string[] | null = null
  // The list (the column its items' text starts at) or the footnote it is in
  let held = null as { indent: number; note?: string; line: number } | null
  let fence: Fence | null = null
  let quoteFence: Fence | null = null
  // As para, inside a quote
  let quoted: string[] = []
  // It is an item's: a rule after it makes no heading of it
  let quotedItem = false
  let raw: RegExp | null = null
  let html = false

  const letGo = (line: number) => {
    if (held?.note !== undefined && !noteText.has(held.note))
      noteText.set(held.note, lines.slice(held.line, line).join('\n').trimEnd())
    held = null
  }
  const opensFence = (content: string, line: number): Fence | null => {
    const m = FENCE.exec(content)
    if (!m) return null
    if (isMermaidInfo(m[2])) diagrams.push(line)
    return { char: m[1][0], length: m[1].length }
  }
  const heading = (source: string, line: number) => {
    if (held?.note === undefined) headings.push({ source, line })
  }
  const tags = (content: string) => {
    for (const [, end, name] of content.matchAll(HOLDERS)) {
      const tag = name.toLowerCase()
      if (!end) {
        open.push({ tag, closed: false })
        count(tag, 1)
        continue
      }
      if (!openTags.get(tag)) continue
      let last: OpenTag
      do {
        last = open.pop() as OpenTag
        last.closed = true
        count(last.tag, -1)
      } while (last.tag !== tag)
    }
  }
  const inline = (content: string, line: number) => {
    const s = withoutCode(content)
    tags(s)
    // Those inside a footnote are numbered after all others, when the list
    // of footnotes renders
    if (held?.note !== undefined) return
    for (const m of s.matchAll(NOTE_REF))
      refs.push({ line, label: normalizeLabel(m[1]) })
  }
  const htmlLine = (i: number) => {
    tags(lines[i])
    const starts = Array.from(lines[i].matchAll(HTML_HEADING), (m) => m.index)
    if (!starts.length) return
    starts.forEach((from, n) => {
      // Up to its end, or to the next one on the line, which ends it too
      const source =
        n + 1 < starts.length
          ? lines[i].slice(from, starts[n + 1])
          : lines[i].slice(from) +
            ['', ...lines.slice(i + 1, i + HTML_HEADING_LINES)].join('\n')
      const end = HTML_HEADING_END.exec(source)
      if (end) heading(source.slice(0, end.index + end[0].length), i)
      else if (n + 1 < starts.length) heading(`${source}</h${source[2]}>`, i)
    })
  }
  // How many lines a link definition at line i takes (0: it is none), kept if
  // it is the label's first. Its address, or its title, may be on the next.
  const define = (content: string, i: number): number => {
    const next = trimBlank(lines[i + 1] ?? '')
    const alone = LINK_DEF_ALONE.test(content) && !startsBlock(next)
    let source = alone ? `${content} ${next}` : content
    const m = LINK_DEF.exec(source)
    if (!m) return 0
    if (!alone && !m[2] && TITLE_ALONE.test(next)) source = `${source} ${next}`
    const label = normalizeLabel(m[1])
    if (label && !links.has(label)) links.set(label, source)
    return source === content ? 1 : 2
  }

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    const indent = indentOf(line)
    let content = trimBlank(line)
    // Out of the list item or the footnote it was in: code and HTML end too
    if (held && content && indent < held.indent) {
      raw = null
      fence = null
      html = false
    }
    if (raw) {
      if (raw.test(line)) raw = null
      blank = !content
      continue
    }
    if (fence) {
      if (closesFence(fence, content)) fence = null
      blank = !content
      continue
    }
    if (!content) {
      blank = true
      para = null
      html = false
      quoteFence = null
      quoted = []
      continue
    }

    const shallow = indent < 4
    const rule = RULE.test(content)
    // A marker with no text does not start a list right after a paragraph's
    // line: "-" makes a heading of it
    const bare =
      !!para &&
      indent >= (held?.indent ?? 0) &&
      ITEM.exec(content)?.[0] === content
    const item = !rule && !bare && ITEM.test(content)
    const atx = ATX.test(content)
    const note = shallow ? NOTE.exec(content) : null
    if (held && indent < held.indent) {
      // Else the line goes on with the paragraph before it
      const ends = blank || (!para && !quoted.length) || startsBlock(content)
      if (held.note === undefined && item ? note : ends) letGo(i)
    }

    const bullet = item && held?.note === undefined && /^[-*+]/.test(content)
    if (i > 0 && !html && indent === 0 && (held ? bullet : blank || atx))
      cuts.push({
        line: i,
        heading: atx || (!item && SETEXT.test(lines[i + 1] ?? '')),
        joins: !!held,
        inside: open.at(-1),
      })
    blank = false

    if (html) {
      htmlLine(i)
      continue
    }
    // Too deep to be anything but more of the paragraph
    if (para && !held && !shallow) {
      para.push(`    ${content}`)
      inline(content, i)
      continue
    }
    // Indented code; in a list, a deeper item is not
    if (!para && indent >= (held?.indent ?? 0) + 4 && !(held && item)) continue

    if (note) {
      letGo(i)
      para = null
      held = { indent: 4, note: normalizeLabel(note[1]), line: i }
      content = content.slice(note[0].length)
      if (!content) continue
    }

    if (content[0] === '>') {
      para = null
      content = content.replace(/^(?:>[ \t]*)+/, '')
      if (quoteFence) {
        if (closesFence(quoteFence, content)) quoteFence = null
        continue
      }
      quoteFence = opensFence(content, i)
      if (quoteFence) continue
      if (quoted.length && !quotedItem && SETEXT.test(content)) {
        heading([...quoted, content].join('\n'), i - quoted.length)
        quoted = []
        continue
      }
      const text = withoutMarkers(content)
      if (text !== content) {
        quoted = []
        quotedItem = true
      } else if (!quoted.length) quotedItem = false
      content = text
      const atxIn = ATX.test(content)
      if (atxIn) heading(content, i)
      if (atxIn || !content || define(content, i)) quoted = []
      else quoted.push(content)
      inline(content, i)
      continue
    }
    quoteFence = null
    // Goes on with the quote's paragraph
    if (quoted.length && !startsBlock(content)) {
      quoted.push(content)
      inline(content, i)
      continue
    }
    quoted = []

    const marker = rule || bare ? null : ITEM.exec(content)
    // Right after a paragraph's line, only a list from 1 starts
    if (
      marker &&
      (held || !para || !/^\d/.test(content) || /^1[.)]/.test(content))
    ) {
      if (!held || (held.note === undefined && indent < held.indent)) {
        const gap = marker[2].length
        held = {
          indent: indent + marker[1].length + (gap >= 1 && gap <= 4 ? gap : 1),
          line: i,
        }
      }
      para = null
      content = withoutMarkers(content)
      if (!content) continue
    }

    fence = opensFence(content, i)
    if (fence) {
      para = null
      continue
    }
    if (ATX.test(content)) {
      heading(content, i)
      inline(content, i)
      para = null
      continue
    }
    if (para && SETEXT.test(content) && indent >= (held?.indent ?? 0)) {
      heading([...para, content].join('\n'), i - para.length)
      para = null
      continue
    }
    if (RULE.test(content)) {
      para = null
      continue
    }
    const start = RAW_HTML.find(([from]) => from.test(content))
    if (start) {
      para = null
      if (!start[1].test(content)) raw = start[1]
      continue
    }
    if (HTML_BLOCK.test(content) || (!para && HTML_ALONE.test(content))) {
      para = null
      html = true
      htmlLine(i)
      continue
    }
    const defined = para ? 0 : define(content, i)
    if (defined) {
      i += defined - 1
      continue
    }
    if (para) para.push(content)
    else para = [content]
    inline(content, i)
  }
  letGo(lines.length)

  // Where it is cut: past a size, and not inside an element closed later
  const starts = [0]
  const joined = new Set<number>()
  let size = 0
  let at = 0
  for (const cut of cuts) {
    for (; at < cut.line; at++) size += lines[at].length + 1
    if (cut.inside?.closed) continue
    if (size < (cut.heading ? atHeading : atBlock)) continue
    starts.push(cut.line)
    if (cut.joins) joined.add(cut.line)
    size = 0
  }
  // The chunk each line is in
  const chunkOf: number[] = []
  for (let line = 0, n = 0; line < lines.length; line++) {
    if (line === starts[n + 1]) n++
    chunkOf.push(n)
  }

  let drawn = 0
  const chunks = starts.map((from, n): MarkdownChunk => {
    const own = lines.slice(from, starts[n + 1])
    const mermaid = drawn
    while (drawn < diagrams.length && chunkOf[diagrams[drawn]] === n) drawn++
    return {
      text: own.join('\n'),
      height: guessHeight(own),
      mermaid,
      joins: joined.has(from),
    }
  })

  const noteRefs = refs
    .filter((r) => noteText.has(r.label))
    .map((r) => ({ label: r.label, chunk: chunkOf[r.line] }))
  const notes = [...new Set(noteRefs.map((r) => r.label))]
  if (notes.length)
    chunks.push({
      // Every reference in order, then the footnotes: the list rendered from
      // them has the numbers and the links back of the whole file
      text: [
        noteRefs.map((r) => `[^${r.label}]`).join(' '),
        ...noteText.values(),
      ].join('\n\n'),
      height: 24 * notes.length,
      mermaid: drawn,
      joins: false,
    })
  return {
    chunks,
    headings: headings.map((h) => ({
      source: h.source,
      chunk: chunkOf[h.line],
    })),
    links,
    notes,
    noteRefs,
  }
}

// How a Markdown file of size bytes previews: whole (undefined) up to limit,
// in chunks past it, or not at all (null) when a part that cannot be cut (one
// table, one numbered list, the front matter) is itself past it
export function largeMarkdown(
  text: string,
  size: number,
  limit: number,
): MarkdownDoc | null | undefined {
  if (size <= limit) return undefined
  // Shown whole, as code
  if ((splitFrontMatter(text).frontMatter?.length ?? 0) > limit) return null
  const doc = splitMarkdown(text)
  return doc.chunks.some((c) => c.text.length > limit) ? null : doc
}

// Whether chunk i is the list of footnotes
export const isNotesChunk = (doc: MarkdownDoc, i: number) =>
  doc.notes.length > 0 && i === doc.chunks.length - 1

// The definitions of the file a piece of its text uses
function linksUsed(doc: MarkdownDoc, text: string): string[] {
  if (!doc.links.size) return []
  const used = new Set(
    Array.from(text.matchAll(LABELS), (m) => normalizeLabel(m[1])),
  )
  return [...used].flatMap((label) => doc.links.get(label) ?? [])
}

// A piece of the file's text to render on its own: after the definitions it
// uses from the rest of the file (first, so that they win over its own later
// ones), with a stand-in for each footnote it refers to
function withDefinitions(doc: MarkdownDoc, text: string, notes: boolean) {
  const before: string[] = []
  if (notes && doc.notes.length) {
    const used = new Set(
      Array.from(text.matchAll(NOTE_REF), (m) => normalizeLabel(m[1])),
    )
    for (const label of doc.notes)
      if (used.has(label)) before.push(`[^${label}]: .`)
    // Ends the last one, whatever the text starts with
    if (before.length) before.push('<!-- -->')
  }
  before.push(...linksUsed(doc, text))
  return before.length ? `${before.join('\n\n')}\n\n${text}` : text
}

export const chunkSource = (doc: MarkdownDoc, i: number) =>
  withDefinitions(doc, doc.chunks[i].text, !isNotesChunk(doc, i))

// The headings hs as one Markdown text, parsed once for all of them, and the
// line each starts on there
export function headingsText(doc: MarkdownDoc, hs: HeadingSource[]) {
  const own = hs.map((h) => h.source).join('\n\n')
  const text = withDefinitions(doc, own, true)
  let line = text.slice(0, text.length - own.length).split('\n').length
  const lines = hs.map((h) => {
    const at = line
    line += h.source.split('\n').length + 1
    return at
  })
  return { text, lines }
}

// How many times the text refers to each footnote before chunk i
function refsBefore(doc: MarkdownDoc, i: number): Map<string, number> {
  const seen = new Map<string, number>()
  for (const r of doc.noteRefs)
    if (r.chunk < i) seen.set(r.label, (seen.get(r.label) ?? 0) + 1)
  return seen
}

// The label a footnote reference's link goes to
function noteLabel(href: unknown): string {
  const name = String(href).replace(/^#fn-/, '')
  try {
    return normalizeLabel(decodeURIComponent(name))
  } catch {
    return normalizeLabel(name)
  }
}

const isNoteList = (n: HastNode) => 'dataFootnotes' in (n.properties ?? {})

// A rehype plugin for chunk i: its footnote references get the numbers and
// ids they have in the whole file, and the list made of their stand-ins
// goes. The list of footnotes keeps its own and loses the references it was
// made from.
export function rehypeChunkNotes(doc: MarkdownDoc, i: number) {
  return (tree: HastNode) => {
    if (!doc.notes.length) return
    const kids = tree.children as HastNode[]
    if (isNotesChunk(doc, i)) {
      tree.children = kids.slice(kids.findIndex((n) => n.tagName === 'p') + 1)
      return
    }
    const seen = refsBefore(doc, i)
    let any = false
    const walk = (node: HastNode) => {
      const props = node.properties
      if (node.tagName === 'a' && props && 'dataFootnoteRef' in props) {
        any = true
        const label = noteLabel(props.href)
        const n = doc.notes.indexOf(label)
        if (n < 0) return
        const times = (seen.get(label) ?? 0) + 1
        seen.set(label, times)
        const name = String(props.href).replace(/^#fn-/, 'fnref-')
        props.id = `${ID_PREFIX}${name}${times > 1 ? `-${times}` : ''}`
        node.children = [{ type: 'text', value: String(n + 1) }]
        return
      }
      if (isNoteList(node)) return
      node.children?.forEach(walk)
    }
    walk(tree)
    if (any) tree.children = kids.filter((n) => !isNoteList(n))
  }
}

// Chunks drawn at most to look for an element of the file's HTML
const MAX_NAMED = 5

// A heading of the file, where it is
export interface ChunkHeading {
  id: string
  level: number
  text: string
  chunk: number
}

// A rehype plugin for chunk i: its headings get the ids they have in the
// whole file (headings), matched by their text. One the scan did not see
// gets an id no other has.
export function rehypeChunkHeadingIds(headings: ChunkHeading[], i: number) {
  return (tree: HastNode) => {
    const left = headings.filter((h) => h.chunk === i)
    const walk = (node: HastNode) => {
      if (node.tagName && /^h[1-6]$/.test(node.tagName)) {
        const props = node.properties as Record<string, unknown>
        if (!props.id) {
          const slug = headingSlug(textOf(node))
          const at = left.findIndex((h) => headingSlug(h.text) === slug)
          props.id =
            at < 0
              ? `${ID_PREFIX}${slug}-chunk-${i}-${node.position?.start.line}`
              : left.splice(at, 1)[0].id
        }
        return
      }
      node.children?.forEach(walk)
    }
    walk(tree)
  }
}

// The chunks to draw to find what an anchor names, as findAnchor would find it:
// the heading's, a footnote's or its reference's, else those whose HTML has
// an element of that id or name (a few at most: it may only be in code)
export function anchorChunks(
  doc: MarkdownDoc,
  headings: ChunkHeading[],
  anchor: string,
): number[] {
  for (const want of [anchor, anchor.toLowerCase()]) {
    const h = headings.find((x) => x.id === want || x.id === ID_PREFIX + want)
    if (h) return [h.chunk]
  }
  const [, kind, name] =
    /^(?:user-content-)?(fn|fnref)-(.+)$/.exec(anchor) ?? []
  if (kind) {
    if (kind === 'fn' && doc.notes.includes(normalizeLabel(name)))
      return [doc.chunks.length - 1]
    const of = (label: string) =>
      doc.noteRefs.filter((r) => r.label === normalizeLabel(label))
    const again = /^(.+)-(\d+)$/.exec(name)
    const ref = of(name)[0] ?? (again && of(again[1])[Number(again[2]) - 1])
    if (ref) return [ref.chunk]
  }
  const named = new RegExp(
    `\\b(?:id|name)\\s*=\\s*["']?${anchor.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}["'\\s>]`,
    'i',
  )
  const found: number[] = []
  for (let i = 0; i < doc.chunks.length && found.length < MAX_NAMED; i++)
    if (named.test(doc.chunks[i].text)) found.push(i)
  return found
}
