import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  HISTORY_SEARCH_BUSY_MS,
  HISTORY_SEARCH_TIMEOUT_MS,
  historySearchWords,
  useHistorySearch,
} from './use-history-search'

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })

const page = (ids: string[], extra: object = {}) =>
  json(200, {
    sessions: ids.map((id) => ({ id, agent: 'claude', matches: 1, hits: [] })),
    searched: 10,
    truncated: false,
    ...extra,
  })

const many = (n: number) => Array.from({ length: n }, (_, i) => `s${i}`)

let replies: Array<() => Response | Promise<Response>>
let calls: URLSearchParams[]
let signals: AbortSignal[]

beforeEach(() => {
  vi.useFakeTimers()
  replies = []
  calls = []
  signals = []
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init: RequestInit) => {
      const signal = init.signal as AbortSignal
      calls.push(new URL(url, 'http://x').searchParams)
      signals.push(signal)
      return new Promise<Response>((resolve, reject) => {
        signal.addEventListener('abort', () => reject(signal.reason))
        const r = replies.shift()
        if (r) Promise.resolve(r()).then(resolve)
      })
    }),
  )
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const flush = (ms = 0) => act(() => vi.advanceTimersByTimeAsync(ms))
const setup = () => renderHook(() => useHistorySearch('p1'))

describe('historySearchWords', () => {
  it('takes what the server takes, blanks collapsed, NFC', () => {
    expect(historySearchWords('  two \n words ')).toBe('two words')
    expect(historySearchWords('e\u0302 a')).toBe('\u00ea a')
    expect(historySearchWords('a ')).toBe('')
    expect(historySearchWords('é'.repeat(129))).toBe('')
  })
})

describe('useHistorySearch', () => {
  it('goes on by itself until enough are found, then on request', async () => {
    const { result } = setup()
    replies.push(
      () => page(['s0'], { next: 'c1', titlesOnly: ['opencode'] }),
      // s0 was written to since: it comes again
      () => page(many(20), { next: 'c2' }),
      () => page(['last'], { truncated: true }),
    )
    act(() => result.current.start('word', 'codex'))
    expect(result.current.searching).toBe(true)
    await flush()
    expect(calls.map((c) => c.toString())).toEqual([
      'q=word&agent=codex',
      'q=word&agent=codex&cursor=c1',
    ])
    expect(result.current).toMatchObject({
      query: 'word',
      searched: 20,
      searching: false,
      hasMore: true,
      titlesOnly: true,
    })
    expect(result.current.sessions).toHaveLength(20)
    act(() => result.current.more())
    await flush()
    expect(calls[2].get('cursor')).toBe('c2')
    expect(result.current).toMatchObject({ hasMore: false, truncated: true })
    expect(result.current.sessions.at(-1)?.id).toBe('last')
    act(() => result.current.setLive('last', { tabId: 't', paneId: 'p' }))
    expect(result.current.sessions.at(-1)?.live?.tabId).toBe('t')
    expect(result.current.sessions[0].live).toBeUndefined()
  })

  it('stops, goes on, clears and drops what it left', async () => {
    const { result, unmount } = setup()
    act(() => result.current.stop())
    act(() => result.current.start('word'))
    await flush()
    act(() => result.current.stop())
    await flush()
    expect(signals[0].aborted).toBe(true)
    expect(result.current).toMatchObject({ searching: false, hasMore: true })
    expect(result.current.error).toBeUndefined()
    // Nothing was read: from the newest again
    act(() => result.current.more())
    expect(calls[1].has('cursor')).toBe(false)
    act(() => result.current.clear())
    expect(result.current.query).toBe('')
    // A reply that comes all the same is dropped
    let late: (body: object) => void = () => {}
    const body = new Promise<object>((r) => (late = r))
    replies.push(() => ({ ok: true, json: () => body }) as Response)
    act(() => result.current.start('other'))
    await flush()
    act(() => result.current.clear())
    late({ sessions: [{ id: 'x' }], searched: 1 })
    await flush()
    expect(result.current.sessions).toEqual([])
    act(() => result.current.start('third'))
    unmount()
    expect(signals.at(-1)?.aborted).toBe(true)
  })

  it('waits once for another search, then says so', async () => {
    const { result } = setup()
    const busy = () => json(429, { code: 'busy', error: 'busy' })
    replies.push(busy, busy)
    act(() => result.current.start('word'))
    await flush()
    expect(result.current.searching).toBe(true)
    await flush(HISTORY_SEARCH_BUSY_MS)
    expect(calls).toHaveLength(2)
    expect(result.current.error).toMatchObject({ code: 'busy' })
    // Stopped while it waits: not asked again
    replies.push(busy)
    act(() => result.current.more())
    expect(result.current.error).toBeUndefined()
    await flush()
    act(() => result.current.stop())
    await flush(HISTORY_SEARCH_BUSY_MS)
    expect(calls).toHaveLength(3)
  })

  it('fails on a server that never answers, and starts over from a refused place', async () => {
    const { result } = setup()
    act(() => result.current.start('word'))
    await flush(HISTORY_SEARCH_TIMEOUT_MS)
    expect(result.current.searching).toBe(false)
    expect(result.current.error).toBeTruthy()
    replies.push(
      () => page(['a'], { next: 'c1' }),
      () => json(400, { error: 'invalid cursor' }),
    )
    act(() => result.current.more())
    await flush()
    expect(result.current).toMatchObject({ searched: 10, hasMore: true })
    // From the newest: what is listed counts for nothing
    replies.push(
      () => page(['a'], { next: 'c1' }),
      () => page(['b']),
    )
    act(() => result.current.more())
    await flush()
    expect(calls.at(-2)?.has('cursor')).toBe(false)
    expect(result.current.searched).toBe(20)
    expect(result.current.sessions.map((s) => s.id)).toEqual(['a', 'b'])
  })
})
