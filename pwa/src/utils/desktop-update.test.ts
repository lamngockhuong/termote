import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  APP_UPDATE_CODES,
  APP_UPDATE_PATH,
  askAppUpdate,
  openAppUpdatePage,
  startAppUpdate,
} from './desktop-update'

describe('startAppUpdate', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
    vi.stubEnv('MODE', 'desktop')
  })
  afterEach(() => {
    vi.unstubAllEnvs()
    vi.unstubAllGlobals()
  })

  it('does nothing outside the desktop app', async () => {
    vi.stubEnv('MODE', 'production')
    const go = vi.fn()
    expect(await startAppUpdate(go)).toBe(false)
    expect(fetch).not.toHaveBeenCalled()
    expect(go).not.toHaveBeenCalled()
  })

  // Asked (202), or one is already asked or running (409): its page
  it.each([202, 409])('opens the progress page on %i', async (status) => {
    vi.mocked(fetch).mockResolvedValue(
      new Response(null, { status: status === 409 ? 409 : 202 }),
    )
    const go = vi.fn()
    expect(await startAppUpdate(go)).toBe(true)
    expect(fetch).toHaveBeenCalledWith(APP_UPDATE_PATH, { method: 'POST' })
    expect(go).toHaveBeenCalledWith(APP_UPDATE_PATH)
  })

  // The user said no in the app's dialog: nothing to show
  it('stays on the page after Cancel', async () => {
    vi.mocked(fetch).mockResolvedValue(
      new Response('{"started":false}', { status: 200 }),
    )
    const go = vi.fn()
    expect(await startAppUpdate(go)).toBe(true)
    expect(go).not.toHaveBeenCalled()
  })

  it('stays on the page when the app refused or cannot be reached', async () => {
    const go = vi.fn()
    vi.mocked(fetch).mockResolvedValue(new Response(null, { status: 503 }))
    expect(await startAppUpdate(go)).toBe(false)
    vi.mocked(fetch).mockRejectedValue(new Error('gone'))
    expect(await startAppUpdate(go)).toBe(false)
    expect(go).not.toHaveBeenCalled()
  })

  it('goes to the page by default', async () => {
    const assign = vi.fn()
    vi.stubGlobal('location', { assign })
    vi.mocked(fetch).mockResolvedValue(new Response(null, { status: 202 }))
    expect(await startAppUpdate()).toBe(true)
    expect(assign).toHaveBeenCalledWith(APP_UPDATE_PATH)
    assign.mockClear()
    openAppUpdatePage()
    expect(assign).toHaveBeenCalledWith(APP_UPDATE_PATH)
  })

  it('stands in for the task where no tab can type', () => {
    expect(APP_UPDATE_CODES.has('unsupported_shell')).toBe(true)
    expect(APP_UPDATE_CODES.has('no_client')).toBe(true)
    expect(APP_UPDATE_CODES.has('shell_busy')).toBe(false)
  })

  // The page tells whether it runs the task; the answer says how the
  // server's part runs
  it('sends what the page can do and reads the answer', async () => {
    vi.mocked(fetch).mockResolvedValue(
      new Response('{"started":true,"choice":"both","serverStep":"task"}', {
        status: 202,
      }),
    )
    expect(await askAppUpdate({ task: true })).toEqual({
      started: true,
      choice: 'both',
      serverStep: 'task',
    })
    expect(fetch).toHaveBeenCalledWith(APP_UPDATE_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{"task":true}',
    })
    const go = vi.fn()
    expect(await startAppUpdate(go, { fallback: true })).toBe(true)
    expect(go).toHaveBeenCalledWith(APP_UPDATE_PATH)
  })

  it('reads an odd or missing step as the app updating it itself', async () => {
    vi.mocked(fetch).mockResolvedValue(
      new Response('{"started":true,"serverStep":"x","choice":3}', {
        status: 202,
      }),
    )
    expect(await askAppUpdate()).toEqual({
      started: true,
      choice: undefined,
      serverStep: 'updater',
    })
    vi.mocked(fetch).mockResolvedValue(new Response('no json', { status: 202 }))
    expect(await askAppUpdate()).toEqual({
      started: true,
      choice: undefined,
      serverStep: 'updater',
    })
    vi.mocked(fetch).mockResolvedValue(new Response(null, { status: 409 }))
    expect(await askAppUpdate()).toEqual({
      started: true,
      serverStep: 'updater',
    })
    vi.mocked(fetch).mockResolvedValue(
      new Response('{"started":false}', { status: 200 }),
    )
    expect(await askAppUpdate({ task: true })).toEqual({ started: false })
  })

  it('asks nothing outside the desktop app', async () => {
    vi.stubEnv('MODE', 'production')
    expect(await askAppUpdate({ task: true })).toBeNull()
    expect(fetch).not.toHaveBeenCalled()
  })

  it('opens the progress page', () => {
    const go = vi.fn()
    openAppUpdatePage(go)
    expect(go).toHaveBeenCalledWith(APP_UPDATE_PATH)
  })
})
