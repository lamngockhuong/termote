import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  CACHE_BYTES,
  holdThumbnails,
  loadImage,
  loadThumbnail,
  RETRY_DELAYS,
  resetThumbnails,
  ThumbnailError,
} from './image-load-queue'

const PNG = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]
const png = (size = 16) => {
  const bytes = new Uint8Array(size)
  bytes.set(PNG)
  return bytes
}

// A fetch whose answers the test gives one by one, in the order asked
interface Pending {
  url: string
  signal: AbortSignal
  answer: (res: Response) => void
  fail: (error: unknown) => void
}
let pending: Pending[] = []
const fetchMock = vi.fn(
  (url: string, init: RequestInit) =>
    new Promise<Response>((answer, fail) => {
      const signal = init.signal as AbortSignal
      signal.addEventListener('abort', () => fail(signal.reason))
      pending.push({ url, signal, answer, fail })
    }),
)
const flush = () => new Promise((r) => setTimeout(r, 0))
const settle = async () => {
  for (let i = 0; i < 5; i++) await flush()
}

beforeEach(() => {
  pending = []
  fetchMock.mockClear()
  vi.stubGlobal('fetch', fetchMock)
})
afterEach(() => {
  resetThumbnails()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('loadThumbnail', () => {
  it('reads one image at a time, in order', async () => {
    const a = loadThumbnail('/a', new AbortController().signal)
    const b = loadThumbnail('/b', new AbortController().signal)
    expect(pending.map((p) => p.url)).toEqual(['/a'])
    pending[0].answer(new Response(png()))
    const blob = await a
    expect(blob.type).toBe('image/png')
    await settle()
    expect(pending.map((p) => p.url)).toEqual(['/a', '/b'])
    pending[1].answer(new Response(png()))
    await expect(b).resolves.toBeInstanceOf(Blob)
  })

  it('keeps what it read, so the same image is not read again', async () => {
    const a = loadThumbnail('/a', new AbortController().signal)
    pending[0].answer(new Response(png()))
    const first = await a
    await expect(
      loadThumbnail('/a', new AbortController().signal),
    ).resolves.toBe(first)
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('forgets the least recently used images past its budget, and never keeps one over it', async () => {
    const read = async (url: string, size: number) => {
      const p = loadThumbnail(url, new AbortController().signal)
      await settle()
      pending[pending.length - 1].answer(new Response(png(size)))
      return p
    }
    const half = CACHE_BYTES / 2
    await read('/a', half)
    await read('/b', half)
    // /a used again: /b is now the oldest
    await loadThumbnail('/a', new AbortController().signal)
    await read('/c', half)
    expect(fetchMock).toHaveBeenCalledTimes(3)
    await loadThumbnail('/a', new AbortController().signal)
    expect(fetchMock).toHaveBeenCalledTimes(3)
    void loadThumbnail('/b', new AbortController().signal)
    await settle()
    expect(fetchMock).toHaveBeenCalledTimes(4)
    pending[3].answer(new Response(png(half)))
    await settle()
    // Too big to keep: read again each time
    await read('/big', CACHE_BYTES + 1)
    void loadThumbnail('/big', new AbortController().signal)
    await settle()
    expect(fetchMock).toHaveBeenCalledTimes(6)
  })

  it('tries a busy read again after a pause, then gives up', async () => {
    vi.useFakeTimers()
    const a = loadThumbnail('/a', new AbortController().signal)
    const caught = a.catch((e) => e)
    for (const delay of RETRY_DELAYS) {
      pending[pending.length - 1].answer(new Response('', { status: 429 }))
      await vi.advanceTimersByTimeAsync(delay - 1)
      const asked = fetchMock.mock.calls.length
      await vi.advanceTimersByTimeAsync(1)
      expect(fetchMock).toHaveBeenCalledTimes(asked + 1)
    }
    pending[pending.length - 1].answer(new Response('', { status: 429 }))
    const error = await caught
    expect(error).toBeInstanceOf(ThumbnailError)
    expect(error.status).toBe(429)
  })

  it('lets the next image go while a busy one waits, then takes it up first', async () => {
    vi.useFakeTimers()
    const a = loadThumbnail('/a', new AbortController().signal)
    void loadThumbnail('/b', new AbortController().signal)
    void loadThumbnail('/c', new AbortController().signal)
    pending[0].answer(new Response('', { status: 429 }))
    await vi.advanceTimersByTimeAsync(0)
    expect(pending.map((p) => p.url)).toEqual(['/a', '/b'])
    await vi.advanceTimersByTimeAsync(RETRY_DELAYS[0])
    pending[1].answer(new Response(png()))
    await vi.advanceTimersByTimeAsync(0)
    expect(pending.map((p) => p.url)).toEqual(['/a', '/b', '/a'])
    pending[2].answer(new Response(png()))
    await expect(a).resolves.toBeInstanceOf(Blob)
  })

  it('tries a network failure again', async () => {
    vi.useFakeTimers()
    const a = loadThumbnail('/a', new AbortController().signal)
    pending[0].fail(new TypeError('offline'))
    await vi.advanceTimersByTimeAsync(RETRY_DELAYS[0])
    expect(fetchMock).toHaveBeenCalledTimes(2)
    pending[1].answer(new Response(png()))
    await expect(a).resolves.toBeInstanceOf(Blob)
  })

  it('fails at once on another error answer, its body let go', async () => {
    const a = loadThumbnail('/a', new AbortController().signal)
    const res = new Response('nope', { status: 404 })
    pending[0].answer(res)
    await expect(a).rejects.toMatchObject({ status: 404 })
    expect(fetchMock).toHaveBeenCalledTimes(1)
    // Cancelled, which marks it used
    expect(res.bodyUsed).toBe(true)
    // One with no body at all
    const b = loadThumbnail('/b', new AbortController().signal)
    await settle()
    pending[1].answer(new Response(null, { status: 500 }))
    await expect(b).rejects.toMatchObject({ status: 500 })
  })

  it('refuses bytes that are no raster image: an SVG, or unknown bytes', async () => {
    const svg = loadThumbnail('/svg', new AbortController().signal)
    pending[0].answer(
      new Response('<svg xmlns="http://www.w3.org/2000/svg"/>', {
        headers: { 'Content-Type': 'image/svg+xml' },
      }),
    )
    await expect(svg).rejects.toMatchObject({ status: 0 })
    await settle()
    const odd = loadThumbnail('/odd', new AbortController().signal)
    await settle()
    pending[1].answer(new Response(new Uint8Array([1, 2, 3])))
    await expect(odd).rejects.toMatchObject({ status: 0 })
  })

  it('fails when the body cannot be read', async () => {
    const a = loadThumbnail('/a', new AbortController().signal)
    const res = new Response(png())
    vi.spyOn(res, 'blob').mockRejectedValue(new Error('cut'))
    pending[0].answer(res)
    await expect(a).rejects.toThrow('cut')
  })

  it('drops a read aborted while it waits, runs, or pauses', async () => {
    vi.useFakeTimers()
    const running = new AbortController()
    const waiting = new AbortController()
    const a = loadThumbnail('/a', running.signal).catch((e) => e)
    const b = loadThumbnail('/b', waiting.signal).catch((e) => e)
    void loadThumbnail('/c', new AbortController().signal)
    waiting.abort()
    expect(await b).toBeDefined()
    running.abort()
    expect(await a).toBeDefined()
    await vi.advanceTimersByTimeAsync(0)
    // /b never asked
    expect(pending.map((p) => p.url)).toEqual(['/a', '/c'])
    // One aborted in its pause after a busy answer is not asked again
    const pausing = new AbortController()
    const d = loadThumbnail('/d', pausing.signal).catch((e) => e)
    pending[1].answer(new Response(png()))
    await vi.advanceTimersByTimeAsync(0)
    pending[2].answer(new Response('', { status: 429 }))
    await vi.advanceTimersByTimeAsync(0)
    pausing.abort()
    expect(await d).toBeDefined()
    await vi.advanceTimersByTimeAsync(RETRY_DELAYS[0])
    expect(fetchMock).toHaveBeenCalledTimes(3)
  })

  it('starts nothing while held, and goes on once every hold is released', async () => {
    const release = holdThumbnails()
    const other = holdThumbnails()
    const a = loadThumbnail('/a', new AbortController().signal)
    await settle()
    expect(fetchMock).not.toHaveBeenCalled()
    release()
    release()
    await settle()
    expect(fetchMock).not.toHaveBeenCalled()
    other()
    await settle()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    pending[0].answer(new Response(png()))
    await expect(a).resolves.toBeInstanceOf(Blob)
  })
  it('forgets the reads still waiting on a reset', async () => {
    holdThumbnails()
    void loadThumbnail('/a', new AbortController().signal)
    resetThumbnails()
    void loadThumbnail('/b', new AbortController().signal)
    await settle()
    expect(pending.map((p) => p.url)).toEqual(['/b'])
  })
})

describe('loadImage', () => {
  it('reads at once while the thumbnails are held, and keeps the read', async () => {
    holdThumbnails()
    void loadThumbnail('/a', new AbortController().signal)
    const read = loadImage('/b', new AbortController().signal)
    await settle()
    // The thumbnail waits; the viewer's read does not
    expect(pending.map((p) => p.url)).toEqual(['/b'])
    pending[0].answer(new Response(png()))
    const blob = await read
    expect(blob.type).toBe('image/png')
    // Kept: neither the viewer nor a thumbnail reads it again
    expect(await loadImage('/b', new AbortController().signal)).toBe(blob)
    expect(await loadThumbnail('/b', new AbortController().signal)).toBe(blob)
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('takes a thumbnail read, and fails on an answer that is no image', async () => {
    const thumb = loadThumbnail('/a', new AbortController().signal)
    pending[0].answer(new Response(png()))
    const blob = await thumb
    expect(await loadImage('/a', new AbortController().signal)).toBe(blob)
    const busy = loadImage('/c', new AbortController().signal)
    await settle()
    pending[1].answer(new Response('busy', { status: 429 }))
    await expect(busy).rejects.toEqual(new ThumbnailError(429))
    const svg = loadImage('/d', new AbortController().signal)
    await settle()
    pending[2].answer(new Response('<svg/>'))
    await expect(svg).rejects.toEqual(new ThumbnailError(0))
  })
})
