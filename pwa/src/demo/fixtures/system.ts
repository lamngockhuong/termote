// The machine the demo pretends to run on (GET /api/mux/system): a laptop
// with a little load, its history drawn from a slow wave so the sparklines
// move.
import type { HostStats } from '../../hooks/use-mux-api'

const GiB = 1024 ** 3
const STEP_MS = 5000
const POINTS = 180

const cpuAt = (t: number) => Math.round(28 + 14 * Math.sin(t / 90_000))
const memAt = (t: number) =>
  Math.round((52 + 4 * Math.sin(t / 400_000)) * 10) / 10

export function demoHostStats(now: number): HostStats {
  const last = now - (now % STEP_MS)
  const history = Array.from({ length: POINTS }, (_, i) => {
    const t = last - (POINTS - 1 - i) * STEP_MS
    return { t: new Date(t).toISOString(), cpu: cpuAt(t), mem: memAt(t) }
  })
  const total = 16 * GiB
  const mem = memAt(last)
  return {
    scope: 'host',
    cpu: { percent: cpuAt(last), count: 8 },
    load: [1.42, 1.18, 0.97],
    memory: {
      total,
      used: Math.round((total * mem) / 100),
      percent: mem,
      approx: false,
    },
    swap: { total: 2 * GiB, used: 0, percent: 0, approx: false },
    disks: [
      // i18n-ignore: the server's disk label
      { label: 'home', total: 512 * GiB, free: 301 * GiB, percent: 41.2 },
    ],
    battery: { percent: 86, charging: false, plugged: false, minutesLeft: 312 },
    sampledAt: new Date(last).toISOString(),
    history,
  }
}

// GET /api/mux/gate/slots: the demo runs no commands, so there is no number to
// change
export const demoGateSlots = () => ({
  slots: 2,
  default: 2,
  custom: false,
  max: 16,
  canChange: false,
  advice: null,
})

// GET /api/mux/gate: two slots, one command on, one held up by the disk now
// and then
export function demoGate(now: number) {
  const seconds = Math.floor(now / 1000) % 240
  const held = seconds < 60
  return {
    verdict: held ? 'hold' : 'go',
    measuring: false,
    reasons: held ? [{ kind: 'disk', level: 'hold', value: 96 }] : [],
    cpu: cpuAt(now),
    memory: memAt(now),
    disks: [
      {
        name: 'nvme0n1',
        busy: held ? 96 : 31,
        latencyMs: 2,
        readBps: 18 * 1024 ** 2,
        writeBps: 42 * 1024 ** 2,
      },
    ],
    psi: { cpu: 1, memory: 0, io: held ? 22 : 3 },
    missing: {},
    volumes: [
      // i18n-ignore: the server's volume label
      { label: 'home', total: 512 * GiB, free: 301 * GiB, counts: true },
    ],
    slots: { limit: 2, used: held ? 1 : 2 },
    running: held ? 1 : 2,
    waiting: held ? 1 : 0,
    commands: [
      {
        // i18n-ignore: a command's name, as the server gives it
        name: 'go test',
        state: 'running',
        seconds: 200 + seconds,
        worktree: 'api-server',
        agent: 'claude',
      },
      {
        // i18n-ignore: as above
        name: 'pnpm build',
        state: held ? 'waiting-load' : 'running',
        reason: held ? 'disk' : undefined,
        seconds: held ? seconds : seconds - 60,
        worktree: 'web-app',
        agent: 'codex',
      },
    ],
    programs: [
      {
        name: 'go',
        readBps: 11 * 1024 ** 2,
        writeBps: 38 * 1024 ** 2,
        worktree: 'api-server',
        agent: 'claude',
      },
    ],
    ioCounts: 'disk',
  }
}
