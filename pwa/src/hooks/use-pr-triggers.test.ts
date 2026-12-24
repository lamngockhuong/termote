import { act, renderHook, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { PRTrigger, PRTriggerList, PRTriggerProposal } from './use-mux-api'

const api = vi.hoisted(() => ({
  fetchPRTriggers: vi.fn(),
  createPRTrigger: vi.fn(),
  updatePRTrigger: vi.fn(),
  deletePRTrigger: vi.fn(),
  dismissLegacyPRTriggers: vi.fn(),
  dismissPRTriggerProposal: vi.fn(),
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
  dismissPRTriggerProposal: (id: string) => api.dismissPRTriggerProposal(id),
}))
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
  dismissLegacyTriggers,
  dismissPRProposal,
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
  reviewers: [],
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

const NEW = { id: 'a1', again: false }

const coded = (code: string, status = 409) =>
  new RequestError(status, code, 'x')

beforeEach(() => {
  resetPRTriggers()
  for (const fn of Object.values(api)) fn.mockReset()
  api.fetchPRTriggers.mockResolvedValue(LIST)
})

afterEach(() => {
  setCurrentMachineForTest('')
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

  it.each([coded('machine_forbidden', 403), new RequestError(404, '', 'x')])(
    'knows a machine too old for them by its refusal (%s)',
    async (err) => {
      setCurrentMachineForTest('0123456789abcdef')
      api.fetchPRTriggers.mockRejectedValueOnce(err)
      const { result } = renderHook(() => usePRTriggers())
      await waitFor(() => expect(result.current.outdated).toBe(true))
      expect(result.current.unavailable).toBe(false)
      // Updated since
      await act(() => reloadPRTriggers())
      expect(result.current.outdated).toBe(false)
    },
  )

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
    await act(() => savePRTrigger(input, NEW))
    expect(api.createPRTrigger).toHaveBeenCalledWith({ ...input, id: 'a1' })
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
      reviewers: [],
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

  const PROPOSAL = {
    id: 'p1',
    title: 'Proposed',
    authors: ['alice'],
  } as PRTriggerProposal
  const withProposal = () =>
    api.fetchPRTriggers.mockResolvedValue({ ...LIST, proposals: [PROPOSAL] })

  it('saves a proposal under its own id, and takes it out', async () => {
    withProposal()
    const { result } = await read()
    expect(result.current.proposals).toEqual([PROPOSAL])
    const input = prTriggerInput(TRIGGER)
    api.createPRTrigger.mockResolvedValue({ ...TRIGGER, id: 'p1' })
    await act(() =>
      savePRTrigger(input, { id: 'p1', again: false, proposal: true }),
    )
    expect(api.createPRTrigger).toHaveBeenCalledWith({
      ...input,
      id: 'p1',
      proposal: 'p1',
    })
    expect(result.current.proposals).toEqual([])
    expect(result.current.triggers.map((t) => t.id)).toEqual(['r1', 'p1'])
  })

  it('never takes what another tab saved from a proposal for its own save', async () => {
    withProposal()
    await read()
    api.createPRTrigger.mockRejectedValue(new Error('offline'))
    api.fetchPRTriggers.mockResolvedValue({
      ...LIST,
      triggers: [{ ...TRIGGER, id: 'p1', title: 'Another' }],
    })
    await act(() =>
      expect(
        savePRTrigger(prTriggerInput(TRIGGER), {
          id: 'p1',
          again: false,
          proposal: true,
        }),
      ).rejects.toMatchObject({ code: 'pr_trigger_changed' }),
    )
  })

  it('takes a save found there for its own only as the accounts shown', async () => {
    withProposal()
    await read()
    const input = { ...prTriggerInput(TRIGGER), authors: ['alice', 'bob'] }
    const at = (id: number, host: string) =>
      input.authors.map((login, i) => ({ login, id: id + i, host }))
    const there = { ...TRIGGER, id: 'p1', updated: 'u9', authors: at(1, 'gh') }
    api.fetchPRTriggers.mockResolvedValue({ ...LIST, triggers: [there] })
    const save = (accounts: ReturnType<typeof at>) =>
      savePRTrigger(
        { ...input, accounts },
        { id: 'p1', again: false, proposal: true },
      )
    api.createPRTrigger.mockRejectedValue(new Error('offline'))
    // The same ids, each another login's
    const swapped = at(1, 'gh').map((a, i, all) => ({
      ...a,
      id: all[all.length - 1 - i].id,
    }))
    for (const other of [at(50, 'gh'), at(1, 'other'), swapped])
      await act(() =>
        expect(save(other)).rejects.toMatchObject({
          code: 'pr_trigger_changed',
        }),
      )
    await act(async () => expect(await save(at(1, 'gh'))).toEqual(there))
  })

  it('takes a save found there for its own only with the same reviewers', async () => {
    withProposal()
    await read()
    const reviewers = [{ id: 201, login: 'carol', host: 'gh' }]
    const there = {
      ...TRIGGER,
      id: 'p1',
      updated: 'u9',
      authors: [{ id: 1, login: 'alice', host: 'gh' }],
      reviewers,
    }
    api.fetchPRTriggers.mockResolvedValue({ ...LIST, triggers: [there] })
    api.createPRTrigger.mockRejectedValue(new Error('offline'))
    const accounts = [...there.authors, ...reviewers]
    const save = (patch: object) =>
      savePRTrigger(
        { ...prTriggerInput(there), accounts, ...patch },
        { id: 'p1', again: false, proposal: true },
      )
    for (const other of [
      { reviewers: [] },
      { accounts: [accounts[0], { ...accounts[1], id: 999 }] },
    ])
      await act(() =>
        expect(save(other)).rejects.toMatchObject({
          code: 'pr_trigger_changed',
        }),
      )
    await act(async () =>
      expect(await save({ reviewers: ['Carol'] })).toEqual(there),
    )
  })

  it('dismisses a proposal, and reads again when it is gone', async () => {
    withProposal()
    const { result } = await read()
    api.dismissPRTriggerProposal.mockRejectedValueOnce(coded('proposal_gone'))
    await act(() =>
      expect(dismissPRProposal(PROPOSAL)).rejects.toMatchObject({
        code: 'proposal_gone',
      }),
    )
    expect(api.fetchPRTriggers).toHaveBeenCalledTimes(2)
    await act(() => dismissPRProposal(PROPOSAL))
    expect(api.dismissPRTriggerProposal).toHaveBeenCalledWith('p1')
    expect(result.current.proposals).toEqual([])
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
    const saving = savePRTrigger(prTriggerInput(TRIGGER), NEW)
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
    await act(() => savePRTrigger(prTriggerInput(TRIGGER), NEW))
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
    const saving = savePRTrigger(prTriggerInput(TRIGGER), NEW)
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
    await expect(
      savePRTrigger(prTriggerInput(TRIGGER), NEW),
    ).rejects.toMatchObject({
      code: 'run_user_only',
    })
    api.deletePRTrigger.mockRejectedValue(coded('view_only', 403))
    await expect(removePRTrigger(TRIGGER)).rejects.toMatchObject({
      code: 'view_only',
    })
    expect(api.fetchPRTriggers).toHaveBeenCalledTimes(1)
  })

  it('reads again after a removal without an answer', async () => {
    const { result } = await read()
    api.deletePRTrigger.mockRejectedValue(new Error('offline'))
    api.fetchPRTriggers.mockResolvedValue({ ...LIST, triggers: [] })
    await act(async () => {
      await expect(removePRTrigger(TRIGGER)).rejects.toThrow('offline')
    })
    expect(result.current.triggers).toEqual([])
  })

  it('refreshes what it holds when the one to change is gone', async () => {
    await read()
    api.updatePRTrigger.mockRejectedValue(coded('pr_trigger_not_found', 404))
    await expect(
      savePRTrigger(prTriggerInput(TRIGGER), TRIGGER),
    ).rejects.toMatchObject({
      code: 'pr_trigger_not_found',
    })
    expect(api.fetchPRTriggers).toHaveBeenCalledTimes(2)
  })

  describe('without an answer', () => {
    const made = { ...TRIGGER, id: 'a1', updated: 'u5' }
    const holding = (...triggers: unknown[]) =>
      api.fetchPRTriggers.mockResolvedValue({ ...LIST, triggers })

    it.each([
      new DOMException('timed out', 'TimeoutError'),
      new TypeError('Failed to fetch'),
      coded('machine_maybe_sent', 502),
    ])('takes a create as saved once the list has its id (%s)', async (err) => {
      const { result } = await read()
      api.createPRTrigger.mockRejectedValue(err)
      // Whatever the server made of the draft: only this try can have made it
      holding(TRIGGER, { ...made, title: 'As kept' })
      let got: unknown
      await act(async () => {
        got = await savePRTrigger(prTriggerInput(TRIGGER), NEW)
      })
      expect(got).toMatchObject({ id: 'a1' })
      expect(result.current.triggers).toHaveLength(2)
      expect(api.createPRTrigger).toHaveBeenCalledTimes(1)
    })

    it('says whether the list could be read when the create is not known', async () => {
      await read()
      api.createPRTrigger.mockRejectedValue(new Error('offline'))
      const save = () => savePRTrigger(prTriggerInput(TRIGGER), NEW)
      await expect(save()).rejects.toEqual(new UnansweredSave(true))
      await expect(save()).rejects.toMatchObject({ listRead: true })
      api.fetchPRTriggers.mockRejectedValue(new Error('offline'))
      await expect(save()).rejects.toMatchObject({ listRead: false })
    })

    it('sends the same id again, and takes what an earlier try saved', async () => {
      await read()
      const twice = { id: 'a1', again: true }
      // Refused for another reason since, but there already
      api.createPRTrigger.mockRejectedValue(coded('schedule_no_repo', 400))
      holding(made)
      await act(() => savePRTrigger(prTriggerInput(TRIGGER), twice))
      expect(api.createPRTrigger.mock.lastCall?.[0]).toMatchObject({ id: 'a1' })
      // With another draft: told as changed, never made twice
      const other = { ...prTriggerInput(TRIGGER), title: 'Else' }
      await expect(savePRTrigger(other, twice)).rejects.toMatchObject({
        code: 'pr_trigger_changed',
      })
      // Not there: the refusal as it is
      holding()
      await expect(savePRTrigger(other, twice)).rejects.toMatchObject({
        code: 'schedule_no_repo',
      })
    })

    it('compares a change with what is there', async () => {
      await read()
      const input = { ...prTriggerInput(TRIGGER), title: 'Else' }
      const now = { ...TRIGGER, title: 'Else', updated: 'u2' }
      api.updatePRTrigger.mockRejectedValue(new Error('offline'))
      holding(now)
      expect(await savePRTrigger(input, TRIGGER)).toEqual(now)
      // Sent again as it was read: refused, and there already
      api.updatePRTrigger.mockRejectedValue(coded('pr_trigger_changed'))
      expect(await savePRTrigger(input, TRIGGER)).toEqual(now)
      // Another workspace's repository, or another change
      const elsewhere = { ...input, workspace: '$9' }
      await expect(savePRTrigger(elsewhere, TRIGGER)).rejects.toMatchObject({
        code: 'pr_trigger_changed',
      })
      api.updatePRTrigger.mockRejectedValue(new Error('offline'))
      holding({ ...now, prompt: 'Not mine' })
      await expect(savePRTrigger(input, TRIGGER)).rejects.toMatchObject({
        code: 'pr_trigger_changed',
      })
      // Still as it was read
      holding(TRIGGER)
      await expect(savePRTrigger(input, TRIGGER)).rejects.toBeInstanceOf(
        UnansweredSave,
      )
    })

    it('takes a save from another workspace of the repository, its title in one line', async () => {
      await read()
      const input = {
        ...prTriggerInput(TRIGGER),
        title: 'Two  words',
        workspace: '$2',
      }
      const now = {
        ...TRIGGER,
        title: 'Two words',
        workspace: '$1',
        workspaces: ['$1', '$2'],
        updated: 'u2',
      }
      api.updatePRTrigger.mockRejectedValue(new Error('offline'))
      holding(now)
      expect(await savePRTrigger(input, TRIGGER)).toEqual(now)
    })

    it('takes a field left out as its default', async () => {
      await read()
      const { enabled: _, ...input } = prTriggerInput(TRIGGER)
      input.run = { kind: 'claude' }
      api.updatePRTrigger.mockRejectedValue(new Error('offline'))
      const now = {
        ...TRIGGER,
        run: { kind: 'claude', mode: 'default' },
        updated: 'u2',
      }
      holding(now)
      expect(await savePRTrigger(input, TRIGGER)).toEqual(now)
      holding({ ...now, enabled: false })
      await expect(savePRTrigger(input, TRIGGER)).rejects.toBeInstanceOf(
        RequestError,
      )
    })
  })
})
