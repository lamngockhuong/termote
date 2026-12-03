// Saving a file in the desktop app (desktop.ts): the app's Go side asks
// where with the system's save dialog and writes the file there. A webview
// would otherwise hold a whole download in memory (WebView2), or save
// nothing at all for a link with download.
//
// POST SAVE_PATH?name=<name>: with url=<the app's own /api URL>, Go reads
// that route itself and writes what it sends; without, the request's body
// is the file. Go answers {"saved": false} when the dialog was cancelled.

export const SAVE_PATH = '/desktop/save'

// What was saved: false when the user cancelled
export async function desktopSave(
  name: string,
  from: { url: string } | { body: Blob },
): Promise<boolean> {
  const q = new URLSearchParams({ name })
  let body: Blob | undefined
  if ('url' in from) {
    const u = new URL(from.url, window.location.href)
    q.set('url', u.pathname + u.search)
  } else {
    body = from.body
  }
  const res = await fetch(`${SAVE_PATH}?${q}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/octet-stream' },
    body,
  })
  if (!res.ok) throw new Error(`save failed: ${res.status}`)
  const data = (await res.json().catch(() => null)) as {
    saved?: unknown
  } | null
  return data?.saved === true
}
