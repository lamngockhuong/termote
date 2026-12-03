import { afterEach, describe, expect, it, vi } from 'vitest'
import { PREFS_PATH, postDesktopPrefs } from './desktop-prefs'
import { writeHiddenForWorker } from './hidden-workspaces'
import { keepNotifyLocale } from './notify-locale'
import { keepNotifyDoneForWorker } from './notify-prefs'

afterEach(() => {
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
})

function setup(mode: string) {
  vi.stubEnv('MODE', mode)
  const fetchMock = vi.fn(async () => new Response(null, { status: 204 }))
  vi.stubGlobal('fetch', fetchMock)
  const open = vi.fn(async () => ({ put: vi.fn() }))
  vi.stubGlobal('caches', { open })
  return { fetchMock, open }
}

const posted = (fetchMock: ReturnType<typeof vi.fn>) =>
  fetchMock.mock.calls.map(([path, init]) => [
    path,
    JSON.parse((init as RequestInit).body as string),
  ])

describe('postDesktopPrefs', () => {
  it('does nothing outside the desktop app', () => {
    const { fetchMock } = setup('production')
    expect(postDesktopPrefs({ locale: 'vi' })).toBe(false)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('posts to the app in the desktop app, and drops a failure', async () => {
    const { fetchMock } = setup('desktop')
    fetchMock.mockRejectedValueOnce(new TypeError('gone'))
    expect(postDesktopPrefs({ notifyDone: 'long' })).toBe(true)
    expect(fetchMock).toHaveBeenCalledWith(PREFS_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{"notifyDone":"long"}',
    })
    await Promise.resolve()
  })
})

describe('the worker prefs in the desktop app', () => {
  it('go to the app instead of Cache Storage', async () => {
    const { fetchMock, open } = setup('desktop')
    await keepNotifyLocale('vi')
    await keepNotifyDoneForWorker('off')
    await writeHiddenForWorker(['\u0000proj'])
    expect(posted(fetchMock)).toEqual([
      [PREFS_PATH, { locale: 'vi' }],
      [PREFS_PATH, { notifyDone: 'off' }],
      [PREFS_PATH, { hidden: ['\u0000proj'] }],
    ])
    expect(open).not.toHaveBeenCalled()
  })

  it('stay in Cache Storage in the web build', async () => {
    const { fetchMock, open } = setup('production')
    await keepNotifyLocale('vi')
    await keepNotifyDoneForWorker('off')
    await writeHiddenForWorker([])
    expect(fetchMock).not.toHaveBeenCalled()
    expect(open).toHaveBeenCalledTimes(3)
  })
})
