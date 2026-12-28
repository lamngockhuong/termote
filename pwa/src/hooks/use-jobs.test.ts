import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Ask, Job } from './use-mux-api'

const api = vi.hoisted(() => ({
  fetchJobs: vi.fn(),
  fetchAsks: vi.fn(),
  answerAsk: vi.fn(),
  dismissAsk: vi.fn(),
  createJob: vi.fn(),
  updateJob: vi.fn(),
  deleteJob: vi.fn(),
  createGrant: vi.fn(),
  revokeGrant: vi.fn(),
  jobCI: vi.fn(),
  jobRunAction: vi.fn(),
  approveJobRuns: vi.fn(),
  confirmFinishEnv: vi.fn(),
  finishJobByUser: vi.fn(),
  dismissFinishEnv: vi.fn(),
  getWorktreeSetup: vi.fn(),
  follow: vi.fn(),
  stop: vi.fn(),
}))
vi.mock('./use-mux-api', async (orig) => ({
  ...(await orig<typeof import('./use-mux-api')>()),
  // Called with only the arguments up to the last one given
  fetchJobs: (...args: string[]) => {
    while (args.length > 0 && !args[args.length - 1]) args.pop()
    return api.fetchJobs(...args)
  },
  fetchAsks: () => api.fetchAsks(),
  answerAsk: (id: string, a: unknown) => api.answerAsk(id, a),
  dismissAsk: (id: string, u: string) => api.dismissAsk(id, u),
  createJob: (j: unknown) => api.createJob(j),
  updateJob: (id: string, c: unknown) => api.updateJob(id, c),
  deleteJob: (id: string, u: string) => api.deleteJob(id, u),
  createGrant: (id: string, g: unknown) => api.createGrant(id, g),
  revokeGrant: (id: string, g: string) => api.revokeGrant(id, g),
  jobCI: (id: string, a: string) => api.jobCI(id, a),
  jobRunAction: (...a: unknown[]) => api.jobRunAction(...a),
  approveJobRuns: (...a: unknown[]) => api.approveJobRuns(...a),
  confirmFinishEnv: (...a: unknown[]) => api.confirmFinishEnv(...a),
  finishJobByUser: (...a: unknown[]) => api.finishJobByUser(...a),
  getWorktreeSetup: (id: string) => api.getWorktreeSetup(id),
  dismissFinishEnv: (id: string) => api.dismissFinishEnv(id),
}))
vi.mock('./use-agent-overview', () => ({
  followOverview: (read: () => Promise<void>) => {
    api.follow(read)
    return api.stop
  },
}))

import { setCurrentMachineForTest } from '../utils/api-base'
import {
  addJob,
  answerQuestion,
  approveRuns,
  changeJob,
  cleanUpJob,
  cleanupWaits,
  confirmJobEnv,
  dismissJobEnv,
  dismissQuestion,
  fillKept,
  grantJob,
  pinJobPRs,
  reloadJobs,
  removeJob,
  resetJobs,
  revokeJobGrant,
  runJob,
  runJobCI,
  setChainAfterCheck,
  setJobAfterCheck,
  setJobCheck,
  useCleanupUnsaved,
  useCurrentJob,
  useJobs,
  useOpenAsks,
  useOrchestrators,
} from './use-jobs'
import { RequestError } from './use-mux-api'

const job = (id: string, over: Partial<Job> = {}): Job => ({
  id,
  title: id,
  state: 'todo',
  updated: `${id}-1`,
  live: {},
  ...over,
})

const list = (jobs: Job[], over = {}) => ({
  jobs,
  readOnly: false,
  canGrant: true,
  serverNow: new Date(Date.now() + 5000).toISOString(),
  ...over,
})

const ask = (id: string, over: Partial<Ask> = {}): Ask => ({
  id,
  state: 'open',
  text: `question ${id}`,
  created: '2026-11-24T00:00:00Z',
  updated: `${id}-1`,
  ...over,
})

const asks = (list: Ask[], readOnly = false, canReview = true) => ({
  asks: list,
  readOnly,
  canReview,
})

const refusal = (code: string, status = 409) =>
  new RequestError(status, code, code)

describe('useJobs', () => {
  beforeEach(() => {
    resetJobs()
    for (const fn of Object.values(api)) fn.mockReset()
  })
  afterEach(() => resetJobs())

  it('cleans up what a job left, and reads the jobs again on a refusal', async () => {
    const left = job('a', {
      state: 'review',
      live: { status: 'idle', lastTs: 't1' },
      worktree: { branch: 'b', dir: '/wt/b', groupId: 'w2' },
      cleanup: { tab: { name: 'x', group: 'y' } },
    })
    api.fetchJobs.mockResolvedValue(list([left]))
    const done = job('a', { state: 'done', updated: 'a-2' })
    api.finishJobByUser.mockResolvedValue({ job: done, saved: true })
    const { result } = renderHook(() => useJobs())
    await act(() => reloadJobs())
    // Only the tab: no teardown to wait for
    await act(() => cleanUpJob(left).then(() => {}))
    expect(api.getWorktreeSetup).not.toHaveBeenCalled()
    expect(api.finishJobByUser).toHaveBeenCalledWith(
      'a',
      {
        updated: 'a-1',
        close: true,
        removeWorktree: false,
        agent: true,
        readTs: 't1',
      },
      0,
    )
    expect(result.current.jobs[0]).toEqual(done)

    api.fetchJobs.mockClear()
    api.finishJobByUser.mockRejectedValue(refusal('finish_worktree_env'))
    api.getWorktreeSetup.mockResolvedValue({
      entry: { teardown: ['docker compose down'], teardownTimeout: 4 },
    })
    await act(() =>
      expect(
        cleanUpJob({ ...left, live: {}, cleanup: { worktree: true } }),
      ).rejects.toMatchObject({ code: 'finish_worktree_env' }),
    )
    const [, what, teardownMs] = api.finishJobByUser.mock.lastCall ?? []
    expect(what).toEqual({
      updated: 'a-1',
      close: false,
      removeWorktree: true,
      agent: false,
      readTs: '',
    })
    expect(teardownMs).toBeGreaterThanOrEqual(4000)
    expect(api.fetchJobs).toHaveBeenCalled()
    // One whose agent was gone when shown says so
    await expect(
      cleanUpJob({ ...left, live: { status: 'gone' } }),
    ).rejects.toThrow()
    expect(api.finishJobByUser.mock.lastCall?.[1].agent).toBe(false)
  })

  it('knows a cleanup that waits, and one the server could not save', async () => {
    const waits = job('a', { envConfirm: { id: 'R1', files: ['x'], at: 'x' } })
    api.fetchJobs.mockResolvedValue(list([waits, job('b')]))
    const { result, unmount } = renderHook(() => useCleanupUnsaved('a'))
    await act(() => reloadJobs())
    expect([cleanupWaits('a'), cleanupWaits('b')]).toEqual([true, false])
    expect(result.current).toBe(false)
    api.confirmFinishEnv.mockResolvedValue({
      job: job('a', { state: 'review' }),
      worktreeRemoved: true,
      saved: false,
    })
    await act(() => confirmJobEnv(waits).then(() => {}))
    expect(api.confirmFinishEnv.mock.lastCall?.[5]).toBe('R1')
    expect(result.current).toBe(true)
    // Still in review after another write; saved as done, it is over
    api.updateJob.mockResolvedValueOnce(job('a', { state: 'review' }))
    await act(() => changeJob(waits, { note: 'n' }).then(() => {}))
    expect(result.current).toBe(true)
    api.updateJob.mockResolvedValueOnce(job('a', { state: 'done' }))
    await act(() => changeJob(waits, { note: 'n' }).then(() => {}))
    expect(result.current).toBe(false)
    unmount()
  })

  it('confirms the .env files of a cleanup, and dismisses the ask', async () => {
    const asked = job('a', {
      state: 'review',
      envConfirm: { files: ['.env.local'], at: 'x' },
    })
    api.fetchJobs.mockResolvedValue(list([asked]))
    const { result } = renderHook(() => useJobs())
    await act(() => reloadJobs())

    const done = job('a', { state: 'done', updated: 'a-2' })
    api.confirmFinishEnv.mockResolvedValue({
      job: done,
      worktreeRemoved: true,
      saved: true,
    })
    await act(() => confirmJobEnv(asked).then(() => {}))
    expect(api.confirmFinishEnv).toHaveBeenCalledWith(
      'a',
      'a-1',
      ['.env.local'],
      [],
      0,
      undefined,
    )
    expect(result.current.jobs[0]).toEqual(done)

    // The tabs to close are sent by key
    const tabs = job('a', {
      state: 'review',
      envConfirm: {
        files: [],
        tabs: [{ id: 'w9:t2', key: 'k92', name: '2' }],
        at: 'x',
      },
    })
    await act(() => confirmJobEnv(tabs).then(() => {}))
    expect(api.confirmFinishEnv).toHaveBeenLastCalledWith(
      'a',
      'a-1',
      [],
      ['k92'],
      0,
      undefined,
    )

    // A refusal reads the jobs again: the files may have changed
    api.fetchJobs.mockClear()
    api.confirmFinishEnv.mockRejectedValue(refusal('finish_worktree_env'))
    await expect(confirmJobEnv(job('a'))).rejects.toMatchObject({
      code: 'finish_worktree_env',
    })
    expect(api.confirmFinishEnv).toHaveBeenLastCalledWith(
      'a',
      'a-1',
      [],
      [],
      0,
      undefined,
    )
    expect(api.fetchJobs).toHaveBeenCalled()

    // The worktree's teardown runs first: the request waits for it too
    api.confirmFinishEnv.mockResolvedValue({
      job: done,
      worktreeRemoved: true,
      saved: true,
    })
    api.getWorktreeSetup.mockResolvedValue({
      entry: { teardown: ['docker compose down'], teardownTimeout: 4 },
    })
    await act(() =>
      confirmJobEnv(
        job('a', { worktree: { branch: 'b', dir: '/wt/b', groupId: 'w2' } }),
      ).then(() => {}),
    )
    expect(api.getWorktreeSetup).toHaveBeenCalledWith('w2')
    expect(api.confirmFinishEnv).toHaveBeenLastCalledWith(
      'a',
      'a-1',
      [],
      [],
      240_000,
      undefined,
    )

    api.dismissFinishEnv.mockResolvedValue(job('a', { updated: 'a-3' }))
    await act(() => dismissJobEnv(job('a')).then(() => {}))
    expect(api.dismissFinishEnv).toHaveBeenCalledWith('a')
    expect(result.current.jobs[0].updated).toBe('a-3')

    api.jobRunAction.mockResolvedValue(job('a', { updated: 'a-4' }))
    await act(() =>
      runJob(
        job('a', { updated: 'a-3', runView: { approved: false, digest: 'd' } }),
        'approve',
      ).then(() => {}),
    )
    expect(api.jobRunAction).toHaveBeenCalledWith('a', 'approve', 'a-3', 'd')
    // A run without a worktree names the folder the page showed
    await act(() =>
      runJob(
        job('a', {
          updated: 'a-3',
          runView: { approved: false, digest: 'd', folder: '/src/app' },
        }),
        'approve',
      ).then(() => {}),
    )
    expect(api.jobRunAction).toHaveBeenLastCalledWith(
      ...['a', 'approve', 'a-3', 'd', undefined, undefined, '/src/app'],
    )
    // A run with a check names the commands the page showed
    await act(() =>
      runJob(
        job('a', {
          updated: 'a-3',
          run: { kind: 'claude', check: true },
          runView: { approved: false, digest: 'd', checkSum: 's' },
        }),
        'approve',
      ).then(() => {}),
    )
    expect(api.jobRunAction).toHaveBeenLastCalledWith(
      'a',
      'approve',
      'a-3',
      'd',
      's',
    )
    await act(() => runJob(job('a'), 'retry').then(() => {}))
    expect(api.jobRunAction).toHaveBeenLastCalledWith('a', 'retry', 'a-1', '')
    expect(result.current.jobs[0].updated).toBe('a-4')
  })

  it("turns a run's check on and off, the rest of the run kept", async () => {
    api.updateJob.mockResolvedValue(job('a'))
    const run = {
      kind: 'claude',
      mode: 'plan',
      worktree: { branch: 'feat/x', base: 'main' },
      setup: 'none' as const,
    }
    const sent = {
      kind: 'claude',
      mode: 'plan',
      branch: 'feat/x',
      base: 'main',
      setup: 'none',
    }
    await act(() => setJobCheck(job('a'), run, true).then(() => {}))
    expect(api.updateJob).toHaveBeenLastCalledWith('a', {
      run: { ...sent, check: true },
      updated: 'a-1',
    })
    // Off is left out: an older server refuses the name
    await act(() =>
      setJobCheck(job('a'), { ...run, check: true }, false).then(() => {}),
    )
    expect(api.updateJob).toHaveBeenLastCalledWith('a', {
      run: sent,
      updated: 'a-1',
    })
    await act(() =>
      setJobCheck(job('a'), { kind: 'codex' }, false).then(() => {}),
    )
    expect(api.updateJob).toHaveBeenLastCalledWith('a', {
      run: { kind: 'codex' },
      updated: 'a-1',
    })
    // A worktree from the default base
    await act(() =>
      setJobCheck(
        job('a'),
        { kind: 'codex', worktree: { branch: 'x' } },
        true,
      ).then(() => {}),
    )
    expect(api.updateJob).toHaveBeenLastCalledWith('a', {
      run: { kind: 'codex', branch: 'x', check: true },
      updated: 'a-1',
    })
  })

  it('keeps going on from checked jobs as the check changes, and names the jobs waited on in an approval', async () => {
    api.updateJob.mockResolvedValue(job('a'))
    api.jobRunAction.mockResolvedValue(job('a'))
    const run = { kind: 'claude', worktree: { branch: 'x' }, afterCheck: true }
    await act(() => setJobCheck(job('a'), run, true).then(() => {}))
    expect(api.updateJob).toHaveBeenLastCalledWith('a', {
      run: { kind: 'claude', branch: 'x', check: true, afterCheck: true },
      updated: 'a-1',
    })
    await act(() =>
      setJobAfterCheck(job('a'), run, false, false).then(() => {}),
    )
    expect(api.updateJob).toHaveBeenLastCalledWith('a', {
      run: { kind: 'claude', branch: 'x' },
      updated: 'a-1',
    })
    const runView = { approved: false, digest: 'd', checkSum: 's' }
    const a = job('a', { run, runView, after: ['b'] })
    await act(() => runJob(a, 'approve').then(() => {}))
    expect(api.jobRunAction).toHaveBeenLastCalledWith(
      ...['a', 'approve', 'a-1', 'd', undefined, ['b']],
    )
    const both = job('a', { run: { ...run, check: true }, runView })
    await act(() => runJob(both, 'approve').then(() => {}))
    expect(api.jobRunAction).toHaveBeenLastCalledWith(
      ...['a', 'approve', 'a-1', 'd', 's', []],
    )
  })

  it('has a whole chain go on once checked, changing only what differs, then reads it again', async () => {
    const worktree = { branch: 'x' }
    const held = [
      job('a', { run: { kind: 'claude', worktree } }),
      job('b', { run: { kind: 'claude', worktree }, after: ['a'] }),
      job('c', {
        run: { kind: 'claude', worktree, check: true, afterCheck: true },
        after: ['b'],
      }),
      job('d'),
      // It goes on from a job removed since: turning on keeps that
      job('e', {
        run: { kind: 'claude', worktree, check: true, afterCheck: true },
      }),
    ]
    api.fetchJobs.mockResolvedValue(list(held))
    renderHook(() => useJobs())
    await act(() => reloadJobs())
    api.fetchJobs.mockClear()
    api.updateJob.mockImplementation(async (id: string) =>
      held.find((j) => j.id === id),
    )
    const ids = ['a', 'b', 'c', 'd', 'e', 'gone']
    await act(() => setChainAfterCheck(ids, true))
    const sent = () =>
      api.updateJob.mock.calls.map(([id, c]) => [
        id,
        !!c.run.check,
        !!c.run.afterCheck,
      ])
    // The first of the chain waits on none: only checked
    expect(sent()).toEqual([
      ['a', true, false],
      ['b', true, true],
    ])
    expect(api.fetchJobs).toHaveBeenCalledTimes(1)
    api.updateJob.mockClear()
    // Off: they wait until done again, the check stays
    await act(() => setChainAfterCheck(ids, false))
    expect(sent()).toEqual([
      ['c', true, false],
      ['e', true, false],
    ])
    // A refusal stops there, the jobs read again all the same
    api.updateJob.mockClear()
    api.fetchJobs.mockClear()
    const err = new Error('offline')
    api.updateJob.mockRejectedValue(err)
    await act(() => expect(setChainAfterCheck(ids, true)).rejects.toBe(err))
    expect(api.updateJob).toHaveBeenCalledTimes(1)
    expect(api.fetchJobs).toHaveBeenCalledTimes(1)
  })

  it('approves several runs at once, and reads the jobs again after a refusal or no answer', async () => {
    const { RequestError } = await import('./use-mux-api')
    api.fetchJobs.mockResolvedValue(list([job('a'), job('b')]))
    const { result } = renderHook(() => useJobs())
    await act(() => reloadJobs())
    const jobs = [job('a'), job('b')]
    api.approveJobRuns.mockResolvedValueOnce([
      job('a', { updated: 'a-2' }),
      job('b', { updated: 'b-2' }),
    ])
    await act(() => approveRuns(jobs))
    expect(api.approveJobRuns).toHaveBeenCalledWith(jobs)
    expect(result.current.jobs.map((j) => j.updated)).toEqual(['a-2', 'b-2'])
    for (const [err, reads] of [
      [new RequestError(409, 'runs_refused', 'x'), 1],
      [new Error('timeout'), 1],
      [new RequestError(403, 'run_user_only', 'x'), 0],
    ] as const) {
      api.fetchJobs.mockClear()
      api.approveJobRuns.mockRejectedValueOnce(err)
      await act(() => expect(approveRuns(jobs)).rejects.toBe(err))
      expect(api.fetchJobs).toHaveBeenCalledTimes(reads)
    }
  })

  it('reads the jobs again when a run action got no answer, not when refused', async () => {
    const { RequestError } = await import('./use-mux-api')
    for (const [err, reads] of [
      [new Error('timeout'), 1],
      [new RequestError(502, 'machine_maybe_sent', 'x'), 1],
      [new RequestError(403, 'run_user_only', 'x'), 0],
    ] as const) {
      api.fetchJobs.mockClear()
      api.fetchJobs.mockResolvedValue(list([job('a')]))
      api.jobRunAction.mockRejectedValueOnce(err)
      await act(() => expect(runJob(job('a'), 'approve')).rejects.toBe(err))
      expect(api.fetchJobs).toHaveBeenCalledTimes(reads)
    }
  })

  it('follows the overview while read, and reads with it', async () => {
    api.fetchJobs.mockResolvedValue(list([job('a')]))
    const a = renderHook(() => useJobs())
    const b = renderHook(() => useJobs())
    expect(api.follow).toHaveBeenCalledTimes(1)
    expect(a.result.current.loaded).toBe(false)
    const read = api.follow.mock.calls[0][0] as (p: number) => Promise<void>
    await act(() => read(5000))
    expect(api.fetchJobs).toHaveBeenCalledTimes(1)
    expect(api.fetchAsks).toHaveBeenCalledTimes(1)
    expect(b.result.current).toMatchObject({
      jobs: [job('a')],
      loaded: true,
      canGrant: true,
      readOnly: false,
      error: false,
    })
    expect(b.result.current.clockOffset).toBeGreaterThan(4000)
    a.unmount()
    expect(api.stop).not.toHaveBeenCalled()
    b.unmount()
    expect(api.stop).toHaveBeenCalledTimes(1)
  })

  it('keeps the job fields the server takes', async () => {
    api.fetchJobs.mockResolvedValue(
      list([job('a')], { jobFields: ['priority', 'workspace'] }),
    )
    const { result } = renderHook(() => useJobs())
    expect(result.current.jobFields).toEqual([])
    await act(() => reloadJobs())
    expect(result.current.jobFields).toEqual(['priority', 'workspace'])
  })

  it('takes no offset from a server time it cannot read', async () => {
    api.fetchJobs.mockResolvedValue(list([], { serverNow: '' }))
    const { result } = renderHook(() => useJobs())
    await act(() => reloadJobs())
    expect(result.current.clockOffset).toBe(0)
  })

  it('keeps the keep time and job limit a read gave, none when missing', async () => {
    api.fetchJobs
      .mockResolvedValueOnce(list([]))
      .mockResolvedValueOnce(list([], { finishedKeepMs: 5000, jobsMax: 9 }))
      .mockRejectedValueOnce(new Error('down'))
    const { result } = renderHook(() => useJobs())
    await act(() => reloadJobs())
    expect(result.current).toMatchObject({
      finishedKeepMs: null,
      jobsMax: null,
    })
    await act(() => reloadJobs())
    expect(result.current).toMatchObject({ finishedKeepMs: 5000, jobsMax: 9 })
    await act(() => reloadJobs())
    expect(result.current).toMatchObject({
      finishedKeepMs: 5000,
      jobsMax: 9,
      error: true,
    })
  })

  it('keeps the last read through a failure, and hides on no ledger', async () => {
    api.fetchJobs
      .mockResolvedValueOnce(list([job('a')]))
      .mockRejectedValueOnce(new Error('down'))
      .mockRejectedValueOnce(refusal('jobs_unavailable', 503))
      .mockRejectedValueOnce(new RequestError(404, '', 'not found'))
    const { result } = renderHook(() => useJobs())
    await act(() => reloadJobs())
    await act(() => reloadJobs())
    expect(result.current).toMatchObject({
      jobs: [job('a')],
      error: true,
      unavailable: false,
    })
    await act(() => reloadJobs())
    expect(result.current.unavailable).toBe(true)
    await act(() => reloadJobs())
    expect(result.current.unavailable).toBe(true)
  })

  it('lands only the latest read', async () => {
    let first = (_v: unknown) => {}
    let fail = (_e: unknown) => {}
    api.fetchJobs
      .mockReturnValueOnce(new Promise((ok) => (first = ok)))
      .mockReturnValueOnce(new Promise((_ok, no) => (fail = no)))
      .mockResolvedValueOnce(list([job('new')]))
    const { result } = renderHook(() => useJobs())
    const a = reloadJobs()
    const b = reloadJobs()
    await act(() => reloadJobs())
    first(list([job('old')]))
    fail(new Error('late'))
    await act(() => Promise.all([a, b]))
    expect(result.current.jobs).toEqual([job('new')])
    expect(result.current.error).toBe(false)
  })

  it('shows what a write answered before the next read', async () => {
    api.fetchJobs.mockResolvedValue(list([job('a'), job('b')]))
    const { result } = renderHook(() => useJobs())
    await act(() => reloadJobs())

    api.createJob.mockResolvedValue(job('c'))
    await act(() => addJob({ title: 'c' }).then(() => {}))
    expect(api.createJob).toHaveBeenCalledWith({ title: 'c' })
    expect(result.current.jobs.map((j) => j.id)).toEqual(['a', 'b', 'c'])

    const changed = job('b', { state: 'review', updated: 'b-2' })
    api.updateJob.mockResolvedValue(changed)
    await act(() => changeJob(job('b'), { state: 'review' }).then(() => {}))
    expect(api.updateJob).toHaveBeenCalledWith('b', {
      state: 'review',
      updated: 'b-1',
    })
    expect(result.current.jobs[1]).toEqual(changed)

    api.createGrant.mockResolvedValue(job('a', { updated: 'a-2' }))
    await act(() => grantJob(job('a'), { kind: 'edit' }).then(() => {}))
    expect(api.createGrant).toHaveBeenCalledWith('a', { kind: 'edit' })
    api.revokeGrant.mockResolvedValue(job('a', { updated: 'a-3' }))
    await act(() => revokeJobGrant(job('a'), 'g1').then(() => {}))
    expect(api.revokeGrant).toHaveBeenCalledWith('a', 'g1')
    expect(result.current.jobs[0].updated).toBe('a-3')

    api.deleteJob.mockResolvedValue(undefined)
    await act(() => removeJob(changed))
    expect(api.deleteJob).toHaveBeenCalledWith('b', 'b-2')
    expect(result.current.jobs.map((j) => j.id)).toEqual(['a', 'c'])
  })

  it("attaches pull requests and runs a job's CI action, showing the answer", async () => {
    api.fetchJobs.mockResolvedValue(list([job('a')]))
    const { result } = renderHook(() => useJobs())
    await act(() => reloadJobs())

    api.updateJob.mockResolvedValue(job('a', { updated: 'a-2' }))
    await act(() => pinJobPRs(job('a'), [12], [3]).then(() => {}))
    expect(api.updateJob).toHaveBeenCalledWith('a', {
      addPrs: [12],
      removePrs: [3],
      updated: 'a-1',
    })
    expect(result.current.jobs[0].updated).toBe('a-2')

    const read = job('a', {
      updated: 'a-2',
      ciSummary: { worst: 'fail', count: 1, numbers: [12] },
    })
    api.jobCI.mockResolvedValue({ job: read, queued: true })
    let answer: { queued: boolean } | undefined
    await act(async () => {
      answer = await runJobCI(job('a'), 'send')
    })
    expect(api.jobCI).toHaveBeenCalledWith('a', 'send')
    expect(answer?.queued).toBe(true)
    expect(result.current.jobs[0].ciSummary?.worst).toBe('fail')

    // A refusal is thrown to the caller, the job read again first
    api.jobCI.mockRejectedValue(refusal('job_not_found', 404))
    await expect(runJobCI(job('a'), 'refresh')).rejects.toMatchObject({
      code: 'job_not_found',
    })
  })

  it('reads again after a job changed or went elsewhere, then throws', async () => {
    api.fetchJobs.mockResolvedValue(list([job('a', { updated: 'a-9' })]))
    const { result } = renderHook(() => useJobs())
    for (const code of [
      'job_conflict',
      'job_not_found',
      'run_changed',
      'grant_not_found',
    ]) {
      api.updateJob.mockRejectedValueOnce(refusal(code))
      await act(async () => {
        await expect(changeJob(job('a'), { title: 'x' })).rejects.toMatchObject(
          { code },
        )
      })
    }
    expect(api.fetchJobs).toHaveBeenCalledTimes(4)
    expect(result.current.jobs[0].updated).toBe('a-9')
    // Any other refusal reads nothing
    api.createJob.mockRejectedValueOnce(refusal('job_invalid', 400))
    await expect(addJob({ title: '' })).rejects.toMatchObject({
      code: 'job_invalid',
    })
    api.deleteJob.mockRejectedValueOnce(new Error('offline'))
    await expect(removeJob(job('a'))).rejects.toThrow('offline')
    expect(api.fetchJobs).toHaveBeenCalledTimes(4)
  })

  it('finds a job as the last read has it, else as given', async () => {
    api.fetchJobs.mockResolvedValue(list([job('a', { title: 'now' })]))
    const held = renderHook(() => useCurrentJob(job('a')))
    const gone = renderHook(() => useCurrentJob(job('z')))
    await act(() => reloadJobs())
    expect(held.result.current.title).toBe('now')
    expect(gone.result.current.title).toBe('z')
  })

  it('reads the asks with the jobs, a failure of theirs leaving the jobs be', async () => {
    api.fetchJobs.mockResolvedValue(list([job('a')]))
    api.fetchAsks
      .mockResolvedValueOnce(asks([ask('Q1')]))
      .mockRejectedValueOnce(new Error('down'))
      .mockResolvedValueOnce(
        asks([{ id: 'Q1', state: 'open', created: '' }], true),
      )
      .mockRejectedValueOnce(refusal('jobs_unavailable', 503))
    const { result } = renderHook(() => useJobs())
    await act(() => reloadJobs())
    expect(result.current).toMatchObject({
      asks: [ask('Q1')],
      asksReadOnly: false,
      asksCanReview: true,
      jobs: [job('a')],
    })
    // A failed read keeps the last asks, and never marks the jobs failed
    await act(() => reloadJobs())
    expect(result.current).toMatchObject({
      asks: [ask('Q1')],
      jobs: [job('a')],
      error: false,
    })
    await act(() => reloadJobs())
    expect(result.current.asksReadOnly).toBe(true)
    await act(() => reloadJobs())
    expect(result.current).toMatchObject({ asks: [], asksReadOnly: false })
  })

  it('tells a machine without the ledger from every other failure', async () => {
    setCurrentMachineForTest('0123456789abcdef')
    try {
      api.fetchAsks.mockResolvedValue(asks([]))
      api.fetchJobs
        .mockRejectedValueOnce(new RequestError(404, '', 'not found'))
        .mockRejectedValueOnce(refusal('machine_route_forbidden', 404))
        .mockRejectedValueOnce(refusal('jobs_unavailable', 503))
        .mockResolvedValueOnce(list([job('a')]))
        .mockRejectedValueOnce(refusal('machine_offline', 502))
        .mockRejectedValueOnce(new RequestError(404, '', 'not found'))
        .mockResolvedValueOnce(list([job('b')]))
      const { result } = renderHook(() => useJobs())
      await act(() => reloadJobs())
      expect(result.current).toMatchObject({
        outdated: true,
        unavailable: false,
      })
      await act(() => reloadJobs())
      expect(result.current).toMatchObject({
        outdated: false,
        unavailable: true,
      })
      await act(() => reloadJobs())
      expect(result.current).toMatchObject({
        outdated: false,
        unavailable: true,
      })
      await act(() => reloadJobs())
      // Offline: an error, the jobs read before kept
      await act(() => reloadJobs())
      expect(result.current).toMatchObject({
        jobs: [job('a')],
        error: true,
        outdated: false,
        unavailable: false,
      })
      await act(() => reloadJobs())
      expect(result.current.outdated).toBe(true)
      await act(() => reloadJobs())
      expect(result.current).toMatchObject({
        jobs: [job('b')],
        outdated: false,
      })
    } finally {
      setCurrentMachineForTest('')
    }
  })

  it('reads a 404 without a code on this server as no ledger', async () => {
    api.fetchAsks.mockResolvedValue(asks([]))
    api.fetchJobs.mockRejectedValueOnce(new RequestError(404, '', 'not found'))
    const { result } = renderHook(() => useJobs())
    await act(() => reloadJobs())
    expect(result.current).toMatchObject({ outdated: false, unavailable: true })
  })

  it('tells a machine without the asks, until it has them', async () => {
    setCurrentMachineForTest('0123456789abcdef')
    try {
      api.fetchJobs.mockResolvedValue(list([job('a')]))
      api.fetchAsks
        .mockRejectedValueOnce(new RequestError(404, '', 'not found'))
        .mockRejectedValueOnce(refusal('jobs_unavailable', 503))
        .mockResolvedValueOnce(asks([ask('Q1')]))
      const { result } = renderHook(() => useJobs())
      await act(() => reloadJobs())
      expect(result.current).toMatchObject({ asksOutdated: true, asks: [] })
      await act(() => reloadJobs())
      expect(result.current.asksOutdated).toBe(false)
      await act(() => reloadJobs())
      expect(result.current).toMatchObject({
        asksOutdated: false,
        asks: [ask('Q1')],
      })
    } finally {
      setCurrentMachineForTest('')
    }
  })

  it('has no asks on a server without them (404)', async () => {
    api.fetchJobs.mockResolvedValue(list([job('a')]))
    api.fetchAsks
      .mockResolvedValueOnce(asks([ask('Q1')]))
      .mockRejectedValueOnce(new RequestError(404, '', 'not found'))
    const { result } = renderHook(() => useJobs())
    await act(() => reloadJobs())
    await act(() => reloadJobs())
    expect(result.current).toMatchObject({
      asks: [],
      jobs: [job('a')],
      error: false,
      unavailable: false,
    })
  })

  it('answers an ask as read, showing it answered before the next read', async () => {
    api.fetchJobs.mockResolvedValue(list([]))
    api.fetchAsks.mockResolvedValue(asks([ask('Q1'), ask('Q2')]))
    const { result } = renderHook(() => useJobs())
    await act(() => reloadJobs())

    api.answerAsk.mockResolvedValueOnce({
      ask: ask('Q1', { state: 'answered', choice: 2, updated: 'Q1-2' }),
      queued: true,
      recorded: true,
    })
    let r: { queued: boolean } | undefined
    await act(async () => {
      r = await answerQuestion(ask('Q1'), { choice: 2 })
    })
    expect(api.answerAsk).toHaveBeenCalledWith('Q1', {
      choice: 2,
      updated: 'Q1-1',
    })
    expect(r?.queued).toBe(true)
    expect(result.current.asks.map((a) => [a.id, a.state])).toEqual([
      ['Q1', 'answered'],
      ['Q2', 'open'],
    ])

    // Sent but not recorded: the server still holds it open, it is not
    // offered again until a read says so
    api.answerAsk.mockResolvedValueOnce({
      ask: ask('Q2'),
      queued: false,
      recorded: false,
    })
    await act(() => answerQuestion(ask('Q2'), { text: 'yes' }).then(() => {}))
    expect(api.answerAsk).toHaveBeenLastCalledWith('Q2', {
      text: 'yes',
      updated: 'Q2-1',
    })
    expect(result.current.asks[1].state).toBe('answered')
  })

  it('reads the asks again after one changed or closed elsewhere, then throws', async () => {
    api.fetchJobs.mockResolvedValue(list([]))
    api.fetchAsks.mockResolvedValue(asks([ask('Q1', { updated: 'Q1-9' })]))
    const { result } = renderHook(() => useJobs())
    for (const code of ['ask_conflict', 'ask_closed', 'ask_not_found']) {
      api.answerAsk.mockRejectedValueOnce(refusal(code))
      await act(async () => {
        await expect(
          answerQuestion(ask('Q1'), { choice: 1 }),
        ).rejects.toMatchObject({ code })
      })
    }
    expect(api.fetchAsks).toHaveBeenCalledTimes(3)
    expect(api.fetchJobs).not.toHaveBeenCalled()
    expect(result.current.asks[0].updated).toBe('Q1-9')
    // Any other refusal reads nothing
    api.answerAsk.mockRejectedValueOnce(refusal('input_has_draft'))
    await expect(
      answerQuestion(ask('Q1'), { text: 'x' }),
    ).rejects.toMatchObject({ code: 'input_has_draft' })
    expect(api.fetchAsks).toHaveBeenCalledTimes(3)
  })

  it('lands only the latest read of the asks, keeping them on other refusals', async () => {
    api.fetchJobs.mockResolvedValue(list([]))
    let first = (_v: unknown) => {}
    let fail = (_e: unknown) => {}
    api.fetchAsks
      .mockReturnValueOnce(new Promise((ok) => (first = ok)))
      .mockReturnValueOnce(new Promise((_ok, no) => (fail = no)))
      .mockResolvedValueOnce(asks([ask('new')]))
      .mockRejectedValueOnce(refusal('busy', 500))
    const { result } = renderHook(() => useJobs())
    const a = reloadJobs()
    const b = reloadJobs()
    await act(() => reloadJobs())
    first(asks([ask('old')]))
    fail(new RequestError(404, '', 'not found'))
    await act(() => Promise.all([a, b]))
    expect(result.current.asks).toEqual([ask('new')])
    // A refusal that is not a missing ledger keeps the last asks read
    await act(() => reloadJobs())
    expect(result.current.asks).toEqual([ask('new')])
  })

  it('dismisses an ask as read, no longer open before the next read', async () => {
    api.fetchJobs.mockResolvedValue(list([]))
    api.fetchAsks.mockResolvedValue(asks([ask('Q1'), ask('Q2')]))
    const { result } = renderHook(() => useJobs())
    const open = renderHook(() => useOpenAsks())
    await act(() => reloadJobs())
    expect(open.result.current.open).toHaveLength(2)
    api.dismissAsk.mockResolvedValueOnce({
      ask: ask('Q1', {
        state: 'dismissed',
        answeredBy: 'pwa',
        updated: 'Q1-2',
      }),
    })
    await act(() => dismissQuestion(ask('Q1')))
    expect(api.dismissAsk).toHaveBeenCalledWith('Q1', 'Q1-1')
    expect(result.current.asks.map((a) => [a.id, a.state])).toEqual([
      ['Q1', 'dismissed'],
      ['Q2', 'open'],
    ])
    expect(result.current.asks[0].updated).toBe('Q1-2')
    expect(open.result.current.open).toHaveLength(1)
    // No ask in the answer, or another one: shown dismissed all the same
    const bare = ask('Q2', { updated: undefined })
    api.dismissAsk.mockResolvedValueOnce({ ask: ask('Q9') })
    await act(() => dismissQuestion(bare))
    expect(api.dismissAsk).toHaveBeenLastCalledWith('Q2', '')
    expect(result.current.asks[1]).toEqual({ ...bare, state: 'dismissed' })
    expect(open.result.current.open).toHaveLength(0)
  })

  it('reads the asks again after a dismissal refused as stale, then throws', async () => {
    api.fetchJobs.mockResolvedValue(list([]))
    api.fetchAsks.mockResolvedValue(asks([ask('Q1', { updated: 'Q1-9' })]))
    renderHook(() => useJobs())
    for (const code of ['ask_conflict', 'ask_closed', 'ask_not_found']) {
      api.dismissAsk.mockRejectedValueOnce(refusal(code))
      await act(async () => {
        await expect(dismissQuestion(ask('Q1'))).rejects.toMatchObject({
          code,
        })
      })
    }
    expect(api.fetchAsks).toHaveBeenCalledTimes(3)
    api.dismissAsk.mockRejectedValueOnce(refusal('ask_busy'))
    await expect(dismissQuestion(ask('Q1'))).rejects.toMatchObject({
      code: 'ask_busy',
    })
    expect(api.fetchAsks).toHaveBeenCalledTimes(3)
  })

  it('shows an ask answered whatever the server answered with', async () => {
    api.fetchJobs.mockResolvedValue(list([]))
    const bare = ask('Q1', { updated: undefined })
    api.fetchAsks.mockResolvedValue(asks([bare]))
    const { result } = renderHook(() => useJobs())
    await act(() => reloadJobs())
    // No ask in the answer: an ask with no version read sends an empty one
    api.answerAsk.mockResolvedValueOnce({ queued: false, recorded: true })
    await act(() => answerQuestion(bare, { choice: 1 }).then(() => {}))
    expect(api.answerAsk).toHaveBeenCalledWith('Q1', {
      choice: 1,
      updated: '',
    })
    expect(result.current.asks[0]).toEqual({ ...bare, state: 'answered' })
    // Another ask in the answer is not taken for this one
    api.answerAsk.mockResolvedValueOnce({
      ask: ask('Q9', { state: 'answered' }),
      queued: false,
      recorded: true,
    })
    await act(() => answerQuestion(bare, { choice: 2 }).then(() => {}))
    expect(result.current.asks).toEqual([{ ...bare, state: 'answered' }])
  })
})

describe('useOpenAsks', () => {
  let hidden = false
  beforeEach(() => {
    vi.useFakeTimers()
    resetJobs()
    for (const fn of Object.values(api)) fn.mockReset()
    hidden = false
    vi.spyOn(document, 'hidden', 'get').mockImplementation(() => hidden)
  })
  afterEach(() => {
    resetJobs()
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  const flush = () => act(() => vi.advanceTimersByTimeAsync(0))

  it('reads the asks on its own every period, the open ones only', async () => {
    api.fetchAsks.mockResolvedValue(
      asks([ask('Q1'), ask('Q2', { state: 'answered' })]),
    )
    const { result, unmount } = renderHook(() => useOpenAsks())
    await flush()
    expect(api.fetchAsks).toHaveBeenCalledTimes(1)
    expect(result.current).toEqual({
      open: [ask('Q1')],
      answered: [ask('Q2', { state: 'answered' })],
      readOnly: false,
      canReview: true,
    })
    // Never the ledger, nor the overview
    expect(api.fetchJobs).not.toHaveBeenCalled()
    expect(api.follow).not.toHaveBeenCalled()

    api.fetchAsks.mockResolvedValue(asks([ask('Q3')], true, false))
    await act(() => vi.advanceTimersByTimeAsync(5000))
    expect(api.fetchAsks).toHaveBeenCalledTimes(2)
    expect(result.current).toEqual({
      open: [ask('Q3')],
      answered: [],
      readOnly: true,
      canReview: false,
    })

    unmount()
    await act(() => vi.advanceTimersByTimeAsync(20_000))
    expect(api.fetchAsks).toHaveBeenCalledTimes(2)
  })

  it('keeps the same list until the asks change', async () => {
    api.fetchAsks.mockResolvedValue(asks([ask('Q1')]))
    const { result } = renderHook(() => useOpenAsks())
    await flush()
    const first = result.current
    // A write of a job changes the store, not the asks
    api.createJob.mockResolvedValue(job('a'))
    await act(() => addJob({ title: 'a' }).then(() => {}))
    expect(result.current).toBe(first)
  })

  it('skips a read the overview made in the period, and reads nothing hidden', async () => {
    api.fetchAsks.mockResolvedValue(asks([ask('Q1')]))
    api.fetchJobs.mockResolvedValue(list([]))
    renderHook(() => useOpenAsks())
    await flush()
    expect(api.fetchAsks).toHaveBeenCalledTimes(1)
    // The overview read them 2 s later: the poll at 5 s has nothing to do
    await act(() => vi.advanceTimersByTimeAsync(2000))
    await act(() => reloadJobs())
    expect(api.fetchAsks).toHaveBeenCalledTimes(2)
    await act(() => vi.advanceTimersByTimeAsync(3000))
    expect(api.fetchAsks).toHaveBeenCalledTimes(2)

    hidden = true
    await act(() => vi.advanceTimersByTimeAsync(20_000))
    expect(api.fetchAsks).toHaveBeenCalledTimes(2)
    // Shown again: read at once
    hidden = false
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'))
      await vi.advanceTimersByTimeAsync(0)
    })
    expect(api.fetchAsks).toHaveBeenCalledTimes(3)
  })

  it('reads a minute apart from a server without asks, until it has them', async () => {
    api.fetchAsks.mockRejectedValue(new RequestError(404, '', 'not found'))
    const { result } = renderHook(() => useOpenAsks())
    await flush()
    expect(result.current.open).toEqual([])
    await act(() => vi.advanceTimersByTimeAsync(30_000))
    expect(api.fetchAsks).toHaveBeenCalledTimes(1)
    api.fetchAsks.mockResolvedValue(asks([ask('Q1')]))
    await act(() => vi.advanceTimersByTimeAsync(30_000))
    expect(api.fetchAsks).toHaveBeenCalledTimes(2)
    expect(result.current.open).toEqual([ask('Q1')])
    await act(() => vi.advanceTimersByTimeAsync(5000))
    expect(api.fetchAsks).toHaveBeenCalledTimes(3)
  })

  it('polls once for every reader, and stops with the last, even mid-read', async () => {
    let answer: (v: unknown) => void = () => {}
    api.fetchAsks.mockImplementation(() => new Promise((r) => (answer = r)))
    const first = renderHook(() => useOpenAsks())
    const second = renderHook(() => useOpenAsks())
    expect(api.fetchAsks).toHaveBeenCalledTimes(1)
    // One reader left: the poll goes on
    first.unmount()
    // A hidden page told it was hidden reads nothing
    hidden = true
    document.dispatchEvent(new Event('visibilitychange'))
    hidden = false
    // The last one leaves while the read is under way: none follows it
    second.unmount()
    await act(async () => {
      answer(asks([ask('Q1')]))
      await vi.advanceTimersByTimeAsync(0)
    })
    await act(() => vi.advanceTimersByTimeAsync(20_000))
    expect(api.fetchAsks).toHaveBeenCalledTimes(1)
  })

  it("leaves out a hidden workspace's asks, reading the jobs to know them", async () => {
    api.fetchAsks.mockResolvedValue(
      asks([ask('Q1', { job: 'a' }), ask('Q2', { job: 'b' }), ask('Q3')]),
    )
    api.fetchJobs.mockResolvedValue(
      list([job('a', { workspace: 'w2' }), job('b', { workspace: 'w1' })]),
    )
    const hide = new Set(['w2'])
    const { result, unmount } = renderHook(() => useOpenAsks(hide))
    await flush()
    expect(api.fetchJobs).toHaveBeenCalledTimes(1)
    expect(result.current.open.map((a) => a.id)).toEqual(['Q2', 'Q3'])
    // Every period, with the asks
    await act(() => vi.advanceTimersByTimeAsync(5000))
    expect(api.fetchJobs).toHaveBeenCalledTimes(2)
    // Not while the overview reads them itself
    renderHook(() => useJobs())
    await act(() => vi.advanceTimersByTimeAsync(5000))
    expect(api.fetchJobs).toHaveBeenCalledTimes(2)
    unmount()
  })

  it("leaves out a hidden workspace's answers on their way, reading the jobs for them", async () => {
    api.fetchAsks.mockResolvedValue(
      asks([
        ask('Q1', { job: 'a', state: 'answered', delivery: 'pending' }),
        ask('Q2', { job: 'b', state: 'answered', delivery: 'undeliverable' }),
      ]),
    )
    api.fetchJobs.mockResolvedValue(
      list([job('a', { workspace: 'w2' }), job('b', { workspace: 'w1' })]),
    )
    const hide = new Set(['w2'])
    const { result, unmount } = renderHook(() => useOpenAsks(hide))
    await flush()
    expect(api.fetchJobs).toHaveBeenCalledTimes(1)
    expect(result.current.answered.map((a) => a.id)).toEqual(['Q2'])
    unmount()
  })

  it('reads no jobs while nothing is hidden, or no open ask is about a job', async () => {
    api.fetchAsks.mockResolvedValue(
      asks([ask('Q1'), ask('Q2', { job: 'a', state: 'answered' })]),
    )
    api.fetchJobs.mockResolvedValue(list([]))
    const shown = renderHook(() => useOpenAsks(new Set()))
    await flush()
    shown.unmount()
    const hide = new Set(['w2'])
    const hiding = renderHook(() => useOpenAsks(hide))
    await act(() => vi.advanceTimersByTimeAsync(5000))
    expect(api.fetchAsks).toHaveBeenCalledTimes(2)
    expect(hiding.result.current.open.map((a) => a.id)).toEqual(['Q1'])
    hiding.unmount()
    // Gone with its reader: an ask about a job reads none
    api.fetchAsks.mockResolvedValue(asks([ask('Q3', { job: 'a' })]))
    renderHook(() => useOpenAsks())
    await act(() => vi.advanceTimersByTimeAsync(5000))
    expect(api.fetchJobs).not.toHaveBeenCalled()
  })

  it('leaves the overview to start its own follow', async () => {
    api.fetchAsks.mockResolvedValue(asks([]))
    renderHook(() => useOpenAsks())
    await flush()
    renderHook(() => useJobs())
    expect(api.follow).toHaveBeenCalledTimes(1)
  })
})

describe('useOrchestrators', () => {
  let hidden = false
  beforeEach(() => {
    vi.useFakeTimers()
    resetJobs()
    for (const fn of Object.values(api)) fn.mockReset()
    hidden = false
    vi.spyOn(document, 'hidden', 'get').mockImplementation(() => hidden)
  })
  afterEach(() => {
    resetJobs()
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  const flush = () => act(() => vi.advanceTimersByTimeAsync(0))
  const owner = (paneId: string) => ({
    role: 'started' as const,
    status: 'running' as const,
    paneId,
  })

  it('maps the panes that own a job or an open ask, the jobs read every 15 s', async () => {
    api.fetchAsks.mockResolvedValue(
      asks([ask('Q1', { live: { status: 'running', paneId: '%2' } })]),
    )
    api.fetchJobs.mockResolvedValue(
      list([job('a', { owners: [owner('%1')] })], {
        remoteOwned: [
          {
            machine: 'm',
            machineLabel: 'Pi',
            job: '0123456789abcdef',
            owner: owner('%1'),
          },
        ],
      }),
    )
    const { result, unmount } = renderHook(() => useOrchestrators())
    await flush()
    expect(api.fetchJobs).toHaveBeenCalledTimes(1)
    expect(result.current.get('%1')).toEqual({
      jobs: ['a'],
      asks: [],
      remote: 1,
    })
    expect(result.current.get('%2')).toEqual({
      jobs: [],
      asks: ['Q1'],
      remote: 0,
    })
    // The asks every 5 s, the jobs every third of those
    await act(() => vi.advanceTimersByTimeAsync(10_000))
    expect(api.fetchAsks).toHaveBeenCalledTimes(3)
    expect(api.fetchJobs).toHaveBeenCalledTimes(1)
    await act(() => vi.advanceTimersByTimeAsync(5000))
    expect(api.fetchJobs).toHaveBeenCalledTimes(2)
    unmount()
    // No reader left: no read
    renderHook(() => useOpenAsks())
    await act(() => vi.advanceTimersByTimeAsync(30_000))
    expect(api.fetchJobs).toHaveBeenCalledTimes(2)
  })

  it('reads the jobs at once for a reader that comes after the asks poll began', async () => {
    api.fetchAsks.mockResolvedValue(asks([]))
    api.fetchJobs.mockResolvedValue(list([]))
    renderHook(() => useOpenAsks())
    await flush()
    expect(api.fetchJobs).not.toHaveBeenCalled()
    renderHook(() => useOrchestrators())
    await flush()
    expect(api.fetchJobs).toHaveBeenCalledTimes(1)
  })

  it('reads no extra jobs while the overview polls, nor while hidden', async () => {
    api.fetchAsks.mockResolvedValue(asks([]))
    api.fetchJobs.mockResolvedValue(list([]))
    renderHook(() => useJobs())
    renderHook(() => useOrchestrators())
    await flush()
    await act(() => vi.advanceTimersByTimeAsync(30_000))
    expect(api.fetchJobs).not.toHaveBeenCalled()

    resetJobs()
    api.fetchJobs.mockClear()
    hidden = true
    renderHook(() => useOrchestrators())
    await act(() => vi.advanceTimersByTimeAsync(30_000))
    expect(api.fetchJobs).not.toHaveBeenCalled()
  })

  it('is empty on a view-only device, which reads no jobs for it', async () => {
    api.fetchAsks.mockResolvedValue(
      asks([ask('Q1', { live: { status: 'running', paneId: '%2' } })], true),
    )
    api.fetchJobs.mockResolvedValue(list([]))
    const { result } = renderHook(() => useOrchestrators())
    await flush()
    await act(() => vi.advanceTimersByTimeAsync(30_000))
    expect(result.current.size).toBe(0)
    expect(api.fetchJobs).not.toHaveBeenCalled()
  })
})

describe('jobs left out of a read', () => {
  beforeEach(() => {
    resetJobs()
    for (const fn of Object.values(api)) fn.mockReset()
    api.fetchAsks.mockResolvedValue(asks([]))
  })
  afterEach(() => {
    setCurrentMachineForTest('')
    resetJobs()
  })

  const full = (id: string, updated: string) =>
    job(id, {
      updated,
      prompt: `do ${id}`,
      note: `note ${id}`,
      events: [{ at: 't', kind: 'created', text: id }],
    })
  // The server leaves prompt and note out, events stay (a new one may have
  // come without updated moving)
  const kept = (id: string, updated: string) =>
    job(id, {
      updated,
      kept: true,
      title: `${id} now`,
      events: [{ at: 't2', kind: 'ci', text: `${id} checks` }],
    })

  it('sends back the mark and fills each job left out from the last read', async () => {
    api.fetchJobs.mockResolvedValueOnce(
      list([full('a', 'a1'), full('b', 'b1')], { keptThrough: 'm1' }),
    )
    await act(() => reloadJobs())
    api.fetchJobs.mockResolvedValueOnce(
      list([kept('a', 'a1'), full('b', 'b2')], { keptThrough: 'm2' }),
    )
    await act(() => reloadJobs())
    expect(api.fetchJobs.mock.calls).toEqual([[], ['m1']])
    const { result } = renderHook(() => useJobs())
    const a = result.current.jobs.find((j) => j.id === 'a')!
    expect(a).toEqual({
      ...full('a', 'a1'),
      title: 'a now',
      events: [{ at: 't2', kind: 'ci', text: 'a checks' }],
    })
    expect(a).not.toHaveProperty('kept')
    // The filled job is kept for the read after
    api.fetchJobs.mockResolvedValueOnce(
      list([kept('a', 'a1'), kept('b', 'b2')], { keptThrough: 'm2' }),
    )
    await act(() => reloadJobs())
    expect(api.fetchJobs).toHaveBeenLastCalledWith('m2')
    expect(
      renderHook(() => useJobs()).result.current.jobs.map((j) => j.prompt),
    ).toEqual(['do a', 'do b'])
  })

  it('reads everything again when a job left out was not read whole', async () => {
    api.fetchJobs.mockResolvedValueOnce(
      list([full('a', 'a1')], { keptThrough: 'm1' }),
    )
    await act(() => reloadJobs())
    api.fetchJobs
      .mockResolvedValueOnce(list([kept('a', 'a0')], { keptThrough: 'm2' }))
      .mockResolvedValueOnce(list([full('a', 'a2')], { keptThrough: 'm2' }))
    await act(() => reloadJobs())
    expect(api.fetchJobs.mock.calls).toEqual([[], ['m1'], []])
    expect(renderHook(() => useJobs()).result.current.jobs).toEqual([
      full('a', 'a2'),
    ])
  })

  it('sends no mark to another machine, nor after a server that gives none', async () => {
    api.fetchJobs.mockResolvedValueOnce(
      list([full('a', 'a1')], { keptThrough: 'm1' }),
    )
    await act(() => reloadJobs())
    setCurrentMachineForTest('0123456789abcdef')
    api.fetchJobs.mockResolvedValueOnce(list([full('x', 'x1')]))
    await act(() => reloadJobs())
    api.fetchJobs.mockResolvedValueOnce(list([full('x', 'x1')]))
    await act(() => reloadJobs())
    expect(api.fetchJobs.mock.calls).toEqual([[], [], []])
  })

  const unchanged = (hash: string, over = {}) => ({
    ...list([]),
    listHash: hash,
    unchanged: true,
    ...over,
  })

  it('sends back the hash and keeps the jobs held while the list is unchanged', async () => {
    api.fetchJobs.mockResolvedValueOnce(
      list([full('a', 'a1')], { keptThrough: 'm1', listHash: 'h1' }),
    )
    const { result } = renderHook(() => useJobs())
    await act(() => reloadJobs())
    const held = result.current.jobs
    api.fetchJobs.mockRejectedValueOnce(new Error('offline'))
    await act(() => reloadJobs())
    expect(result.current.error).toBe(true)
    api.fetchJobs.mockResolvedValueOnce(unchanged('h1', { serverNow: '' }))
    await act(() => reloadJobs())
    expect(api.fetchJobs.mock.calls).toEqual([[], ['m1', 'h1'], ['m1', 'h1']])
    expect(result.current.jobs).toBe(held)
    expect(result.current.error).toBe(false)
    expect(result.current.clockOffset).toBe(0)
    expect(result.current.canGrant).toBe(true)
    // The clock still comes from an unchanged list
    api.fetchJobs.mockResolvedValueOnce(unchanged('h1'))
    await act(() => reloadJobs())
    expect(result.current.clockOffset).toBeGreaterThan(4000)
    expect(result.current.jobs).toBe(held)
  })

  it('sends a hash without a mark (a view-only read)', async () => {
    api.fetchJobs.mockResolvedValueOnce(list([job('a')], { listHash: 'h1' }))
    await act(() => reloadJobs())
    api.fetchJobs.mockResolvedValueOnce(unchanged('h1'))
    await act(() => reloadJobs())
    expect(api.fetchJobs.mock.calls).toEqual([[], ['', 'h1']])
    expect(
      renderHook(() => useJobs()).result.current.jobs.map((j) => j.id),
    ).toEqual(['a'])
  })

  it('sends no hash after a write changed the jobs held', async () => {
    api.fetchJobs.mockResolvedValue(
      list([full('a', 'a1'), full('b', 'b1')], {
        keptThrough: 'm1',
        listHash: 'h1',
      }),
    )
    await act(() => reloadJobs())
    api.updateJob.mockResolvedValue(full('a', 'a2'))
    await act(() => changeJob(full('a', 'a1'), { title: 'x' }).then(() => {}))
    await act(() => reloadJobs())
    api.deleteJob.mockResolvedValue(undefined)
    await act(() => removeJob(full('b', 'b1')))
    await act(() => reloadJobs())
    expect(api.fetchJobs.mock.calls).toEqual([[], ['m1'], ['m1']])
  })

  it('reads the whole list when an unchanged answer has no list behind it', async () => {
    api.fetchJobs
      .mockResolvedValueOnce(unchanged('h0'))
      .mockResolvedValueOnce(list([job('a')], { listHash: 'h1' }))
    await act(() => reloadJobs())
    expect(api.fetchJobs.mock.calls).toEqual([[], []])
    expect(
      renderHook(() => useJobs()).result.current.jobs.map((j) => j.id),
    ).toEqual(['a'])
  })

  it('fills only the jobs marked as left out', () => {
    const before = new Map([['a', full('a', 'a1')]])
    expect(fillKept([full('b', 'b1')], before)).toEqual([full('b', 'b1')])
    expect(fillKept([kept('a', 'a1')], new Map())).toBeNull()
  })
})
