// Windows for measure.mjs, which then runs in WSL: the copies it launches are
// Windows programs, started, minimized, sampled and stopped by sample.ps1
// through powershell.exe; the server and its desktop-link run in WSL and are
// sampled from /proc. host-unix.mjs has the same calls.
import { execFileSync, spawn } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { isTermoteServe, linkPids, WslSampler } from './proc-linux.mjs'

const powershell = '/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe'

export function windowsHost({ root, opt, id, log, fail, sleep, stopped }) {
  if (!fs.existsSync(powershell)) fail('powershell.exe was not found: on Windows, run this from WSL')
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
  // What this run's cli.sh exports, which its desktop-link inherits: another
  // run's link (the demo's binary is the checkout's, shared) or your own
  // app's has another one or none
  const runMarker = `PERF_RUN=${id}`
  const appExe = `termote-perf-${id}.exe`
  // Set by info and check
  let winDir
  let winDirWsl
  let distro
  const rootArgs = (l) => ({ RootPid: l.pid, RootStart: l.start })
  // Where the sampler keeps the tree it last listed under a root: stop finds
  // that root's surviving children there once it has ended
  const treeFile = (pid) => `${winDir}\\tree-${pid}.json`

  return {
    platform: 'windows',
    title: 'Windows',
    client: 'webview2',
    desktopExe: path.join(root, 'desktop/termote-desktop.exe'),
    memoryNote: "Private is the private working set (Task Manager's Memory column; Private_Clean + Private_Dirty for processes in WSL, whose Commit is their Rss)",
    taskManager: 'Task Manager',
    isTermoteServe,

    info() {
      const info = ps('info')
      // The app's copy, its data and Chrome's profile go in your own temporary
      // folder on Windows, which other users of the machine cannot read
      winDir = `${info.temp.replace(/\\+$/, '')}\\termote-perf-${id}`
      winDirWsl = execFileSync('wslpath', ['-u', winDir]).toString().trim()
      return { os: info.os, cpu: info.cpu, logicalCpus: info.logicalCpus, memoryGB: info.memoryGB }
    },
    power: () => '',
    check() {
      // DevTools listens on Windows' loopback, which WSL reaches as its own
      // 127.0.0.1 only with mirrored networking (NAT, WSL 2's default, does not
      // forward that way)
      let mode = ''
      try {
        mode = execFileSync('wslinfo', ['--networking-mode'], { stdio: ['ignore', 'pipe', 'ignore'] }).toString().trim()
      } catch {}
      if (!mode) log('cannot tell WSL networking mode (wslinfo): DevTools on Windows needs networkingMode=mirrored')
      else if (mode !== 'mirrored') fail(`WSL networking is ${mode}: set networkingMode=mirrored in %UserProfile%\\.wslconfig, then wsl --shutdown`)
      distro = execFileSync('wslpath', ['-w', '/'])
        .toString()
        .trim()
        .match(/^\\\\wsl(?:\.localhost|\$)\\([^\\]+)/i)?.[1]
      if (!distro) fail('cannot tell the WSL distro')
    },
    prepare({ desktopRuns, desktopExe, cliScript }) {
      fs.mkdirSync(winDirWsl, { recursive: true })
      // A file name of this run's own: a copy of the same name (another run's,
      // or your own app) would hand its window to the first one's WebView2
      if (desktopRuns) fs.copyFileSync(desktopExe, path.join(winDirWsl, appExe))
      fs.writeFileSync(path.join(winDirWsl, 'termote.cmd'), `@"%SystemRoot%\\System32\\wsl.exe" -d ${distro} --exec ${cliScript} %*\r\n`)
    },
    // Your own Termote, for --real: the distro's, as the app's WSL target
    // runs it (/bin/sh -l)
    realCli: () => `exec /bin/sh -lc 'c=termote
if ! command -v termote >/dev/null 2>&1; then
  f=\${XDG_DATA_HOME:-$HOME/.local/share}/termote/current/bin/termote
  [ -x "$f" ] && c=$f
fi
exec "$c" "$@"' termote "$@"
`,
    launchApp: async (name, { port }) => ps('launch-app', { Exe: `${winDir}\\${appExe}`, DataDir: `${winDir}\\${name}`, Termote: `${winDir}\\termote.cmd`, Port: port }),
    launchChrome: async (name, { port, url }) => ps('launch-chrome', { Exe: opt.chrome ?? 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe', DataDir: `${winDir}\\${name}`, Port: port, Url: url }),
    portOurs: async (launched, port) => ps('port-owner', { ...rootArgs(launched), Port: port }).ours,
    minimise: async (launched) => ps('minimize', rootArgs(launched)).windows > 0,
    // The desktop-link processes that ran before the copy was launched
    linksBefore: () => new Set(linkPids()),

    // Samples: Windows from sample.ps1, WSL from /proc, both stamped when the
    // Windows line arrives (one clock for the window)
    startSampler({ launched, chrome, serverPid, before, intervalSec, durationSec, name, onSample }) {
      const wsl = new WslSampler(serverPid, before, runMarker)
      const sampler = spawn(
        powershell,
        psArgs('sample', { ...rootArgs(launched), Kind: chrome ? 'chrome' : 'desktop', IntervalSec: intervalSec, DurationSec: durationSec, StopFile: `${winDir}\\${name}.stop`, TreeFile: treeFile(launched.pid) }),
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
          onSample({ t: w.t, kinds: { ...s.kinds, ...w.kinds } })
        }
      })
      // Its exit code; -1 when it could not start (an error event, which
      // would otherwise end Node without this scenario's cleanup)
      let exit
      const done = new Promise((r) => {
        sampler.on('close', (code) => r((exit ??= code ?? -1)))
        sampler.on('error', () => r((exit ??= -1)))
      })
      return {
        exit: () => exit,
        // On a failure too: the stop file ends it at its next sample (it does
        // not look during its sleep), waited for one interval at most.
        // A signal ends the wait (the device is revoked next); a stop file
        // that cannot be written, or no exit in time, kills it instead
        async stop() {
          if (exit !== undefined) return
          try {
            fs.writeFileSync(`${winDirWsl}/${name}.stop`, '')
          } catch {
            sampler.kill()
          }
          const end = Date.now() + intervalSec * 1000 + 5000
          while (exit === undefined && Date.now() < end && !stopped()) await sleep(500)
          if (exit === undefined) {
            sampler.kill()
            await Promise.race([done, sleep(5000)])
          }
        },
      }
    },
    stop: (pid, start) => ps('stop', { RootPid: pid, RootStart: start, TreeFile: treeFile(pid) }).left,
    async removeFiles() {
      // WebView2 lets go of its folder a moment after its process ends
      for (let i = 0; i < 15 && fs.existsSync(winDirWsl); i++) {
        try {
          fs.rmSync(winDirWsl, { recursive: true, force: true })
        } catch {
          await sleep(1000)
        }
      }
      if (fs.existsSync(winDirWsl)) log(`could not remove ${winDir}: remove it once nothing uses it`)
    },
  }
}
