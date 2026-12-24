// The functions the server spends its CPU in, from `termote debug profile cpu`
// read with `go tool pprof`. It runs in a window of its own, after the idle
// window has closed, so it is in none of the RAM and CPU numbers. A profile
// that cannot be taken is a reason in the record, never a failed run.
import { execFile, spawn } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'

export const maxProfileSeconds = 300
// How many functions a record keeps, of each kind
const TOP = 10

const round = (v, d = 1) => Math.round(v * 10 ** d) / 10 ** d

// Why there is no profile, by what the CLI wrote to stderr. Only these
// sentences are printed or recorded, never the CLI's own text, which may name
// a path or a port.
const REASONS = [
  [/unknown command/i, 'this Termote has no debug profile command: update it'],
  [/cannot give its profiles/, 'the running server is too old to give one'],
  [/container mode/, 'the server runs in a container'],
  [/is not running on port/, 'no server answered on the local socket'],
  [/did not answer/, 'the server did not answer'],
  [/already running/, 'another CPU profile was running'],
  [/empty profile/, 'the server sent an empty profile'],
]
export function skipReason(stderr) {
  return REASONS.find(([re]) => re.test(stderr))?.[1] ?? 'termote debug profile failed'
}

// Reads `go tool pprof -top -unit=ms`: per function its own time (flat) and
// its time with everything it called (cum), in ms
export function parseTop(text) {
  const out = []
  for (const l of text.split('\n')) {
    // A tiny percentage has an exponent (1e-05%)
    const m = l.match(/^\s*(-?[\d.]+)(?:ms)?\s+\S+%\s+\S+%\s+(-?[\d.]+)(?:ms)?\s+\S+%\s+(.+?)\s*$/)
    if (!m) continue
    // Without pprof's own remark. A generic function keeps its type arguments:
    // two of its instantiations are two rows, compared by name
    const name = m[3].replace(/ \((?:partial-)?inline\)$/, '')
    out.push({ name, flatMs: Number(m[1]), cumMs: Number(m[2]) })
  }
  return out
}

// The layers every request goes through (server/serve.go): with what they call
// they hold nearly all of the server's time, and say nothing about which
// request took it. One missing here only takes up a row.
const WRAPPERS = /^main\.(basicAuth|bridgeAuth|hostGuard|isolationHeaders|newBasicAuth|noCacheMiddleware|readDeadline|securityHeaders|serveAs|writeGuard)(\.func\d+)*$/

// The record of a profile of seconds: percent of one logical core, as the CPU
// columns are. self: the functions that ran the most themselves, of any
// package. termote: Termote's own functions with what they called, without the
// layers around every request.
export function summarizeProfile(functions, seconds) {
  const pct = (ms) => round((ms / (seconds * 1000)) * 100, 2)
  const top = (list, key) =>
    list
      .filter((f) => f[key] > 0)
      .sort((a, b) => b[key] - a[key] || (a.name < b.name ? -1 : 1))
      .slice(0, TOP)
      .map((f) => ({ name: f.name, cpuPct: pct(f[key]) }))
  return {
    seconds,
    cpuPct: pct(functions.reduce((a, f) => a + f.flatMs, 0)),
    self: top(functions, 'flatMs'),
    termote: top(functions.filter((f) => f.name.startsWith('main.') && !WRAPPERS.test(f.name)), 'cumMs'),
  }
}

// Runs a program to its end: its exit code (null when it was killed, -1 when it
// never started) and stderr
function run(cmd, args, options) {
  return new Promise((done) => {
    let stderr = ''
    const child = spawn(cmd, args, { ...options, stdio: ['ignore', 'ignore', 'pipe'] })
    child.stderr.on('data', (d) => {
      if (stderr.length < 65_536) stderr += d
    })
    child.on('error', (e) => done({ code: e.name === 'AbortError' ? null : -1, stderr }))
    child.on('close', (code) => done({ code, stderr }))
  })
}

// The profile, if it is the one of the server the scenario measured: the
// termote command asks whichever server holds the socket at that moment, so
// the PID read before the scenario must still be the one after the profile.
export function ofServer(profile, measuredPid, pidAfter) {
  if (profile.skipped || (Number.isInteger(measuredPid) && pidAfter === measuredPid)) return profile
  return { skipped: 'the server restarted, or may have, before the profile was done' }
}

// Profiles the server that cli (the termote command) reaches for seconds and
// returns summarizeProfile's record, or { skipped: reason }. The profile is
// written in dir, a folder of the run's own outside the repository, readable by
// the user only (termote makes it 0600), and removed as soon as it was read.
// signal ends it early.
export async function takeProfile({ cli, dir, seconds, signal, go = 'go', graceMs = 45_000 }) {
  const file = path.join(dir, 'server-cpu.pprof')
  try {
    const { code, stderr } = await run(cli, ['debug', 'profile', 'cpu', '--seconds', String(seconds), '--out', file], {
      signal,
      timeout: seconds * 1000 + graceMs,
    })
    if (code === null) return { skipped: 'the server did not answer in time' }
    if (code < 0) return { skipped: 'the termote command could not be started' }
    if (code !== 0) return { skipped: skipReason(stderr) }
    // From the file alone: no source looked up, nothing fetched, and no
    // toolchain downloaded for a go.mod of the current folder
    const text = await new Promise((ok, ko) =>
      execFile(
        go,
        ['tool', 'pprof', '-top', '-unit=ms', '-nodecount=0', '-nodefraction=0', '-symbolize=none', file],
        { cwd: dir, env: { ...process.env, GOTOOLCHAIN: 'local', PPROF_TMPDIR: dir }, signal, timeout: 120_000, maxBuffer: 16 * 1024 * 1024 },
        (e, out) => (e ? ko(e) : ok(out)),
      ),
    )
    const functions = parseTop(text)
    if (!functions.length) return { skipped: /Total samples = 0/.test(text) ? 'the server used no CPU while it was profiled' : 'go tool pprof printed no functions' }
    return summarizeProfile(functions, seconds)
  } catch {
    return { skipped: 'go tool pprof could not read the profile (Go is needed)' }
  } finally {
    fs.rmSync(file, { force: true })
  }
}
