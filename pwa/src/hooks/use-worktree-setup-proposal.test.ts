import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { RequestError, type WorktreeSetupProposal } from './use-mux-api'
import { PROPOSAL_RETRY_MS } from './use-settings-proposal'
import {
  dismissSetupProposal,
  SETUP_PROPOSAL_SEEN_KEY,
  useWorktreeSetupProposal,
} from './use-worktree-setup-proposal'

const api = vi.hoisted(() => ({ dismiss: vi.fn() }))
vi.mock('./use-mux-api', async (orig) => ({
  ...(await orig<typeof import('./use-mux-api')>()),
  dismissWorktreeSetupProposal: (id: string) => api.dismiss(id),
}))

const NOW = Date.parse('2026-11-29T10:00:00Z')
const EXPIRES = '2026-11-29T10:15:00Z'
const ref = (id: string, expiresAt = EXPIRES) => ({ id, expiresAt })

const proposal = (id: string, over: Partial<WorktreeSetupProposal> = {}) => ({
  id,
  repoName: 'repo',
  entry: {
    copy: [],
    symlink: [],
    setup: ['pnpm install'],
    teardown: [],
    setupTimeout: 10,
    teardownTimeout: 5,
    updated: '',
  },
  current: null,
  stale: false,
  expiresAt: EXPIRES,
  canGrant: true,
  ...over,
})

beforeEach(() => {
  vi.useFakeTimers({ now: NOW })
  localStorage.clear()
  api.dismiss.mockReset()
})
afterEach(() => vi.useRealTimers())

describe('useWorktreeSetupProposal', () => {
  it('reads the proposal the snapshot names, once, until it expires', async () => {
    const load = vi.fn(async () => proposal('p1'))
    const { result, rerender } = renderHook(
      ({ r, on }) => useWorktreeSetupProposal(r, on, 0, load),
      {
        initialProps: {
          r: ref('p1') as ReturnType<typeof ref> | undefined,
          on: false,
        },
      },
    )
    await act(async () => {})
    expect(load).not.toHaveBeenCalled()
    expect(result.current.latestId).toBeUndefined()
    rerender({ r: ref('p1'), on: true })
    await act(async () => {})
    expect(result.current.proposal?.id).toBe('p1')
    expect(result.current.latestId).toBe('p1')
    rerender({ r: ref('p1'), on: true })
    await act(async () => {})
    expect(load).toHaveBeenCalledTimes(1)
    // Its time is up
    await act(() => vi.advanceTimersByTimeAsync(15 * 60_000))
    expect(result.current.proposal).toBeNull()
  })

  it('shows nothing for an expired ref, another id, or none on the server', async () => {
    const load = vi.fn(async () => proposal('p2'))
    const { result, rerender } = renderHook(
      ({ r }) => useWorktreeSetupProposal(r, true, 0, load),
      { initialProps: { r: ref('p1', '2026-11-29T09:00:00Z') } },
    )
    await act(async () => {})
    expect(load).not.toHaveBeenCalled()
    rerender({ r: ref('p1') })
    await act(async () => {})
    expect(result.current.proposal).toBeNull()
    load.mockResolvedValueOnce(null as never)
    act(() => result.current.reload())
    await act(async () => {})
    expect(result.current.proposal).toBeNull()
  })

  it('reads again a while after a failed read, and when asked', async () => {
    const load = vi
      .fn()
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValue(proposal('p1'))
    const { result, unmount } = renderHook(() =>
      useWorktreeSetupProposal(ref('p1'), true, 0, load),
    )
    await act(async () => {})
    expect(result.current.proposal).toBeNull()
    await act(() => vi.advanceTimersByTimeAsync(PROPOSAL_RETRY_MS))
    expect(result.current.proposal?.id).toBe('p1')
    act(() => result.current.reload())
    await act(async () => {})
    expect(load).toHaveBeenCalledTimes(3)
    unmount()
  })

  it('drops a reply or a failure that arrives after unmount', async () => {
    let answer: (p: WorktreeSetupProposal) => void = () => {}
    let refuse: (e: unknown) => void = () => {}
    const load = vi
      .fn()
      .mockImplementationOnce(() => new Promise((r) => (answer = r)))
      .mockImplementationOnce(() => new Promise((_, f) => (refuse = f)))
    const first = renderHook(() =>
      useWorktreeSetupProposal(ref('p1'), true, 0, load),
    )
    first.unmount()
    const second = renderHook(() =>
      useWorktreeSetupProposal(ref('p1'), true, 0, load),
    )
    second.unmount()
    await act(async () => {
      answer(proposal('p1'))
      refuse(new Error('x'))
    })
    await act(() => vi.advanceTimersByTimeAsync(PROPOSAL_RETRY_MS))
    expect(load).toHaveBeenCalledTimes(2)
    expect(first.result.current.proposal).toBeNull()
  })

  it('never shows one this browser dismissed again', async () => {
    const load = vi.fn(async () => proposal('p1'))
    const { result } = renderHook(() =>
      useWorktreeSetupProposal(ref('p1'), true, 0, load),
    )
    await act(async () => {})
    act(() => result.current.markSeen('p1'))
    expect(result.current.proposal).toBeNull()
    act(() => result.current.markSeen('p1'))
    expect(
      JSON.parse(localStorage.getItem(SETUP_PROPOSAL_SEEN_KEY) ?? ''),
    ).toEqual(['p1'])
    const again = renderHook(() =>
      useWorktreeSetupProposal(ref('p1'), true, 0, load),
    )
    await act(async () => {})
    expect(again.result.current.proposal).toBeNull()
    expect(load).toHaveBeenCalledTimes(1)
  })

  it('reads a broken seen list as empty, and survives blocked storage', async () => {
    localStorage.setItem(SETUP_PROPOSAL_SEEN_KEY, '{nope')
    const load = vi.fn(async () => proposal('p1'))
    const { result } = renderHook(() =>
      useWorktreeSetupProposal(ref('p1'), true, 0, load),
    )
    await act(async () => {})
    expect(result.current.proposal?.id).toBe('p1')
    localStorage.setItem(SETUP_PROPOSAL_SEEN_KEY, '{"a":1}')
    const other = renderHook(() =>
      useWorktreeSetupProposal(ref('p1'), true, 0, load),
    )
    await act(async () => {})
    expect(other.result.current.proposal?.id).toBe('p1')
    const set = vi
      .spyOn(Storage.prototype, 'setItem')
      .mockImplementation(() => {
        throw new Error('full')
      })
    act(() => result.current.markSeen('p1'))
    expect(result.current.proposal).toBeNull()
    set.mockRestore()
  })
})

describe('dismissSetupProposal', () => {
  it('drops it on the server only where this browser may', async () => {
    await dismissSetupProposal(proposal('p1', { canGrant: false }))
    expect(api.dismiss).not.toHaveBeenCalled()
    api.dismiss.mockResolvedValue(undefined)
    await dismissSetupProposal(proposal('p1'))
    expect(api.dismiss).toHaveBeenCalledWith('p1')
  })

  it('takes one already gone, and throws any other refusal', async () => {
    api.dismiss.mockRejectedValueOnce(
      new RequestError(409, 'proposal_gone', 'x'),
    )
    await dismissSetupProposal(proposal('p1'))
    api.dismiss.mockRejectedValueOnce(
      new RequestError(403, 'worktree_setup_pwa_only', 'x'),
    )
    await expect(dismissSetupProposal(proposal('p1'))).rejects.toMatchObject({
      code: 'worktree_setup_pwa_only',
    })
  })
})
