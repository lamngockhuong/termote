import { afterEach, describe, expect, it, vi } from 'vitest'
import { desktopSave, SAVE_PATH } from './desktop-save'

function stubFetch(res: Response) {
  const fetch = vi.fn(async (_url: string, _init?: RequestInit) => res)
  vi.stubGlobal('fetch', fetch)
  return fetch
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('desktopSave', () => {
  it('asks the app to save a route of the server by its path', async () => {
    const fetch = stubFetch(Response.json({ saved: true }))
    const saved = await desktopSave('a b.txt', {
      url: 'http://localhost:3000/api/mux/panes/%251/files/download?path=a',
    })
    expect(saved).toBe(true)
    const [url, init] = fetch.mock.calls[0]
    const u = new URL(url, 'http://h')
    expect(u.pathname).toBe(SAVE_PATH)
    expect(u.searchParams.get('name')).toBe('a b.txt')
    expect(u.searchParams.get('url')).toBe(
      '/api/mux/panes/%251/files/download?path=a',
    )
    expect(init?.method).toBe('POST')
    expect(init?.body).toBeUndefined()
  })

  it('sends a file the page made as the body', async () => {
    const fetch = stubFetch(Response.json({ saved: false }))
    const body = new Blob(['{}'])
    expect(await desktopSave('x.json', { body })).toBe(false)
    const [url, init] = fetch.mock.calls[0]
    expect(new URL(url, 'http://h').searchParams.has('url')).toBe(false)
    expect(init?.body).toBe(body)
  })

  it('reads an answer that is no JSON as not saved', async () => {
    stubFetch(new Response('ok'))
    expect(await desktopSave('x', { body: new Blob([]) })).toBe(false)
  })

  it('throws when the app refuses', async () => {
    stubFetch(new Response('', { status: 500 }))
    await expect(desktopSave('x', { body: new Blob([]) })).rejects.toThrow(
      'save failed: 500',
    )
  })
})
