import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  openDesktopWindow,
  openInMainDesktop,
  WINDOW_MAIN_PATH,
  WINDOW_PATH,
} from './desktop-windows'

function answer(status: number, body: unknown = {}) {
  return vi
    .spyOn(globalThis, 'fetch')
    .mockResolvedValue(new Response(JSON.stringify(body), { status }))
}

afterEach(() => {
  vi.restoreAllMocks()
})

describe('openDesktopWindow', () => {
  it('posts the link as JSON', async () => {
    const fetchSpy = answer(200, { ok: true })
    expect(await openDesktopWindow('/?machine=0123456789abcdef', true)).toBe(
      'ok',
    )
    const [url, init] = fetchSpy.mock.calls[0]
    expect(url).toBe(WINDOW_PATH)
    expect(init?.method).toBe('POST')
    expect(new Headers(init?.headers).get('Content-Type')).toBe(
      'application/json',
    )
    expect(JSON.parse(String(init?.body))).toEqual({
      link: '/?machine=0123456789abcdef',
      popup: true,
    })
  })

  it.each([
    [429, { code: 'too_many_windows' }, 'too_many'],
    [429, { code: 'too_fast' }, 'too_fast'],
    [429, 'not json', 'failed'],
    [409, { code: 'not_ready' }, 'failed'],
    [403, { code: 'desktop_refused' }, 'failed'],
    [400, { code: 'bad_link' }, 'failed'],
  ])('answers %i %j as %s', async (status, body, want) => {
    answer(status, body)
    expect(await openDesktopWindow('/', false)).toBe(want)
  })

  it('fails on a 429 whose body is not JSON', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response('not json', { status: 429 }),
    )
    expect(await openDesktopWindow('/', false)).toBe('failed')
  })

  it('fails when the request does', async () => {
    vi.spyOn(globalThis, 'fetch').mockRejectedValue(new TypeError('offline'))
    expect(await openDesktopWindow('/', false)).toBe('failed')
  })
})

describe('openInMainDesktop', () => {
  it('posts the link, true when Go took it', async () => {
    const fetchSpy = answer(200, { ok: true })
    expect(await openInMainDesktop('/#/s/a/b/c')).toBe(true)
    expect(fetchSpy.mock.calls[0][0]).toBe(WINDOW_MAIN_PATH)
    expect(JSON.parse(String(fetchSpy.mock.calls[0][1]?.body))).toEqual({
      link: '/#/s/a/b/c',
    })
  })

  it('is false when Go refused or the request failed', async () => {
    answer(403, { code: 'not_a_window' })
    expect(await openInMainDesktop('/')).toBe(false)
    vi.spyOn(globalThis, 'fetch').mockRejectedValue(new TypeError('offline'))
    expect(await openInMainDesktop('/')).toBe(false)
  })
})
