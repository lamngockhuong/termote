import type {
  Schedule,
  ScheduleProposal,
  ScheduleRun,
  StartAgentKind,
} from '../hooks/use-mux-api'
import { AGENT_MODES } from '../utils/agent-modes'
import { jobFinished } from '../utils/jobs'
import { nextRun, nextRuns, parseCron, wallClock, zoneFormat } from './cron'
import type { DemoJob } from './fixtures/jobs'
import type { DemoSchedule } from './fixtures/schedules'
import { fail, type Handler, json } from './http'
import { type DemoState, iso, newId } from './state'

// The schedules' routes (/api/mux/schedules*, /schedule-preview,
// /schedule-proposals), as server/schedule_routes.go answers a browser
// signed in to the server: the demo keeps them, reads their next runs with
// its own cron (cron.ts, the server's rules), and makes a missed run's job
// as the server derives it, without starting any agent (it starts none).

const MAX_SCHEDULES = 50
const MAX_KEEP = 50
const MAX_TITLE = 180
const PREVIEW_COUNT = 5
const KINDS: readonly StartAgentKind[] = ['claude', 'codex', 'opencode']

const invalid = (msg: string) => fail(400, 'schedule_invalid', msg)
const notFound = () => fail(404, 'schedule_not_found', 'no such schedule')
const changed = () =>
  fail(
    409,
    'schedule_changed',
    'the schedule changed since it was read: read it again',
  )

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
  // As the server: due on some day (not Feb 30), read in UTC
  const utc = zoneFormat('UTC') as Intl.DateTimeFormat
  if (nextRun(cron, utc, state.now()) === undefined)
    return invalid('the cron expression is never due')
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
  const id = typeof req.body?.id === 'string' ? req.body.id : ''
  if (req.state.schedules.length >= MAX_SCHEDULES)
    return fail(409, 'too_many_schedules', 'up to 50 schedules')
  // A proposal makes one schedule, once
  const proposal = req.body?.proposal
  if (proposal && !req.state.scheduleProposals.some((p) => p.id === proposal))
    return fail(
      409,
      'proposal_gone',
      'the proposal was applied, dismissed or expired',
    )
  const s: DemoSchedule = {
    id: id || newId(req.state),
    ...c,
    enabled: req.body?.enabled !== false,
    jobs: [],
    updated: stamp(req.state),
  }
  req.state.schedules.push(s)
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

const pad = (n: number) => String(n).padStart(2, '0')

// run makes the missed run's job as the server derives it from that run
// (its title and worktree branch dated in the schedule's zone; approved, to
// do: the demo starts no agent); skip drops it. at and count name the
// missed run the user saw; either stamps the schedule.
const missed: Handler = (req) => {
  const action = req.body?.action
  if (action !== 'run' && action !== 'skip')
    return invalid('action is run or skip')
  const { at, count } = req.body ?? {}
  if (typeof at !== 'string' || !at || !Number.isInteger(count) || count < 1)
    return invalid('at and count name the missed run')
  const s = find(req.state, req.params.id)
  if (!s) return notFound()
  if (!s.missed)
    return fail(409, 'schedule_no_missed', 'the schedule has no missed run')
  if (s.missed.at !== at || s.missed.count !== count) return changed()
  if (action === 'skip') {
    s.missed = undefined
    s.updated = stamp(req.state, s.updated)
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
  const runAt = Date.parse(s.missed.at)
  const fmt =
    zoneFormat(s.timezone) ?? (zoneFormat('UTC') as Intl.DateTimeFormat)
  const w = wallClock(fmt, runAt)
  const date = `${w.y}-${pad(w.mo)}-${pad(w.d)}`
  const time = `${pad(w.h)}:${pad(w.mi)}`
  const now = iso(req.state)
  const job: DemoJob = {
    id: newId(req.state),
    title: `${s.title} ${date} ${time}`,
    prompt: s.prompt,
    state: 'todo',
    createdBy: `schedule:${s.id}`,
    workspace,
    run: {
      kind: s.run.kind,
      ...(s.run.mode && { mode: s.run.mode }),
      ...(s.run.branch && {
        worktree: {
          branch: `${s.run.branch}-${date.replaceAll('-', '')}-${time.replace(':', '')}`,
          ...(s.run.base && { base: s.run.base }),
        },
      }),
      setup: s.run.setup ?? 'full',
      approvedFrom: { source: 'schedule', id: s.id },
    },
    created: now,
    updated: now,
  }
  req.state.jobs.push(job)
  s.jobs.unshift(job.id)
  if (!s.lastFire || Date.parse(s.lastFire) < runAt)
    s.lastFire = new Date(runAt).toISOString()
  s.missed = undefined
  s.updated = stamp(req.state, s.updated)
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
