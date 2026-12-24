// Tests for what `make perf` computes and records, on made-up numbers: the
// cost of each API (scripts/perf/api-cost.mjs), the server's CPU profile
// (server-profile.mjs, with stand-ins for termote and go) and the comparison
// with earlier records, old ones too (history.mjs). Usage: make test-perf
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { test } from 'node:test'
import vm from 'node:vm'
import { ApiLog, fetchCounter, percentile, summarizeApis } from '../scripts/perf/api-cost.mjs'
import { apiComparison, apiRows, comparable, latestValid, mdTable, parseHistory, profileComparison, textTable } from '../scripts/perf/history.mjs'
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
