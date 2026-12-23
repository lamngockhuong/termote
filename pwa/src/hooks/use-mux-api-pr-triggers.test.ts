import { afterEach, describe, expect, it, vi } from 'vitest'
import { setCurrentMachineForTest } from '../utils/api-base'
import {
  createPRTrigger,
  deletePRTrigger,
  dismissLegacyPRTriggers,
  dismissPRTriggerProposal,
  fetchPRTriggerAccounts,
  fetchPRTriggerDefaultBase,
  fetchPRTriggerMatches,
  fetchPRTriggers,
  type PRTriggerInput,
  RequestError,
  updatePRTrigger,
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

const TRIGGER = {
  id: 'r1',
  title: 'Team reviews',
  authors: [{ id: 101, login: 'alice' }],
  prs: [{ number: 7, round: 1, head: '0123456789ab', job: 'j7' }],
  jobs: [{ id: 'j7', title: 'Review #7', state: 'todo' }],
  updated: 'u1',
}

const INPUT: PRTriggerInput = {
  title: 'Team reviews',
  workspace: '$1',
  authors: ['alice', '@bob'],
  base: 'main',
  drafts: false,
  rereview: true,
  quietMinutes: 10,
  maxRounds: 5,
  prompt: 'Review it',
  run: { kind: 'claude', branch: 'review', base: 'main', setup: 'none' },
}

describe('pull request trigger requests', () => {
  it("reads this server's triggers, lists checked", async () => {
    const sent = mockFetch({
      triggers: [
        TRIGGER,
        { id: 'r2', title: 'Bare' },
        {
          id: 'r3',
          authors: ['x', { id: 1, login: 'a' }],
          prs: 3,
          jobs: [null],
        },
        'junk',
        null,
      ],
      readOnly: true,
      canGrant: true,
      legacyDropped: true,
      preamble: {
        text: 'No one is at the screen.',
        v: 1,
        system: ['claude', 3],
      },
    })
    expect(await fetchPRTriggers()).toEqual({
      triggers: [
        TRIGGER,
        { id: 'r2', title: 'Bare', authors: [], prs: [], jobs: [] },
        { id: 'r3', authors: [{ id: 1, login: 'a' }], prs: [], jobs: [] },
      ],
      readOnly: true,
      canGrant: true,
      legacyDropped: true,
      preamble: { text: 'No one is at the screen.', v: 1, system: ['claude'] },
    })
    expect(sent[0]).toMatchObject({
      url: '/api/mux/pr-triggers',
      method: 'GET',
    })
  })

  it.each([{}, null])(
    'reads an empty answer (%o) as no triggers',
    async (body) => {
      mockFetch(body)
      expect(await fetchPRTriggers()).toEqual({
        triggers: [],
        readOnly: false,
        canGrant: false,
        legacyDropped: false,
        preamble: undefined,
      })
      mockFetch({ code: 'schedules_unavailable', error: 'x' }, 503)
      await expect(fetchPRTriggers()).rejects.toMatchObject({
        code: 'schedules_unavailable',
        status: 503,
      })
    },
  )

  it('waits on a save as long as the server reads its authors, on a remove as usual', async () => {
    const timeout = vi.spyOn(AbortSignal, 'timeout')
    mockFetch({ trigger: TRIGGER })
    await createPRTrigger({ ...INPUT, id: 'a1' })
    await updatePRTrigger('r1', { ...INPUT, updated: 'u1' })
    mockFetch({ ok: true })
    await deletePRTrigger('r1', 'u1')
    expect(timeout.mock.calls.map((c) => c[0])).toEqual([
      75_000, 75_000, 10_000,
    ])
  })

  it('makes, changes and removes a trigger as JSON', async () => {
    let sent = mockFetch({ trigger: TRIGGER })
    expect(await createPRTrigger({ ...INPUT, id: 'a1' })).toEqual(TRIGGER)
    expect(sent[0]).toEqual({
      url: '/api/mux/pr-triggers',
      method: 'POST',
      type: 'application/json',
      body: { ...INPUT, id: 'a1' },
    })
    // Held to the accounts shown: a path an older Termote refuses
    sent = mockFetch({ trigger: TRIGGER })
    await createPRTrigger({ ...INPUT, id: 'a1', accounts: [] })
    await createPRTrigger({ ...INPUT, id: 'a2', proposal: 'a2' })
    await updatePRTrigger('r1', { ...INPUT, updated: 'u1', accounts: [] })
    expect(sent.map((s) => [s.method, s.url])).toEqual([
      ['POST', '/api/mux/pr-triggers/a1'],
      ['POST', '/api/mux/pr-triggers/a2'],
      ['POST', '/api/mux/pr-triggers/r1'],
    ])
    sent = mockFetch({ trigger: TRIGGER })
    expect(await updatePRTrigger('r/1', { ...INPUT, updated: 'u1' })).toEqual(
      TRIGGER,
    )
    expect(sent[0]).toMatchObject({
      url: '/api/mux/pr-triggers/r%2F1',
      method: 'PUT',
      body: { ...INPUT, updated: 'u1' },
    })
    sent = mockFetch({ ok: true })
    await deletePRTrigger('r1', '2026-12-19T00:00:00.5Z')
    expect(sent[0]).toEqual({
      url: '/api/mux/pr-triggers/r1?updated=2026-12-19T00%3A00%3A00.5Z',
      method: 'DELETE',
      type: 'application/json',
      body: undefined,
    })
    mockFetch({ code: 'pr_trigger_changed', error: 'x' }, 409)
    await expect(deletePRTrigger('r1', 'u0')).rejects.toBeInstanceOf(
      RequestError,
    )
  })

  it('reads the proposals, none when the server sends none', async () => {
    mockFetch({
      triggers: [],
      proposals: [{ id: 'p1', authors: ['alice', 3] }, { id: 'p2' }, 'junk'],
    })
    expect((await fetchPRTriggers()).proposals).toEqual([
      { id: 'p1', authors: ['alice'] },
      { id: 'p2', authors: [] },
    ])
    mockFetch({ triggers: [] })
    expect((await fetchPRTriggers()).proposals).toBeUndefined()
    const sent = mockFetch({ ok: true })
    await dismissPRTriggerProposal('p/1')
    expect(sent[0]).toMatchObject({
      url: '/api/mux/pr-trigger-proposals/p%2F1',
      method: 'DELETE',
    })
  })

  it('reads the accounts and the matching pull requests', async () => {
    let sent = mockFetch({ authors: [{ id: 101, login: 'alice' }, 'junk'] })
    expect(
      await fetchPRTriggerAccounts({ workspace: '$1', logins: ['alice', 'b'] }),
    ).toEqual([{ id: 101, login: 'alice' }])
    expect(sent[0].url).toBe(
      '/api/mux/pr-trigger-authors?workspace=%241&login=alice&login=b',
    )
    const at = { workspace: '', trigger: 'r1', logins: ['alice'], base: 'main' }
    sent = mockFetch({ prs: [{ number: 7 }, null], more: true })
    expect(await fetchPRTriggerMatches({ ...at, drafts: true })).toEqual({
      prs: [{ number: 7 }],
      more: true,
    })
    expect(sent[0].url).toBe(
      '/api/mux/pr-trigger-matches?trigger=r1&login=alice&base=main&drafts=1',
    )
    sent = mockFetch(null)
    expect(await fetchPRTriggerMatches({ ...at, drafts: false })).toEqual({
      prs: [],
      more: false,
    })
    expect(sent[0].url).not.toContain('drafts')
    expect(await fetchPRTriggerAccounts(at)).toEqual([])
    mockFetch({ code: 'ci_busy', error: 'x' }, 429)
    await expect(fetchPRTriggerAccounts(at)).rejects.toMatchObject({
      code: 'ci_busy',
    })
    await expect(
      fetchPRTriggerMatches({ ...at, drafts: false }),
    ).rejects.toMatchObject({ code: 'ci_busy' })
  })

  it('asks only the open machine for its triggers', async () => {
    setCurrentMachineForTest('0123456789abcdef')
    const sent = mockFetch({ trigger: TRIGGER })
    await fetchPRTriggers()
    await createPRTrigger({ ...INPUT, id: 'a1' })
    await updatePRTrigger('r1', { ...INPUT, updated: 'u1' })
    await deletePRTrigger('r1', 'u1')
    await fetchPRTriggerDefaultBase('w')
    await dismissLegacyPRTriggers()
    const base = '/api/machines/0123456789abcdef/mux/pr-triggers'
    expect(sent.map((s) => `${s.method} ${s.url}`)).toEqual([
      `GET ${base}`,
      `POST ${base}`,
      `PUT ${base}/r1`,
      `DELETE ${base}/r1?updated=u1`,
      `GET ${base}/default-base?workspace=w`,
      `DELETE ${base}/legacy`,
    ])
  })

  it("reads a workspace's default base, and dismisses the dropped triggers' note", async () => {
    let sent = mockFetch({ base: 'trunk' })
    expect(await fetchPRTriggerDefaultBase('$1')).toBe('trunk')
    expect(sent[0]).toMatchObject({
      url: '/api/mux/pr-triggers/default-base?workspace=%241',
      method: 'GET',
    })
    mockFetch({ base: 3 })
    expect(await fetchPRTriggerDefaultBase('$1')).toBe('')
    mockFetch({ code: 'gh_missing', error: 'x' }, 503)
    await expect(fetchPRTriggerDefaultBase('$1')).rejects.toMatchObject({
      code: 'gh_missing',
    })
    sent = mockFetch({ ok: true })
    await dismissLegacyPRTriggers()
    expect(sent[0]).toEqual({
      url: '/api/mux/pr-triggers/legacy',
      method: 'DELETE',
      type: 'application/json',
      body: undefined,
    })
  })
})
