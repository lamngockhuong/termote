// Termote listens on 127.0.0.1 only, never on ::1 (another user of the host
// could hold that port). A page opened through "localhost" makes the browser
// try ::1 first on every new connection: refused at once on most hosts, but
// on Windows with WSL's mirrored network the attempt hangs until the browser
// falls back to 127.0.0.1, about 300 ms for each terminal stream opened.

// The same page at 127.0.0.1 when it was opened through localhost, else null.
// Only a web page: the desktop app's page is wails://localhost, which no
// network address serves.
export function loopbackAddress(
  loc: Pick<Location, 'hostname' | 'href'> = window.location,
): string | null {
  if (loc.hostname !== 'localhost') return null
  const url = new URL(loc.href)
  if (url.protocol !== 'http:' && url.protocol !== 'https:') return null
  url.hostname = '127.0.0.1'
  return url.href
}
