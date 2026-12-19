import { act, renderHook, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Schedule, ScheduleList, ScheduleProposal } from './use-mux-api'

const api = vi.hoisted(() => ({
  fetchSchedules: vi.fn(),
  createSchedule: vi.fn(),
  updateSchedule: vi.fn(),
  deleteSchedule: vi.fn(),
  scheduleMissedAction: vi.fn(),
  dismissScheduleProposal: vi.fn(),
  reloadJobs: vi.fn(),
  follow: vi.fn(),
  stop: vi.fn(),
}))
vi.mock('./use-mux-api', async (orig) => ({
  ...(await orig<typeof import('./use-mux-api')>()),
  fetchSchedules: () => api.fetchSchedules(),
  createSchedule: (i: unknown) => api.createSchedule(i),
  updateSchedule: (id: string, i: unknown) => api.updateSchedule(id, i),
  deleteSchedule: (id: string, u: string) => api.deleteSchedule(id, u),
  scheduleMissedAction: (id: string, a: string, seen: unknown) =>
    api.scheduleMissedAction(id, a, seen),
  dismissScheduleProposal: (id: string) => api.dismissScheduleProposal(id),
}))
vi.mock('./use-jobs', () => ({ reloadJobs: () => api.reloadJobs() }))
vi.mock('./use-agent-overview', () => ({
  followOverview: (read: () => Promise<void>) => {
    api.follow(read)
    return api.stop
  },
}))

import { RequestError } from './use-mux-api'
import {
  dismissProposal,
  enableSchedule,
  reloadSchedules,
  removeSchedule,
  resetSchedules,
  SCHEDULES_POLL,
  saveSchedule,
  scheduleById,
  scheduleInput,
  settleMissed,
  useSchedules,
} from './use-schedules'

const SCHEDULE: Schedule = {
  id: 's1',
  title: 'Nightly',
  cron: '0 2 * * *',
  timezone: 'UTC',
  repoLabel: 'api',
  workspace: '$1',
  prompt: 'Run the checks',
  run: { kind: 'claude', setup: 'full' },
  keep: 5,
  enabled: true,
  approved: true,
  jobs: [],
  updated: 'u1',
}

const PROPOSAL: ScheduleProposal = {
  id: 'p1',
  title: 'Weekly',
  cron: '0 9 * * 1',
  timezone: 'UTC',
  workspace: '$1',
  prompt: 'Sum up',
  run: { kind: 'codex' },
  created: 'c',
  expires: 'e',
}

const LIST: ScheduleList = {
  schedules: [SCHEDULE],
  proposals: [PROPOSAL],
  readOnly: false,
  canGrant: true,
}

const coded = (code: string, status = 409) =>
  new RequestError(status, code, 'x')

beforeEach(() => {
  resetSchedules()
  for (const fn of Object.values(api)) fn.mockReset()
  api.fetchSchedules.mockResolvedValue(LIST)
  api.reloadJobs.mockResolvedValue(undefined)
})

afterEach(() => {
  vi.useRealTimers()
})

describe('useSchedules', () => {
  it('reads at once, then with the overview every SCHEDULES_POLL', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    const { result, unmount } = renderHook(() => useSchedules())
    await waitFor(() => expect(result.current.loaded).toBe(true))
    expect(result.current).toMatchObject({
      schedules: [SCHEDULE],
      proposals: [PROPOSAL],
      canGrant: true,
      error: false,
      unavailable: false,
    })
    expect(api.fetchSchedules).toHaveBeenCalledTimes(1)
    const follow = api.follow.mock.calls[0][0] as () => Promise<void>
    // Too soon: no read
    await act(() => follow())
    expect(api.fetchSchedules).toHaveBeenCalledTimes(1)
    vi.setSystemTime(Date.now() + SCHEDULES_POLL)
    await act(() => follow())
    expect(api.fetchSchedules).toHaveBeenCalledTimes(2)
    // A second reader shares the copy
    const second = renderHook(() => useSchedules())
    expect(api.follow).toHaveBeenCalledTimes(1)
    second.unmount()
    expect(api.stop).not.toHaveBeenCalled()
    unmount()
    expect(api.stop).toHaveBeenCalled()
  })

  it.each([
    [new RequestError(404, '', 'x'), true],
    [new RequestError(403, 'view_only', 'x'), true],
    [coded('schedules_unavailable', 503), true],
    [new RequestError(500, '', 'x'), false],
    [new Error('offline'), false],
  ])('a failed read (%s) says unavailable: %s', async (err, unavailable) => {
    api.fetchSchedules.mockRejectedValue(err)
    const { result } = renderHook(() => useSchedules())
    await waitFor(() => expect(result.current.error).toBe(true))
    expect(result.current.unavailable).toBe(unavailable)
  })

  it('lets only the latest read land', async () => {
    let first: (l: ScheduleList) => void = () => {}
    api.fetchSchedules.mockReturnValueOnce(
      new Promise((r) => {
        first = r
      }),
    )
    const { result } = renderHook(() => useSchedules())
    await act(() => reloadSchedules())
    expect(result.current.schedules).toEqual([SCHEDULE])
    await act(async () => first({ ...LIST, schedules: [] }))
    expect(result.current.schedules).toEqual([SCHEDULE])
    // A late failure lands nowhere either
    let fail: (e: unknown) => void = () => {}
    api.fetchSchedules.mockReturnValueOnce(
      new Promise((_, r) => {
        fail = r
      }),
    )
    const late = reloadSchedules()
    await act(() => reloadSchedules())
    await act(async () => {
      fail(new Error('x'))
      await late
    })
    expect(result.current.error).toBe(false)
  })
})

describe('schedule writes', () => {
  const read = async () => {
    const hook = renderHook(() => useSchedules())
    await waitFor(() => expect(hook.result.current.loaded).toBe(true))
    return hook
  }

  it('adds a schedule, from a proposal too, and changes one', async () => {
    const { result } = await read()
    const input = scheduleInput(SCHEDULE)
    const made = { ...SCHEDULE, id: 's2' }
    api.createSchedule.mockResolvedValue(made)
    await act(() => saveSchedule(input))
    expect(api.createSchedule).toHaveBeenCalledWith(input)
    expect(result.current.schedules.map((s) => s.id)).toEqual(['s1', 's2'])
    expect(result.current.proposals).toEqual([PROPOSAL])

    api.createSchedule.mockResolvedValue({ ...made, id: 's3' })
    await act(() => saveSchedule(input, undefined, 'p1'))
    expect(api.createSchedule).toHaveBeenLastCalledWith({
      ...input,
      proposal: 'p1',
    })
    expect(result.current.proposals).toEqual([])

    const changed = { ...SCHEDULE, title: 'Nightly checks', updated: 'u2' }
    api.updateSchedule.mockResolvedValue(changed)
    await act(() =>
      saveSchedule({ ...input, title: 'Nightly checks' }, SCHEDULE),
    )
    expect(api.updateSchedule).toHaveBeenCalledWith('s1', {
      ...input,
      title: 'Nightly checks',
      updated: 'u1',
    })
    expect(result.current.schedules[0]).toEqual(changed)
  })

  it('turns a schedule off with every field as read', async () => {
    const { result } = await read()
    const closed = { ...SCHEDULE, workspace: undefined }
    api.updateSchedule.mockResolvedValue({ ...closed, enabled: false })
    await act(() => enableSchedule(closed, false))
    expect(api.updateSchedule).toHaveBeenCalledWith('s1', {
      title: 'Nightly',
      cron: '0 2 * * *',
      timezone: 'UTC',
      workspace: '',
      prompt: 'Run the checks',
      run: { kind: 'claude', setup: 'full' },
      keep: 5,
      enabled: false,
      updated: 'u1',
    })
    expect(result.current.schedules[0].enabled).toBe(false)
  })

  it('removes a schedule and dismisses a proposal', async () => {
    const { result } = await read()
    api.deleteSchedule.mockResolvedValue(undefined)
    await act(() => removeSchedule(SCHEDULE))
    expect(api.deleteSchedule).toHaveBeenCalledWith('s1', 'u1')
    expect(result.current.schedules).toEqual([])
    api.dismissScheduleProposal.mockResolvedValue(undefined)
    await act(() => dismissProposal(PROPOSAL))
    expect(api.dismissScheduleProposal).toHaveBeenCalledWith('p1')
    expect(result.current.proposals).toEqual([])
  })

  it('runs or skips a missed run, reading the jobs after a run', async () => {
    const { result } = await read()
    const missed = {
      ...SCHEDULE,
      missed: { at: 'a', count: 2, reason: 'late' as const },
    }
    api.scheduleMissedAction.mockResolvedValue({ schedule: SCHEDULE })
    await act(() => settleMissed(missed, 'skip'))
    expect(api.scheduleMissedAction).toHaveBeenCalledWith(
      's1',
      'skip',
      missed.missed,
    )
    expect(api.reloadJobs).not.toHaveBeenCalled()
    api.scheduleMissedAction.mockResolvedValue({
      schedule: { ...SCHEDULE, busy: true },
      job: 'j1',
    })
    await act(() => settleMissed(missed, 'run'))
    expect(api.reloadJobs).toHaveBeenCalled()
    expect(result.current.schedules[0].busy).toBe(true)
    expect(scheduleById('s1')?.busy).toBe(true)
    expect(scheduleById('nope')).toBeUndefined()
    // None shown: nothing is sent
    api.scheduleMissedAction.mockClear()
    await expect(settleMissed(SCHEDULE, 'skip')).rejects.toMatchObject({
      code: 'schedule_no_missed',
    })
    expect(api.scheduleMissedAction).not.toHaveBeenCalled()
  })

  it.each([
    'schedule_changed',
    'schedule_not_found',
    'schedule_no_missed',
    'schedule_run_pending',
    'proposal_gone',
  ])('reads again after %s and passes it on', async (code) => {
    await read()
    api.deleteSchedule.mockRejectedValue(coded(code))
    await expect(removeSchedule(SCHEDULE)).rejects.toMatchObject({ code })
    expect(api.fetchSchedules).toHaveBeenCalledTimes(2)
  })

  it('passes any other refusal on without reading again', async () => {
    await read()
    api.createSchedule.mockRejectedValue(coded('run_user_only', 403))
    await expect(saveSchedule(scheduleInput(SCHEDULE))).rejects.toMatchObject({
      code: 'run_user_only',
    })
    api.createSchedule.mockRejectedValue(new Error('offline'))
    await expect(saveSchedule(scheduleInput(SCHEDULE))).rejects.toThrow(
      'offline',
    )
    expect(api.fetchSchedules).toHaveBeenCalledTimes(1)
  })
})
