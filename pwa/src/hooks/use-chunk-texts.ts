import { useEffect, useMemo, useRef, useState } from 'react'
import {
  DocumentWorkerClient,
  DocumentWorkerError,
} from '../utils/document-worker-client'
import type { MarkdownDoc } from '../utils/markdown-chunks'
import type { MarkdownTextOptions } from '../utils/markdown-text'
import type { MarkdownTextRequest } from '../utils/markdown-text-worker'
import type { FindStatus } from './use-csv-find'

// Chunks read by one request: few, so that a reader who closes find or a
// file that changes waits for little work no longer wanted
export const TEXTS_AT_ONCE = 4
// How often what was read since is given, at most
export const TEXTS_EVERY = 250

export interface ChunkTexts {
  doc: MarkdownDoc
  // Of its first chunks, all of them once done
  texts: readonly string[]
  done: boolean
  // Why the rest is not read
  failed?: FindStatus
}

// What was read of a file, kept while the preview holds the file: find opened
// again starts from it
const read = new WeakMap<MarkdownDoc, { key: string; texts: string[] }>()

const makeWorker = () =>
  new Worker(new URL('../utils/markdown-text-worker.ts', import.meta.url), {
    type: 'module',
  })

const sameLinks = (a: MarkdownDoc, b: MarkdownDoc) =>
  a.links.size === b.links.size &&
  [...a.links].every(([label, source]) => b.links.get(label) === source)

// The texts of next's chunks read already as chunks of prev: the same
// Markdown reads the same unless a definition or a footnote's number changed
function carried(prev: MarkdownDoc, texts: string[], next: MarkdownDoc) {
  if (prev.notes.join('\n') !== next.notes.join('\n') || !sameLinks(prev, next))
    return []
  const by = new Map(texts.map((text, i) => [prev.chunks[i].text, text]))
  const out: string[] = []
  next.chunks.forEach((c, i) => {
    const text = by.get(c.text)
    if (text !== undefined) out[i] = text
  })
  return out
}

function failure(err: unknown, loaded: boolean): FindStatus {
  const code = err instanceof DocumentWorkerError ? err.code : 'failed'
  if (code === 'timeout') return 'timeout'
  return code === 'dead' && !loaded ? 'unavailable' : 'failed'
}

// The text each chunk of doc shows (utils/markdown-text.ts), read in a
// worker from the first to the last while the component is there. opts: the
// same object while nothing in it changes.
export function useChunkTexts(
  doc: MarkdownDoc,
  opts: MarkdownTextOptions,
): ChunkTexts {
  const client =
    useRef<DocumentWorkerClient<MarkdownTextRequest, string[]>>(undefined)
  const before = useRef<MarkdownDoc>(undefined)
  const [state, setState] = useState<ChunkTexts>()

  useEffect(() => {
    const key = JSON.stringify(opts)
    let own = read.get(doc)
    if (own?.key !== key) {
      const prev = before.current
      const last = prev && read.get(prev)
      own = {
        key,
        texts: prev && last?.key === key ? carried(prev, last.texts, doc) : [],
      }
      read.set(doc, own)
    }
    before.current = doc
    const { texts } = own
    const ac = new AbortController()
    let loaded = false

    const give = (failed?: FindStatus) => {
      let n = 0
      while (n < doc.chunks.length && texts[n] !== undefined) n++
      const done = n === doc.chunks.length
      setState({ doc, texts: texts.slice(0, n), done, failed })
    }
    const run = async () => {
      const left = doc.chunks.flatMap((_, i) =>
        texts[i] === undefined ? [i] : [],
      )
      let given = 0
      if (left.length) {
        if (!client.current || client.current.dead)
          client.current = new DocumentWorkerClient(makeWorker)
        const worker = client.current
        await worker.request({ doc, opts }, [], ac.signal)
        loaded = true
        for (let at = 0; at < left.length; at += TEXTS_AT_ONCE) {
          const chunks = left.slice(at, at + TEXTS_AT_ONCE)
          const got = await worker.request({ chunks }, [], ac.signal)
          chunks.forEach((i, n) => {
            texts[i] = got[n]
          })
          if (Date.now() - given < TEXTS_EVERY) continue
          given = Date.now()
          give()
        }
      }
      give()
    }
    run().catch((err) => {
      if (!ac.signal.aborted) give(failure(err, loaded))
    })
    return () => ac.abort()
  }, [doc, opts])

  useEffect(
    () => () => {
      client.current?.terminate()
      client.current = undefined
    },
    [],
  )

  const none = useMemo<ChunkTexts>(
    () => ({ doc, texts: [], done: false }),
    [doc],
  )
  return state?.doc === doc ? state : none
}
