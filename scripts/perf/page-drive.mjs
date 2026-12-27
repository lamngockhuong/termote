// The desktop app's page on macOS and Linux, whose WebKit has no DevTools
// port: a development build runs what this sends over a Unix socket in the
// run's own folder (desktop/internal/core/drive_dev.go). The same calls as
// page-cdp.mjs; WebKit tells no JS heap, DOM node or listener count, and
// collects garbage only when it likes.
import net from 'node:net'

export async function drivePage(socket) {
  const c = net.connect(socket)
  await new Promise((ok, ko) => {
    c.once('connect', ok)
    c.once('error', ko)
  })
  let id = 0
  let buf = ''
  const pending = new Map()
  c.setEncoding('utf8')
  c.on('data', (d) => {
    buf += d
    for (let i; (i = buf.indexOf('\n')) >= 0; buf = buf.slice(i + 1)) {
      const a = JSON.parse(buf.slice(0, i))
      pending.get(a.id)?.(a)
      pending.delete(a.id)
    }
  })
  // The app ended: every call still waiting fails
  const ended = () => {
    for (const done of pending.values()) done({ error: 'the app closed its drive' })
    pending.clear()
  }
  c.on('error', ended)
  c.on('close', ended)
  const send = (method, params = {}, timeoutMs = 120_000) =>
    new Promise((ok, ko) => {
      if (c.destroyed) return ko(new Error('the app closed its drive'))
      const i = ++id
      const timer = setTimeout(() => {
        pending.delete(i)
        ko(new Error(`${method}: no answer in ${timeoutMs / 1000} s`))
      }, timeoutMs)
      pending.set(i, (a) => {
        clearTimeout(timer)
        a.error ? ko(new Error(`page: ${a.error}`)) : ok(a.result)
      })
      c.write(`${JSON.stringify({ id: i, method, ...params })}\n`)
    })
  return {
    evaluate: (expression, timeoutMs) => send('eval', { expression }, timeoutMs),
    collectGarbage: async () => {},
    counters: async () => ({ heapMB: null, nodes: null, listeners: null }),
    // Counted by the app: WebKit keeps no resource timing for its scheme
    watchFetches: async () => {},
    fetches: (seen, until = 0) => send('requests', { seen, until }),
    minimise: () => send('minimise'),
    version: async () => (await send('info')).webkit,
    close: () => c.destroy(),
  }
}
