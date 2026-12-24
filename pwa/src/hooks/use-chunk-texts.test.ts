import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DOC_LOAD_TIMEOUT, DOC_TIMEOUT } from '../utils/document-worker-client'
import { type MarkdownDoc, splitMarkdown } from '../utils/markdown-chunks'
import type { MarkdownTextRequest } from '../utils/markdown-text-worker'
import { TEXTS_AT_ONCE, TEXTS_EVERY, useChunkTexts } from './use-chunk-texts'

// Stands in for the worker: answers each request when told to, a chunk's
// text being "text of" its Markdown
class FakeWorker {
  static all: FakeWorker[] = []
  onmessage?: (e: MessageEvent) => void
  onerror?: () => void
  asked: number[][] = []
  terminated = false
  private doc?: MarkdownDoc
  private pending: { id: number; req: MarkdownTextRequest }[] = []
  constructor() {
    FakeWorker.all.push(this)
  }
  postMessage(msg: { id: number; req: MarkdownTextRequest }) {
    this.pending.push(msg)
    if ('chunks' in msg.req) this.asked.push(msg.req.chunks)
  }
  terminate() {
    this.terminated = true
  }
  say(data: unknown) {
    return act(async () => this.onmessage?.({ data } as MessageEvent))
  }
  // Answers what waits; false when nothing does
  async answer(failed = false) {
    const msg = this.pending.shift()
    if (!msg) return false
    const { id, req } = msg
    if ('doc' in req) this.doc = req.doc
    const reply =
      'doc' in req
        ? []
        : req.chunks.map((i) => `text of ${this.doc?.chunks[i].text}`)
    await this.say(failed ? { id, failed } : { id, reply })
    return true
  }
  async all() {
    while (await this.answer());
  }
}
const last = () => FakeWorker.all[FakeWorker.all.length - 1]

const OPTS = {
  path: 'a.md',
  images: true,
  image: '',
  imageMissing: '',
  unavailable: '',
}
const parts = (n: number, at = 0) =>
  Array.from({ length: n }, (_, i) => `part ${i + at}`)
const docOf = (list: string[]) => splitMarkdown(list.join('\n\n'), 1, 1)

const setup = (doc: MarkdownDoc) =>
  renderHook(({ doc, opts }) => useChunkTexts(doc, opts), {
    initialProps: { doc, opts: OPTS },
  })

beforeEach(() => {
  FakeWorker.all = []
  vi.stubGlobal('Worker', FakeWorker)
  vi.useFakeTimers()
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('useChunkTexts', () => {
  it('reads a few chunks at a time, giving what it has now and then', async () => {
    const doc = docOf(parts(TEXTS_AT_ONCE * 3 + 1))
    const h = setup(doc)
    expect(h.result.current).toEqual({ doc, texts: [], done: false })
    // The same one until something is read
    const none = h.result.current
    h.rerender({ doc, opts: OPTS })
    expect(h.result.current).toBe(none)
    await last().say({ ready: true })
    await last().answer()
    expect(last().asked).toEqual([[0, 1, 2, 3]])
    await last().answer()
    expect(h.result.current.texts).toHaveLength(TEXTS_AT_ONCE)
    expect(h.result.current.texts[1]).toBe('text of part 1\n')
    // Too soon after
    await last().answer()
    expect(h.result.current.texts).toHaveLength(TEXTS_AT_ONCE)
    vi.advanceTimersByTime(TEXTS_EVERY)
    await last().answer()
    expect(h.result.current.texts).toHaveLength(TEXTS_AT_ONCE * 3)
    expect(h.result.current.done).toBe(false)
    await last().answer()
    expect(h.result.current).toMatchObject({ done: true, failed: undefined })
    expect(h.result.current.texts).toHaveLength(doc.chunks.length)
  })

  it('stops once closed, and goes on from there when opened again', async () => {
    const doc = docOf(parts(TEXTS_AT_ONCE * 2))
    const h = setup(doc)
    await last().say({ ready: true })
    await last().answer()
    await last().answer()
    h.unmount()
    expect(last().terminated).toBe(true)
    const again = setup(doc)
    expect(FakeWorker.all).toHaveLength(2)
    await last().say({ ready: true })
    await last().all()
    expect(last().asked).toEqual([[4, 5, 6, 7]])
    expect(again.result.current.done).toBe(true)
    again.unmount()
    // All read: no worker at all
    const third = setup(doc)
    await act(async () => {})
    expect(third.result.current.done).toBe(true)
    expect(FakeWorker.all).toHaveLength(2)
    // Shown otherwise (another language): read again
    third.rerender({ doc, opts: { ...OPTS, image: 'x' } })
    await last().say({ ready: true })
    await last().all()
    expect(last().asked).toHaveLength(2)
  })

  it('reads only what changed when the file does, in the same worker', async () => {
    const h = setup(docOf(parts(6)))
    await last().say({ ready: true })
    await last().all()
    const next = docOf(['new', ...parts(6)])
    h.rerender({ doc: next, opts: OPTS })
    expect(h.result.current).toMatchObject({ doc: next, done: false })
    await act(async () => {})
    await last().all()
    expect(FakeWorker.all).toHaveLength(1)
    expect(last().asked.at(-1)).toEqual([0])
    expect(h.result.current.done).toBe(true)
    expect(h.result.current.texts).toEqual(
      next.chunks.map((c) => `text of ${c.text}`),
    )
    // Another file while one is read: what is left of that one is not
    h.rerender({ doc: docOf(parts(20, 50)), opts: OPTS })
    await act(async () => {})
    const asked = last().asked.length
    const other = docOf(parts(2, 90))
    h.rerender({ doc: other, opts: OPTS })
    await last().all()
    expect(last().asked.slice(asked)).toEqual([[0, 1]])
    expect(h.result.current).toMatchObject({ doc: other, done: true })
  })

  it.each([
    ['a definition', '[x]: /1', '[x]: /2'],
    ['the definitions', '[x]: /1', '[x]: /1\n\n[y]: /2'],
    ['a footnote', 'a[^n]\n\n[^n]: N', 'a[^m]\n\n[^m]: N'],
  ])('reads all again when %s changed', async (_, before, after) => {
    const h = setup(docOf([...parts(3), before]))
    await last().say({ ready: true })
    await last().all()
    const asked = last().asked.length
    const next = docOf([...parts(3), after])
    h.rerender({ doc: next, opts: OPTS })
    await act(async () => {})
    await last().all()
    expect(last().asked.slice(asked).flat()).toEqual(
      next.chunks.map((_, i) => i),
    )
  })

  it('says why the rest is not read, keeping what was', async () => {
    const doc = docOf(parts(TEXTS_AT_ONCE * 2))
    const h = setup(doc)
    await last().say({ ready: true })
    await last().answer()
    await last().answer()
    await last().answer(true)
    expect(h.result.current).toMatchObject({ done: false, failed: 'failed' })
    expect(h.result.current.texts).toHaveLength(TEXTS_AT_ONCE)
    // Broken since: the next file gets a new worker
    await act(async () => last().onerror?.())
    h.rerender({ doc: docOf(parts(2, 30)), opts: OPTS })
    expect(FakeWorker.all).toHaveLength(2)
    await act(async () => vi.advanceTimersByTime(DOC_LOAD_TIMEOUT))
    expect(h.result.current.failed).toBe('timeout')
    h.rerender({ doc: docOf(parts(2, 40)), opts: OPTS })
    await act(async () => last().onerror?.())
    expect(h.result.current.failed).toBe('unavailable')
    h.rerender({ doc: docOf(parts(2, 60)), opts: OPTS })
    await last().say({ ready: true })
    await last().answer()
    await act(async () => last().onerror?.())
    expect(h.result.current.failed).toBe('failed')
    h.rerender({ doc: docOf(parts(2, 70)), opts: OPTS })
    await last().say({ ready: true })
    await last().answer()
    await act(async () => vi.advanceTimersByTime(DOC_TIMEOUT))
    expect(h.result.current.failed).toBe('timeout')
  })

  it('fails on an error that is not the worker client’s', async () => {
    const h = setup(docOf(parts(2, 80)))
    await last().say({ ready: true })
    await last().answer()
    // Not the texts it was asked
    await last().say({ id: 2, reply: undefined })
    expect(h.result.current.failed).toBe('failed')
  })
})
