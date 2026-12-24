// The HTML of a Markdown file previewed in the Files (or Changes) view: the
// file's raw HTML and its markdown become one HTML tree (rehype-raw, the
// parse5 a browser would do), then only the tags and attributes of a
// GitHub-like allow list are kept (rehype-sanitize) and every URL left is
// checked again. React builds the elements from that tree: nothing is ever
// set as innerHTML. The Chat view never loads this file: its HTML stays text
// (htmlAsText), and parse5 stays out of its chunk.
import type { Options as MarkdownOptions } from 'react-markdown'
import rehypeRaw from 'rehype-raw'
import rehypeSanitize, { type Options as Schema } from 'rehype-sanitize'
import remarkGfm from 'remark-gfm'
import type { HastNode } from './markdown-links'
import { safeUrl } from './markdown-safety'

// The ARIA attributes a footnote's link and list carry (remark-rehype)
const FOOTNOTE_ARIA = ['ariaDescribedBy', 'ariaLabel']
const SIZE = /^\d{1,5}$/
const SPAN = /^\d{1,3}$/
const ALIGNED: NonNullable<Schema['attributes']>[string] = [
  ['align', 'left', 'center', 'right', 'justify'],
]

// What a file's HTML may hold. Built from nothing rather than from
// defaultSchema, which takes many more tags and attributes. A tag not listed
// is dropped and its text kept, but for script and style, dropped whole. Of
// the classes and data- attributes the app styles or reads (md-table,
// data-cell, data-line...), none is listed: a file cannot set them. The few
// that markdown makes itself (footnotes, task lists, a code block's language)
// are, with their values only; HTML can write the same values, and they
// change nothing of the app.
export const FILES_HTML_SCHEMA: Schema = {
  tagNames: [
    'p',
    'div',
    'span',
    'img',
    'picture',
    'source',
    'a',
    'br',
    'sub',
    'sup',
    'kbd',
    'b',
    'i',
    'em',
    'strong',
    'del',
    'details',
    'summary',
    'table',
    'thead',
    'tbody',
    'tfoot',
    'tr',
    'th',
    'td',
    'caption',
    'colgroup',
    'col',
    'h1',
    'h2',
    'h3',
    'h4',
    'h5',
    'h6',
    'ul',
    'ol',
    'li',
    'hr',
    'code',
    'pre',
    'blockquote',
    'section',
    'input',
  ],
  attributes: {
    a: [
      'href',
      ...FOOTNOTE_ARIA,
      'dataFootnoteRef',
      'dataFootnoteBackref',
      ['className', 'data-footnote-backref'],
    ],
    img: ['src', 'srcSet', 'alt', ['width', SIZE], ['height', SIZE]],
    source: ['srcSet'],
    details: ['open'],
    code: [['className', /^language-./]],
    h2: [['className', 'sr-only'], ...ALIGNED],
    section: ['dataFootnotes', ['className', 'footnotes']],
    li: [['className', 'task-list-item']],
    ul: [['className', 'contains-task-list']],
    ol: [['className', 'contains-task-list']],
    input: [['type', 'checkbox'], ['disabled', true], 'checked'],
    th: [...ALIGNED, ['colSpan', SPAN], ['rowSpan', SPAN]],
    td: [...ALIGNED, ['colSpan', SPAN], ['rowSpan', SPAN]],
    p: ALIGNED,
    div: ALIGNED,
    h1: ALIGNED,
    h3: ALIGNED,
    h4: ALIGNED,
    h5: ALIGNED,
    h6: ALIGNED,
    '*': ['title', 'id', 'name'],
  },
  // A table's parts only inside a table, as the browser would
  ancestors: {
    tbody: ['table'],
    thead: ['table'],
    tfoot: ['table'],
    tr: ['table'],
    th: ['table'],
    td: ['table'],
    caption: ['table'],
    colgroup: ['table'],
    col: ['table'],
    source: ['picture'],
  },
  // A checkbox is only ever one that cannot be ticked
  required: { input: { type: 'checkbox', disabled: true } },
  // An id or a name never equals one of the app's or a global of the page
  // (document.getElementById, window.location): it gets the prefix, as
  // GitHub does. So does a footnote's aria-describedby, which names the id
  // of the footnotes' heading.
  clobber: ['id', 'name', 'ariaDescribedBy'],
  clobberPrefix: 'user-content-',
  protocols: {
    href: ['http', 'https'],
    src: ['http', 'https'],
    srcSet: ['http', 'https'],
  },
  strip: ['script', 'style'],
  allowComments: false,
  allowDoctypes: false,
}

// Deeper than this, an element becomes the text it holds: hast-util-sanitize
// and React walk the tree recursively.
export const MAX_HTML_DEPTH = 64

// The text under node, gathered without recursion
function flatText(node: HastNode): string {
  let out = ''
  const stack = [node]
  while (stack.length) {
    const n = stack.pop() as HastNode
    if (n.type === 'text') out += n.value ?? ''
    else if (n.children)
      for (let i = n.children.length - 1; i >= 0; i--) stack.push(n.children[i])
  }
  return out
}

// A rehype plugin, run right after rehypeRawOrText: every element nested deeper
// than MAX_HTML_DEPTH is replaced by its text. Walked with a stack, so a file
// of 20 000 nested tags cannot overflow it.
export function rehypeHtmlDepth() {
  return (tree: HastNode) => {
    const stack: [HastNode, number][] = [[tree, 0]]
    while (stack.length) {
      const [parent, depth] = stack.pop() as [HastNode, number]
      const kids = parent.children
      if (!kids) continue
      for (let i = 0; i < kids.length; i++) {
        const n = kids[i]
        if (n.type !== 'element' && n.type !== 'root') continue
        if (depth + 1 > MAX_HTML_DEPTH) {
          kids[i] = { type: 'text', value: flatText(n), position: n.position }
          continue
        }
        stack.push([n, depth + 1])
      }
    }
  }
}

// Whether a URL left by the schema may stay: one with a scheme only when
// safeUrl takes it (http, https); a relative path is resolved later
// (resolveLink), and one to another host without a scheme ("//host") never
// stays.
function urlKept(value: unknown): boolean {
  if (typeof value !== 'string') return false
  const v = value.trim()
  if (v.startsWith('//') || v.startsWith('\\')) return false
  // The scheme as a browser would read it: control characters and blanks
  // inside it are dropped first ("java\tscript:")
  const head = v.replace(/[\0-\x20\x7f]/g, '')
  if (/^[a-z][a-z\d+.-]*:/i.test(head)) return safeUrl(v) !== null
  // A colon before any "/", "?" or "#" with no valid scheme in front: not
  // a path the preview can follow either
  const colon = v.indexOf(':')
  if (colon >= 0 && !/[/?#]/.test(v.slice(0, colon))) return false
  return true
}

// A rehype plugin, run after rehype-sanitize: an href or src, and each
// candidate of a srcset, whose URL is not kept (urlKept) is dropped.
export function rehypeSafeUrls() {
  return (tree: HastNode) => {
    const stack = [tree]
    while (stack.length) {
      const n = stack.pop() as HastNode
      const p = n.properties
      if (p) {
        for (const key of ['href', 'src']) {
          if (key in p && !urlKept(p[key])) delete p[key]
        }
        if ('srcSet' in p) {
          // Candidates are "url [descriptor]", comma separated
          const list = (Array.isArray(p.srcSet) ? p.srcSet : [p.srcSet])
            .flatMap((v) => String(v).split(/,\s*/))
            .map((c) => c.trim())
            .filter((c) => c && urlKept(c.split(/\s+/)[0]))
          if (list.length) p.srcSet = list.join(', ')
          else delete p.srcSet
        }
      }
      if (n.children) stack.push(...n.children)
    }
  }
}

// Every raw node (the file's HTML) under tree becomes the text it is
function rawAsText(tree: HastNode) {
  const stack = [tree]
  while (stack.length) {
    const n = stack.pop() as HastNode
    if (n.type === 'raw') n.type = 'text'
    if (n.children) stack.push(...n.children)
  }
}

// rehype-raw, unless the file's HTML nests so deep that hast-util-from-parse5
// (recursive) overflows the stack, a few thousand levels: then the file's HTML
// shows as the text it is, as it did before, and the markdown around it still
// renders. rehype-raw builds a new tree, so the one given is unchanged when it
// throws.
export function rehypeRawOrText() {
  const parse = rehypeRaw() as unknown as (t: HastNode, f: unknown) => HastNode
  return (tree: HastNode, file: unknown) => {
    try {
      return parse(tree, file)
    } catch (e) {
      if (!(e instanceof RangeError)) throw e
      rawAsText(tree)
      return tree
    }
  }
}

// The rehype plugins of a previewed Markdown file, in order. react-markdown
// gives remark-rehype allowDangerousHtml, so the file's HTML reaches
// rehype-raw as raw nodes.
export const filesHtmlPlugins: NonNullable<MarkdownOptions['rehypePlugins']> = [
  rehypeRawOrText,
  rehypeHtmlDepth,
  [rehypeSanitize, FILES_HTML_SCHEMA],
  rehypeSafeUrls,
]

// How a previewed file's markdown is read before that, the same wherever it
// is (rehype-sanitize prefixes every id once: user-content-)
export const filesRemarkPlugins = [remarkGfm]
export const FILES_REMARK_REHYPE = { clobberPrefix: '' }
