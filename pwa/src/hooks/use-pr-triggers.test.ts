import { act, renderHook, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { PRTrigger, PRTriggerList } from './use-mux-api'

const api = vi.hoisted(() => ({
  fetchPRTriggers: vi.fn(),
  createPRTrigger: vi.fn(),
  updatePRTrigger: vi.fn(),
  deletePRTrigger: vi.fn(),
  dismissLegacyPRTriggers: vi.fn(),
  follow: vi.fn(),
  stop: vi.fn(),
}))
vi.mock('./use-mux-api', async (orig) => ({
  ...(await orig<typeof import('./use-mux-api')>()),
  fetchPRTriggers: () => api.fetchPRTriggers(),
  createPRTrigger: (i: unknown) => api.createPRTrigger(i),
  updatePRTrigger: (id: string, i: unknown) => api.updatePRTrigger(id, i),
  deletePRTrigger: (id: string, u: string) => api.deletePRTrigger(id, u),
  dismissLegacyPRTriggers: () => api.dismissLegacyPRTriggers(),
}))
vi.mock('./use-agent-overview', () => ({
  followOverview: (read: () => Promise<void>) => {
    api.follow(read)
    return api.stop
  },
}))

import { RequestError } from './use-mux-api'
import {
  dismissLegacyTriggers,
  enablePRTrigger,
  PR_TRIGGERS_POLL,
  prTriggerById,
  prTriggerInput,
  reloadPRTriggers,
  removePRTrigger,
  resetPRTriggers,
  savePRTrigger,
  usePRTriggers,
} from './use-pr-triggers'

const TRIGGER: PRTrigger = {
  id: 'r1',
  title: 'Team reviews',
  repoLabel: 'api',
  workspace: '$1',
  authors: [{ id: 101, login: 'alice' }],
  base: 'main',
  drafts: true,
  rereview: false,
  quietMinutes: 15,
  maxRounds: 3,
  prompt: 'Review it',
  run: { kind: 'claude', mode: 'plan', branch: 'review', setup: 'full' },
  enabled: true,
  approved: true,
  prs: [],
  jobs: [],
  updated: 'u1',
}

const LIST: PRTriggerList = {
  triggers: [TRIGGER],
  readOnly: false,
  canGrant: true,
  legacyDropped: true,
}

const coded = (code: string, status = 409) =>
  new RequestError(status, code, 'x')

beforeEach(() => {
  resetPRTriggers()
  for (const fn of Object.values(api)) fn.mockReset()
  api.fetchPRTriggers.mockResolvedValue(LIST)
})

afterEach(() => {
  vi.useRealTimers()
})

describe('usePRTriggers', () => {
  it('reads at once, then with the overview every PR_TRIGGERS_POLL', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    const { result, unmount } = renderHook(() => usePRTriggers())
    await waitFor(() => expect(result.current.loaded).toBe(true))
    expect(result.current).toMatchObject({
      triggers: [TRIGGER],
      canGrant: true,
      error: false,
      unavailable: false,
    })
    expect(api.fetchPRTriggers).toHaveBeenCalledTimes(1)
    const follow = api.follow.mock.calls[0][0] as () => Promise<void>
    // Too soon: no read
    await act(() => follow())
    expect(api.fetchPRTriggers).toHaveBeenCalledTimes(1)
    vi.setSystemTime(Date.now() + PR_TRIGGERS_POLL)
    await act(() => follow())
    expect(api.fetchPRTriggers).toHaveBeenCalledTimes(2)
    // A second reader shares the copy
    const second = renderHook(() => usePRTriggers())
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
    api.fetchPRTriggers.mockRejectedValue(err)
    const { result } = renderHook(() => usePRTriggers())
    await waitFor(() => expect(result.current.error).toBe(true))
    expect(result.current.unavailable).toBe(unavailable)
  })

  it('lets only the latest read land', async () => {
    let first: (l: PRTriggerList) => void = () => {}
    api.fetchPRTriggers.mockReturnValueOnce(
      new Promise((r) => {
        first = r
      }),
    )
    const { result } = renderHook(() => usePRTriggers())
    await act(() => reloadPRTriggers())
    expect(result.current.triggers).toEqual([TRIGGER])
    await act(async () => first({ ...LIST, triggers: [] }))
    expect(result.current.triggers).toEqual([TRIGGER])
    // A late failure lands nowhere either
    let fail: (e: unknown) => void = () => {}
    api.fetchPRTriggers.mockReturnValueOnce(
      new Promise((_, r) => {
        fail = r
      }),
    )
    const late = reloadPRTriggers()
    await act(() => reloadPRTriggers())
    await act(async () => {
      fail(new Error('x'))
      await late
    })
    expect(result.current.error).toBe(false)
  })
})

describe('pull request trigger writes', () => {
  const read = async () => {
    const hook = renderHook(() => usePRTriggers())
    await waitFor(() => expect(hook.result.current.loaded).toBe(true))
    return hook
  }

  it('adds a trigger and changes one', async () => {
    const { result } = await read()
    const input = prTriggerInput(TRIGGER)
    const made = { ...TRIGGER, id: 'r2' }
    api.createPRTrigger.mockResolvedValue(made)
    await act(() => savePRTrigger(input))
    expect(api.createPRTrigger).toHaveBeenCalledWith(input)
    expect(result.current.triggers.map((t) => t.id)).toEqual(['r1', 'r2'])

    const changed = { ...TRIGGER, title: 'Reviews', updated: 'u2' }
    api.updatePRTrigger.mockResolvedValue(changed)
    await act(() => savePRTrigger({ ...input, title: 'Reviews' }, TRIGGER))
    expect(api.updatePRTrigger).toHaveBeenCalledWith('r1', {
      ...input,
      title: 'Reviews',
      updated: 'u1',
    })
    expect(result.current.triggers[0]).toEqual(changed)
    expect(prTriggerById('r1')).toEqual(changed)
    expect(prTriggerById('nope')).toBeUndefined()
  })

  it('turns a trigger off with every field as read, its repository kept', async () => {
    const { result } = await read()
    api.updatePRTrigger.mockResolvedValue({ ...TRIGGER, enabled: false })
    await act(() => enablePRTrigger(TRIGGER, false))
    expect(api.updatePRTrigger).toHaveBeenCalledWith('r1', {
      title: 'Team reviews',
      workspace: '',
      authors: ['alice'],
      base: 'main',
      drafts: true,
      rereview: false,
      quietMinutes: 15,
      maxRounds: 3,
      prompt: 'Review it',
      run: {
        kind: 'claude',
        mode: 'plan',
        branch: 'review',
        base: 'main',
        setup: 'full',
      },
      enabled: false,
      updated: 'u1',
    })
    expect(result.current.triggers[0].enabled).toBe(false)
  })

  it('saves a run without a mode, a branch or a setup in its default mode, in a tab, without the setup', () => {
    expect(prTriggerInput({ ...TRIGGER, run: { kind: 'codex' } }).run).toEqual({
      kind: 'codex',
      setup: 'none',
    })
  })

  it('dismisses the note that triggers of the older kind were dropped', async () => {
    const { result } = await read()
    expect(result.current.legacyDropped).toBe(true)
    api.dismissLegacyPRTriggers.mockResolvedValue(undefined)
    await act(() => dismissLegacyTriggers())
    expect(api.dismissLegacyPRTriggers).toHaveBeenCalledTimes(1)
    expect(result.current.legacyDropped).toBe(false)
    api.dismissLegacyPRTriggers.mockRejectedValue(coded('view_only', 403))
    await expect(dismissLegacyTriggers()).rejects.toBeInstanceOf(RequestError)
  })

  it('removes a trigger', async () => {
    const { result } = await read()
    api.deletePRTrigger.mockResolvedValue(undefined)
    await act(() => removePRTrigger(TRIGGER))
    expect(api.deletePRTrigger).toHaveBeenCalledWith('r1', 'u1')
    expect(result.current.triggers).toEqual([])
  })

  it('never puts back a trigger removed while its create was answered', async () => {
    const { result } = await read()
    const made = { ...TRIGGER, id: 'r2' }
    let answer: (t: PRTrigger) => void = () => {}
    api.createPRTrigger.mockReturnValue(
      new Promise((r) => {
        answer = r
      }),
    )
    const saving = savePRTrigger(prTriggerInput(TRIGGER))
    // A read shows the new trigger before its create is answered; it is
    // removed from there
    api.fetchPRTriggers.mockResolvedValue({
      ...LIST,
      triggers: [TRIGGER, made],
    })
    await act(() => reloadPRTriggers())
    api.deletePRTrigger.mockResolvedValue(undefined)
    await act(() => removePRTrigger(made))
    await act(async () => {
      answer(made)
      await saving
    })
    expect(result.current.triggers.map((t) => t.id)).toEqual(['r1'])
    // Forgotten on reset: the same id put again lands
    resetPRTriggers()
    api.fetchPRTriggers.mockResolvedValue(LIST)
    const again = await read()
    api.createPRTrigger.mockResolvedValue(made)
    await act(() => savePRTrigger(prTriggerInput(TRIGGER)))
    expect(again.result.current.triggers.map((t) => t.id)).toEqual(['r1', 'r2'])
  })

  it('never puts an answer older than the trigger held in its place', async () => {
    const { result } = await read()
    const made = {
      ...TRIGGER,
      id: 'r2',
      updated: '2026-12-20T16:15:01.1234567Z',
    }
    let answer: (t: PRTrigger) => void = () => {}
    api.createPRTrigger.mockReturnValue(
      new Promise((r) => {
        answer = r
      }),
    )
    const saving = savePRTrigger(prTriggerInput(TRIGGER))
    // A read shows it, then a change turns it off, before the create is
    // answered: the answer, older, is not put
    const off = {
      ...made,
      enabled: false,
      updated: '2026-12-20T16:15:01.12345671Z',
    }
    api.fetchPRTriggers.mockResolvedValue({
      ...LIST,
      triggers: [TRIGGER, made],
    })
    await act(() => reloadPRTriggers())
    api.updatePRTrigger.mockResolvedValue(off)
    await act(() => enablePRTrigger(made, false))
    await act(async () => {
      answer(made)
      await saving
    })
    expect(prTriggerById('r2')).toEqual(off)
    // A newer answer is put (a stamp without a fraction compares too)
    const on = { ...off, enabled: true, updated: '2026-12-20T16:15:02Z' }
    api.updatePRTrigger.mockResolvedValue(on)
    await act(() => enablePRTrigger(off, true))
    expect(result.current.triggers.find((t) => t.id === 'r2')).toEqual(on)
  })

  it.each(['pr_trigger_changed', 'pr_trigger_not_found'])(
    'reads again after %s and passes it on',
    async (code) => {
      await read()
      api.deletePRTrigger.mockRejectedValue(coded(code))
      await expect(removePRTrigger(TRIGGER)).rejects.toMatchObject({ code })
      expect(api.fetchPRTriggers).toHaveBeenCalledTimes(2)
    },
  )

  it('passes any other refusal on without reading again', async () => {
    await read()
    api.createPRTrigger.mockRejectedValue(coded('run_user_only', 403))
    await expect(savePRTrigger(prTriggerInput(TRIGGER))).rejects.toMatchObject({
      code: 'run_user_only',
    })
    api.createPRTrigger.mockRejectedValue(new Error('offline'))
    await expect(savePRTrigger(prTriggerInput(TRIGGER))).rejects.toThrow(
      'offline',
    )
    expect(api.fetchPRTriggers).toHaveBeenCalledTimes(1)
  })
})
