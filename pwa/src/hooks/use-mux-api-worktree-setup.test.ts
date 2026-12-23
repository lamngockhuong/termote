import { afterEach, describe, expect, it, vi } from 'vitest'
import { setCurrentMachineForTest } from '../utils/api-base'
import {
  applyWorktreeSetupProposal,
  confirmFinishEnv,
  createWorktree,
  deleteWorktreeSetup,
  dismissWorktreeSetupProposal,
  FINISH_REQUEST_TIMEOUT_MS,
  getSetupLog,
  getSetupRun,
  getWorktreeSetup,
  getWorktreeSetupProposal,
  putWorktreeSetup,
  RequestError,
  removeWorktree,
  rerunWorktreeSetup,
  setupRunRef,
  setupView,
  suggestWorktreeSetup,
  WORKTREE_REQUEST_TIMEOUT_MS,
} from './use-mux-api'

interface Reply {
  body?: unknown
  text?: string
  status?: number
}

// fetch answering each call with the next reply, recording the calls
function mockFetch(...replies: Reply[]) {
  const calls: Array<{ url: string; init?: RequestInit }> = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      calls.push({ url: String(input), init })
      const r = replies.shift() ?? {}
      return new Response(r.text ?? JSON.stringify(r.body ?? {}), {
        status: r.status ?? 200,
      })
    }),
  )
  return calls
}

const timeouts = () => {
  const spy = vi.spyOn(AbortSignal, 'timeout')
  return () => spy.mock.calls.map((c) => c[0])
}

const VIEW = {
  copy: ['.env.local'],
  symlink: ['node_modules'],
  setup: ['pnpm install'],
  teardown: [],
  setupTimeout: 10,
  teardownTimeout: 5,
  updated: '2026-11-29T10:00:00Z',
}
const CONFIG = {
  copy: ['.env.local'],
  symlink: [],
  setup: ['pnpm install'],
  teardown: [],
  setupTimeout: 10,
  teardownTimeout: 5,
}

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  setCurrentMachineForTest('')
})

describe('worktree setup config', () => {
  it('reads it, filling what an older or broken answer lacks', async () => {
    const calls = mockFetch(
      {
        body: {
          repoName: 'repo',
          entry: VIEW,
          readOnly: false,
          serverPath: '/usr/bin',
          herdrPlugin: { enabled: true, repoConfig: false },
          canGrant: true,
          defaults: { setupTimeout: 10, teardownTimeout: 5 },
        },
      },
      { body: { entry: { copy: 'x', setup: [1, 'a'] } } },
      { body: [] },
    )
    expect(await getWorktreeSetup('w 1')).toEqual({
      repoName: 'repo',
      entry: VIEW,
      readOnly: false,
      serverPath: '/usr/bin',
      herdrPlugin: { enabled: true, repoConfig: false },
      canGrant: true,
      defaults: { setupTimeout: 10, teardownTimeout: 5 },
    })
    expect(calls[0].url).toBe('/api/mux/worktree-setup?groupId=w%201')
    expect(await getWorktreeSetup('w1')).toEqual({
      repoName: '',
      entry: {
        copy: [],
        symlink: [],
        setup: ['a'],
        teardown: [],
        setupTimeout: 0,
        teardownTimeout: 0,
        updated: '',
      },
      readOnly: false,
      serverPath: '',
      herdrPlugin: null,
      canGrant: false,
      defaults: { setupTimeout: 10, teardownTimeout: 5 },
    })
    expect((await getWorktreeSetup('w1')).entry).toBeNull()
  })

  it('reads a check only from a server that keeps one', async () => {
    mockFetch({
      body: {
        entry: { ...VIEW, check: ['pnpm test', 1], checkTimeout: 30 },
        defaults: { setupTimeout: 10, teardownTimeout: 5, checkTimeout: 20 },
      },
    })
    const info = await getWorktreeSetup('w1')
    expect(info.entry).toMatchObject({
      check: ['pnpm test'],
      checkTimeout: 30,
    })
    expect(info.defaults.checkTimeout).toBe(20)
    // An entry alone without the timeout is an older server's
    expect(setupView({ ...VIEW, check: ['x'] })).not.toHaveProperty('check')
  })

  it("asks a machine's server when one is open", async () => {
    setCurrentMachineForTest('0123456789abcdef')
    const calls = mockFetch({ body: {} })
    await getWorktreeSetup('w1')
    expect(calls[0].url).toBe(
      '/api/machines/0123456789abcdef/mux/worktree-setup?groupId=w1',
    )
  })

  it('saves and removes with the updated read, as JSON', async () => {
    const calls = mockFetch(
      { body: { ok: true, entry: VIEW } },
      { body: { ok: true, entry: null } },
      { body: { ok: true } },
    )
    expect(await putWorktreeSetup('w1', CONFIG, '')).toEqual(VIEW)
    expect(await putWorktreeSetup('w1', CONFIG, 'u1')).toBeNull()
    await deleteWorktreeSetup('w1', 'u2')
    expect(
      calls.map((c) => [
        c.url,
        c.init?.method,
        c.init?.body,
        (c.init?.headers as Record<string, string>)?.['Content-Type'],
      ]),
    ).toEqual([
      [
        '/api/mux/worktree-setup',
        'PUT',
        JSON.stringify({ groupId: 'w1', entry: CONFIG, updated: '' }),
        'application/json',
      ],
      [
        '/api/mux/worktree-setup',
        'PUT',
        JSON.stringify({ groupId: 'w1', entry: CONFIG, updated: 'u1' }),
        'application/json',
      ],
      [
        '/api/mux/worktree-setup',
        'DELETE',
        JSON.stringify({ groupId: 'w1', updated: 'u2' }),
        'application/json',
      ],
    ])
  })

  it('carries the setup as it is now with a conflict, and the problems of a refusal', async () => {
    mockFetch(
      {
        status: 409,
        body: { code: 'worktree_setup_conflict', error: 'x', current: VIEW },
      },
      {
        status: 409,
        body: { code: 'worktree_setup_conflict', error: 'x', current: null },
      },
      {
        status: 400,
        body: {
          code: 'invalid_worktree_setup',
          error: 'x',
          problems: [
            {
              field: 'copy',
              index: 0,
              reason: 'goes outside the checkout (..)',
            },
            { field: 'setupTimeout', index: -1 },
            { field: 'other', index: 0, reason: 'x' },
            'junk',
          ],
        },
      },
      { status: 409, body: { code: 'changed', error: 'x', current: VIEW } },
    )
    await expect(putWorktreeSetup('w1', CONFIG, 'u')).rejects.toMatchObject({
      status: 409,
      code: 'worktree_setup_conflict',
      current: VIEW,
    })
    await expect(putWorktreeSetup('w1', CONFIG, 'u')).rejects.toMatchObject({
      current: null,
    })
    await expect(putWorktreeSetup('w1', CONFIG, 'u')).rejects.toMatchObject({
      code: 'invalid_worktree_setup',
      problems: [
        { field: 'copy', index: 0, reason: 'goes outside the checkout (..)' },
        { field: 'setupTimeout', index: -1, reason: '' },
      ],
    })
    const other = await deleteWorktreeSetup('w1', 'u').catch((e) => e)
    expect(other).toBeInstanceOf(RequestError)
    expect(other.current).toBeUndefined()
  })

  it('suggests ignored files by name, with the filter in the query', async () => {
    const calls = mockFetch(
      { body: { files: ['.env', 3, '.env.local'], truncated: true } },
      { body: {} },
      { status: 503, body: { code: 'worktree_setup_unavailable' } },
    )
    expect(await suggestWorktreeSetup('w1', '.env &')).toEqual({
      files: ['.env', '.env.local'],
      truncated: true,
    })
    expect(calls[0].url).toBe(
      '/api/mux/worktree-setup/suggest?groupId=w1&q=.env%20%26',
    )
    expect(await suggestWorktreeSetup('w1', '')).toEqual({
      files: [],
      truncated: false,
    })
    await expect(suggestWorktreeSetup('w1', '')).rejects.toMatchObject({
      code: 'worktree_setup_unavailable',
    })
  })
})

describe('setup runs', () => {
  it('runs the setup again with the path and branch the list gave', async () => {
    const read = timeouts()
    const calls = mockFetch(
      {
        body: {
          ok: true,
          setup: {
            runId: 'r1',
            state: 'running',
            hasCommands: true,
            warnings: 0,
            timeoutSec: 600,
          },
        },
      },
      { status: 409, body: { code: 'setup_running', error: 'x' } },
      { body: { ok: true } },
    )
    const w = { groupId: 'w1', path: '/wt/x', branch: 'feat/x' }
    expect(await rerunWorktreeSetup(w)).toEqual({
      runId: 'r1',
      state: 'running',
      hasCommands: true,
      warnings: 0,
      timeoutSec: 600,
    })
    expect(calls[0].url).toBe('/api/mux/worktree-setup/rerun')
    expect(calls[0].init?.body).toBe(JSON.stringify(w))
    expect(read()[0]).toBe(WORKTREE_REQUEST_TIMEOUT_MS)
    await expect(rerunWorktreeSetup(w)).rejects.toMatchObject({
      code: 'setup_running',
    })
    await expect(rerunWorktreeSetup(w)).rejects.toThrow('without a run')
  })

  it('reads a run and its log', async () => {
    const calls = mockFetch(
      {
        body: {
          runId: 'r/1',
          kind: 'teardown',
          worktree: '/wt/x',
          branch: 'feat/x',
          state: 'failed',
          exit: 2,
          warnings: 1,
          hasCommands: true,
          timeoutSec: 300,
          started: 's',
          ended: 'e',
        },
      },
      { body: { runId: 'r2', state: 'ok' } },
      { body: { runId: 'r3', state: 'weird' } },
      { text: 'line 1\n<b>x</b>\n' },
      { status: 404, body: { code: 'not_found' } },
    )
    expect(await getSetupRun('r/1')).toEqual({
      runId: 'r/1',
      kind: 'teardown',
      worktree: '/wt/x',
      branch: 'feat/x',
      state: 'failed',
      exit: 2,
      warnings: 1,
      hasCommands: true,
      timeoutSec: 300,
      started: 's',
      ended: 'e',
    })
    expect(calls[0].url).toBe('/api/mux/worktree-setup/runs/r%2F1')
    expect(await getSetupRun('r2')).toEqual({
      runId: 'r2',
      kind: 'setup',
      worktree: '',
      branch: '',
      state: 'ok',
      warnings: 0,
      hasCommands: false,
    })
    await expect(getSetupRun('r3')).rejects.toThrow('not a setup run')
    expect(await getSetupLog('r1')).toBe('line 1\n<b>x</b>\n')
    expect(calls[3].url).toBe('/api/mux/worktree-setup/runs/r1/log')
    await expect(getSetupLog('r1')).rejects.toMatchObject({ code: 'not_found' })
  })

  it('takes only a run state it knows', () => {
    expect(setupRunRef(null)).toBeNull()
    expect(setupRunRef({ runId: 'r', state: 'done' })).toBeNull()
    expect(setupRunRef({ runId: 1, state: 'ok' })).toBeNull()
    expect(
      setupRunRef({ runId: 'r', state: 'ok', exit: 'x', warnings: 2 }),
    ).toEqual({ runId: 'r', state: 'ok', warnings: 2 })
    expect(setupView('x')).toBeNull()
  })

  it('a create answers its setup run, a remove its teardown and a longer wait', async () => {
    const read = timeouts()
    const run = {
      runId: 'r1',
      state: 'running',
      hasCommands: true,
      warnings: 0,
    }
    mockFetch(
      { body: { ok: true, id: 'w2', setup: run } },
      { body: { ok: true, id: 'w3', setup: { runId: 'x' } } },
      { body: { ok: true, teardown: { runId: 't1', state: 'timeout' } } },
      { body: { ok: true } },
    )
    const w = { groupId: 'w1', branch: 'feat/x', base: '', label: '' }
    expect(await createWorktree(w)).toEqual({ id: 'w2', setup: run })
    expect(await createWorktree(w)).toEqual({ id: 'w3' })
    const removal = { force: false, path: '/wt/x', branch: 'feat/x' }
    expect(await removeWorktree('w2', removal, 300_000)).toEqual({
      teardown: { runId: 't1', state: 'timeout' },
    })
    expect(await removeWorktree('w2', removal, -5)).toEqual({})
    expect(read()).toEqual([
      WORKTREE_REQUEST_TIMEOUT_MS,
      WORKTREE_REQUEST_TIMEOUT_MS,
      WORKTREE_REQUEST_TIMEOUT_MS + 300_000,
      WORKTREE_REQUEST_TIMEOUT_MS,
    ])
  })

  it("a job finish's cleanup waits for the teardown too", async () => {
    const read = timeouts()
    mockFetch({ body: { job: { id: '0123456789abcdef' } } })
    await confirmFinishEnv('0123456789abcdef', 'u', [], [], 120_000)
    expect(read()).toEqual([FINISH_REQUEST_TIMEOUT_MS + 120_000])
  })
})

describe('worktree setup proposal', () => {
  const PROPOSAL = {
    id: 'p1',
    repoName: 'repo',
    entry: VIEW,
    current: null,
    stale: false,
    expiresAt: '2026-11-29T10:15:00Z',
    canGrant: true,
  }

  it("reads the open machine's proposal", async () => {
    setCurrentMachineForTest('0123456789abcdef')
    const calls = mockFetch(
      { body: PROPOSAL },
      { status: 404, body: { code: 'not_found' } },
      { body: { id: 'p1' } },
      { body: [] },
      { status: 403, body: { code: 'view_only' } },
    )
    expect(await getWorktreeSetupProposal()).toEqual(PROPOSAL)
    expect(calls[0].url).toBe(
      '/api/machines/0123456789abcdef/mux/worktree-setup/proposal',
    )
    expect(await getWorktreeSetupProposal()).toBeNull()
    expect(await getWorktreeSetupProposal()).toBeNull()
    expect(await getWorktreeSetupProposal()).toBeNull()
    await expect(getWorktreeSetupProposal()).rejects.toMatchObject({
      code: 'view_only',
    })
  })

  it('says it showed the check when the server knows one', async () => {
    const calls = mockFetch({ body: { ok: true, entry: VIEW } })
    await applyWorktreeSetupProposal({
      id: 'p1',
      entry: { ...VIEW, check: [], checkTimeout: 20 },
    })
    expect(calls[0].init?.body).toBe('{"id":"p1","shown":["check"]}')
  })

  it('applies and dismisses it by id', async () => {
    const calls = mockFetch(
      { body: { ok: true, entry: VIEW } },
      { status: 409, body: { code: 'proposal_gone' } },
      { body: { ok: true } },
    )
    expect(await applyWorktreeSetupProposal({ id: 'p1', entry: VIEW })).toEqual(
      VIEW,
    )
    await expect(
      applyWorktreeSetupProposal({ id: 'p1', entry: VIEW }),
    ).rejects.toMatchObject({
      code: 'proposal_gone',
    })
    await dismissWorktreeSetupProposal('p1')
    expect(calls.map((c) => [c.url, c.init?.method, c.init?.body])).toEqual([
      ['/api/mux/worktree-setup/proposal/apply', 'POST', '{"id":"p1"}'],
      ['/api/mux/worktree-setup/proposal/apply', 'POST', '{"id":"p1"}'],
      ['/api/mux/worktree-setup/proposal', 'DELETE', '{"id":"p1"}'],
    ])
  })
})

describe('answers missing what they should hold', () => {
  it('a create without an id, a setup run without warnings', async () => {
    mockFetch({
      body: {
        ok: true,
        setup: {
          runId: '0123456789abcdef',
          state: 'running',
          hasCommands: true,
        },
      },
    })
    const made = await createWorktree({
      groupId: 'w1',
      branch: 'feat/x',
      base: '',
      label: '',
    })
    expect(made).toEqual({
      id: '',
      setup: {
        runId: '0123456789abcdef',
        state: 'running',
        hasCommands: true,
        warnings: 0,
      },
    })
  })

  it('an apply answered with no object, a suggestion list with none', async () => {
    mockFetch({ text: 'null' })
    await expect(
      applyWorktreeSetupProposal({ id: 'p1', entry: VIEW }),
    ).resolves.toBeDefined()
    mockFetch({ text: '[]' })
    expect(await suggestWorktreeSetup('w1', '')).toEqual({
      files: [],
      truncated: false,
    })
  })

  it('a proposal without its repository name', async () => {
    mockFetch({
      body: { id: 'p1', entry: VIEW, expiresAt: '2026-11-29T10:15:00Z' },
    })
    const p = await getWorktreeSetupProposal()
    expect(p?.repoName).toBe('')
  })

  it('a refused read of the setup or of a run throws its code', async () => {
    mockFetch({
      status: 403,
      body: { code: 'view_only', error: 'view-only device' },
    })
    await expect(getWorktreeSetup('w1')).rejects.toMatchObject({
      code: 'view_only',
    })
    mockFetch({
      status: 404,
      body: { code: 'not_found', error: 'no such run' },
    })
    await expect(getSetupRun('0123456789abcdef')).rejects.toMatchObject({
      code: 'not_found',
    })
  })
})
