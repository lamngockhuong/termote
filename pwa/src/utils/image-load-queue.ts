import { imageSource } from '../hooks/use-image-blob'

// The reads of the images a Chat message shows small (agent/image). The
// server reads at most 2 at once and answers 429 busy past that, each read
// decoding a whole transcript row: thumbnails go one at a time, so the
// other read stays free for the full-screen viewer, and none starts while a
// viewer is open. A 429 or a network failure is tried again after a pause;
// any other answer, or bytes that are no raster image, fails the read (the
// message shows its chip instead).

export const THUMBNAIL_READS = 1
// The pauses before each new try of a read the server was too busy for
export const RETRY_DELAYS = [500, 1000, 2000, 4000, 8000]
// The images kept read, so one scrolled away and back is not read again
export const CACHE_BYTES = 24 * 1024 * 1024

interface Job {
  url: string
  signal: AbortSignal
  tries: number
  timer?: ReturnType<typeof setTimeout>
  resolve: (blob: Blob) => void
  reject: (error: unknown) => void
}

const waiting: Job[] = []
let running = 0
let holds = 0
// Least recently used first
const cache = new Map<string, Blob>()
let cachedBytes = 0

function remember(url: string, blob: Blob) {
  if (blob.size > CACHE_BYTES) return
  cache.set(url, blob)
  cachedBytes += blob.size
  for (const [key, old] of cache) {
    if (cachedBytes <= CACHE_BYTES) break
    cache.delete(key)
    cachedBytes -= old.size
  }
}

function recall(url: string): Blob | undefined {
  const blob = cache.get(url)
  if (!blob) return undefined
  cache.delete(url)
  cache.set(url, blob)
  return blob
}

// A read that ended in an answer to give up on: its HTTP status, 0 for bytes
// that are no raster image
export class ThumbnailError extends Error {
  constructor(readonly status: number) {
    super(`thumbnail read failed: ${status}`)
  }
}

function pump() {
  while (holds === 0 && running < THUMBNAIL_READS && waiting.length > 0) {
    const job = waiting.shift() as Job
    running++
    void read(job).finally(() => {
      // Not below 0 after a reset for tests
      running = Math.max(0, running - 1)
      pump()
    })
  }
}

function retry(job: Job, error: unknown) {
  if (job.tries >= RETRY_DELAYS.length) {
    job.reject(error)
    return
  }
  job.timer = setTimeout(() => {
    job.timer = undefined
    waiting.unshift(job)
    pump()
  }, RETRY_DELAYS[job.tries])
  job.tries++
}

// The image res answers for url, as a blob of its raster type, kept for the
// next read. Throws a ThumbnailError for an answer to give up on (a 429
// included: the caller decides whether to try again).
async function readImage(res: Response, url: string): Promise<Blob> {
  if (!res.ok) {
    // Nothing to read in it: let the request end now
    void res.body?.cancel()
    throw new ThumbnailError(res.status)
  }
  // The server sends only PNG, JPEG, GIF or WebP; anything else (an SVG
  // above all, which imageSource never makes a blob of) is no image here
  const src = await imageSource(await res.blob(), '')
  if (!('blob' in src) || !src.type.startsWith('image/'))
    throw new ThumbnailError(0)
  remember(url, src.blob)
  return src.blob
}

async function read(job: Job) {
  let res: Response
  try {
    res = await fetch(job.url, { signal: job.signal })
  } catch (error) {
    if (job.signal.aborted) job.reject(error)
    else retry(job, error)
    return
  }
  try {
    job.resolve(await readImage(res, job.url))
  } catch (error) {
    if (error instanceof ThumbnailError && error.status === 429)
      retry(job, error)
    else job.reject(error)
  }
}

// The image at url, as a blob of its raster type: at once when kept, else
// once its turn comes. Aborting signal drops a read still waiting.
export function loadThumbnail(url: string, signal: AbortSignal): Promise<Blob> {
  const kept = recall(url)
  if (kept) return Promise.resolve(kept)
  return new Promise((resolve, reject) => {
    const job: Job = { url, signal, tries: 0, resolve, reject }
    signal.addEventListener(
      'abort',
      () => {
        clearTimeout(job.timer)
        const i = waiting.indexOf(job)
        if (i >= 0) waiting.splice(i, 1)
        reject(signal.reason)
      },
      { once: true },
    )
    waiting.push(job)
    pump()
  })
}

// The image the full-screen viewer shows: the thumbnail's own read when
// kept, else read at once, outside the queue (it takes the server's other
// slot, which the queue leaves free). The viewer never points an <img> at
// the server: the desktop app's proxy takes only requests that carry its
// token, which fetch adds and an <img> cannot.
export function loadImage(url: string, signal: AbortSignal): Promise<Blob> {
  const kept = recall(url)
  if (kept) return Promise.resolve(kept)
  return fetch(url, { signal }).then((res) => readImage(res, url))
}

// Holds the reads back while a full-screen viewer is open: its own read
// gets the server's other slot. Returns the release.
export function holdThumbnails(): () => void {
  holds++
  let released = false
  return () => {
    if (released) return
    released = true
    holds--
    pump()
  }
}

// For tests: forget every read, kept or waiting
export function resetThumbnails() {
  for (const job of waiting.splice(0)) clearTimeout(job.timer)
  running = 0
  holds = 0
  cache.clear()
  cachedBytes = 0
}
