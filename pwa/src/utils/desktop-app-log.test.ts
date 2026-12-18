import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  APP_LOG_DUMP_PATH,
  APP_LOG_OPEN_PATH,
  APP_LOG_PATH,
  fetchAppLog,
  openAppLogFolder,
  writeAppLogDump,
} from './desktop-app-log'

const answer = (body: unknown, status = 200) =>
  vi
    .mocked(fetch)
    .mockImplementation(
      async () => new Response(JSON.stringify(body), { status }),
    )

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn())
  vi.stubEnv('MODE', 'desktop')
})
afterEach(() => {
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
})

describe('fetchAppLog', () => {
  it('reads the app log, odd fields as empty', async () => {
    answer({ text: 'a\n', cut: true, crash: 'crash.txt', dir: '/x/logs' })
    expect(await fetchAppLog()).toEqual({
      kind: 'ok',
      value: { text: 'a\n', cut: true, crash: 'crash.txt', dir: '/x/logs' },
    })
    expect(String(vi.mocked(fetch).mock.calls[0][0])).toBe(APP_LOG_PATH)
    answer({ text: 3, cut: 'yes' })
    expect(await fetchAppLog()).toEqual({
      kind: 'ok',
      value: { text: '', cut: false, crash: '', dir: '' },
    })
    for (const [crash, want] of [
      ['crash.txt.1', 'crash.txt.1'],
      ['../x', ''],
      [true, ''],
    ]) {
      answer({ crash })
      const r = await fetchAppLog()
      expect(r.kind === 'ok' && r.value.crash).toBe(want)
    }
  })

  it('passes a refusal on', async () => {
    answer({ code: 'read_failed', error: 'no' }, 500)
    expect(await fetchAppLog()).toEqual({
      kind: 'refused',
      code: 'read_failed',
      message: 'no',
    })
  })
})

describe('openAppLogFolder', () => {
  it('posts an empty body, never a path', async () => {
    answer({ opened: true })
    expect(await openAppLogFolder()).toBeNull()
    const [path, init] = vi.mocked(fetch).mock.calls[0]
    expect(String(path)).toBe(APP_LOG_OPEN_PATH)
    expect((init as RequestInit).body).toBe('{}')
    answer({ code: 'too_fast', error: 'just now' }, 429)
    expect(await openAppLogFolder()).toEqual({
      kind: 'refused',
      code: 'too_fast',
      message: 'just now',
    })
  })
})

describe('writeAppLogDump', () => {
  it('posts an empty body and takes only a dump name', async () => {
    answer({ file: 'goroutines-20261218-093000.123.txt' })
    expect(await writeAppLogDump()).toEqual({
      kind: 'ok',
      value: 'goroutines-20261218-093000.123.txt',
    })
    const [path, init] = vi.mocked(fetch).mock.calls[0]
    expect(String(path)).toBe(APP_LOG_DUMP_PATH)
    expect((init as RequestInit).body).toBe('{}')
    answer({ file: 'goroutines-20261218-093000.123-2.txt' })
    expect((await writeAppLogDump()).kind).toBe('ok')
    for (const file of [
      '../desktop.log',
      'goroutines-x.txt',
      'goroutines-20261218-093000.123.txt/..',
      3,
      undefined,
    ]) {
      answer({ file })
      expect(await writeAppLogDump()).toEqual({ kind: 'failed' })
    }
    answer({ code: 'busy', error: 'writing' }, 409)
    expect(await writeAppLogDump()).toEqual({
      kind: 'refused',
      code: 'busy',
      message: 'writing',
    })
  })
})
