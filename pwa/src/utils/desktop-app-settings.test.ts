import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  APP_SETTINGS_PATH,
  changeDesktopAppSettings,
  DESKTOP_ZOOM_STEPS,
  fetchDesktopAppSettings,
  nextDesktopZoom,
  setDesktopShortcut,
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
  shortcuts: { toggle: '', nextWaiting: '' },
  shortcutState: { toggle: 'unsupported', nextWaiting: 'unsupported' },
  shortcutMode: 'unsupported',
  zoom: 1,
  launchAtLogin: false,
  launchAtLoginState: 'unavailable',
  launchAtLoginReason: '',
  startupSettings: false,
  linkHandler: 'unavailable',
  autoDownloadUpdates: true,
  debug: false,
  debugRun: '',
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

  it.each([
    ['holding', 2],
    ['holdingPending', 0],
  ])('reads keeping the computer awake: %s', async (reason, working) => {
    const awakeState = {
      supported: true,
      holding: true,
      working,
      onBattery: true,
      reason,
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
      shortcuts: awakeDefaults.shortcuts,
      shortcutState: awakeDefaults.shortcutState,
      shortcutMode: 'unsupported',
      zoom: 1,
      launchAtLogin: false,
      launchAtLoginState: 'unavailable',
      launchAtLoginReason: '',
      startupSettings: false,
      linkHandler: 'unavailable',
      autoDownloadUpdates: true,
      debug: false,
      debugRun: '',
    })
  })

  it('reads debug mode, off unless on', async () => {
    for (const [v, want] of [
      [true, true],
      [false, false],
      [undefined, false],
      ['yes', false],
    ] as const) {
      vi.mocked(fetch).mockResolvedValue(json({ debug: v }))
      expect((await fetchDesktopAppSettings())?.debug).toBe(want)
    }
    for (const [v, want] of [
      ['env', 'env'],
      ['flag', 'flag'],
      ['setting', ''],
      [undefined, ''],
    ] as const) {
      vi.mocked(fetch).mockResolvedValue(json({ debugRun: v }))
      expect((await fetchDesktopAppSettings())?.debugRun).toBe(want)
    }
  })

  it('reads who opens termote:// links, an unknown one as unavailable', async () => {
    for (const h of ['this', 'other', 'none', 'installed', 'unavailable']) {
      vi.mocked(fetch).mockResolvedValue(json({ linkHandler: h }))
      expect((await fetchDesktopAppSettings())?.linkHandler).toBe(h)
    }
    vi.mocked(fetch).mockResolvedValue(json({ linkHandler: 'mine' }))
    expect((await fetchDesktopAppSettings())?.linkHandler).toBe('unavailable')
  })

  it('reads downloading updates on its own, on unless turned off', async () => {
    for (const [v, want] of [
      [false, false],
      [true, true],
      [undefined, true],
      ['no', true],
    ] as const) {
      vi.mocked(fetch).mockResolvedValue(json({ autoDownloadUpdates: v }))
      expect((await fetchDesktopAppSettings())?.autoDownloadUpdates).toBe(want)
    }
  })

  it('reads opening at login, an unknown state as unavailable', async () => {
    vi.mocked(fetch).mockResolvedValue(
      json({
        launchAtLogin: true,
        launchAtLoginState: 'unverified',
        launchAtLoginReason: 'dmg',
        startupSettings: true,
      }),
    )
    const s = await fetchDesktopAppSettings()
    expect(s?.launchAtLogin).toBe(true)
    expect(s?.launchAtLoginState).toBe('unverified')
    expect(s?.launchAtLoginReason).toBe('dmg')
    expect(s?.startupSettings).toBe(true)
    vi.mocked(fetch).mockResolvedValue(
      json({ launchAtLogin: true, launchAtLoginState: 'managedByPolicy' }),
    )
    expect((await fetchDesktopAppSettings())?.launchAtLoginState).toBe(
      'managedByPolicy',
    )
    vi.mocked(fetch).mockResolvedValue(
      json({
        launchAtLogin: 'yes',
        launchAtLoginState: 'maybe',
        launchAtLoginReason: 'other',
        startupSettings: 1,
      }),
    )
    const odd = await fetchDesktopAppSettings()
    expect(odd?.launchAtLogin).toBe(false)
    expect(odd?.launchAtLoginState).toBe('unavailable')
    expect(odd?.launchAtLoginReason).toBe('')
    expect(odd?.startupSettings).toBe(false)
  })

  it('reads the interface size, an odd one as 100%', async () => {
    for (const [zoom, want] of [
      [1.25, 1.25],
      [0.5, 0.5],
      [1.3, 1],
      ['2', 1],
      [null, 1],
    ] as const) {
      vi.mocked(fetch).mockResolvedValue(json({ zoom }))
      expect((await fetchDesktopAppSettings())?.zoom).toBe(want)
    }
  })

  it('reads the global shortcuts', async () => {
    vi.mocked(fetch).mockResolvedValue(
      json({
        shortcuts: { toggle: 'Mod+Shift+Space' },
        shortcutState: { toggle: 'active', nextWaiting: 'none' },
        shortcutMode: 'portal',
      }),
    )
    const s = await fetchDesktopAppSettings()
    expect(s?.shortcuts).toEqual({ toggle: 'Mod+Shift+Space', nextWaiting: '' })
    expect(s?.shortcutState).toEqual({ toggle: 'active', nextWaiting: 'none' })
    expect(s?.shortcutMode).toBe('portal')
    vi.mocked(fetch).mockResolvedValue(
      json({
        shortcuts: { toggle: 3, nextWaiting: 'Mod+Alt+N' },
        shortcutState: { toggle: 'odd' },
        shortcutMode: 'odd',
      }),
    )
    const odd = await fetchDesktopAppSettings()
    expect(odd?.shortcuts).toEqual({ toggle: '', nextWaiting: 'Mod+Alt+N' })
    expect(odd?.shortcutState).toEqual(awakeDefaults.shortcutState)
    expect(odd?.shortcutMode).toBe('unsupported')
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

describe('setDesktopShortcut', () => {
  it('posts the chord of one action', async () => {
    vi.mocked(fetch).mockResolvedValue(
      json({ shortcuts: { nextWaiting: 'Mod+Alt+N' } }),
    )
    const s = await setDesktopShortcut('nextWaiting', 'Mod+Alt+N')
    expect(typeof s === 'string' ? s : s.shortcuts.nextWaiting).toBe(
      'Mod+Alt+N',
    )
    expect(fetch).toHaveBeenCalledWith(APP_SETTINGS_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{"shortcuts":{"nextWaiting":"Mod+Alt+N"}}',
    })
  })

  it('says why the app did not keep it', async () => {
    vi.mocked(fetch).mockResolvedValueOnce(
      json({ code: 'shortcut_taken' }, 409),
    )
    expect(await setDesktopShortcut('toggle', 'Mod+Shift+T')).toBe('taken')
    vi.mocked(fetch).mockResolvedValueOnce(json({ code: 'bad_shortcut' }, 400))
    expect(await setDesktopShortcut('toggle', 'Shift+T')).toBe('bad')
    vi.mocked(fetch).mockResolvedValueOnce(json({ code: 'save_failed' }, 500))
    expect(await setDesktopShortcut('toggle', 'Mod+T')).toBe('failed')
    vi.mocked(fetch).mockResolvedValueOnce(
      new Response('oops', { status: 502 }),
    )
    expect(await setDesktopShortcut('toggle', 'Mod+T')).toBe('failed')
    vi.mocked(fetch).mockRejectedValueOnce(new Error('down'))
    expect(await setDesktopShortcut('toggle', 'Mod+T')).toBe('failed')
    vi.stubEnv('MODE', 'production')
    expect(await setDesktopShortcut('toggle', 'Mod+T')).toBe('failed')
    expect(fetch).toHaveBeenCalledTimes(5)
  })
})

describe('nextDesktopZoom', () => {
  it('steps one size up or down, and stays at the ends', () => {
    expect(nextDesktopZoom(1, 1)).toBe(1.1)
    expect(nextDesktopZoom(1, -1)).toBe(0.9)
    expect(nextDesktopZoom(0.67, -1)).toBe(0.5)
    expect(nextDesktopZoom(0.5, -1)).toBe(0.5)
    expect(nextDesktopZoom(2, 1)).toBe(2)
    // The sizes the Go side offers (zoom.go), in order
    expect(DESKTOP_ZOOM_STEPS).toEqual([
      0.5, 0.67, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2,
    ])
  })
})
