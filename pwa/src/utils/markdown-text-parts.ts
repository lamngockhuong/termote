// The text Find in file searches in a large Markdown file, in parts: its
// front matter, then each chunk's (markdown-text.ts), a line break between
// two. And the way back from a match to where a part shows it. No markdown
// parser here.
import type { MarkdownDoc } from './markdown-chunks'
import { splitFrontMatter } from './markdown-links'

export interface FileText {
  doc: MarkdownDoc
  // 1 when its first part is the front matter: chunk i is part i + front
  front: 0 | 1
  text: string
  // Where each part starts in text
  starts: number[]
}

// A code block's text as its view shows it: no line break at its end
export const shownCode = (text: string) => text.replace(/\n$/, '')

// The front matter's, shown as code before the first chunk; undefined
// without one
export function frontMatterText(text: string): string | undefined {
  const { frontMatter } = splitFrontMatter(text)
  return frontMatter === undefined ? undefined : shownCode(frontMatter)
}

// chunks: the texts of doc's first chunks, all of them or not
export function joinParts(
  doc: MarkdownDoc,
  front: string | undefined,
  chunks: readonly string[],
): FileText {
  const parts = front === undefined ? chunks : [front, ...chunks]
  let at = 0
  const starts = parts.map((part) => {
    const start = at
    at += part.length + 1
    return start
  })
  return {
    doc,
    front: front === undefined ? 0 : 1,
    text: parts.join('\n'),
    starts,
  }
}

// The part an offset is in (a line break between two is the first one's)
export function partAt({ starts }: FileText, offset: number): number {
  let lo = 0
  let hi = starts.length - 1
  while (lo < hi) {
    const mid = (lo + hi + 1) >> 1
    if (starts[mid] <= offset) lo = mid
    else hi = mid - 1
  }
  return lo
}

// Where part i ends in the text
export const partEnd = ({ starts, text }: FileText, i: number) =>
  i + 1 < starts.length ? starts[i + 1] - 1 : text.length

// Where an offset of old is in next, the file read again: the same place of
// the chunk with the same Markdown, wherever it moved to, else of the one in
// its place
export function movePlace(old: FileText, next: FileText, offset: number) {
  const from = partAt(old, offset)
  const own = old.doc.chunks[from - old.front]?.text
  let to = from - old.front
  if (own !== undefined && next.doc.chunks[to]?.text !== own) {
    const moved = next.doc.chunks.findIndex((c) => c.text === own)
    if (moved >= 0) to = moved
  }
  const part = Math.max(to + next.front, 0)
  if (part >= next.starts.length) return next.text.length
  return Math.min(
    next.starts[part] + offset - old.starts[from],
    partEnd(next, part),
  )
}

// How a part's text differs from the text its page shows now: a picture took
// the place of its name, say. Compared once for all the matches of a part.
export interface PageText {
  part: string
  page: string
  // How much of both is the same from the start, and to the end after that
  head: number
  tail: number
}

export function comparePage(part: string, page: string): PageText {
  if (part === page) return { part, page, head: part.length, tail: 0 }
  const most = Math.min(part.length, page.length)
  let head = 0
  while (head < most && part[head] === page[head]) head++
  let tail = 0
  while (
    tail < most - head &&
    part[part.length - 1 - tail] === page[page.length - 1 - tail]
  )
    tail++
  return { part, page, head, tail }
}

// Where [start, end) of a part's text is in its page's: the same place before
// and after what differs, else the same words, as many times after the
// start. null when the page does not have them.
export function placeInPage(
  { part, page, head, tail }: PageText,
  start: number,
  end: number,
): [number, number] | null {
  if (end <= head) return [start, end]
  const by = page.length - part.length
  if (start >= part.length - tail) return [start + by, end + by]
  const words = part.slice(start, end)
  let at = -1
  let from = -1
  do {
    from = part.indexOf(words, from + 1)
    at = page.indexOf(words, at + 1)
    if (at < 0) return null
  } while (from < start)
  return [at, at + words.length]
}
