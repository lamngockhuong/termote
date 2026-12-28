import { afterEach, describe, expect, it, vi } from 'vitest'
import { setCurrentMachineForTest } from '../utils/api-base'
import {
  createSchedule,
  deleteSchedule,
  dismissScheduleProposal,
  fetchSchedules,
  previewSchedule,
  RequestError,
  type ScheduleInput,
  scheduleMissedAction,
  updateSchedule,
} from './use-mux-api'

interface Sent {
  url: string
  method: string
  type?: string | null
  body?: unknown
}

function mockFetch(body: unknown, status = 200) {
  const sent: Sent[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      sent.push({
        url: String(input),
        method: init?.method ?? 'GET',
        type: new Headers(init?.headers).get('Content-Type'),
        body: init?.body ? JSON.parse(String(init.body)) : undefined,
      })
      return new Response(JSON.stringify(body), { status })
    }),
  )
  return sent
}

afterEach(() => {
  vi.unstubAllGlobals()
  setCurrentMachineForTest('')
})

const SCHEDULE = { id: 's1', title: 'Nightly', jobs: [], updated: 'u1' }

const INPUT: ScheduleInput = {
  title: 'Nightly',
  cron: '0 2 * * *',
  timezone: 'UTC',
  workspace: '$1',
  prompt: 'Run the checks',
  run: { kind: 'claude', setup: 'full' },
  keep: 5,
}

describe('schedule requests', () => {
  it("reads this server's schedules", async () => {
    const sent = mockFetch({
      schedules: [SCHEDULE, { id: 's2', title: 'No jobs' }, 'junk', null],
      proposals: [{ id: 'p1' }, 3],
      readOnly: true,
      canGrant: true,
      checkouts: { w1: '/src/app', w2: 3 },
    })
    expect(await fetchSchedules()).toEqual({
      schedules: [SCHEDULE, { id: 's2', title: 'No jobs', jobs: [] }],
      proposals: [{ id: 'p1' }],
      readOnly: true,
      canGrant: true,
      checkouts: { w1: '/src/app' },
    })
    expect(sent[0]).toMatchObject({ url: '/api/mux/schedules', method: 'GET' })
  })

  it("reads Termote's note to the agent, only a well-formed one", async () => {
    mockFetch({
      preamble: { text: 'Job <job>.', v: 1, system: ['claude', 3, 'codex'] },
    })
    expect((await fetchSchedules()).preamble).toEqual({
      text: 'Job <job>.',
      v: 1,
      system: ['claude', 'codex'],
    })
    mockFetch({ preamble: { text: 'Job <job>.', v: 1 } })
    expect((await fetchSchedules()).preamble).toEqual({
      text: 'Job <job>.',
      v: 1,
      system: [],
    })
    for (const preamble of ['x', { text: 1, v: 1 }, { text: 'x', v: '1' }]) {
      mockFetch({ preamble })
      expect((await fetchSchedules()).preamble).toBeUndefined()
    }
  })

  it.each([{}, null])(
    'reads an empty answer (%o) as no schedules',
    async (body) => {
      mockFetch(body)
      expect(await fetchSchedules()).toEqual({
        schedules: [],
        proposals: [],
        readOnly: false,
        canGrant: false,
      })
      mockFetch({ code: 'schedules_unavailable', error: 'x' }, 503)
      await expect(fetchSchedules()).rejects.toMatchObject({
        code: 'schedules_unavailable',
        status: 503,
      })
    },
  )

  it('makes, changes and removes a schedule as JSON', async () => {
    let sent = mockFetch({ schedule: SCHEDULE })
    expect(
      await createSchedule({ ...INPUT, id: 'a1', proposal: 'p1' }),
    ).toEqual(SCHEDULE)
    expect(sent[0]).toEqual({
      url: '/api/mux/schedules',
      method: 'POST',
      type: 'application/json',
      body: { ...INPUT, id: 'a1', proposal: 'p1' },
    })
    sent = mockFetch({ schedule: SCHEDULE })
    expect(await updateSchedule('s/1', { ...INPUT, updated: 'u1' })).toEqual(
      SCHEDULE,
    )
    expect(sent[0]).toMatchObject({
      url: '/api/mux/schedules/s%2F1',
      method: 'PUT',
      body: { ...INPUT, updated: 'u1' },
    })
    sent = mockFetch({ ok: true })
    await deleteSchedule('s1', '2026-12-19T00:00:00.5Z')
    expect(sent[0]).toEqual({
      url: '/api/mux/schedules/s1?updated=2026-12-19T00%3A00%3A00.5Z',
      method: 'DELETE',
      type: 'application/json',
      body: undefined,
    })
    mockFetch({ code: 'schedule_changed', error: 'x' }, 409)
    await expect(deleteSchedule('s1', 'u0')).rejects.toBeInstanceOf(
      RequestError,
    )
  })

  it('runs or skips a missed run', async () => {
    const sent = mockFetch({ schedule: SCHEDULE, job: 'j1' })
    const seen = {
      at: '2026-12-19T02:00:00Z',
      count: 2,
      reason: 'late' as const,
    }
    expect(await scheduleMissedAction('s1', 'run', seen)).toEqual({
      schedule: SCHEDULE,
      job: 'j1',
    })
    expect(sent[0]).toMatchObject({
      url: '/api/mux/schedules/s1/missed',
      method: 'POST',
      body: { action: 'run', at: seen.at, count: 2 },
    })
  })

  it('previews the next runs, strings only, and passes the reason of a refusal', async () => {
    const sent = mockFetch({ next: ['2026-12-20T09:00:00+07:00', 4] })
    expect(await previewSchedule('0 9 * * *', 'Asia/Ho_Chi_Minh')).toEqual([
      '2026-12-20T09:00:00+07:00',
    ])
    expect(sent[0].url).toBe(
      '/api/mux/schedule-preview?cron=0+9+*+*+*&timezone=Asia%2FHo_Chi_Minh',
    )
    mockFetch({})
    const abort = new AbortController()
    expect(await previewSchedule('x', 'UTC', abort.signal)).toEqual([])
    mockFetch(null)
    expect(await previewSchedule('x', 'UTC')).toEqual([])
    mockFetch({ code: 'schedule_invalid', error: 'minute is 0 to 59' }, 400)
    await expect(previewSchedule('99 * * * *', 'UTC')).rejects.toMatchObject({
      code: 'schedule_invalid',
      message: 'minute is 0 to 59',
    })
  })

  it("asks only the open machine for its schedules, with time for a save's connection", async () => {
    const timeout = vi.spyOn(AbortSignal, 'timeout')
    const save = async () => {
      const sent = mockFetch({ schedule: SCHEDULE })
      timeout.mockClear()
      await createSchedule({ ...INPUT, id: 'a1' })
      await updateSchedule('s1', { ...INPUT, updated: 'u1' })
      return { sent, waits: timeout.mock.calls.map((c) => c[0]) }
    }
    expect((await save()).waits).toEqual([10_000, 10_000])
    setCurrentMachineForTest('0123456789abcdef')
    const { sent, waits } = await save()
    expect(waits).toEqual([30_000, 30_000])
    await fetchSchedules()
    await deleteSchedule('s1', 'u1')
    await scheduleMissedAction('s1', 'skip', {
      at: 'a',
      count: 1,
      reason: 'late',
    })
    await previewSchedule('x', 'UTC')
    await dismissScheduleProposal('p1')
    const base = '/api/machines/0123456789abcdef/mux'
    expect(sent.map((s) => `${s.method} ${s.url}`)).toEqual([
      `POST ${base}/schedules`,
      `PUT ${base}/schedules/s1`,
      `GET ${base}/schedules`,
      `DELETE ${base}/schedules/s1?updated=u1`,
      `POST ${base}/schedules/s1/missed`,
      `GET ${base}/schedule-preview?cron=x&timezone=UTC`,
      `DELETE ${base}/schedule-proposals/p1`,
    ])
    timeout.mockRestore()
  })

  it('dismisses a proposal', async () => {
    const sent = mockFetch({ ok: true })
    await dismissScheduleProposal('p1')
    expect(sent[0]).toMatchObject({
      url: '/api/mux/schedule-proposals/p1',
      method: 'DELETE',
    })
    mockFetch({ code: 'proposal_gone', error: 'x' }, 409)
    await expect(dismissScheduleProposal('p1')).rejects.toMatchObject({
      code: 'proposal_gone',
    })
  })
})
