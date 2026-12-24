/// <reference lib="webworker" />
// Reads the text of a large Markdown file's chunks off the main thread
// (hooks/use-chunk-texts.ts asks for them): parsing all of a file of some MB
// takes seconds. It answers plain text, never HTML.
import { serveDocumentRequests } from './document-worker-client'
import type { MarkdownDoc } from './markdown-chunks'
import { chunkText, type MarkdownTextOptions } from './markdown-text'

export type MarkdownTextRequest =
  // The file the next requests are of
  { doc: MarkdownDoc; opts: MarkdownTextOptions } | { chunks: number[] }

let file: { doc: MarkdownDoc; opts: MarkdownTextOptions }

// The text of each chunk asked, in order
export function handleMarkdownText(req: MarkdownTextRequest): string[] {
  if ('doc' in req) {
    file = req
    return []
  }
  return req.chunks.map((i) => chunkText(file.doc, i, file.opts))
}

serveDocumentRequests<MarkdownTextRequest, string[]>(self, (req) => ({
  reply: handleMarkdownText(req),
}))
