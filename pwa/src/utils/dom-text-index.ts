// The text a preview shows, as one string to search, and the way back from
// an offset in it to the text node it came from (to make a Range of a
// match). Nothing in the page is changed.

export interface DomTextIndex {
  text: string
  nodes: Text[]
  // Where each node's text starts in text
  starts: number[]
}

// Not text a reader sees: a diagram's labels, code, hidden parts, and what
// a view marks as not its text (a code block's language)
const SKIP = new Set(['SVG', 'SCRIPT', 'STYLE', 'NOSCRIPT', 'TEMPLATE'])

// Elements that start a line of their own: a match never runs from one into
// the next, as in the browser's find
export const BLOCK = new Set([
  'ADDRESS',
  'ARTICLE',
  'ASIDE',
  'BLOCKQUOTE',
  'CAPTION',
  'DD',
  'DETAILS',
  'DIV',
  'DL',
  'DT',
  'FIGCAPTION',
  'FIGURE',
  'FOOTER',
  'H1',
  'H2',
  'H3',
  'H4',
  'H5',
  'H6',
  'HEADER',
  'HR',
  'LI',
  'MAIN',
  'NAV',
  'OL',
  'P',
  'PRE',
  'SECTION',
  'SUMMARY',
  'TABLE',
  'TD',
  'TH',
  'TR',
  'UL',
])

function skipped(el: Element, skip?: string) {
  return (
    SKIP.has(el.tagName.toUpperCase()) ||
    el.hasAttribute('hidden') ||
    el.getAttribute('aria-hidden') === 'true' ||
    el.hasAttribute('data-find-skip') ||
    (skip !== undefined && el.matches(skip))
  )
}

// The nearest element a node's line is in (a block, or root)
function blockOf(node: Node, root: Node): Node {
  for (let n = node.parentNode; n && n !== root; n = n.parentNode) {
    if (n instanceof Element && BLOCK.has(n.tagName.toUpperCase())) return n
  }
  return root
}

// The text of root's text nodes in order; a '\n' between two that are in
// different blocks, or with a <br> between them. skip: a selector of more
// elements that are not its text.
export function indexText(root: Element, skip?: string): DomTextIndex {
  const nodes: Text[] = []
  const starts: number[] = []
  let text = ''
  let lastBlock: Node | undefined
  let broke = false
  const walker = root.ownerDocument.createTreeWalker(
    root,
    NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT,
    {
      acceptNode: (n) => {
        if (n instanceof Element) {
          if (skipped(n, skip)) return NodeFilter.FILTER_REJECT
          // A <br> breaks the line; other elements are walked through
          if (n.tagName === 'BR') broke = true
          return NodeFilter.FILTER_SKIP
        }
        return NodeFilter.FILTER_ACCEPT
      },
    },
  )
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    const node = n as Text
    const value = node.data
    if (!value) continue
    const block = blockOf(node, root)
    if (lastBlock !== undefined && (block !== lastBlock || broke)) text += '\n'
    broke = false
    lastBlock = block
    nodes.push(node)
    starts.push(text.length)
    text += value
  }
  return { text, nodes, starts }
}

// The node an offset is in, and where in it: the last node starting at or
// before it (an offset at a node's end is in that node)
function locate(index: DomTextIndex, offset: number, end: boolean) {
  const { nodes, starts } = index
  let lo = 0
  let hi = nodes.length - 1
  while (lo < hi) {
    const mid = (lo + hi + 1) >> 1
    // An end at a node's start belongs to the node before
    if (end ? starts[mid] < offset : starts[mid] <= offset) lo = mid
    else hi = mid - 1
  }
  const node = nodes[lo]
  return { node, at: Math.min(Math.max(offset - starts[lo], 0), node.length) }
}

// The Range of [start, end) in the page, across nodes if it runs through
// several (a bold word in a sentence); null if the index has no text, or
// for an empty span unless asked (where a line break matched: to scroll to)
export function rangeOf(
  index: DomTextIndex,
  start: number,
  end: number,
  empty = false,
): Range | null {
  if (!index.nodes.length || end < start || (end === start && !empty))
    return null
  const from = locate(index, start, false)
  const to = locate(index, end, true)
  const range = from.node.ownerDocument.createRange()
  range.setStart(from.node, from.at)
  range.setEnd(to.node, to.at)
  return range
}

// Where an offset of old is in next, read again after the page changed: the
// same place in the same text node, wherever it moved to; offset itself when
// that node is gone
export function moveOffset(
  old: DomTextIndex,
  next: DomTextIndex,
  offset: number,
) {
  if (!old.nodes.length) return offset
  const { node, at } = locate(old, offset, false)
  const i = next.nodes.indexOf(node)
  return i < 0 ? offset : next.starts[i] + at
}
