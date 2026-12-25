import type {
  Ask,
  DispatchSettings,
  Job,
  JobCI,
  JobCISummary,
  JobGrant,
  JobIssue,
  JobLive,
  JobOwner,
  JobPR,
  JobPriority,
} from '../hooks/use-mux-api'
import { grantPrefixProblem } from '../utils/grant-prefix'
import {
  MAX_GRANT_BOTS,
  reviewKey,
  reviewKeyGains,
  validLogin,
} from '../utils/job-ci'
import { jobFinished } from '../utils/jobs'
import { DEMO_ISSUE_REPO, type DemoJob, demoIssues } from './fixtures/jobs'
import { type DemoRequest, fail, type Handler, json } from './http'
import { type DemoState, findPane, iso, newId } from './state'

// The plan's routes (/api/mux/jobs*), as server/job_routes.go and
// server/job_grants.go answer a full client signed in with the password:
// a change or a delete names the version it read, a grant is pinned to the
// job's agent and ends with it.

const STATES = ['todo', 'active', 'review', 'done', 'failed', 'abandoned']
const MAX_JOBS = 200
const MOST_MINUTES = 1440
const MAX_AFTER = 20
const JOB_ID = /^[0-9a-f]{16}$/
const PRIORITIES = ['high', 'normal', 'low']
const JOB_FIELDS = ['priority', 'after', 'workspace', 'issue']
// What a search may hold, as server/job_issue.go's issueQuery
const ISSUE_WORDS = /^[A-Za-z0-9 ._-]{2,100}$/
const ISSUE_NUMBER = /^#?[0-9]{1,10}$/

const conflict = (job: DemoJob) =>
  fail(409, 'job_conflict', 'the job was changed elsewhere', { job })
const invalid = (msg: string) => fail(400, 'job_invalid', msg)
const notFound = () => fail(404, 'job_not_found', 'no such job')

// What the job's agent does now, from the demo's panes
function liveOf(state: DemoState, j: DemoJob): JobLive {
  if (!j.agent) return {}
  const ref = findPane(state, j.agent.paneId)
  const status = ref?.pane.agent?.status
  if (!status)
    return { status: 'gone', paneId: j.agent.paneId, ref: j.agent.ref }
  const live: JobLive = { paneId: j.agent.paneId, ref: j.agent.ref }
  live.status = status === 'working' || status === 'blocked' ? status : 'idle'
  if (live.status === 'idle' && j.unread) live.unread = true
  return live
}

// The panes that started and made the job, as server/job_owner.go finds
// them: the demo's panes are keyed by their id
function ownersOf(state: DemoState, j: DemoJob): JobOwner[] {
  const keys: [JobOwner['role'], string | undefined][] = [
    ['started', j.startedBy],
    ['created', j.createdBy === j.startedBy ? undefined : j.createdBy],
  ]
  return keys
    .filter(
      (k): k is [JobOwner['role'], string] =>
        !!k[1] &&
        !['pwa', 'machine', 'cli'].includes(k[1]) &&
        !k[1].startsWith('origin:'),
    )
    .map(([role, key]) => {
      const ref = findPane(state, key)
      return ref?.pane.agent
        ? {
            role,
            status: 'running',
            paneId: key,
            ref: `${ref.group.name}/${ref.tab.name}`,
          }
        : { role, status: 'gone' }
    })
}

// What a card shows of the pull requests, as server/job_pr.go's ciSummary
function ciSummary(ci?: JobCI): JobCISummary | undefined {
  const prs = ci?.prs ?? []
  if (prs.length === 0) return undefined
  const rank = (p: JobPR): [number, JobCISummary['worst']] => {
    if (p.state !== 'open') return [0, 'merged']
    if (p.checks === 'fail') return [4, 'fail']
    if (p.checks === 'pending') return [3, 'pending']
    if (p.draft) return [1, 'draft']
    return [2, 'open']
  }
  let best = -1
  let worst: JobCISummary['worst']
  for (const p of prs) {
    const [r, w] = rank(p)
    if (r > best) [best, worst] = [r, w]
  }
  return {
    worst,
    count: prs.length,
    allMerged: prs.every((p) => p.state !== 'open') || undefined,
    numbers: prs.map((p) => p.number),
  }
}

// The failing set's key, as server/job_pr.go's ciFailKey
function ciFailKey(prs: JobPR[]): string {
  const parts = prs
    .filter((p) => p.state === 'open' && p.checks === 'fail')
    .map((p) => `${p.number}@${p.head ?? ''}`)
    .sort()
  return parts.length ? `fail:${parts.join(',')}` : ''
}

// What j still waits on, as server/job_deps.go's jobWaits: the jobs of
// after not done, and of those the failed or abandoned ones
function waitsOf(state: DemoState, j: DemoJob) {
  const waitsOn: string[] = []
  const waitsOnFailed: string[] = []
  for (const id of j.after ?? []) {
    const o = state.jobs.find((x) => x.id === id)
    if (!o || o.state === 'done') continue
    waitsOn.push(id)
    if (o.state === 'failed' || o.state === 'abandoned') waitsOnFailed.push(id)
  }
  return { waitsOn, waitsOnFailed }
}

const rank = (j: DemoJob) =>
  j.priority === 'high' ? 0 : j.priority === 'low' ? 2 : 1

// The ledger's order, as server/job_deps.go's sortJobs: by priority, then
// the jobs to do oldest first, then the others newest first
function sortJobs(jobs: DemoJob[]): DemoJob[] {
  const at = (j: DemoJob) => Date.parse(j.created ?? '') || 0
  return [...jobs].sort((a, b) => {
    const d = rank(a) - rank(b)
    if (d !== 0) return d
    const at1 = a.state === 'todo'
    const bt = b.state === 'todo'
    if (at1 && bt) return at(a) - at(b)
    if (at1 !== bt) return at1 ? -1 : 1
    return at(b) - at(a)
  })
}

function view(state: DemoState, j: DemoJob): Job {
  const { unread: _, ...job } = j
  const { waitsOn, waitsOnFailed } = waitsOf(state, j)
  return {
    ...job,
    waitsOn: waitsOn.length ? waitsOn : undefined,
    waitsOnFailed: waitsOnFailed.length ? waitsOnFailed : undefined,
    ready: (j.state === 'todo' && waitsOn.length === 0) || undefined,
    live: liveOf(state, j),
    owners: ownersOf(state, j),
    ciSummary: ciSummary(j.ci),
    ciChecked: j.ci ? iso(state, -40_000) : undefined,
  }
}

const find = (req: DemoRequest) =>
  req.state.jobs.find((j) => j.id === req.params.id)

function event(req: DemoRequest, j: DemoJob, kind: string, text?: string) {
  j.events = [...(j.events ?? []), { at: iso(req.state), kind, text }].slice(
    -50,
  )
}

const revokeAll = (req: DemoRequest, j: DemoJob) => {
  for (const g of j.grants ?? []) g.revoked ??= iso(req.state)
}

function text(v: unknown, max: number): string | null {
  if (typeof v !== 'string') return null
  return v.length > max ? null : v
}

const list: Handler = (req) => {
  const all = req.query.get('all') === '1'
  const jobs = sortJobs(req.state.jobs)
    .filter((j) => all || !jobFinished(j.state))
    .map((j) => view(req.state, j))
  return json({
    jobs,
    readOnly: false,
    serverNow: iso(req.state),
    canGrant: true,
    ciAvailable: true,
    jobFields: JOB_FIELDS,
    // As a real server says; the demo removes nothing
    finishedKeepSeconds: 30 * 24 * 60 * 60,
    jobsMax: 200,
    // The demo reaches no machine
    remoteOwned: [],
  })
}

// A request's priority, after and workspace checked against the jobs and
// groups as server/job_routes.go and server/job_deps.go check them, for
// the job id ('' for a new one): the refusal, or what to set
interface Order {
  priority?: JobPriority | ''
  after?: string[]
  workspace?: string
}

function checkOrder(
  req: DemoRequest,
  id: string,
): { refused: Response } | { order: Order } {
  const b = req.body ?? {}
  const order: Order = {}
  if (b.priority !== undefined) {
    if (!PRIORITIES.includes(b.priority))
      return { refused: invalid('unknown priority') }
    order.priority = b.priority === 'normal' ? '' : b.priority
  }
  if (b.after !== undefined) {
    if (!Array.isArray(b.after))
      return { refused: invalid('a job it waits on is not a job id') }
    const after: string[] = []
    for (const a of b.after as unknown[]) {
      if (typeof a !== 'string' || !JOB_ID.test(a))
        return { refused: invalid('a job it waits on is not a job id') }
      if (a === id) return { refused: invalid('a job cannot wait on itself') }
      if (!after.includes(a)) after.push(a)
    }
    if (after.length > MAX_AFTER)
      return { refused: invalid(`a job waits on up to ${MAX_AFTER} jobs`) }
    if (after.some((a) => !req.state.jobs.some((j) => j.id === a)))
      return {
        refused: fail(
          409,
          'job_after_missing',
          'a job it waits on does not exist',
        ),
      }
    // A cycle: id is reached from after through the jobs' own after
    const seen = new Set<string>()
    const stack = [...after]
    while (id && stack.length > 0) {
      const cur = stack.pop() as string
      if (cur === id)
        return {
          refused: fail(409, 'job_cycle', 'the jobs would wait on each other'),
        }
      if (seen.has(cur)) continue
      seen.add(cur)
      stack.push(...(req.state.jobs.find((j) => j.id === cur)?.after ?? []))
    }
    order.after = after
  }
  if (b.workspace !== undefined) {
    if (typeof b.workspace !== 'string')
      return { refused: invalid('the workspace is not a group id') }
    if (b.workspace && !req.state.groups.some((g) => g.id === b.workspace))
      return {
        refused: fail(
          409,
          'job_workspace_unknown',
          'no such workspace is open',
        ),
      }
    order.workspace = b.workspace
  }
  return { order }
}

// Sets order on j, with a history line for each change
function applyOrder(req: DemoRequest, j: DemoJob, order: Order) {
  if (order.priority !== undefined && order.priority !== (j.priority ?? '')) {
    j.priority = order.priority || undefined
    event(req, j, 'priority', order.priority || 'normal')
  }
  if (order.after !== undefined) {
    const now = order.after
    const was = j.after ?? []
    const diff = [
      ...now.filter((a) => !was.includes(a)).map((a) => `+${a}`),
      ...was.filter((a) => !now.includes(a)).map((a) => `-${a}`),
    ]
    j.after = now.length ? now : undefined
    if (diff.length) event(req, j, 'after', diff.join(' '))
  }
  if (
    order.workspace !== undefined &&
    order.workspace !== (j.workspace ?? '')
  ) {
    j.workspace = order.workspace || undefined
    event(req, j, 'workspace', order.workspace)
  }
}

// The open issues of a workspace's repository, or those q finds, as
// server/job_issue.go's handleJobIssues answers (every demo workspace has
// the same repository)
const issues: Handler = (req) => {
  const ws = req.query.get('workspace') ?? ''
  if (!req.state.groups.some((g) => g.id === ws))
    return fail(409, 'job_workspace_unknown', 'no such workspace is open')
  const q = (req.query.get('q') ?? '').trim()
  let list = demoIssues(Date.parse(iso(req.state)))
  if (ISSUE_NUMBER.test(q)) {
    list = list.filter((i) => i.number === Number(q.replace('#', '')))
  } else if (q) {
    if (!ISSUE_WORDS.test(q) || /\b(OR|AND|NOT)\b/.test(q))
      return fail(400, 'issue_bad_query', 'search with letters and digits')
    const words = q.toLowerCase().split(/\s+/)
    list = list.filter((i) =>
      words.every((w) => i.title.toLowerCase().includes(w)),
    )
  }
  return json({ repo: DEMO_ISSUE_REPO, issues: list })
}

// The issue a request names, read for a job of a workspace: the refusal or
// the issue
function readIssue(
  req: DemoRequest,
  n: unknown,
  workspace: string,
): { refused: Response } | { issue: JobIssue } {
  if (!Number.isInteger(n) || (n as number) < 1 || (n as number) > 2 ** 30)
    return { refused: invalid('issue is an issue number') }
  if (!workspace)
    return { refused: invalid('a job made from an issue needs a workspace') }
  const found = demoIssues(Date.parse(iso(req.state))).find(
    (i) => i.number === n,
  )
  if (!found)
    return {
      refused: fail(404, 'issue_not_found', 'the repository has no such issue'),
    }
  return {
    issue: {
      repo: DEMO_ISSUE_REPO,
      number: found.number,
      url: `https://${DEMO_ISSUE_REPO}/issues/${found.number}`,
      author: found.author,
      trusted: found.trusted,
      state: 'open',
      title: found.title,
    },
  }
}

// A job made from an issue is named after it when given no title: the
// issue's own when its author is trusted, never a stranger's words
const issueShort = (i: JobIssue) =>
  `${i.repo.split('/').slice(1).join('/')}#${i.number}`
const issueTitle = (i: JobIssue) =>
  i.trusted && i.title ? i.title : `Issue ${issueShort(i)}`

const create: Handler = (req) => {
  let title = text(req.body?.title, 200)?.trim()
  const named = req.body?.issue !== undefined && req.body?.issue !== null
  if (!title && !named) return invalid('the title is empty')
  if (req.state.jobs.length >= MAX_JOBS)
    return fail(409, 'too_many_jobs', 'too many jobs')
  const checked = checkOrder(req, '')
  if ('refused' in checked) return checked.refused
  let issue: JobIssue | undefined
  if (named) {
    const read = readIssue(req, req.body.issue, checked.order.workspace ?? '')
    if ('refused' in read) return read.refused
    issue = read.issue
    title ||= issueTitle(issue)
  }
  const at = iso(req.state)
  const j: DemoJob = {
    id: newId(req.state),
    title: title as string,
    issue,
    prompt: text(req.body?.prompt, 16384) ?? undefined,
    note: text(req.body?.note, 4096) ?? undefined,
    state: 'todo',
    createdBy: 'pwa',
    created: at,
    updated: at,
  }
  event(req, j, 'created')
  const { order } = checked
  j.priority = order.priority || undefined
  j.after = order.after?.length ? order.after : undefined
  j.workspace = order.workspace || undefined
  req.state.jobs.push(j)
  return json({ job: view(req.state, j) }, 201)
}

const update: Handler = (req) => {
  const j = find(req)
  if (!j) return notFound()
  if (req.body?.updated !== j.updated) return conflict(j)
  const b = req.body
  if (b.state !== undefined && !STATES.includes(b.state))
    return invalid('unknown state')
  if (b.title !== undefined && !text(b.title, 200)?.trim())
    return invalid('the title is empty')
  const checked = checkOrder(req, j.id)
  if ('refused' in checked) return checked.refused
  const { order } = checked
  // An issue is given or cleared (null) only before the job started
  let issue: JobIssue | null | undefined
  if (b.issue !== undefined) {
    if (j.agent || j.worktree || b.pane !== undefined)
      return fail(
        409,
        'job_issue_bound',
        'the job has an agent or a worktree: its issue stays',
      )
    if (b.issue === null) issue = null
    else {
      const read = readIssue(req, b.issue, order.workspace ?? j.workspace ?? '')
      if ('refused' in read) return read.refused
      issue = read.issue
    }
  }
  const ref = b.pane !== undefined ? findPane(req.state, String(b.pane)) : null
  if (b.pane !== undefined && !ref?.pane.agent)
    return fail(409, 'job_no_agent', 'the pane runs no agent')
  // A job given its first agent takes the agent's workspace; one with an
  // agent or a worktree keeps its own
  const bound = ref && !j.agent ? ref.group.id : (j.workspace ?? '')
  if (
    order.workspace !== undefined &&
    order.workspace !== bound &&
    (ref || j.agent || j.worktree)
  )
    return fail(
      409,
      'job_workspace_bound',
      'the job has an agent or a worktree: its workspace stays',
    )
  if (ref?.pane.agent && j.agent?.paneId !== ref.pane.id) {
    if (!j.agent && bound !== (j.workspace ?? '')) {
      j.workspace = bound
      event(req, j, 'workspace', bound)
    }
    revokeAll(req, j)
    j.agent = {
      key: ref.pane.id,
      paneId: ref.pane.id,
      kind: ref.pane.agent.name,
      groupId: ref.group.id,
      ref: `${ref.group.name}:${ref.tab.name}`,
    }
    j.unread = false
    event(req, j, 'agent', j.agent.ref)
  }
  applyOrder(req, j, order)
  if (issue && issue.number !== j.issue?.number) {
    j.issue = issue
    event(req, j, 'issue', issueShort(issue))
  } else if (
    j.issue &&
    (issue === null || (issue === undefined && order.workspace !== undefined))
  ) {
    // Cleared, or another workspace: the issue was of the one it leaves
    event(req, j, 'issue', `-${issueShort(j.issue)}`)
    j.issue = undefined
  }
  const add: unknown[] = Array.isArray(b.addPrs) ? b.addPrs : []
  const drop: unknown[] = Array.isArray(b.removePrs) ? b.removePrs : []
  if (
    [...add, ...drop].some(
      (n) => !Number.isInteger(n) || (n as number) < 1 || (n as number) > 1e9,
    )
  )
    return invalid('a pull request number is 1 or more')
  if (add.length || drop.length) {
    j.ci ??= {}
    const ci = j.ci
    const prs = ci.prs ?? []
    const followsBranch = !!j.worktree || !!ci.branch
    const unpinned = drop.filter((n) => ci.pins?.includes(n as number))
    // A detached pull request of the branch stays out until attached again
    const dropped = drop.filter(
      (n) =>
        prs.some((p) => p.number === n) &&
        (followsBranch || !unpinned.includes(n)) &&
        !ci.excluded?.includes(n as number),
    ) as number[]
    let pins = (ci.pins ?? []).filter((n) => !drop.includes(n))
    for (const n of add as number[]) if (!pins.includes(n)) pins = [...pins, n]
    if (pins.length > 10)
      return invalid('up to 10 pull requests can be attached')
    const excluded = [
      ...(ci.excluded ?? []).filter((n) => !add.includes(n)),
      ...dropped,
    ]
    if (excluded.length > 20)
      return invalid('up to 20 pull requests of the branch can be detached')
    const added = (add as number[]).filter((n) => !ci.pins?.includes(n))
    ci.pins = pins
    ci.excluded = excluded.length ? excluded : undefined
    ci.prs = prs.filter(
      (p) =>
        (!p.pinned || pins.includes(p.number)) && !excluded.includes(p.number),
    )
    if (added.length)
      event(req, j, 'pr', `pinned ${added.map((n) => `#${n}`).join(', ')}`)
    if (unpinned.length)
      event(req, j, 'pr', `unpinned ${unpinned.map((n) => `#${n}`).join(', ')}`)
    if (dropped.length)
      event(req, j, 'pr', `excluded ${dropped.map((n) => `#${n}`).join(', ')}`)
  }
  if (b.title !== undefined) j.title = b.title.trim()
  if (typeof b.prompt === 'string') j.prompt = b.prompt
  if (typeof b.note === 'string') {
    j.note = b.note
    event(req, j, 'note')
  }
  if (b.state !== undefined) {
    j.state = b.state
    event(req, j, 'state', b.state)
  }
  if (jobFinished(j.state)) revokeAll(req, j)
  j.updated = iso(req.state, 1)
  return json({ job: view(req.state, j) })
}

const remove: Handler = (req) => {
  const j = find(req)
  if (!j) return notFound()
  if (req.query.get('updated') !== j.updated) return conflict(j)
  req.state.jobs.splice(req.state.jobs.indexOf(j), 1)
  return json({ ok: true })
}

const grant: Handler = (req) => {
  const j = find(req)
  if (!j) return notFound()
  const kind = req.body?.kind
  if (kind !== 'bash' && kind !== 'edit' && kind !== 'ci' && kind !== 'review')
    return invalid(
      'a grant is to run a command (bash), edit files (edit), send failed checks (ci) or send new reviews (review)',
    )
  const bots: unknown = req.body?.bots ?? []
  if (
    !Array.isArray(bots) ||
    (kind !== 'review' && bots.length > 0) ||
    bots.length > MAX_GRANT_BOTS ||
    !bots.every((b) => typeof b === 'string' && validLogin(b))
  )
    return fail(400, 'grant_invalid', 'the bots are refused')
  const prefix = typeof req.body?.prefix === 'string' ? req.body.prefix : ''
  const problem = kind === 'bash' ? grantPrefixProblem(prefix) : null
  if (problem || (kind !== 'bash' && prefix))
    return fail(400, 'grant_invalid', 'the command prefix is refused')
  const minutes = req.body?.minutes ?? MOST_MINUTES
  if (!Number.isInteger(minutes) || minutes < 1 || minutes > MOST_MINUTES)
    return invalid('a grant lasts 1 minute to 24 hours')
  const live = liveOf(req.state, j)
  if (!j.agent || jobFinished(j.state) || live.status === 'gone')
    return invalid("the job's agent does not run: a grant needs it")
  if (kind === 'edit' && !j.worktree)
    return invalid("a grant to edit files needs the job's worktree")
  const g: JobGrant = {
    id: newId(req.state),
    job: j.id,
    agent: j.agent,
    kind,
    prefix: kind === 'bash' ? prefix.trim() : undefined,
    dir: kind === 'edit' ? j.worktree?.dir : undefined,
    bots: kind === 'review' && bots.length > 0 ? bots : undefined,
    created: iso(req.state),
    expires: iso(req.state, minutes * 60_000),
  }
  if (kind === 'ci' || kind === 'review')
    for (const old of j.grants ?? [])
      if (old.kind === kind) old.revoked ??= iso(req.state)
  j.grants = [...(j.grants ?? []), g]
  event(
    req,
    j,
    'grant',
    kind === 'bash'
      ? `run ${g.prefix}`
      : kind === 'ci'
        ? 'send failed checks to the agent (up to 3 times)'
        : kind === 'review'
          ? 'send new reviews to the agent (up to 3 times)'
          : 'edit files',
  )
  return json({ job: view(req.state, j), grant: g.id }, 201)
}

const revoke: Handler = (req) => {
  const j = find(req)
  if (!j) return notFound()
  const g = j.grants?.find((x) => x.id === req.params.gid)
  if (!g) return fail(404, 'grant_not_found', 'no such grant')
  if (!g.revoked) {
    g.revoked = iso(req.state)
    event(req, j, 'revoked')
  }
  return json({ job: view(req.state, j) })
}

// The job's pull requests read again, or its failed checks or reviews sent
// to its agent, as server/job_ci_send.go's handleJobCI
const ci: Handler = (req) => {
  const j = find(req)
  if (!j) return notFound()
  const action = req.body?.action
  if (action === 'refresh') return json({ job: view(req.state, j) })
  if (action === 'send_review') return sendReview(req, j)
  if (action !== 'send')
    return invalid('action is refresh, send or send_review')
  const key = ciFailKey(j.ci?.prs ?? [])
  if (!j.ci || !key)
    return fail(
      409,
      'ci_nothing_failed',
      "no check of the job's pull requests failed",
    )
  if (!j.agent || liveOf(req.state, j).status === 'gone')
    return fail(409, 'job_no_agent', "the job's agent does not run")
  j.ci.sent = key
  const prs = key
    .slice(5)
    .split(',')
    .map((p) => `#${p.split('@')[0]}`)
    .join(', ')
  event(req, j, 'ci_sent', `sent CI failure of ${prs}`)
  return json({ job: view(req.state, j), queued: false })
}

// The reviews of the job's pull requests sent to its agent by hand
function sendReview(req: DemoRequest, j: DemoJob) {
  const key = reviewKey(j.ci?.prs ?? [])
  if (!j.ci || !reviewKeyGains(key))
    return fail(
      409,
      'review_nothing_new',
      'no pull request of the job has a review to send',
    )
  if (!j.agent || liveOf(req.state, j).status === 'gone')
    return fail(409, 'job_no_agent', "the job's agent does not run")
  j.ci.reviewSent = key
  const prs = [
    ...new Set(
      key
        .slice(7)
        .split(',')
        .map((p) => `#${p.split('@')[0]}`),
    ),
  ].join(', ')
  event(req, j, 'review_sent', `sent the reviews of ${prs}`)
  return json({ job: view(req.state, j), queued: false })
}

// The orchestrators' questions, as server/ask_routes.go answers a full
// client: an answer names the version it read and one choice or text. The
// demo has no orchestrator to type it to, so it is only recorded.
const listAsks: Handler = (req) =>
  json({
    asks: (req.query.get('state') === 'open'
      ? req.state.asks.filter((a) => a.state === 'open')
      : req.state.asks
    ).map((a) => withLive(req.state, a)),
    readOnly: false,
    // The demo's visitor is the signed-in user, who answers reviews too
    canReview: true,
  })

// An ask with its job's title, and for an open one whether its
// orchestrator still runs in its pane
function withLive(state: DemoState, q: Ask): Ask {
  const jobTitle = state.jobs.find((j) => j.id === q.job)?.title
  const a = jobTitle ? { ...q, jobTitle } : q
  if (a.state !== 'open' || !a.agent) return a
  const ref = findPane(state, a.agent.paneId)
  return {
    ...a,
    live: ref?.pane.agent
      ? {
          status: 'running',
          paneId: a.agent.paneId,
          ref: `${ref.group.name}/${ref.tab.name}`,
        }
      : { status: 'gone', paneId: a.agent.paneId, ref: a.agent.ref },
  }
}

const answerAsk: Handler = (req) => {
  const q = req.state.asks.find((a) => a.id === req.params.id)
  if (!q) return fail(404, 'ask_not_found', 'no such question')
  if (q.state !== 'open')
    return fail(409, 'ask_closed', 'the question was answered already', {
      ask: q,
    })
  const { updated, choice, text } = req.body ?? {}
  if (updated !== q.updated)
    return fail(409, 'ask_conflict', 'the question was changed elsewhere', {
      ask: q,
    })
  if ((choice === undefined) === (text === undefined))
    return fail(400, 'ask_invalid', 'answer with a choice or with text')
  let answer = typeof text === 'string' ? text.trim() : ''
  if (choice !== undefined) {
    if (
      !Number.isInteger(choice) ||
      choice < 1 ||
      choice > (q.choices?.length ?? 0)
    )
      return fail(400, 'ask_invalid', 'no such choice')
    answer = q.choices?.[choice - 1] ?? ''
  }
  if (!answer) return fail(400, 'ask_invalid', 'the answer is empty')
  Object.assign(q, {
    state: 'answered',
    answer,
    choice: choice ?? undefined,
    answeredBy: 'pwa',
    updated: iso(req.state),
  })
  // The demo's agents take an answer at once: it is never left on its way
  return json({ ask: q, queued: false, recorded: true, delivered: true })
}

// A dismissal: the open ask, at the version read, is only recorded.
const dismissAsk: Handler = (req) => {
  const q = req.state.asks.find((a) => a.id === req.params.id)
  if (!q) return fail(404, 'ask_not_found', 'no such question')
  if (q.state !== 'open')
    return fail(409, 'ask_closed', 'the question was answered already', {
      ask: q,
    })
  if (req.body?.updated !== q.updated)
    return fail(409, 'ask_conflict', 'the question was changed elsewhere', {
      ask: q,
    })
  Object.assign(q, {
    state: 'dismissed',
    answer: undefined,
    choice: undefined,
    answeredBy: 'pwa',
    updated: iso(req.state),
  })
  return json({ ask: q })
}

// The user's yes to a cleanup held back by other idle tabs or ignored .env
// files, as server/job_finish_env.go's handleFinishEnv: the names and tab
// keys shown must be the ones waiting; the job's tab, the other tabs and
// the worktree go, and it is done
const confirmEnv: Handler = (req) => {
  const j = find(req)
  if (!j) return notFound()
  const ask = j.envConfirm
  if (!ask) return fail(409, 'finish_env_none', 'no finish waits for a confirm')
  const tabs = ask.tabs ?? []
  const same = (sent: unknown, waiting: string[]) =>
    Array.isArray(sent) &&
    sent.length === waiting.length &&
    waiting.every((w) => sent.includes(w))
  if (
    !same(req.body?.files ?? [], ask.files) ||
    !same(
      req.body?.tabs ?? [],
      tabs.map((t) => t.key),
    )
  )
    return fail(409, 'finish_env_changed', 'what to confirm changed')
  if (req.body?.updated !== j.updated) return conflict(j)
  j.envConfirm = undefined
  j.worktree = undefined
  j.state = 'done'
  revokeAll(req, j)
  const others =
    tabs.length === 0
      ? ''
      : `${tabs.length} other tab${tabs.length === 1 ? '' : 's'} closed; `
  event(
    req,
    j,
    'finished',
    `${others}tab closed; worktree removed; branch kept`,
  )
  return json({
    job: view(req.state, j),
    closed: true,
    worktreeRemoved: true,
    tabsClosed: tabs,
  })
}

// The user's own cleanup, as server/job_finish_user.go: what the job left
// goes, and one in review is done
const finishUser: Handler = (req) => {
  const j = find(req)
  if (!j) return notFound()
  const { updated, close, removeWorktree } = req.body ?? {}
  if (close !== true && removeWorktree !== true)
    return fail(400, 'invalid_request', 'close or removeWorktree is required')
  if (updated !== j.updated) return conflict(j)
  if (j.state === 'todo' || j.state === 'active')
    return fail(409, 'finish_job_active', 'the job is not in review')
  const did = [
    close === true && 'tab closed',
    removeWorktree === true && 'worktree removed; branch kept',
  ].filter(Boolean)
  if (removeWorktree === true) j.worktree = undefined
  j.cleanup = undefined
  if (j.state === 'review') j.state = 'done'
  revokeAll(req, j)
  event(req, j, 'finished', did.join('; '))
  return json({
    job: view(req.state, j),
    closed: close === true,
    worktreeRemoved: removeWorktree === true,
  })
}

const dismissEnv: Handler = (req) => {
  const j = find(req)
  if (!j) return notFound()
  j.envConfirm = undefined
  return json({ job: view(req.state, j) })
}

// A review's files: the demo makes no worktrees (see fixtures/workspace.ts),
// so no job has files to review, as the server answers a job without one
const askFile: Handler = (req) =>
  req.state.asks.some((a) => a.id === req.params.id)
    ? fail(400, 'review_no_worktree', 'the job has no worktree')
    : fail(404, 'ask_not_found', 'no such question')

// A run is approved only where a server can start its agent: the demo's
// jobs carry none, and it starts no agent
const runAction: Handler = (req) => {
  const j = find(req)
  if (!j) return notFound()
  if (req.body?.updated !== j.updated) return conflict(j)
  if (req.params.op !== 'approve' && req.params.op !== 'retry')
    return fail(404, 'not_found', 'no such route')
  return fail(409, 'run_none', 'the job has no run configuration')
}

// Several at once, as runAction: every one is refused
const approveRuns: Handler = (req) => {
  const named = Array.isArray(req.body?.jobs)
    ? (req.body.jobs as { id?: unknown }[])
    : []
  if (named.length === 0) return invalid('jobs names 1 to 20 jobs')
  return fail(409, 'runs_refused', 'no job was approved', {
    jobs: named.map((n) => ({ id: n.id, code: 'run_none' })),
  })
}

// The dispatcher's settings, kept as the server checks them; its gate
// stays shut, as the demo measures no machine
const dispatchState = (state: DemoState) =>
  json({
    settings: state.dispatch,
    gate: {
      enabled: state.dispatch.enabled,
      open: false,
      reason: state.dispatch.enabled ? 'unmeasured' : 'off',
      working: 0,
    },
    canGrant: true,
  })

const percent = (n: unknown) =>
  Number.isInteger(n) && (n as number) >= 10 && (n as number) <= 100

const saveDispatch: Handler = (req) => {
  const b = req.body as Partial<DispatchSettings> | undefined
  if (
    !b ||
    typeof b.enabled !== 'boolean' ||
    !Number.isInteger(b.maxWorking) ||
    (b.maxWorking as number) < 1 ||
    (b.maxWorking as number) > 8 ||
    !percent(b.cpuPercent) ||
    !percent(b.memPercent) ||
    !percent(b.planPercent)
  )
    return fail(400, 'dispatch_invalid', 'invalid automation settings')
  req.state.dispatch = {
    enabled: b.enabled,
    maxWorking: b.maxWorking as number,
    cpuPercent: b.cpuPercent as number,
    memPercent: b.memPercent as number,
    planPercent: b.planPercent as number,
  }
  return dispatchState(req.state)
}

export const JOB_ROUTES: Record<string, Handler> = {
  'GET /dispatch': (req) => dispatchState(req.state),
  'PUT /dispatch': saveDispatch,
  'POST /jobs/{id}/run/{op}': runAction,
  'POST /jobs/runs/approve': approveRuns,
  'GET /asks': listAsks,
  'GET /asks/{id}/files/content': askFile,
  'GET /asks/{id}/files/raw': askFile,
  'POST /asks/{id}/answer': answerAsk,
  'POST /asks/{id}/dismiss': dismissAsk,
  'GET /jobs': list,
  'GET /jobs/issues': issues,
  'POST /jobs': create,
  'PATCH /jobs/{id}': update,
  'DELETE /jobs/{id}': remove,
  'POST /jobs/{id}/grants': grant,
  'DELETE /jobs/{id}/grants/{gid}': revoke,
  'POST /jobs/{id}/ci': ci,
  'POST /jobs/{id}/finish/env': confirmEnv,
  'DELETE /jobs/{id}/finish/env': dismissEnv,
  'POST /jobs/{id}/finish/user': finishUser,
}
