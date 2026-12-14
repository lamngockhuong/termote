#!/usr/bin/env node
// Measures the RAM and CPU of the Termote desktop app on Windows (Wails v3 +
// WebView2) and of the PWA in Chrome, before a release: `make perf`, or
// `node scripts/perf/measure.mjs [options]` from WSL. See
// docs/performance-measurement.md for what it does, the options and how to
// read the results.
//
// It drives the page only through Runtime.evaluate on the DevTools port of
// the copy it launched, on 127.0.0.1 (refusing any other address), and never
// enables the Network domain: a CDP client with Network on makes the renderer
// keep every response body, which is the growth this kit is there to catch.
// Windows processes are sampled by sample.ps1, the server (in WSL) from /proc.
//
// The record carries process kinds and numbers only: never a path, user,
// host, workspace, pane or job name.
import { execFileSync, spawn } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..')
const powershell = '/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe'
const usage = `usage: node scripts/perf/measure.mjs [options]

  --real                 measure your own Termote (the WSL distro's, as the desktop app reaches
                         it) instead of the fixed demo server; never the default
  --port <n>             with --real: the port your server's PWA is on; it must be the one
                         \`termote status\` names, where \`termote pair\` makes the code (default: that one)
  --scenarios <list>     which of S1,S2,S3,S4 to run (default all)
  --idle <minutes>       how long each scenario stays idle (default 10)
  --interval <seconds>   process sample interval (default 10)
  --rounds <n>           rounds through every agent in S2 and S4 (default 3)
  --deep                 also a memory-infra dump at the end of each scenario (it inflates the
                         renderer: compare deep runs only with deep runs)
  --snapshot-dir <dir>   with --deep: write a heap snapshot of each scenario there
  --desktop-exe <path>   the Windows build of the app (default desktop/termote-desktop.exe)
  --chrome <path>        chrome.exe (default C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe)
  --cdp-port <n>         the DevTools port of the app; Chrome uses the next one (default 9339)
  --no-record            print the results, write nothing under docs/records/perf
`
const { values: opt } = parseArgs({
  options: {
    real: { type: 'boolean', default: false },
    port: { type: 'string' },
    scenarios: { type: 'string', default: 'S1,S2,S3,S4' },
    idle: { type: 'string', default: '10' },
    interval: { type: 'string', default: '10' },
    rounds: { type: 'string', default: '3' },
    deep: { type: 'boolean', default: false },
    'snapshot-dir': { type: 'string' },
    'desktop-exe': { type: 'string', default: path.join(root, 'desktop/termote-desktop.exe') },
    chrome: { type: 'string', default: 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe' },
    'cdp-port': { type: 'string', default: '9339' },
    'no-record': { type: 'boolean', default: false },
    help: { type: 'boolean', default: false },
  },
})
if (opt.help) {
  process.stdout.write(usage)
  process.exit(0)
}
const idleMin = Number(opt.idle)
const intervalSec = Number(opt.interval)
const rounds = Number(opt.rounds)
const cdpPort = Number(opt['cdp-port'])
const serverPort = opt.port === undefined ? undefined : Number(opt.port)
const scenarios = opt.scenarios.split(',').map((s) => s.trim().toUpperCase())
if (!Number.isFinite(idleMin) || idleMin <= 0) fail('--idle must be a positive number of minutes')
// A timer longer than 2^31 - 1 ms (about 24 days) fires at once
if (idleMin > 1440) fail('--idle is at most 1440 minutes (a day)')
// Whole numbers: sample.ps1 takes the interval as an [int], and a port or a
// round count is one
for (const [name, v] of Object.entries({ interval: intervalSec, rounds, 'cdp-port': cdpPort, ...(serverPort !== undefined && { port: serverPort }) })) {
  if (!Number.isInteger(v) || v <= 0) fail(`--${name} must be a positive whole number`)
}
if (cdpPort < 1024 || cdpPort > 65534) fail('--cdp-port must be 1024 to 65534')
if (serverPort > 65535) fail('--port must be at most 65535')
if (serverPort !== undefined && !opt.real) fail('--port needs --real')
for (const s of scenarios) if (!['S1', 'S2', 'S3', 'S4'].includes(s)) fail(`unknown scenario ${s}`)
// Each scenario once: its profile, stop file and result are named after it
if (new Set(scenarios).size !== scenarios.length) fail('--scenarios names a scenario twice')
if (opt['snapshot-dir'] && !opt.deep) fail('--snapshot-dir needs --deep')

function fail(msg) {
  process.stderr.write(`measure: ${msg}\n`)
  process.exit(2)
}
const log = (msg) => process.stderr.write(`${new Date().toISOString().slice(11, 19)} ${msg}\n`)
// A wait that a signal ends early, so a stopping run reaches its cleanup
// (and, with --real, the device's revocation) without waiting out the window
const sleepers = new Set()
const sleep = (ms) =>
  new Promise((r) => {
    const done = () => {
      clearTimeout(timer)
      sleepers.delete(done)
      r()
    }
    const timer = setTimeout(done, ms)
    sleepers.add(done)
  })

// --- Windows, through powershell.exe ---

const ps1 = execFileSync('wslpath', ['-w', path.join(root, 'scripts/perf/sample.ps1')]).toString().trim()
function psArgs(action, args) {
  const out = ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', ps1, '-Action', action]
  for (const [k, v] of Object.entries(args)) out.push(`-${k}`, String(v))
  return out
}
// powershell.exe runs from a Windows folder: from a WSL one, cmd and
// PowerShell warn about the UNC path
const winCwd = '/mnt/c/Windows'
function ps(action, args = {}) {
  const out = execFileSync(powershell, psArgs(action, args), { cwd: winCwd, stdio: ['ignore', 'pipe', 'inherit'] })
  return JSON.parse(out.toString().trim().split('\n').pop())
}

// --- DevTools, on loopback only ---

async function getJSON(port, p) {
  const res = await fetch(`http://127.0.0.1:${port}${p}`, { signal: AbortSignal.timeout(3000) })
  return res.json()
}
function loopbackOnly(wsUrl) {
  const u = new URL(wsUrl)
  if (u.hostname !== '127.0.0.1' && u.hostname !== 'localhost') throw new Error('DevTools offered a non-loopback address')
  return wsUrl
}
function cdp(wsUrl) {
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
async function evaluate(page, expression, timeoutMs) {
  const r = await page.send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true }, timeoutMs)
  if (r.exceptionDetails) throw new Error(`page: ${r.exceptionDetails.text}`)
  return r.result?.value
}
async function portFree(port) {
  try {
    await getJSON(port, '/json/version')
    return false
  } catch {
    return true
  }
}
// Generous: on a busy machine the app's first window and its link to WSL
// take minutes. A signal ends it: before each try, and after one, so a
// ready page never starts the next action of a stopped run
async function waitFor(what, fn, timeoutMs = 240_000) {
  const end = Date.now() + timeoutMs
  for (;;) {
    checkStop()
    let v
    try {
      v = await fn()
    } catch {}
    checkStop()
    if (v) return v
    if (Date.now() > end) throw new Error(`timed out waiting for ${what}`)
    await sleep(1000)
  }
}

// --- The page: agents, views, counters ---

// The Claude Code agents, by what the server says each pane runs (not by
// the row's title alone): the labels of its claude panes, read once before
// a scenario's actions, so a switch inside the measured window only reads
// the page and adds no request to its fetch count
const agentLabels = `fetch('/api/mux/snapshot').then((r) => r.json()).then((snap) => {
  const labels = []
  for (const g of snap.groups || []) for (const t of g.tabs || []) for (const p of t.panes || []) if (p.agent?.name === 'claude') labels.push(p.name || p.agent.name)
  return labels
})`
// The sidebar rows (li > button[title], titled place · tab · label) of
// those labels, in their order; -1 for a label with no row
const agentRows = (labels) => `((labels) => {
  const rows = [...document.querySelectorAll('li > button[title]')]
  const used = new Set()
  const out = []
  for (const l of labels) {
    const i = rows.findIndex((b, j) => !used.has(j) && (b.title === l || b.title.endsWith(' · ' + l)))
    if (i >= 0) used.add(i)
    out.push(i)
  }
  return out
})(${JSON.stringify(labels)})`
// The server answered with its panes, and the page shows them (its sessions'
// tabs)
const panesShown = `fetch('/api/mux/snapshot').then((r) => r.ok && r.json()).then((snap) => !!snap && (snap.groups || []).some((g) => (g.tabs || []).some((t) => (t.panes || []).length)) && !!document.querySelector('[role=tab]'))`
// The labels whose rows the page shows (none yet: an empty list)
async function findAgents(page) {
  const labels = await evaluate(page, agentLabels)
  const rows = await evaluate(page, agentRows(labels))
  return rows.every((r) => r >= 0) ? labels : []
}
// Read again until true, for up to 5 s: the page's own state, so no request
// joins an idle window (S3 switches inside it)
async function pageTrue(page, expr) {
  for (let end = Date.now() + 5000; ; ) {
    checkStop()
    // The probe itself within what is left of the 5 s: a page that stopped
    // answering counts as false
    if (await evaluate(page, expr, Math.max(250, end - Date.now())).catch(() => false)) return true
    checkStop()
    if (Date.now() > end) return false
    await sleep(250)
  }
}
// The switch has to happen: a pane that closed meanwhile, or a view that
// did not open, would record a workload that never ran
async function selectAgent(page, labels, i, view) {
  const row = `[...document.querySelectorAll('li > button[title]')][(${agentRows(labels)})[${i}]]`
  if (!(await evaluate(page, `(() => { const b = ${row}; b?.click(); return !!b })()`))) throw new Error(`agent ${i + 1} of ${labels.length} has no row any more: nothing recorded`)
  await sleep(900)
  if (!(await pageTrue(page, `${row}?.getAttribute('aria-current') === 'true'`))) throw new Error(`agent ${i + 1} of ${labels.length} did not become the current pane: nothing recorded`)
  if (view) await evaluate(page, `document.querySelector('[role=tab][title=${view}]')?.click()`)
  await sleep(2500)
  if (view && !(await pageTrue(page, `document.querySelector('[role=tab][title=${view}]')?.getAttribute('aria-selected') === 'true'`))) throw new Error(`agent ${i + 1} of ${labels.length}: the ${view} view did not open: nothing recorded`)
}
// The bytes fetch() and the page's own loads received, summed from the
// resource timing entries, which are then cleared: the buffer keeps 250
// With an end (ms since the epoch), the responses completed after it are
// left out: the idle window's count stops at its end.
const fetchCounter = (until = Infinity) => `((until) => {
  const p = (window.__termotePerf ??= { bytes: 0, requests: 0 })
  for (const e of performance.getEntriesByType('resource')) {
    if (performance.timeOrigin + e.responseEnd > until) continue
    p.bytes += e.decodedBodySize || e.encodedBodySize || 0
    p.requests++
  }
  performance.clearResourceTimings()
  return p
})(${until})`
// Whether the page is really drawn: its visibility, focus, and the
// requestAnimationFrame callbacks of one second (0 while hidden or while
// Chrome counts its window as covered, about the display's rate when shown)
const visibilityProbe = `new Promise((done) => {
  let frames = 0
  const t0 = performance.now()
  const tick = () => { frames++; if (performance.now() - t0 < 1000) requestAnimationFrame(tick) }
  requestAnimationFrame(tick)
  setTimeout(() => done({ state: document.visibilityState, focus: document.hasFocus(), fps: frames }), 1100)
})`
async function pageMetrics(page, gc = false) {
  if (gc) await page.send('HeapProfiler.collectGarbage')
  const heap = await page.send('Runtime.getHeapUsage')
  const dom = await page.send('Memory.getDOMCounters')
  const f = await evaluate(page, fetchCounter())
  return {
    heapMB: round(heap.usedSize / 1048576),
    nodes: dom.nodes,
    listeners: dom.jsEventListeners,
    fetchBytes: f.bytes,
    requests: f.requests,
  }
}
async function serverInfo(page) {
  return evaluate(page, `fetch('/api/mux/health').then((r) => r.json()).then((h) => ({ pid: h.pid, version: h.version }))`)
}
// --deep: memory-infra numbers of the renderers, from the browser target
async function memoryDump(browser) {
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
    if (fs.fstatSync(fd).mode & 0o077) throw new Error(`--snapshot-dir ${dir} cannot keep a file private to you: choose a folder in WSL's own file system`)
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

// --- The server and its desktop-link, in WSL, from /proc ---

const clockTicks = 100
function procSample(pid) {
  try {
    const stat = fs.readFileSync(`/proc/${pid}/stat`, 'utf8')
    const f = stat.slice(stat.lastIndexOf(')') + 2).split(' ')
    const cpu = (Number(f[11]) + Number(f[12])) / clockTicks
    // Its start (clock ticks since boot): a PID given to a new process has
    // another, so its CPU never counts against the old one's
    const start = f[19]
    const roll = fs.readFileSync(`/proc/${pid}/smaps_rollup`, 'utf8')
    const kb = (k) => Number(roll.match(new RegExp(`^${k}:\\s+(\\d+)`, 'm'))?.[1] || 0)
    return { cpu, start, rssMB: kb('Rss') / 1024, privateMB: (kb('Private_Clean') + kb('Private_Dirty')) / 1024 }
  } catch {
    return null
  }
}
// A termote serve process of this machine: what --real accepts as your
// native server and what the WSL sampler measures as the server (a
// container's PID is from its own namespace, so it is not one)
function isTermoteServe(pid) {
  try {
    return path.basename(fs.readlinkSync(`/proc/${pid}/exe`)).startsWith('termote') && fs.readFileSync(`/proc/${pid}/cmdline`, 'utf8').split('\0').includes('serve')
  } catch {
    return false
  }
}
function exeOf(pid) {
  try {
    return fs.readlinkSync(`/proc/${pid}/exe`)
  } catch {
    return ''
  }
}
// The desktop-link processes running here, of the binary exe when given
// With marker, only those started through this run's cli.sh (it exports
// PERF_RUN=<id>): with --real your own app's link runs the same binary,
// and a new one of it (a reconnect) is not this run's
function linkPids(exe, marker) {
  const out = []
  for (const d of fs.readdirSync('/proc')) {
    if (!/^\d+$/.test(d)) continue
    try {
      const argv = fs.readFileSync(`/proc/${d}/cmdline`, 'utf8').split('\0')
      if (argv[1] !== 'desktop-link' || (exe && exeOf(d) !== exe)) continue
      if (marker && !fs.readFileSync(`/proc/${d}/environ`, 'utf8').split('\0').includes(marker)) continue
      out.push(Number(d))
    } catch {}
  }
  return out
}
// The server and the desktop-link processes of this run: those that ran
// before the copy was launched (your own app's, with --real) are left out.
// A PID that is not a termote here (a server in a container reports its own
// namespace's) is not sampled.
class WslSampler {
  constructor(serverPid, before) {
    this.serverPid = isTermoteServe(serverPid) ? serverPid : 0
    this.exe = this.serverPid ? exeOf(serverPid) : ''
    this.before = before
    this.last = new Map()
    this.lastAt = Date.now()
  }
  sample() {
    const now = Date.now()
    const secs = (now - this.lastAt) / 1000
    const kinds = {}
    const add = (kind, pid) => {
      const s = procSample(pid)
      if (!s) return
      const row = (kinds[kind] ??= { count: 0, privateMB: 0, commitMB: 0, cpuPct: 0 })
      row.count++
      row.privateMB += s.privateMB
      row.commitMB += s.rssMB
      const key = `${pid}:${s.start}`
      const prev = this.last.get(key)
      if (prev !== undefined && secs > 0) row.cpuPct += Math.max(0, ((s.cpu - prev) / secs) * 100)
      this.next.set(key, s.cpu)
    }
    this.next = new Map()
    if (this.serverPid) add('server (WSL)', this.serverPid)
    if (this.exe) for (const pid of linkPids(this.exe, runMarker)) if (!this.before.has(pid)) add('desktop-link (WSL)', pid)
    this.last = this.next
    this.lastAt = now
    for (const r of Object.values(kinds)) {
      r.privateMB = round(r.privateMB)
      r.commitMB = round(r.commitMB)
      r.cpuPct = round(r.cpuPct, 2)
    }
    return { t: now, kinds }
  }
}

// --- Numbers ---

function round(v, d = 1) {
  const m = 10 ** d
  return Math.round(v * m) / m
}
// Least-squares slope of (t ms, v) in units per minute
function slopePerMin(points) {
  if (points.length < 2) return 0
  const n = points.length
  const xs = points.map((p) => p[0] / 60000)
  const mx = xs.reduce((a, b) => a + b, 0) / n
  const my = points.reduce((a, p) => a + p[1], 0) / n
  let num = 0
  let den = 0
  for (let i = 0; i < n; i++) {
    num += (xs[i] - mx) * (points[i][1] - my)
    den += (xs[i] - mx) ** 2
  }
  return den ? num / den : 0
}
// Per process kind over the idle window: private MB at its start and end,
// growth in MB a minute, commit at its end, CPU average and peak
function summarize(samples, from, to) {
  const win = samples.filter((s) => s.t >= from && s.t <= to)
  // A sample's CPU covers the interval since the previous one: only those
  // that began inside the window count (not the forced GC just before it)
  const cpuWin = samples.filter((s, i) => i > 0 && samples[i - 1].t >= from && s.t <= to)
  const kinds = new Set(win.flatMap((s) => Object.keys(s.kinds)))
  const total = (s) => Object.values(s.kinds).reduce((a, r) => a + r.privateMB, 0)
  const rows = {}
  for (const k of [...kinds].sort()) {
    // Every sample of the window: a kind a sample does not hold (its last
    // process ended, or its first has not started) counts as zero there
    const pts = win
    const of = (smp) => smp.kinds[k] ?? { count: 0, privateMB: 0, commitMB: 0, cpuPct: 0 }
    const cpu = cpuWin.map((smp) => of(smp).cpuPct)
    rows[k] = {
      count: of(pts.at(-1)).count,
      startMB: of(pts[0]).privateMB,
      endMB: of(pts.at(-1)).privateMB,
      mbPerMin: round(slopePerMin(pts.map((smp) => [smp.t, of(smp).privateMB])), 2),
      commitMB: of(pts.at(-1)).commitMB,
      cpuAvg: round(cpu.reduce((a, b) => a + b, 0) / (cpu.length || 1), 1),
      cpuPeak: round(Math.max(0, ...cpu), 1),
    }
  }
  const tot = win.map((s) => [s.t, total(s)])
  const cpuTot = cpuWin.map((s) => Object.values(s.kinds).reduce((a, r) => a + r.cpuPct, 0))
  rows.total = {
    count: win.length ? Object.values(win.at(-1).kinds).reduce((a, r) => a + r.count, 0) : 0,
    startMB: round(tot[0]?.[1] ?? 0),
    endMB: round(tot.at(-1)?.[1] ?? 0),
    mbPerMin: round(slopePerMin(tot), 2),
    commitMB: round(win.length ? Object.values(win.at(-1).kinds).reduce((a, r) => a + r.commitMB, 0) : 0),
    cpuAvg: round(cpuTot.reduce((a, b) => a + b, 0) / (cpuTot.length || 1), 1),
    cpuPeak: round(Math.max(0, ...cpuTot), 1),
  }
  return rows
}

// --- Setup ---

if (!fs.existsSync(powershell)) fail('run this from WSL on Windows (powershell.exe not found)')
const desktopRuns = scenarios.some((s) => s !== 'S4')
const desktopExe = path.resolve(opt['desktop-exe'])
if (desktopRuns && !fs.existsSync(desktopExe)) fail(`no desktop build at ${desktopExe}: make perf builds it`)
if (!opt.real && !fs.existsSync(path.join(root, 'server/termote'))) fail('no server/termote: make build first')
// DevTools listens on Windows' loopback, which WSL reaches as its own
// 127.0.0.1 only with mirrored networking (NAT, WSL 2's default, does not
// forward that way)
{
  let mode = ''
  try {
    mode = execFileSync('wslinfo', ['--networking-mode'], { stdio: ['ignore', 'pipe', 'ignore'] }).toString().trim()
  } catch {}
  if (!mode) log('cannot tell WSL networking mode (wslinfo): DevTools on Windows needs networkingMode=mirrored')
  else if (mode !== 'mirrored') fail(`WSL networking is ${mode}: set networkingMode=mirrored in %UserProfile%\\.wslconfig, then wsl --shutdown`)
}
for (const p of [cdpPort, cdpPort + 1]) if (!(await portFree(p))) fail(`port ${p} already serves DevTools: choose --cdp-port`)
const distro = execFileSync('wslpath', ['-w', '/'])
  .toString()
  .trim()
  .match(/^\\\\wsl(?:\.localhost|\$)\\([^\\]+)/i)?.[1]
if (!distro) fail('cannot tell the WSL distro')

// The app's copy, its data and Chrome's profile go in your own temporary
// folder on Windows, which other users of the machine cannot read
// The records of results.jsonl. A line that does not parse may hold whole
// records an append without its newline joined, or end with one an append
// cut short: the whole ones are kept. Only the last line may be cut short;
// a damaged line before it is an error. rewrite says the file needs writing
// again (records split apart, a cut tail dropped, or no final newline)
function recoverLine(l) {
  const parts = []
  let pos = 0
  while (pos < l.length) {
    let end = -1
    for (let i = l.indexOf('}', pos); i >= 0; i = l.indexOf('}', i + 1)) {
      if (i + 1 < l.length && l[i + 1] !== '{') continue
      try {
        JSON.parse(l.slice(pos, i + 1))
        end = i + 1
        break
      } catch {}
    }
    if (end < 0) return { parts, cut: true }
    parts.push(l.slice(pos, end))
    pos = end
  }
  return { parts, cut: false }
}
function parseHistory(text) {
  const out = { records: [], lines: [], cut: false, rewrite: text !== '' && !text.endsWith('\n') }
  const lines = text.split('\n')
  const last = lines.findLastIndex(Boolean)
  lines.forEach((l, i) => {
    if (!l) return
    let r
    try {
      JSON.parse(l)
      r = { parts: [l], cut: false }
    } catch {
      r = recoverLine(l)
      if (r.cut && i !== last) throw new Error(`${path.relative(root, jsonl)} line ${i + 1} is not JSON: repair it first`)
      out.rewrite = true
      out.cut ||= r.cut
    }
    for (const part of r.parts) {
      out.records.push(JSON.parse(part))
      out.lines.push(part)
    }
  })
  return out
}
// Read before anything is measured: a damaged line stops the run now, not
// after an hour of measuring
const recordsDir = path.join(root, 'docs/records/perf')
const jsonl = path.join(recordsDir, 'results.jsonl')
let history = []
try {
  const h = fs.existsSync(jsonl) ? parseHistory(fs.readFileSync(jsonl, 'utf8')) : { records: [] }
  history = h.records
  if (h.cut) log(`${path.relative(root, jsonl)} ends with a record cut short: it is left out, and removed when this run records`)
} catch (e) {
  fail(e.message)
}

const info = ps('info')
const id = randomBytes(4).toString('hex')
const winDir = `${info.temp.replace(/\\+$/, '')}\\termote-perf-${id}`
const appExe = `termote-perf-${id}.exe`
// What this run's cli.sh exports, which its desktop-link inherits: another
// run's link (the demo's binary is the checkout's, shared) or your own
// app's has another one or none
const runMarker = `PERF_RUN=${id}`
const winDirWsl = execFileSync('wslpath', ['-u', winDir]).toString().trim()
const linuxDir = fs.mkdtempSync('/tmp/termote-perf-')
const demoDir = path.join(linuxDir, 'demo')
const demoServer = path.join(root, 'scripts/perf/demo-server.sh')
let demoStarted = false
// The roots this run launched, by PID, with their start time
const live = new Map()
let stopping = false
let stopped
let flowSettled
const flowDone = new Promise((r) => (flowSettled = r))

// Stops a root this run launched and its children; what survives stays in
// live, each process as a root of its own, for the next try
// Where the sampler keeps the tree it last listed under a root: stop finds
// that root's surviving children there once it has ended
const treeFile = (pid) => `${winDir}\\tree-${pid}.json`
function stopOwned(pid, start) {
  live.delete(pid)
  let left
  try {
    left = ps('stop', { RootPid: pid, RootStart: start, TreeFile: treeFile(pid) }).left
  } catch {
    left = [{ pid, start }]
  }
  for (const l of left) live.set(l.pid, l.start)
  return left.length
}
async function cleanup() {
  // Twice: a survivor of the first try gets a second one
  for (let i = 0; i < 2 && live.size; i++) for (const [pid, start] of [...live]) stopOwned(pid, start)
  for (const pid of live.keys()) log(`could not stop pid ${pid}, which this run launched: stop it in Task Manager`)
  live.clear()
  // A demo that did not stop keeps its dir (and this run's), for another stop
  let keep = false
  if (demoStarted) {
    try {
      execFileSync(demoServer, ['stop', demoDir], { stdio: 'ignore' })
    } catch {
      keep = fs.existsSync(demoDir)
      if (keep) log(`the demo server did not stop: run scripts/perf/demo-server.sh stop ${demoDir}`)
    }
  }
  // WebView2 lets go of its folder a moment after its process ends
  for (let i = 0; i < 15 && fs.existsSync(winDirWsl); i++) {
    try {
      fs.rmSync(winDirWsl, { recursive: true, force: true })
    } catch {
      await sleep(1000)
    }
  }
  if (fs.existsSync(winDirWsl)) log(`could not remove ${winDir}: remove it once nothing uses it`)
  if (!keep) fs.rmSync(linuxDir, { recursive: true, force: true })
}
for (const sig of ['SIGINT', 'SIGTERM']) {
  process.on(sig, async () => {
    if (stopping) return
    stopping = true
    log('stopping, cleaning up')
    for (const wake of [...sleepers]) wake()
    // The scenario's own end first (with --real it revokes its device),
    // for 30 s at most, then the cleanup
    stopped = Promise.race([flowDone, sleep(30_000)]).then(cleanup)
    await stopped
    process.exit(130)
  })
}
// Each step between two awaits stops once a signal is cleaning up
function checkStop() {
  if (stopping) throw new Error('stopped')
}

let cliScript
let realPort
// Whether your server asks for a sign-in (termote status' auth)
let realAuth = true
const commit = execFileSync('git', ['rev-parse', '--short', 'HEAD'], { cwd: root }).toString().trim()
const dirty = execFileSync('git', ['status', '--porcelain', '--untracked-files=no'], { cwd: root }).toString().trim() !== ''
// This machine, as an id that names nothing (no host or user): a random
// value kept outside the repository, so a run compares only with this
// machine's earlier runs
const machineFile = path.join(process.env.XDG_STATE_HOME || path.join(os.homedir(), '.local/state'), 'termote/perf-machine-id')
// Made whole beside it and linked in, which never replaces one: two first
// runs at once keep the id the first of them published
if (!fs.existsSync(machineFile)) {
  fs.mkdirSync(path.dirname(machineFile), { recursive: true })
  const tmp = `${machineFile}.${id}`
  fs.writeFileSync(tmp, `${randomBytes(8).toString('hex')}\n`, { mode: 0o600 })
  try {
    fs.linkSync(tmp, machineFile)
  } catch (e) {
    if (e.code !== 'EEXIST') throw e
  } finally {
    fs.rmSync(tmp, { force: true })
  }
}
const machine = fs.readFileSync(machineFile, 'utf8').trim()
const run = {
  date: new Date().toISOString().slice(0, 10),
  commit: commit + (dirty ? '-dirty' : ''),
  server: opt.real ? 'real' : 'demo',
  os: info.os,
  cpu: info.cpu,
  logicalCpus: info.logicalCpus,
  memoryGB: info.memoryGB,
  idleMinutes: idleMin,
  intervalSeconds: intervalSec,
  rounds,
  machine,
  deep: opt.deep,
  scenarios: {},
}

function setup() {
  fs.mkdirSync(winDirWsl, { recursive: true })
  if (desktopRuns) {
    // A file name of this run's own: a copy of the same name (another run's,
    // or your own app) would hand its window to the first one's WebView2
    fs.copyFileSync(desktopExe, path.join(winDirWsl, appExe))
  }
  // The Termote the app runs (TERMOTE_DESKTOP_TERMOTE): the demo's, or with
  // --real the distro's own as the app's WSL target runs it (/bin/sh -l)
  if (opt.real) {
    cliScript = path.join(linuxDir, 'cli.sh')
    fs.writeFileSync(
      cliScript,
      `#!/bin/sh
export ${runMarker}
exec /bin/sh -lc 'c=termote
if ! command -v termote >/dev/null 2>&1; then
  f=\${XDG_DATA_HOME:-$HOME/.local/share}/termote/current/bin/termote
  [ -x "$f" ] && c=$f
fi
exec "$c" "$@"' termote "$@"
`,
      { mode: 0o700 },
    )
  } else {
    // A script of its own, so a checkout path with a space stays one
    // argument (termote.cmd passes the path to wsl.exe unquoted)
    cliScript = path.join(linuxDir, 'cli.sh')
    const q = (v) => `'${v.replaceAll("'", `'\\''`)}'`
    fs.writeFileSync(cliScript, `#!/bin/sh\nexport ${runMarker}\nexec ${q(demoServer)} cli ${q(demoDir)} "$@"\n`, { mode: 0o700 })
  }
  fs.writeFileSync(path.join(winDirWsl, 'termote.cmd'), `@"%SystemRoot%\\System32\\wsl.exe" -d ${distro} --exec ${cliScript} %*\r\n`)
  if (!opt.real) {
    log('starting the demo server (scripts/perf/demo-server.sh)')
    demoStarted = true
    execFileSync(demoServer, ['start', demoDir], { stdio: ['ignore', 'ignore', 'inherit'] })
    const counts = JSON.parse(fs.readFileSync(path.join(demoDir, 'counts.json'), 'utf8'))
    run.jobs = counts.jobs
  } else {
    run.jobs = null
  }
}

// --- One scenario ---

const titles = {
  S1: 'Desktop app, Terminal, idle',
  S2: `Desktop app, Chat through every agent ×${rounds}, then idle`,
  S3: 'Desktop app minimized, agent switches while hidden',
  S4: `PWA in Chrome, Chat through every agent ×${rounds}, then idle`,
}

async function openTarget(kind, port, rootPid) {
  const match = kind === 'chrome' ? (u) => u.startsWith('http://127.0.0.1:') : (u) => u.startsWith('http://wails.localhost')
  const target = await waitFor('the page on DevTools', async () => (await getJSON(port, '/json/list')).find((p) => p.type === 'page' && match(p.url)))
  const version = await getJSON(port, '/json/version')
  const page = await cdp(target.webSocketDebuggerUrl)
  log(`${kind} ${version.Browser} up (pid ${rootPid})`)
  // The browser target only for --deep's memory dump, opened then
  return { page, browserUrl: version.webSocketDebuggerUrl, browserVersion: version.Browser }
}

const revokeHint = 'revoke the device this run paired on your server: Settings > Devices'
async function revokeSelf(page) {
  try {
    const status = await evaluate(
      page,
      `fetch('/api/mux/devices').then((r) => r.json()).then((d) => { const me = (d.devices || []).find((x) => x.current); return me ? fetch('/api/mux/devices/' + encodeURIComponent(me.id), { method: 'DELETE', headers: { 'Content-Type': 'application/json' } }).then((r) => r.status) : 0 })`,
    )
    if (status < 200 || status > 299) log(`could not ${revokeHint}`)
  } catch {
    log(`could not ${revokeHint}`)
  }
}

async function scenario(name) {
  const chrome = name === 'S4'
  const port = chrome ? cdpPort + 1 : cdpPort
  const dataDir = `${winDir}\\${name}`
  if (!opt.real) {
    // A fresh server for each scenario: from its saved config, sockets only,
    // for the app; on 127.0.0.1 with a password for Chrome
    execFileSync(demoServer, ['serve', demoDir, chrome ? 'web' : 'app'], { stdio: ['ignore', 'ignore', 'inherit'] })
  }
  checkStop()
  const linksBefore = new Set(linkPids())
  let launched
  if (chrome) {
    const origin = `http://127.0.0.1:${opt.real ? realPort : fs.readFileSync(path.join(demoDir, 'port'), 'utf8').trim()}`
    // Your server with --no-auth has no pairing: Chrome opens the PWA itself
    const signIn = opt.real ? (realAuth ? '/pair' : '/') : '/login'
    launched = ps('launch-chrome', { Exe: opt.chrome, DataDir: dataDir, Port: port, Url: `${origin}${signIn}` })
  } else {
    launched = ps('launch-app', { Exe: `${winDir}\\${appExe}`, DataDir: dataDir, Termote: `${winDir}\\termote.cmd`, Port: port })
  }
  const owned = { RootPid: launched.pid, RootStart: launched.start }
  live.set(launched.pid, launched.start)
  // With --real the app's copy pairs itself at its first start, so it has a
  // device to revoke; Chrome has one only once its code was typed in
  let paired = opt.real && !chrome
  let page
  let browser
  // What the failure path stops: the page poller and the Windows sampler
  const finish = []
  try {
    const target = await openTarget(chrome ? 'chrome' : 'desktop', port, launched.pid)
    page = target.page
    // The page and the processes sampled are the same browser's: the port's
    // listener is in the tree this run launched (not another run's on it)
    if (!ps('port-owner', { RootPid: launched.pid, RootStart: launched.start, Port: port }).ours) throw new Error(`DevTools on port ${port} is not this run's ${chrome ? 'Chrome' : 'app'}: is another run using it? Choose --cdp-port`)
    const browserVersion = target.browserVersion
    if (chrome && (!opt.real || realAuth)) {
      // Your own server: signed in like a phone, with a pairing code typed
      // into /pair. The demo: its password on /login. Neither is printed.
      // The code is made only once the form is there: a page that never
      // shows it leaves no pending code in the server's few slots
      const first = opt.real ? 'code' : 'username'
      await waitFor('the sign-in form', () => evaluate(page, `!!document.querySelector('input[name=${first}]')`))
      let fields
      if (opt.real) {
        const pair = JSON.parse(execFileSync(cliScript, ['pair', '--json', '--role=full', '--name=Termote perf (Chrome)', '--expires=12h']).toString())
        // A container saved with no native service is the one termote pair
        // signs into: not supported (its code is never typed, and expires)
        if (pair.target !== 'native') throw new Error(`termote pair made its code on your ${pair.target} server: --real measures only a native one`)
        fields = { code: pair.code }
      } else fields = { username: 'admin', password: fs.readFileSync(path.join(demoDir, 'pass'), 'utf8').trim() }
      // Before the submit: the server may pair the device even when the
      // answer never comes back, and then it is revoked, or its hint printed
      paired = opt.real
      await evaluate(
        page,
        `(() => { const f = ${JSON.stringify(fields)}; for (const [k, v] of Object.entries(f)) document.querySelector('input[name=' + k + ']').value = v; document.querySelector('form').submit() })()`,
      )
    }
    // S1 only needs the server's panes (your own server, --real, may run no
    // agent); the others need agents
    const labels =
      name === 'S1'
        ? (await waitFor('the panes', () => evaluate(page, panesShown)), await findAgents(page))
        : await waitFor('the agents', async () => {
          const l = await findAgents(page)
          return l.length ? l : null
        })
    const agents = labels.length
    await sleep(5000)
    checkStop()
    const server = await serverInfo(page)
    const wsl = new WslSampler(server.pid, linksBefore)
    log(`${name}: ${titles[name]} (${agents} agents, server ${server.version})`)

    // Samples: Windows from sample.ps1, WSL from /proc, both stamped when
    // the Windows line arrives (one clock for the window)
    const samples = []
    const stopFile = `${winDirWsl}/${name}.stop`
    const sampler = spawn(
      powershell,
      psArgs('sample', { ...owned, Kind: chrome ? 'chrome' : 'desktop', IntervalSec: intervalSec, DurationSec: Math.ceil(idleMin * 60) + 3600, StopFile: `${winDir}\\${name}.stop`, TreeFile: treeFile(launched.pid) }),
      { cwd: winCwd, stdio: ['ignore', 'pipe', 'inherit'] },
    )
    let buf = ''
    sampler.stdout.on('data', (d) => {
      buf += d
      let i
      while ((i = buf.indexOf('\n')) >= 0) {
        const line = buf.slice(0, i).trim()
        buf = buf.slice(i + 1)
        let s
        try {
          s = JSON.parse(line)
        } catch {
          continue
        }
        if (!s.kinds) continue
        const w = wsl.sample()
        samples.push({ t: w.t, kinds: { ...s.kinds, ...w.kinds } })
      }
    })
    // Its exit code; -1 when it could not start (an error event, which
    // would otherwise end Node without this scenario's cleanup)
    let samplerExit
    const samplerDone = new Promise((r) => {
      sampler.on('close', (code) => r((samplerExit ??= code ?? -1)))
      sampler.on('error', () => r((samplerExit ??= -1)))
    })
    // On a failure too: the stop file ends it at its next sample (it does not
    // look during its sleep), waited for one interval at most
    // A signal ends the wait (the device is revoked next); a stop file that
    // cannot be written, or no exit in time, kills it instead
    const stopSampler = async () => {
      if (samplerExit !== undefined) return
      try {
        fs.writeFileSync(stopFile, '')
      } catch {
        sampler.kill()
      }
      const end = Date.now() + intervalSec * 1000 + 5000
      while (samplerExit === undefined && Date.now() < end && !stopping) await sleep(500)
      if (samplerExit === undefined) {
        sampler.kill()
        await Promise.race([samplerDone, sleep(5000)])
      }
    }
    finish.push(stopSampler)
    // Resource timing is summed and cleared every 30 s, so its 250-entry
    // buffer never fills
    await evaluate(page, 'performance.setResourceTimingBufferSize(5000)')
    let paging = true
    finish.push(async () => {
      paging = false
      await pageLoop
    })
    const pageLoop = (async () => {
      while (paging) {
        await evaluate(page, fetchCounter()).catch(() => {})
        for (let i = 0; i < 30 && paging; i++) await sleep(1000)
      }
    })()

    // The scenario's actions, then the idle window that is measured
    const n = agents
    if (name === 'S1') {
      await evaluate(page, `document.querySelector('[role=tab][title=Terminal]')?.click()`)
    } else if (name === 'S2' || name === 'S4') {
      for (let r = 0; r < rounds; r++) for (let i = 0; i < n; i++) {
        checkStop()
        await selectAgent(page, labels, i, 'Chat')
      }
    } else if (name === 'S3') {
      // One visible round first: hidden, Chat loads no conversation
      for (let i = 0; i < n; i++) {
        checkStop()
        await selectAgent(page, labels, i, 'Chat')
      }
      if (!(ps('minimize', { RootPid: launched.pid, RootStart: launched.start }).windows > 0)) throw new Error('S3: no window of the app to minimize: nothing recorded')
    }
    await sleep(intervalSec * 1000 + 2000)
    checkStop()
    // The forced GC goes before the window opens and after it closes, so
    // neither is in its samples
    if (samplerExit !== undefined) throw new Error(`the Windows sampler ended before the idle window (exit ${samplerExit}): nothing recorded for ${name}`)
    const before = await pageMetrics(page, true)
    const shownStart = await evaluate(page, visibilityProbe)
    if (name === 'S3' && shownStart.state !== 'hidden') throw new Error(`S3: the minimized window still counts as ${shownStart.state}: nothing recorded`)
    // Every visibility change inside the window (an event, so it costs no
    // frame): a scenario whose page changed state in between measured
    // something else than it says, even when both ends look right
    // Timed by the page's own clock from the listener's start, so only those
    // inside the idle window count
    await evaluate(page, `(() => { const v = (window.__termotePerfVis = { from: Date.now(), at: [] }); document.addEventListener('visibilitychange', () => v.at.push(Date.now() - v.from)) })()`)
    const idleFrom = Date.now()
    const idleEnd = idleFrom + idleMin * 60000
    if (name === 'S3') {
      // An agent switch every two minutes while hidden
      let i = 0
      while (Date.now() + 120_000 <= idleEnd) {
        checkStop()
        await sleep(120_000)
        checkStop()
        await selectAgent(page, labels, i++ % n, 'Chat')
      }
    }
    checkStop()
    await sleep(Math.max(0, idleEnd - Date.now()))
    checkStop()
    paging = false
    await pageLoop
    // What the page fetched while idle, read at the window's end
    const fetchedEnd = await evaluate(page, fetchCounter(idleEnd))
    const visChanges = await evaluate(page, `window.__termotePerfVis.at.filter((t) => t <= ${idleEnd - idleFrom}).length`)
    const shownEnd = await evaluate(page, visibilityProbe)
    if (visChanges > 0) throw new Error(`${name}: the page changed visibility ${visChanges} times while idle: nothing recorded`)
    // A change between the start probe and the listener is caught here
    if (name === 'S3' && shownEnd.state !== 'hidden') throw new Error(`S3: the minimized window counts as ${shownEnd.state} at the end: nothing recorded`)
    // A window meant to be shown that the browser did not draw measures
    // nothing of what a user sees: no record
    if (name !== 'S3') {
      for (const v of [shownStart, shownEnd]) {
        if (v.state !== 'visible' || v.fps < 20) throw new Error(`${name}: the window was not drawn (${v.state}, ${v.fps} frames a second): nothing recorded`)
      }
    }
    await stopSampler()
    checkStop()
    const samplerCode = samplerExit
    if (samplerCode !== 0) throw new Error(`the Windows sampler failed (exit ${samplerCode}): nothing recorded for ${name}`)
    const inWindow = samples.filter((s) => s.t >= idleFrom && s.t <= idleEnd).length
    const expected = Math.floor((idleEnd - idleFrom) / (intervalSec * 1000))
    if (inWindow < Math.max(2, expected * 0.8)) throw new Error(`${name}: ${inWindow} samples in the idle window, ${expected} expected; nothing recorded`)
    const after = await pageMetrics(page, true)
    const serverAfter = await serverInfo(page).catch(() => ({}))
    let deep
    if (opt.deep) {
      browser = await cdp(target.browserUrl)
      deep = await memoryDump(browser)
      if (opt['snapshot-dir']) {
        fs.mkdirSync(opt['snapshot-dir'], { recursive: true })
        await heapSnapshot(page, opt['snapshot-dir'], `${run.date}-${name}`)
      }
    }
    return {
      title: titles[name],
      client: chrome ? 'chrome' : 'webview2',
      browserVersion,
      agents,
      serverVersion: server.version,
      // null: either health reading failed, so whether the server stayed is
      // unknown, and the scenario is not compared
      serverRestarted: Number.isInteger(server.pid) && Number.isInteger(serverAfter.pid) ? serverAfter.pid !== server.pid : null,
      processes: summarize(samples, idleFrom, idleEnd),
      page: {
        heapMB: [before.heapMB, after.heapMB],
        fps: [shownStart.fps, shownEnd.fps],
        visibility: [shownStart.state, shownEnd.state],
        nodes: [before.nodes, after.nodes],
        listeners: [before.listeners, after.listeners],
        fetchMB: round((fetchedEnd.bytes - before.fetchBytes) / 1048576, 2),
        requests: fetchedEnd.requests - before.requests,
      },
      deep,
    }
  } finally {
    // With --real the device this copy paired on your server goes again,
    // also when the scenario failed
    // The device goes first: stopping the sampler can take an interval,
    // and after a signal the client is stopped 30 s later
    if (paired) {
      if (page) await revokeSelf(page)
      else log(`could not ${revokeHint}`)
    }
    // Each one even when another failed
    for (const f of finish) await f().catch((e) => log(`${name}: ${e.message}`))
    page?.close()
    browser?.close()
    // A survivor stays in live: cleanup tries again at the end
    if (stopOwned(launched.pid, launched.start)) log(`${name}: a process it launched did not stop; trying again at the end`)
    await sleep(3000)
  }
}

// --- Run ---

try {
  setup()
  if (opt.real) {
    // --real measures your native server only (the one `termote start`
    // runs): one only in a container is not supported. Checked before any
    // scenario, so a run never ends with a scenario quietly left out
    let st
    try {
      st = JSON.parse(execFileSync(cliScript, ['status', '--json', '--no-probe']).toString())
    } catch {}
    if (!st?.running) throw new Error('--real measures your native Termote server (termote start), and termote status finds none running; a server only in a container is not supported')
    // A container may answer on the native port: the server's own PID is
    // then not a termote serve process of this machine
    if (!isTermoteServe(st.pid)) throw new Error(`the server on port ${st.port} is not a native termote serve of this machine (a container?): --real measures only a native one`)
    if (scenarios.includes('S4')) {
      if (!st.web) throw new Error('S4 with --real needs your server\'s web port, and it runs with --web=false')
      // Chrome opens the server `termote pair` makes the code on, never
      // another on --port
      if (serverPort !== undefined && serverPort !== st.port) throw new Error(`--port ${serverPort} is not your server's port ${st.port}, where termote pair makes the code`)
      realPort = st.port
      realAuth = st.auth !== false
    }
  }
  for (const name of scenarios) {
    checkStop()
    run.scenarios[name] = await scenario(name)
  }
} catch (e) {
  flowSettled()
  // After a signal, its cleanup is already running: let it finish
  if (stopping) {
    await stopped
    process.exit(130)
  }
  log(`failed: ${e.message}`)
  await cleanup()
  process.exit(1)
}
flowSettled()
if (stopping) {
  await stopped
  process.exit(130)
}
await cleanup()

// --- Results ---

// A run that measured nothing (every scenario skipped) writes nothing
if (!Object.keys(run.scenarios).length) {
  log('no scenario was measured: nothing recorded')
  process.exit(1)
}

const first = Object.values(run.scenarios)[0]
// The server's own answer, so only a plain version goes into the file name
run.termote = /^[0-9A-Za-z.+-]{1,40}$/.test(first?.serverVersion ?? '') ? first.serverVersion : 'unknown'
run.webview2 = Object.values(run.scenarios).find((s) => s.client === 'webview2')?.browserVersion?.replace(/^Edg\//, '') || ''
run.chrome = run.scenarios.S4?.browserVersion?.replace(/^Chrome\//, '') || ''
run.agents = first?.agents ?? 0

// Only runs of the same kind on the same machine compare; each scenario
// with the latest of them that measured it validly (a scenario marked
// invalid in results.jsonl never is a baseline)
const earlier = history.filter((r) => ['machine', 'server', 'deep', 'idleMinutes', 'intervalSeconds', 'rounds'].every((k) => r[k] === run[k]))
// The latest earlier scenario that compares: valid, and on a server known
// to have stayed up through it
const previousOf = (n) => earlier.findLast((r) => r.scenarios?.[n] && !r.scenarios[n].invalid && r.scenarios[n].serverRestarted === false)

const fmt = (v) => (v === undefined || v === null || v === '' ? '–' : String(v))
// A Markdown table as dprint lays it out (make fmt-check): the first column
// to the left, the numbers to the right, every column padded to its widest
function mdTable(rows) {
  const cells = rows.map((r) => r.map(String))
  const w = cells[0].map((_, i) => Math.max(3, ...cells.map((r) => r[i].length)))
  const line = (r) => `| ${r.map((c, i) => (i ? c.padStart(w[i]) : c.padEnd(w[i]))).join(' | ')} |`
  const rule = `| ${w.map((n, i) => (i ? `${'-'.repeat(n - 1)}:` : '-'.repeat(n))).join(' | ')} |`
  return [line(cells[0]), rule, ...cells.slice(1).map(line)]
}
function scenarioMarkdown(name, s) {
  const lines = [`## ${name}: ${s.title}`, '']
  lines.push(`${s.agents} agents, ${s.client === 'chrome' ? 'Chrome' : 'WebView2'} ${s.browserVersion.replace(/^\w+\//, '')}${s.serverRestarted ? ', **the server restarted during the run**' : s.serverRestarted === null ? ', **whether the server restarted is unknown**' : ''}.`)
  lines.push('')
  lines.push(
    ...mdTable([
      ['Process', 'Count', 'Private start (MB)', 'Private end (MB)', 'Growth (MB/min)', 'Commit end (MB)', 'CPU avg (%)', 'CPU peak (%)'],
      ...Object.entries(s.processes).map(([k, r]) => [k === 'total' ? '**Total**' : k, r.count, r.startMB, r.endMB, r.mbPerMin, r.commitMB, r.cpuAvg, r.cpuPeak]),
    ]),
  )
  lines.push('')
  const p = s.page
  lines.push(
    ...mdTable([
      ['Page', 'Idle start', 'Idle end'],
      ['JS heap after GC (MB)', ...p.heapMB],
      ['DOM nodes', ...p.nodes],
      ['Event listeners', ...p.listeners],
      ...(p.fps ? [['Visibility', ...p.visibility], ['Frames a second (rAF)', ...p.fps]] : []),
    ]),
  )
  lines.push('')
  lines.push(`While idle the page fetched ${p.requests} responses, ${p.fetchMB} MB of bodies.`)
  if (s.deep) {
    lines.push('')
    lines.push(`Memory-infra (renderers): buffer partition ${s.deep.bufferMB} MB, Blink GC ${s.deep.blinkGcMB} MB, V8 ${s.deep.v8MB} MB, malloc ${s.deep.mallocMB} MB.`)
  }
  return lines.join('\n')
}
const front = [
  '---',
  `date: ${run.date}`,
  `commit: ${run.commit}`,
  `termote: ${run.termote}`,
  `server: ${run.server}`,
  `os: ${run.os}`,
  `cpu: ${run.cpu} (${run.logicalCpus} logical)`,
  `memoryGB: ${run.memoryGB}`,
  `machine: ${run.machine}`,
  `webview2: ${fmt(run.webview2)}`,
  `chrome: ${fmt(run.chrome)}`,
  `agents: ${run.agents}`,
  `jobs: ${fmt(run.jobs)}`,
  `idleMinutes: ${run.idleMinutes}`,
  `intervalSeconds: ${run.intervalSeconds}`,
  `deep: ${run.deep}`,
  '---',
]
const body = [
  `# Termote ${run.termote}: RAM and CPU on Windows, ${run.date}`,
  '',
  `Measured with \`make perf\` (docs/performance-measurement.md) against the ${run.server === 'demo' ? 'fixed demo server' : "user's own server"}. Private is the private working set (Task Manager's Memory column; Private_Clean + Private_Dirty for processes in WSL, whose Commit is their Rss); CPU is a percentage of one logical core, averaged over the idle window.`,
  '',
  ...Object.entries(run.scenarios).map(([n, s]) => `${scenarioMarkdown(n, s)}\n`),
]
const markdown = `${[...front, '', ...body].join('\n').trimEnd()}\n`

// The comparison with the previous run of the same kind
const baselines = new Set()
function compareTable() {
  const rows = [['Scenario', 'Total end (MB)', 'Growth (MB/min)', 'CPU avg (%)', 'JS heap end (MB)', 'Fetched (MB)']]
  for (const [n, s] of Object.entries(run.scenarios)) {
    // Numbers from a run whose server restarted, or may have, do not compare
    const prev = previousOf(n)
    const p = s.serverRestarted !== false || prev?.scenarios[n].serverRestarted !== false ? undefined : prev?.scenarios[n]
    if (p) baselines.add(`${prev.date} (${prev.termote}, ${prev.commit})`)
    const cell = (now, before) => (before === undefined ? String(now) : `${now} (was ${before})`)
    rows.push([
      s.serverRestarted ? `${n} (server restarted)` : s.serverRestarted === null ? `${n} (server unknown)` : n,
      cell(s.processes.total.endMB, p?.processes?.total?.endMB),
      cell(s.processes.total.mbPerMin, p?.processes?.total?.mbPerMin),
      cell(s.processes.total.cpuAvg, p?.processes?.total?.cpuAvg),
      cell(s.page.heapMB[1], p?.page?.heapMB?.[1]),
      cell(s.page.fetchMB, p?.page?.fetchMB),
    ])
  }
  const widths = rows[0].map((_, i) => Math.max(...rows.map((r) => r[i].length)))
  return rows.map((r) => r.map((c, i) => c.padEnd(widths[i])).join('  ')).join('\n')
}
const table = compareTable()
process.stdout.write(`\n${baselines.size ? `Compared with ${[...baselines].join(', ')}:` : 'No earlier run of this kind to compare with.'}\n${table}\n`)

if (!opt['no-record']) {
  fs.mkdirSync(recordsDir, { recursive: true })
  // Written whole to a staging file, then published by a hard link, which
  // never replaces a file: another run finishing at once takes the next
  // name, and a write that fails leaves no half report under a real name
  const staging = path.join(recordsDir, `.record-${id}.md.part`)
  let file
  try {
    fs.writeFileSync(staging, markdown, { flag: 'wx' })
    for (let i = 1; ; i++) {
      file = path.join(recordsDir, `${run.date}-${run.termote}-windows${i > 1 ? `-${i}` : ''}.md`)
      try {
        fs.linkSync(staging, file)
        break
      } catch (e) {
        if (e.code !== 'EEXIST') throw e
      }
    }
  } finally {
    fs.rmSync(staging, { force: true })
  }
  // One run at a time (a directory made exclusively), and the file read
  // again under it: what another run recorded since this one started stays.
  // A file that needs it is written again first (renamed into place), so
  // this line starts on a line of its own
  const lock = `${jsonl}.lock`
  for (let t = 0; ; t++) {
    try {
      fs.mkdirSync(lock)
      break
    } catch (e) {
      if (e.code !== 'EEXIST' || t >= 120) throw new Error(`${path.relative(root, lock)} is held: another run is recording, or one stopped while it did (then remove it)`)
      await sleep(500)
    }
  }
  try {
    const h = fs.existsSync(jsonl) ? parseHistory(fs.readFileSync(jsonl, 'utf8')) : { lines: [], rewrite: false }
    if (h.rewrite) {
      const tmp = `${jsonl}.${id}`
      fs.writeFileSync(tmp, h.lines.map((l) => `${l}\n`).join(''))
      fs.renameSync(tmp, jsonl)
    }
    fs.appendFileSync(jsonl, `${JSON.stringify(run)}\n`)
  } finally {
    fs.rmSync(lock, { recursive: true, force: true })
  }
  process.stdout.write(`\nWrote ${path.relative(root, file)} and appended to ${path.relative(root, jsonl)}\n`)
} else {
  process.stdout.write(`\n${markdown}`)
}
