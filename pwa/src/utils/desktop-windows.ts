// The desktop app's windows (desktop.ts): the webview opens none itself
// (window.open answers null, desktop-net.ts), so the page asks the app's Go
// side, which opens a window of the app on a link of it. A window Go opened
// has no opener: "Open in main window" asks Go too, which sends the main
// window there and closes this one. The token goes with every request to
// the app (installFetch in desktop-net.ts).

export const WINDOW_PATH = '/desktop/window'
export const WINDOW_MAIN_PATH = '/desktop/window/main'

// ok, too many windows open, one opened just now (a double click: say
// nothing), or failed
export type DesktopWindowResult = 'ok' | 'too_many' | 'too_fast' | 'failed'

async function post(path: string, body: unknown): Promise<Response | null> {
  try {
    return await fetch(path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    })
  } catch {
    return null
  }
}

async function errorCode(res: Response): Promise<string> {
  try {
    const body = (await res.json()) as { code?: unknown }
    return typeof body.code === 'string' ? body.code : ''
  } catch {
    return ''
  }
}

// Opens link (/, ?machine=…, #/…, never an origin) in a window of its own;
// popup asks for the smaller size of a Shift+Click.
export async function openDesktopWindow(
  link: string,
  popup: boolean,
): Promise<DesktopWindowResult> {
  const res = await post(WINDOW_PATH, { link, popup })
  if (!res) return 'failed'
  if (res.ok) return 'ok'
  if (res.status === 429) {
    const code = await errorCode(res)
    if (code === 'too_many_windows') return 'too_many'
    if (code === 'too_fast') return 'too_fast'
  }
  return 'failed'
}

// Sends the main window to link and closes this one: false when it did not.
export async function openInMainDesktop(link: string): Promise<boolean> {
  const res = await post(WINDOW_MAIN_PATH, { link })
  return !!res?.ok
}
