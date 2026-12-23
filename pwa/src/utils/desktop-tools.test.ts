import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  addMachine,
  changeSkill,
  checkMachine,
  cleanLogs,
  fetchLogs,
  fetchMachineHosts,
  fetchMachineListing,
  fetchSkills,
  fetchUserKey,
  LOGS_CLEAN_PATH,
  MACHINE_ALIAS_RE,
  MACHINE_HOSTS_PATH,
  MACHINES_ADD_PATH,
  MACHINES_CHANGED,
  MACHINES_CHECK_PATH,
  MACHINES_ENABLED_PATH,
  MACHINES_PATH,
  MACHINES_REMOVE_PATH,
  MACHINES_SCAN_PATH,
  machinesChanged,
  readMachineCheck,
  readMachineListing,
  readSkills,
  readUserKey,
  removeMachine,
  SKILLS_PATH,
  scanMachine,
  setMachineEnabled,
  USER_KEY_PATH,
} from './desktop-tools'

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status })

const fetchMock = () => vi.mocked(fetch)

// Every request from now on gets this answer (a Response is read once)
const answer = (body: unknown, status = 200) =>
  fetchMock().mockImplementation(async () => json(body, status))

// The path and body of call n
const sent = (n = 0) => {
  const [path, init] = fetchMock().mock.calls[n]
  const body = (init as RequestInit | undefined)?.body
  return {
    path: String(path),
    body: typeof body === 'string' ? JSON.parse(body) : undefined,
  }
}

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn())
  vi.stubEnv('MODE', 'desktop')
})
afterEach(() => {
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
})

const check = {
  asked: true,
  alias: 'pi',
  login: true,
  version: '2.40.0',
  questions: [{ flag: 'allow-key', text: 'Put the key?' }],
}

describe('readers', () => {
  it('type every field, odd values as empty', () => {
    expect(
      readMachineListing({
        machines: [{ id: 'm1', label: 'Pi', status: 'online' }, null],
        adding: 'pi',
      }),
    ).toEqual({
      machines: [
        { id: 'm1', label: 'Pi', status: 'online' },
        { id: '', label: '', status: '' },
      ],
      adding: 'pi',
    })
    expect(readMachineListing(null)).toEqual({ machines: [], adding: '' })
    expect(readMachineCheck({ ...check, questions: [1] })).toEqual({
      alias: 'pi',
      login: true,
      version: '2.40.0',
      questions: [{ flag: '', value: '', text: '' }],
      message: '',
    })
    expect(readUserKey({ found: true, key: 'ssh-ed25519 AAAA' })).toEqual({
      found: true,
      created: false,
      path: '',
      key: 'ssh-ed25519 AAAA',
      type: '',
      fingerprint: '',
    })
    expect(
      readSkills({
        version: '2.40.0',
        agents: [
          { agent: 'claude', configured: true, installed: true, current: true },
          { agent: 'opencode', installed: true },
          { agent: 'codex' },
        ],
      }),
    ).toEqual({
      version: '2.40.0',
      agents: [
        {
          agent: 'claude',
          configured: true,
          installed: true,
          foreign: false,
          version: '',
          current: true,
          plugin: false,
          path: '',
        },
        {
          agent: 'codex',
          configured: false,
          installed: false,
          foreign: false,
          version: '',
          current: false,
          plugin: false,
          path: '',
        },
      ],
    })
  })

  it('the alias rule is the CLI’s', () => {
    for (const a of ['pi', 'box.local', 'a_b-c', '9']) {
      expect(MACHINE_ALIAS_RE.test(a)).toBe(true)
    }
    for (const a of ['', '-oProxyCommand=x', '_x', 'a b', 'a'.repeat(65)]) {
      expect(MACHINE_ALIAS_RE.test(a)).toBe(false)
    }
  })
})

describe('machines', () => {
  it('lists them', async () => {
    answer({ machines: [], adding: '' })
    expect(await fetchMachineListing()).toEqual({
      kind: 'ok',
      value: { machines: [], adding: '' },
    })
    expect(sent().path).toBe(MACHINES_PATH)
    answer({ error: 'x', code: 'server_unsupported' }, 503)
    expect(await fetchMachineListing()).toEqual({
      kind: 'refused',
      code: 'server_unsupported',
      message: 'x',
    })
  })

  it('scans an alias, cancelled after a no', async () => {
    answer(check)
    const r = await scanMachine('pi')
    expect(r.kind === 'ok' && r.value.alias).toBe('pi')
    expect(sent()).toEqual({ path: MACHINES_SCAN_PATH, body: { alias: 'pi' } })
    answer({ asked: false, questions: [] })
    expect(await scanMachine('pi')).toEqual({ kind: 'cancelled' })
    answer({ error: 'busy', code: 'busy' }, 409)
    expect((await scanMachine('pi')).kind).toBe('refused')
  })

  it('checks again, or forgets the add', async () => {
    answer(check)
    expect((await checkMachine()).kind).toBe('ok')
    expect(sent()).toEqual({ path: MACHINES_CHECK_PATH, body: {} })
    answer({ asked: false })
    expect(await checkMachine(true)).toEqual({ kind: 'cancelled' })
    expect(sent(1).body).toEqual({ cancel: true })
    expect(await checkMachine()).toEqual({ kind: 'cancelled' })
    answer({ error: 'gone', code: 'no_pending' }, 409)
    expect((await checkMachine()).kind).toBe('refused')
  })

  it('adds, cancelled after a no', async () => {
    answer({ added: true, label: 'Pi' })
    expect(await addMachine('Pi')).toEqual({ kind: 'ok', value: 'Pi' })
    expect(sent()).toEqual({ path: MACHINES_ADD_PATH, body: { label: 'Pi' } })
    answer({ added: false })
    expect(await addMachine('')).toEqual({ kind: 'cancelled' })
    answer({ error: 'x' }, 502)
    expect(await addMachine('')).toEqual({ kind: 'failed', message: 'x' })
  })

  it('removes, saying whether the key stays', async () => {
    answer({ removed: true, keyKept: true })
    expect(await removeMachine('m1')).toEqual({ kind: 'ok', value: true })
    expect(sent()).toEqual({ path: MACHINES_REMOVE_PATH, body: { id: 'm1' } })
    answer({ removed: true })
    expect(await removeMachine('m1')).toEqual({ kind: 'ok', value: false })
    answer({ removed: false })
    expect(await removeMachine('m1')).toEqual({ kind: 'cancelled' })
    answer({ error: 'x', code: 'not_found' }, 404)
    expect((await removeMachine('m1')).kind).toBe('refused')
  })

  it('disables a machine and enables it again', async () => {
    answer({ enabled: false })
    expect(await setMachineEnabled('m1', false)).toEqual({
      kind: 'ok',
      value: false,
    })
    expect(sent()).toEqual({
      path: MACHINES_ENABLED_PATH,
      body: { id: 'm1', enabled: false },
    })
    answer({ enabled: true })
    expect(await setMachineEnabled('m1', true)).toEqual({
      kind: 'ok',
      value: true,
    })
    answer({ error: 'x', code: 'old' }, 426)
    expect((await setMachineEnabled('m1', true)).kind).toBe('refused')
  })

  it('reads the user key with GET, makes one with POST', async () => {
    answer({ asked: true, found: true, key: 'ssh-ed25519 AAAA' })
    const r = await fetchUserKey()
    expect(r.kind === 'ok' && r.value.key).toBe('ssh-ed25519 AAAA')
    expect(sent()).toEqual({ path: USER_KEY_PATH, body: undefined })
    expect((fetchMock().mock.calls[0][1] as RequestInit).method).toBeUndefined()
    await fetchUserKey(true)
    expect(sent(1)).toEqual({ path: USER_KEY_PATH, body: {} })
    answer({ asked: false, path: '/x' })
    expect(await fetchUserKey(true)).toEqual({ kind: 'cancelled' })
    answer({ error: 'x', code: 'old' }, 426)
    expect((await fetchUserKey()).kind).toBe('refused')
  })

  it('reads the ssh config hosts with GET, keeping only aliases', async () => {
    answer({ hosts: ['pi', '-oProxyCommand=x', 7, 'box.local'] })
    expect(await fetchMachineHosts()).toEqual({
      kind: 'ok',
      value: ['pi', 'box.local'],
    })
    expect(sent()).toEqual({ path: MACHINE_HOSTS_PATH, body: undefined })
    answer({})
    expect(await fetchMachineHosts()).toEqual({ kind: 'ok', value: [] })
    answer({ error: 'x', code: 'failed' }, 502)
    expect((await fetchMachineHosts()).kind).toBe('failed')
  })

  it('tells the sidebar a machine changed', () => {
    const seen = vi.fn()
    window.addEventListener(MACHINES_CHANGED, seen)
    machinesChanged()
    window.removeEventListener(MACHINES_CHANGED, seen)
    expect(seen).toHaveBeenCalledTimes(1)
  })
})

describe('logs', () => {
  it('reads them', async () => {
    answer({ text: 'a\n', cut: true })
    expect(await fetchLogs('all', 500)).toEqual({
      kind: 'ok',
      value: { text: 'a\n', cut: true },
    })
    expect(sent().path).toBe('/desktop/logs?which=all&lines=500')
    answer({})
    expect(await fetchLogs('server', 200)).toEqual({
      kind: 'ok',
      value: { text: '', cut: false },
    })
    answer({ error: 'x', code: 'cli_refused' }, 502)
    expect((await fetchLogs('server', 200)).kind).toBe('refused')
  })

  it('empties them, cancelled after a no', async () => {
    answer({ cleaned: true, bytes: 42 })
    expect(await cleanLogs()).toEqual({ kind: 'ok', value: 42 })
    expect(sent()).toEqual({ path: LOGS_CLEAN_PATH, body: {} })
    answer({ cleaned: true, bytes: 'x' })
    expect(await cleanLogs()).toEqual({ kind: 'ok', value: 0 })
    answer({ cleaned: false })
    expect(await cleanLogs()).toEqual({ kind: 'cancelled' })
    answer({ error: 'x', code: 'busy' }, 409)
    expect((await cleanLogs()).kind).toBe('refused')
  })
})

describe('skills', () => {
  it('reads and changes them', async () => {
    answer({ version: '2.40.0', agents: [] })
    expect(await fetchSkills()).toEqual({
      kind: 'ok',
      value: { version: '2.40.0', agents: [] },
    })
    expect(sent().path).toBe(SKILLS_PATH)
    expect((await changeSkill('codex', 'install')).kind).toBe('ok')
    expect(sent(1)).toEqual({
      path: SKILLS_PATH,
      body: { agent: 'codex', action: 'install' },
    })
    answer({ error: 'x', code: 'old' }, 426)
    expect((await fetchSkills()).kind).toBe('refused')
    expect((await changeSkill('claude', 'uninstall')).kind).toBe('refused')
  })
})
