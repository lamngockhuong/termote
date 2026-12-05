import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  fetchServerStatus,
  runServerAction,
  SERVER_ACTION_PATH,
  SERVER_STATUS_PATH,
} from './desktop-server'

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status })

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn())
  vi.stubEnv('MODE', 'desktop')
})
afterEach(() => {
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
})

describe('fetchServerStatus', () => {
  it('does nothing outside the desktop app', async () => {
    vi.stubEnv('MODE', 'production')
    expect(await fetchServerStatus()).toBeNull()
    expect(fetch).not.toHaveBeenCalled()
  })

  it('reads the status, typing every field', async () => {
    vi.mocked(fetch).mockResolvedValue(
      json({
        running: true,
        status: 'ok',
        version: '2.40.0',
        backend: 'tmux',
        port: 7680,
        web: false,
        supervisor: 'systemd',
        busy: 'web',
        urls: { local: 'x' },
      }),
    )
    expect(await fetchServerStatus()).toEqual({
      running: true,
      status: 'ok',
      version: '2.40.0',
      backend: 'tmux',
      port: 7680,
      web: false,
      supervisor: 'systemd',
      busy: 'web',
    })
    expect(fetch).toHaveBeenCalledWith(SERVER_STATUS_PATH)
  })

  it('reads odd values as empty', async () => {
    vi.mocked(fetch).mockResolvedValue(
      json({ running: 'yes', version: 3, port: '1' }),
    )
    expect(await fetchServerStatus()).toEqual({
      running: false,
      status: '',
      version: '',
      backend: '',
      port: 0,
      web: false,
      supervisor: '',
      busy: '',
    })
  })

  it('is null when the app cannot tell or cannot be reached', async () => {
    vi.mocked(fetch).mockResolvedValueOnce(json({ code: 'server_failed' }, 502))
    expect(await fetchServerStatus()).toBeNull()
    vi.mocked(fetch).mockRejectedValueOnce(new Error('down'))
    expect(await fetchServerStatus()).toBeNull()
  })
})

describe('runServerAction', () => {
  it('fails outside the desktop app', async () => {
    vi.stubEnv('MODE', 'production')
    expect(await runServerAction('stop')).toEqual({ kind: 'failed' })
    expect(fetch).not.toHaveBeenCalled()
  })

  it('posts the action and reads what the app did', async () => {
    vi.mocked(fetch).mockResolvedValueOnce(json({ started: true }))
    expect(await runServerAction('restart')).toEqual({
      kind: 'done',
      warning: undefined,
    })
    expect(fetch).toHaveBeenCalledWith(SERVER_ACTION_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{"action":"restart"}',
    })
    vi.mocked(fetch).mockResolvedValueOnce(
      json({ started: true, warning: 'no PATH' }),
    )
    expect(await runServerAction('start')).toEqual({
      kind: 'done',
      warning: 'no PATH',
    })
    vi.mocked(fetch).mockResolvedValueOnce(json({ started: false }))
    expect(await runServerAction('stop')).toEqual({ kind: 'cancelled' })
  })

  it('tells busy, failed with the message, and unreachable apart', async () => {
    vi.mocked(fetch).mockResolvedValueOnce(json({ code: 'busy' }, 409))
    expect(await runServerAction('stop')).toEqual({ kind: 'busy' })
    vi.mocked(fetch).mockResolvedValueOnce(
      json({ code: 'server_failed', error: 'an update is running' }, 502),
    )
    expect(await runServerAction('stop')).toEqual({
      kind: 'failed',
      message: 'an update is running',
    })
    vi.mocked(fetch).mockResolvedValueOnce(
      new Response('nope', { status: 500 }),
    )
    expect(await runServerAction('stop')).toEqual({
      kind: 'failed',
      message: undefined,
    })
    vi.mocked(fetch).mockRejectedValueOnce(new Error('down'))
    expect(await runServerAction('stop')).toEqual({ kind: 'failed' })
  })
})
