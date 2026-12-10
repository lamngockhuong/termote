import { createContext } from 'react'
import type { MarkdownImages } from '../hooks/use-markdown-image'
import type { LinkPath } from '../utils/markdown-links'

// What the parts of a Markdown preview (components/markdown-preview.tsx,
// markdown-table.tsx) read from it
export interface PreviewCtx {
  path: string
  wrap: boolean
  editing: boolean
  // The scroll box, once mounted
  scroller: () => Element | null
  go: (target: LinkPath, newTab?: boolean) => void
  notify: (message: string) => void
  // Where its relative images are read; none: they stay links
  images?: MarkdownImages
  // The user asked for the images of other hosts of this file (the desktop
  // app only): the app reads them
  remoteImages?: boolean
}

// Always provided by MarkdownPreview
export const PreviewContext = createContext({} as PreviewCtx)

// Inside a link of the file: an image there is only a picture, the link
// is what a click follows
export const InLinkContext = createContext(false)
