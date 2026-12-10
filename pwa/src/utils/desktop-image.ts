// An image of another host in a previewed Markdown file, in the desktop app
// only (desktop.ts), once the user asked for that file's: the app's Go side
// reads it on this machine (GET IMAGE_PATH?url=, desktop/internal/core/
// remote_image.go) and the page shows the bytes from a blob: URL, or an SVG
// from a data: URL, so its CSP (img-src 'self' data: blob:) is unchanged.
// fetch carries the app's token (desktop-net.ts). A refusal throws a
// RequestError with the app's code (refused, not_image, too_large,
// unreachable, too_busy).
import { imageSource } from '../hooks/use-image-blob'
import { RequestError } from '../hooks/use-mux-api'

export const IMAGE_PATH = '/desktop/image'

export async function fetchDesktopImage(
  url: string,
  signal?: AbortSignal,
): Promise<{ url: string } | { blob: Blob }> {
  const res = await fetch(`${IMAGE_PATH}?${new URLSearchParams({ url })}`, {
    signal,
  })
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as {
      code?: unknown
      error?: unknown
    }
    throw new RequestError(
      res.status,
      typeof body.code === 'string' ? body.code : '',
      typeof body.error === 'string' ? body.error : `image: ${res.status}`,
    )
  }
  // The type Go read from the bytes; imageSource reads them again and
  // never makes a blob: URL of a document type
  const src = await imageSource(await res.blob(), '')
  return 'url' in src ? { url: src.url } : { blob: src.blob }
}
