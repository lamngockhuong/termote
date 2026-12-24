// The text a chunk of a large Markdown file shows once drawn, without
// drawing it: what Find in file searches (markdown-text-worker.ts runs it).
// It parses the chunk with the plugins the preview draws it with and reads
// the tree as indexText (dom-text-index.ts) reads the page, in the same
// order with the same line breaks, so an offset in it is one in the chunk's
// page. A test holds the two equal.
import Markdown from 'react-markdown'
import { interpolate } from '../i18n/translate'
import { BLOCK } from './dom-text-index'
import {
  chunkSource,
  type MarkdownDoc,
  rehypeChunkNotes,
} from './markdown-chunks'
import {
  FILES_REMARK_REHYPE,
  filesHtmlPlugins,
  filesRemarkPlugins,
} from './markdown-html'
import {
  type HastNode,
  isMermaidInfo,
  resolveLink,
  textOf,
} from './markdown-links'
import { shownCode } from './markdown-text-parts'

export interface MarkdownTextOptions {
  // The file's path under the root
  path: string
  // Its relative images are read: each shows as its picture, not as a link
  images: boolean
  // The messages of an image that does not show, with their {name}
  image: string
  imageMissing: string
  unavailable: string
}

// Where React leaves out the blanks between elements, as a table must
const TABLE_PARTS = new Set(['table', 'thead', 'tbody', 'tfoot', 'tr'])
const BLANK = /^[ \t\n\f\r]*$/

// What MdImage (markdown-preview.tsx) says in place of a picture
function imageText(node: HastNode, opts: MarkdownTextOptions): string {
  const { src, alt } = node.properties as { src?: string; alt?: string }
  const link = resolveLink(src, opts.path)
  if (link.kind === 'external')
    return interpolate(opts.image, { name: link.url.host })
  if (link.kind !== 'path')
    return interpolate(opts.imageMissing, { name: alt || opts.unavailable })
  if (opts.images) return ''
  return interpolate(opts.image, {
    name: alt || link.path.slice(link.path.lastIndexOf('/') + 1),
  })
}

// The text of a tree as drawn. At most MAX_HTML_DEPTH deep.
export function hastText(tree: HastNode, opts: MarkdownTextOptions): string {
  let text = ''
  let last: HastNode | undefined
  let broke = false
  const put = (value: string, block: HastNode) => {
    if (!value) return
    if (last && (block !== last || broke)) text += '\n'
    broke = false
    last = block
    text += value
  }
  const walk = (node: HastNode, block: HastNode) => {
    const tag = node.tagName ?? ''
    if (node.type === 'text') put(node.value ?? '', block)
    else if (tag === 'br') broke = true
    else if (tag === 'img') put(imageText(node, opts), block)
    else if (tag === 'pre') {
      const code = node.children?.[0]
      const classes = (code?.properties?.className ?? []) as string[]
      // A diagram is a picture
      if (classes.some((c) => isMermaidInfo(c.replace(/^language-/, ''))))
        return
      put(shownCode(shownCode(textOf(node))), node)
    } else {
      const own = BLOCK.has(tag.toUpperCase()) ? node : block
      for (const child of node.children ?? []) {
        if (
          TABLE_PARTS.has(tag) &&
          child.type === 'text' &&
          BLANK.test(child.value ?? '')
        )
          continue
        walk(child, own)
      }
    }
  }
  walk(tree, tree)
  return text
}

// The text of chunk i of doc
export function chunkText(
  doc: MarkdownDoc,
  i: number,
  opts: MarkdownTextOptions,
): string {
  let text = ''
  Markdown({
    children: chunkSource(doc, i),
    remarkPlugins: filesRemarkPlugins,
    remarkRehypeOptions: FILES_REMARK_REHYPE,
    rehypePlugins: [
      ...filesHtmlPlugins,
      [rehypeChunkNotes, doc, i],
      () => (tree: HastNode) => {
        text = hastText(tree, opts)
        // Nothing to make elements of
        tree.children = []
      },
    ],
  })
  return text
}
