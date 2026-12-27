import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  applyStartOptions,
  fetchStartOptions,
  previewStartOptions,
  readOptions,
  START_OPTIONS_PATH,
  START_OPTIONS_PREVIEW_PATH,
} from './desktop-start-options'

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status })

const options = {
  user: 'admin',
  port: 7680,
  web: true,
  lan: false,
  noAuth: false,
  mux: 'tmux',
  tailscale: '',
  cloudflare: '',
  proxyClientHeader: '',
  allowHosts: ['a.lan'],
  allowPaths: [],
  allowLocalUsers: [],
  allowHerdrNoAuth: false,
  allowHcNoAuth: false,
  hasService: true,
  devicesWillSignOut: false,
  warnings: [],
}

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn())
  vi.stubEnv('MODE', 'desktop')
})
afterEach(() => {
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
})

describe('readOptions', () => {
  it('types every field, odd values as empty', () => {
    expect(readOptions({ ...options, command: 'restart' })).toEqual(options)
    expect(
      readOptions({
        port: '1',
        web: 'yes',
        allowHosts: ['a', 2],
        warnings: 'x',
      }),
    ).toMatchObject({ port: 0, web: false, allowHosts: ['a'], warnings: [] })
    expect(readOptions(null).mux).toBe('')
    expect(readOptions(options).availableMuxes).toBeUndefined()
    expect(readOptions({ availableMuxes: null }).availableMuxes).toBeUndefined()
    expect(
      readOptions({ availableMuxes: ['tmux', 3, 'herdr'] }).availableMuxes,
    ).toEqual(['tmux', 'herdr'])
    expect(readOptions({ availableMuxes: [] }).availableMuxes).toEqual([])
  })
})

describe('fetchStartOptions', () => {
  it('does nothing outside the desktop app', async () => {
    vi.stubEnv('MODE', 'production')
    expect(await fetchStartOptions()).toEqual({ kind: 'failed' })
    expect(fetch).not.toHaveBeenCalled()
  })

  it('reads the options, the OS and the busy kind', async () => {
    vi.mocked(fetch).mockResolvedValue(
      json({
        options,
        goos: 'linux',
        busy: 'web',
        lastNames: { tailscale: 'box.ts.net', cloudflare: 3 },
      }),
    )
    expect(await fetchStartOptions()).toEqual({
      kind: 'ok',
      state: {
        options,
        goos: 'linux',
        busy: 'web',
        lastNames: {
          tailscale: 'box.ts.net',
          cloudflare: '',
          proxyClientHeader: '',
        },
      },
    })
    // An app without them
    vi.mocked(fetch).mockResolvedValue(json({ options, goos: 'linux' }))
    expect(await fetchStartOptions()).toMatchObject({
      state: { lastNames: { tailscale: '', cloudflare: '' } },
    })
    expect(fetch).toHaveBeenCalledWith(START_OPTIONS_PATH, undefined)
  })

  it('reads each refusal', async () => {
    const cases: [Response, unknown][] = [
      [json({ code: 'old', error: 'x' }, 426), { kind: 'old' }],
      [json({ code: 'busy' }, 409), { kind: 'busy' }],
      [json({}, 409), { kind: 'busy' }],
      [
        json({ code: 'cli_refused', error: 'invalid port: 0' }, 502),
        { kind: 'refused', message: 'invalid port: 0' },
      ],
      [
        json({ code: 'bad_change', error: 'port: 0' }, 400),
        { kind: 'bad', message: 'port: 0' },
      ],
      [
        json({ code: 'failed', error: 'broke' }, 502),
        { kind: 'failed', message: 'broke' },
      ],
      [new Response('not json', { status: 500 }), { kind: 'failed' }],
    ]
    for (const [res, want] of cases) {
      vi.mocked(fetch).mockResolvedValueOnce(res)
      expect(await fetchStartOptions()).toEqual(want)
    }
    vi.mocked(fetch).mockRejectedValueOnce(new Error('offline'))
    expect(await fetchStartOptions()).toEqual({ kind: 'failed' })
  })
})

describe('previewStartOptions', () => {
  it('posts the change and reads what would run', async () => {
    vi.mocked(fetch).mockResolvedValue(
      json({
        current: options,
        next: { ...options, port: 7700 },
        fresh: false,
      }),
    )
    const r = await previewStartOptions({ port: 7700 })
    expect(r).toEqual({ kind: 'ok', next: { ...options, port: 7700 } })
    expect(fetch).toHaveBeenCalledWith(START_OPTIONS_PREVIEW_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{"port":7700}',
    })
  })

  it('passes a refusal on', async () => {
    vi.mocked(fetch).mockResolvedValue(
      json({ code: 'cli_refused', error: 'no' }, 502),
    )
    expect(await previewStartOptions({ noAuth: true })).toEqual({
      kind: 'refused',
      message: 'no',
    })
  })
})

describe('applyStartOptions', () => {
  it('reads a cancel, a change, and the pairing after it', async () => {
    vi.mocked(fetch).mockResolvedValueOnce(json({ applied: false }))
    expect(await applyStartOptions({ lan: true })).toEqual({
      kind: 'cancelled',
    })
    vi.mocked(fetch).mockResolvedValueOnce(json({ applied: true }))
    expect(await applyStartOptions({ lan: true })).toEqual({
      kind: 'done',
      devicesSignedOut: false,
      paired: false,
      pairError: undefined,
    })
    vi.mocked(fetch).mockResolvedValueOnce(
      json({ applied: true, devicesSignedOut: true, pairError: 'auto_limit' }),
    )
    expect(await applyStartOptions({ fresh: true })).toEqual({
      kind: 'done',
      devicesSignedOut: true,
      paired: false,
      pairError: 'auto_limit',
    })
    expect(vi.mocked(fetch).mock.calls[2]?.[0]).toBe(START_OPTIONS_PATH)
  })

  it('passes a failure on', async () => {
    vi.mocked(fetch).mockResolvedValue(json({ code: 'busy' }, 409))
    expect(await applyStartOptions({ lan: true })).toEqual({ kind: 'busy' })
  })
})
