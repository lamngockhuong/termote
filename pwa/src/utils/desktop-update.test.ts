import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  APP_UPDATE_CODES,
  APP_UPDATE_PATH,
  askAppUpdate,
  cancelUpdate,
  openAppUpdatePage,
  readUpdateStatus,
  restartForUpdate,
} from './desktop-update'

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn())
  vi.stubEnv('MODE', 'desktop')
})
afterEach(() => {
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
})

describe('askAppUpdate', () => {
  it('asks nothing outside the desktop app', async () => {
    vi.stubEnv('MODE', 'production')
    expect(await askAppUpdate()).toBeNull()
    expect(fetch).not.toHaveBeenCalled()
  })

  // No body: the app runs the server's part itself, never in a tab
  it('asks with no body and reads the answer', async () => {
    vi.mocked(fetch).mockResolvedValue(
      new Response('{"started":true,"choice":"both","serverStep":"updater"}', {
        status: 202,
      }),
    )
    expect(await askAppUpdate()).toEqual({
      started: true,
      choice: 'both',
      serverStep: 'updater',
    })
    expect(fetch).toHaveBeenCalledWith(APP_UPDATE_PATH, { method: 'POST' })
    vi.mocked(fetch).mockResolvedValue(
      new Response('{"started":true,"serverStep":"none"}', { status: 202 }),
    )
    expect((await askAppUpdate())?.serverStep).toBe('none')
  })

  it('reads an odd or missing step as the app updating it itself', async () => {
    vi.mocked(fetch).mockResolvedValue(
      new Response('{"started":true,"serverStep":"task","choice":3}', {
        status: 202,
      }),
    )
    expect(await askAppUpdate()).toEqual({
      started: true,
      choice: undefined,
      serverStep: 'updater',
    })
    vi.mocked(fetch).mockResolvedValue(new Response('no json', { status: 202 }))
    expect((await askAppUpdate())?.serverStep).toBe('updater')
  })

  // The user said no in the app's dialog: nothing to show
  it('reads Cancel as not started', async () => {
    vi.mocked(fetch).mockResolvedValue(
      new Response('{"started":false}', { status: 200 }),
    )
    expect(await askAppUpdate()).toEqual({ started: false })
  })

  // One already asked or running reads as started; one waiting for its
  // restart as ready, never as a start that shows nothing
  it('tells a ready update from a running one', async () => {
    vi.mocked(fetch).mockResolvedValue(
      new Response('{"code":"update_busy"}', { status: 409 }),
    )
    expect(await askAppUpdate()).toEqual({
      started: true,
      serverStep: 'updater',
    })
    vi.mocked(fetch).mockResolvedValue(new Response(null, { status: 409 }))
    expect((await askAppUpdate())?.started).toBe(true)
    vi.mocked(fetch).mockResolvedValue(
      new Response('{"code":"update_ready"}', { status: 409 }),
    )
    expect(await askAppUpdate()).toEqual({ started: false, ready: true })
  })

  it('is null when the app refused or cannot be reached', async () => {
    vi.mocked(fetch).mockResolvedValue(new Response(null, { status: 503 }))
    expect(await askAppUpdate()).toBeNull()
    vi.mocked(fetch).mockRejectedValue(new Error('gone'))
    expect(await askAppUpdate()).toBeNull()
  })
})

describe('the update status', () => {
  it('reads the app answer', async () => {
    vi.mocked(fetch).mockResolvedValue(
      new Response(
        '{"state":"app","to":"2.46.0","done":57,"total":100,"message":"m","details":true}',
      ),
    )
    expect(await readUpdateStatus()).toEqual({
      state: 'app',
      to: '2.46.0',
      done: 57,
      total: 100,
      message: 'm',
      details: true,
    })
    expect(fetch).toHaveBeenCalledWith('/desktop/update-status')
  })

  it('reads an unknown state as idle, and odd fields as none', async () => {
    vi.mocked(fetch).mockResolvedValue(
      new Response('{"state":"later","to":1,"done":"x","message":2}'),
    )
    expect(await readUpdateStatus()).toEqual({
      state: 'idle',
      to: undefined,
      done: undefined,
      total: undefined,
      message: undefined,
      details: false,
    })
  })

  it('is null outside the app, on an error or without an answer', async () => {
    vi.mocked(fetch).mockResolvedValue(new Response(null, { status: 403 }))
    expect(await readUpdateStatus()).toBeNull()
    vi.mocked(fetch).mockRejectedValue(new Error('gone'))
    expect(await readUpdateStatus()).toBeNull()
    vi.stubEnv('MODE', 'production')
    vi.mocked(fetch).mockClear()
    expect(await readUpdateStatus()).toBeNull()
    expect(fetch).not.toHaveBeenCalled()
  })

  it('restarts and cancels with a POST, true on 204', async () => {
    vi.mocked(fetch).mockResolvedValue(new Response(null, { status: 204 }))
    expect(await restartForUpdate()).toBe(true)
    expect(fetch).toHaveBeenCalledWith('/desktop/update-restart', {
      method: 'POST',
    })
    expect(await cancelUpdate()).toBe(true)
    expect(fetch).toHaveBeenCalledWith('/desktop/update-cancel', {
      method: 'POST',
    })
    vi.mocked(fetch).mockResolvedValue(
      new Response('{"code":"update_not_ready"}', { status: 409 }),
    )
    expect(await restartForUpdate()).toBe(false)
    vi.mocked(fetch).mockRejectedValue(new Error('gone'))
    expect(await cancelUpdate()).toBe(false)
    vi.stubEnv('MODE', 'production')
    vi.mocked(fetch).mockClear()
    expect(await restartForUpdate()).toBe(false)
    expect(fetch).not.toHaveBeenCalled()
  })
})

describe('the details page', () => {
  it('opens with a full navigation', () => {
    const go = vi.fn()
    openAppUpdatePage(go)
    expect(go).toHaveBeenCalledWith(APP_UPDATE_PATH)
    const assign = vi.fn()
    vi.stubGlobal('location', { assign })
    openAppUpdatePage()
    expect(assign).toHaveBeenCalledWith(APP_UPDATE_PATH)
  })

  it('stands in for the task where no tab can type', () => {
    expect(APP_UPDATE_CODES.has('unsupported_shell')).toBe(true)
    expect(APP_UPDATE_CODES.has('no_client')).toBe(true)
    expect(APP_UPDATE_CODES.has('shell_busy')).toBe(false)
  })
})
