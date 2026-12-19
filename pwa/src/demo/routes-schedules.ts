import type {
  Schedule,
  ScheduleProposal,
  ScheduleRun,
  StartAgentKind,
} from '../hooks/use-mux-api'
import { AGENT_MODES } from '../utils/agent-modes'
import { jobFinished } from '../utils/jobs'
import type { DemoJob } from './fixtures/jobs'
import type { DemoSchedule } from './fixtures/schedules'
import { fail, type Handler, json } from './http'
import { type DemoState, iso, newId } from './state'

// The schedules' routes (/api/mux/schedules*, /schedule-preview,
// /schedule-proposals), as server/schedule_routes.go answers a browser
// signed in to the server: the demo keeps them, reads their next runs from
// a small cron of its own, and makes a missed run's job without starting
// any agent (it starts none).

const MAX_SCHEDULES = 50
const MAX_KEEP = 50
const MAX_TITLE = 180
const PREVIEW_COUNT = 5
// How far ahead the demo looks for a due time, in minutes
const HORIZON = 366 * 24 * 60
const KINDS: readonly StartAgentKind[] = ['claude', 'codex', 'opencode']

const invalid = (msg: string) => fail(400, 'schedule_invalid', msg)
const notFound = () => fail(404, 'schedule_not_found', 'no such schedule')
const changed = () =>
  fail(
    409,
    'schedule_changed',
    'the schedule changed since it was read: read it again',
  )

// One field of a cron expression: the values it allows, or null when it is
// not one
function cronField(spec: string, min: number, max: number): Set<number> | null {
  const out = new Set<number>()
  for (const part of spec.split(',')) {
    const m = /^(\*|(\d+)(?:-(\d+))?)(?:\/(\d+))?$/.exec(part)
    if (!m) return null
    const lo = m[1] === '*' ? min : Number(m[2])
    const hi = m[1] === '*' ? max : m[3] ? Number(m[3]) : m[4] ? max : lo
    const step = m[4] ? Number(m[4]) : 1
    if (lo < min || hi > max || lo > hi || step < 1) return null
    for (let v = lo; v <= hi; v += step) out.add(v)
  }
  return out
}

interface Cron {
  minute: Set<number>
  hour: Set<number>
  day: Set<number>
  month: Set<number>
  weekday: Set<number>
  // Both days restricted: either one matches, as cron reads them
  either: boolean
}

// The expression read, or why it is not one
export function parseCron(expr: string): Cron | string {
  const f = expr.trim().split(/\s+/)
  if (f.length !== 5)
    return 'a cron expression has 5 fields: minute hour day month weekday'
  const minute = cronField(f[0], 0, 59)
  const hour = cronField(f[1], 0, 23)
  const day = cronField(f[2], 1, 31)
  const month = cronField(f[3], 1, 12)
  const weekday = cronField(f[4], 0, 7)
  if (!minute || !hour || !day || !month || !weekday)
    return 'a field of the cron expression is not valid'
  // 7 is Sunday too
  if (weekday.has(7)) weekday.add(0)
  return {
    minute,
    hour,
    day,
    month,
    weekday,
    either: f[2] !== '*' && f[4] !== '*',
  }
}

// The zone's clock at instant ms: its minute, hour, day, month and weekday
function wallClock(fmt: Intl.DateTimeFormat, ms: number) {
  const parts: Record<string, string> = {}
  for (const p of fmt.formatToParts(ms)) parts[p.type] = p.value
  const days = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']
  return {
    minute: Number(parts.minute),
    hour: Number(parts.hour) % 24,
    day: Number(parts.day),
    month: Number(parts.month),
    weekday: days.indexOf(parts.weekday),
  }
}

function zoneFormat(timezone: string): Intl.DateTimeFormat | null {
  if (!timezone) return null
  try {
    return new Intl.DateTimeFormat('en-US', {
      timeZone: timezone,
      hourCycle: 'h23',
      minute: 'numeric',
      hour: 'numeric',
      day: 'numeric',
      month: 'numeric',
      weekday: 'short',
    })
  } catch {
    return null
  }
}

// The next count times cron is due after from (ms), in the zone fmt reads
export function nextRuns(
  cron: Cron,
  fmt: Intl.DateTimeFormat,
  from: number,
  count: number,
): string[] {
  const out: string[] = []
  const end = from + HORIZON * 60_000
  let t = Math.floor(from / 60_000) * 60_000 + 60_000
  while (t < end && out.length < count) {
    const c = wallClock(fmt, t)
    const day = cron.day.has(c.day)
    const weekday = cron.weekday.has(c.weekday)
    const dayFits =
      cron.month.has(c.month) && (cron.either ? day || weekday : day && weekday)
    // A day that does not fit is left whole, an hour that does not fit to
    // its end; an hour short of the day's end, so a clock set back an hour
    // (summer time ending) skips no time
    const toHour = 60 - c.minute
    const toDay = (23 - c.hour) * 60 + toHour - 60
    if (!dayFits) t += Math.max(toHour, toDay) * 60_000
    else if (!cron.hour.has(c.hour)) t += toHour * 60_000
    else {
      if (cron.minute.has(c.minute)) out.push(new Date(t).toISOString())
      t += 60_000
    }
  }
  return out
}

// The open workspace of a repository (a group named as its folder): the
// demo's repositories are acme-api and web
const REPOS = ['acme-api', 'web']
const workspaceOf = (state: DemoState, repo: string) =>
  state.groups.find((g) => g.name === repo)?.id

function view(state: DemoState, s: DemoSchedule): Schedule {
  const jobs = s.jobs
    .map((id) => state.jobs.find((j) => j.id === id))
    .filter((j): j is DemoJob => !!j)
  const cron = parseCron(s.cron)
  const fmt = zoneFormat(s.timezone)
  const next =
    s.enabled && typeof cron !== 'string' && fmt
      ? nextRuns(cron, fmt, state.now(), 1)[0]
      : undefined
  const stale = jobs
    .filter((j, i) => i >= s.keep && jobFinished(j.state))
    .map((j) => j.id)
  return {
    id: s.id,
    title: s.title,
    cron: s.cron,
    timezone: s.timezone,
    repoLabel: s.repo,
    workspace: workspaceOf(state, s.repo),
    prompt: s.prompt,
    run: s.run,
    keep: s.keep,
    enabled: s.enabled,
    approved: true,
    loosens:
      AGENT_MODES[s.run.kind as StartAgentKind]?.find(
        (m) => m.mode === s.run.mode,
      )?.loosens || undefined,
    next,
    lastFire: s.lastFire,
    missed: s.missed,
    busy:
      jobs.some((j) => j.state === 'todo' || j.state === 'active') || undefined,
    jobs: jobs.map((j) => ({ id: j.id, title: j.title, state: j.state })),
    stale: stale.length ? stale : undefined,
    updated: s.updated,
  }
}

// The workspace a proposal shows is the one open on its repository now,
// '' when none is
function proposalView(
  state: DemoState,
  p: DemoState['scheduleProposals'][number],
): ScheduleProposal {
  const { repo, ...rest } = p
  return {
    ...rest,
    workspace: (repo && workspaceOf(state, repo)) || '',
    repoLabel: repo,
  }
}

const list: Handler = (req) =>
  json({
    schedules: req.state.schedules.map((s) => view(req.state, s)),
    proposals: req.state.scheduleProposals.map((p) =>
      proposalView(req.state, p),
    ),
    readOnly: false,
    canGrant: true,
  })

const preview: Handler = (req) => {
  const cron = parseCron(req.query.get('cron') ?? '')
  if (typeof cron === 'string') return invalid(cron)
  const fmt = zoneFormat(req.query.get('timezone') ?? '')
  if (!fmt) return invalid('unknown time zone')
  const next = nextRuns(cron, fmt, req.state.now(), PREVIEW_COUNT)
  if (next.length === 0) return invalid('the cron expression is never due')
  return json({ next })
}

type Checked = {
  title: string
  cron: string
  timezone: string
  repo: string
  prompt: string
  run: ScheduleRun
  keep: number
}

// A request's schedule checked as the server does, or its refusal
// keptRepo: the repository a schedule being changed holds, kept when no
// workspace is named (none of it is open)
function check(
  state: DemoState,
  b: unknown,
  keptRepo = '',
): Checked | Response {
  const body = (b ?? {}) as Record<string, unknown>
  const title = typeof body.title === 'string' ? body.title.trim() : ''
  if (!title || title.length > MAX_TITLE)
    return invalid('the title is empty or too long')
  const cronText = typeof body.cron === 'string' ? body.cron : ''
  const cron = parseCron(cronText)
  if (typeof cron === 'string') return invalid(cron)
  const timezone = typeof body.timezone === 'string' ? body.timezone : ''
  if (!zoneFormat(timezone)) return invalid('unknown time zone')
  const prompt = typeof body.prompt === 'string' ? body.prompt : ''
  if (!prompt.trim())
    return fail(400, 'run_prompt', 'a schedule needs a prompt')
  const run = (body.run ?? {}) as ScheduleRun
  const kind = run.kind as StartAgentKind
  if (!KINDS.includes(kind))
    return fail(400, 'run_invalid', 'run.kind is claude, codex or opencode')
  const mode = run.mode || 'default'
  if (!AGENT_MODES[kind].some((m) => m.mode === mode))
    return fail(400, 'run_invalid', 'run.mode is not a mode of that kind')
  if (run.base && !run.branch)
    return fail(400, 'run_invalid', 'run.base needs run.branch')
  const keep = body.keep === undefined || body.keep === 0 ? 5 : body.keep
  if (
    !Number.isInteger(keep) ||
    (keep as number) < 1 ||
    (keep as number) > MAX_KEEP
  )
    return invalid(`keep is 1 to ${MAX_KEEP}`)
  const group = state.groups.find((g) => g.id === body.workspace)
  const repo = body.workspace === '' && keptRepo ? keptRepo : group?.name
  if (!repo || !REPOS.includes(repo))
    return fail(
      409,
      'schedule_no_repo',
      'a schedule runs in a workspace of a git repository',
    )
  return {
    title,
    cron: cronText.trim().split(/\s+/).join(' '),
    timezone,
    repo,
    prompt,
    run: {
      kind,
      ...(mode !== 'default' && { mode }),
      ...(run.branch && { branch: run.branch }),
      ...(run.branch && run.base && { base: run.base }),
      setup: run.setup === 'none' ? 'none' : 'full',
    },
    keep: keep as number,
  }
}

// A time after before (RFC 3339), so a change always reads as one
const stamp = (state: DemoState, before = '') =>
  new Date(Math.max(state.now(), (Date.parse(before) || 0) + 1)).toISOString()

const create: Handler = (req) => {
  const c = check(req.state, req.body)
  if (c instanceof Response) return c
  if (req.state.schedules.length >= MAX_SCHEDULES)
    return fail(409, 'too_many_schedules', 'up to 50 schedules')
  const s: DemoSchedule = {
    id: newId(req.state),
    ...c,
    enabled: req.body?.enabled !== false,
    jobs: [],
    updated: stamp(req.state),
  }
  req.state.schedules.push(s)
  const proposal = req.body?.proposal
  if (proposal)
    req.state.scheduleProposals = req.state.scheduleProposals.filter(
      (p) => p.id !== proposal,
    )
  return json({ schedule: view(req.state, s) })
}

const find = (state: DemoState, id: string) =>
  state.schedules.find((s) => s.id === id)

const update: Handler = (req) => {
  const s = find(req.state, req.params.id)
  if (!s) return notFound()
  if (typeof req.body?.updated !== 'string' || !req.body.updated)
    return invalid('updated is required')
  const c = check(req.state, req.body, s.repo)
  if (c instanceof Response) return c
  if (req.body.updated !== s.updated) return changed()
  Object.assign(s, c, {
    enabled:
      typeof req.body.enabled === 'boolean' ? req.body.enabled : s.enabled,
    updated: stamp(req.state, s.updated),
  })
  return json({ schedule: view(req.state, s) })
}

const remove: Handler = (req) => {
  const updated = req.query.get('updated')
  if (!updated) return invalid('updated is required')
  const s = find(req.state, req.params.id)
  if (!s) return notFound()
  if (s.updated !== updated) return changed()
  req.state.schedules = req.state.schedules.filter((x) => x !== s)
  return json({ ok: true })
}

// run makes the missed run's job (approved, to do: the demo starts no
// agent); skip drops it
const missed: Handler = (req) => {
  const action = req.body?.action
  if (action !== 'run' && action !== 'skip')
    return invalid('action is run or skip')
  const s = find(req.state, req.params.id)
  if (!s) return notFound()
  if (!s.missed)
    return fail(409, 'schedule_no_missed', 'the schedule has no missed run')
  if (action === 'skip') {
    s.missed = undefined
    return json({ schedule: view(req.state, s) })
  }
  const workspace = workspaceOf(req.state, s.repo)
  if (!workspace)
    return fail(
      409,
      'schedule_repo_closed',
      "no workspace of the schedule's repository is open",
    )
  if (view(req.state, s).busy)
    return fail(
      409,
      'schedule_overlap',
      'a run of this schedule is still to do or under way',
    )
  const at = iso(req.state)
  const job: DemoJob = {
    id: newId(req.state),
    title: s.title,
    prompt: s.prompt,
    state: 'todo',
    createdBy: 'pwa',
    workspace,
    created: at,
    updated: at,
  }
  req.state.jobs.push(job)
  s.jobs.unshift(job.id)
  s.missed = undefined
  s.lastFire = at
  return json({ schedule: view(req.state, s), job: job.id })
}

const dismiss: Handler = (req) => {
  const before = req.state.scheduleProposals.length
  req.state.scheduleProposals = req.state.scheduleProposals.filter(
    (p) => p.id !== req.params.id,
  )
  return req.state.scheduleProposals.length === before
    ? fail(
        409,
        'proposal_gone',
        'the proposal was applied, dismissed or expired',
      )
    : json({ ok: true })
}

export const SCHEDULE_ROUTES: Record<string, Handler> = {
  'GET /schedules': list,
  'POST /schedules': create,
  'PUT /schedules/{id}': update,
  'DELETE /schedules/{id}': remove,
  'POST /schedules/{id}/missed': missed,
  'GET /schedule-preview': preview,
  'DELETE /schedule-proposals/{id}': dismiss,
}
