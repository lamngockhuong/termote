// Desktop spike self test: runs in the webview, sends each result to Go
// (/spike/result), which writes the report. Checks 1-8 and 10; check 9 (the
// PWA smoke) runs after it, driven from Go.

// The runtime's ready message makes Go inject the proxy's secret into this
// (main) frame; every same-origin fetch then carries it.
await import('/wails/runtime.js')
const tokenWaitStart = performance.now()
const desktopToken = await new Promise((res) => {
  if (window.__termoteDesktopToken) return res(window.__termoteDesktopToken)
  addEventListener('termote-desktop-token', () => res(window.__termoteDesktopToken), { once: true })
  setTimeout(() => res(''), 10000)
})
const tokenWaitMs = performance.now() - tokenWaitStart
const origFetch = window.fetch.bind(window)
window.fetch = (input, init = {}) => {
  const u = new URL(typeof input === 'string' ? input : input.url, location.href)
  if (u.origin !== location.origin || !desktopToken) return origFetch(input, init)
  const headers = new Headers(init.headers || (typeof input === 'string' ? undefined : input.headers))
  headers.set('X-Termote-Desktop', desktopToken)
  return origFetch(input, { ...init, headers })
}

const logEl = document.getElementById('log')
const log = (...a) => {
  logEl.textContent += a.map((x) => (typeof x === 'string' ? x : JSON.stringify(x))).join(' ') + '\n'
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const now = () => performance.now()

async function result(name, data) {
  log(name, data)
  await fetch('/spike/result', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name, data }),
  })
}

// SPIKE_ONLY (comma separated step names) runs just those steps, then the smoke.
let only = null
async function step(name, fn) {
  if (only && !only.includes(name)) return
  try {
    await result(name, await fn())
  } catch (e) {
    await result(name, { ok: false, error: String(e && e.stack ? e.stack : e) })
  }
}

function summary(v) {
  const s = [...v].sort((a, b) => a - b)
  const p = (q) => s[Math.min(s.length - 1, Math.floor(q * s.length))]
  return { n: s.length, min: s[0], median: p(0.5), p95: p(0.95), max: s[s.length - 1] }
}

const json = async (url, init) => {
  const r = await fetch(url, init)
  const t = await r.text()
  let body = t
  try { body = JSON.parse(t) } catch {}
  return { status: r.status, body }
}

function paneOfTab(snap, name) {
  for (const g of snap.groups || []) for (const t of g.tabs || []) if (t.name === name) return t.panes[0]?.id
  return ''
}

// The terminal stream through the page's own adapter wire (desktop-stream.ts):
// 0x02 URL first, 0x00 binary, 0x01 text; 0x03 open, 0x04 close.
async function openTerm(pane) {
  const { body } = await json('/api/mux/stream-token')
  const q = new URLSearchParams({ token: body.token, pane, cols: '120', rows: '40' })
  const rt = await import('/wails/runtime.js')
  const s = rt.Stream('term')
  const t = { s, bytes: 0, frames: 0, listeners: new Set(), closed: null }
  await new Promise((res, rej) => {
    const timer = setTimeout(() => rej(new Error('stream open timeout')), 15000)
    s.onopen = () => s.send(new Uint8Array([2, ...new TextEncoder().encode('/api/mux/stream?' + q)]))
    s.onmessage = (ev) => {
      const b = new Uint8Array(ev.data)
      if (b[0] === 3) { clearTimeout(timer); res(); return }
      if (b[0] === 4) { t.closed = (b[1] << 8) | b[2]; clearTimeout(timer); rej(new Error('closed ' + t.closed)); return }
      if (b[0] === 0) {
        t.bytes += b.length - 1
        t.frames++
        for (const l of t.listeners) l(b.subarray(1))
      }
    }
    s.onclose = (ev) => { t.closed = ev.code; clearTimeout(timer); rej(new Error('closed ' + ev.code)) }
  })
  t.send = (str) => s.send(new Uint8Array([0, ...new TextEncoder().encode(str)]))
  t.control = (obj) => s.send(new Uint8Array([1, ...new TextEncoder().encode(JSON.stringify(obj))]))
  t.close = () => s.close()
  return t
}

const nextFrame = (t, ms = 2000) =>
  new Promise((res, rej) => {
    const timer = setTimeout(() => { t.listeners.delete(f); rej(new Error('no frame')) }, ms)
    const f = () => { clearTimeout(timer); t.listeners.delete(f); res() }
    t.listeners.add(f)
  })

const quiet = async (t, ms) => {
  for (;;) {
    try { await nextFrame(t, ms) } catch { return }
  }
}

const waitText = (t, needle, ms) =>
  new Promise((res, rej) => {
    const dec = new TextDecoder()
    let tail = ''
    const t0 = now()
    const timer = setTimeout(() => { t.listeners.delete(f); rej(new Error('no ' + needle)) }, ms)
    const f = (b) => {
      tail = (tail + dec.decode(b, { stream: true })).slice(-4096)
      if (tail.includes(needle)) { clearTimeout(timer); t.listeners.delete(f); res(now() - t0) }
    }
    t.listeners.add(f)
  })

// The event loop's worst delay while fn runs: the UI's responsiveness.
async function withLag(fn) {
  let worst = 0
  let last = now()
  const id = setInterval(() => {
    const t = now()
    worst = Math.max(worst, t - last - 50)
    last = t
  }, 50)
  try {
    const r = await fn()
    return { ...r, worstLoopLagMs: Math.round(worst) }
  } finally {
    clearInterval(id)
  }
}

const stats = async () => (await json('/spike/stats')).body

async function main() {
  const info = (await json('/spike/info')).body
  if (info.only) only = info.only.split(',')
  log('info', info)

  await step('env', async () => ({
    tokenReceived: !!desktopToken,
    tokenWaitMs: Math.round(tokenWaitMs),
    href: location.href,
    origin: location.origin,
    isSecureContext: window.isSecureContext,
    cryptoSubtle: !!(window.crypto && crypto.subtle),
    serviceWorker: 'serviceWorker' in navigator,
    Notification: typeof Notification,
    notificationPermission: typeof Notification !== 'undefined' ? Notification.permission : null,
    userAgent: navigator.userAgent,
  }))

  // Check 7: clipboard
  await step('check7.clipboard', async () => {
    const out = { hasClipboard: !!navigator.clipboard }
    const text = 'spike-' + Math.random().toString(36).slice(2)
    const timeout = (p) => Promise.race([p, sleep(4000).then(() => { throw new Error('timeout 4 s') })])
    try { await timeout(navigator.clipboard.writeText(text)); out.writeText = 'ok' } catch (e) { out.writeText = String(e) }
    try { const got = await timeout(navigator.clipboard.readText()); out.readText = got === text ? 'ok (same text)' : 'other text: ' + got.slice(0, 40) } catch (e) { out.readText = String(e) }
    try { out.execCommandCopy = document.execCommand('copy') } catch (e) { out.execCommandCopy = String(e) }
    return out
  })

  // Check 8 part 1: the app page's own policy
  await step('check8.appCsp', async () => {
    const out = { violations: [] }
    document.addEventListener('securitypolicyviolation', (e) => out.violations.push(e.violatedDirective))
    try { eval('1+1'); out.eval = 'ran (CSP NOT enforced)' } catch (e) { out.eval = 'blocked: ' + e.name }
    const s = document.createElement('script')
    s.textContent = 'window.__inlineRan = true'
    document.head.appendChild(s)
    await sleep(200)
    out.inlineScript = window.__inlineRan ? 'ran (CSP NOT enforced)' : 'blocked'
    return out
  })

  // Pairing: the proxy keeps the device cookie
  await step('pair', async () => {
    const before = await json('/api/mux/health')
    const form = new URLSearchParams({ code: info.pairCode, name: 'Desktop spike' })
    const t0 = now()
    const r = await fetch('/pair', { method: 'POST', body: form, redirect: 'manual' })
    const pairMs = now() - t0
    const after = await json('/api/mux/snapshot')
    return { ok: after.status === 200, healthBefore: before.status, pairStatus: r.status, pairType: r.type, pairMs, snapshotAfter: after.status }
  })

  const snap = (await json('/api/mux/snapshot')).body
  const latPane = paneOfTab(snap, 'lat')
  const bulkPane = paneOfTab(snap, 'bulk')

  // Check 4: guards with the proxy's Origin/Sec-Fetch-Site
  await step('check4.guards', async () => {
    const token = await json('/api/mux/stream-token')
    const write = await json('/api/mux/panes/' + encodeURIComponent(latPane) + '/keys', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ keys: '' }),
    })
    const text = await json('/api/mux/panes/' + encodeURIComponent(bulkPane) + '/text')
    return { streamToken: token.status, jsonWrite: write.status, jsonWriteBody: write.status >= 400 ? write.body : undefined, paneText: text.status }
  })

  // Check 1: keystroke echo through Streams
  await step('check1.echo', async () => {
    const t = await openTerm(latPane)
    await quiet(t, 1500)
    const lat = []
    for (let i = 0; i < 320; i++) {
      if (i % 40 === 39) { t.send('\r'); await quiet(t, 150); continue }
      const t0 = now()
      const p = nextFrame(t, 3000)
      t.send('x')
      await p
      if (i >= 10) lat.push(now() - t0)
      await quiet(t, 15)
    }
    t.close()
    return { ok: true, pane: latPane, echoMs: summary(lat) }
  })

  // Check 2: bulk output
  await step('check2.bulk', async () => {
    const t = await openTerm(bulkPane)
    await quiet(t, 1500)
    const out = {}
    // A marker no earlier run left on the screen (psmux and tmux redraw it)
    const k = 100 + Math.floor(Math.random() * 800)
    const cmds = info.shell === 'pwsh'
      ? [
          ['cat50MB', `Clear-Host; cmd /c type big50.txt; "SPIKE_" + (${k}+1) + "_END"\r`, `SPIKE_${k + 1}_END`, 600000],
          ['yes10s', `Clear-Host; $sw=[Diagnostics.Stopwatch]::StartNew(); while($sw.Elapsed.TotalSeconds -lt 10){[Console]::Out.Write("y\`n"*500)}; "SPIKE_" + (${k}+2) + "_END"\r`, `SPIKE_${k + 2}_END`, 120000],
        ]
      : [
          ['cat50MB', `clear; cat ~/work/big50.txt; echo SPIKE_$((${k}+1))_END\r`, `SPIKE_${k + 1}_END`, 300000],
          ['yes10s', `clear; timeout 10 yes; echo SPIKE_$((${k}+2))_END\r`, `SPIKE_${k + 2}_END`, 120000],
        ]
    for (const [name, cmd, marker, limit] of cmds) {
      await fetch('/spike/peak-reset')
      const s0 = await stats()
      const b0 = t.bytes
      const r = await withLag(async () => {
        const p = waitText(t, marker, limit)
        t.send(cmd)
        try {
          return { ms: Math.round(await p) }
        } catch (e) {
          // Keep the numbers of a run that did not finish in time
          return { ms: null, timedOutAfterMs: limit, error: String(e) }
        }
      })
      await quiet(t, 500)
      const s1 = await stats()
      out[name] = {
        ...r,
        pageBytes: t.bytes - b0,
        relayFromServer: s1.relay.fromServer - s0.relay.fromServer,
        relayToPage: s1.relay.toPage - s0.relay.toPage,
        relayDropped: s1.relay.dropped - s0.relay.dropped,
        treeRSSBefore: s0.relay.treeRSS,
        peakTreeRSS: s1.relay.peakTreeRSS,
        rssGrowthMB: Math.round((s1.relay.peakTreeRSS - s0.relay.treeRSS) / 1048576),
        selfRSSAfter: s1.relay.selfRSS,
      }
      out[name].lostBytes = out[name].relayToPage - out[name].pageBytes
    }
    t.close()
    return out
  })

  // Check 5: request bodies
  await step('check5.bodies', async () => {
    const out = {}
    const png = (n) => {
      const b = new Uint8Array(n)
      b.set([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
      for (let i = 8; i < n; i += 4096) b[i] = i & 255
      return b
    }
    for (const mb of [1, 1.9, 2.5, 5, 10]) {
      const n = Math.floor(mb * 1048576) - (mb === 10 ? 1024 : 0)
      const t0 = now()
      const r = await json('/api/mux/uploads', { method: 'POST', headers: { 'Content-Type': 'image/png' }, body: png(n) })
      out['uploads_' + mb + 'MB'] = { sent: n, status: r.status, ms: Math.round(now() - t0), body: r.status >= 400 ? r.body : undefined }
    }
    const tree = await json('/api/mux/panes/' + encodeURIComponent(bulkPane) + '/files/tree?path=')
    const root = tree.body && tree.body.root
    out.treeStatus = tree.status
    for (const mb of [2.5, 10]) {
      const n = Math.floor(mb * 1048576)
      const name = 'up-' + mb + '.bin'
      const q = new URLSearchParams({ root, dir: '.', name })
      const t0 = now()
      const r = await json('/api/mux/panes/' + encodeURIComponent(bulkPane) + '/files/upload?' + q, {
        method: 'POST', headers: { 'Content-Type': 'application/octet-stream' }, body: new Uint8Array(n).fill(65),
      })
      out['filesUpload_' + mb + 'MB'] = { sent: n, status: r.status, ms: Math.round(now() - t0), body: r.status >= 400 ? r.body : undefined }
    }
    // What the proxy actually received per request
    const logs = (await json('/spike/log')).body.filter((e) => e.decision === 'proxied' && e.method === 'POST' && /uploads|files\/upload/.test(e.path))
    out.proxySaw = logs.map((e) => ({ path: e.path.replace(/panes\/[^/]+/, 'panes/…'), contentLength: e.contentLength, bodyBytesIn: e.bodyBytesIn, status: e.status }))
    return out
  })

  // Check 6: a large download (the route caps a file at 100 MiB)
  await step('check6.download', async () => {
    const tree = await json('/api/mux/panes/' + encodeURIComponent(bulkPane) + '/files/tree?path=')
    const out = {}
    for (const name of ['big50.txt', 'big100.bin']) {
      const q = new URLSearchParams({ root: tree.body.root, path: name })
      await fetch('/spike/peak-reset')
      const s0 = await stats()
      const t0 = now()
      let firstByte = 0
      let size = 0
      try {
        const r = await fetch('/api/mux/panes/' + encodeURIComponent(bulkPane) + '/files/download?' + q)
        firstByte = now() - t0
        const blob = await r.blob()
        size = blob.size
        out[name] = { status: r.status, size, firstByteMs: Math.round(firstByte), totalMs: Math.round(now() - t0) }
      } catch (e) {
        out[name] = { error: String(e), ms: Math.round(now() - t0) }
      }
      const s1 = await stats()
      out[name].selfRSSBeforeMB = Math.round(s0.relay.selfRSS / 1048576)
      out[name].peakTreeRSSMB = Math.round(s1.relay.peakTreeRSS / 1048576)
      out[name].heapSysMB = Math.round(s1.relay.heapSys / 1048576)
    }
    return out
  })

  // Check 8 part 2: frames with an opaque origin
  await step('check8.sandboxFrames', async () => {
    const out = {}
    for (const which of ['open', 'real']) {
      out[which] = await new Promise((res) => {
        const f = document.createElement('iframe')
        f.setAttribute('sandbox', 'allow-scripts')
        f.src = '/spike/probe-' + which + '.html'
        const timer = setTimeout(() => res({ error: 'no message in 20 s' }), 20000)
        const on = (ev) => {
          if (ev.data && ev.data.probe === which) { clearTimeout(timer); removeEventListener('message', on); res(ev.data.out) }
        }
        addEventListener('message', on)
        document.body.appendChild(f)
      })
    }
    await sleep(500)
    out.proxySaw = (await json('/spike/log')).body.filter((e) => e.probe).map((e) => ({ path: e.path, origin: e.origin, site: e.secFetchSite, decision: e.decision, status: e.status }))
    return out
  })

  // Check 8 part 3: the real Mermaid sandbox page loads in its frame
  await step('check8.mermaidSandboxPage', async () => {
    const idx = await (await fetch('/')).text()
    const assets = [...idx.matchAll(/assets\/[\w.-]+\.js/g)].map((m) => m[0])
    let name = ''
    for (const a of assets.slice(0, 5)) {
      const js = await (await fetch('/' + a)).text()
      const m = js.match(/assets\/mermaid-sandbox-[\w-]+\.html/)
      if (m) { name = m[0]; break }
    }
    const r = name ? await fetch('/' + name) : null
    return { page: name, status: r && r.status, csp: r && r.headers.get('Content-Security-Policy') }
  })

  // Check 10: native notification from Go
  await step('check10.notify', async () => (await json('/spike/notify', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' })).body)

  await result('selftest.done', { ok: true })
  await fetch('/spike/next', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' })
}

main().catch((e) => result('selftest.fatal', { error: String(e && e.stack ? e.stack : e) }))
