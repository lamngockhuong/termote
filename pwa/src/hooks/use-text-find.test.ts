import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { CSV_LOAD_TIMEOUT, CSV_WORKER_MIN } from '../utils/csv-parse-client'
import type { TextFindOptions } from '../utils/text-find'
import type { TextFindRequest } from '../utils/text-find-worker'
import { TEXT_FIND_DEBOUNCE, useTextFind } from './use-text-find'

// Stands in for the search worker: answers through the real handler, when
// told to
class FakeWorker {
  static all: FakeWorker[] = []
  onmessage?: (e: MessageEvent) => void
  onerror?: () => void
  pending: TextFindRequest[] = []
  terminated = false
  constructor() {
    FakeWorker.all.push(this)
  }
  postMessage(req: TextFindRequest) {
    this.pending.push(req)
  }
  async flush() {
    const { handleTextFind } = await import('../utils/text-find-worker')
    for (const req of this.pending.splice(0)) {
      const [data] = handleTextFind(req)
      this.onmessage?.(new MessageEvent('message', { data }))
    }
  }
  terminate() {
    this.terminated = true
  }
}

const opts = (
  query: string,
  over: Partial<TextFindOptions> = {},
): TextFindOptions => ({ query, matchCase: false, regex: false, ...over })

function setup(text: string, first: TextFindOptions) {
  return renderHook(({ text, o }) => useTextFind(text, o), {
    initialProps: { text, o: first },
  })
}

describe('useTextFind', () => {
  beforeEach(() => {
    FakeWorker.all = []
    vi.stubGlobal('Worker', FakeWorker)
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('finds a plain query in a small text here, once typing stops', () => {
    const h = setup('beta Beta', opts(''))
    expect(h.result.current).toEqual({
      ranges: new Int32Array(),
      status: 'ready',
    })
    const o = opts('beta')
    h.rerender({ text: 'beta Beta', o })
    expect(h.result.current.status).toBe('busy')
    act(() => vi.advanceTimersByTime(TEXT_FIND_DEBOUNCE))
    expect(h.result.current.status).toBe('ready')
    expect([...h.result.current.ranges]).toEqual([0, 4, 5, 9])
    expect(FakeWorker.all).toHaveLength(0)
    // The text changes: found again at once
    h.rerender({ text: 'x beta', o })
    expect([...h.result.current.ranges]).toEqual([2, 6])
  })

  it('tells an invalid regex', () => {
    const h = setup('a', opts('(', { regex: true }))
    expect(h.result.current.status).toBe('invalid')
  })

  it('searches a regex in the worker, and says busy until it answers', async () => {
    const h = setup('ab ab', opts('a.', { regex: true }))
    expect(h.result.current.status).toBe('busy')
    await act(() => FakeWorker.all[0].flush())
    expect(h.result.current.status).toBe('ready')
    expect([...h.result.current.ranges]).toEqual([0, 2, 3, 5])
  })

  it('searches a large text in the worker', async () => {
    const big = `${'x'.repeat(CSV_WORKER_MIN)}needle`
    const h = setup(big, opts('needle'))
    await act(() => FakeWorker.all[0].flush())
    expect([...h.result.current.ranges]).toEqual([
      CSV_WORKER_MIN,
      CSV_WORKER_MIN + 6,
    ])
  })

  it('a regex that runs too long says timeout, and never hangs the page', async () => {
    const h = setup('aaaa', opts('(a+)+$', { regex: true }))
    expect(h.result.current.status).toBe('busy')
    await act(async () => vi.advanceTimersByTime(CSV_LOAD_TIMEOUT))
    expect(h.result.current.status).toBe('timeout')
    expect(FakeWorker.all[0].terminated).toBe(true)
  })

  it('ends its worker on unmount', async () => {
    const h = setup('a', opts('a', { regex: true }))
    await act(() => FakeWorker.all[0].flush())
    h.unmount()
    expect(FakeWorker.all[0].terminated).toBe(true)
  })

  it('tells a worker that cannot load', async () => {
    const h = setup('a', opts('a', { regex: true }))
    await act(async () => FakeWorker.all[0].onerror?.())
    expect(h.result.current.status).toBe('unavailable')
  })
})
