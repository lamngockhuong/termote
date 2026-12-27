// Tests for what `make perf` computes and records, on made-up numbers: the
// cost of each API (scripts/perf/api-cost.mjs), the server's CPU profile
// (server-profile.mjs, with stand-ins for termote and go) and the comparison
// with earlier records, old ones too (history.mjs). Usage: make test-perf
import assert from 'node:assert/strict'
import fs from 'node:fs'
import net from 'node:net'
import os from 'node:os'
import path from 'node:path'
import { test } from 'node:test'
import vm from 'node:vm'
import { ApiLog, fetchCounter, percentile, summarizeApis } from '../scripts/perf/api-cost.mjs'
import { apiComparison, apiRows, comparable, latestValid, mdTable, parseHistory, profileComparison, textTable } from '../scripts/perf/history.mjs'
import { unixHost } from '../scripts/perf/host-unix.mjs'
import { windowsHost } from '../scripts/perf/host-windows.mjs'
import { round, slopePerMin, summarize } from '../scripts/perf/numbers.mjs'
import { drivePage } from '../scripts/perf/page-drive.mjs'
import { watchPower } from '../scripts/perf/power-watch.mjs'
import { kindOf, treeOf } from '../scripts/perf/proc-tree.mjs'
import { removeDir } from '../scripts/perf/remove-dir.mjs'
import { ofServer, parseTop, skipReason, summarizeProfile, takeProfile } from '../scripts/perf/server-profile.mjs'

// --- Per API ---

const entry = (name, end, ms = 10, bytes = 1024) => ({ name, end, ms, bytes })

test('a percentile is one of the numbers', () => {
  const v = Array.from({ length: 20 }, (_, i) => i + 1)
  assert.equal(percentile(v, 50), 10)
  assert.equal(percentile(v, 95), 19)
  assert.equal(percentile([7], 95), 7)
  assert.equal(percentile([1, 9], 50), 1)
})

test('an API is counted per minute, inside the window only', () => {
  const apis = summarizeApis([entry('a', 1000), entry('a', 1001, 10), entry('a', 60_000, 30, 3072), entry('a', 121_000, 20), entry('a', 121_001), entry('b', 5000, 1.26, 0)], 1000, 121_000)
  assert.deepEqual(apis, {
    a: { requests: 3, perMin: 1.5, kbPerMin: 2.5, medianMs: 20, p95Ms: 30 },
    b: { requests: 1, perMin: 0.5, kbPerMin: 0, medianMs: 1.3, p95Ms: 1.3 },
  })
})

// A page with these resource timing entries: [url, end, bytes, ms]
function fakePage() {
  let list = []
  const context = vm.createContext({
    URL,
    performance: {
      timeOrigin: 1_000_000,
      getEntriesByType: () => list,
      clearResourceTimings: () => (list = []),
    },
  })
  context.window = context
  return {
    fetched: (...entries) => list.push(...entries.map(([name, responseEnd, decodedBodySize, duration]) => ({ name, responseEnd, decodedBodySize, duration }))),
    // As over DevTools: a copy, not the page's own object
    read: (seen, until) => JSON.parse(JSON.stringify(vm.runInContext(fetchCounter(seen, until), context))),
  }
}
const origin = 'http://127.0.0.1:7688'

test('the page hands over each API request once, and keeps no more than it has to', () => {
  const page = fakePage()
  const log = new ApiLog()
  page.fetched([`${origin}/api/mux/snapshot`, 10, 100, 5], [`${origin}/assets/index.js`, 11, 900, 5])
  log.add(page.read(log.seen))
  page.fetched([`${origin}/api/mux/panes/%251/files/changes?root=%2Fhome%2Falice%2Facme`, 20, 200, 6])
  const last = page.read(log.seen)
  log.add(last)
  assert.deepEqual(log.entries, [
    { name: 'snapshot', bytes: 100, ms: 5, end: 1_000_010 },
    { name: 'panes/{id}/files/changes', bytes: 200, ms: 6, end: 1_000_020 },
  ])
  assert.equal(last.requests, 3)
  assert.equal(last.bytes, 1200)
  assert.equal(last.apis.length, 1)
})

test('a lost answer loses no request, and counts none twice', () => {
  const page = fakePage()
  const log = new ApiLog()
  page.fetched([`${origin}/api/mux/snapshot`, 10, 1, 1])
  log.add(page.read(log.seen))
  page.fetched([`${origin}/api/mux/system`, 20, 1, 1])
  page.read(log.seen) // Never received
  page.fetched([`${origin}/api/mux/asks`, 30, 1, 1])
  log.add(page.read(log.seen))
  log.add(page.read(log.seen))
  assert.deepEqual(log.entries.map((e) => e.name), ['snapshot', 'system', 'asks'])
})

test('a request that ended after the window is left out', () => {
  const page = fakePage()
  page.fetched([`${origin}/api/mux/snapshot`, 10, 1, 1], [`${origin}/api/mux/system`, 30, 1, 1])
  const r = page.read(0, 1_000_020)
  assert.equal(r.requests, 1)
  assert.equal(r.apis.length, 1)
})

// --- The server's profile ---

const top = `File: termote
Type: cpu
Duration: 30.01s, Total samples = 600ms ( 2.00%)
Showing nodes accounting for 600ms, 100% of 600ms total
      flat  flat%   sum%        cum   cum%
     300ms 50.00% 50.00%      300ms 50.00%  internal/runtime/syscall/linux.Syscall6
     150ms 25.00% 75.00%      150ms 25.00%  main.parseLine (inline)
         0     0% 75.00%      450ms 75.00%  main.(*agentAPI).handlePrompt
         0     0% 75.00%      540ms 90.00%  main.hostGuard.func1
     150ms 25.00%   100%      150ms 25.00%  slices.SortFunc[go.shape.[]string,go.shape.string]
`

test('the functions of a profile, in percent of one core', () => {
  assert.deepEqual(summarizeProfile(parseTop(top), 30), {
    seconds: 30,
    cpuPct: 2,
    self: [
      { name: 'internal/runtime/syscall/linux.Syscall6', cpuPct: 1 },
      { name: 'main.parseLine', cpuPct: 0.5 },
      { name: 'slices.SortFunc[go.shape.[]string,go.shape.string]', cpuPct: 0.5 },
    ],
    // Without hostGuard, which every request goes through
    termote: [
      { name: 'main.(*agentAPI).handlePrompt', cpuPct: 1.5 },
      { name: 'main.parseLine', cpuPct: 0.5 },
    ],
  })
})

test('two instantiations of a generic function are each compared with their own', () => {
  const rows = `
     300ms 66.67% 66.67%      300ms 66.67%  slices.SortFunc[go.shape.[]int]
     150ms 33.33%   100%      150ms 33.33%  slices.SortFunc[go.shape.[]string]
`
  const p = summarizeProfile(parseTop(rows), 30)
  const [self] = profileComparison(p, { profile: p })
  assert.deepEqual(self.slice(2).map((r) => r[1]), ['1 (was 1)', '0.5 (was 0.5)'])
})

test('a row whose percentage has an exponent is read', () => {
  assert.deepEqual(parseTop('      10ms 1e-05%   100%       20ms 2e-05%  main.f'), [{ name: 'main.f', flatMs: 10, cumMs: 20 }])
})

test('a profile of another server than the one measured is not kept', () => {
  const p = { seconds: 30, cpuPct: 1, self: [], termote: [] }
  assert.equal(ofServer(p, 10, 10), p)
  for (const [measured, after] of [[10, 11], [10, undefined], [undefined, undefined]]) {
    assert.match(ofServer(p, measured, after).skipped, /restarted, or may have/)
  }
  const off = { skipped: 'off' }
  assert.equal(ofServer(off, 10, 11), off)
})

test('a record keeps ten functions of each kind', () => {
  const many = Array.from({ length: 30 }, (_, i) => ({ name: `main.f${i}`, flatMs: i, cumMs: i }))
  const p = summarizeProfile(many, 30)
  assert.equal(p.self.length, 10)
  assert.equal(p.termote.length, 10)
  assert.equal(p.self[0].name, 'main.f29')
})

test("why there is no profile never repeats the CLI's text", () => {
  assert.match(skipReason('[ERROR] unknown command: debug'), /update it/)
  assert.match(skipReason('the running server cannot give its profiles; update it: termote update'), /too old/)
  assert.match(skipReason('Termote is not running on port 7680 (or not natively'), /no server answered/)
  assert.match(skipReason('the server did not answer over the local socket'), /did not answer/)
  assert.match(skipReason('the server refused: a CPU profile is already running; wait'), /another CPU profile/)
  assert.equal(skipReason('writing the profile: open /home/alice/x.pprof: denied'), 'termote debug profile failed')
})

// Stand-ins for termote (writes the file --out names, or fails) and go
async function profileWith(cliBody, options = {}, goBody = `cat <<'TOP'\n${top}TOP`) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'termote-perf-test-'))
  const script = (name, body) => {
    const file = path.join(dir, name)
    fs.writeFileSync(file, `#!/bin/sh\n${body}\n`, { mode: 0o700 })
    return file
  }
  try {
    const profile = await takeProfile({ cli: script('termote', cliBody), go: script('go', goBody), dir, seconds: 1, ...options })
    return { profile, left: fs.readdirSync(dir).filter((f) => f.endsWith('.pprof')) }
  } finally {
    fs.rmSync(dir, { recursive: true, force: true })
  }
}
const writes = 'while [ "$1" != --out ]; do shift; done; echo data > "$2"'

test('a profile is read, then removed', async () => {
  const { profile, left } = await profileWith(writes)
  assert.equal(profile.self[0].name, 'internal/runtime/syscall/linux.Syscall6')
  assert.deepEqual(left, [])
})

test('a profile that cannot be taken is a reason, and leaves no file', async () => {
  const cases = [
    [await profileWith(`${writes}; echo "the server sent an empty profile" >&2; exit 1`), /empty profile/],
    [await profileWith(`${writes}; exec sleep 30`, { graceMs: -900 }), /did not answer in time/],
    [await profileWith(`${writes}; exec sleep 30`, { signal: AbortSignal.timeout(100) }), /did not answer in time/],
    [await profileWith(writes, {}, 'exit 1'), /could not read/],
    [await profileWith(writes, {}, 'echo "Duration: 30s, Total samples = 0"'), /used no CPU/],
    [await profileWith(writes, {}, 'echo changed'), /printed no functions/],
    [await profileWith(writes, { cli: '/nonexistent/termote' }), /could not be started/],
  ]
  for (const [{ profile, left }, reason] of cases) {
    assert.match(profile.skipped, reason)
    assert.deepEqual(left, [])
  }
})

// --- Records ---

const kind = { machine: 'm', server: 'demo', deep: false, idleMinutes: 10, intervalSeconds: 10, rounds: 3 }
// As recorded before the APIs and the profile were
const old = { ...kind, date: '2026-01-01', scenarios: { S2: { serverRestarted: false, page: { fetchMB: 1 } } } }
const api = (perMin) => ({ requests: perMin * 10, perMin, kbPerMin: 5, medianMs: 3, p95Ms: 9 })

test('the records of the repository are still read, and compare', () => {
  const file = new URL('../docs/records/perf/results.jsonl', import.meta.url)
  const { records, cut, rewrite } = parseHistory(fs.readFileSync(file, 'utf8'), 'results.jsonl')
  assert.ok(records.length >= 3)
  assert.equal(cut, false)
  assert.equal(rewrite, false)
  const first = records.find((r) => r.scenarios.S2?.serverRestarted === false && !r.scenarios.S2.invalid)
  assert.ok(latestValid(comparable(records, first), 'S2'))
})

test('joined records are split, a cut last one is dropped, a damaged one is an error', () => {
  const a = JSON.stringify(old)
  assert.equal(parseHistory(`${a}${a}\n`, 'f').records.length, 2)
  const cut = parseHistory(`${a}\n${a.slice(0, 40)}`, 'f')
  assert.equal(cut.records.length, 1)
  assert.ok(cut.cut && cut.rewrite)
  assert.throws(() => parseHistory(`${a.slice(0, 40)}\n${a}\n`, 'f'), /f line 1 is not JSON/)
})

test('a run compares with the latest valid one of its kind', () => {
  const runs = [
    old,
    { ...old, date: '2026-01-02' },
    { ...old, date: '2026-01-03', scenarios: { S2: { serverRestarted: true } } },
    { ...old, date: '2026-01-04', scenarios: { S2: { serverRestarted: false, invalid: 'covered' } } },
    { ...old, date: '2026-01-05', server: 'real' },
  ]
  assert.equal(latestValid(comparable(runs, kind), 'S2').date, '2026-01-02')
  assert.equal(latestValid(comparable(runs, kind), 'S4'), undefined)
})

test('APIs against no run, an old record and a new one', () => {
  const now = { snapshot: api(12), asks: api(6) }
  assert.deepEqual(apiComparison(now, undefined)[1], ['snapshot', '12', '5', '3', '9'])
  assert.deepEqual(apiComparison(now, old.scenarios.S2)[1], ['snapshot', '12 (was –)', '5 (was –)', '3 (was –)', '9 (was –)'])
  const rows = apiComparison(now, { apis: { snapshot: api(20), gone: api(2) } })
  assert.deepEqual(rows.slice(1), [
    ['snapshot', '12 (was 20)', '5 (was 5)', '3 (was 3)', '9 (was 9)'],
    ['asks', '6 (was 0)', '5 (was 0)', '3 (was –)', '9 (was –)'],
    ['gone', '0 (was 2)', '0 (was 5)', '– (was 3)', '– (was 9)'],
  ])
})

test('a profile against no run, an old record, a skipped one and a new one', () => {
  const now = summarizeProfile(parseTop(top), 30)
  const total = (before) => profileComparison(now, before)[0][1][1]
  assert.equal(total(undefined), '2')
  assert.equal(total(old.scenarios.S2), '2 (was –)')
  assert.equal(total({ profile: { skipped: 'off' } }), '2 (was –)')
  const [self] = profileComparison(now, { profile: { cpuPct: 3, self: [{ name: 'main.parseLine', cpuPct: 1 }], termote: [] } })
  assert.deepEqual(self.slice(1, 4), [
    ['All of the server', '2 (was 3)'],
    ['internal/runtime/syscall/linux.Syscall6', '1 (was –)'],
    ['main.parseLine', '0.5 (was 1)'],
  ])
})

test("a record's names are code", () => {
  assert.deepEqual(apiRows({ 'panes/{id}/agent/prompt': api(60) })[1], ['`panes/{id}/agent/prompt`', '60', '5', '3', '9'])
})

test('the tables line their columns up', () => {
  const rows = [['API', 'n'], ['snapshot', '12']]
  assert.deepEqual(mdTable(rows), ['| API      |   n |', '| -------- | --: |', '| snapshot |  12 |'])
  assert.equal(textTable(rows), 'API       n\nsnapshot  12')
})

// --- Systems, processes and the app's page on macOS and Linux ---

test('a run compares with runs of the same system only', () => {
  const kind = { machine: 'm', server: 'demo', deep: false, idleMinutes: 10, intervalSeconds: 10, rounds: 3 }
  const runs = [{ ...kind, date: 'old' }, { ...kind, date: 'mac', platform: 'macos' }, { ...kind, date: 'linux', platform: 'linux' }]
  const dates = (platform) => comparable(runs, { ...kind, platform }).map((r) => r.date)
  assert.deepEqual(dates('macos'), ['mac'])
  assert.deepEqual(dates('linux'), ['linux'])
  // A record from before systems were named is from Windows
  assert.deepEqual(dates('windows'), ['old'])
})

const proc = (pid, ppid, start, name, args = [name], responsible = pid) => ({ pid, ppid, start, name, args, responsible })

test("the app's processes, and nobody else's", () => {
  const root = { pid: 10, start: 100 }
  const list = [
    proc(10, 1, 100, 'termote-perf-1'),
    proc(11, 10, 101, 'termote', ['termote', 'desktop-link'], 10),
    // launchd's children on macOS: told apart by who is responsible
    proc(20, 1, 102, 'com.apple.WebKit.WebContent', [], 10),
    proc(21, 1, 102, 'com.apple.WebKit.WebContent', [], 99),
    // From before the app: an older process its PID belonged to had it
    proc(22, 1, 50, 'com.apple.WebKit.GPU', [], 10),
    proc(23, 10, 50, 'bash'),
    proc(99, 1, 60, 'termote-desktop'),
  ]
  assert.deepEqual([...treeOf(list, root).keys()].sort(), [10, 11, 20])
  // The PID given to another process
  assert.equal(treeOf(list, { pid: 10, start: 7 }).size, 0)
  // Ended: what an earlier listing named, only while it is the same process
  const known = new Map([[10, 100], [20, 102], [21, 7]])
  assert.deepEqual([...treeOf(list.slice(1), root, known).keys()], [20])
})

test('the kind of each process', () => {
  const root = { pid: 1 }
  const kind = (name, args) => kindOf(proc(2, 1, 1, name, [name, ...(args ?? [])]), root)
  assert.equal(kindOf(proc(1, 0, 1, 'termote-perf-1'), root), 'app')
  assert.equal(kind('termote', ['desktop-link']), 'desktop-link')
  assert.equal(kind('com.apple.WebKit.WebContent.EnhancedSecurity'), 'webkit web')
  assert.equal(kind('WebKitWebProcess'), 'webkit web')
  assert.equal(kind('WebKitNetworkProcess'), 'webkit network')
  assert.equal(kind('com.apple.WebKit.GPU'), 'webkit gpu')
  assert.equal(kind('Google Chrome Helper (Renderer)', ['--type=renderer', '--lang=en']), 'chrome renderer')
  assert.equal(kind('chrome', ['--type=utility', '--utility-sub-type=network.mojom.NetworkService']), 'chrome network')
  assert.equal(kind('chrome', ['--type=gpu-process']), 'chrome gpu')
  assert.equal(kind('Google Chrome'), 'chrome browser')
  assert.equal(kind('google-chrome-stable'), 'chrome browser')
  assert.equal(kind('chrome_crashpad_handler'), 'chrome crashpad-handler')
  assert.equal(kind('bwrap', ['--args', '42']), 'other (bwrap)')
})

test('a window of samples in numbers', () => {
  const s = (t, mb, cpu) => ({ t, kinds: { app: { count: 1, privateMB: mb, commitMB: 2 * mb, cpuPct: cpu } } })
  // The first sample's CPU is of the time before the window
  const rows = summarize([s(0, 1, 90), s(60_000, 10, 50), s(120_000, 12, 2), s(180_000, 14, 4), s(240_000, 99, 99)], 60_000, 180_000)
  assert.deepEqual(rows.app, { count: 1, startMB: 10, endMB: 14, mbPerMin: 2, commitMB: 28, cpuAvg: 3, cpuPeak: 4 })
  assert.deepEqual(rows.total, rows.app)
  assert.equal(slopePerMin([[0, 1]]), 0)
  assert.equal(round(1.25, 1), 1.3)
})

test("the app's page over its socket", async () => {
  const dir = fs.mkdtempSync('/tmp/termote-perf-test-')
  const socket = path.join(dir, 'd.sock')
  const server = net.createServer((c) => {
    c.on('data', (d) => {
      for (const l of d.toString().trim().split('\n')) {
        const r = JSON.parse(l)
        if (r.expression === 'end') c.end()
        // In two parts, as a long answer comes
        else if (r.expression === 'bad') c.write(`{"id":${r.id},"error":"it threw"}\n`)
        else {
          const a = `${JSON.stringify({ id: r.id, result: r.method === 'eval' ? r.expression : r })}\n`
          c.write(a.slice(0, 5))
          setTimeout(() => c.write(a.slice(5)), 5)
        }
      }
    })
  })
  await new Promise((r) => server.listen(socket, r))
  try {
    const page = await drivePage(socket)
    assert.equal(await page.evaluate('x'), 'x')
    await assert.rejects(page.evaluate('bad'), /it threw/)
    assert.deepEqual(await page.fetches(3), { id: 3, method: 'requests', seen: 3, until: 0 })
    assert.deepEqual(await page.counters(), { heapMB: null, nodes: null, listeners: null })
    // The app ended: no call waits for ever
    await assert.rejects(page.evaluate('end'), /closed its drive/)
    page.close()
    await assert.rejects(page.evaluate('x'), /closed its drive/)
  } finally {
    server.close()
    fs.rmSync(dir, { recursive: true, force: true })
  }
})

// --- What a run launches, stops and removes ---

const alive = (pid) => {
  try {
    process.kill(pid, 0)
    return true
  } catch {
    return false
  }
}
const until = async (what, fn) => {
  // Long: a loaded Mac may take 20 s to let a new script start
  for (let i = 0; i < 600; i++) {
    if (fn()) return
    await new Promise((r) => setTimeout(r, 100))
  }
  assert.fail(`timed out waiting for ${what}`)
}
// A stand-in for Chrome that starts a child, says both PIDs and its
// environment, and ends when told to, as Chrome does
function unixRun(t, root, named = (p) => p) {
  const runDir = fs.mkdtempSync('/tmp/termote-perf-test-')
  const chrome = path.join(runDir, 'chrome-stand-in')
  fs.writeFileSync(chrome, `#!/bin/bash\nsleep 300 &\necho "$$ $!" > '${runDir}/pids'\nenv > '${runDir}/env.part' && mv '${runDir}/env.part' '${runDir}/env'\nwait\n`, { mode: 0o755 })
  const logs = []
  const host = unixHost({ root: root ?? path.join(import.meta.dirname, '..'), opt: { chrome: named(chrome) }, id: 'test', runDir, log: (m) => logs.push(m), fail: (m) => assert.fail(m) })
  const pids = () => (fs.existsSync(`${runDir}/pids`) ? fs.readFileSync(`${runDir}/pids`, 'utf8').trim().split(' ').filter(Boolean).map(Number) : [])
  t.after(() => {
    for (const p of pids()) if (alive(p)) process.kill(p, 'SIGKILL')
    fs.rmSync(runDir, { recursive: true, force: true })
  })
  return { host, runDir, pids }
}

test('a copy starts with a HOME of its own, and stops with its children', async (t) => {
  const { host, runDir, pids } = unixRun(t)
  const root = await host.launchChrome('S4', { port: 1, url: 'about:blank' })
  await until('its PIDs', () => pids().length === 2 && fs.existsSync(`${runDir}/env`))
  assert.equal(root.pid, pids()[0])
  assert.equal(host.hasEnded(root.pid), false)
  const env = fs.readFileSync(`${runDir}/env`, 'utf8')
  assert.match(env, new RegExp(`^HOME=${runDir}/S4$`, 'm'))
  assert.match(env, new RegExp(`^TMPDIR=${runDir}/S4/tmp/$`, 'm'))
  assert.doesNotMatch(env, /^SSH_AUTH_SOCK=/m)
  assert.deepEqual(host.stop(root.pid, root.start), [])
  // A moment later: Node takes note of its child's end only once it is idle
  await until('both to end', () => !pids().some(alive))
  await until('its end to be seen', () => host.hasEnded(root.pid))
})

test("a relative Chrome path is this folder's, not the run's", async (t) => {
  const { host, pids } = unixRun(t, undefined, (p) => path.relative(process.cwd(), p))
  // On Linux it also asks for a desktop session, which CI has none of
  if (process.platform === 'darwin') host.check({ desktopRuns: false, chromeRuns: true })
  const root = await host.launchChrome('S4', { port: 1, url: 'about:blank' })
  await until('its PIDs', () => pids().length === 2)
  assert.deepEqual(host.stop(root.pid, root.start), [])
  await until('both to end', () => !pids().some(alive))
})

test('macOS: a process listing that fails never reads as "all have ended"', { skip: process.platform !== 'darwin' }, async (t) => {
  // The real helper, until the file "broken" is there: listing then fails,
  // once the PIDs file it names is written, or with "empty" finds nothing
  const root = fs.mkdtempSync('/tmp/termote-perf-test-')
  t.after(() => fs.rmSync(root, { recursive: true, force: true }))
  fs.mkdirSync(path.join(root, 'scripts/perf'), { recursive: true })
  const real = path.join(import.meta.dirname, '../scripts/perf/macos-proc.py')
  fs.writeFileSync(path.join(root, 'scripts/perf/macos-proc.py'), `import os, sys, time
broken = "${root}/broken"
if sys.argv[1] == "list" and os.path.exists(broken):
    says = open(broken).read()
    if says == "empty":
        print("[]")
        sys.exit(0)
    while says and not (os.path.exists(says) and os.path.getsize(says)): time.sleep(0.05)
    sys.exit(1)
os.execv("/usr/bin/python3", ["/usr/bin/python3", "${real}"] + sys.argv[1:])\n`)
  const a = unixRun(t, root)
  const launched = await a.host.launchChrome('S4', { port: 1, url: 'about:blank' })
  await until('its PIDs', () => a.pids().length === 2)
  fs.writeFileSync(path.join(root, 'broken'), '')
  assert.throws(() => a.host.stop(launched.pid, launched.start))
  // Nor does one that started meanwhile stay, nor its child
  const b = unixRun(t, root)
  fs.writeFileSync(path.join(root, 'broken'), `${b.runDir}/pids`)
  await assert.rejects(b.host.launchChrome('S4', { port: 1, url: 'about:blank' }))
  assert.equal(b.pids().length, 2)
  await until('the one started meanwhile to end', () => !b.pids().some(alive))
  // Nor one still starting when the run is stopped
  fs.writeFileSync(path.join(root, 'broken'), 'empty')
  const c = unixRun(t, root)
  const pending = assert.rejects(c.host.launchChrome('S4', { port: 1, url: 'about:blank' }), /did not start/)
  await until('its PIDs', () => c.pids().length === 2)
  assert.equal(c.host.stopStarting(), 1)
  await pending
  await until('the one still starting to end', () => !c.pids().some(alive))
  assert.equal(c.host.stopStarting(), 0)
  fs.rmSync(path.join(root, 'broken'))
  assert.deepEqual(a.host.stop(launched.pid, launched.start), [])
  await until('both to end', () => !a.pids().some(alive))
})

test('low power in the middle of a window counts, also when it is over by the end', async () => {
  let now = ''
  const during = watchPower(() => now, 5)
  now = 'the computer runs on its battery'
  await new Promise((r) => setTimeout(r, 50))
  now = ''
  await new Promise((r) => setTimeout(r, 50))
  assert.equal(during(), 'the computer runs on its battery')
  assert.equal(watchPower(() => '', 5)(), '')
})

test('macOS: battery power and Low Power Mode, as pmset says them', { skip: process.platform !== 'darwin' }, (t) => {
  const { host, runDir } = unixRun(t)
  const old = process.env.PATH
  t.after(() => (process.env.PATH = old))
  process.env.PATH = `${runDir}:${old}`
  const power = (mode, source) => {
    fs.writeFileSync(path.join(runDir, 'pmset'), `#!/bin/sh\nif [ "$2" = batt ]; then echo "Now drawing from '${source}'"; else echo ' lowpowermode         ${mode}'; fi\n`, { mode: 0o755 })
    return host.power()
  }
  assert.equal(power(0, 'AC Power'), '')
  assert.equal(power(1, 'AC Power'), 'Low Power Mode is on')
  assert.equal(power(0, 'Battery Power'), 'the computer runs on its battery')
})

test('a folder that cannot be removed is told, not thrown', async (t) => {
  const dir = fs.mkdtempSync('/tmp/termote-perf-test-')
  const real = fs.rmSync
  t.after(() => real(dir, { recursive: true, force: true }))
  t.mock.method(fs, 'rmSync', () => {
    throw new Error('ENOTEMPTY')
  })
  assert.equal(await removeDir(dir, 2, 1), false)
  t.mock.restoreAll()
  assert.equal(await removeDir(dir), true)
  assert.equal(fs.existsSync(dir), false)
})

test('Windows: what sample.ps1 is asked, and how its sampler ends', async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'termote-perf-win-'))
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }))
  const bin = path.join(dir, 'bin')
  const windowsDir = path.join(dir, 'windows')
  const psDir = path.join(windowsDir, 'System32/WindowsPowerShell/v1.0')
  fs.mkdirSync(bin)
  fs.mkdirSync(psDir, { recursive: true })
  const calls = path.join(dir, 'calls')
  const script = (file, body) => fs.writeFileSync(file, `#!/bin/bash\n${body}`, { mode: 0o755 })
  // C:\T is the folder "temp" here
  script(path.join(bin, 'wslinfo'), 'echo mirrored\n')
  script(path.join(bin, 'wslpath'), `case "$1 $2" in
  "-w /") echo '\\\\wsl.localhost\\Ubuntu\\' ;;
  "-w "*) printf '%s\\n' "$2" ;;
  *) p=\${2#C:\\\\T}; printf '%s\\n' "${dir}/temp\${p//\\\\//}" ;;
esac
`)
  script(path.join(psDir, 'powershell.exe'), `printf '%s\\n' "\${*:7}" >> '${calls}'
stop=''
for ((i = 1; i <= $#; i++)); do n=$((i + 1)); [ "\${!i}" = -StopFile ] && stop=\${!n}; done
case $7 in
  info) echo '{"os":"W","cpu":"C","logicalCpus":8,"memoryGB":16,"temp":"C:\\\\T\\\\"}' ;;
  port-owner) echo '{"ours":true}' ;;
  minimize) echo '{"windows":1}' ;;
  stop) echo '{"left":[]}' ;;
  sample)
    echo '{"kinds":{"app":{"count":1,"privateMB":1,"commitMB":2,"cpuPct":3}}}'
    p=\${stop#C:\\\\T}
    while [ ! -e "${dir}/temp\${p//\\\\//}" ]; do sleep 0.1; done ;;
  *) echo '{"pid":5,"start":"77"}' ;;
esac
`)
  const oldPath = process.env.PATH
  process.env.PATH = `${bin}:${oldPath}`
  t.after(() => (process.env.PATH = oldPath))
  const host = windowsHost({ root: '/repo', opt: {}, id: 'ab12', log: () => {}, fail: (m) => assert.fail(m), sleep: (ms) => new Promise((r) => setTimeout(r, ms)), stopped: () => false, windowsDir })
  assert.equal(host.info().os, 'W')
  host.check()
  const exe = path.join(dir, 'app.exe')
  fs.writeFileSync(exe, 'app')
  host.prepare({ desktopRuns: true, desktopExe: exe, cliScript: '/r/cli.sh' })
  const own = path.join(dir, 'temp/termote-perf-ab12')
  assert.equal(fs.readFileSync(path.join(own, 'termote-perf-ab12.exe'), 'utf8'), 'app')
  assert.equal(fs.readFileSync(path.join(own, 'termote.cmd'), 'utf8'), '@"%SystemRoot%\\System32\\wsl.exe" -d Ubuntu --exec /r/cli.sh %*\r\n')
  const launched = await host.launchApp('S1', { port: 9 })
  assert.equal(await host.portOurs(launched, 9), true)
  assert.equal(await host.minimise(launched), true)
  await host.launchChrome('S4', { port: 10, url: 'http://127.0.0.1:1/login' })
  const samples = []
  const sampler = host.startSampler({ launched, chrome: false, serverPid: 0, before: new Set(), intervalSec: 1, durationSec: 60, name: 'S1', onSample: (s) => samples.push(s) })
  await until('a sample', () => samples.length)
  assert.equal(samples[0].kinds.app.privateMB, 1)
  assert.equal(sampler.exit(), undefined)
  await sampler.stop()
  assert.equal(sampler.exit(), 0)
  assert.deepEqual(host.stop(5, '77'), [])
  const w = 'C:\\T\\termote-perf-ab12'
  const lines = fs.readFileSync(calls, 'utf8').trim().split('\n')
  assert.deepEqual(lines, [
    'info',
    `launch-app -Exe ${w}\\termote-perf-ab12.exe -DataDir ${w}\\S1 -Termote ${w}\\termote.cmd -Port 9`,
    'port-owner -RootPid 5 -RootStart 77 -Port 9',
    'minimize -RootPid 5 -RootStart 77',
    `launch-chrome -Exe C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe -DataDir ${w}\\S4 -Port 10 -Url http://127.0.0.1:1/login`,
    `sample -RootPid 5 -RootStart 77 -Kind desktop -IntervalSec 1 -DurationSec 60 -StopFile ${w}\\S1.stop -TreeFile ${w}\\tree-5.json`,
    `stop -RootPid 5 -RootStart 77 -TreeFile ${w}\\tree-5.json`,
  ])
  // Each is a parameter sample.ps1 has
  const ps1 = fs.readFileSync(path.join(import.meta.dirname, '../scripts/perf/sample.ps1'), 'utf8')
  for (const l of lines) for (const [, p] of l.matchAll(/ -([A-Z]\w+) /g)) assert.match(ps1, new RegExp(`\\$${p}\\b`), p)
  await host.removeFiles()
  assert.equal(fs.existsSync(own), false)
})
