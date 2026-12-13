import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  APP_SETTINGS_PATH,
  changeDesktopAppSettings,
  fetchDesktopAppSettings,
} from './desktop-app-settings'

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

describe('fetchDesktopAppSettings', () => {
  it('does nothing outside the desktop app', async () => {
    vi.stubEnv('MODE', 'production')
    expect(await fetchDesktopAppSettings()).toBeNull()
    expect(fetch).not.toHaveBeenCalled()
  })

  it('reads the settings', async () => {
    vi.mocked(fetch).mockResolvedValue(
      json({
        closeToBackground: false,
        closeAvailable: true,
        platform: 'windows',
      }),
    )
    expect(await fetchDesktopAppSettings()).toEqual({
      closeToBackground: false,
      closeAvailable: true,
      platform: 'windows',
    })
    expect(fetch).toHaveBeenCalledWith(APP_SETTINGS_PATH)
  })

  it('reads odd values as the defaults', async () => {
    vi.mocked(fetch).mockResolvedValue(
      json({ closeToBackground: 'no', closeAvailable: 1, platform: 3 }),
    )
    expect(await fetchDesktopAppSettings()).toEqual({
      closeToBackground: true,
      closeAvailable: false,
      platform: '',
    })
  })

  it('is null when the app refuses or fails', async () => {
    vi.mocked(fetch).mockResolvedValueOnce(json({ code: 'not_found' }, 404))
    expect(await fetchDesktopAppSettings()).toBeNull()
    vi.mocked(fetch).mockRejectedValueOnce(new Error('down'))
    expect(await fetchDesktopAppSettings()).toBeNull()
  })
})

describe('changeDesktopAppSettings', () => {
  it('posts the change as JSON and reads what is in effect', async () => {
    vi.mocked(fetch).mockResolvedValue(
      json({
        closeToBackground: false,
        closeAvailable: true,
        platform: 'linux',
      }),
    )
    expect(
      await changeDesktopAppSettings({ closeToBackground: false }),
    ).toEqual({
      closeToBackground: false,
      closeAvailable: true,
      platform: 'linux',
    })
    expect(fetch).toHaveBeenCalledWith(APP_SETTINGS_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{"closeToBackground":false}',
    })
  })

  it('is null when refused, failing or outside the app', async () => {
    vi.mocked(fetch).mockResolvedValueOnce(json({ code: 'bad_settings' }, 400))
    expect(
      await changeDesktopAppSettings({ closeToBackground: true }),
    ).toBeNull()
    vi.mocked(fetch).mockRejectedValueOnce(new Error('down'))
    expect(
      await changeDesktopAppSettings({ closeToBackground: true }),
    ).toBeNull()
    vi.stubEnv('MODE', 'production')
    expect(
      await changeDesktopAppSettings({ closeToBackground: true }),
    ).toBeNull()
    expect(fetch).toHaveBeenCalledTimes(2)
  })
})
