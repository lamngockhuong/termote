import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setCurrentMachineForTest } from '../utils/api-base'
import {
  AgentRequestError,
  answerAgentPrompt,
  applyChange,
  blockUnknownLan,
  checkFileDownload,
  closeGroup,
  closePane,
  closeTab,
  createFile,
  createGroup,
  createPairingCode,
  createTab,
  createTemplate,
  createUserTask,
  createWorktree,
  deleteFile,
  deleteTemplate,
  deleteTrashEntry,
  deleteUserTask,
  emptyTrash,
  fetchActivity,
  fetchAgentCommands,
  fetchAgentHistory,
  fetchAgentPrompt,
  fetchAgentStartFlags,
  fetchClaudeHookState,
  fetchCommitDiff,
  fetchDevices,
  fetchFileBlame,
  fetchFileContent,
  fetchFileDiff,
  fetchFileDocument,
  fetchFileDownload,
  fetchFileHash,
  fetchFileImage,
  fetchFilesTree,
  fetchGitChanges,
  fetchHealth,
  fetchHistoryTranscript,
  fetchHostStats,
  fetchLanNetwork,
  fetchLastCommit,
  fetchMachineHealth,
  fetchMachines,
  fetchMuxUpdate,
  fetchOverview,
  fetchPaneText,
  fetchPlanLimits,
  fetchSettingsProposal,
  fetchSignins,
  fetchSnapshot,
  fetchSubagents,
  fetchSubagentTranscript,
  fetchTaskRun,
  fetchTasks,
  fetchTemplates,
  fetchTerminalToken,
  fetchTouchedFiles,
  fetchTranscript,
  fetchTrash,
  fetchUserTasks,
  findFiles,
  forgetLanNetwork,
  getPushKey,
  importTemplates,
  interruptAgent,
  listNestedRepos,
  listRecentGroups,
  listWorktrees,
  logout,
  MUX_UPDATE_TIMEOUT_MS,
  moveGroup,
  moveTab,
  onViewOnlyRefusal,
  openInWindows,
  openMentionedFile,
  openWorktree,
  PlanLimitsError,
  previewTemplateImport,
  REQUEST_TIMEOUT_MS,
  RESUME_REQUEST_TIMEOUT_MS,
  RequestError,
  refreshPlanLimits,
  removeRecentGroup,
  removeWorktree,
  renameFile,
  renameGroup,
  renamePane,
  renameTab,
  resizePane,
  restoreFile,
  resumeAgentSession,
  retryMachine,
  revokeDevice,
  revokeOtherSignins,
  revokeSignin,
  runMuxUpdate,
  runTask,
  runTermoteUpdate,
  SAVE_TIMEOUT_MS,
  saveAgentStartFlags,
  saveFileContent,
  scrollPane,
  searchFiles,
  selectTab,
  sendAgentMessage,
  sendKeys,
  setClaudeHook,
  setPlanLimitsConsent,
  setPlanLimitsStatusline,
  signInUrl,
  splitPane,
  startAgent,
  submitAgentDraft,
  subscribePush,
  swapPane,
  TASK_RUN_TIMEOUT_MS,
  trustLanNetwork,
  typeKeys,
  unsubscribePush,
  updateTemplate,
  updateUserTask,
  WORKTREE_REQUEST_TIMEOUT_MS,
  zoomPane,
} from './use-mux-api'

// Helper: create a mock fetch that captures calls and returns responses
function mockFetch(...responses: Array<{ body: unknown; status?: number }>) {
  const calls: Array<{ url: string; init?: RequestInit }> = []
  let callIndex = 0
  const spy = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = typeof input === 'string' ? input : input.toString()
    calls.push({ url, init })
    const resp = responses[Math.min(callIndex++, responses.length - 1)]
    return new Response(JSON.stringify(resp.body), {
      status: resp.status ?? 200,
    })
  })
  vi.stubGlobal('fetch', spy)
  return { spy, calls }
}

describe('mux API client', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  const JSON_HEADERS = { 'Content-Type': 'application/json' }
  const tab = (id: string, name: string, active = false) => ({
    id,
    name,
    active,
    panes: [{ id, active }],
  })

  it('fetchSnapshot returns the snapshot', async () => {
    const snap = {
      apiVersion: 1,
      backend: 'tmux',
      caps: { clientSideSelect: false, copyMode: true },
      groups: [{ id: 'main', name: 'main', tabs: [tab('0', 'shell', true)] }],
    }
    const { calls } = mockFetch({ body: snap })
    expect(await fetchSnapshot()).toEqual(snap)
    expect(calls[0].url).toBe('/api/mux/snapshot')
  })

  it("reads the open machine's routes through this server, this server's own here", async () => {
    setCurrentMachineForTest('0123456789abcdef')
    try {
      const { calls } = mockFetch({ body: { groups: [] } })
      await fetchSnapshot()
      expect(calls[0].url).toBe('/api/machines/0123456789abcdef/mux/snapshot')
      mockFetch({
        body: { machines: [{ id: 'x', label: 'X', status: 'online' }] },
      })
      const { machines } = await fetchMachines()
      expect(machines).toHaveLength(1)
    } finally {
      setCurrentMachineForTest('')
    }
  })

  it('fetchMachines reads this server, an odd answer as none', async () => {
    const { calls } = mockFetch({ body: {} })
    expect(await fetchMachines()).toEqual({
      machines: [],
      lanNetwork: undefined,
    })
    expect(calls[0].url).toBe('/api/mux/machines')
    mockFetch({
      body: { machines: [], lanNetwork: { id: 'n1', trust: 'ok' } },
    })
    expect((await fetchMachines()).lanNetwork).toEqual({
      id: 'n1',
      trust: 'ok',
      noAuth: false,
      blocking: false,
    })
    mockFetch({ status: 404, body: { error: 'not found' } })
    await expect(fetchMachines()).rejects.toMatchObject({ status: 404 })
  })

  it("reads this server's LAN networks, whatever machine is open", async () => {
    setCurrentMachineForTest('0123456789abcdef')
    try {
      const { calls } = mockFetch({ body: { state: 'trusted', block: true } })
      expect(await fetchLanNetwork()).toMatchObject({
        state: 'trusted',
        block: true,
        networks: [],
      })
      expect(calls[0].url).toBe('/api/mux/lan-network')
    } finally {
      setCurrentMachineForTest('')
    }
  })

  it('shows no LAN networks of a server without them, unless blocking is saved', async () => {
    mockFetch({ status: 404, body: { error: 'not found' } })
    expect(await fetchLanNetwork()).toBeNull()
    // LAN access off, or the container
    mockFetch({ status: 501, body: { code: 'unsupported' } })
    expect(await fetchLanNetwork()).toBeNull()
    mockFetch({ status: 501, body: { code: 'unsupported', block: true } })
    expect(await fetchLanNetwork()).toMatchObject({
      state: 'unsupported',
      block: true,
    })
    mockFetch({ status: 403, body: { code: 'view_only', error: 'x' } })
    await expect(fetchLanNetwork()).rejects.toMatchObject({ status: 403 })
  })

  it('changes the LAN networks of this server', async () => {
    const { calls } = mockFetch({ body: { state: 'trusted', block: false } })
    await trustLanNetwork('n1')
    await blockUnknownLan(true)
    await forgetLanNetwork('a/b')
    expect(calls.map((c) => [c.init?.method, c.url, c.init?.body])).toEqual([
      ['POST', '/api/mux/lan-network/trust', '{"id":"n1"}'],
      ['POST', '/api/mux/lan-network/block', '{"enabled":true}'],
      ['DELETE', '/api/mux/lan-network/trusted/a%2Fb', undefined],
    ])
    for (const c of calls) expect(c.init?.headers).toEqual(JSON_HEADERS)
    mockFetch({ status: 409, body: { code: 'network_changed', error: 'x' } })
    await expect(trustLanNetwork('n1')).rejects.toMatchObject({
      code: 'network_changed',
    })
  })

  it("retryMachine asks this server's route, whatever machine is open", async () => {
    setCurrentMachineForTest('0123456789abcdef')
    try {
      const { calls } = mockFetch({ body: { status: 'online' } })
      expect(await retryMachine('fedcba9876543210')).toBe('online')
      expect(calls[0].url).toBe('/api/mux/machines/retry')
      expect(calls[0].init?.method).toBe('POST')
      expect(JSON.parse(String(calls[0].init?.body))).toEqual({
        id: 'fedcba9876543210',
      })
    } finally {
      setCurrentMachineForTest('')
    }
    mockFetch({ body: {} })
    expect(await retryMachine('x')).toBe('offline')
    mockFetch({ status: 404, body: { code: 'machine_unknown', error: 'x' } })
    await expect(retryMachine('x')).rejects.toMatchObject({
      status: 404,
      code: 'machine_unknown',
    })
  })

  it("fetchSettingsProposal reads this server's, whatever machine is open", async () => {
    setCurrentMachineForTest('0123456789abcdef')
    try {
      const p = {
        id: 'abc',
        expiresAt: '2026-11-09T12:00:00Z',
        values: { editorVim: true },
      }
      const { calls } = mockFetch({ body: p })
      expect(await fetchSettingsProposal()).toEqual(p)
      expect(calls[0].url).toBe('/api/mux/settings/proposal')
    } finally {
      setCurrentMachineForTest('')
    }
    mockFetch({ status: 404, body: { code: 'not_found' } })
    expect(await fetchSettingsProposal()).toBeNull()
    for (const body of [
      {},
      { id: 'a', expiresAt: 'x', values: [] },
      { id: 'a', expiresAt: 'x', values: null },
      { id: 'a', expiresAt: 1, values: {} },
      { id: 'a', expiresAt: 'x', values: 'v' },
    ]) {
      mockFetch({ body })
      expect(await fetchSettingsProposal()).toBeNull()
    }
    mockFetch({ status: 403, body: { error: 'origin not allowed' } })
    await expect(fetchSettingsProposal()).rejects.toMatchObject({ status: 403 })
  })

  it('opens the sign-in page with the current path when the session ended', async () => {
    window.history.replaceState(null, '', '/?view=chat&pane=%251#x')
    // The app's badge goes too: no count left for the next user
    const clearAppBadge = vi.fn(async () => {})
    Object.defineProperty(navigator, 'setAppBadge', {
      configurable: true,
      value: vi.fn(),
    })
    Object.defineProperty(navigator, 'clearAppBadge', {
      configurable: true,
      value: clearAppBadge,
    })
    for (const read of [fetchSnapshot, fetchHealth]) {
      mockFetch({ body: 'Unauthorized', status: 401 })
      const signIn = vi.fn()
      await expect(read(signIn)).rejects.toMatchObject({
        status: 401,
        code: 'unauthorized',
      })
      expect(signIn).toHaveBeenCalledWith(
        '/login?next=%2F%3Fview%3Dchat%26pane%3D%25251%23x',
      )
    }
    Reflect.deleteProperty(navigator, 'setAppBadge')
    Reflect.deleteProperty(navigator, 'clearAppBadge')
    expect(clearAppBadge).toHaveBeenCalledTimes(2)
    window.history.replaceState(null, '', '/')
  })

  it('signs in through a page load by default', async () => {
    mockFetch({ body: 'Unauthorized', status: 401 })
    const assign = vi.fn()
    const real = window.location
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { pathname: '/', search: '', hash: '', assign },
    })
    try {
      await expect(fetchSnapshot()).rejects.toMatchObject({ status: 401 })
      expect(assign).toHaveBeenCalledWith('/login?next=%2F')
    } finally {
      Object.defineProperty(window, 'location', {
        configurable: true,
        value: real,
      })
    }
  })

  it('fetchSnapshot rejects a failed read instead of returning its body', async () => {
    mockFetch({ body: { error: 'mux command failed' }, status: 500 })
    await expect(fetchSnapshot()).rejects.toMatchObject({
      status: 500,
      message: 'mux command failed',
    })
  })

  it('fetchHealth reads the health route', async () => {
    const { calls } = mockFetch({ body: { status: 'ok', apiVersion: 1 } })
    expect(await fetchHealth()).toEqual({ status: 'ok', apiVersion: 1 })
    expect(calls[0].url).toBe('/api/mux/health')
    expect(calls[0].init?.signal).toBeInstanceOf(AbortSignal)
  })

  it("fetchMachineHealth reads the open machine's health, and rejects a refused read", async () => {
    setCurrentMachineForTest('0123456789abcdef')
    try {
      const { calls } = mockFetch(
        { body: { version: '2.40.0', install: 'release' } },
        { body: { error: 'offline', code: 'machine_offline' }, status: 502 },
      )
      expect(await fetchMachineHealth()).toEqual({
        version: '2.40.0',
        install: 'release',
      })
      expect(calls[0].url).toBe('/api/machines/0123456789abcdef/mux/health')
      expect(calls[0].init?.signal).toBeInstanceOf(AbortSignal)
      await expect(fetchMachineHealth()).rejects.toMatchObject({ status: 502 })
    } finally {
      setCurrentMachineForTest('')
    }
  })

  it('fetchSnapshot gives up on a reply that never arrives', async () => {
    const timedOut = AbortSignal.abort(
      new DOMException('signal timed out', 'TimeoutError'),
    )
    const timeout = vi.spyOn(AbortSignal, 'timeout').mockReturnValue(timedOut)
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
        throw init?.signal?.reason
      }),
    )
    await expect(fetchSnapshot()).rejects.toMatchObject({
      name: 'TimeoutError',
    })
    expect(timeout).toHaveBeenCalledWith(REQUEST_TIMEOUT_MS)
  })

  it('logout posts JSON to the logout route and reads its status', async () => {
    const calls: Array<{ url: string; init?: RequestInit }> = []
    const statuses = [204, 404]
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        calls.push({ url, init })
        return new Response(null, { status: statuses[calls.length - 1] })
      }),
    )
    expect(await logout()).toBe(true)
    expect(calls[0].url).toBe('/api/mux/logout')
    expect(calls[0].init?.method).toBe('POST')
    expect(calls[0].init?.headers).toEqual(JSON_HEADERS)
    expect(calls[0].init?.body).toBe('{}')
    expect(calls[0].init?.signal).toBeInstanceOf(AbortSignal)
    expect(await logout()).toBe(false)
  })

  it('reads the push key', async () => {
    const { calls } = mockFetch({ body: { publicKey: 'BKEY' } })
    expect(await getPushKey()).toBe('BKEY')
    expect(calls[0].url).toBe('/api/mux/push/key')
    expect(calls[0].init?.signal).toBeInstanceOf(AbortSignal)
    mockFetch({ body: { error: 'x', code: 'push_unavailable' }, status: 503 })
    await expect(getPushKey()).rejects.toMatchObject({
      status: 503,
      code: 'push_unavailable',
    })
  })

  it('subscribes and unsubscribes this device for push', async () => {
    const { calls } = mockFetch({ body: { ok: true } })
    const keys = { p256dh: 'P', auth: 'A' }
    await subscribePush({ endpoint: 'https://e', keys, expirationTime: null })
    await subscribePush(
      { endpoint: 'https://e', keys, expirationTime: null },
      { doneMode: 'long' },
    )
    await unsubscribePush('https://e')
    expect(calls.map((c) => [c.url, c.init?.method, c.init?.body])).toEqual([
      // No mode: the server keeps the one it has
      [
        '/api/mux/push/subscribe',
        'POST',
        JSON.stringify({ endpoint: 'https://e', keys }),
      ],
      [
        '/api/mux/push/subscribe',
        'POST',
        JSON.stringify({ endpoint: 'https://e', keys, doneMode: 'long' }),
      ],
      [
        '/api/mux/push/subscribe',
        'DELETE',
        JSON.stringify({ endpoint: 'https://e' }),
      ],
    ])
    expect(calls[0].init?.headers).toEqual(JSON_HEADERS)
    mockFetch({ body: { error: 'x', code: 'invalid_keys' }, status: 400 })
    await expect(subscribePush({ endpoint: 'https://e' })).rejects.toThrow(
      RequestError,
    )
  })

  it('selectTab sends JSON POST to the tab select route', async () => {
    const { calls } = mockFetch({ body: { ok: true } })
    expect(await selectTab('1')).toBe(true)
    expect(calls[0].url).toBe('/api/mux/tabs/1/select')
    expect(calls[0].init?.method).toBe('POST')
    expect(calls[0].init?.headers).toEqual(JSON_HEADERS)
    expect(calls[0].init?.body).toBeUndefined()
  })

  it('selectTab encodes ids containing ":"', async () => {
    const { calls } = mockFetch({ body: { ok: true } })
    await selectTab('w1M:t2')
    expect(calls[0].url).toBe('/api/mux/tabs/w1M%3At2/select')
  })

  it('createTab posts name and group in the JSON body', async () => {
    const { calls } = mockFetch({ body: { ok: true, id: '3' } })
    expect(await createTab('my session', 'main')).toBe('3')
    expect(calls[0].url).toBe('/api/mux/tabs')
    expect(calls[0].init?.method).toBe('POST')
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      groupId: 'main',
      name: 'my session',
    })
  })

  it('createTab without name sends an empty object', async () => {
    const { calls } = mockFetch({ body: { ok: true } })
    expect(await createTab()).toBe('')
    expect(calls[0].init?.body).toBe('{}')
  })

  it('createTab resolves to null when the server refuses', async () => {
    mockFetch({ body: { error: 'invalid tab name' } })
    expect(await createTab('bad name')).toBeNull()
  })

  it("createTab throws the server's message when no client is attached", async () => {
    mockFetch({
      status: 409,
      body: { error: 'open this Zellij session first', code: 'no_client' },
    })
    const err = await createTab('t', 'zbWFpbg').catch((e) => e)
    expect(err).toBeInstanceOf(RequestError)
    expect(err.code).toBe('no_client')
    expect(err.message).toBe('open this Zellij session first')
  })

  it('createTab names the refusal itself when the server gives no message', async () => {
    mockFetch({ status: 409, body: { code: 'no_client' } })
    const err = await createTab('t').catch((e) => e)
    expect(err.message).toBe('no client attached')
  })

  it('closeTab sends JSON DELETE', async () => {
    const { calls } = mockFetch({ body: { ok: true } })
    expect(await closeTab('2')).toBe(true)
    expect(calls[0].url).toBe('/api/mux/tabs/2')
    expect(calls[0].init?.method).toBe('DELETE')
    expect(calls[0].init?.headers).toEqual(JSON_HEADERS)
  })

  it('closePane sends JSON DELETE to the encoded pane', async () => {
    const { calls } = mockFetch({ body: { ok: true } })
    expect(await closePane('w1:p2')).toBe(true)
    expect(calls[0].url).toBe('/api/mux/panes/w1%3Ap2')
    expect(calls[0].init?.method).toBe('DELETE')
    expect(calls[0].init?.headers).toEqual(JSON_HEADERS)
  })

  it('renameTab sends PATCH with name in body', async () => {
    const { calls } = mockFetch({ body: { ok: true } })
    expect(await renameTab('1', 'new name')).toBe(true)
    expect(calls[0].url).toBe('/api/mux/tabs/1')
    expect(calls[0].init?.method).toBe('PATCH')
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      name: 'new name',
    })
  })

  it('closeTab and renameTab send the key; a changed tab throws', async () => {
    const { calls } = mockFetch({ body: { ok: true } })
    expect(await closeTab('2', '@5')).toBe(true)
    expect(calls[0].url).toBe('/api/mux/tabs/2?key=%405')
    expect(await renameTab('2', 'x', '@5')).toBe(true)
    expect(JSON.parse(calls[1].init?.body as string)).toEqual({
      name: 'x',
      key: '@5',
    })
    mockFetch({
      body: { error: 'the tab changed', code: 'changed' },
      status: 409,
    })
    await expect(closeTab('2', '@5')).rejects.toMatchObject({
      status: 409,
      code: 'changed',
    })
  })

  it('moveTab and moveGroup post the index; a refusal throws its code', async () => {
    const { calls } = mockFetch(
      { body: { ok: true, id: '$3:0' } },
      { body: { ok: true } },
      { body: { ok: true, id: 'w2' } },
    )
    expect(await moveTab('$3:2', 0)).toBe('$3:0')
    expect(calls[0].url).toBe('/api/mux/tabs/%243%3A2/move')
    expect(calls[0].init?.method).toBe('POST')
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({ index: 0 })
    expect(await moveTab('w1:t2', 1)).toBe('w1:t2')
    await moveGroup('w2', 3)
    expect(calls[2].url).toBe('/api/mux/groups/w2/move')
    expect(JSON.parse(calls[2].init?.body as string)).toEqual({ index: 3 })
    mockFetch({ body: { error: 'x', code: 'busy' }, status: 503 })
    await expect(moveGroup('w2', 0)).rejects.toMatchObject({ code: 'busy' })
  })

  it('write calls report false when server does not return ok', async () => {
    mockFetch({ body: { error: 'invalid tab id' }, status: 400 })
    expect(await renameTab('-x', 'y')).toBe(false)
  })

  it('sendKeys posts keys to the pane route', async () => {
    const { calls } = mockFetch({ body: { ok: true } })
    expect(await sendKeys('0', 'ls -la')).toBe(true)
    expect(calls[0].url).toBe('/api/mux/panes/0/keys')
    expect(calls[0].init?.method).toBe('POST')
    expect(calls[0].init?.headers).toEqual(JSON_HEADERS)
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      keys: 'ls -la',
    })
  })

  it('typeKeys tells keys typed from keys refused and from an unknown outcome', async () => {
    const { calls } = mockFetch(
      { body: { ok: true } },
      { body: { error: 'keys too long' }, status: 400 },
      { body: { error: 'mux command failed' }, status: 500 },
    )
    expect(await typeKeys('w1:p2', 'ls\r')).toBe('typed')
    expect(calls[0].url).toBe('/api/mux/panes/w1%3Ap2/keys')
    expect(calls[0].init?.method).toBe('POST')
    expect(calls[0].init?.headers).toEqual(JSON_HEADERS)
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({ keys: 'ls\r' })
    expect(await typeKeys('w1:p2', 'x')).toBe('refused')
    expect(await typeKeys('w1:p2', 'x')).toBe('unknown')
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        throw new TypeError('network')
      }),
    )
    expect(await typeKeys('w1:p2', 'x')).toBe('unknown')
  })

  it('scrollPane posts the rows to the pane route', async () => {
    const { calls } = mockFetch({ body: { ok: true } })
    expect(await scrollPane('w1:p2', -5)).toBe(true)
    expect(calls[0].url).toBe('/api/mux/panes/w1%3Ap2/scroll')
    expect(calls[0].init?.method).toBe('POST')
    expect(calls[0].init?.headers).toEqual(JSON_HEADERS)
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({ lines: -5 })
  })

  it('fetchPaneText reads the pane text route, and throws its refusal', async () => {
    const reply = { text: 'a\nb', lines: 2, truncated: false }
    const { calls } = mockFetch(
      { body: reply },
      { body: { error: 'view only', code: 'view_only' }, status: 403 },
    )
    const ctrl = new AbortController()
    expect(await fetchPaneText('w1:p2', 1000, ctrl.signal)).toEqual(reply)
    expect(calls[0].url).toBe('/api/mux/panes/w1%3Ap2/text?lines=1000')
    expect(calls[0].init?.signal).toBe(ctrl.signal)
    await expect(fetchPaneText('w1:p2', 5)).rejects.toMatchObject({
      status: 403,
      code: 'view_only',
    })
  })

  it('fetchTerminalToken uses the stream-token route', async () => {
    const { calls } = mockFetch({ body: { token: 'abc123' } })
    await fetchTerminalToken()
    expect(calls[0].url).toBe('/api/mux/stream-token')
  })

  it('fetchTerminalToken returns token string', async () => {
    mockFetch({ body: { token: 'abc123' } })
    const token = await fetchTerminalToken()
    expect(token).toBe('abc123')
  })

  it('fetchTerminalToken retries on 503', async () => {
    const { spy } = mockFetch(
      { body: {}, status: 503 },
      { body: { token: 'retry-ok' }, status: 200 },
    )
    const token = await fetchTerminalToken()
    expect(token).toBe('retry-ok')
    expect(spy).toHaveBeenCalledTimes(2)
  })

  it('fetchTerminalToken throws on non-retryable error', async () => {
    mockFetch({ body: {}, status: 401 })
    await expect(fetchTerminalToken()).rejects.toThrow(
      'Token request failed: 401',
    )
  })

  it('fetchTerminalToken throws after max retries', async () => {
    const { spy } = mockFetch({ body: {}, status: 503 })
    await expect(fetchTerminalToken()).rejects.toThrow(
      'Token request failed: 503',
    )
    expect(spy).toHaveBeenCalledTimes(3)
  })
})

describe('group API client', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('creates, renames and closes a group with JSON writes', async () => {
    const { calls } = mockFetch(
      { body: { ok: true, id: '$3' } },
      { body: { ok: true } },
      { body: { ok: true } },
    )
    expect(await createGroup('api', '/srv/api')).toBe('$3')
    await renameGroup('$3', 'web')
    await closeGroup('$3')
    expect(calls.map((c) => [c.url, c.init?.method, c.init?.body])).toEqual([
      ['/api/mux/groups', 'POST', '{"name":"api","cwd":"/srv/api"}'],
      ['/api/mux/groups/%243', 'PATCH', '{"name":"web"}'],
      ['/api/mux/groups/%243', 'DELETE', undefined],
    ])
    expect(
      (calls[0].init!.headers as Record<string, string>)['Content-Type'],
    ).toBe('application/json')
  })

  it('sends an empty directory for the home directory', async () => {
    const { calls } = mockFetch({ body: { ok: true } })
    expect(await createGroup('home')).toBe('')
    expect(calls[0].init?.body).toBe('{"name":"home","cwd":""}')
  })

  it('throws the server code, or none from a guard', async () => {
    mockFetch({
      body: { error: 'no such directory', code: 'not_found' },
      status: 400,
    })
    await expect(createGroup('a', '/nope')).rejects.toMatchObject({
      status: 400,
      code: 'not_found',
      message: 'no such directory',
    })
    mockFetch({ body: { error: 'forbidden' }, status: 403 })
    const err = await closeGroup('w1').catch((e) => e)
    expect(err).toBeInstanceOf(RequestError)
    expect(err.code).toBe('')
  })

  it('lists and removes the recent groups', async () => {
    const groups = [{ id: '0123456789abcdef', name: 'api', cwd: '/srv/api' }]
    const { calls } = mockFetch(
      { body: { groups, readOnly: false } },
      { body: { groups: [], readOnly: true } },
      { body: {} },
      { body: { ok: true } },
    )
    expect(await listRecentGroups()).toEqual({ groups, readOnly: false })
    expect(await listRecentGroups()).toEqual({ groups: [], readOnly: true })
    expect(await listRecentGroups()).toEqual({ groups: [], readOnly: false })
    await removeRecentGroup('0123456789abcdef')
    expect(calls.map((c) => [c.url, c.init?.method])).toEqual([
      ['/api/mux/recent-groups', undefined],
      ['/api/mux/recent-groups', undefined],
      ['/api/mux/recent-groups', undefined],
      ['/api/mux/recent-groups/0123456789abcdef', 'DELETE'],
    ])
  })

  it('throws the server code of a refused recent groups request', async () => {
    mockFetch({
      body: { error: 'view-only device', code: 'view_only' },
      status: 403,
    })
    await expect(listRecentGroups()).rejects.toMatchObject({
      status: 403,
      code: 'view_only',
    })
    mockFetch({
      body: { error: 'no such recent group', code: 'unknown_recent' },
      status: 404,
    })
    const err = await removeRecentGroup('x/y').catch((e) => e)
    expect(err).toBeInstanceOf(RequestError)
    expect(err.code).toBe('unknown_recent')
  })
})

describe('pane layout API client', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('posts each action as JSON to the pane, its id encoded', async () => {
    const { calls } = mockFetch(
      { body: { ok: true, id: '%9' } },
      { body: { ok: true, id: 'w1:p2' } },
      { body: { ok: true } },
      { body: { ok: true } },
      { body: { ok: true } },
      { body: { ok: true } },
    )
    expect(await splitPane('%3', 'right')).toBe('%9')
    expect(await splitPane('w1:p1', 'down', '/srv')).toBe('w1:p2')
    await zoomPane('%3', 'toggle')
    await swapPane('%3', 'next')
    await resizePane('%3', 'left', 5)
    expect(await splitPane('%3', 'down')).toBe('')
    expect(calls.map((c) => [c.url, c.init?.method, c.init?.body])).toEqual([
      ['/api/mux/panes/%253/split', 'POST', '{"direction":"right"}'],
      [
        '/api/mux/panes/w1%3Ap1/split',
        'POST',
        '{"direction":"down","cwd":"/srv"}',
      ],
      ['/api/mux/panes/%253/zoom', 'POST', '{"mode":"toggle"}'],
      ['/api/mux/panes/%253/swap', 'POST', '{"direction":"next"}'],
      ['/api/mux/panes/%253/resize', 'POST', '{"direction":"left","amount":5}'],
      ['/api/mux/panes/%253/split', 'POST', '{"direction":"down"}'],
    ])
  })

  it('renames a pane with a JSON PATCH, a refusal throwing its code', async () => {
    const { calls } = mockFetch(
      { body: { ok: true } },
      { status: 400, body: { error: 'invalid name', code: 'invalid_name' } },
    )
    await renamePane('w1:p1', 'api')
    await expect(renamePane('%3', '')).rejects.toMatchObject({
      code: 'invalid_name',
    })
    expect(calls.map((c) => [c.url, c.init?.method, c.init?.body])).toEqual([
      ['/api/mux/panes/w1%3Ap1', 'PATCH', '{"name":"api"}'],
      ['/api/mux/panes/%253', 'PATCH', '{"name":""}'],
    ])
  })

  it('throws the server code', async () => {
    mockFetch({
      body: { error: 'no pane on that side', code: 'no_neighbor' },
      status: 409,
    })
    await expect(swapPane('%3', 'next')).rejects.toMatchObject({
      status: 409,
      code: 'no_neighbor',
    })
  })
})

describe('fetchActivity', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('reads every kept event, then the ones after a cursor', async () => {
    const page = { events: [], latest: 4, oldest: 1, serverNow: 'now' }
    const { calls } = mockFetch({ body: page }, { body: page })
    expect(await fetchActivity()).toEqual(page)
    await fetchActivity(4)
    expect(calls.map((c) => c.url)).toEqual([
      '/api/mux/activity',
      '/api/mux/activity?after=4',
    ])
  })

  it('throws the coded error of a refused read', async () => {
    mockFetch({
      body: { error: 'after must be…', code: 'invalid_after' },
      status: 400,
    })
    const err = await fetchActivity(-1).catch((e) => e)
    expect(err).toBeInstanceOf(RequestError)
    expect(err.code).toBe('invalid_after')
  })
})

describe('fetchOverview', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('reads every agent summary at once', async () => {
    const body = { serverNow: 'now', panes: [{ paneId: 'p', key: 'k' }] }
    const { calls } = mockFetch({ body })
    expect(await fetchOverview()).toEqual(body)
    expect(calls[0].url).toBe('/api/mux/overview')
  })

  it('reads one pane alone', async () => {
    const { calls } = mockFetch({ body: { serverNow: 'now', panes: [] } })
    await fetchOverview('%3 x')
    expect(calls[0].url).toBe('/api/mux/overview?pane=%253%20x')
  })

  it('asks for the plan limits only when told to', async () => {
    const { calls } = mockFetch({ body: { serverNow: 'now', panes: [] } })
    await fetchOverview(undefined, true)
    await fetchOverview('p1', true)
    expect(calls[0].url).toBe('/api/mux/overview?limits=1')
    expect(calls[1].url).toBe('/api/mux/overview?pane=p1&limits=1')
  })

  it('asks for the accounts alone', async () => {
    const { calls } = mockFetch({ body: { serverNow: 'now', panes: [] } })
    await fetchOverview(undefined, true, true)
    expect(calls[0].url).toBe('/api/mux/overview?limits=1&only=accounts')
  })

  it('throws on a refused read', async () => {
    mockFetch({ body: { error: 'cross-site request rejected' }, status: 403 })
    const err = await fetchOverview().catch((e) => e)
    expect(err).toBeInstanceOf(RequestError)
    expect(err.status).toBe(403)
  })
})

describe('plan limits', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('reads the state, and throws on a refused read', async () => {
    const { calls } = mockFetch({ body: { os: 'linux', full: true } })
    expect(await fetchPlanLimits()).toEqual({ os: 'linux', full: true })
    expect(calls[0].url).toBe('/api/mux/plan-limits')
    mockFetch({ body: { error: 'origin not allowed' }, status: 403 })
    expect(await fetchPlanLimits().catch((e) => e)).toBeInstanceOf(RequestError)
  })

  it('posts the consent, the status line and a refresh', async () => {
    const { calls } = mockFetch(
      { body: { os: 'linux' } },
      { body: { results: [{ key: 'k', outcome: 'installed' }] } },
      { body: { ok: true } },
    )
    expect(await setPlanLimitsConsent(true)).toEqual({ os: 'linux' })
    expect(await setPlanLimitsStatusline(false, ['k'])).toEqual([
      { key: 'k', outcome: 'installed' },
    ])
    await refreshPlanLimits()
    expect(calls.map((c) => [c.url, c.init?.body])).toEqual([
      ['/api/mux/plan-limits/consent', '{"enabled":true,"dirs":[]}'],
      ['/api/mux/plan-limits/statusline', '{"enabled":false,"dirs":["k"]}'],
      ['/api/mux/plan-limits/refresh', '{}'],
    ])
  })

  it("reads and changes Claude Code questions' hook", async () => {
    const state = {
      available: true,
      full: true,
      enabled: true,
      dirs: [],
      pendingDirs: [],
    }
    const { calls } = mockFetch(
      { body: state },
      { body: { results: [], state } },
      { body: { results: [], state } },
    )
    expect(await fetchClaudeHookState()).toEqual(state)
    expect(await setClaudeHook(true)).toEqual({ results: [], state })
    await setClaudeHook(false, ['k'])
    expect(calls.map((c) => [c.url, c.init?.body])).toEqual([
      ['/api/mux/claude-hook/state', undefined],
      ['/api/mux/claude-hook/settings', '{"enabled":true,"dirs":[]}'],
      ['/api/mux/claude-hook/settings', '{"enabled":false,"dirs":["k"]}'],
    ])
    mockFetch({ body: { error: 'not found' }, status: 404 })
    await expect(fetchClaudeHookState()).rejects.toThrow()
  })

  it('throws a refusal by its code, or the generic one', async () => {
    mockFetch({ body: { code: 'plan_limits_off', error: 'off' }, status: 409 })
    const err = await refreshPlanLimits().catch((e) => e)
    expect(err).toBeInstanceOf(PlanLimitsError)
    expect(err.code).toBe('plan_limits_off')
    mockFetch({ body: { error: 'invalid JSON body' }, status: 400 })
    expect((await setPlanLimitsConsent(false).catch((e) => e)).code).toBe(
      'plan_limits_failed',
    )
  })
})

describe('fetchHostStats', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('reads the host sample', async () => {
    const body = { scope: 'host', history: [] }
    const { calls } = mockFetch({ body })
    expect(await fetchHostStats()).toEqual(body)
    expect(calls[0].url).toBe('/api/mux/system')
  })

  it('throws on a refused read', async () => {
    mockFetch({ body: { error: 'origin not allowed' }, status: 403 })
    const err = await fetchHostStats().catch((e) => e)
    expect(err).toBeInstanceOf(RequestError)
    expect(err.status).toBe(403)
  })
})

describe('fetchSubagents', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it("reads the pane's subagent tree", async () => {
    const body = {
      nodes: [{ id: 'a1', type: 't', status: 'done', depth: 1, children: [] }],
    }
    const { calls } = mockFetch({ body })
    expect(await fetchSubagents('%3')).toEqual(body)
    expect(calls[0].url).toBe('/api/mux/panes/%253/agent/subagents')
  })

  it('throws on a pane without an agent', async () => {
    mockFetch({ body: { error: 'no agent session in this pane' }, status: 404 })
    const err = await fetchSubagents('p').catch((e) => e)
    expect(err).toBeInstanceOf(RequestError)
    expect(err.status).toBe(404)
  })
})

describe('fetchSubagentTranscript', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it("reads one subagent's conversation, forward or older", async () => {
    const body = { entries: [], cursor: 'c2', reset: false }
    const { calls } = mockFetch({ body })
    expect(await fetchSubagentTranscript('%3', 'a1')).toEqual(body)
    await fetchSubagentTranscript('%3', 'a1', { cursor: 'c1' })
    await fetchSubagentTranscript('%3', 'a1', { before: 'b1' })
    expect(calls.map((c) => c.url)).toEqual([
      '/api/mux/panes/%253/agent/subagents/a1/transcript',
      '/api/mux/panes/%253/agent/subagents/a1/transcript?cursor=c1',
      '/api/mux/panes/%253/agent/subagents/a1/transcript?before=b1',
    ])
  })

  it('keeps the code of a refusal, with no toast for view-only', async () => {
    const seen = vi.fn()
    const off = onViewOnlyRefusal(seen)
    mockFetch(
      {
        body: { error: 'no such session', code: 'session_not_found' },
        status: 404,
      },
      { body: { error: 'view-only device', code: 'view_only' }, status: 403 },
    )
    const gone = await fetchSubagentTranscript('p', 'a1').catch((e) => e)
    expect(gone).toBeInstanceOf(RequestError)
    expect([gone.status, gone.code]).toEqual([404, 'session_not_found'])
    const refused = await fetchSubagentTranscript('p', 'a1').catch((e) => e)
    expect([refused.status, refused.code]).toEqual([403, 'view_only'])
    expect(seen).not.toHaveBeenCalled()
    off()
  })
})

describe('fetchTouchedFiles', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it("reads the files of the pane's session, or of one of its history", async () => {
    const body = {
      files: [{ path: 'a.ts', sensitive: false }],
      skipped: 1,
      truncated: false,
    }
    const { calls } = mockFetch({ body })
    expect(await fetchTouchedFiles('%3')).toEqual(body)
    expect(calls[0].url).toBe('/api/mux/panes/%253/agent/touched')
    await fetchTouchedFiles('p', { agent: 'codex', id: 's1' })
    expect(calls[1].url).toBe(
      '/api/mux/panes/p/agent/touched?agent=codex&session=s1',
    )
  })

  it('throws what the server refused, without the view-only notice', async () => {
    mockFetch({
      body: { code: 'view_only', error: 'view-only device' },
      status: 403,
    })
    const err = await fetchTouchedFiles('p').catch((e) => e)
    expect(err).toBeInstanceOf(RequestError)
    expect(err.code).toBe('view_only')
  })
})

describe('worktree API client', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('lists, creates, opens and removes with JSON writes', async () => {
    const list = { repoName: 'repo', worktrees: [], branches: ['main'] }
    const { calls } = mockFetch(
      { body: list },
      { body: { ok: true, id: 'w2' } },
      { body: { ok: true, id: 'w3', alreadyOpen: true } },
      { body: { ok: true } },
    )
    expect(await listWorktrees('w1')).toEqual(list)
    const w = { groupId: 'w1', branch: 'feat/x', base: '', label: '' }
    expect(await createWorktree(w)).toEqual({ id: 'w2' })
    expect(await openWorktree('w1', 'old')).toBe('w3')
    await removeWorktree('w2', {
      force: false,
      path: '/wt/x',
      branch: 'feat/x',
    })
    expect(calls.map((c) => [c.url, c.init?.method, c.init?.body])).toEqual([
      ['/api/mux/worktrees?groupId=w1', undefined, undefined],
      ['/api/mux/worktrees', 'POST', JSON.stringify(w)],
      ['/api/mux/worktrees/open', 'POST', '{"groupId":"w1","branch":"old"}'],
      [
        '/api/mux/worktrees/w2',
        'DELETE',
        '{"force":false,"path":"/wt/x","branch":"feat/x"}',
      ],
    ])
  })

  it('reads the repositories a remove deletes, and takes only a whole answer', async () => {
    const { calls } = mockFetch({
      body: { repos: ['ig/a/'], total: 3, cut: true },
    })
    expect(await listNestedRepos('$1')).toEqual({
      repos: ['ig/a/'],
      total: 3,
      cut: true,
    })
    expect(calls[0].url).toBe('/api/mux/worktrees/%241/nested-repos')
    // Never fewer than it names
    mockFetch({ body: { repos: ['ig/a/'], total: 0, cut: false } })
    expect((await listNestedRepos('w2')).total).toBe(1)
    for (const body of [
      null,
      {},
      { repos: [1], total: 1, cut: false },
      { repos: [], cut: false },
      { repos: [], total: 0 },
    ]) {
      mockFetch({ body })
      await expect(listNestedRepos('w2')).rejects.toThrow('unexpected answer')
    }
    // A server older than the route
    mockFetch({ body: { error: 'not found' }, status: 404 })
    await expect(listNestedRepos('w2')).rejects.toBeInstanceOf(RequestError)
  })

  it('names a closed worktree by its branch, through a group of its repository', async () => {
    const { calls } = mockFetch(
      { body: { repos: [], total: 0, cut: false } },
      { body: { ok: true } },
    )
    await listNestedRepos('w1', 'feat/x')
    await removeWorktree('w1', {
      force: false,
      path: '/wt/x',
      branch: 'feat/x',
      closed: true,
    })
    expect(calls[0].url).toBe(
      '/api/mux/worktrees/w1/nested-repos?closed=feat%2Fx',
    )
    expect([calls[1].url, calls[1].init?.body]).toEqual([
      '/api/mux/worktrees/w1',
      '{"force":false,"path":"/wt/x","branch":"feat/x","closed":true}',
    ])
  })

  it('answers an empty id when the server sends none', async () => {
    mockFetch({ body: { ok: true } })
    expect(
      await createWorktree({ groupId: 'w1', branch: 'a', base: '', label: '' }),
    ).toEqual({ id: '' })
    mockFetch({ body: { ok: true } })
    expect(await openWorktree('w1', 'a')).toBe('')
  })

  it('throws the server code', async () => {
    mockFetch({ body: { error: 'x', code: 'not_git' }, status: 409 })
    await expect(listWorktrees('w1')).rejects.toMatchObject({
      code: 'not_git',
    })
    mockFetch({ body: { error: 'x', code: 'dirty' }, status: 409 })
    await expect(
      removeWorktree('w2', { force: false, path: '/p', branch: 'b' }),
    ).rejects.toMatchObject({ code: 'dirty' })
  })

  it('reports its own timeout or abort as unknown, and other failures as they are', async () => {
    for (const name of ['TimeoutError', 'AbortError']) {
      vi.stubGlobal(
        'fetch',
        vi.fn(async () => {
          throw new DOMException('gone', name)
        }),
      )
      await expect(
        createWorktree({ groupId: 'w1', branch: 'a', base: '', label: '' }),
      ).rejects.toMatchObject({ status: 0, code: 'unknown' })
    }
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        throw new TypeError('network')
      }),
    )
    await expect(openWorktree('w1', 'a')).rejects.toThrow('network')
    expect(WORKTREE_REQUEST_TIMEOUT_MS).toBe(75_000)
  })
})

describe('agent API client', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('reads a transcript with or without a position', async () => {
    const page = { agent: 'claude', entries: [], cursor: 'c', reset: true }
    const { calls } = mockFetch({ body: page })
    expect(await fetchTranscript('%3')).toEqual(page)
    await fetchTranscript('%3', { cursor: 'a b' })
    await fetchTranscript('%3', { before: 'x' })
    expect(calls.map((c) => c.url)).toEqual([
      '/api/mux/panes/%253/agent/transcript',
      '/api/mux/panes/%253/agent/transcript?cursor=a+b',
      '/api/mux/panes/%253/agent/transcript?before=x',
    ])
  })

  it('reads the session history and an old transcript', async () => {
    const { calls } = mockFetch({ body: { sessions: [], truncated: false } })
    expect(await fetchAgentHistory('%3')).toEqual({
      sessions: [],
      truncated: false,
    })
    await fetchAgentHistory('%3', { agent: 'codex', cursor: 'a b' })
    await fetchHistoryTranscript('%3', 'claude', 'id-1')
    await fetchHistoryTranscript('%3', 'codex', 'id/2', 'x')
    expect(calls.map((c) => c.url)).toEqual([
      '/api/mux/panes/%253/agent/history',
      '/api/mux/panes/%253/agent/history?agent=codex&cursor=a+b',
      '/api/mux/panes/%253/agent/history/id-1/transcript?agent=claude',
      '/api/mux/panes/%253/agent/history/id%2F2/transcript?agent=codex&before=x',
    ])
    // A refused read raises no view-only notice: the sheet says it in place
    mockFetch({ body: { code: 'view_only' }, status: 403 })
    await expect(fetchAgentHistory('1')).rejects.toMatchObject({
      code: 'view_only',
    })
    await expect(
      fetchHistoryTranscript('1', 'claude', 'x'),
    ).rejects.toMatchObject({ status: 403 })
  })

  it('resumes a session and reports where it already runs', async () => {
    const { calls } = mockFetch({ body: { ok: true, tabId: 't', paneId: 'p' } })
    expect(
      await resumeAgentSession('%3', {
        agent: 'claude',
        session: 'id',
        where: 'tab',
        fork: true,
      }),
    ).toMatchObject({ tabId: 't', paneId: 'p' })
    expect(calls[0].url).toBe('/api/mux/panes/%253/agent/resume')
    expect(calls[0].init?.method).toBe('POST')
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      agent: 'claude',
      session: 'id',
      where: 'tab',
      fork: true,
    })
    mockFetch({
      body: { code: 'session_live', tabId: 't9', paneId: 'p9' },
      status: 409,
    })
    await expect(
      resumeAgentSession('1', { agent: 'codex', session: 'id', where: 'here' }),
    ).rejects.toMatchObject({ code: 'session_live', tabId: 't9', paneId: 'p9' })
    mockFetch({ body: { code: 'x', paneId: 3 }, status: 409 })
    const err = await resumeAgentSession('1', {
      agent: 'codex',
      session: 'id',
      where: 'here',
    }).catch((e) => e)
    expect(err.paneId).toBeUndefined()
    expect(RESUME_REQUEST_TIMEOUT_MS).toBe(45_000)
  })

  it('turns a refusal into an AgentRequestError with its code', async () => {
    mockFetch({ body: { error: 'no agent session in this pane' }, status: 404 })
    const err = await fetchTranscript('1').catch((e) => e)
    expect(err).toBeInstanceOf(AgentRequestError)
    expect(err).toMatchObject({
      status: 404,
      code: '',
      message: 'no agent session in this pane',
    })
  })

  it('a refusal without a JSON body still has a status', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('oops', { status: 502 })),
    )
    const err = await fetchTranscript('1').catch((e) => e)
    expect(err).toMatchObject({
      status: 502,
      code: '',
      message: 'request failed: 502',
    })
  })

  it('interrupts with the cursor of the conversation shown', async () => {
    const calls: { url: string; init?: RequestInit }[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        calls.push({ url: String(input), init })
        return calls.length === 1
          ? new Response(null, { status: 204 })
          : new Response(
              JSON.stringify({ error: 'no', code: 'agent_not_working' }),
              { status: 409 },
            )
      }),
    )
    await expect(interruptAgent('w1:p1', 'cur')).resolves.toBeUndefined()
    expect(calls[0].url).toBe('/api/mux/panes/w1%3Ap1/agent/interrupt')
    expect(calls[0].init).toMatchObject({
      method: 'POST',
      body: JSON.stringify({ cursor: 'cur' }),
    })
    await expect(interruptAgent('w1:p1', 'cur')).rejects.toMatchObject({
      status: 409,
      code: 'agent_not_working',
    })
  })

  it('starts an agent, with a prompt only when given, and says whether it was taken', async () => {
    const calls: { url: string; body?: string }[] = []
    let reply: () => Response = () =>
      new Response(JSON.stringify({ ok: true, prompt: true }), { status: 200 })
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        calls.push({ url: String(input), body: init?.body as string })
        return reply()
      }),
    )
    const none = { mode: '', extraFlags: 0 }
    await expect(
      startAgent('w1:p1', 'claude', { prompt: 'hi' }),
    ).resolves.toEqual({ prompt: true, ...none })
    expect(calls[0].url).toBe('/api/mux/panes/w1%3Ap1/agent/start')
    expect(calls[0].body).toBe(JSON.stringify({ kind: 'claude', prompt: 'hi' }))
    await expect(startAgent('w1:p1', 'codex')).resolves.toEqual({
      prompt: false,
      ...none,
    })
    expect(calls[1].body).toBe(JSON.stringify({ kind: 'codex' }))
    // A mode and noExtraFlags go in the body; default is left out
    reply = () =>
      new Response(JSON.stringify({ ok: true, mode: 'plan', extraFlags: 2 }), {
        status: 200,
      })
    await expect(
      startAgent('w1:p1', 'claude', { mode: 'plan', noExtraFlags: true }),
    ).resolves.toEqual({ prompt: false, mode: 'plan', extraFlags: 2 })
    expect(calls[2].body).toBe(
      JSON.stringify({ kind: 'claude', mode: 'plan', noExtraFlags: true }),
    )
    await startAgent('w1:p1', 'claude', { mode: 'default' })
    expect(calls[3].body).toBe(JSON.stringify({ kind: 'claude' }))
    // An older server: no prompt in its answer, or no JSON at all
    reply = () => new Response(JSON.stringify({ ok: true }), { status: 200 })
    await expect(
      startAgent('w1:p1', 'claude', { prompt: 'hi', mode: 'plan' }),
    ).resolves.toEqual({ prompt: false, ...none })
    reply = () => new Response('', { status: 200 })
    await expect(
      startAgent('w1:p1', 'claude', { prompt: 'hi' }),
    ).resolves.toEqual({ prompt: false, ...none })
    reply = () =>
      new Response(
        JSON.stringify({ code: 'prompt_unsupported_shell', error: 'x' }),
        { status: 409 },
      )
    await expect(
      startAgent('w1:p1', 'claude', { prompt: 'hi' }),
    ).rejects.toMatchObject({
      code: 'prompt_unsupported_shell',
    })
  })

  it('takes only what the extra flags should hold from an answer', async () => {
    const answer = (body: unknown) =>
      vi.stubGlobal(
        'fetch',
        vi.fn(async () => new Response(JSON.stringify(body), { status: 200 })),
      )
    for (const body of [null, {}, { kinds: null }]) {
      answer(body)
      await expect(fetchAgentStartFlags(true)).rejects.toBeInstanceOf(
        RequestError,
      )
    }
    answer({
      kinds: { claude: { count: 'many' }, codex: null, opencode: { count: 2 } },
      editable: 'yes',
    })
    await expect(fetchAgentStartFlags(true)).resolves.toEqual({
      kinds: { claude: { count: 0 }, opencode: { count: 2 } },
      editable: false,
    })
  })

  it('reads and saves the extra flags', async () => {
    const calls: { url: string; init?: RequestInit }[] = []
    let reply: () => Response = () =>
      new Response(
        JSON.stringify({
          kinds: {
            claude: { flags: ['--model', 'opus'], version: 3, count: 2 },
          },
          editable: true,
        }),
        { status: 200 },
      )
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        calls.push({ url: String(input), init })
        return reply()
      }),
    )
    await expect(fetchAgentStartFlags()).resolves.toMatchObject({
      editable: true,
      kinds: { claude: { version: 3 } },
    })
    expect(calls[0].url).toBe('/api/mux/agent-start-flags')
    reply = () =>
      new Response(JSON.stringify({ ok: true, version: 4 }), { status: 200 })
    await expect(
      saveAgentStartFlags('claude', ['--model', 'opus'], 3),
    ).resolves.toMatchObject({ version: 4 })
    expect(calls[1].init?.method).toBe('PUT')
    expect(calls[1].init?.body).toBe(
      JSON.stringify({
        kind: 'claude',
        flags: ['--model', 'opus'],
        version: 3,
      }),
    )
    reply = () =>
      new Response(
        JSON.stringify({ code: 'invalid_flag', error: 'x', index: 1 }),
        { status: 400 },
      )
    await expect(
      saveAgentStartFlags('claude', ['--model', '--settings'], 4),
    ).rejects.toMatchObject({ code: 'invalid_flag', index: 1 })
  })

  it('sends a message as JSON with its cursor', async () => {
    const { calls } = mockFetch({ body: {}, status: 204 })
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        calls.push({ url: String(input), init })
        return new Response(null, { status: 204 })
      }),
    )
    await expect(sendAgentMessage('1', 'hi\nthere', 'cur')).resolves.toEqual({
      queued: false,
    })
    expect(calls[0].url).toBe('/api/mux/panes/1/agent/message')
    expect(calls[0].init).toMatchObject({
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ text: 'hi\nthere', cursor: 'cur' }),
    })
  })

  it('sends the image ids with the text; a refusal names the bad ones', async () => {
    const calls: { init?: RequestInit }[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
        calls.push({ init })
        return new Response(null, { status: 204 })
      }),
    )
    await sendAgentMessage('1', '', 'cur', ['a1', 'b2'])
    expect(calls[0].init?.body).toBe(
      JSON.stringify({ text: '', cursor: 'cur', images: ['a1', 'b2'], at: [] }),
    )
    // Clearing the terminal's draft first, which the user asked for
    await sendAgentMessage('1', 'hi', 'cur', [], [], true)
    expect(calls[1].init?.body).toBe(
      JSON.stringify({ text: 'hi', cursor: 'cur', replaceDraft: true }),
    )
    calls.splice(1, 1)
    // With where each image goes in the text
    await sendAgentMessage('1', 'a b', 'cur', ['a1', 'b2'], [1, 3])
    expect(calls[1].init?.body).toBe(
      JSON.stringify({
        text: 'a b',
        cursor: 'cur',
        images: ['a1', 'b2'],
        at: [1, 3],
      }),
    )
    mockFetch({
      body: { error: 'gone', code: 'invalid_request', images: ['b2'] },
      status: 400,
    })
    await expect(
      sendAgentMessage('1', '', 'cur', ['a1', 'b2']),
    ).rejects.toMatchObject({ code: 'invalid_request', images: ['b2'] })
  })

  it('a changed review names its files, strings only', async () => {
    mockFetch({
      body: { error: 'x', code: 'review_files_changed', files: ['a.md', 3] },
      status: 409,
    })
    await expect(sendAgentMessage('1', 'hi', 'cur')).rejects.toMatchObject({
      code: 'review_files_changed',
      files: ['a.md'],
    })
  })

  it('a draft refusal carries the text the box holds', async () => {
    mockFetch({
      body: { error: 'x', code: 'input_has_draft', draft: 'half typed' },
      status: 409,
    })
    await expect(sendAgentMessage('1', 'hi', 'cur')).rejects.toMatchObject({
      code: 'input_has_draft',
      draft: 'half typed',
    })
    // A draft of another shape is left out
    mockFetch({
      body: { error: 'x', code: 'input_has_draft', draft: 3 },
      status: 409,
    })
    const err = await sendAgentMessage('1', 'hi', 'cur').catch((e) => e)
    expect(err.draft).toBeUndefined()
  })

  it('submits the terminal draft the refusal showed', async () => {
    const calls: { url: string; init?: RequestInit }[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        calls.push({ url: String(input), init })
        return new Response(null, { status: 204 })
      }),
    )
    await submitAgentDraft('%1', 'cur', 'half typed')
    expect(calls[0].url).toContain('/panes/%251/agent/submit-draft')
    expect(calls[0].init).toMatchObject({
      method: 'POST',
      body: JSON.stringify({ cursor: 'cur', draft: 'half typed' }),
    })
    mockFetch({ body: { error: 'x', code: 'draft_changed' }, status: 409 })
    await expect(
      submitAgentDraft('%1', 'cur', 'half typed'),
    ).rejects.toMatchObject({ status: 409, code: 'draft_changed' })
  })

  it('202: the working agent queued the message', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response(null, { status: 202 })),
    )
    await expect(sendAgentMessage('1', 'next', 'cur')).resolves.toEqual({
      queued: true,
    })
  })

  it('a refused message carries code and limit', async () => {
    mockFetch({
      body: {
        error: 'text is longer than 16 KB',
        code: 'text_too_long',
        limit: 16384,
      },
      status: 413,
    })
    await expect(sendAgentMessage('1', 'x', 'c')).rejects.toMatchObject({
      status: 413,
      code: 'text_too_long',
      limit: 16384,
    })
  })

  it('reads the open dialog, null when none', async () => {
    const prompt = { promptId: 'p', kind: 'permission', title: 'Bash command' }
    const activity = { label: 'Working', elapsed: 3 }
    const { calls } = mockFetch(
      { body: { prompt, activity: null } },
      {
        body: {
          prompt: null,
          activity,
          suggestion: 'Run i…',
          suggestionCut: true,
          queued: ['next', 3, 'last'],
        },
      },
      { body: {} },
    )
    expect(await fetchAgentPrompt('%3')).toEqual({
      prompt,
      activity: null,
      suggestion: '',
      suggestionCut: false,
      queued: [],
    })
    // Only strings in the queue
    expect(await fetchAgentPrompt('%3')).toEqual({
      prompt: null,
      activity,
      suggestion: 'Run i…',
      suggestionCut: true,
      queued: ['next', 'last'],
    })
    // An older server sends none of them
    expect(await fetchAgentPrompt('%3')).toEqual({
      prompt: null,
      activity: null,
      suggestion: '',
      suggestionCut: false,
      queued: [],
    })
    expect(calls[0].url).toBe('/api/mux/panes/%253/agent/prompt')
  })

  it('reads the custom commands of a pane', async () => {
    const commands = [{ name: 'deploy', source: 'project', kind: 'command' }]
    const { calls } = mockFetch({ body: { commands } }, { body: {} })
    expect(await fetchAgentCommands('%3')).toEqual(commands)
    expect(await fetchAgentCommands('%3')).toEqual([])
    expect(calls[0].url).toBe('/api/mux/panes/%253/agent/commands')
    mockFetch({ body: { error: 'agent not available' }, status: 404 })
    await expect(fetchAgentCommands('1')).rejects.toMatchObject({ status: 404 })
  })

  it('asks for the reply being written only when told to', async () => {
    const { calls } = mockFetch({ body: {} }, { body: {} })
    await fetchAgentPrompt('%3')
    await fetchAgentPrompt('%3', true)
    expect(calls.map((c) => c.url)).toEqual([
      '/api/mux/panes/%253/agent/prompt',
      '/api/mux/panes/%253/agent/prompt?writing=1',
    ])
  })

  it('a prompt read can be refused', async () => {
    mockFetch({ body: { error: 'agent not available' }, status: 404 })
    await expect(fetchAgentPrompt('1')).rejects.toMatchObject({ status: 404 })
  })

  it('answers with the promptId and the choice', async () => {
    const calls: Array<{ url: string; init?: RequestInit }> = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        calls.push({ url: String(input), init })
        return new Response(null, { status: 204 })
      }),
    )
    await answerAgentPrompt('1', 'pid', 2)
    await answerAgentPrompt('1', 'pid', 'cancel')
    expect(calls[0].url).toBe('/api/mux/panes/1/agent/answer')
    expect(calls[0].init).toMatchObject({
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ promptId: 'pid', choice: 2 }),
    })
    expect(calls[1].init?.body).toBe(
      JSON.stringify({ promptId: 'pid', choice: 'cancel' }),
    )
  })

  it('a changed dialog comes back with the refusal', async () => {
    const prompt = { promptId: 'p2', kind: 'permission', title: 'Bash command' }
    mockFetch({
      body: { error: 'the screen changed', code: 'prompt_changed', prompt },
      status: 409,
    })
    await expect(answerAgentPrompt('1', 'p1', 1)).rejects.toMatchObject({
      status: 409,
      code: 'prompt_changed',
      prompt,
    })
  })
})

describe('files API client', () => {
  beforeEach(() => {
    vi.unstubAllGlobals()
  })

  it('reads a directory, sending the root it saw', async () => {
    const tree = { root: '/r', path: '', entries: [], truncated: false }
    const { calls } = mockFetch({ body: tree })
    expect(await fetchFilesTree({ paneId: '%3' }, '')).toEqual(tree)
    await fetchFilesTree({ paneId: '%3' }, 'src/a b', '/r')
    // Refresh: the pane's root as it is now
    await fetchFilesTree({ paneId: '%3' }, '', '/r', true)
    expect(calls.map((c) => c.url)).toEqual([
      '/api/mux/panes/%253/files/tree',
      '/api/mux/panes/%253/files/tree?path=src%2Fa+b&root=%2Fr',
      '/api/mux/panes/%253/files/tree?root=%2Fr&now=1',
    ])
    // GETs: no method, no body
    expect(calls[0].init).toBeUndefined()
  })

  it('reads a file, revealing it only when asked', async () => {
    const { calls } = mockFetch({ body: { root: '/r', path: 'a', text: '' } })
    await fetchFileContent({ paneId: '1' }, 'a')
    await fetchFileContent({ paneId: '1' }, '.env', {
      root: '/r',
      reveal: true,
    })
    await fetchFileContent({ paneId: '1' }, 'j.txt', { encoding: 'shift_jis' })
    // A read that can be stopped
    const signal = new AbortController().signal
    await fetchFileContent({ paneId: '1' }, 'b', { signal })
    expect(calls[3].init).toEqual({ signal })
    expect(calls.slice(0, 3).map((c) => c.url)).toEqual([
      '/api/mux/panes/1/files/content?path=a',
      '/api/mux/panes/1/files/content?path=.env&root=%2Fr&reveal=1',
      '/api/mux/panes/1/files/content?path=j.txt&encoding=shift_jis',
    ])
  })

  it('saves a file with PUT, the root in the query, with a timeout', async () => {
    const saved = { root: '/r', path: 'a', size: 1, hash: 'h' }
    const { calls } = mockFetch({ body: saved })
    const timeout = vi.spyOn(AbortSignal, 'timeout')
    const save = {
      root: '/r',
      path: 'a',
      baseHash: 'b',
      text: 'x',
      reveal: false,
    }
    expect(await saveFileContent({ paneId: '%1' }, save)).toEqual(saved)
    expect(calls[0].url).toBe('/api/mux/panes/%251/files/content?root=%2Fr')
    expect(calls[0].init?.method).toBe('PUT')
    expect(new Headers(calls[0].init?.headers).get('Content-Type')).toBe(
      'application/json',
    )
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      path: 'a',
      baseHash: 'b',
      text: 'x',
      reveal: false,
    })
    expect(timeout).toHaveBeenCalledWith(SAVE_TIMEOUT_MS)
    timeout.mockRestore()
  })

  it('sends the encoding a file was read as, and a save as UTF-8', async () => {
    const { calls } = mockFetch({
      body: { root: '/r', path: 'a', size: 1, hash: 'h', encoding: 'utf-8' },
    })
    await saveFileContent(
      { paneId: '1' },
      {
        root: '/r',
        path: 'a',
        baseHash: 'b',
        text: 'x',
        reveal: false,
        encoding: 'shift_jis',
        saveAs: 'utf-8',
      },
    )
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      path: 'a',
      baseHash: 'b',
      text: 'x',
      reveal: false,
      encoding: 'shift_jis',
      saveAs: 'utf-8',
    })
  })

  it('a save refused for a character keeps its line and the character', async () => {
    mockFetch({
      body: { error: 'x', code: 'unencodable', line: 4, char: '😀' },
      status: 422,
    })
    const save = {
      root: '/r',
      path: 'a',
      baseHash: 'b',
      text: '',
      reveal: false,
    }
    await expect(saveFileContent({ paneId: '1' }, save)).rejects.toMatchObject({
      code: 'unencodable',
      line: 4,
      char: '😀',
    })
    mockFetch({
      body: { error: 'x', code: 'not_editable', reason: 'encoding-required' },
      status: 422,
    })
    await expect(saveFileContent({ paneId: '1' }, save)).rejects.toMatchObject({
      code: 'not_editable',
      reason: 'encoding-required',
    })
    // Fields of another shape are left out
    mockFetch({
      body: { error: 'x', code: 'unencodable', line: '4', char: 1, reason: 2 },
      status: 422,
    })
    const err = await saveFileContent({ paneId: '1' }, save).catch((e) => e)
    expect([err.line, err.char, err.reason]).toEqual([
      undefined,
      undefined,
      undefined,
    ])
  })

  it('a refused save throws its code', async () => {
    mockFetch({ body: { error: 'x', code: 'changed' }, status: 409 })
    await expect(
      saveFileContent(
        { paneId: '1' },
        {
          root: '/r',
          path: 'a',
          baseHash: 'b',
          text: '',
          reveal: true,
        },
      ),
    ).rejects.toMatchObject({ status: 409, code: 'changed' })
  })

  it('creates a file with POST, the root in the query, with a timeout', async () => {
    const created = { root: '/r', path: 'd/n.md' }
    const { calls } = mockFetch({ body: created, status: 201 })
    const timeout = vi.spyOn(AbortSignal, 'timeout')
    expect(
      await createFile(
        { paneId: '%1' },
        { root: '/r', path: 'd/n.md', reveal: false },
      ),
    ).toEqual(created)
    expect(calls[0].url).toBe('/api/mux/panes/%251/files/create?root=%2Fr')
    expect(calls[0].init?.method).toBe('POST')
    expect(new Headers(calls[0].init?.headers).get('Content-Type')).toBe(
      'application/json',
    )
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      path: 'd/n.md',
      reveal: false,
    })
    expect(timeout).toHaveBeenCalledWith(REQUEST_TIMEOUT_MS)
    timeout.mockRestore()
  })

  it('opens a file the agent named by its path, and throws a refusal', async () => {
    const opened = { place: 'm-1', root: '/tmp/s', path: 'n.md' }
    const { calls } = mockFetch(
      { body: opened },
      { body: opened },
      { body: { error: 'x', code: 'not_mentioned' }, status: 404 },
    )
    expect(await openMentionedFile('%1', '/tmp/s/n.md')).toEqual(opened)
    expect(calls[0].url).toBe('/api/mux/panes/%251/files/mentioned')
    expect(calls[0].init?.method).toBe('POST')
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      path: '/tmp/s/n.md',
    })
    // Named by a past session: its transcript is read
    await openMentionedFile('1', '/tmp/x', { agent: 'claude', id: 's1' })
    expect(JSON.parse(calls[1].init?.body as string)).toEqual({
      path: '/tmp/x',
      agent: 'claude',
      session: 's1',
    })
    await expect(openMentionedFile('1', '/tmp/x')).rejects.toMatchObject({
      status: 404,
      code: 'not_mentioned',
    })
  })

  it('a refused create throws its code, or the root it moved to', async () => {
    mockFetch(
      { body: { error: 'x', code: 'exists', path: 'w/a' }, status: 409 },
      { body: { error: 'root changed', root: '/n' }, status: 409 },
    )
    const create = { root: '/r', path: 'a', reveal: true }
    await expect(createFile({ paneId: '1' }, create)).rejects.toMatchObject({
      status: 409,
      code: 'exists',
      path: 'w/a',
    })
    await expect(createFile({ paneId: '1' }, create)).rejects.toMatchObject({
      status: 409,
      root: '/n',
    })
  })

  it('finds files with the query, the switch and every excluded name', async () => {
    const found = {
      root: '/r',
      isRepo: true,
      results: [],
      truncated: false,
      incomplete: false,
    }
    const { calls } = mockFetch({ body: found })
    const abort = new AbortController()
    expect(
      await findFiles(
        { paneId: '%1' },
        {
          q: 'ma in',
          root: '/r',
          ignored: true,
          exclude: ['node_modules', 'dist'],
          fresh: true,
        },
        abort.signal,
      ),
    ).toEqual(found)
    expect(calls[0].url).toBe(
      '/api/mux/panes/%251/files/find?q=ma+in&root=%2Fr&ignored=1&exclude=node_modules&exclude=dist&fresh=1',
    )
    expect(calls[0].init?.signal).toBe(abort.signal)
    await findFiles({ paneId: '1' }, { q: 'x', ignored: false, exclude: [] })
    expect(calls[1].url).toBe('/api/mux/panes/1/files/find?q=x')
  })

  it('a refused find throws its code', async () => {
    mockFetch({ body: { error: 'x', code: 'invalid_exclude' }, status: 400 })
    await expect(
      findFiles({ paneId: '1' }, { q: 'x', ignored: false, exclude: ['a/b'] }),
    ).rejects.toMatchObject({ status: 400, code: 'invalid_exclude' })
  })

  it('searches contents with the options, every glob and excluded name', async () => {
    const found = {
      root: '/r',
      isRepo: true,
      files: [],
      truncated: false,
      incomplete: false,
      skipped: { sensitive: 0, hidden: 0, binary: 0, tooLarge: 0 },
    }
    const { calls } = mockFetch({ body: found }, { body: found })
    const abort = new AbortController()
    expect(
      await searchFiles(
        { paneId: '%1' },
        {
          q: ' -e x',
          root: '/r',
          matchCase: true,
          wholeWord: true,
          regex: true,
          files: ['*.ts', 'src/'],
          skip: ['*.test.ts'],
          exclude: ['node_modules'],
          fresh: true,
        },
        abort.signal,
      ),
    ).toEqual(found)
    expect(calls[0].url).toBe(
      '/api/mux/panes/%251/files/search?q=+-e+x&root=%2Fr&case=1&word=1&regex=1&files=*.ts&files=src%2F&skip=*.test.ts&exclude=node_modules&fresh=1',
    )
    expect(calls[0].init?.signal).toBe(abort.signal)
    await searchFiles(
      { paneId: '1' },
      {
        q: 'x',
        matchCase: false,
        wholeWord: false,
        regex: false,
        files: [],
        skip: [],
        exclude: [],
      },
    )
    expect(calls[1].url).toBe('/api/mux/panes/1/files/search?q=x')
  })

  it('a refused search throws its code', async () => {
    mockFetch({ body: { error: 'x', code: 'invalid_regex' }, status: 400 })
    await expect(
      searchFiles(
        { paneId: '1' },
        {
          q: '(',
          matchCase: false,
          wholeWord: false,
          regex: true,
          files: [],
          skip: [],
          exclude: [],
        },
      ),
    ).rejects.toMatchObject({ status: 400, code: 'invalid_regex' })
  })

  it('reads a hash without the contents', async () => {
    const { calls } = mockFetch({ body: { root: '/r', path: 'a', size: 1 } })
    await fetchFileHash({ paneId: '1' }, 'a')
    await fetchFileHash({ paneId: '1' }, '.env', '/r')
    expect(calls.map((c) => c.url)).toEqual([
      '/api/mux/panes/1/files/content?path=a&hash=1',
      '/api/mux/panes/1/files/content?path=.env&root=%2Fr&hash=1',
    ])
  })

  it('deletes and restores with POST, the root in the query, with a timeout', async () => {
    const { calls } = mockFetch(
      { body: { root: '/r', path: 'a', trashId: 'f'.repeat(32) } },
      { body: { root: '/r', path: 'a' } },
    )
    const timeout = vi.spyOn(AbortSignal, 'timeout')
    expect(
      await deleteFile(
        { paneId: '%1' },
        {
          root: '/r',
          path: 'a',
          kind: 'file',
          baseHash: 'h',
          reveal: false,
          permanent: false,
        },
      ),
    ).toEqual({ root: '/r', path: 'a', trashId: 'f'.repeat(32) })
    expect(calls[0].url).toBe('/api/mux/panes/%251/files/delete?root=%2Fr')
    expect(calls[0].init?.method).toBe('POST')
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      path: 'a',
      kind: 'file',
      baseHash: 'h',
      reveal: false,
      permanent: false,
    })
    expect(
      await restoreFile(
        { paneId: '%1' },
        { root: '/r', trashId: 'x', reveal: true },
      ),
    ).toEqual({ root: '/r', path: 'a' })
    expect(calls[1].url).toBe('/api/mux/panes/%251/files/restore?root=%2Fr')
    expect(JSON.parse(calls[1].init?.body as string)).toEqual({
      trashId: 'x',
      reveal: true,
    })
    expect(timeout).toHaveBeenCalledWith(SAVE_TIMEOUT_MS)
    timeout.mockRestore()
  })

  it('renames with POST, the root in the query, with a timeout', async () => {
    const { calls } = mockFetch({ body: { root: '/r', path: 'x/b' } })
    const timeout = vi.spyOn(AbortSignal, 'timeout')
    expect(
      await renameFile(
        { paneId: '%1' },
        {
          root: '/r',
          path: 'a',
          newPath: 'x/b',
          reveal: true,
        },
      ),
    ).toEqual({ root: '/r', path: 'x/b' })
    expect(calls[0].url).toBe('/api/mux/panes/%251/files/rename?root=%2Fr')
    expect(calls[0].init?.method).toBe('POST')
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      path: 'a',
      newPath: 'x/b',
      reveal: true,
    })
    expect(timeout).toHaveBeenCalledWith(SAVE_TIMEOUT_MS)
    timeout.mockRestore()
  })

  it('opens in Windows with POST, the root in the query, with a timeout', async () => {
    const { calls } = mockFetch({ body: { path: 'a.html' } })
    const timeout = vi.spyOn(AbortSignal, 'timeout')
    await openInWindows(
      { paneId: '%1' },
      { root: '/r', path: 'a.html', reveal: false },
    )
    expect(calls[0].url).toBe(
      '/api/mux/panes/%251/files/open-windows?root=%2Fr',
    )
    expect(calls[0].init?.method).toBe('POST')
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      path: 'a.html',
      reveal: false,
    })
    expect(timeout).toHaveBeenCalledWith(SAVE_TIMEOUT_MS)
    timeout.mockRestore()
  })

  it('sends run once the user said to run the file', async () => {
    const { calls } = mockFetch({ body: { path: 'a.cmd' } })
    await openInWindows(
      { paneId: '%1' },
      { root: '/r', path: 'a.cmd', reveal: false, run: true },
    )
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      path: 'a.cmd',
      reveal: false,
      run: true,
    })
  })

  it('a refused open in Windows throws its code', async () => {
    mockFetch({ body: { error: 'x', code: 'unavailable' }, status: 501 })
    await expect(
      openInWindows({ paneId: '%1' }, { root: '/r', path: 'a', reveal: false }),
    ).rejects.toMatchObject({ status: 501, code: 'unavailable' })
  })

  it('a refused rename throws its code and the path it names', async () => {
    mockFetch({
      body: { error: 'x', code: 'exists', path: 'b' },
      status: 409,
    })
    await expect(
      renameFile(
        { paneId: '%1' },
        { root: '/r', path: 'a', newPath: 'b', reveal: false },
      ),
    ).rejects.toMatchObject({ status: 409, code: 'exists', path: 'b' })
  })

  it('a refused delete or restore throws its code and a kept trashId', async () => {
    mockFetch(
      { body: { error: 'x', code: 'changed', trashId: 'id' }, status: 409 },
      { body: { error: 'x', code: 'exists', path: 'a' }, status: 409 },
    )
    const del = {
      root: '/r',
      path: 'a',
      kind: 'dir' as const,
      reveal: false,
      permanent: true,
    }
    await expect(deleteFile({ paneId: '1' }, del)).rejects.toMatchObject({
      code: 'changed',
      trashId: 'id',
    })
    await expect(
      restoreFile({ paneId: '1' }, { root: '/r', trashId: 'x', reveal: false }),
    ).rejects.toMatchObject({ code: 'exists', path: 'a' })
  })

  it('lists the trash with the root, and changes it with POST', async () => {
    const entry = {
      trashId: 'a'.repeat(32),
      path: 'x/a.txt',
      kind: 'file',
      deletedAt: '2026-10-28T10:00:00Z',
      expiresAt: '2026-11-04T10:00:00Z',
      size: 3,
    }
    const { calls } = mockFetch(
      { body: { root: '/r', entries: [entry] } },
      { body: { root: '/r', trashId: 'x' } },
      { body: { root: '/r', removed: 2, failed: 0 } },
    )
    const timeout = vi.spyOn(AbortSignal, 'timeout')
    expect(await fetchTrash({ paneId: '%1', place: 'p1' }, '/r')).toEqual({
      root: '/r',
      entries: [entry],
    })
    expect(calls[0].url).toBe(
      '/api/mux/panes/%251/files/trash?root=%2Fr&place=p1',
    )
    expect(calls[0].init?.method).toBeUndefined()
    expect(
      await deleteTrashEntry({ paneId: '%1' }, { root: '/r', trashId: 'x' }),
    ).toEqual({ root: '/r', trashId: 'x' })
    expect(calls[1].url).toBe(
      '/api/mux/panes/%251/files/trash/delete?root=%2Fr',
    )
    expect(calls[1].init?.method).toBe('POST')
    expect(JSON.parse(calls[1].init?.body as string)).toEqual({ trashId: 'x' })
    expect(
      await emptyTrash({ paneId: '%1' }, { root: '/r', trashIds: ['x', 'y'] }),
    ).toEqual({ root: '/r', removed: 2, failed: 0 })
    expect(calls[2].url).toBe('/api/mux/panes/%251/files/trash/empty?root=%2Fr')
    expect(JSON.parse(calls[2].init?.body as string)).toEqual({
      trashIds: ['x', 'y'],
    })
    expect(timeout).toHaveBeenCalledWith(SAVE_TIMEOUT_MS)
    timeout.mockRestore()
  })

  it('a refused trash request throws its code and the root it moved to', async () => {
    mockFetch(
      { body: { error: 'x', code: 'view_only' }, status: 403 },
      { body: { error: 'x', code: 'not_in_trash' }, status: 404 },
      { body: { error: 'root changed', root: '/n' }, status: 409 },
    )
    await expect(fetchTrash({ paneId: '1' }, '/r')).rejects.toMatchObject({
      status: 403,
      code: 'view_only',
    })
    await expect(
      deleteTrashEntry({ paneId: '1' }, { root: '/r', trashId: 'x' }),
    ).rejects.toMatchObject({ status: 404, code: 'not_in_trash' })
    await expect(
      emptyTrash({ paneId: '1' }, { root: '/r', trashIds: ['x'] }),
    ).rejects.toMatchObject({ status: 409, root: '/n' })
  })

  it('applies a change with POST, the root in the query, with a timeout', async () => {
    const { calls } = mockFetch(
      { body: { root: '/r', path: 'a', trashId: 'x' } },
      { body: { error: 'x', code: 'stale_hunk' }, status: 409 },
    )
    const timeout = vi.spyOn(AbortSignal, 'timeout')
    expect(
      await applyChange('%1', {
        root: '/r',
        action: 'discard',
        path: 'a',
        hunk: 'h1',
        reveal: false,
      }),
    ).toEqual({ root: '/r', path: 'a', trashId: 'x' })
    expect(calls[0].url).toBe(
      '/api/mux/panes/%251/files/changes/apply?root=%2Fr',
    )
    expect(calls[0].init?.method).toBe('POST')
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      action: 'discard',
      path: 'a',
      hunk: 'h1',
      reveal: false,
    })
    expect(timeout).toHaveBeenCalledWith(SAVE_TIMEOUT_MS)
    timeout.mockRestore()
    await expect(
      applyChange('1', {
        root: '/r',
        action: 'stage',
        path: 'a',
        reveal: false,
      }),
    ).rejects.toMatchObject({ status: 409, code: 'stale_hunk' })
  })

  it('reads the changes and the diff of one side of an entry', async () => {
    const { calls } = mockFetch({ body: {} })
    await fetchGitChanges('1')
    await fetchGitChanges('1', '/r')
    await fetchFileDiff('1', { path: 'b' }, { staged: false })
    await fetchFileDiff(
      '1',
      { path: 'b', orig: 'a' },
      { staged: true, root: '/r', reveal: true },
    )
    expect(calls.map((c) => c.url)).toEqual([
      '/api/mux/panes/1/files/changes',
      '/api/mux/panes/1/files/changes?root=%2Fr',
      '/api/mux/panes/1/files/diff?path=b',
      '/api/mux/panes/1/files/diff?path=b&orig=a&staged=1&reveal=1&root=%2Fr',
    ])
  })

  it('reads the last commit and one file of it', async () => {
    const { calls } = mockFetch({ body: {} })
    await fetchLastCommit('1')
    await fetchLastCommit('1', '/r')
    await fetchCommitDiff('1', 'abc', { path: 'b' }, {})
    await fetchCommitDiff(
      '1',
      'abc',
      { path: 'b', orig: 'a' },
      { root: '/r', reveal: true },
    )
    expect(calls.map((c) => c.url)).toEqual([
      '/api/mux/panes/1/files/commit',
      '/api/mux/panes/1/files/commit?root=%2Fr',
      '/api/mux/panes/1/files/commit/diff?commit=abc&path=b',
      '/api/mux/panes/1/files/commit/diff?commit=abc&path=b&orig=a&reveal=1&root=%2Fr',
    ])
  })

  it('reads an image as a blob, with the version asked for', async () => {
    const spy = vi.fn(async () => new Response('png'))
    vi.stubGlobal('fetch', spy)
    const ctl = new AbortController()
    expect(await (await fetchFileImage({ paneId: '1' }, 'a.png')).text()).toBe(
      'png',
    )
    await fetchFileImage(
      { paneId: '1' },
      'b.png',
      { side: 'old', staged: true, orig: 'a.png', reveal: true, root: '/r' },
      ctl.signal,
    )
    expect(spy.mock.calls).toEqual([
      ['/api/mux/panes/1/files/raw?path=a.png', { signal: undefined }],
      [
        '/api/mux/panes/1/files/raw?path=b.png&orig=a.png&side=old&staged=1&reveal=1&root=%2Fr',
        { signal: ctl.signal },
      ],
    ])
  })

  it('reads the blame of the bytes shown, refusals as RequestError', async () => {
    const body = {
      root: '/r',
      path: 'a',
      lines: 0,
      commits: {},
      ranges: [],
      uncommitted: [],
    }
    const spy = vi.fn(async () => Response.json(body))
    vi.stubGlobal('fetch', spy)
    const ctl = new AbortController()
    expect(await fetchFileBlame({ paneId: '1' }, 'a', { hash: 'h' })).toEqual(
      body,
    )
    await fetchFileBlame(
      { paneId: '1', place: 'p' },
      'd/b',
      { hash: 'h', reveal: true, root: '/r' },
      ctl.signal,
    )
    expect(spy.mock.calls).toEqual([
      ['/api/mux/panes/1/files/blame?path=a&hash=h', { signal: undefined }],
      [
        '/api/mux/panes/1/files/blame?path=d%2Fb&hash=h&reveal=1&root=%2Fr&place=p',
        { signal: ctl.signal },
      ],
    ])
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        Response.json({ error: 'x', code: 'not_tracked' }, { status: 404 }),
      ),
    )
    await expect(
      fetchFileBlame({ paneId: '1' }, 'a', { hash: 'h' }),
    ).rejects.toMatchObject({ status: 404, code: 'not_tracked' })
  })

  it('reads a document as a blob', async () => {
    const spy = vi.fn(
      async () => new Response('%PDF-', { headers: { 'Content-Length': '5' } }),
    )
    vi.stubGlobal('fetch', spy)
    const ctl = new AbortController()
    expect(
      await (await fetchFileDocument({ paneId: '1' }, 'a.pdf')).text(),
    ).toBe('%PDF-')
    await fetchFileDocument(
      { paneId: '1' },
      'd/b.docx',
      { reveal: true, root: '/r' },
      ctl.signal,
    )
    expect(spy.mock.calls).toEqual([
      ['/api/mux/panes/1/files/document?path=a.pdf', { signal: undefined }],
      [
        '/api/mux/panes/1/files/document?path=d%2Fb.docx&reveal=1&root=%2Fr',
        { signal: ctl.signal },
      ],
    ])
  })

  it('reads a document without a Content-Length', async () => {
    const res = new Response('PK')
    res.headers.delete('Content-Length')
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => res),
    )
    expect((await fetchFileDocument({ paneId: '1' }, 'a.xlsx')).size).toBe(2)
  })

  it('ignores the length of a compressed document', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () =>
          new Response('%PDF-1.7', {
            headers: { 'Content-Length': '3', 'Content-Encoding': 'gzip' },
          }),
      ),
    )
    expect((await fetchFileDocument({ paneId: '1' }, 'a.pdf')).size).toBe(8)
  })

  it('a document cut short is interrupted, not damaged', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () =>
          new Response('%PDF', { headers: { 'Content-Length': '10' } }),
      ),
    )
    await expect(
      fetchFileDocument({ paneId: '1' }, 'a.pdf'),
    ).rejects.toMatchObject({
      status: 0,
      code: 'interrupted',
    })
    const broken = new Response('x')
    broken.blob = () => Promise.reject(new TypeError('network error'))
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => broken),
    )
    await expect(
      fetchFileDocument({ paneId: '1' }, 'a.pdf'),
    ).rejects.toMatchObject({
      code: 'interrupted',
    })
  })

  it('an aborted document read rejects with the abort', async () => {
    const ctl = new AbortController()
    const res = new Response('x')
    const abort = new DOMException('aborted', 'AbortError')
    res.blob = () => {
      ctl.abort()
      return Promise.reject(abort)
    }
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => res),
    )
    await expect(
      fetchFileDocument({ paneId: '1' }, 'a.pdf', {}, ctl.signal),
    ).rejects.toBe(abort)
  })

  it('a refused document carries the code and the size', async () => {
    mockFetch({
      body: { error: 'too large', code: 'too_large', size: 31457281 },
      status: 413,
    })
    await expect(
      fetchFileDocument({ paneId: '1' }, 'a.pdf'),
    ).rejects.toMatchObject({
      status: 413,
      code: 'too_large',
      size: 31457281,
    })
    mockFetch({
      body: { error: 'x', code: 'encrypted', size: 'big' },
      status: 415,
    })
    const err = await fetchFileDocument({ paneId: '1' }, 'a.xlsx').catch(
      (e) => e,
    )
    expect(err).toMatchObject({ code: 'encrypted' })
    expect(err.size).toBeUndefined()
  })

  it('checks a download, then reads its bytes', async () => {
    const spy = vi.fn(
      async () =>
        new Response(JSON.stringify({ root: '/r', path: 'a', size: 1 })),
    )
    vi.stubGlobal('fetch', spy)
    const ctl = new AbortController()
    expect(
      await checkFileDownload({ paneId: '1' }, 'd/a b', {
        root: '/r',
        reveal: true,
      }),
    ).toEqual({ root: '/r', path: 'a', size: 1 })
    await checkFileDownload({ paneId: '1' }, 'a')
    expect(await (await fetchFileDownload('/x', ctl.signal)).text()).toContain(
      'root',
    )
    expect(spy.mock.calls).toEqual([
      [
        '/api/mux/panes/1/files/download?path=d%2Fa+b&reveal=1&root=%2Fr&check=1',
      ],
      ['/api/mux/panes/1/files/download?path=a&check=1'],
      ['/x', { signal: ctl.signal }],
    ])
  })

  it.each([
    ['check', () => checkFileDownload({ paneId: '1' }, 'a')],
    ['read', () => fetchFileDownload('/x')],
  ])('a refused download %s carries the server code', async (_, call) => {
    mockFetch({ body: { error: 'too large', code: 'too_large' }, status: 413 })
    await expect(call()).rejects.toMatchObject({
      status: 413,
      code: 'too_large',
    })
  })

  it('a refused image carries the server code', async () => {
    mockFetch({ body: { error: 'too large', code: 'too_large' }, status: 413 })
    await expect(
      fetchFileImage({ paneId: '1' }, 'a.png'),
    ).rejects.toMatchObject({
      status: 413,
      code: 'too_large',
    })
  })

  it.each([
    [409, { error: 'root changed', root: '/new' }, { root: '/new' }],
    [403, { error: 'path not allowed' }, { message: 'path not allowed' }],
    [501, { error: 'not supported' }, { message: 'not supported' }],
  ])('turns a %i into a RequestError', async (status, body, want) => {
    mockFetch({ body, status })
    const err = await fetchFilesTree({ paneId: '1' }, '').catch((e) => e)
    expect(err).toBeInstanceOf(RequestError)
    // The agent routes' name is the same class
    expect(err).toBeInstanceOf(AgentRequestError)
    expect(err).toMatchObject({ status, ...want })
  })
})

describe('view-only refusals and paired devices', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  afterEach(() => {
    window.history.replaceState(null, '', '/')
  })

  it('sends the /pair page to the sign-in page, which it never returns to', () => {
    window.history.replaceState(null, '', '/pair?code=ABCDE-FGHIJ')
    expect(signInUrl()).toBe('/login')
    window.history.replaceState(null, '', '/pair/x')
    expect(signInUrl()).toBe(`/login?next=${encodeURIComponent('/pair/x')}`)
    window.history.replaceState(null, '', '/pairs?x=1')
    expect(signInUrl()).toBe(`/login?next=${encodeURIComponent('/pairs?x=1')}`)
  })

  it('tells every listener once when a write is refused as view-only', async () => {
    mockFetch({ body: { error: 'view only', code: 'view_only' }, status: 403 })
    const heard = vi.fn()
    const off = onViewOnlyRefusal(heard)
    expect(await selectTab('0')).toBe(false)
    expect(heard).toHaveBeenCalledTimes(1)
    off()
    mockFetch({ body: { error: 'view only', code: 'view_only' }, status: 403 })
    await selectTab('0')
    expect(heard).toHaveBeenCalledTimes(1)
  })

  it('does not tell about a write refused for another reason', async () => {
    mockFetch({ body: { error: 'forbidden', code: 'forbidden' }, status: 403 })
    const heard = vi.fn()
    const off = onViewOnlyRefusal(heard)
    await selectTab('0')
    off()
    expect(heard).not.toHaveBeenCalled()
  })

  it('tells about a request refused as view-only, except a read', async () => {
    const heard = vi.fn()
    const off = onViewOnlyRefusal(heard)
    mockFetch({ body: { error: 'view only', code: 'view_only' }, status: 403 })
    const err = await fetchDevices().catch((e) => e)
    expect(err).toBeInstanceOf(RequestError)
    expect(err.code).toBe('view_only')
    expect(heard).toHaveBeenCalledTimes(1)

    mockFetch({ body: { error: 'view only', code: 'view_only' }, status: 403 })
    const read = await fetchFilesTree({ paneId: '1' }, '').catch((e) => e)
    expect(read.code).toBe('view_only')
    off()
    expect(heard).toHaveBeenCalledTimes(1)
  })

  it('lists the paired devices, or none when the answer has no list', async () => {
    const devices = [
      {
        id: 'd1',
        name: 'Phone',
        role: 'view',
        createdAt: '2026-10-01T00:00:00Z',
        lastUsedAt: '2026-10-02T00:00:00Z',
        current: true,
      },
    ]
    const { calls } = mockFetch({ body: { devices } })
    expect(await fetchDevices()).toEqual(devices)
    expect(calls[0].url).toBe('/api/mux/devices')
    mockFetch({ body: {} })
    expect(await fetchDevices()).toEqual([])
  })

  it('a refused device list carries the server code', async () => {
    mockFetch({
      body: { error: 'unsupported', code: 'unsupported' },
      status: 501,
    })
    await expect(fetchDevices()).rejects.toMatchObject({
      status: 501,
      code: 'unsupported',
    })
  })

  it('makes a pairing code from the role and name', async () => {
    const made = {
      code: 'ABCDE-FGHIJ',
      expiresAt: '2026-10-09T00:05:00Z',
      url: 'https://h/pair?code=ABCDE-FGHIJ',
    }
    const { calls } = mockFetch({ body: made })
    expect(await createPairingCode('view', 'Phone')).toEqual(made)
    expect(calls[0].url).toBe('/api/mux/devices/pair')
    expect(calls[0].init?.method).toBe('POST')
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      role: 'view',
      name: 'Phone',
    })
  })

  it('sends validFor only when the device gets a limit', async () => {
    const { calls } = mockFetch({ body: { code: 'ABCDE-FGHIJ' } })
    await createPairingCode('view', '', 86400)
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      role: 'view',
      name: '',
      validFor: 86400,
    })
    await createPairingCode('view', '', null)
    expect(JSON.parse(calls[1].init?.body as string)).not.toHaveProperty(
      'validFor',
    )
  })

  it('a refused pairing code carries the server code', async () => {
    mockFetch({
      body: { error: 'too many', code: 'too_many_codes' },
      status: 429,
    })
    await expect(createPairingCode('full', '')).rejects.toMatchObject({
      status: 429,
      code: 'too_many_codes',
    })
  })

  it('revokes a device by its id, answering every id revoked', async () => {
    const { calls } = mockFetch({ body: { ok: true, revoked: ['a/b', 'c'] } })
    expect(await revokeDevice('a/b')).toEqual(['a/b', 'c'])
    expect(calls[0].url).toBe('/api/mux/devices/a%2Fb')
    expect(calls[0].init?.method).toBe('DELETE')
    // An older server answers no list: the device alone
    mockFetch({ body: { ok: true } })
    expect(await revokeDevice('x')).toEqual(['x'])
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('not json', { status: 200 })),
    )
    expect(await revokeDevice('y')).toEqual(['y'])
  })

  it('a device not revoked throws the server code', async () => {
    mockFetch({
      body: { error: 'unknown', code: 'unknown_device' },
      status: 404,
    })
    await expect(revokeDevice('x')).rejects.toMatchObject({
      status: 404,
      code: 'unknown_device',
    })
  })

  it('lists the signed-in browsers and whether this client signs them out', async () => {
    const sessions = [
      {
        id: '0123456789abcdef',
        createdAt: '2026-10-01T00:00:00Z',
        lastUsedAt: '2026-10-02T00:00:00Z',
        expiresAt: '2026-10-02T00:00:00Z',
        via: 'form',
        ip: '192.0.2.9',
        userAgent: 'Firefox',
        current: true,
      },
    ]
    const { calls } = mockFetch({ body: { sessions, canRevoke: true } })
    expect(await fetchSignins()).toEqual({ sessions, canRevoke: true })
    expect(calls[0].url).toBe('/api/mux/signins')
    mockFetch({ body: {} })
    expect(await fetchSignins()).toEqual({ sessions: [], canRevoke: false })
    mockFetch({ body: { error: 'view only', code: 'view_only' }, status: 403 })
    await expect(fetchSignins()).rejects.toMatchObject({ code: 'view_only' })
  })

  it('signs one browser out by its id', async () => {
    const { calls } = mockFetch({ body: { ok: true } })
    await revokeSignin('a/b')
    expect(calls[0].url).toBe('/api/mux/signins/a%2Fb')
    expect(calls[0].init?.method).toBe('DELETE')
    mockFetch({
      body: { error: 'no such sign-in', code: 'unknown_session' },
      status: 404,
    })
    await expect(revokeSignin('x')).rejects.toMatchObject({
      code: 'unknown_session',
    })
  })

  it('signs the other browsers out, answering how many went', async () => {
    const { calls } = mockFetch({ body: { ok: true, revoked: 3 } })
    expect(await revokeOtherSignins()).toBe(3)
    expect(calls[0].url).toBe('/api/mux/signins')
    expect(calls[0].init?.method).toBe('DELETE')
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('not json', { status: 200 })),
    )
    expect(await revokeOtherSignins()).toBe(0)
    mockFetch({
      body: { error: 'x', code: 'full_needs_password' },
      status: 403,
    })
    await expect(revokeOtherSignins()).rejects.toMatchObject({
      code: 'full_needs_password',
    })
  })
})

describe('prompt templates API', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  const tpl = {
    id: '0123456789abcdef',
    name: 'Review',
    text: 'Review {{file}}',
    updated: '2026-10-26T00:00:00Z',
  }

  it('lists the templates, or none from an answer without a list', async () => {
    const { calls } = mockFetch(
      { body: { templates: [tpl], readOnly: false } },
      { body: { readOnly: true } },
    )
    expect(await fetchTemplates()).toEqual({
      templates: [tpl],
      readOnly: false,
    })
    expect(calls[0].url).toBe('/api/mux/templates')
    expect(await fetchTemplates()).toEqual({ templates: [], readOnly: true })
  })

  it('a refused list is a read: no view-only toast', async () => {
    const heard = vi.fn()
    const off = onViewOnlyRefusal(heard)
    mockFetch({ body: { code: 'templates_unavailable' }, status: 503 })
    await expect(fetchTemplates()).rejects.toMatchObject({
      status: 503,
      code: 'templates_unavailable',
    })
    off()
    expect(heard).not.toHaveBeenCalled()
  })

  it('creates, updates and deletes as JSON', async () => {
    const { calls } = mockFetch(
      { body: { template: tpl }, status: 201 },
      { body: { template: tpl } },
      { body: { ok: true } },
    )
    expect(await createTemplate({ name: 'Review', text: 't' })).toEqual(tpl)
    expect(calls[0]).toMatchObject({
      url: '/api/mux/templates',
      init: { method: 'POST', headers: { 'Content-Type': 'application/json' } },
    })
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      name: 'Review',
      text: 't',
    })
    await updateTemplate('a/b', { name: 'n', text: 't', updated: 'u' })
    expect(calls[1].url).toBe('/api/mux/templates/a%2Fb')
    expect(calls[1].init?.method).toBe('PUT')
    expect(JSON.parse(calls[1].init?.body as string)).toEqual({
      name: 'n',
      text: 't',
      updated: 'u',
    })
    await deleteTemplate(tpl.id, '2026-10-26T00:00:00.5+07:00')
    expect(calls[2].url).toBe(
      `/api/mux/templates/${tpl.id}?updated=2026-10-26T00%3A00%3A00.5%2B07%3A00`,
    )
    expect(calls[2].init).toMatchObject({ method: 'DELETE', body: undefined })
  })

  it('a conflict carries the template as it is now', async () => {
    mockFetch({
      body: { code: 'conflict', error: 'changed', template: tpl },
      status: 409,
    })
    const err = await updateTemplate(tpl.id, {
      name: 'n',
      text: 't',
      updated: 'old',
    }).catch((e) => e)
    expect(err).toBeInstanceOf(RequestError)
    expect(err).toMatchObject({ status: 409, code: 'conflict', template: tpl })
  })

  it('an invalid template names its place and field', async () => {
    mockFetch({
      body: { code: 'invalid_template', error: 'x', index: 3, field: 'text' },
      status: 400,
    })
    await expect(previewTemplateImport([])).rejects.toMatchObject({
      code: 'invalid_template',
      index: 3,
      field: 'text',
    })
  })

  it('previews an import, then imports with what it replaces', async () => {
    const list = [{ name: 'a', text: 'b' }]
    const { calls } = mockFetch(
      { body: { added: ['a'], replaced: [] } },
      { body: {} },
      { body: { added: 1, replaced: 0 } },
      { body: {} },
    )
    expect(await previewTemplateImport(list)).toEqual({
      added: ['a'],
      replaced: [],
    })
    expect(calls[0].url).toBe('/api/mux/templates/import?dryRun=1')
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      templates: list,
    })
    expect(await previewTemplateImport(list)).toEqual({
      added: [],
      replaced: [],
    })
    expect(await importTemplates(list, ['x'])).toEqual({
      added: 1,
      replaced: 0,
    })
    expect(calls[2].url).toBe('/api/mux/templates/import')
    expect(JSON.parse(calls[2].init?.body as string)).toEqual({
      templates: list,
      replace: ['x'],
    })
    expect(await importTemplates(list, [])).toEqual({ added: 0, replaced: 0 })
  })
})

describe('tasks API', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  const task = {
    id: '0123456789abcdef',
    name: 'Lint',
    command: 'pnpm lint',
    updated: '2026-10-26T00:00:00Z',
  }
  const run = {
    runId: 'r1',
    tabId: 't1',
    paneId: 'p1',
    nonce: 'n1',
    state: 'running',
  }

  it('lists a pane tasks, with the root the client saw when it has one', async () => {
    const full = {
      root: '/repo',
      packageManager: 'pnpm',
      scripts: [{ name: 'test', command: 'vitest' }],
      makefile: 'Makefile',
      makeTargets: [{ name: 'build' }],
      userTasks: [task],
      toolGroups: [
        {
          tool: 'go',
          label: 'Go',
          file: 'go.mod',
          tasks: [{ name: 'test', command: 'go test ./...' }],
        },
      ],
      runs: { 'script:test': run },
      skipped: 2,
      tooLarge: ['package.json'],
      unreadable: ['Cargo.toml'],
    }
    const { calls } = mockFetch({ body: full }, { body: full })
    expect(await fetchTasks('%1')).toEqual(full)
    expect(calls[0].url).toBe('/api/mux/panes/%251/tasks')
    expect(await fetchTasks('%1', '/re po&x')).toEqual(full)
    expect(calls[1].url).toBe('/api/mux/panes/%251/tasks?root=%2Fre+po%26x')
  })

  it('fills what the answer leaves out', async () => {
    mockFetch({ body: {} })
    expect(await fetchTasks('p')).toEqual({
      root: '',
      packageManager: '',
      scripts: [],
      makefile: '',
      makeTargets: [],
      userTasks: [],
      toolGroups: [],
      runs: {},
      skipped: 0,
      tooLarge: [],
      unreadable: [],
    })
  })

  it('reads a null tool list or unreadable list as empty', async () => {
    mockFetch({ body: { toolGroups: null, unreadable: null } })
    const got = await fetchTasks('p')
    expect(got.toolGroups).toEqual([])
    expect(got.unreadable).toEqual([])
  })

  it('a refused listing is a read (no view-only toast) and carries the new root', async () => {
    const heard = vi.fn()
    const off = onViewOnlyRefusal(heard)
    mockFetch({
      body: { code: 'root_changed', error: 'moved', root: '/other' },
      status: 409,
    })
    const err = await fetchTasks('p', '/old').catch((e) => e)
    expect(err).toBeInstanceOf(RequestError)
    expect(err).toMatchObject({
      status: 409,
      code: 'root_changed',
      root: '/other',
    })
    mockFetch({ body: { code: 'view_only' }, status: 403 })
    await expect(fetchTasks('p')).rejects.toMatchObject({ status: 403 })
    off()
    expect(heard).not.toHaveBeenCalled()
  })

  it('runs a task by name or id as JSON and returns the run', async () => {
    const start = {
      runId: 'r1',
      tabId: 't1',
      paneId: 'p1',
      nonce: 'n1',
      reused: false,
    }
    const { calls } = mockFetch({ body: start }, { body: start })
    const req = { kind: 'script' as const, name: 'test', root: '/repo' }
    expect(await runTask('%1', req)).toEqual(start)
    expect(calls[0]).toMatchObject({
      url: '/api/mux/panes/%251/tasks/run',
      init: { method: 'POST', headers: { 'Content-Type': 'application/json' } },
    })
    expect(JSON.parse(calls[0].init?.body as string)).toEqual(req)
    const user = {
      kind: 'user' as const,
      id: task.id,
      root: '/r',
      newTab: true,
    }
    await runTask('p', user)
    expect(JSON.parse(calls[1].init?.body as string)).toEqual(user)
  })

  it("runs Termote's update by its name only, at any root", async () => {
    const start = {
      runId: 'r',
      tabId: 't',
      paneId: 'p',
      nonce: 'n',
      reused: false,
    }
    const { calls } = mockFetch({ body: start })
    expect(await runTermoteUpdate('%1')).toEqual(start)
    expect(calls[0].url).toBe('/api/mux/panes/%251/tasks/run')
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      kind: 'termote',
      name: 'update',
      root: '',
    })
  })

  it("runs the backend's update by its name only, at any root", async () => {
    const start = {
      runId: 'r',
      tabId: 't',
      paneId: 'p',
      nonce: 'n',
      reused: false,
    }
    const { calls } = mockFetch({ body: start })
    expect(await runMuxUpdate('%1')).toEqual(start)
    expect(calls[0].url).toBe('/api/mux/panes/%251/tasks/run')
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      kind: 'termote',
      name: 'mux-update',
      root: '',
    })
  })

  it('takes only herdr-core or Herdr as a backend to move to', async () => {
    mockFetch(
      { body: { switchTo: 'hc' } },
      { body: { switchTo: 'herdr' } },
      { body: { switchTo: 'hc; rm' } },
    )
    expect((await fetchMuxUpdate()).switchTo).toBe('hc')
    expect((await fetchMuxUpdate()).switchTo).toBe('herdr')
    expect((await fetchMuxUpdate()).switchTo).toBeUndefined()
  })

  it("reads the backend's update, keeping only what it understands", async () => {
    const { calls } = mockFetch(
      {
        body: {
          backend: 'herdr',
          kind: 'herdr-installer',
          version: '0.9.5',
          serverVersion: '0.9.4',
          latest: '0.9.6',
          newer: true,
          action: 'button',
          command: '/h/.local/bin/herdr update',
          warnings: ['restart_backend', 7],
        },
      },
      {
        body: {
          backend: 'zellij',
          action: 'launch',
          url: 'javascript:alert(1)',
          version: '',
          newer: 'yes',
        },
      },
      { body: { action: 'command', url: 'https://github.com/x/releases' } },
      { body: { code: 'view_only', error: 'view-only device' }, status: 403 },
    )
    expect(await fetchMuxUpdate()).toEqual({
      backend: 'herdr',
      kind: 'herdr-installer',
      version: '0.9.5',
      serverVersion: '0.9.4',
      latest: '0.9.6',
      newer: true,
      action: 'button',
      command: '/h/.local/bin/herdr update',
      url: undefined,
      warnings: ['restart_backend'],
    })
    expect(calls[0].url).toBe('/api/mux/mux-update')
    expect(await fetchMuxUpdate()).toEqual({
      backend: 'zellij',
      kind: '',
      version: undefined,
      serverVersion: undefined,
      latest: undefined,
      newer: false,
      action: 'none',
      command: undefined,
      url: undefined,
      warnings: [],
    })
    const ac = new AbortController()
    const third = await fetchMuxUpdate(ac.signal)
    expect(third.url).toBe('https://github.com/x/releases')
    expect(third.backend).toBe('')
    expect(calls[2].init?.signal?.aborted).toBe(false)
    await expect(fetchMuxUpdate()).rejects.toMatchObject({ code: 'view_only' })
  })

  it('gives the backend read up when its page closes or it takes too long', async () => {
    vi.useFakeTimers()
    try {
      const seen: AbortSignal[] = []
      vi.stubGlobal(
        'fetch',
        (_url: string, init?: RequestInit) =>
          new Promise((_, reject) => {
            const s = init?.signal as AbortSignal
            seen.push(s)
            if (s.aborted) reject(new Error('aborted'))
            s.addEventListener('abort', () => reject(new Error('aborted')))
          }),
      )
      const ac = new AbortController()
      const closed = fetchMuxUpdate(ac.signal)
      ac.abort()
      await expect(closed).rejects.toThrow('aborted')
      // Aborted before it started: never sent live
      await expect(fetchMuxUpdate(ac.signal)).rejects.toThrow('aborted')
      expect(seen[1].aborted).toBe(true)
      const slow = fetchMuxUpdate(new AbortController().signal)
      const check = expect(slow).rejects.toThrow('aborted')
      vi.advanceTimersByTime(MUX_UPDATE_TIMEOUT_MS)
      await check
      const plain = fetchMuxUpdate()
      const plainCheck = expect(plain).rejects.toThrow('aborted')
      vi.advanceTimersByTime(MUX_UPDATE_TIMEOUT_MS)
      await plainCheck
    } finally {
      vi.useRealTimers()
    }
  })

  it('waits longer for a run than for a read', async () => {
    const timeout = vi.spyOn(AbortSignal, 'timeout')
    mockFetch({ body: {} }, { body: {} })
    await runTask('p', { kind: 'make', name: 'b', root: '/' })
    expect(timeout).toHaveBeenLastCalledWith(TASK_RUN_TIMEOUT_MS)
    expect(TASK_RUN_TIMEOUT_MS).toBeGreaterThan(REQUEST_TIMEOUT_MS)
    await fetchTaskRun('r')
    expect(timeout).toHaveBeenLastCalledWith(REQUEST_TIMEOUT_MS)
  })

  it('a task still running carries its run and tab', async () => {
    mockFetch({
      body: { code: 'task_running', error: 'busy', runId: 'r9', tabId: 't9' },
      status: 409,
    })
    const err = await runTask('p', {
      kind: 'make',
      name: 'b',
      root: '/',
    }).catch((e) => e)
    expect(err).toBeInstanceOf(RequestError)
    expect(err).toMatchObject({
      status: 409,
      code: 'task_running',
      runId: 'r9',
      tabId: 't9',
    })
  })

  it('a refused run is a write: a view-only device is told', async () => {
    const heard = vi.fn()
    const off = onViewOnlyRefusal(heard)
    mockFetch({ body: { code: 'view_only' }, status: 403 })
    await expect(
      runTask('p', { kind: 'make', name: 'b', root: '/' }),
    ).rejects.toMatchObject({ status: 403, code: 'view_only' })
    off()
    expect(heard).toHaveBeenCalledTimes(1)
  })

  it('reads a run state, with its exit code', async () => {
    const { calls } = mockFetch(
      { body: { state: 'exited', code: 2 } },
      { body: { state: 'running' } },
    )
    expect(await fetchTaskRun('a/b')).toEqual({ state: 'exited', code: 2 })
    expect(calls[0].url).toBe('/api/mux/tasks/runs/a%2Fb')
    expect(await fetchTaskRun('r')).toEqual({ state: 'running' })
  })

  it('a run the server forgot is a read refusal with its code', async () => {
    const heard = vi.fn()
    const off = onViewOnlyRefusal(heard)
    mockFetch(
      { body: { code: 'run_not_found', error: 'gone' }, status: 404 },
      { body: { code: 'view_only' }, status: 403 },
    )
    await expect(fetchTaskRun('r')).rejects.toMatchObject({
      status: 404,
      code: 'run_not_found',
    })
    await expect(fetchTaskRun('r')).rejects.toMatchObject({ status: 403 })
    off()
    expect(heard).not.toHaveBeenCalled()
  })

  it('lists the user tasks, or none from an answer without a list', async () => {
    const { calls } = mockFetch(
      { body: { tasks: [task], readOnly: false } },
      { body: { readOnly: true } },
      { body: {} },
    )
    expect(await fetchUserTasks()).toEqual({ tasks: [task], readOnly: false })
    expect(calls[0].url).toBe('/api/mux/tasks')
    expect(await fetchUserTasks()).toEqual({ tasks: [], readOnly: true })
    expect(await fetchUserTasks()).toEqual({ tasks: [], readOnly: false })
  })

  it('lists with the signal it is given', async () => {
    const { spy } = mockFetch({ body: {} })
    const ctl = new AbortController()
    await fetchUserTasks(ctl.signal)
    expect(spy.mock.calls[0][1]?.signal).toBe(ctl.signal)
  })

  it('a refused user tasks list is a read: no view-only toast', async () => {
    const heard = vi.fn()
    const off = onViewOnlyRefusal(heard)
    mockFetch({ body: { code: 'tasks_unavailable' }, status: 503 })
    await expect(fetchUserTasks()).rejects.toMatchObject({
      status: 503,
      code: 'tasks_unavailable',
    })
    off()
    expect(heard).not.toHaveBeenCalled()
  })

  it('creates, updates and deletes user tasks as JSON', async () => {
    const { calls } = mockFetch(
      { body: { task }, status: 201 },
      { body: { task } },
      { body: { ok: true } },
    )
    expect(
      await createUserTask({ name: 'Lint', command: 'pnpm lint' }),
    ).toEqual(task)
    expect(calls[0]).toMatchObject({
      url: '/api/mux/tasks',
      init: { method: 'POST', headers: { 'Content-Type': 'application/json' } },
    })
    expect(JSON.parse(calls[0].init?.body as string)).toEqual({
      name: 'Lint',
      command: 'pnpm lint',
    })
    expect(
      await updateUserTask('a/b', { name: 'n', command: 'c', updated: 'u' }),
    ).toEqual(task)
    expect(calls[1].url).toBe('/api/mux/tasks/a%2Fb')
    expect(calls[1].init?.method).toBe('PUT')
    expect(JSON.parse(calls[1].init?.body as string)).toEqual({
      name: 'n',
      command: 'c',
      updated: 'u',
    })
    await expect(
      deleteUserTask(task.id, '2026-10-26T00:00:00.5+07:00'),
    ).resolves.toBeUndefined()
    expect(calls[2].url).toBe(
      `/api/mux/tasks/${task.id}?updated=2026-10-26T00%3A00%3A00.5%2B07%3A00`,
    )
    expect(calls[2].init).toMatchObject({ method: 'DELETE', body: undefined })
  })

  it('a conflict carries the task as it is now', async () => {
    mockFetch({
      body: { code: 'conflict', error: 'changed', task },
      status: 409,
    })
    const err = await updateUserTask(task.id, {
      name: 'n',
      command: 'c',
      updated: 'old',
    }).catch((e) => e)
    expect(err).toBeInstanceOf(RequestError)
    expect(err).toMatchObject({ status: 409, code: 'conflict', task })
  })

  it('an invalid task names its field, and a write refusal reaches the toast', async () => {
    const heard = vi.fn()
    const off = onViewOnlyRefusal(heard)
    mockFetch(
      {
        body: { code: 'invalid_task', error: 'x', field: 'command' },
        status: 400,
      },
      { body: { code: 'view_only' }, status: 403 },
    )
    await expect(
      createUserTask({ name: '', command: '' }),
    ).rejects.toMatchObject({
      status: 400,
      code: 'invalid_task',
      field: 'command',
    })
    await expect(deleteUserTask('i', 'u')).rejects.toMatchObject({
      code: 'view_only',
    })
    off()
    expect(heard).toHaveBeenCalledTimes(1)
  })

  it('RequestError keeps task, runId and tabId from its details', () => {
    const err = new RequestError(409, 'task_running', 'busy', {
      task,
      runId: 'r',
      tabId: 't',
    })
    expect(err).toMatchObject({ status: 409, task, runId: 'r', tabId: 't' })
    const bare = new RequestError(500, 'x', 'y')
    expect(bare.task).toBeUndefined()
    expect(bare.runId).toBeUndefined()
    expect(bare.tabId).toBeUndefined()
  })
})
