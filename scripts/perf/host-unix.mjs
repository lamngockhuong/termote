// macOS and Linux for measure.mjs (host-windows.mjs has the same calls): the
// copies it launches run natively, with a HOME of their own, the app's page is
// driven over a socket (page-drive.mjs), and every process, the server too, is
// sampled here: from /proc on Linux, through macos-proc.py on macOS.
import { execFile, execFileSync, spawn } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { promisify } from 'node:util'
import { round } from './numbers.mjs'
import { drivePage } from './page-drive.mjs'
import { isTermoteServe, listProcesses, procSample } from './proc-linux.mjs'
import { kindOf, treeOf } from './proc-tree.mjs'
import { removeDir } from './remove-dir.mjs'

const mac = process.platform === 'darwin'
const python = '/usr/bin/python3'
const quote = (v) => `'${v.replaceAll("'", `'\\''`)}'`
const execFileAsync = promisify(execFile)
function output(cmd, args) {
  try {
    return execFileSync(cmd, args, { stdio: ['ignore', 'pipe', 'ignore'], maxBuffer: 1 << 26 }).toString()
  } catch {
    return ''
  }
}
const pause = (ms) => Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms)

export function unixHost({ root, opt, id, runDir, log, fail }) {
  const helper = path.join(root, 'scripts/perf/macos-proc.py')
  const list = async () => (mac ? JSON.parse((await execFileAsync(python, [helper, 'list'], { maxBuffer: 1 << 26 })).stdout) : listProcesses())
  // Throws when the listing fails: read as empty, it would say that every
  // process has ended
  const listNow = () => (mac ? JSON.parse(execFileSync(python, [helper, 'list'], { stdio: ['ignore', 'pipe', 'ignore'], maxBuffer: 1 << 26 }).toString()) : listProcesses())
  // The processes seen so far under each root launched (pid -> start): what
  // stop looks for once that root has ended
  const trees = new Map()
  const remember = (pid, tree) => trees.set(pid, new Map([...(trees.get(pid) ?? []), ...[...tree.values()].map((p) => [p.pid, p.start])]))
  // The roots launched, by scenario
  const roots = new Map()
  // Launched, and not known by a root yet
  const starting = new Set()
  // The roots launched that have ended
  const exited = new Set()
  const app = path.join(runDir, `termote-perf-${id}`)
  const socketOf = (name) => path.join(runDir, `${name}.sock`)

  // What a copy starts with: a HOME of its own and, on Linux, what a program
  // needs to reach the desktop; nothing else of this shell
  function environment(dataDir) {
    const vars = { HOME: dataDir, PATH: '/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin', LANG: process.env.LANG || 'en_US.UTF-8' }
    // What a copy leaves in its temporary folder (Chrome its socket) goes with
    // the run's
    const tmp = path.join(dataDir, 'tmp')
    fs.mkdirSync(tmp, { recursive: true, mode: 0o700 })
    vars.TMPDIR = `${tmp}/`
    if (mac) return Object.assign(vars, { CFFIXED_USER_HOME: dataDir })
    for (const k of ['DISPLAY', 'WAYLAND_DISPLAY', 'XDG_RUNTIME_DIR', 'XDG_SESSION_TYPE', 'XDG_CURRENT_DESKTOP', 'XDG_DATA_DIRS', 'DBUS_SESSION_BUS_ADDRESS', 'GDK_BACKEND']) {
      if (process.env[k]) vars[k] = process.env[k]
    }
    vars.XAUTHORITY = process.env.XAUTHORITY || path.join(os.homedir(), '.Xauthority')
    for (const k of ['CONFIG', 'DATA', 'CACHE', 'STATE']) vars[`XDG_${k}_HOME`] = path.join(dataDir, k.toLowerCase())
    return vars
  }
  // Each launched program leads a process group: its children go with it
  const killGroup = (child) => {
    try {
      process.kill(-child.pid, 'SIGKILL')
    } catch {}
  }
  async function launch(name, exe, args, vars) {
    const [cmd, argv] = mac ? [python, [helper, 'exec', exe, ...args]] : [exe, args]
    // A session of its own: Ctrl+C reaches this script only, which stops it
    const child = spawn(cmd, argv, { env: vars, detached: true, stdio: 'ignore', cwd: runDir })
    let gone = false
    child.on('error', () => (gone = true))
    child.on('exit', () => {
      gone = true
      exited.add(child.pid)
    })
    child.unref()
    if (!child.pid) throw new Error(`${path.basename(exe)} did not start`)
    starting.add(child)
    try {
      return await started(name, exe, child, () => gone)
    } catch (e) {
      // Nobody knows this process yet: it would outlive the run
      killGroup(child)
      throw e
    } finally {
      starting.delete(child)
    }
  }
  async function started(name, exe, child, gone) {
    // A loaded Mac may take 20 s to let a program it never ran start
    const end = Date.now() + 60_000
    while (Date.now() < end && !gone()) {
      const all = await list()
      const p = all.find((x) => x.pid === child.pid)
      // On macOS once the helper has become the program
      if (p && (!mac || !/^python/i.test(p.name))) {
        const root = { pid: p.pid, start: p.start }
        roots.set(name, root)
        remember(root.pid, treeOf(all, root))
        return root
      }
      await new Promise((r) => setTimeout(r, 250))
    }
    throw new Error(`${path.basename(exe)} did not start`)
  }
  // Absolute: it starts in the run's folder, not in this one
  function chromePath() {
    if (opt.chrome) return path.resolve(opt.chrome)
    if (mac) return '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
    for (const n of ['google-chrome-stable', 'google-chrome', 'chromium', 'chromium-browser']) {
      for (const d of (process.env.PATH || '').split(':')) if (fs.existsSync(path.join(d, n))) return path.resolve(d, n)
    }
    return ''
  }

  return {
    platform: mac ? 'macos' : 'linux',
    title: mac ? 'macOS' : 'Linux',
    client: 'webkit',
    desktopExe: path.join(root, 'desktop/termote-desktop'),
    // What the two memory columns of a record are here
    memoryNote: mac ? "Private is the physical footprint (Activity Monitor's Memory column) and Commit the resident size" : 'Private is Private_Clean + Private_Dirty and Commit the Rss',
    // Where the user stops a process that would not stop
    taskManager: mac ? 'Activity Monitor' : 'the system monitor',
    isTermoteServe: (pid) => (mac ? listNow().some((p) => p.pid === pid && p.name.startsWith('termote') && p.args.includes('serve')) : isTermoteServe(pid)),

    info() {
      const cpus = os.cpus()
      // Linux on ARM names no model
      const model = cpus[0]?.model.trim()
      const cpu = !model || model === 'unknown' ? os.arch() : model
      const osName = mac ? `macOS ${output('sw_vers', ['-productVersion']).trim()}` : fs.readFileSync('/etc/os-release', 'utf8').match(/^PRETTY_NAME="?([^"\n]*)/m)?.[1] || 'Linux'
      return { os: osName, cpu, logicalCpus: cpus.length, memoryGB: round(os.totalmem() / 2 ** 30) }
    },
    // Why this computer's numbers would not compare now, '' when they would
    power() {
      if (mac) {
        if (/^\s*lowpowermode\s+1/m.test(output('pmset', ['-g']))) return 'Low Power Mode is on'
        return /Battery Power/.test(output('pmset', ['-g', 'batt'])) ? 'the computer runs on its battery' : ''
      }
      const dir = '/sys/class/power_supply'
      const read = (d, f) => {
        try {
          return fs.readFileSync(path.join(dir, d, f), 'utf8').trim()
        } catch {
          return ''
        }
      }
      const supplies = fs.existsSync(dir) ? fs.readdirSync(dir) : []
      const mains = supplies.filter((d) => read(d, 'type') === 'Mains')
      // Charging over USB-C may show no Mains supply. A mouse's or a headset's
      // battery (scope Device) says nothing of the computer
      const draining = supplies.some((d) => read(d, 'type') === 'Battery' && read(d, 'scope') !== 'Device' && read(d, 'status') === 'Discharging')
      return draining || (mains.length && mains.every((d) => read(d, 'online') === '0')) ? 'the computer runs on its battery' : ''
    },
    check({ desktopRuns, chromeRuns }) {
      if (desktopRuns && opt.deep) fail('--deep reads Chromium only: with it, run --scenarios S4')
      if (chromeRuns && !fs.existsSync(chromePath())) fail('no Chrome or Chromium found: name one with --chrome')
      if (!mac && !process.env.DISPLAY && !process.env.WAYLAND_DISPLAY) fail('no desktop session here (DISPLAY and WAYLAND_DISPLAY are unset)')
    },
    prepare({ desktopRuns, desktopExe }) {
      // A file name of this run's own: WebKit keeps its data under it
      if (desktopRuns) fs.copyFileSync(desktopExe, app)
      // The display stays on while this script runs: a locked screen shows
      // no window
      if (mac) {
        const awake = spawn('caffeinate', ['-di', '-w', String(process.pid)], { stdio: 'ignore' })
        awake.on('error', () => {})
        awake.unref()
      }
    },
    // Your own Termote, for --real: the copy that runs this has another HOME,
    // so yours comes back first
    realCli() {
      const xdg = ['XDG_CONFIG_HOME', 'XDG_DATA_HOME', 'XDG_STATE_HOME', 'XDG_CACHE_HOME', 'XDG_RUNTIME_DIR'].map((k) => (process.env[k] ? `export ${k}=${quote(process.env[k])}` : `unset ${k}`))
      return `unset CFFIXED_USER_HOME
export HOME=${quote(os.homedir())} PATH=${quote(process.env.PATH || '/usr/bin:/bin')}
${xdg.join('\n')}
c=termote
if ! command -v termote >/dev/null 2>&1; then
  f=\${XDG_DATA_HOME:-$HOME/.local/share}/termote/current/bin/termote
  [ -x "$f" ] && c=$f
fi
exec "$c" "$@"
`
    },
    launchApp(name, { cliScript }) {
      const dataDir = path.join(runDir, name)
      const vars = environment(dataDir)
      const config = path.join(mac ? path.join(dataDir, 'Library/Application Support') : vars.XDG_CONFIG_HOME, 'termote-desktop')
      fs.mkdirSync(config, { recursive: true, mode: 0o700 })
      fs.writeFileSync(path.join(config, 'settings.json'), '{"target":"local"}', { mode: 0o600 })
      return launch(name, app, [], Object.assign(vars, { TERMOTE_DESKTOP_TERMOTE: cliScript, TERMOTE_DESKTOP_DRIVE_SOCKET: socketOf(name) }))
    },
    launchChrome(name, { port, url }) {
      const dataDir = path.join(runDir, name)
      const profile = path.join(dataDir, 'profile')
      fs.mkdirSync(profile, { recursive: true, mode: 0o700 })
      const args = [
        `--user-data-dir=${profile}`,
        `--remote-debugging-port=${port}`,
        '--remote-debugging-address=127.0.0.1',
        '--no-first-run',
        '--no-default-browser-check',
        '--disable-sync',
        '--disable-extensions',
        '--disable-background-networking',
        // Nothing of this profile goes in the login keychain or keyring
        '--use-mock-keychain',
        '--password-store=basic',
        // A window other windows cover is still drawn, as on Windows
        '--disable-backgrounding-occluded-windows',
        '--new-window',
        url,
      ]
      return launch(name, chromePath(), args, environment(dataDir))
    },
    // Ends what was launched and is not known by a root yet; how many
    stopStarting() {
      for (const child of starting) killGroup(child)
      return starting.size
    },
    hasEnded: (pid) => exited.has(pid),
    async openApp(name) {
      const root = roots.get(name)
      remember(root.pid, treeOf(await list(), root))
      const page = await drivePage(socketOf(name))
      return { page, browserVersion: await page.version() }
    },
    async portOurs(launched, port) {
      const found = mac ? output('lsof', ['-nP', `-iTCP:${port}`, '-sTCP:LISTEN', '-t']).split('\n') : [...output('ss', ['-Hltnp', `sport = :${port}`]).matchAll(/pid=(\d+)/g)].map((m) => m[1])
      const pids = found.filter(Boolean).map(Number)
      const tree = treeOf(await list(), launched)
      remember(launched.pid, tree)
      return pids.length > 0 && pids.every((p) => tree.has(p))
    },
    minimise: (_launched, page) => page.minimise(),
    linksBefore: () => undefined,

    // Samples every interval until stopped; exit() is undefined while it runs
    startSampler({ launched, chrome, serverPid, intervalSec, onSample }) {
      const pageKind = chrome ? 'chrome renderer' : 'webkit web'
      let exit
      let stopping = false
      let wake
      const wait = (ms) =>
        new Promise((r) => {
          const timer = setTimeout(r, ms)
          wake = () => {
            clearTimeout(timer)
            r()
          }
        })
      let last = new Map()
      let lastAt = 0
      async function sample() {
        const all = await list()
        const tree = treeOf(all, launched)
        if (!tree.has(launched.pid)) throw new Error('the program it launched has ended')
        remember(launched.pid, tree)
        const members = [...tree.values()].map((p) => [kindOf(p, launched), p])
        const server = all.find((p) => p.pid === serverPid && p.args.includes('serve'))
        if (server) members.push(['server', server])
        const now = Date.now()
        const secs = (now - lastAt) / 1000
        const kinds = {}
        const next = new Map()
        for (const [kind, p] of members) {
          // null: it ended since the listing, or it cannot be read
          const s = mac ? { cpu: p.cpu, privateMB: p.private / 2 ** 20, rssMB: p.rss / 2 ** 20 } : procSample(p.pid)
          if (!s) continue
          const row = (kinds[kind] ??= { count: 0, privateMB: 0, commitMB: 0, cpuPct: 0 })
          row.count++
          row.privateMB += s.privateMB
          row.commitMB += s.rssMB
          const key = `${p.pid}:${p.start}`
          if (last.has(key)) row.cpuPct += Math.max(0, ((s.cpu - last.get(key)) / secs) * 100)
          next.set(key, s.cpu)
        }
        // A record without the page's own process would be a wrong one
        if (!kinds[pageKind]) throw new Error("the page's process was not found, or cannot be read")
        for (const r of Object.values(kinds)) {
          r.privateMB = round(r.privateMB)
          r.commitMB = round(r.commitMB)
          r.cpuPct = round(r.cpuPct, 2)
        }
        if (lastAt) onSample({ t: now, kinds })
        last = next
        lastAt = now
      }
      const run = async () => {
        try {
          while (!stopping) {
            const tick = Date.now()
            await sample()
            await wait(Math.max(100, intervalSec * 1000 - (Date.now() - tick)))
          }
          exit = 0
        } catch (e) {
          log(`sampler: ${e.message}`)
          exit = 1
        }
      }
      const done = run()
      return {
        exit: () => exit,
        async stop() {
          stopping = true
          wake?.()
          await done
        },
      }
    },
    // Asks the root to end, then ends what is left of its tree; those that
    // stay are returned, each as a root of its own
    stop(pid, start) {
      let known = trees.get(pid) ?? new Map()
      const left = () => {
        const tree = [...treeOf(listNow(), { pid, start }, known).values()]
        known = new Map([...known, ...tree.map((p) => [p.pid, p.start])])
        return tree
      }
      const waitGone = () => {
        let tree = left()
        for (let i = 0; i < 20 && tree.length; i++) {
          pause(250)
          tree = left()
        }
        return tree
      }
      const signal = (p, sig) => {
        try {
          process.kill(p.pid, sig)
        } catch {}
      }
      const self = left().find((p) => p.pid === pid)
      if (self) signal(self, 'SIGTERM')
      for (const p of waitGone()) signal(p, 'SIGKILL')
      const stay = waitGone()
      trees.delete(pid)
      return stay.map((p) => ({ pid: p.pid, start: p.start }))
    },
    // The run's own folder, which measure.mjs removes, holds everything but
    // the empty folders macOS keeps for the app's copy in your temporary and
    // cache folders, named after it
    async removeFiles() {
      if (!mac) return
      const own = path.basename(app)
      for (const key of ['DARWIN_USER_TEMP_DIR', 'DARWIN_USER_CACHE_DIR']) {
        const dir = output('getconf', [key]).trim()
        if (!dir) continue
        for (const f of fs.readdirSync(dir)) {
          if ((f === own || f.endsWith(`+${own}`)) && !(await removeDir(path.join(dir, f)))) log(`could not remove ${path.join(dir, f)}`)
        }
      }
    },
  }
}
