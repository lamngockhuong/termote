import type {
  Job,
  JobAgent,
  JobGrant,
  JobIssue,
  JobState,
} from '../hooks/use-mux-api'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { visibleUnsafe } from './unsafe-chars'

// The Plan section's groups: the unfinished jobs whose agent waits on a
// dialog, the other active ones split by what they need from the user, then
// those to review, those not started and the finished ones.
export interface JobGroups {
  // Not finished, the agent waits for an answer to a dialog (a job moved to
  // review while its agent still runs asks the user all the same)
  waiting: Job[]
  // Active, a turn ended that the orchestrator has not read
  unread: Job[]
  // Active, anything else
  running: Job[]
  review: Job[]
  todo: Job[]
  // done, failed, abandoned
  finished: Job[]
}

// done, failed and abandoned end a job: no grant, nothing to answer
export function jobFinished(state: JobState): boolean {
  return state === 'done' || state === 'failed' || state === 'abandoned'
}

// The rank of a job's priority: high first, low last
function priorityRank(job: Job): number {
  return job.priority === 'high' ? 0 : job.priority === 'low' ? 2 : 1
}

// jobs by priority, keeping their order otherwise (the server's)
export function sortByPriority(jobs: readonly Job[]): Job[] {
  return [...jobs].sort((a, b) => priorityRank(a) - priorityRank(b))
}

// The jobs job still waits on, as the server worked them out: not done yet,
// or, for one that goes on from checked jobs, what it waits for of them
export function jobWaits(job: Job): number {
  const waits = job.run?.afterCheck ? job.autoWaits : job.waitsOn
  return waits?.length ?? 0
}

// A job to do that can start now, as the server says (blockedBy: another
// job it waits on, a question of the user's open about it); an older server
// sends no blockedBy, and what it waits on is all there is
export function jobReady(job: Job): boolean {
  return job.state === 'todo' && !job.blockedBy && jobWaits(job) === 0
}

// The questions about job still open: it waits on the user
export function jobWaitsOnYou(job: Job): number {
  return job.openAsks?.length ?? 0
}

// The jobs to do: those that can start first (what to start next), then
// the waiting ones, each by priority
export function sortTodo(jobs: readonly Job[]): Job[] {
  const sorted = sortByPriority(jobs)
  return [...sorted.filter(jobReady), ...sorted.filter((j) => !jobReady(j))]
}

// The workspace (group id) job belongs to, '' for none: the one the server
// found it in now, else the one it was set to
export function jobWorkspace(job: Job): string {
  return job.workspaceNow || job.workspace || ''
}

// asks without those about a job of a hidden workspace (its text may name
// the project, and the job is not shown to open). An ask with no job, or
// about a job not in jobs, is kept.
export function visibleAsks<T extends { job?: string }>(
  asks: T[],
  jobs: readonly Job[],
  hidden: ReadonlySet<string>,
): T[] {
  if (hidden.size === 0) return asks
  const hiddenJobs = new Set(
    jobs.filter((j) => hidden.has(jobWorkspace(j))).map((j) => j.id),
  )
  return asks.filter((a) => !a.job || !hiddenJobs.has(a.job))
}

// What a workspace is called: its group's name, else its id as the server
// keeps it (a group closed since, or not in the snapshot yet)
export function workspaceName(
  id: string,
  groups: readonly { id: string; name: string }[] = [],
): string {
  return visibleUnsafe(groups.find((g) => g.id === id)?.name || id)
}

// jobs split by workspace, in the order of order (the groups' ids), then
// the workspaces order does not name as they come, then the jobs with none
// ('' as their workspace); each keeps the jobs' order
export function jobsByWorkspace(
  jobs: readonly Job[],
  order: readonly string[] = [],
): { workspace: string; jobs: Job[] }[] {
  const by = new Map<string, Job[]>()
  for (const j of jobs) {
    const ws = jobWorkspace(j)
    const list = by.get(ws)
    if (list) list.push(j)
    else by.set(ws, [j])
  }
  const ids = [
    ...order.filter((id) => id && by.has(id)),
    ...[...by.keys()].filter((id) => id && !order.includes(id)),
  ]
  if (by.has('')) ids.push('')
  return ids.map((workspace) => ({
    workspace,
    jobs: by.get(workspace) as Job[],
  }))
}

// The jobs whose after names job: those that wait on it, however done
export function jobsNeeding(job: Job, jobs: readonly Job[]): Job[] {
  return jobs.filter((j) => j.after?.includes(job.id))
}

// The unfinished jobs whose after names job: those its being done lets go
// on (a finished one waits on nothing any more)
export function jobUnlocks(job: Job, jobs: readonly Job[]): Job[] {
  return jobsNeeding(job, jobs).filter((j) => !jobFinished(j.state))
}

// The unfinished jobs joined to id by what they wait on, however far and both
// ways, in the order they run: each after those it waits on, else as they
// come. Empty when id is finished or gone.
export function chainOf(jobs: readonly Job[], id: string): Job[] {
  const open = new Map(
    jobs.filter((j) => !jobFinished(j.state)).map((j) => [j.id, j]),
  )
  const before = (j: Job) => (j.after ?? []).filter((a) => open.has(a))
  const joined = new Set<string>()
  const stack = open.has(id) ? [id] : []
  while (stack.length > 0) {
    const cur = stack.pop() as string
    if (joined.has(cur)) continue
    joined.add(cur)
    stack.push(...before(open.get(cur) as Job))
    for (const j of open.values()) if (j.after?.includes(cur)) stack.push(j.id)
  }
  let left = [...open.values()].filter((j) => joined.has(j.id))
  const chain: Job[] = []
  const placed = new Set<string>()
  while (left.length > 0) {
    // A cycle, which only a machine's broken ledger holds, goes as it comes
    const next =
      left.find((j) => before(j).every((a) => placed.has(a))) ?? left[0]
    chain.push(next)
    placed.add(next.id)
    left = left.filter((j) => j !== next)
  }
  return chain
}

// job's run may still be proposed, changed or approved: no agent has it yet
export function runOpen(job: Job): boolean {
  return job.state === 'todo' && !job.agent && !job.dispatch?.lease
}

// job's run waits for the user's approval, and the server would take it
export function runApprovable(job: Job): boolean {
  const v = job.runView
  return (
    !!job.run && runOpen(job) && !v?.approved && !v?.unsupported && !v?.blocked
  )
}

// Why the server would not take an approval of job's run now, as the code of
// the error it answers with (derived: a schedule's or a trigger's job, which is
// approved with that one only); null when it would. For a job whose run is open
// (runOpen) and not approved yet.
export function runApproveBlock(job: Job): string | null {
  if (!job.run) return 'run_none'
  if (job.runView?.blocked) return job.runView.blocked
  if (job.runView?.unsupported) return 'run_unsupported'
  return job.run.approvedFrom ? 'derived' : null
}

// The chain of id when there is something in it to approve: two jobs at
// least, one of them with a run not approved yet; else none
export function chainToApprove(jobs: readonly Job[], id: string): Job[] {
  const chain = chainOf(jobs, id)
  return chain.length > 1 &&
    chain.some((j) => runOpen(j) && j.run && !j.runView?.approved)
    ? chain
    : []
}

// The waits for a job that end once the user lets the next jobs go on from it:
// its check did not pass, nobody checked it, its work changed since the check
// passed, or whether it did cannot be read
const LET_GO: ReadonlySet<string> = new Set([
  'check_failed',
  'user',
  'changed',
  'unread',
])

// The jobs that would go on from job's work but wait for the user to let
// them
export function jobsHeldBy(job: Job, jobs: readonly Job[]): Job[] {
  return jobs.filter((j) =>
    j.autoWaits?.some((w) => w.job === job.id && LET_GO.has(w.reason)),
  )
}

// Whether job is waited for only because Termote cannot read it: its check may
// still count
export function heldUnread(job: Job, held: readonly Job[]): boolean {
  return !held.some((j) =>
    j.autoWaits?.some((w) => w.job === job.id && w.reason !== 'unread'),
  )
}

// What the jobs ids name are called, for a list in words: a job's title,
// hiddenLabel for one of a hidden workspace (its title may name the
// project), the bare id of one no longer in jobs
export function jobNames(
  ids: readonly string[],
  jobs: readonly Job[],
  hidden: ReadonlySet<string>,
  hiddenLabel: string,
): string[] {
  return ids.map((id) => {
    const j = jobs.find((x) => x.id === id)
    if (!j) return visibleUnsafe(id)
    return hidden.has(jobWorkspace(j)) ? hiddenLabel : visibleUnsafe(j.title)
  })
}

// The ids of the jobs that wait on id, however far round: picking one of
// them for id to wait on would make a cycle
export function jobDependents(id: string, jobs: readonly Job[]): Set<string> {
  const found = new Set<string>()
  const stack = [id]
  while (stack.length > 0) {
    const cur = stack.pop() as string
    for (const j of jobs)
      if (!found.has(j.id) && j.after?.includes(cur)) {
        found.add(j.id)
        stack.push(j.id)
      }
  }
  found.delete(id)
  return found
}

export function groupJobs(jobs: readonly Job[]): JobGroups {
  const groups: JobGroups = {
    waiting: [],
    unread: [],
    running: [],
    review: [],
    todo: [],
    finished: [],
  }
  for (const j of jobs) {
    if (!jobFinished(j.state) && j.live.status === 'blocked') {
      groups.waiting.push(j)
      continue
    }
    switch (j.state) {
      case 'active':
        if (j.live.unread) groups.unread.push(j)
        else groups.running.push(j)
        break
      case 'review':
      case 'todo':
        groups[j.state].push(j)
        break
      default:
        groups.finished.push(j)
    }
  }
  // Each open column by priority; the finished ones keep their order
  groups.waiting = sortByPriority(groups.waiting)
  groups.unread = sortByPriority(groups.unread)
  groups.running = sortByPriority(groups.running)
  groups.review = sortByPriority(groups.review)
  groups.todo = sortTodo(groups.todo)
  return groups
}

// The grants of job still in force at now (server time, ms)
export function activeGrants(job: Job, now: number): JobGrant[] {
  return (job.grants ?? []).filter(
    (g) => !g.revoked && Date.parse(g.expires) > now,
  )
}

// How long a grant has left at now (server time, ms): "Ends in 12 min"
export function grantLeft(
  expires: string,
  now: number,
  t: Translate<MessageKey>,
): string {
  const min = Math.max(1, Math.ceil((Date.parse(expires) - now) / 60_000))
  return min < 60
    ? t('jobs.grant.leftMinutes', { n: min })
    : t('jobs.grant.leftHours', { n: Math.floor(min / 60) })
}

// What a grant lets the orchestrator answer: "Run: pnpm test", "Edit files",
// or the server send: "Send failed checks to the agent"
export function grantLabel(g: JobGrant, t: Translate<MessageKey>): string {
  if (g.kind === 'bash')
    return t('jobs.grant.runLabel', { prefix: visibleUnsafe(g.prefix ?? '') })
  if (g.kind === 'review') return t('jobs.grant.reviewLabel')
  return g.kind === 'ci' ? t('jobs.grant.ciLabel') : t('jobs.grant.editLabel')
}

// How much of a grant was used: "used 2 times", or for a ci or review
// grant "sent 1 of 3 times"
export function grantUsed(g: JobGrant, t: Translate<MessageKey>): string {
  const used = g.uses?.length ?? 0
  return g.kind === 'ci' || g.kind === 'review'
    ? t('jobs.grant.rounds', { used, most: CI_ROUNDS })
    : t('jobs.grant.uses', { count: used })
}

// How many times a ci or review grant sends (server/job_ci_send.go's
// maxCIRounds)
export const CI_ROUNDS = 3

// The pane a job's agent runs in, as the card names it
// Who gave job, for its card and details: the pane here that started (else
// made) it, with its id for the Plan's filter, gone once its agent no longer
// runs; or the Termote whose orchestrator made or started it on this machine
// (an origin key: which one, the page cannot tell, as a machine opened loads
// the page from it). Undefined for a job of the user, a CLI or a machine,
// and on a view-only device.
export type JobAssigner =
  | { kind: 'pane'; ref: string; paneId?: string }
  | { kind: 'gone' }
  | { kind: 'origin' }

export function jobAssignedBy(job: Job): JobAssigner | undefined {
  const owner = job.owners?.[0]
  if (owner)
    return owner.status === 'running'
      ? {
          kind: 'pane',
          ref: visibleUnsafe(owner.ref || owner.paneId || ''),
          paneId: owner.paneId,
        }
      : { kind: 'gone' }
  if ([job.startedBy, job.createdBy].some((k) => k?.startsWith('origin:')))
    return { kind: 'origin' }
  return undefined
}

export function jobPaneRef(job: Job): string {
  return visibleUnsafe(
    job.live.ref ||
      job.live.paneId ||
      job.agent?.ref ||
      job.agent?.paneId ||
      '',
  )
}

// The pane of an agent the job keeps (its own, or the one a grant is pinned
// to): as the job's live pane is named now while it is that one, else as
// recorded
export function jobAgentRef(job: Job, agent: JobAgent): string {
  const now = job.live.paneId === agent.paneId ? job.live.ref : undefined
  return visibleUnsafe(now || agent.ref || agent.paneId)
}

// REPO_ITEM_PATH: /<owner>/<repo>/<pull|issues>/<n>, the only path of a
// pull request or an issue link
const REPO_ITEM_PATH = /^\/[^/]+\/[^/]+\/(pull|issues)\/([1-9][0-9]*)$/

// url when it is an https link to the pull request or issue (kind) n of repo
// (host/owner/name), else undefined. The server keeps such links only, but
// through Machines the ledger is the machine's JSON, which a hostile machine
// writes as it likes: a link to another host would pass for that repo's.
function safeRepoItemUrl(
  url: string | undefined,
  kind: 'pull' | 'issues',
  n: number,
  repo: string,
): string | undefined {
  if (!url) return undefined
  let u: URL
  try {
    u = new URL(url)
  } catch {
    return undefined
  }
  if (u.protocol !== 'https:' || u.username || u.password || u.search || u.hash)
    return undefined
  const m = REPO_ITEM_PATH.exec(u.pathname)
  if (!m || m[1] !== kind || Number(m[2]) !== n) return undefined
  return `${u.host}${u.pathname}`.toLowerCase() ===
    `${repo}/${kind}/${n}`.toLowerCase()
    ? url
    : undefined
}

// A pull request's number as its row shows it: with its repository in front
// when that is not on github.com, so a link a machine's ledger points at
// another host never reads as a github.com repository's
export function prRef(pr: { repo: string; number: number }): string {
  const parts = pr.repo.split('/')
  return parts.length === 3 && parts[0].toLowerCase() !== 'github.com'
    ? `${pr.repo}#${pr.number}`
    : `#${pr.number}`
}

// url when it is an https link to pull request n of repo, else undefined
export function safePRUrl(
  url: string | undefined,
  n: number,
  repo: string,
): string | undefined {
  return safeRepoItemUrl(url, 'pull', n, repo)
}

// The issue's url when it is an https link to that issue of its repo, else
// undefined
export function safeIssueUrl(issue: JobIssue): string | undefined {
  return safeRepoItemUrl(issue.url, 'issues', issue.number, issue.repo)
}

// An issue as owner/repo#n (host/owner/repo cut to its last two parts)
export function issueShort(issue: Pick<JobIssue, 'repo' | 'number'>): string {
  const parts = issue.repo.split('/')
  return parts.length === 3
    ? `${parts[1]}/${parts[2]}#${issue.number}`
    : `#${issue.number}`
}

// issueShort as a link's text: with its host in front when that is not
// github.com, so a link a machine's ledger points at another host never
// reads as that owner/repo of github.com
export function issueRef(issue: Pick<JobIssue, 'repo' | 'number'>): string {
  const host = issue.repo.split('/')[0]
  const short = issueShort(issue)
  return host.toLowerCase() === 'github.com' || short.startsWith('#')
    ? short
    : `${host}/${short}`
}

// How a job's pull requests stand with its issue: those of its repository
// that close it when merged (closing, not closed ones), and missing, a job
// for review with an open pull request none of which closes it
// (server/job_issue.go's issueLink)
export function issueLink(job: Job): { closing: number[]; missing: boolean } {
  const issue = job.issue
  if (!issue || !job.ci?.prs) return { closing: [], missing: false }
  const repo = issue.repo.toLowerCase()
  let open = false
  const closing: number[] = []
  for (const pr of job.ci.prs) {
    if (pr.repo.toLowerCase() !== repo) continue
    open ||= pr.state === 'open'
    if (pr.state !== 'closed' && pr.closes?.includes(issue.number))
      closing.push(pr.number)
  }
  return {
    closing,
    missing: closing.length === 0 && open && job.state === 'review',
  }
}

const DAY_MS = 86_400_000
// A finished job this close to its keep time is marked on its row
export const EXPIRY_WARN_MS = 3 * DAY_MS

// When a finished job may go: the server drops one not changed for
// finishedKeepMs at the next write to the ledger (a change to the job keeps
// it), so this tells how far that is, never a date. soon: within
// EXPIRY_WARN_MS, in whole days rounded up; due: past it, gone at the next
// write. null when the job is unfinished, its time unreadable, the time far
// off or the server keeps no limit.
export type JobExpiry = { kind: 'soon'; days: number } | { kind: 'due' }

export function jobExpiry(
  job: Job,
  finishedKeepMs: number | null,
  now: number,
): JobExpiry | null {
  if (finishedKeepMs === null || !jobFinished(job.state)) return null
  const at = Date.parse(job.updated)
  if (Number.isNaN(at)) return null
  const left = at + finishedKeepMs - now
  if (left <= 0) return { kind: 'due' }
  if (left > EXPIRY_WARN_MS) return null
  return { kind: 'soon', days: Math.ceil(left / DAY_MS) }
}
