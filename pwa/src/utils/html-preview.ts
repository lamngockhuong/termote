import {
  type DownloadCheck,
  type FilesTarget,
  filesUrl,
  RequestError,
  requestError,
} from '../hooks/use-mux-api'
import { isDesktop } from './desktop'

// An HTML file Files can preview in a sandboxed frame (files/html)
export function isHtmlPath(path: string): boolean {
  return /\.html?$/i.test(path)
}

// Which file files/html sends, and how
export interface HtmlPreviewQuery {
  reveal?: boolean
  // The page's own inline scripts run (still sandboxed, no network)
  scripts?: boolean
  // The hash of the file's last read: a new one loads the frame again
  v?: string
}

// The URL of the frame: /api/mux, or a machine's, as every files route. A
// page whose scripts run reads it, so it never holds the root's path: the
// check's id of the root is added to it (withRootId).
export function htmlPreviewUrl(
  target: FilesTarget,
  path: string,
  opts: HtmlPreviewQuery = {},
): string {
  return filesUrl(target, 'html', {
    path,
    reveal: opts.reveal ? '1' : undefined,
    scripts: opts.scripts ? '1' : undefined,
    v: opts.v,
  })
}

// The frame's url, naming the root by the id its check gave, when it did
export function withRootId(url: string, rootId?: string): string {
  return rootId ? `${url}&rootId=${encodeURIComponent(rootId)}` : url
}

// What the check answers. rootId: what the frame's URL names the root by, so
// a root that moved before the frame loads is still refused; undefined from
// a server without one (an older machine), whose check compared the root.
export interface HtmlCheck extends DownloadCheck {
  rootId?: string
}

// The preview's checks without its bytes, so a refusal can be told: a frame
// never tells the page why it failed. A refusal is a RequestError with the
// server's code (sensitive, too_large with size, busy, not_html,
// lfs_pointer, view_only), a 404, or a 409 with root (opts.root, the root the
// client saw, is not the pane's now). The app reads this one, not the page.
export async function checkHtmlPreview(
  target: FilesTarget,
  path: string,
  opts: { root?: string; reveal?: boolean },
  signal?: AbortSignal,
): Promise<HtmlCheck> {
  const url = filesUrl(target, 'html', {
    path,
    root: opts.root,
    reveal: opts.reveal ? '1' : undefined,
    check: '1',
  })
  const res = await fetch(url, { signal, cache: 'no-store' })
  if (!res.ok) throw await requestError(res, true)
  const { rootId, ...check } = (await res.json()) as HtmlCheck
  return typeof rootId === 'string' && rootId ? { ...check, rootId } : check
}

// The desktop app's frame route (desktop/internal/core/html_frame.go)
export const HTML_FRAME_PATH = '/desktop/html-frame'

// What the frame's src is set to for url. In the desktop app the frame
// cannot send the launch's token /api needs, and must never hold it: the
// page asks the app (with the token) for a one-time key to url, and the
// frame loads the app's route with that key.
export async function htmlFrameSrc(url: string): Promise<string> {
  if (!isDesktop()) return url
  const res = await fetch(HTML_FRAME_PATH, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ url }),
    cache: 'no-store',
  })
  if (!res.ok) throw await requestError(res, true)
  const { key } = (await res.json()) as { key?: unknown }
  if (typeof key !== 'string' || !key)
    throw new RequestError(0, 'failed', 'no key')
  return `${HTML_FRAME_PATH}?key=${encodeURIComponent(key)}`
}

// The tabs showing an HTML file's preview, by the file, and whether its
// scripts run there: in memory only, never saved, so a reload or another tab
// starts with the source and without scripts. A tab is `${paneId}\0${tabId}`,
// a file `${root}\0${path}`.
const shown = new Map<string, { file: string; scripts: boolean }>()

export interface HtmlPreviewState {
  preview: boolean
  scripts: boolean
}

export function htmlPreviewState(tab: string, file: string): HtmlPreviewState {
  const on = shown.get(tab)
  if (on === undefined) return { preview: false, scripts: false }
  // The tab shows another file now: what it chose is gone
  if (on.file !== file) {
    shown.delete(tab)
    return { preview: false, scripts: false }
  }
  return { preview: true, scripts: on.scripts }
}

// Sets the tab's choice for file; scripts only run in a preview shown
export function setHtmlPreviewState(
  tab: string,
  file: string,
  { preview, scripts }: HtmlPreviewState,
) {
  if (preview) shown.set(tab, { file, scripts })
  else shown.delete(tab)
}

// Forgets the pane's tabs that are no longer open
export function keepHtmlPreviews(paneId: string, openTabs: Iterable<string>) {
  const open = new Set(Array.from(openTabs, (id) => `${paneId}\u0000${id}`))
  for (const tab of [...shown.keys()])
    if (tab.startsWith(`${paneId}\u0000`) && !open.has(tab)) shown.delete(tab)
}

// Tests start with every tab on the source
export function resetHtmlPreviewsForTest() {
  shown.clear()
}
