import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  APP_SETTINGS_PATH,
  changeDesktopAppSettings,
  fetchDesktopAppSettings,
} from './desktop-app-settings'

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status })

// What an old app (no awake fields) reads as
const awakeDefaults = {
  awake: { whileWorking: true, onBattery: false },
  awakeState: {
    supported: false,
    holding: false,
    working: 0,
    onBattery: false,
    reason: 'unsupported',
  },
}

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
      ...awakeDefaults,
    })
    expect(fetch).toHaveBeenCalledWith(APP_SETTINGS_PATH)
  })

  it('reads keeping the computer awake', async () => {
    const awakeState = {
      supported: true,
      holding: true,
      working: 2,
      onBattery: true,
      reason: 'holding',
    }
    vi.mocked(fetch).mockResolvedValue(
      json({
        closeToBackground: true,
        closeAvailable: true,
        platform: 'darwin',
        awake: { whileWorking: false, onBattery: true },
        awakeState,
      }),
    )
    expect(await fetchDesktopAppSettings()).toEqual({
      closeToBackground: true,
      closeAvailable: true,
      platform: 'darwin',
      awake: { whileWorking: false, onBattery: true },
      awakeState,
    })
  })

  it('reads odd awake values as the defaults', async () => {
    vi.mocked(fetch).mockResolvedValue(
      json({
        awake: 'yes',
        awakeState: {
          supported: 1,
          holding: 'yes',
          working: -3,
          onBattery: 'no',
          reason: 'sleepy',
        },
      }),
    )
    const s = await fetchDesktopAppSettings()
    expect(s?.awake).toEqual(awakeDefaults.awake)
    expect(s?.awakeState).toEqual(awakeDefaults.awakeState)
    vi.mocked(fetch).mockResolvedValue(
      json({ awakeState: { working: 2.7, reason: 'battery' } }),
    )
    expect((await fetchDesktopAppSettings())?.awakeState).toEqual({
      ...awakeDefaults.awakeState,
      working: 2,
      reason: 'battery',
    })
  })

  it('reads odd values as the defaults', async () => {
    vi.mocked(fetch).mockResolvedValue(
      json({ closeToBackground: 'no', closeAvailable: 1, platform: 3 }),
    )
    expect(await fetchDesktopAppSettings()).toEqual({
      closeToBackground: true,
      closeAvailable: false,
      platform: '',
      ...awakeDefaults,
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
      ...awakeDefaults,
    })
    expect(fetch).toHaveBeenCalledWith(APP_SETTINGS_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{"closeToBackground":false}',
    })
  })

  it('posts a choice of keeping the computer awake', async () => {
    vi.mocked(fetch).mockResolvedValue(json({}))
    await changeDesktopAppSettings({ awake: { onBattery: true } })
    expect(fetch).toHaveBeenCalledWith(APP_SETTINGS_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{"awake":{"onBattery":true}}',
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
