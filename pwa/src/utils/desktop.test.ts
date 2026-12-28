import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  isAppURL,
  isDesktop,
  openExternal,
  resetWailsRuntimeForTest,
  STORE_PAGE_URL,
  wailsRuntime,
} from './desktop'

const openURL = vi.fn()

vi.mock('@wailsio/runtime', () => ({
  Browser: { OpenURL: (url: string) => openURL(url) },
}))

afterEach(() => {
  vi.unstubAllEnvs()
  resetWailsRuntimeForTest()
  openURL.mockReset()
})

describe('isDesktop', () => {
  it('follows the build mode', () => {
    expect(isDesktop()).toBe(false)
    vi.stubEnv('MODE', 'desktop')
    expect(isDesktop()).toBe(true)
  })
})

describe('wailsRuntime', () => {
  it('is refused outside the desktop app', async () => {
    await expect(wailsRuntime()).rejects.toThrow('not the desktop app')
  })

  it('imports the runtime once in the desktop app', async () => {
    vi.stubEnv('MODE', 'desktop')
    const a = wailsRuntime()
    expect(wailsRuntime()).toBe(a)
    expect((await a).Browser).toBeDefined()
  })
})

describe('isAppURL', () => {
  const loc = { protocol: 'wails:', host: 'localhost' }

  it('compares scheme and host, as a custom scheme has no origin', () => {
    expect(isAppURL(new URL('wails://localhost/api/mux/x'), loc)).toBe(true)
    expect(isAppURL(new URL('wails://other/'), loc)).toBe(false)
    expect(isAppURL(new URL('http://localhost/'), loc)).toBe(false)
  })

  it('reads the page by default', () => {
    expect(isAppURL(new URL('/x', window.location.href))).toBe(true)
  })
})

describe('openExternal', () => {
  it('hands a web page or a mail of another host to the system browser', async () => {
    vi.stubEnv('MODE', 'desktop')
    expect(openExternal(new URL('https://github.com/a'))).toBe(true)
    expect(openExternal(new URL('mailto:a@b.c'))).toBe(true)
    await vi.waitFor(() => expect(openURL).toHaveBeenCalledTimes(2))
    expect(openURL).toHaveBeenCalledWith('https://github.com/a')
  })

  it("hands over Termote's page in the Microsoft Store", async () => {
    vi.stubEnv('MODE', 'desktop')
    expect(openExternal(new URL(STORE_PAGE_URL))).toBe(true)
    await vi.waitFor(() => expect(openURL).toHaveBeenCalledWith(STORE_PAGE_URL))
  })

  it("keeps the app's own pages and other schemes", () => {
    expect(openExternal(new URL('/x', window.location.href))).toBe(false)
    expect(openExternal(new URL('file:///etc/passwd'))).toBe(false)
    expect(openExternal(new URL('vscode://x'))).toBe(false)
    // The Store, but not Termote's page
    expect(openExternal(new URL('ms-windows-store://home'))).toBe(false)
    expect(openExternal(new URL(`${STORE_PAGE_URL}&mode=mini`))).toBe(false)
    expect(openURL).not.toHaveBeenCalled()
  })

  it('swallows a runtime that cannot load', async () => {
    // Not the desktop app: the runtime is refused, nothing is thrown
    expect(openExternal(new URL('https://example.com'))).toBe(true)
    await Promise.resolve()
    expect(openURL).not.toHaveBeenCalled()
  })
})
