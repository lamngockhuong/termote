import { afterEach, describe, expect, it, vi } from 'vitest'
import { RequestError } from '../hooks/use-mux-api'
import { fetchDesktopImage, IMAGE_PATH } from './desktop-image'

afterEach(() => vi.unstubAllGlobals())

const PNG = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])

describe('fetchDesktopImage', () => {
  it('asks the app for the URL and keeps a raster image as a blob of its type', async () => {
    const fetch = vi.fn(
      async () =>
        new Response(PNG, { headers: { 'Content-Type': 'text/html' } }),
    )
    vi.stubGlobal('fetch', fetch)
    const src = await fetchDesktopImage('https://cdn.example/a b.png?x=1')
    const [url] = fetch.mock.calls[0] as unknown as [string]
    const u = new URL(url, 'http://h')
    expect(u.pathname).toBe(IMAGE_PATH)
    expect(u.searchParams.get('url')).toBe('https://cdn.example/a b.png?x=1')
    expect('blob' in src && src.blob.type).toBe('image/png')
  })

  it('makes an SVG a data: URL, never a blob', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () =>
          new Response('<svg xmlns="http://www.w3.org/2000/svg"/>', {
            headers: { 'Content-Type': 'image/svg+xml' },
          }),
      ),
    )
    const src = await fetchDesktopImage('https://cdn.example/a.svg')
    expect('url' in src && src.url).toMatch(/^data:image\/svg\+xml;base64,/)
  })

  it("throws the app's code", async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () =>
          new Response(JSON.stringify({ code: 'not_image', error: 'x' }), {
            status: 415,
          }),
      ),
    )
    const err = await fetchDesktopImage('https://cdn.example/a').catch((e) => e)
    expect(err).toBeInstanceOf(RequestError)
    expect(err).toMatchObject({ status: 415, code: 'not_image' })
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('oops', { status: 502 })),
    )
    await expect(
      fetchDesktopImage('https://cdn.example/a'),
    ).rejects.toMatchObject({ status: 502, code: '' })
  })
})
