// A Chromium page (WebView2's, Chrome's) over its DevTools port, on loopback
// only: the page is driven through Runtime.evaluate, and the Network domain is
// never enabled (a client with it on makes the renderer keep every response
// body). page-drive.mjs is the same page over WebKit.
import { randomBytes } from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'
import { fetchCounter } from './api-cost.mjs'
import { round } from './numbers.mjs'


export async function getJSON(port, p) {
  const res = await fetch(`http://127.0.0.1:${port}${p}`, { signal: AbortSignal.timeout(3000) })
  return res.json()
}
function loopbackOnly(wsUrl) {
  const u = new URL(wsUrl)
  if (u.hostname !== '127.0.0.1' && u.hostname !== 'localhost') throw new Error('DevTools offered a non-loopback address')
  return wsUrl
}
export function cdp(wsUrl) {
  const ws = new WebSocket(loopbackOnly(wsUrl))
  let id = 0
  const pending = new Map()
  const handlers = []
  ws.onmessage = (m) => {
    const d = JSON.parse(m.data)
    if (d.id && pending.has(d.id)) {
      pending.get(d.id)(d)
      pending.delete(d.id)
    } else for (const h of handlers) h(d)
  }
  // A closed target (the renderer crashed, the window went) fails every
  // call still waiting, instead of leaving the run waiting for ever
  ws.onclose = () => {
    for (const done of pending.values()) done({ error: { message: 'DevTools connection closed' } })
    pending.clear()
  }
  return new Promise((ok, ko) => {
    ws.onerror = () => ko(new Error('DevTools connection failed'))
    ws.onopen = () =>
      ok({
        on: (h) => handlers.push(h),
        off: (h) => handlers.splice(handlers.indexOf(h) >>> 0, 1),
        closed: new Promise((r) => ws.addEventListener('close', r)),
        close: () => ws.close(),
        send: (method, params = {}, timeoutMs = 120_000) =>
          new Promise((r, j) => {
            if (method.startsWith('Network.')) return j(new Error('the Network domain is never used'))
            const i = ++id
            const timer = setTimeout(() => {
              pending.delete(i)
              j(new Error(`${method}: no answer in ${timeoutMs / 1000} s`))
            }, timeoutMs)
            pending.set(i, (d) => {
              clearTimeout(timer)
              d.error ? j(new Error(`${method}: ${d.error.message}`)) : r(d.result)
            })
            ws.send(JSON.stringify({ id: i, method, params }))
          }),
      })
  })
}
export async function portFree(port) {
  try {
    await getJSON(port, '/json/version')
    return false
  } catch {
    return true
  }
}

// The page at a target of that port, as measure.mjs uses it
export async function cdpPage(target) {
  const page = await cdp(target.webSocketDebuggerUrl)
  return {
    evaluate: async (expression, timeoutMs) => {
      const r = await page.send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true }, timeoutMs)
      if (r.exceptionDetails) throw new Error(`page: ${r.exceptionDetails.text}`)
      return r.result?.value
    },
    collectGarbage: () => page.send('HeapProfiler.collectGarbage'),
    counters: async () => {
      const heap = await page.send('Runtime.getHeapUsage')
      const dom = await page.send('Memory.getDOMCounters')
      return { heapMB: round(heap.usedSize / 1048576), nodes: dom.nodes, listeners: dom.jsEventListeners }
    },
    // Resource timing is summed and cleared every 30 s, so its 250-entry
    // buffer never fills
    watchFetches() {
      return this.evaluate('performance.setResourceTimingBufferSize(5000)')
    },
    fetches(seen, until) {
      return this.evaluate(fetchCounter(seen, until))
    },
    snapshot: (dir, base) => heapSnapshot(page, dir, base),
    close: () => page.close(),
  }
}

// --deep: memory-infra numbers of the renderers, from the browser target
export async function memoryDump(browser) {
  const events = []
  let done
  const finished = new Promise((r) => (done = r))
  const listen = (d) => {
    if (d.method === 'Tracing.dataCollected') events.push(...d.params.value)
    if (d.method === 'Tracing.tracingComplete') done()
  }
  browser.on(listen)
  let timer
  try {
    await browser.send('Tracing.start', {
      traceConfig: { includedCategories: ['disabled-by-default-memory-infra'], memoryDumpConfig: { triggers: [] } },
      transferMode: 'ReportEvents',
    })
    await browser.send('Tracing.requestMemoryDump', { levelOfDetail: 'detailed' })
    await browser.send('Tracing.end')
    // The trace's end is an event, not an answer: bounded on its own, and
    // failed when the browser goes first
    await Promise.race([
      finished,
      browser.closed.then(() => Promise.reject(new Error('the browser closed during the memory dump'))),
      new Promise((_, j) => (timer = setTimeout(() => j(new Error('the memory dump did not end in 2 minutes')), 120_000))),
    ])
  } finally {
    clearTimeout(timer)
    browser.off(listen)
  }
  const names = {}
  for (const e of events) if (e.name === 'process_name') names[e.pid] = e.args.name
  const out = { bufferMB: 0, blinkGcMB: 0, v8MB: 0, mallocMB: 0 }
  for (const e of events) {
    const a = e.args?.dumps?.allocators
    if (!a || names[e.pid] !== 'Renderer') continue
    const size = (k) => parseInt(a[k]?.attrs?.size?.value || '0', 16) / 1048576
    out.bufferMB += size('partition_alloc/partitions/buffer')
    out.blinkGcMB += size('blink_gc')
    out.v8MB += size('v8')
    out.mallocMB += size('malloc')
  }
  for (const k of Object.keys(out)) out[k] = round(out[k])
  return out
}
// Written to a staging file of this capture's own, then published by a hard
// link, which never replaces a file: an earlier snapshot, or another run's
// of the same name, stays (the name takes -2, -3...). The staging file goes
// whatever happens, and no half snapshot is published
async function heapSnapshot(page, dir, base) {
  const part = path.join(dir, `.${base}-${randomBytes(4).toString('hex')}.heapsnapshot.part`)
  // Owner-only: with --real it holds terminal and chat text. A folder whose
  // files cannot be kept private (a Windows drive under /mnt) is refused
  const fd = fs.openSync(part, 'wx', 0o600)
  let open = true
  try {
    if (fs.fstatSync(fd).mode & 0o077) throw new Error(`--snapshot-dir ${dir} cannot keep a file private to you: choose a folder in this system's own file system`)
    await takeSnapshot(page, fd)
    fs.closeSync(fd)
    open = false
    for (let i = 1; ; i++) {
      const file = path.join(dir, `${base}${i > 1 ? `-${i}` : ''}.heapsnapshot`)
      try {
        fs.linkSync(part, file)
        return
      } catch (e) {
        if (e.code !== 'EEXIST') throw e
      }
    }
  } finally {
    if (open) fs.closeSync(fd)
    fs.rmSync(part, { force: true })
  }
}
async function takeSnapshot(page, fd) {
  let failed
  const chunk = (d) => {
    if (d.method !== 'HeapProfiler.addHeapSnapshotChunk' || failed) return
    try {
      const b = Buffer.from(d.params.chunk)
      for (let off = 0; off < b.length; ) off += fs.writeSync(fd, b, off, b.length - off)
    } catch (e) {
      failed = e
    }
  }
  page.on(chunk)
  try {
    await page.send('HeapProfiler.takeHeapSnapshot', { reportProgress: false })
    if (failed) throw failed
  } finally {
    page.off(chunk)
  }
}
