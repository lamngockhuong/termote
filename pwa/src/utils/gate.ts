// The answer of GET /api/mux/gate: how loaded a machine is, and the heavy
// commands `termote gate` runs and keeps waiting there. It may come from
// another machine, so its shape, lengths and words are checked here; names
// are shown through visibleUnsafe.

export type GateVerdict = 'go' | 'throttle' | 'clean' | 'hold' | 'unknown'

export interface GateDisk {
  // Full access only
  name?: string
  busy: number | null
  latencyMs: number | null
  readBps: number
  writeBps: number
}

export interface GateCommand {
  // Termote's word for the command; label is what its user wrote
  name: string
  label: string
  state: 'waiting-load' | 'waiting-slot' | 'running' | 'paused' | 'over'
  reason: GateLoad | null
  seconds: number
  worktree: string
  agent: string
}

export interface GateProgram {
  name: string
  readBps: number
  writeBps: number
  worktree: string
  agent: string
}

export interface GateStatus {
  verdict: GateVerdict
  // The first measurement in a while is not over yet
  measuring: boolean
  reasons: GateLoad[]
  cpu: number | null
  memory: number | null
  disks: GateDisk[]
  // Shares of the time programs stood still for memory and for the disk
  stalled: { memory: number | null; io: number | null } | null
  // null: not known, and missing says why
  slots: { limit: number; used: number | null }
  running: number | null
  waiting: number | null
  // How many more commands of the queue could not be read
  unread: number
  missing: { what: GateMissing; why: GateMissingWhy }[]
  // null for a view-only device, which gets the counts only
  commands: GateCommand[] | null
  // null when not known, or not told
  programs: GateProgram[] | null
  // The programs' figures hold the disk only, not pipes and the network too
  diskOnly: boolean
}

const VERDICTS = ['go', 'throttle', 'clean', 'hold', 'unknown'] as const
const LOADS = [
  'cpu',
  'memory',
  'disk',
  'disk-latency',
  'space',
  'psi-memory',
  'psi-io',
  'psi-cpu',
] as const
export type GateLoad = (typeof LOADS)[number]
const STATES = [
  'waiting-load',
  'waiting-slot',
  'running',
  'paused',
  'over',
] as const

// What an answer may be without; space is the free space of a disk
const MISSING = [
  'cpu',
  'memory',
  'disk',
  'psi',
  'space',
  'io',
  'queue',
  'slots',
  'settings',
] as const
export type GateMissing = (typeof MISSING)[number]
const WHY = ['unsupported', 'no_disk', 'failed', 'timed_out'] as const
export type GateMissingWhy = (typeof WHY)[number]

const AGENTS = ['claude', 'codex', 'opencode'] as const

const MAX_COMMANDS = 50
const MAX_ITEMS = 16
const MAX_TEXT = 80

// The largest answer read: the server's own is a few kilobytes
export const GATE_MAX_BYTES = 256 * 1024

type Raw = Record<string, unknown>
const raw = (v: unknown): Raw =>
  v !== null && typeof v === 'object' ? (v as Raw) : {}
const list = (v: unknown, max: number): Raw[] =>
  Array.isArray(v) ? v.slice(0, max).map(raw) : []
const text = (v: unknown): string =>
  typeof v === 'string' ? v.slice(0, MAX_TEXT) : ''
// A folder is told by its last name only
const place = (v: unknown): string =>
  typeof v === 'string'
    ? text(
        v
          .slice(-4096)
          .replace(/[/\\]+$/, '')
          .replace(/^.*[/\\]/s, ''),
      )
    : ''
const amount = (v: unknown): number | null =>
  typeof v === 'number' && Number.isFinite(v) ? Math.max(v, 0) : null
const word = <T extends string>(v: unknown, words: readonly T[]): T | null =>
  words.find((w) => w === v) ?? null

function missingOf(v: Raw): GateStatus['missing'] {
  const told = raw(v.missing)
  const space = list(v.volumes, MAX_ITEMS).find(
    (x) => x.counts === true && amount(x.free) === null,
  )
  const codes: Partial<Record<GateMissing, unknown>> = {
    ...Object.fromEntries(MISSING.map((what) => [what, told[what]])),
    space: space && (space.missing ?? 'failed'),
  }
  // A count that is not there needs a reason
  if (amount(raw(v.slots).used) === null) codes.slots ??= 'failed'
  if (amount(v.running) === null || amount(v.waiting) === null)
    codes.queue ??= 'failed'
  return MISSING.flatMap((what) => {
    const code = codes[what]
    // Still measured: the answer says so by itself. Few systems tell how long
    // programs stall, so that says nothing.
    if (!code || code === 'one_sample') return []
    const why = word(code, WHY) ?? 'failed'
    return what === 'psi' && why === 'unsupported' ? [] : [{ what, why }]
  })
}

// Throws for an answer that is no status: every status has a verdict, also one
// without a number.
export function parseGate(value: unknown): GateStatus {
  const v = raw(value)
  if (!text(v.verdict)) throw new Error('not a gate status')
  const slots = raw(v.slots)
  const psi = v.psi ? raw(v.psi) : null
  const reasons = list(v.reasons, MAX_ITEMS).map((r) => word(r.kind, LOADS))
  return {
    verdict: word(v.verdict, VERDICTS) ?? 'unknown',
    measuring: v.measuring === true,
    reasons: reasons.filter((r) => r !== null),
    cpu: amount(v.cpu),
    memory: amount(v.memory),
    disks: list(v.disks, MAX_ITEMS).map((d) => ({
      name: text(d.name) || undefined,
      busy: amount(d.busy),
      latencyMs: amount(d.latencyMs),
      readBps: amount(d.readBps) ?? 0,
      writeBps: amount(d.writeBps) ?? 0,
    })),
    stalled: psi && { memory: amount(psi.memory), io: amount(psi.io) },
    slots: { limit: amount(slots.limit) ?? 0, used: amount(slots.used) },
    running: amount(v.running),
    waiting: amount(v.waiting),
    unread: amount(v.unread) ?? 0,
    missing: missingOf(v),
    commands: Array.isArray(v.commands)
      ? list(v.commands, MAX_COMMANDS).map((c) => ({
          name: text(c.name),
          label: text(c.label),
          state: word(c.state, STATES) ?? 'waiting-load',
          reason: word(c.reason, LOADS),
          seconds: amount(c.seconds) ?? 0,
          worktree: place(c.worktree),
          agent: word(c.agent, AGENTS) ?? '',
        }))
      : null,
    diskOnly: v.ioCounts === 'disk',
    programs: Array.isArray(v.programs)
      ? list(v.programs, MAX_ITEMS).map((p) => ({
          name: text(p.name),
          readBps: amount(p.readBps) ?? 0,
          writeBps: amount(p.writeBps) ?? 0,
          worktree: place(p.worktree),
          agent: word(p.agent, AGENTS) ?? '',
        }))
      : null,
  }
}

const ADVICE = ['raise', 'lower', 'keep', 'not_enough', 'not_measured'] as const

// What the history of the machine's commands says about its number of slots
export interface GateAdvice {
  action: (typeof ADVICE)[number]
  // Another number to try: raise and lower only
  suggested: number | null
  basis: { commands: number; days: number; waitedPercent: number }
}

// The answer of /api/mux/gate/slots
export interface GateSlots {
  slots: number
  // What the machine uses when the user set none
  default: number
  // The user set it
  custom: boolean
  max: number
  // This client may set it
  canChange: boolean
  // null: the history could not be read
  advice: GateAdvice | null
}

// No machine takes more
const MOST_SLOTS = 16

function adviceOf(
  value: unknown,
  slots: number,
  max: number,
): GateAdvice | null {
  const v = raw(value)
  const action = word(v.action, ADVICE)
  if (!action) return null
  const basis = raw(v.basis)
  const count = (n: unknown) => Math.round(amount(n) ?? 0)
  const other = countUpTo(v.suggested, max)
  const moves = action === 'raise' || action === 'lower'
  // Advice for no number, or for one the other way, is none
  if (
    moves &&
    (!other || (action === 'raise' ? other <= slots : other >= slots))
  )
    return null
  return {
    action,
    suggested: moves ? other : null,
    basis: {
      commands: count(basis.commands),
      days: count(basis.days),
      waitedPercent: Math.min(count(basis.waitedPercent), 100),
    },
  }
}

const countUpTo = (v: unknown, max: number): number | null =>
  Number.isInteger(v) && (v as number) >= 1 && (v as number) <= max
    ? (v as number)
    : null

// Throws for an answer without a usable number.
export function parseGateSlots(value: unknown): GateSlots {
  const v = raw(value)
  const max = countUpTo(v.max, MOST_SLOTS) ?? MOST_SLOTS
  const slots = countUpTo(v.slots, max)
  const usual = countUpTo(v.default, max)
  if (!slots || !usual) throw new Error('not a number of slots')
  return {
    slots,
    default: usual,
    custom: v.custom === true,
    max,
    canChange: v.canChange === true,
    advice: adviceOf(v.advice, slots, max),
  }
}

export const isWaiting = (c: GateCommand) =>
  c.state === 'waiting-load' || c.state === 'waiting-slot'

// The body of res as text, given up past max bytes.
export async function readUpTo(res: Response, max: number): Promise<string> {
  const reader = res.body?.getReader()
  if (!reader) return ''
  const decoder = new TextDecoder()
  let size = 0
  let out = ''
  for (;;) {
    const { done, value } = await reader.read()
    if (done) return out + decoder.decode()
    size += value.byteLength
    if (size > max) {
      void reader.cancel()
      throw new Error('the answer is too large')
    }
    out += decoder.decode(value, { stream: true })
  }
}
