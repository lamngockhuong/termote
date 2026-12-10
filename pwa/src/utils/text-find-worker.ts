/// <reference lib="webworker" />
// Finds in a preview's text off the main thread (text-find-client.ts sends
// it here): a regex the user typed may run for ever. It keeps the last text
// sent, so a new search sends only what to find.
import { compileTextFind, findRanges, type TextFindOptions } from './text-find'

export interface TextFindRequest {
  id: number
  // A text to search from now on; unset, the last one
  load?: string
  opts: TextFindOptions
}

// Pairs [start, end), as findRanges gives them; failed: the search threw (a
// regex too deep for the engine's stack)
export interface TextFindReply {
  id: number
  ranges: Int32Array
  failed?: boolean
}

let last = ''

// The reply and the buffer moved (not copied) with it
export function handleTextFind(
  req: TextFindRequest,
): [TextFindReply, Transferable[]] {
  if (req.load !== undefined) last = req.load
  const re = compileTextFind(req.opts)
  let ranges: Int32Array = new Int32Array()
  try {
    if (re instanceof RegExp) ranges = findRanges(last, re)
  } catch {
    return [{ id: req.id, ranges, failed: true }, []]
  }
  return [{ id: req.id, ranges }, [ranges.buffer]]
}

// For tests: forget the last text
export function resetTextFindWorker() {
  last = ''
}

self.onmessage = (e: MessageEvent<TextFindRequest>) => {
  const [reply, transfer] = handleTextFind(e.data)
  self.postMessage(reply, { transfer })
}
