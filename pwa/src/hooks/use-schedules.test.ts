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
  trailOverview: (read: () => Promise<void>) => {
    api.follow(read)
    void read()
    return api.stop
  },
}))

import { setCurrentMachineForTest } from '../utils/api-base'
import { UnansweredSave } from '../utils/settled-save'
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

const NEW = { id: 'a1', again: false }

const coded = (code: string, status = 409) =>
  new RequestError(status, code, 'x')

beforeEach(() => {
  resetSchedules()
  for (const fn of Object.values(api)) fn.mockReset()
  api.fetchSchedules.mockResolvedValue(LIST)
  api.reloadJobs.mockResolvedValue(undefined)
})

afterEach(() => {
  setCurrentMachineForTest('')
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

  it.each([coded('machine_forbidden', 403), new RequestError(404, '', 'x')])(
    'knows a machine too old for them by its refusal (%s)',
    async (err) => {
      setCurrentMachineForTest('0123456789abcdef')
      api.fetchSchedules.mockRejectedValueOnce(err)
      const { result } = renderHook(() => useSchedules())
      await waitFor(() => expect(result.current.outdated).toBe(true))
      expect(result.current.unavailable).toBe(false)
      // Updated since
      await act(() => reloadSchedules())
      expect(result.current.outdated).toBe(false)
    },
  )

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
    await act(() => saveSchedule(input, NEW))
    expect(api.createSchedule).toHaveBeenCalledWith({ ...input, id: 'a1' })
    expect(result.current.schedules.map((s) => s.id)).toEqual(['s1', 's2'])
    expect(result.current.proposals).toEqual([PROPOSAL])

    api.createSchedule.mockResolvedValue({ ...made, id: 's3' })
    await act(() => saveSchedule(input, { ...NEW, proposal: 'p1' }))
    expect(api.createSchedule).toHaveBeenLastCalledWith({
      ...input,
      id: 'a1',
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

  it('never puts a late answer over a schedule removed or changed since', async () => {
    const { result } = await read()
    const at = (id: string, updated: string) => ({ ...SCHEDULE, id, updated })
    const gone = at('s8', '2026-12-20T16:15:01.1Z')
    const kept = at('s9', '2026-12-20T16:15:01.1Z')
    const answers: ((s: Schedule) => void)[] = []
    api.createSchedule.mockImplementation(
      () =>
        new Promise((r) => {
          answers.push(r)
        }),
    )
    const saving = [gone, kept].map((s) =>
      saveSchedule(scheduleInput(SCHEDULE), { id: s.id, again: false }),
    )
    // A read shows both before their creates are answered
    api.fetchSchedules.mockResolvedValue({
      ...LIST,
      schedules: [SCHEDULE, gone, kept],
    })
    await act(async () => {
      await reloadSchedules()
    })
    api.deleteSchedule.mockResolvedValue(undefined)
    await act(() => removeSchedule(gone))
    const off = { ...at('s9', '2026-12-20T16:15:02Z'), enabled: false }
    api.updateSchedule.mockResolvedValue(off)
    await act(() => enableSchedule(kept, false))
    await act(async () => {
      answers[0](gone)
      answers[1](kept)
      await Promise.all(saving)
    })
    expect(result.current.schedules).toEqual([SCHEDULE, off])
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
    await expect(
      saveSchedule(scheduleInput(SCHEDULE), NEW),
    ).rejects.toMatchObject({
      code: 'run_user_only',
    })
    api.deleteSchedule.mockRejectedValue(coded('view_only', 403))
    await expect(removeSchedule(SCHEDULE)).rejects.toMatchObject({
      code: 'view_only',
    })
    expect(api.fetchSchedules).toHaveBeenCalledTimes(1)
  })

  it('reads again after a removal without an answer', async () => {
    const { result } = await read()
    api.deleteSchedule.mockRejectedValue(new Error('offline'))
    api.fetchSchedules.mockResolvedValue({ ...LIST, schedules: [] })
    await act(async () => {
      await expect(removeSchedule(SCHEDULE)).rejects.toThrow('offline')
    })
    expect(result.current.schedules).toEqual([])
  })

  it('refreshes what it holds when the one to change is gone', async () => {
    await read()
    api.updateSchedule.mockRejectedValue(coded('schedule_not_found', 404))
    await expect(
      saveSchedule(scheduleInput(SCHEDULE), SCHEDULE),
    ).rejects.toMatchObject({
      code: 'schedule_not_found',
    })
    expect(api.fetchSchedules).toHaveBeenCalledTimes(2)
  })

  describe('without an answer', () => {
    const made = { ...SCHEDULE, id: 'a1', updated: 'u5' }
    const holding = (...schedules: unknown[]) =>
      api.fetchSchedules.mockResolvedValue({ ...LIST, schedules })

    it.each([
      new DOMException('timed out', 'TimeoutError'),
      new TypeError('Failed to fetch'),
      coded('machine_maybe_sent', 502),
    ])('takes a create as saved once the list has its id (%s)', async (err) => {
      const { result } = await read()
      api.createSchedule.mockRejectedValue(err)
      // Whatever the server made of the draft: only this try can have made it
      holding(SCHEDULE, { ...made, title: 'As kept' })
      let got: unknown
      await act(async () => {
        got = await saveSchedule(scheduleInput(SCHEDULE), NEW)
      })
      expect(got).toMatchObject({ id: 'a1' })
      expect(result.current.schedules).toHaveLength(2)
      expect(api.createSchedule).toHaveBeenCalledTimes(1)
    })

    it('says whether the list could be read when the create is not known', async () => {
      await read()
      api.createSchedule.mockRejectedValue(new Error('offline'))
      const save = () => saveSchedule(scheduleInput(SCHEDULE), NEW)
      await expect(save()).rejects.toEqual(new UnansweredSave(true))
      await expect(save()).rejects.toMatchObject({ listRead: true })
      api.fetchSchedules.mockRejectedValue(new Error('offline'))
      await expect(save()).rejects.toMatchObject({ listRead: false })
    })

    it('sends the same id again, and takes what an earlier try saved', async () => {
      await read()
      const twice = { id: 'a1', again: true }
      // Refused for another reason since, but there already
      api.createSchedule.mockRejectedValue(coded('schedule_no_repo', 400))
      holding(made)
      await act(() => saveSchedule(scheduleInput(SCHEDULE), twice))
      expect(api.createSchedule.mock.lastCall?.[0]).toMatchObject({ id: 'a1' })
      // With another draft: told as changed, never made twice
      const other = { ...scheduleInput(SCHEDULE), title: 'Else' }
      await expect(saveSchedule(other, twice)).rejects.toMatchObject({
        code: 'schedule_changed',
      })
      // Not there: the refusal as it is
      holding()
      await expect(saveSchedule(other, twice)).rejects.toMatchObject({
        code: 'schedule_no_repo',
      })
    })

    it('compares a change with what is there', async () => {
      await read()
      const input = { ...scheduleInput(SCHEDULE), title: 'Else' }
      const now = { ...SCHEDULE, title: 'Else', updated: 'u2' }
      api.updateSchedule.mockRejectedValue(new Error('offline'))
      holding(now)
      expect(await saveSchedule(input, SCHEDULE)).toEqual(now)
      // Sent again as it was read: refused, and there already
      api.updateSchedule.mockRejectedValue(coded('schedule_changed'))
      expect(await saveSchedule(input, SCHEDULE)).toEqual(now)
      // Another workspace's repository, or another change
      const elsewhere = { ...input, workspace: '$9' }
      await expect(saveSchedule(elsewhere, SCHEDULE)).rejects.toMatchObject({
        code: 'schedule_changed',
      })
      api.updateSchedule.mockRejectedValue(new Error('offline'))
      holding({ ...now, prompt: 'Not mine' })
      await expect(saveSchedule(input, SCHEDULE)).rejects.toMatchObject({
        code: 'schedule_changed',
      })
      // Still as it was read
      holding(SCHEDULE)
      await expect(saveSchedule(input, SCHEDULE)).rejects.toBeInstanceOf(
        UnansweredSave,
      )
    })

    it('takes a save from another workspace of the repository, its title in one line', async () => {
      await read()
      const input = {
        ...scheduleInput(SCHEDULE),
        title: 'Two  words',
        workspace: '$2',
      }
      const now = {
        ...SCHEDULE,
        title: 'Two words',
        workspace: '$1',
        workspaces: ['$1', '$2'],
        updated: 'u2',
      }
      api.updateSchedule.mockRejectedValue(new Error('offline'))
      holding(now)
      expect(await saveSchedule(input, SCHEDULE)).toEqual(now)
    })

    it('takes a field left out as its default', async () => {
      await read()
      const { enabled: _, ...input } = scheduleInput(SCHEDULE)
      input.run = { kind: 'claude' }
      api.updateSchedule.mockRejectedValue(new Error('offline'))
      const now = {
        ...SCHEDULE,
        run: { kind: 'claude', mode: 'default' },
        updated: 'u2',
      }
      holding(now)
      expect(await saveSchedule(input, SCHEDULE)).toEqual(now)
      holding({ ...now, enabled: false })
      await expect(saveSchedule(input, SCHEDULE)).rejects.toBeInstanceOf(
        RequestError,
      )
    })
  })
})
