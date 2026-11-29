import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { MAX_TEARDOWN_MS } from '../utils/worktree-setup'
import {
  RequestError,
  type SetupRunRef,
  type WorktreeSetupInfo,
} from './use-mux-api'
import {
  pollSetupRun,
  SETUP_POLL_MS,
  teardownAllowance,
  useSetupRun,
  useSetupRunFollower,
  useWorktreeSetupInfo,
} from './use-worktree-setup'

const INFO: WorktreeSetupInfo = {
  repoName: 'repo',
  entry: {
    copy: [],
    symlink: [],
    setup: [],
    teardown: ['docker compose down'],
    setupTimeout: 10,
    teardownTimeout: 3,
    updated: 'u',
  },
  readOnly: false,
  serverPath: '/usr/bin',
  herdrPlugin: null,
  canGrant: true,
  defaults: { setupTimeout: 10, teardownTimeout: 5 },
}

const run = (state: SetupRunRef['state'], runId = 'r1'): SetupRunRef => ({
  runId,
  state,
})

describe('useWorktreeSetupInfo', () => {
  it('reads while enabled, again on reload, and tells a refusal by its code', async () => {
    const load = vi.fn(async () => INFO)
    const { result, rerender } = renderHook(
      ({ on }) => useWorktreeSetupInfo('w1', on, load),
      { initialProps: { on: false } },
    )
    await act(async () => {})
    expect(load).not.toHaveBeenCalled()
    rerender({ on: true })
    await act(async () => {})
    expect(load).toHaveBeenCalledWith('w1')
    expect(result.current.info).toEqual(INFO)
    load.mockRejectedValueOnce(
      new RequestError(503, 'worktree_setup_unavailable', 'x'),
    )
    await act(async () => result.current.reload())
    expect(result.current.problem).toBe('worktree_setup_unavailable')
    load.mockRejectedValueOnce(new Error('offline'))
    await act(async () => result.current.reload())
    expect(result.current.problem).toBe('')
    await act(async () => result.current.reload())
    expect(result.current.problem).toBeUndefined()
    act(() => result.current.set({ ...INFO, repoName: 'other' }))
    expect(result.current.info?.repoName).toBe('other')
  })

  it('drops an answer that arrives after it was closed', async () => {
    let answer: (i: WorktreeSetupInfo) => void = () => {}
    let refuse: (e: unknown) => void = () => {}
    const load = vi
      .fn()
      .mockImplementationOnce(() => new Promise((r) => (answer = r)))
      .mockImplementationOnce(() => new Promise((_, f) => (refuse = f)))
    const { result, unmount } = renderHook(() =>
      useWorktreeSetupInfo('w1', true, load),
    )
    await act(async () => result.current.reload())
    unmount()
    await act(async () => {
      answer(INFO)
      refuse(new Error('x'))
    })
    expect(result.current.info).toBeUndefined()
    expect(result.current.problem).toBeUndefined()
  })
})

describe('pollSetupRun', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('reads every 2 s until the run ends, past a failed read', async () => {
    const read = vi
      .fn()
      .mockResolvedValueOnce(run('running'))
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce(run('ok'))
    const seen: string[] = []
    pollSetupRun('r1', (r) => seen.push(r.state), read)
    expect(read).not.toHaveBeenCalled()
    for (let i = 0; i < 5; i++) await vi.advanceTimersByTimeAsync(SETUP_POLL_MS)
    expect(read).toHaveBeenCalledTimes(3)
    expect(seen).toEqual(['running', 'ok'])
  })

  it('stops on a run the server no longer knows, and when told', async () => {
    const gone = vi
      .fn()
      .mockRejectedValue(new RequestError(404, 'not_found', 'x'))
    pollSetupRun('r1', () => {}, gone)
    await vi.advanceTimersByTimeAsync(SETUP_POLL_MS * 3)
    expect(gone).toHaveBeenCalledTimes(1)

    let answer: (r: SetupRunRef) => void = () => {}
    let refuse: (e: unknown) => void = () => {}
    const slow = vi
      .fn()
      .mockImplementationOnce(() => new Promise((r) => (answer = r)))
    const onChange = vi.fn()
    const stop = pollSetupRun('r1', onChange, slow)
    await vi.advanceTimersByTimeAsync(SETUP_POLL_MS)
    stop()
    answer(run('ok'))
    await vi.advanceTimersByTimeAsync(SETUP_POLL_MS * 2)
    expect(onChange).not.toHaveBeenCalled()

    const failing = vi
      .fn()
      .mockImplementationOnce(() => new Promise((_, f) => (refuse = f)))
    const stop2 = pollSetupRun('r1', onChange, failing)
    await vi.advanceTimersByTimeAsync(SETUP_POLL_MS)
    stop2()
    refuse(new Error('x'))
    await vi.advanceTimersByTimeAsync(SETUP_POLL_MS * 2)
    expect(failing).toHaveBeenCalledTimes(1)
  })
})

describe('useSetupRun', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('follows a running run, and starts again on a new one', async () => {
    const read = vi.fn(async (id: string) => run('ok', id))
    const { result, rerender } = renderHook(({ r }) => useSetupRun(r, read), {
      initialProps: { r: run('running') as SetupRunRef | undefined },
    })
    expect(result.current?.state).toBe('running')
    await act(() => vi.advanceTimersByTimeAsync(SETUP_POLL_MS))
    expect(result.current?.state).toBe('ok')
    rerender({ r: run('running', 'r2') })
    expect(result.current).toEqual(run('running', 'r2'))
    await act(() => vi.advanceTimersByTimeAsync(SETUP_POLL_MS))
    expect(result.current).toEqual(run('ok', 'r2'))
    rerender({ r: undefined })
    expect(result.current).toBeUndefined()
    expect(read).toHaveBeenCalledTimes(2)
  })
})

describe('useSetupRunFollower', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('tells each run when it ends, and stops reading on unmount', async () => {
    const read = vi
      .fn()
      .mockResolvedValueOnce(run('running'))
      .mockResolvedValueOnce(run('failed'))
      .mockResolvedValue(run('running', 'r2'))
    const onEnd = vi.fn()
    const { result, unmount } = renderHook(() =>
      useSetupRunFollower(onEnd, read),
    )
    act(() => result.current('r1', 'feat/x'))
    await act(() => vi.advanceTimersByTimeAsync(SETUP_POLL_MS * 2))
    expect(onEnd).toHaveBeenCalledWith(run('failed'), 'feat/x')
    act(() => result.current('r2', 'feat/y'))
    await act(() => vi.advanceTimersByTimeAsync(SETUP_POLL_MS))
    const reads = read.mock.calls.length
    unmount()
    await vi.advanceTimersByTimeAsync(SETUP_POLL_MS * 3)
    expect(read).toHaveBeenCalledTimes(reads)
    expect(onEnd).toHaveBeenCalledTimes(1)
  })
})

describe('teardownAllowance', () => {
  it("allows the repository's teardown timeout, none without one", async () => {
    expect(await teardownAllowance('w1', async () => INFO)).toBe(3 * 60_000)
    expect(
      await teardownAllowance('w1', async () => ({ ...INFO, entry: null })),
    ).toBe(0)
    expect(await teardownAllowance(undefined, async () => INFO)).toBe(0)
  })

  it('allows none where no setup is kept, the longest when unread', async () => {
    for (const code of [
      'worktree_setup_unavailable',
      'not_git',
      'unsupported',
    ]) {
      expect(
        await teardownAllowance('w1', async () => {
          throw new RequestError(503, code, 'x')
        }),
      ).toBe(0)
    }
    expect(
      await teardownAllowance('w1', async () => {
        throw new Error('offline')
      }),
    ).toBe(MAX_TEARDOWN_MS)
  })
})
