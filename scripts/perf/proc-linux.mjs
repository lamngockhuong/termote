// Processes of this Linux (WSL's too), from /proc.
import fs from 'node:fs'
import path from 'node:path'
import { round } from './numbers.mjs'

const clockTicks = 100
export function procSample(pid) {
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
export function isTermoteServe(pid) {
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
export function linkPids(exe, marker) {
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
export class WslSampler {
  constructor(serverPid, before, marker) {
    this.marker = marker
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
    if (this.exe) for (const pid of linkPids(this.exe, this.marker)) if (!this.before.has(pid)) add('desktop-link (WSL)', pid)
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

// Every process of yours, as proc-tree.mjs reads them
export function listProcesses() {
  const out = []
  for (const d of fs.readdirSync('/proc')) {
    if (!/^\d+$/.test(d)) continue
    try {
      const stat = fs.readFileSync(`/proc/${d}/stat`, 'utf8')
      const f = stat.slice(stat.lastIndexOf(')') + 2).split(' ')
      // A zombie has ended: only its parent has not looked yet
      if (f[0] === 'Z') continue
      const raw = fs.readFileSync(`/proc/${d}/cmdline`, 'utf8').split('\0').filter(Boolean)
      // Chrome rewrites its children's arguments as one, joined by spaces
      const args = raw.length === 1 ? raw[0].split(/\s+(?=--)/) : raw
      out.push({ pid: Number(d), ppid: Number(f[1]), start: Number(f[19]), name: path.basename(args[0] ?? stat.slice(stat.indexOf('(') + 1, stat.lastIndexOf(')'))), args })
    } catch {}
  }
  return out
}
