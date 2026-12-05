import { afterEach, describe, expect, it, vi } from 'vitest'
import { setCurrentMachineForTest } from './api-base'
import {
  openInWindow,
  openMachineInWindow,
  POPUP_FEATURES,
} from './open-window'

describe('openInWindow', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('opens the link in a new window, sized when a popup', () => {
    const open = vi.spyOn(window, 'open').mockReturnValue({} as Window)
    expect(openInWindow('#/s/w/t?solo=1')).toBe(true)
    expect(open).toHaveBeenLastCalledWith(
      `${window.location.origin}/#/s/w/t?solo=1`,
      '_blank',
      undefined,
    )
    expect(openInWindow('#/overview?solo=1', true)).toBe(true)
    expect(open).toHaveBeenLastCalledWith(
      `${window.location.origin}/#/overview?solo=1`,
      '_blank',
      POPUP_FEATURES,
    )
  })

  it('is false when the browser blocks it', () => {
    vi.spyOn(window, 'open').mockReturnValue(null)
    expect(openInWindow('#/overview?solo=1')).toBe(false)
  })
})

describe('openMachineInWindow', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('opens the app on a machine in a new window, sized when a popup', () => {
    const open = vi.spyOn(window, 'open').mockReturnValue({} as Window)
    expect(openMachineInWindow('0123456789abcdef')).toBe(true)
    expect(open).toHaveBeenLastCalledWith(
      `${window.location.origin}/?machine=0123456789abcdef`,
      '_blank',
      undefined,
    )
    // This machine, and an id that is none, open the app on this server
    expect(openMachineInWindow('', true)).toBe(true)
    expect(open).toHaveBeenLastCalledWith(
      `${window.location.origin}/`,
      '_blank',
      POPUP_FEATURES,
    )
    openMachineInWindow('../x')
    expect(open).toHaveBeenLastCalledWith(
      `${window.location.origin}/`,
      '_blank',
      undefined,
    )
  })

  it('is false when the browser blocks it', () => {
    vi.spyOn(window, 'open').mockReturnValue(null)
    expect(openMachineInWindow('0123456789abcdef')).toBe(false)
  })
})

// The desktop app's webview opens no window: Go does, on a link of the app
describe('in the desktop app', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllEnvs()
    setCurrentMachineForTest('')
  })

  function desktop(answer = 200) {
    vi.stubEnv('MODE', 'desktop')
    const open = vi.spyOn(window, 'open')
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValue(new Response('{}', { status: answer }))
    const body = (i = 0) =>
      JSON.parse(String(fetchSpy.mock.calls[i][1]?.body)) as unknown
    return { open, fetchSpy, body }
  }

  it('asks Go for a window on the link, on the machine open here', async () => {
    const { open, fetchSpy, body } = desktop()
    setCurrentMachineForTest('0123456789abcdef')
    const report = vi.fn()
    expect(openInWindow('#/s/g/t/p?solo=1', true, report)).toBe(true)
    await vi.waitFor(() => expect(report).toHaveBeenCalledWith('ok'))
    expect(fetchSpy.mock.calls[0][0]).toBe('/desktop/window')
    expect(body()).toEqual({
      link: '/?machine=0123456789abcdef#/s/g/t/p?solo=1',
      popup: true,
    })
    expect(open).not.toHaveBeenCalled()
  })

  it('opens a machine with no fragment, this server at the root', async () => {
    const { open, body } = desktop()
    expect(openMachineInWindow('0123456789abcdef')).toBe(true)
    expect(openMachineInWindow('', true)).toBe(true)
    await vi.waitFor(() => expect(body(1)).toBeDefined())
    expect(body(0)).toEqual({
      link: '/?machine=0123456789abcdef',
      popup: false,
    })
    expect(body(1)).toEqual({ link: '/', popup: true })
    expect(open).not.toHaveBeenCalled()
  })

  it('reports what Go answered', async () => {
    desktop(409)
    const report = vi.fn()
    openMachineInWindow('', false, report)
    await vi.waitFor(() => expect(report).toHaveBeenCalledWith('failed'))
  })
})

describe('on the web', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('never asks the desktop routes', () => {
    vi.spyOn(window, 'open').mockReturnValue({} as Window)
    const fetchSpy = vi.spyOn(globalThis, 'fetch')
    openInWindow('#/overview?solo=1')
    openMachineInWindow('0123456789abcdef')
    expect(fetchSpy).not.toHaveBeenCalled()
  })
})
