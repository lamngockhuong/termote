import { act, renderHook, waitFor } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { DefDeps, DefLocation } from '../utils/definition-find'
import { useGoToDefinition } from './use-go-to-definition'
import { RequestError, type SearchResponse } from './use-mux-api'

const point = { x: 10, y: 20 }
const from = { scrollTop: 5, line: 2, col: 3 }

const response = (paths: string[]): SearchResponse => ({
  root: '/r',
  isRepo: true,
  files: paths.map((path) => ({
    path,
    matches: [
      { line: 1, text: 'export const val = 1', col: 0, ranges: [[0, 16]] },
    ],
    more: 0,
  })),
  truncated: false,
  incomplete: false,
  skipped: { sensitive: 0, hidden: 0, binary: 0, tooLarge: 0 },
})

// The network: a search finding the files given, every one read as
// declaring val
function network(paths: string[]) {
  const search = vi.fn(async (_t: unknown, _q: unknown, _s?: AbortSignal) =>
    response(paths),
  )
  const read = vi.fn(async (_t: unknown, path: string) => ({
    root: '/r',
    path,
    size: 20,
    text: 'export const val = 1\n',
    hash: 'h',
    encoding: 'utf-8' as const,
    editable: true,
  }))
  return {
    search,
    read,
    deps: {
      search: search as unknown as DefDeps['search'],
      read: read as unknown as DefDeps['read'],
    },
  }
}

function setup(deps: DefDeps) {
  const notify = vi.fn()
  const onGo = vi.fn()
  const hook = renderHook(() =>
    useGoToDefinition({
      target: { paneId: '%1' },
      root: '/r',
      path: 'a.ts',
      notify,
      onGo,
      deps,
    }),
  )
  return { ...hook, notify, onGo }
}

describe('useGoToDefinition', () => {
  it('goes straight to the only declaration, from where the click was', async () => {
    const { result, onGo } = setup(network([]).deps)
    const text = 'const x = 1\nx'
    await act(() => result.current.run(text, text.length, point, from))
    expect(onGo).toHaveBeenCalledWith(
      expect.objectContaining({ path: 'a.ts', line: 1, col: 6 }),
      from,
      undefined,
    )
    expect(result.current.view).toBeUndefined()
  })

  it('goes to a new tab when asked, straight or after the list', async () => {
    const one = setup(network([]).deps)
    const text = 'const x = 1\nx'
    await act(() =>
      one.result.current.run(text, text.length, point, from, { newTab: true }),
    )
    expect(one.onGo).toHaveBeenCalledWith(
      expect.objectContaining({ path: 'a.ts', line: 1 }),
      from,
      { newTab: true },
    )
    const several = setup(network(['b.ts', 'c.ts']).deps)
    await act(() =>
      several.result.current.run('val', 1, point, from, { newTab: true }),
    )
    const view = several.result.current.view
    expect(view?.kind).toBe('list')
    const locs = view?.kind === 'list' ? view.locations : []
    act(() => several.result.current.pick(locs[0]))
    expect(several.onGo).toHaveBeenCalledWith(locs[0], from, { newTab: true })
  })

  it('lists several, then goes to the one picked', async () => {
    const { result, onGo } = setup(network(['b.ts', 'c.ts']).deps)
    await act(() => result.current.run('val', 1, point, from))
    const view = result.current.view
    expect(view).toMatchObject({ kind: 'list', name: 'val', point, from })
    const locs = view?.kind === 'list' ? view.locations : []
    expect(locs.map((l: DefLocation) => l.path)).toEqual(['b.ts', 'c.ts'])
    expect(onGo).not.toHaveBeenCalled()
    act(() => result.current.pick(locs[1]))
    expect(onGo).toHaveBeenCalledWith(locs[1], from, undefined)
    expect(result.current.view).toBeUndefined()
  })

  it('lists the only place found when it could not be checked', async () => {
    const net = network(['b.ts'])
    net.read.mockRejectedValue(new Error('gone'))
    const { result, onGo } = setup(net.deps)
    await act(() => result.current.run('val', 1, point, from))
    expect(onGo).not.toHaveBeenCalled()
    expect(result.current.view).toMatchObject({
      kind: 'list',
      locations: [{ path: 'b.ts', verified: false }],
    })
  })

  it('lists even one place when the search stopped early, and says so', async () => {
    const net = network(['b.ts'])
    net.search.mockResolvedValue({ ...response(['b.ts']), truncated: true })
    const { result, onGo, notify } = setup(net.deps)
    await act(() => result.current.run('val', 1, point, from))
    expect(onGo).not.toHaveBeenCalled()
    expect(result.current.view).toMatchObject({
      kind: 'list',
      partial: true,
      locations: [{ path: 'b.ts', verified: true }],
    })
    net.search.mockResolvedValue({ ...response([]), incomplete: true })
    await act(() => result.current.run('val', 1, point, from))
    expect(notify).toHaveBeenCalledWith(
      'No definition of val found; the search was cut short',
    )
  })

  it('picks nothing once the list is gone', () => {
    const { result, onGo } = setup(network([]).deps)
    act(() =>
      result.current.pick({
        path: 'b.ts',
        line: 1,
        col: 0,
        text: '',
        verified: true,
      }),
    )
    expect(onGo).not.toHaveBeenCalled()
  })

  it('says when there is none, and nothing on a keyword', async () => {
    const { result, notify, onGo } = setup(network([]).deps)
    await act(() => result.current.run('nowhere()', 1, point, from))
    expect(notify).toHaveBeenCalledWith('No definition of nowhere found')
    await act(() => result.current.run('const a = 1', 1, point, from))
    expect(notify).toHaveBeenCalledTimes(1)
    expect(onGo).not.toHaveBeenCalled()
  })

  it('says the server is busy, or that it failed', async () => {
    const busy = network([])
    busy.search.mockRejectedValueOnce(new RequestError(429, 'busy', 'busy'))
    const { result, notify } = setup(busy.deps)
    await act(() => result.current.run('val', 1, point, from))
    expect(notify).toHaveBeenLastCalledWith(
      'The server is busy; try again in a moment',
    )
    busy.search.mockRejectedValueOnce(new Error('x'))
    await act(() => result.current.run('val', 1, point, from))
    expect(notify).toHaveBeenLastCalledWith(
      "The definition can't be looked for right now",
    )
  })

  it('shows the search when it takes a while; a new click or cancel stops it', async () => {
    const net = network(['b.ts'])
    const releases: (() => void)[] = []
    const signals: AbortSignal[] = []
    net.search.mockImplementation(
      (_t: unknown, _q: unknown, signal?: AbortSignal) => {
        if (signal) signals.push(signal)
        return new Promise<SearchResponse>((done) => {
          releases.push(() => done(response(['b.ts'])))
        })
      },
    )
    const { result, onGo } = setup(net.deps)
    let first: Promise<void> = Promise.resolve()
    act(() => {
      first = result.current.run('val', 1, point, from)
    })
    expect(result.current.view).toBeUndefined()
    await waitFor(() =>
      expect(result.current.view).toEqual({ kind: 'searching', point }),
    )
    await waitFor(() => expect(signals).toHaveLength(1))
    // Another click: the first search is dropped
    let second: Promise<void> = Promise.resolve()
    act(() => {
      second = result.current.run('val', 1, point, from)
    })
    expect(signals[0].aborted).toBe(true)
    await waitFor(() => expect(signals).toHaveLength(2))
    act(() => result.current.cancel())
    expect(signals[1].aborted).toBe(true)
    expect(result.current.view).toBeUndefined()
    for (const release of releases) release()
    await act(() => Promise.all([first, second]))
    expect(onGo).not.toHaveBeenCalled()
    expect(result.current.view).toBeUndefined()
  })

  it('stops the search when it goes away', async () => {
    const net = network([])
    const signals: AbortSignal[] = []
    // A fetch stopped fails
    net.search.mockImplementation(
      (_t: unknown, _q: unknown, signal?: AbortSignal) => {
        if (signal) signals.push(signal)
        return new Promise<SearchResponse>((_done, fail) =>
          signal?.addEventListener('abort', () => fail(new Error('aborted'))),
        )
      },
    )
    const { result, unmount, notify } = setup(net.deps)
    let running: Promise<void> = Promise.resolve()
    act(() => {
      running = result.current.run('val', 1, point, from)
    })
    await waitFor(() => expect(signals).toHaveLength(1))
    unmount()
    expect(signals[0].aborted).toBe(true)
    await running
    // Nothing said for a search stopped
    expect(notify).not.toHaveBeenCalled()
  })
})
