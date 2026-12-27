#!/usr/bin/env node
// Measures the RAM and CPU of the Termote desktop app (Wails v3, on the
// system's webview) and of the PWA in Chrome, before a release: `make perf`,
// or `node scripts/perf/measure.mjs [options]`, on macOS, on Linux and, for
// Windows, from WSL. See docs/performance-measurement.md for what it does, the
// options and how to read the results.
//
// It drives the page only by evaluating JavaScript in the copy it launched:
// over that copy's DevTools port on 127.0.0.1 (page-cdp.mjs), or, for the app
// on macOS and Linux, over a socket of a development build (page-drive.mjs).
// What differs between systems is in host-windows.mjs and host-unix.mjs.
//
// The record carries process kinds, API names (api-name.mjs), the server's
// function names and numbers only: never a path, user, host, workspace, pane
// or job name.
import { execFileSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'
import { ApiLog, summarizeApis } from './api-cost.mjs'
import { apiComparison, apiRows, comparable, fmt, latestValid, mdTable, parseHistory, profileComparison, profileRows, textTable } from './history.mjs'
import { unixHost } from './host-unix.mjs'
import { windowsHost } from './host-windows.mjs'
import { round, summarize } from './numbers.mjs'
import { cdp, cdpPage, getJSON, memoryDump, portFree } from './page-cdp.mjs'
import { watchPower } from './power-watch.mjs'
import { removeDir } from './remove-dir.mjs'
import { maxProfileSeconds, ofServer, takeProfile } from './server-profile.mjs'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..')
const usage = `usage: node scripts/perf/measure.mjs [options]

  --real                 measure your own Termote (on Windows the WSL distro's, as the
                         desktop app reaches it) instead of the fixed demo server; never the default
  --port <n>             with --real: the port your server's PWA is on; it must be the one
                         \`termote status\` names, where \`termote pair\` makes the code (default: that one)
  --scenarios <list>     which of S1,S2,S3,S4 to run (default all)
  --idle <minutes>       how long each scenario stays idle (default 10)
  --interval <seconds>   process sample interval (default 10)
  --rounds <n>           rounds through every agent in S2 and S4 (default 3)
  --profile-seconds <n>  how long the server's CPU is profiled after each idle window, 0 for not at
                         all (default 30, at most 300)
  --deep                 also a memory-infra dump at the end of each scenario (it inflates the
                         renderer: compare deep runs only with deep runs); S4 only on macOS and Linux
  --snapshot-dir <dir>   with --deep: write a heap snapshot of each scenario there
  --desktop-exe <path>   the development build of the app (default desktop/termote-desktop, on Windows
                         desktop/termote-desktop.exe)
  --chrome <path>        Chrome's program (default: where its installer puts it, or the first
                         Chrome or Chromium of the PATH on Linux)
  --cdp-port <n>         the DevTools port of the app on Windows; Chrome uses the next one (default 9339)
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
    'profile-seconds': { type: 'string', default: '30' },
    deep: { type: 'boolean', default: false },
    'snapshot-dir': { type: 'string' },
    'desktop-exe': { type: 'string' },
    chrome: { type: 'string' },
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
const profileSeconds = Number(opt['profile-seconds'])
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
if (!/^\d+$/.test(opt['profile-seconds']) || profileSeconds > maxProfileSeconds) fail(`--profile-seconds must be a whole number from 0 (off) to ${maxProfileSeconds}`)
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

// Generous: on a busy machine the app's first window and its link to the
// server take minutes. A signal ends it: before each try, and after one, so a
// ready page never starts the next action of a stopped run
async function waitFor(what, fn, { timeoutMs = 240_000, ended = () => false } = {}) {
  const end = Date.now() + timeoutMs
  for (;;) {
    checkStop()
    let v
    try {
      v = await fn()
    } catch {}
    checkStop()
    if (v) return v
    if (ended()) throw new Error(`the program ended before ${what} came up: start it by hand to see why`)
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
  const labels = await page.evaluate(agentLabels)
  const rows = await page.evaluate(agentRows(labels))
  return rows.every((r) => r >= 0) ? labels : []
}
// Read again until true, for up to 5 s: the page's own state, so no request
// joins an idle window (S3 switches inside it)
async function pageTrue(page, expr) {
  for (let end = Date.now() + 5000; ; ) {
    checkStop()
    // The probe itself within what is left of the 5 s: a page that stopped
    // answering counts as false
    if (await page.evaluate(expr, Math.max(250, end - Date.now())).catch(() => false)) return true
    checkStop()
    if (Date.now() > end) return false
    await sleep(250)
  }
}
// The switch has to happen: a pane that closed meanwhile, or a view that
// did not open, would record a workload that never ran
async function selectAgent(page, labels, i, view) {
  const row = `[...document.querySelectorAll('li > button[title]')][(${agentRows(labels)})[${i}]]`
  if (!(await page.evaluate(`(() => { const b = ${row}; b?.click(); return !!b })()`))) throw new Error(`agent ${i + 1} of ${labels.length} has no row any more: nothing recorded`)
  await sleep(900)
  if (!(await pageTrue(page, `${row}?.getAttribute('aria-current') === 'true'`))) throw new Error(`agent ${i + 1} of ${labels.length} did not become the current pane: nothing recorded`)
  if (view) await page.evaluate(`document.querySelector('[role=tab][title=${view}]')?.click()`)
  await sleep(2500)
  if (view && !(await pageTrue(page, `document.querySelector('[role=tab][title=${view}]')?.getAttribute('aria-selected') === 'true'`))) throw new Error(`agent ${i + 1} of ${labels.length}: the ${view} view did not open: nothing recorded`)
}
// Reads the requests the page made since the last call (api-cost.mjs) into
// apis, and returns their totals so far
async function readFetches(page, apis, until) {
  const f = await page.fetches(apis.seen, until)
  apis.add(f)
  return f
}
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
async function pageMetrics(page, apis, gc = false) {
  if (gc) await page.collectGarbage()
  const counters = await page.counters()
  const f = await readFetches(page, apis)
  return {
    ...counters,
    fetchBytes: f.bytes,
    requests: f.requests,
  }
}
async function serverInfo(page) {
  return page.evaluate(`fetch('/api/mux/health').then((r) => r.json()).then((h) => ({ pid: h.pid, version: h.version }))`)
}
// --- Setup ---

const id = randomBytes(4).toString('hex')
// Until the run starts something, however it ends it only has its folder to
// remove: ready before that folder is there
let runDir
const dropRunDir = () => runDir && fs.rmSync(runDir, { recursive: true, force: true })
const endEarly = () => process.exit(130)
process.on('exit', dropRunDir)
for (const sig of ['SIGINT', 'SIGTERM']) process.on(sig, endEarly)
runDir = fs.mkdtempSync('/tmp/termote-perf-')
let stopping = false
// WSL by its kernel's name, or by what WSL adds to any kernel (the Makefile
// tells it the same way)
const wsl = process.platform === 'linux' && (/microsoft/i.test(os.release()) || !!process.env.WSL_DISTRO_NAME || fs.existsSync('/proc/sys/fs/binfmt_misc/WSLInterop'))
const host = (wsl ? windowsHost : unixHost)({ root, opt, id, runDir, log, fail, sleep, stopped: () => stopping })
const desktopRuns = scenarios.some((s) => s !== 'S4')
const desktopExe = path.resolve(opt['desktop-exe'] ?? host.desktopExe)
if (desktopRuns && !fs.existsSync(desktopExe)) fail(`no desktop build at ${desktopExe}: make perf builds it`)
if (!opt.real && !fs.existsSync(path.join(root, 'server/termote'))) fail('no server/termote: make build first')
host.check({ desktopRuns, chromeRuns: scenarios.includes('S4') })
for (const p of [cdpPort, cdpPort + 1]) if (!(await portFree(p))) fail(`port ${p} already serves DevTools: choose --cdp-port`)
// On battery the system slows the CPU down and draws fewer frames: numbers
// to look at, not to record
function checkPower() {
  const why = host.power()
  if (why && !opt['no-record']) throw new Error(`${why}: its numbers do not compare. Plug it in and turn Low Power Mode off, or look without recording (--no-record)`)
  return why
}
try {
  const why = checkPower()
  if (why) log(`${why}: these numbers do not compare with a record`)
} catch (e) {
  fail(e.message)
}

// Read before anything is measured: a damaged line stops the run now, not
// after an hour of measuring
const recordsDir = path.join(root, 'docs/records/perf')
const jsonl = path.join(recordsDir, 'results.jsonl')
let history = []
try {
  const h = fs.existsSync(jsonl) ? parseHistory(fs.readFileSync(jsonl, 'utf8'), path.relative(root, jsonl)) : { records: [] }
  history = h.records
  if (h.cut) log(`${path.relative(root, jsonl)} ends with a record cut short: it is left out, and removed when this run records`)
} catch (e) {
  fail(e.message)
}

const info = host.info()
const demoDir = path.join(runDir, 'demo')
const demoServer = path.join(root, 'scripts/perf/demo-server.sh')
let demoStarted = false
// The roots this run launched, by PID, with their start time
const live = new Map()
// Ends a server profile a signal finds running
const stopProfile = new AbortController()
let stopped
let flowSettled
const flowDone = new Promise((r) => (flowSettled = r))

// Stops a root this run launched and its children; what survives stays in
// live, each process as a root of its own, for the next try
function stopOwned(pid, start) {
  live.delete(pid)
  let left
  try {
    left = host.stop(pid, start)
  } catch {
    left = [{ pid, start }]
  }
  for (const l of left) live.set(l.pid, l.start)
  return left.length
}
// The cleanup named the device of a copy it stopped while it started: that
// copy's failed launch does not name it again
let startHinted = false
async function cleanup() {
  // A copy still starting when a stop's 30 s ended is in no list yet
  if (host.stopStarting?.() && opt.real) {
    startHinted = true
    log(`a copy was stopped while it started: if it paired already, ${revokeHint}`)
  }
  // Twice: a survivor of the first try gets a second one
  for (let i = 0; i < 2 && live.size; i++) for (const [pid, start] of [...live]) stopOwned(pid, start)
  for (const pid of live.keys()) log(`could not stop pid ${pid}, which this run launched: stop it in ${host.taskManager}`)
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
  // Never throws: the results of a finished run come after it
  try {
    await host.removeFiles()
  } catch (e) {
    log(`could not remove every file of this run: ${e.message}`)
  }
  if (!keep && !(await removeDir(runDir))) log(`could not remove ${runDir}: remove it once nothing uses it`)
}
for (const sig of ['SIGINT', 'SIGTERM']) {
  process.off(sig, endEarly)
  process.on(sig, async () => {
    if (stopping) return
    stopping = true
    log('stopping, cleaning up')
    stopProfile.abort()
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
// Made for a record only: a run that writes none leaves nothing behind. Made
// whole beside it and linked in, which never replaces one: two first runs at
// once keep the id the first of them published
if (!fs.existsSync(machineFile) && !opt['no-record']) {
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
const machine = fs.existsSync(machineFile) ? fs.readFileSync(machineFile, 'utf8').trim() : ''
const run = {
  date: new Date().toISOString().slice(0, 10),
  commit: commit + (dirty ? '-dirty' : ''),
  server: opt.real ? 'real' : 'demo',
  platform: host.platform,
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
  // From here on cleanup removes the run's folder, or keeps it for a demo
  // server that did not stop
  process.off('exit', dropRunDir)
  // The Termote the app runs (TERMOTE_DESKTOP_TERMOTE): the demo's, or with
  // --real your own. A script of its own, so a checkout path with a space
  // stays one argument (Windows' termote.cmd passes the path to wsl.exe
  // unquoted). PERF_RUN marks the desktop-link this run's copy starts
  cliScript = path.join(runDir, 'cli.sh')
  const q = (v) => `'${v.replaceAll("'", `'\\''`)}'`
  const body = opt.real ? host.realCli() : `exec ${q(demoServer)} cli ${q(demoDir)} "$@"\n`
  fs.writeFileSync(cliScript, `#!/bin/sh\nexport PERF_RUN=${id}\n${body}`, { mode: 0o700 })
  host.prepare({ desktopRuns, desktopExe, cliScript })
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

async function openTarget(kind, port, name, rootPid) {
  // Only a host whose copies are this script's children can tell
  const ended = () => host.hasEnded?.(rootPid) ?? false
  if (kind === 'desktop' && host.openApp) {
    const opened = await waitFor("the app's page", async () => {
      const o = await host.openApp(name)
      // Its first page may still be the app's own (the startup page)
      if (await o.page.evaluate(`location.protocol === 'wails:'`).catch(() => false)) return o
      o.page.close()
    }, { ended })
    log(`desktop WebKit ${opened.browserVersion} up (pid ${rootPid})`)
    return opened
  }
  const match = kind === 'chrome' ? (u) => u.startsWith('http://127.0.0.1:') : (u) => u.startsWith('http://wails.localhost')
  const target = await waitFor('the page on DevTools', async () => (await getJSON(port, '/json/list')).find((p) => p.type === 'page' && match(p.url)), { ended })
  const version = await getJSON(port, '/json/version')
  const page = await cdpPage(target)
  log(`${kind} ${version.Browser} up (pid ${rootPid})`)
  // The browser target only for --deep's memory dump, opened then
  return { page, port, browserUrl: version.webSocketDebuggerUrl, browserVersion: version.Browser }
}

const revokeHint = 'revoke the device this run paired on your server: Settings > Devices'
async function revokeSelf(page) {
  try {
    const status = await page.evaluate(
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
  if (!opt.real) {
    // A fresh server for each scenario: from its saved config, sockets only,
    // for the app; on 127.0.0.1 with a password for Chrome
    execFileSync(demoServer, ['serve', demoDir, chrome ? 'web' : 'app'], { stdio: ['ignore', 'ignore', 'inherit'] })
  }
  checkStop()
  const linksBefore = host.linksBefore()
  let launched
  if (chrome) {
    const origin = `http://127.0.0.1:${opt.real ? realPort : fs.readFileSync(path.join(demoDir, 'port'), 'utf8').trim()}`
    // Your server with --no-auth has no pairing: Chrome opens the PWA itself
    const signIn = opt.real ? (realAuth ? '/pair' : '/') : '/login'
    launched = await host.launchChrome(name, { port, url: `${origin}${signIn}` })
  } else {
    try {
      launched = await host.launchApp(name, { port, cliScript })
    } catch (e) {
      // Its first start may have paired it before the launch failed, and no
      // page is open yet to revoke it from
      if (opt.real && !startHinted) log(`${name}: the app's copy did not start: if it paired already, ${revokeHint}`)
      throw e
    }
  }
  live.set(launched.pid, launched.start)
  // With --real the app's copy pairs itself at its first start, so it has a
  // device to revoke; Chrome has one only once its code was typed in
  let paired = opt.real && !chrome
  let page
  let browser
  // What the failure path stops: the page poller and the sampler
  const finish = []
  try {
    const target = await openTarget(chrome ? 'chrome' : 'desktop', port, name, launched.pid)
    page = target.page
    // The page and the processes sampled are the same browser's: the port's
    // listener is in the tree this run launched (not another run's on it)
    if (target.port && !(await host.portOurs(launched, port))) throw new Error(`DevTools on port ${port} is not this run's ${chrome ? 'Chrome' : 'app'}: is another run using it? Choose --cdp-port`)
    const browserVersion = target.browserVersion
    if (chrome && (!opt.real || realAuth)) {
      // Your own server: signed in like a phone, with a pairing code typed
      // into /pair. The demo: its password on /login. Neither is printed.
      // The code is made only once the form is there: a page that never
      // shows it leaves no pending code in the server's few slots
      const first = opt.real ? 'code' : 'username'
      await waitFor('the sign-in form', () => page.evaluate(`!!document.querySelector('input[name=${first}]')`))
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
      await page.evaluate(
        `(() => { const f = ${JSON.stringify(fields)}; for (const [k, v] of Object.entries(f)) document.querySelector('input[name=' + k + ']').value = v; document.querySelector('form').submit() })()`,
      )
    }
    // S1 only needs the server's panes (your own server, --real, may run no
    // agent); the others need agents
    const labels =
      name === 'S1'
        ? (await waitFor('the panes', () => page.evaluate(panesShown)), await findAgents(page))
        : await waitFor('the agents', async () => {
          const l = await findAgents(page)
          return l.length ? l : null
        })
    const agents = labels.length
    await sleep(5000)
    checkStop()
    const server = await serverInfo(page)
    log(`${name}: ${titles[name]} (${agents} agents, server ${server.version})`)

    const samples = []
    const sampler = host.startSampler({
      launched,
      chrome,
      name,
      serverPid: server.pid,
      before: linksBefore,
      intervalSec,
      durationSec: Math.ceil(idleMin * 60) + 3600,
      onSample: (s) => samples.push(s),
    })
    finish.push(sampler.stop)
    await page.watchFetches()
    const apis = new ApiLog()
    let paging = true
    finish.push(async () => {
      paging = false
      await pageLoop
    })
    const pageLoop = (async () => {
      while (paging) {
        await readFetches(page, apis).catch(() => {})
        for (let i = 0; i < 30 && paging; i++) await sleep(1000)
      }
    })()

    // The scenario's actions, then the idle window that is measured
    const n = agents
    if (name === 'S1') {
      await page.evaluate(`document.querySelector('[role=tab][title=Terminal]')?.click()`)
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
      if (!(await host.minimise(launched, page))) throw new Error('S3: no window of the app to minimize: nothing recorded')
    }
    await sleep(intervalSec * 1000 + 2000)
    checkStop()
    // The forced GC goes before the window opens and after it closes, so
    // neither is in its samples
    if (sampler.exit() !== undefined) throw new Error(`the sampler ended before the idle window (exit ${sampler.exit()}): nothing recorded for ${name}`)
    const before = await pageMetrics(page, apis, true)
    const shownStart = await page.evaluate(visibilityProbe)
    if (name === 'S3' && shownStart.state !== 'hidden') throw new Error(`S3: the minimized window still counts as ${shownStart.state}: nothing recorded`)
    // Every visibility change inside the window (an event, so it costs no
    // frame): a scenario whose page changed state in between measured
    // something else than it says, even when both ends look right
    // Timed by the page's own clock from the listener's start, so only those
    // inside the idle window count
    // Requests are placed in the window by the same clock
    const pageFrom = await page.evaluate(`(() => { const v = (window.__termotePerfVis = { from: Date.now(), at: [] }); document.addEventListener('visibilitychange', () => v.at.push(Date.now() - v.from)); return v.from })()`)
    // Until the last number of the record is taken (the server's profile)
    const powerSeen = watchPower(host.power, Math.min(intervalSec, 5) * 1000)
    finish.push(async () => void powerSeen())
    const idleFrom = Date.now()
    const idleEnd = idleFrom + idleMin * 60000
    const pageEnd = pageFrom + idleMin * 60000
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
    const fetchedEnd = await readFetches(page, apis, pageEnd)
    const visChanges = await page.evaluate(`window.__termotePerfVis.at.filter((t) => t <= ${idleEnd - idleFrom}).length`)
    const shownEnd = await page.evaluate(visibilityProbe)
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
    await sampler.stop()
    checkStop()
    if (sampler.exit() !== 0) throw new Error(`the sampler failed (exit ${sampler.exit()}): nothing recorded for ${name}`)
    const inWindow = samples.filter((s) => s.t >= idleFrom && s.t <= idleEnd).length
    const expected = Math.floor((idleEnd - idleFrom) / (intervalSec * 1000))
    if (inWindow < Math.max(2, expected * 0.8)) throw new Error(`${name}: ${inWindow} samples in the idle window, ${expected} expected; nothing recorded`)
    const after = await pageMetrics(page, apis, true)
    const serverAfter = await serverInfo(page).catch(() => ({}))
    // In a window of its own: every number above is taken, and the page goes
    // on asking as it did while idle. Before --deep, whose dump stalls it
    let profile
    if (profileSeconds === 0) profile = { skipped: 'off (--profile-seconds 0)' }
    else if (chrome && !opt.real) profile = { skipped: 'the demo server Chrome opens runs without a saved config, so it has no local socket to ask' }
    else {
      log(`${name}: profiling the server's CPU for ${profileSeconds} s`)
      profile = await takeProfile({ cli: cliScript, dir: runDir, seconds: profileSeconds, signal: stopProfile.signal })
      checkStop()
      profile = ofServer(profile, server.pid, (await serverInfo(page).catch(() => ({}))).pid)
    }
    const lowPower = powerSeen()
    if (lowPower && !opt['no-record']) throw new Error(`${name}: ${lowPower}, or was while it was measured: nothing recorded`)
    if (lowPower) log(`${name}: ${lowPower}, or was while it was measured: these numbers do not compare with a record`)
    if (profile.skipped) log(`${name}: no server CPU profile: ${profile.skipped}`)
    let deep
    if (opt.deep) {
      browser = await cdp(target.browserUrl)
      deep = await memoryDump(browser)
      if (opt['snapshot-dir']) {
        fs.mkdirSync(opt['snapshot-dir'], { recursive: true })
        await page.snapshot(opt['snapshot-dir'], `${run.date}-${name}`)
      }
    }
    return {
      title: titles[name],
      client: chrome ? 'chrome' : host.client,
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
      apis: summarizeApis(apis.entries, pageFrom, pageEnd),
      profile,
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
    if (!host.isTermoteServe(st.pid)) throw new Error(`the server on port ${st.port} is not a native termote serve of this machine (a container?): --real measures only a native one`)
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
run.webkit = Object.values(run.scenarios).find((s) => s.client === 'webkit')?.browserVersion || ''
run.chrome = run.scenarios.S4?.browserVersion?.replace(/^Chrome\//, '') || ''
run.agents = first?.agents ?? 0

const earlier = comparable(history, run)
const previousOf = (n) => latestValid(earlier, n)

function scenarioMarkdown(name, s) {
  const lines = [`## ${name}: ${s.title}`, '']
  lines.push(`${s.agents} agents, ${{ chrome: 'Chrome', webview2: 'WebView2', webkit: 'WebKit' }[s.client]} ${s.browserVersion.replace(/^\w+\//, '')}${s.serverRestarted ? ', **the server restarted during the run**' : s.serverRestarted === null ? ', **whether the server restarted is unknown**' : ''}.`)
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
      ['JS heap after GC (MB)', ...p.heapMB.map(fmt)],
      ['DOM nodes', ...p.nodes.map(fmt)],
      ['Event listeners', ...p.listeners.map(fmt)],
      ...(p.fps ? [['Visibility', ...p.visibility], ['Frames a second (rAF)', ...p.fps]] : []),
    ]),
  )
  lines.push('')
  lines.push(`While idle the page fetched ${p.requests} responses, ${p.fetchMB} MB of bodies.`)
  lines.push('')
  lines.push(...(Object.keys(s.apis).length ? mdTable(apiRows(s.apis)) : ['No API request ended while idle.']))
  lines.push('')
  if (s.profile.skipped) lines.push(`No server CPU profile: ${s.profile.skipped}.`)
  else {
    lines.push(`Server CPU over ${s.profile.seconds} s of its own after the idle window: ${s.profile.cpuPct} % of one core.`)
    for (const rows of profileRows(s.profile)) lines.push('', ...mdTable(rows))
  }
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
  `platform: ${run.platform}`,
  `os: ${run.os}`,
  `cpu: ${run.cpu} (${run.logicalCpus} logical)`,
  `memoryGB: ${run.memoryGB}`,
  `machine: ${run.machine}`,
  ...(wsl ? [`webview2: ${fmt(run.webview2)}`] : [`webkit: ${fmt(run.webkit)}`]),
  `chrome: ${fmt(run.chrome)}`,
  `agents: ${run.agents}`,
  `jobs: ${fmt(run.jobs)}`,
  `idleMinutes: ${run.idleMinutes}`,
  `intervalSeconds: ${run.intervalSeconds}`,
  `deep: ${run.deep}`,
  '---',
]
const body = [
  `# Termote ${run.termote}: RAM and CPU on ${host.title}, ${run.date}`,
  '',
  `Measured with \`make perf\` (docs/performance-measurement.md) against the ${run.server === 'demo' ? 'fixed demo server' : "user's own server"}. ${host.memoryNote}; CPU is a percentage of one logical core, averaged over the idle window.`,
  '',
  ...Object.entries(run.scenarios).map(([n, s]) => `${scenarioMarkdown(n, s)}\n`),
]
const markdown = `${[...front, '', ...body].join('\n').trimEnd()}\n`

// The comparison with the previous run of the same kind
const baselines = new Set()
// The scenario of the earlier run that s compares with: numbers from a run
// whose server restarted, or may have, do not
function baselineOf(n, s) {
  return s.serverRestarted === false ? previousOf(n) : undefined
}
function compareTable() {
  const rows = [['Scenario', 'Total end (MB)', 'Growth (MB/min)', 'CPU avg (%)', 'JS heap end (MB)', 'Fetched (MB)']]
  for (const [n, s] of Object.entries(run.scenarios)) {
    const prev = baselineOf(n, s)
    const p = prev?.scenarios[n]
    if (p) baselines.add(`${prev.date} (${prev.termote}, ${prev.commit})`)
    const cell = (now, before) => (before === undefined ? fmt(now) : `${fmt(now)} (was ${fmt(before)})`)
    rows.push([
      s.serverRestarted ? `${n} (server restarted)` : s.serverRestarted === null ? `${n} (server unknown)` : n,
      cell(s.processes.total.endMB, p?.processes?.total?.endMB),
      cell(s.processes.total.mbPerMin, p?.processes?.total?.mbPerMin),
      cell(s.processes.total.cpuAvg, p?.processes?.total?.cpuAvg),
      cell(s.page.heapMB[1], p?.page?.heapMB?.[1]),
      cell(s.page.fetchMB, p?.page?.fetchMB),
    ])
  }
  return textTable(rows)
}
const table = compareTable()
process.stdout.write(`\n${baselines.size ? `Compared with ${[...baselines].join(', ')}:` : 'No earlier run of this kind to compare with.'}\n${table}\n`)
// Then each scenario's APIs and server functions, against the same run
for (const [n, s] of Object.entries(run.scenarios)) {
  const p = baselineOf(n, s)?.scenarios[n]
  process.stdout.write(`\n${n}, requests while idle:\n${textTable(apiComparison(s.apis, p))}\n`)
  if (s.profile.skipped) process.stdout.write(`\n${n}: no server CPU profile: ${s.profile.skipped}\n`)
  else process.stdout.write(`\n${n}, server CPU over ${s.profile.seconds} s after the idle window:\n${profileComparison(s.profile, p).map(textTable).join('\n\n')}\n`)
}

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
      file = path.join(recordsDir, `${run.date}-${run.termote}-${host.platform}${i > 1 ? `-${i}` : ''}.md`)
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
    const h = fs.existsSync(jsonl) ? parseHistory(fs.readFileSync(jsonl, 'utf8'), path.relative(root, jsonl)) : { lines: [], rewrite: false }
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
