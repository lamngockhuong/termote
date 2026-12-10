import { useEffect, useState } from 'react'
import { fetchDesktopImage } from '../utils/desktop-image'
import { imageSource } from './use-image-blob'
import { fetchFileImage, RequestError } from './use-mux-api'

// Where a Markdown preview reads the images its file names: the pane, its
// root and Place, through files/raw (never with reveal: a sensitive image
// stays a link)
export interface MarkdownImages {
  paneId: string
  root?: string
  place?: string
}

// What a Markdown preview reads: an image under the pane's root through
// files/raw, or one of another host through the desktop app
// (desktop-image.ts), once the user asked for that file's
export type MarkdownImageSource =
  | { kind: 'file'; images: MarkdownImages; path: string }
  | { kind: 'remote'; url: string }

// How many images of Markdown previews are read at once. files/raw serves
// four at a time and never the last one to a view-only client: one is left
// for the image viewer, and the others wait their turn here. The desktop
// app's route reads four at once too.
export const MAX_IMAGE_READS = 3
// A read refused as busy (another view took the slots) is tried again this
// many times, a little later each time
const BUSY_RETRIES = 3
const BUSY_WAIT = 400

let reading = 0
const waiting: (() => void)[] = []

// A turn to read: resolves with the function that gives it back, at once
// while fewer than MAX_IMAGE_READS are read, else when one ends. Rejected
// when signal aborts first.
function takeTurn(signal: AbortSignal): Promise<() => void> {
  return new Promise((resolve, reject) => {
    const start = () => {
      reading++
      // Called once, by readImage's finally
      resolve(() => {
        reading--
        waiting.shift()?.()
      })
    }
    if (reading < MAX_IMAGE_READS) {
      start()
      return
    }
    const go = () => {
      signal.removeEventListener('abort', drop)
      start()
    }
    // Still waiting: go removes this listener once its turn comes
    const drop = () => {
      waiting.splice(waiting.indexOf(go), 1)
      reject(signal.reason)
    }
    waiting.push(go)
    signal.addEventListener('abort', drop, { once: true })
  })
}

const pause = (ms: number, signal: AbortSignal) =>
  new Promise<void>((resolve, reject) => {
    const timer = setTimeout(resolve, ms)
    signal.addEventListener(
      'abort',
      () => {
        clearTimeout(timer)
        reject(signal.reason)
      },
      { once: true },
    )
  })

async function readOnce(
  source: MarkdownImageSource,
  signal: AbortSignal,
): Promise<{ url: string } | { blob: Blob }> {
  if (source.kind === 'remote') return fetchDesktopImage(source.url, signal)
  const { images, path } = source
  const blob = await fetchFileImage(
    { paneId: images.paneId, place: images.place },
    path,
    { root: images.root },
    signal,
  )
  const src = await imageSource(blob, path)
  return 'url' in src ? { url: src.url } : { blob: src.blob }
}

async function readImage(
  source: MarkdownImageSource,
  signal: AbortSignal,
): Promise<{ url: string } | { blob: Blob }> {
  for (let attempt = 0; ; attempt++) {
    const done = await takeTurn(signal)
    try {
      return await readOnce(source, signal)
    } catch (e) {
      const busy =
        e instanceof RequestError &&
        (e.code === 'busy' || e.code === 'too_busy')
      if (!busy || attempt >= BUSY_RETRIES) throw e
    } finally {
      done()
    }
    await pause(BUSY_WAIT * (attempt + 1), signal)
  }
}

// The image source names as a URL to show: a blob: URL of its raster type,
// an SVG as a data: URL (imageSource), so the page's CSP (img-src 'self'
// data: blob:) is unchanged. Read only once near is true; undefined while it
// is not read yet, 'error' when it cannot be (missing, too large, sensitive,
// busy...), and nothing is read without a source. The blob: URL is revoked
// once replaced or unmounted.
export function useMarkdownImage(
  source: MarkdownImageSource | null,
  near: boolean,
): string | undefined {
  const [url, setUrl] = useState<string>()
  const active = !!source && near
  // The source compared by its fields
  const key = !source
    ? ''
    : source.kind === 'remote'
      ? JSON.stringify([source.url])
      : JSON.stringify([
          source.images.paneId,
          source.images.root,
          source.images.place,
          source.path,
        ])

  // biome-ignore lint/correctness/useExhaustiveDependencies: the source compared by key
  useEffect(() => {
    setUrl(undefined)
    if (!active || !source) return
    const ctl = new AbortController()
    readImage(source, ctl.signal).then(
      (src) => {
        if (ctl.signal.aborted) return
        setUrl('url' in src ? src.url : URL.createObjectURL(src.blob))
      },
      () => {
        if (!ctl.signal.aborted) setUrl('error')
      },
    )
    return () => ctl.abort()
  }, [active, key])

  useEffect(() => {
    if (url?.startsWith('blob:')) return () => URL.revokeObjectURL(url)
  }, [url])

  return url
}
