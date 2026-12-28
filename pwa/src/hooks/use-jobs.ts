import { useEffect, useMemo, useSyncExternalStore } from 'react'
import { apiBase } from '../utils/api-base'
import { jobFinished, visibleAsks } from '../utils/jobs'
import { olderMachine } from '../utils/machine-version'
import { type Orchestration, orchestratorsByPane } from '../utils/orchestrators'
import { unanswered } from '../utils/settled-save'
import { followOverview } from './use-agent-overview'
import {
  type Ask,
  answerAsk,
  approveJobRuns,
  confirmFinishEnv,
  createGrant,
  createJob,
  deleteJob,
  dismissAsk,
  dismissFinishEnv,
  fetchAsks,
  fetchJobs,
  finishJobByUser,
  type GrantKind,
  type Job,
  type JobCIAction,
  type JobField,
  type JobOrderChange,
  type JobRunChange,
  type JobState,
  jobCI,
  jobRunAction,
  type RemoteOwned,
  RequestError,
  revokeGrant,
  updateJob,
} from './use-mux-api'
import { teardownAllowance } from './use-worktree-setup'

// The job ledger (/api/mux/jobs?all=1) and the orchestrators' questions
// (/api/mux/asks), read right after each read of the agent overview
// (use-agent-overview.ts): the same timer, stopped with it while the page is
// hidden. One copy, shared by every reader.

export interface JobsState {
  jobs: Job[]
  // Nothing can be changed here: a newer Termote saved the ledger, or this
  // device is view-only
  readOnly: boolean
  // This browser may give and end grants (signed in with the password or a
  // full paired device)
  canGrant: boolean
  // The server follows the jobs' pull requests (never in a container)
  ciAvailable: boolean
  // The fields beyond the first ones the server takes: the editors of the
  // others, and the workspace filter, are hidden
  jobFields: JobField[]
  // How long a finished job not changed is kept (ms) and how many jobs the
  // ledger holds; null when the server does not say (it prunes nothing then
  // or is older). A failed read keeps the last ones.
  finishedKeepMs: number | null
  jobsMax: number | null
  // Server time minus this device's (ms), from the last read
  clockOffset: number
  loaded: boolean
  // The last read failed; the jobs are the last ones read
  error: boolean
  // The server keeps no ledger (an older Termote, or none could be made):
  // the Plan section is not shown
  unavailable: boolean
  // The machine open in this page runs a Termote from before the ledger:
  // the Plan section asks for an update instead
  outdated: boolean
  // The orchestrators' questions, answered ones too; none from a server
  // that keeps none. A failed read keeps the last ones read.
  asks: Ask[]
  // The asks were read view-only: ids only, no text
  asksReadOnly: boolean
  // This browser may answer a review ask (AskList.canReview)
  asksCanReview: boolean
  // The machine open in this page keeps a ledger but runs a Termote from
  // before the asks: Waiting for you asks for an update instead
  asksOutdated: boolean
  // The machines' jobs the panes here own (none from an older server or a
  // view-only read). A failed read keeps the last ones.
  remoteOwned: RemoteOwned[]
  // Ids of the jobs cleaned up that the server then could not save
  unsavedCleanups: string[]
}

const INITIAL: JobsState = {
  jobs: [],
  readOnly: false,
  canGrant: false,
  ciAvailable: false,
  jobFields: [],
  finishedKeepMs: null,
  jobsMax: null,
  clockOffset: 0,
  loaded: false,
  error: false,
  unavailable: false,
  outdated: false,
  asks: [],
  asksReadOnly: false,
  asksCanReview: false,
  asksOutdated: false,
  remoteOwned: [],
  unsavedCleanups: [],
}

let state = INITIAL
const listeners = new Set<() => void>()
// The readers of the open asks alone (useOpenAsks): they run their own poll
const askListeners = new Set<() => void>()
// Only the latest read lands: one begun before a write would undo it
let readSeq = 0
let askSeq = 0
// When the asks were last read (ms), by either poll
let askReadAt = 0
// When the jobs were last read (ms)
let jobsReadAt = 0
// The server keeps no asks: they are read far less often
let asksMissing = false
let stopFollowing: (() => void) | undefined

function set(next: Partial<JobsState>) {
  state = { ...state, ...next }
  for (const fn of listeners) fn()
  for (const fn of askListeners) fn()
}

// The jobs of the last read, as a list and by id, the keptThrough and
// listHash it gave and the server (or machine) it came from; hash is ''
// once a write changed the jobs held since
let keptJobs: {
  base: string
  through: string
  hash: string
  list: Job[]
  jobs: Map<string, Job>
} | null = null

// list with each job it left out filled in from the one read before at the
// same updated; null when one was not read so
export function fillKept(list: Job[], before: Map<string, Job>): Job[] | null {
  const out: Job[] = []
  for (const j of list) {
    if (!j.kept) {
      out.push(j)
      continue
    }
    const prev = before.get(j.id)
    if (!prev || prev.updated !== j.updated) return null
    const { kept: _, ...rest } = j
    out.push({
      ...rest,
      prompt: prev.prompt,
      note: prev.note,
    })
  }
  return out
}

// Reads the jobs and the asks again, each on its own: a failed read of the
// asks never touches the jobs. Never rejects.
export async function reloadJobs(): Promise<void> {
  await Promise.all([readJobs(), reloadAsks()])
}

// The whole ledger is read every few seconds: an unchanged one comes as
// only that, and the jobs not changed since the last read come without
// their prompt and note, filled in from it
async function readJobs(): Promise<void> {
  const id = ++readSeq
  jobsReadAt = Date.now()
  try {
    const base = apiBase()
    // Read before the request: another read may replace it meanwhile
    const before = keptJobs?.base === base ? keptJobs : null
    let list = await fetchJobs(before?.through ?? '', before?.hash ?? '')
    // Unchanged answers only the hash sent, which named before's list (a
    // write clears it)
    let jobs = list.unchanged
      ? before?.list
      : before
        ? fillKept(list.jobs, before.jobs)
        : list.jobs
    // A job left out that was not read whole before: read everything
    if (!jobs) {
      list = await fetchJobs()
      jobs = list.jobs
    }
    if (id !== readSeq) return
    const server = Date.parse(list.serverNow)
    const clockOffset = Number.isNaN(server) ? 0 : server - Date.now()
    const ok = {
      loaded: true,
      error: false,
      unavailable: false,
      outdated: false,
    }
    if (list.unchanged) {
      set({ jobs, clockOffset, ...ok })
      return
    }
    keptJobs =
      list.keptThrough || list.listHash
        ? {
            base,
            through: list.keptThrough,
            hash: list.listHash,
            list: jobs,
            jobs: new Map(jobs.map((j) => [j.id, j])),
          }
        : null
    set({
      jobs,
      readOnly: list.readOnly,
      canGrant: list.canGrant,
      ciAvailable: list.ciAvailable,
      // None from a list without them
      jobFields: list.jobFields ?? [],
      finishedKeepMs: list.finishedKeepMs ?? null,
      jobsMax: list.jobsMax ?? null,
      remoteOwned: list.remoteOwned ?? [],
      clockOffset,
      ...ok,
    })
  } catch (err) {
    if (id !== readSeq) return
    const outdated = olderMachine(err)
    const unavailable =
      !outdated &&
      err instanceof RequestError &&
      (err.status === 404 || err.code === 'jobs_unavailable')
    set({ error: true, unavailable, outdated })
  }
}

// Reads the asks again. A server without them (404, an older Termote) or
// without a ledger has none. Never rejects.
async function reloadAsks(): Promise<void> {
  const id = ++askSeq
  askReadAt = Date.now()
  try {
    const list = await fetchAsks()
    if (id !== askSeq) return
    const found = asksMissing
    asksMissing = false
    // The asks' own poll was waiting a minute
    if (found) rescheduleAsks()
    set({
      asks: list.asks,
      asksReadOnly: list.readOnly,
      asksCanReview: list.canReview,
      asksOutdated: false,
    })
  } catch (err) {
    if (id !== askSeq) return
    if (
      err instanceof RequestError &&
      (err.status === 404 || err.code === 'jobs_unavailable')
    ) {
      asksMissing = true
      set({ asks: [], asksReadOnly: false, asksOutdated: olderMachine(err) })
    }
  }
}

// The asks alone, read for the screens outside the overview (the badge on
// its button, the questions in an orchestrator's chat): every poll period
// while the page is shown, unless the overview's poll reads them; a minute
// apart from a server that keeps none.
// The overview's own period (OVERVIEW_POLL)
const ASKS_POLL = 5000
const ASKS_MISSING_POLL = 60_000
// How long after the overview's poll read the asks they are left to it: its
// next read is due by then even when it is slow to answer
const ASKS_LEFT_TO_OVERVIEW = 2 * ASKS_POLL
// Until when (ms) the asks are left to the overview's poll
let askLeftUntil = 0
let askTimer: ReturnType<typeof setTimeout> | undefined

function askPeriod() {
  return asksMissing ? ASKS_MISSING_POLL : ASKS_POLL
}

function scheduleAsks(wait = askPeriod()) {
  clearTimeout(askTimer)
  askTimer = askListeners.size
    ? setTimeout(() => void pollAsks(), wait)
    : undefined
}

// How long until the asks' own poll is to read them (ms), 0 when it is now
function untilAsksDue() {
  const wait = Math.max(askReadAt + askPeriod(), askLeftUntil) - Date.now()
  // A timer may fire a little early
  return wait > 250 ? wait : 0
}

// Sets the timer again after what it was set from changed. A poll that is
// reading sets it itself once answered: a second one beside it would drop
// that answer.
function rescheduleAsks() {
  if (!polling && askListeners.size > 0) scheduleAsks(untilAsksDue())
}

// The overview's poll reads the jobs and the asks. One slower than the asks'
// own (Settings) leaves them to that one between two of its reads.
function readWithOverview(period: number): Promise<void> {
  askLeftUntil = period <= ASKS_POLL ? Date.now() + ASKS_LEFT_TO_OVERVIEW : 0
  return reloadJobs()
}

// The readers of the open asks that leave out those of hidden workspaces:
// the jobs tell an ask's workspace, so the asks' poll reads them too while
// the overview's does not
let askJobReaders = 0
const NO_IDS: ReadonlySet<string> = new Set()
const NO_JOBS: Job[] = []

// An ask shown is about a job: only then do the jobs matter to its
// readers. Shown: an open one, or an answer still on its way (or given up
// on), which the chat lists too.
function asksNeedJobs() {
  return (
    askJobReaders > 0 &&
    listeners.size === 0 &&
    state.asks.some(
      (a) =>
        !!a.job &&
        (a.state === 'open' ||
          a.delivery === 'pending' ||
          a.delivery === 'undeliverable'),
    )
  )
}

// The readers of the orchestrators (useOrchestrators): the jobs tell which
// pane owns one, so the asks' poll reads them too, every
// ORCHESTRATOR_JOBS_POLL, while the overview's does not
let orchestratorReaders = 0
export const ORCHESTRATOR_JOBS_POLL = 15_000

function orchestratorsNeedJobs() {
  return (
    orchestratorReaders > 0 &&
    listeners.size === 0 &&
    // A view-only device is told no owner
    !state.asksReadOnly &&
    Date.now() - jobsReadAt >= ORCHESTRATOR_JOBS_POLL - 250
  )
}

// A poll is reading: it reads the jobs after the asks if they are due
let polling = false

async function pollAsks() {
  // A hidden page reads nothing; it reads again once shown
  if (!document.hidden) {
    if (untilAsksDue() > 0) {
      rescheduleAsks()
      return
    }
    polling = true
    try {
      await reloadAsks()
      if (asksNeedJobs() || orchestratorsNeedJobs()) await readJobs()
    } finally {
      polling = false
    }
  }
  scheduleAsks()
}

function onAsksVisibility() {
  if (!document.hidden) void pollAsks()
}

function subscribeAsks(fn: () => void) {
  askListeners.add(fn)
  if (askListeners.size === 1) {
    document.addEventListener('visibilitychange', onAsksVisibility)
    void pollAsks()
  }
  return () => {
    askListeners.delete(fn)
    if (askListeners.size === 0) {
      clearTimeout(askTimer)
      askTimer = undefined
      document.removeEventListener('visibilitychange', onAsksVisibility)
    }
  }
}

export interface OpenAsks {
  // The asks not answered yet, oldest first as the server keeps them
  open: Ask[]
  // Those answered or dismissed in the PWA and not typed into the asker's
  // box yet (the server lists them with the open ones), for the chat of the
  // pane that asked; never counted with the open ones
  answered: Ask[]
  // Read view-only: ids only, no text
  readOnly: boolean
  // May answer a review ask
  canReview: boolean
}

// The open asks, read on their own while a reader is shown. A view-only
// device learns how many wait, never what they ask. Those about a job of a
// hidden workspace (hidden: the groups' ids) are left out.
export function useOpenAsks(hidden: ReadonlySet<string> = NO_IDS): OpenAsks {
  const s = useSyncExternalStore(subscribeAsks, get)
  const hiding = hidden.size > 0
  const { asks, asksReadOnly, asksCanReview } = s
  // A write of a job changes the list only while it can hide an ask
  const jobs = hiding ? s.jobs : NO_JOBS
  useEffect(() => {
    if (!hiding) return
    askJobReaders++
    return () => {
      askJobReaders--
    }
  }, [hiding])
  return useMemo(
    () => ({
      open: visibleAsks(
        asks.filter((a) => a.state === 'open'),
        jobs,
        hidden,
      ),
      answered: visibleAsks(
        asks.filter((a) => a.state !== 'open'),
        jobs,
        hidden,
      ),
      readOnly: asksReadOnly,
      canReview: asksCanReview,
    }),
    [asks, asksReadOnly, asksCanReview, jobs, hidden],
  )
}

const NO_ORCHESTRATORS: ReadonlyMap<string, Orchestration> = new Map()

// The panes that orchestrate now, by pane id (orchestratorsByPane), read
// with the open asks while a reader is shown, the jobs every
// ORCHESTRATOR_JOBS_POLL while the overview is closed. None on a view-only
// device. Those of hidden workspaces (hidden: the groups' ids) are left out.
export function useOrchestrators(
  hidden: ReadonlySet<string> = NO_IDS,
): ReadonlyMap<string, Orchestration> {
  const s = useSyncExternalStore(subscribeAsks, get)
  useEffect(() => {
    orchestratorReaders++
    // Not reading now, the asks' poll reads the jobs only at its next
    // period: read them at once, the asks being known (view-only or not)
    if (!polling && !document.hidden && orchestratorsNeedJobs()) void readJobs()
    return () => {
      orchestratorReaders--
    }
  }, [])
  const { jobs, asks, remoteOwned, asksReadOnly } = s
  return useMemo(
    () =>
      asksReadOnly
        ? NO_ORCHESTRATORS
        : orchestratorsByPane(jobs, asks, remoteOwned, hidden),
    [jobs, asks, remoteOwned, asksReadOnly, hidden],
  )
}

function subscribe(fn: () => void) {
  listeners.add(fn)
  if (listeners.size === 1) stopFollowing = followOverview(readWithOverview)
  return () => {
    listeners.delete(fn)
    if (listeners.size === 0) {
      stopFollowing?.()
      stopFollowing = undefined
      // The asks' own poll goes on a period after the last read
      askLeftUntil = 0
      rescheduleAsks()
    }
  }
}

const get = () => state

// The ledger, read while the agent overview polls (call useAgentOverview
// too, before this).
export function useJobs(): JobsState {
  return useSyncExternalStore(subscribe, get)
}

// The jobs held are no longer the list the last read's hash named: the
// next read sends none and gets the whole list
function forgetHash() {
  if (keptJobs) keptJobs = { ...keptJobs, hash: '' }
}

// Puts the job a write answered with in place of the one held, so the
// screen shows it before the next read.
function put(job: Job) {
  readSeq++
  forgetHash()
  const at = state.jobs.findIndex((j) => j.id === job.id)
  set({
    jobs:
      at === -1
        ? [...state.jobs, job]
        : state.jobs.map((j, i) => (i === at ? job : j)),
    // Saved as finished now, whatever its cleanup could not save before
    unsavedCleanups: jobFinished(job.state)
      ? state.unsavedCleanups.filter((id) => id !== job.id)
      : state.unsavedCleanups,
  })
}

// A write's refusal for its caller to explain; a job changed or removed
// elsewhere is read again first, so what the user looks at next is current.
async function write<T>(run: () => Promise<T>): Promise<T> {
  try {
    return await run()
  } catch (err) {
    if (
      err instanceof RequestError &&
      (err.code === 'job_conflict' ||
        err.code === 'job_not_found' ||
        err.code === 'run_changed' ||
        err.code === 'runs_refused' ||
        err.code === 'grant_not_found')
    )
      await reloadJobs()
    throw err
  }
}

const saved = async (job: Promise<Job>) => {
  const j = await job
  put(j)
  return j
}

// Adds a todo job. Throws RequestError.
export function addJob(
  j: {
    title?: string
    prompt?: string
    note?: string
    issue?: number
  } & JobOrderChange,
): Promise<Job> {
  return write(() => saved(createJob(j)))
}

// Changes job as it was read. Throws RequestError (job_conflict after
// reading the jobs again).
export function changeJob(
  job: Job,
  change: JobOrderChange & {
    issue?: number | null
    title?: string
    prompt?: string
    note?: string
    state?: JobState
    pane?: string
    run?: JobRunChange
  },
): Promise<Job> {
  return write(() =>
    saved(updateJob(job.id, { ...change, updated: job.updated })),
  )
}

// Removes job as it was read. Throws RequestError.
export function removeJob(job: Job): Promise<void> {
  return write(async () => {
    await deleteJob(job.id, job.updated)
    readSeq++
    forgetHash()
    set({ jobs: state.jobs.filter((j) => j.id !== job.id) })
  })
}

// Attaches and detaches pull requests of job by number. Throws
// RequestError (job_invalid).
export function pinJobPRs(
  job: Job,
  addPrs: number[],
  removePrs: number[],
): Promise<Job> {
  return write(() =>
    saved(updateJob(job.id, { addPrs, removePrs, updated: job.updated })),
  )
}

// Reads job's pull requests again (refresh), sends their failed checks
// (send) or their reviews (send_review) to its agent; queued: the agent was
// working. Throws RequestError.
export function runJobCI(
  job: Job,
  action: JobCIAction,
): Promise<{ job: Job; queued: boolean }> {
  return write(async () => {
    const r = await jobCI(job.id, action)
    put(r.job)
    return r
  })
}

// Gives job's agent a grant. Throws RequestError.
export function grantJob(
  job: Job,
  g: { kind: GrantKind; prefix?: string; minutes?: number; bots?: string[] },
): Promise<Job> {
  return write(() => saved(createGrant(job.id, g)))
}

// Ends a grant of job. Throws RequestError.
export function revokeJobGrant(job: Job, grantId: string): Promise<Job> {
  return write(() => saved(revokeGrant(job.id, grantId)))
}

// Turns the check of run, job's, on or off, the rest of it as it is; the run
// then waits for a new approval. Throws RequestError.
export function setJobCheck(
  job: Job,
  run: NonNullable<Job['run']>,
  check: boolean,
): Promise<Job> {
  return setJobAfterCheck(job, run, check, !!run.afterCheck)
}

// setJobCheck that also sets whether job goes on from the jobs it waits on
// once their check passed. Throws RequestError.
export function setJobAfterCheck(
  job: Job,
  run: NonNullable<Job['run']>,
  check: boolean,
  afterCheck: boolean,
): Promise<Job> {
  return changeJob(job, {
    run: {
      kind: run.kind,
      ...(run.mode ? { mode: run.mode } : {}),
      ...(run.worktree
        ? {
            branch: run.worktree.branch,
            ...(run.worktree.base ? { base: run.worktree.base } : {}),
          }
        : {}),
      ...(run.setup ? { setup: run.setup } : {}),
      ...(check ? { check } : {}),
      ...(afterCheck ? { afterCheck } : {}),
    },
  })
}

// Has the jobs ids names go on from one another once checked (on: each is
// checked, and starts once those it waits on passed), or wait until they are
// done again (their check stays), one after the other, then reads the jobs
// again: what an approval covers is then the server's. Throws RequestError
// at the first refusal; those before it are changed.
export async function setChainAfterCheck(
  ids: readonly string[],
  on: boolean,
): Promise<void> {
  try {
    for (const id of ids) {
      const job = state.jobs.find((j) => j.id === id)
      if (!job?.run) continue
      const check = on || !!job.run.check
      const afterCheck = on && (!!job.after?.length || !!job.run.afterCheck)
      if (check !== !!job.run.check || afterCheck !== !!job.run.afterCheck)
        await setJobAfterCheck(job, job.run, check, afterCheck)
    }
  } finally {
    await reloadJobs()
  }
}

// Approves the runs of jobs as the user read them, all or none. Throws
// RequestError, the jobs read again first when they may have changed or the
// call got no answer.
export async function approveRuns(jobs: readonly Job[]): Promise<void> {
  try {
    for (const j of await write(() => approveJobRuns(jobs))) put(j)
  } catch (err) {
    if (unanswered(err)) await reloadJobs()
    throw err
  }
}

// Approves job's run as the user read it, or has Termote try its start
// again after it gave up. Throws RequestError.
// A call without an answer may have gone through: the jobs are read again.
export async function runJob(job: Job, op: 'approve' | 'retry'): Promise<Job> {
  const digest = job.runView?.digest ?? ''
  try {
    return await write(() =>
      saved(
        job.run?.afterCheck
          ? jobRunAction(
              job.id,
              op,
              job.updated,
              digest,
              job.run.check ? job.runView?.checkSum : undefined,
              job.after ?? [],
            )
          : job.run?.check
            ? jobRunAction(
                job.id,
                op,
                job.updated,
                digest,
                job.runView?.checkSum,
              )
            : job.runView?.folder && op === 'approve'
              ? jobRunAction(
                  ...([job.id, op, job.updated, digest] as const),
                  ...([undefined, undefined, job.runView.folder] as const),
                )
              : jobRunAction(job.id, op, job.updated, digest),
      ),
    )
  } catch (err) {
    if (unanswered(err)) await reloadJobs()
    throw err
  }
}

// What a cleanup answered: what it closed and removed is gone even when the
// server could not save the job after it, which is told apart then.
function cleanedUp({ job, saved }: { job: Job; saved: boolean }): Job {
  put(job)
  if (!saved) set({ unsavedCleanups: [...state.unsavedCleanups, job.id] })
  return job
}

function subscribeJobs(fn: () => void) {
  listeners.add(fn)
  return () => {
    listeners.delete(fn)
  }
}

// Job id was cleaned up, but the server could not save what became of it.
export function useCleanupUnsaved(id: string): boolean {
  return useSyncExternalStore(subscribeJobs, () =>
    state.unsavedCleanups.includes(id),
  )
}

// A cleanup of job id waits for the user's yes, as the last read has it.
export function cleanupWaits(id: string): boolean {
  return state.jobs.some((j) => j.id === id && !!j.envConfirm)
}

// Runs the cleanup of job the orchestrator asked for, its ignored .env
// files deleted and its other idle tabs closed with the worktree. A refusal
// reads the jobs again: what to confirm may have changed. Throws
// RequestError.
export async function confirmJobEnv(job: Job): Promise<Job> {
  try {
    // The worktree's teardown runs first, for up to its timeout
    const teardownMs = job.worktree
      ? await teardownAllowance(job.worktree.groupId)
      : 0
    const r = await confirmFinishEnv(
      job.id,
      job.updated,
      job.envConfirm?.files ?? [],
      (job.envConfirm?.tabs ?? []).map((t) => t.key),
      teardownMs,
      job.envConfirm?.id,
    )
    return cleanedUp(r)
  } catch (err) {
    await reloadJobs()
    throw err
  }
}

// Closes the tab and removes the worktree job left (its cleanup), as the
// user read it: a job in review is done. A refusal reads the jobs again: it
// may wait for one more yes (envConfirm), or something changed. Throws
// RequestError.
export async function cleanUpJob(job: Job): Promise<Job> {
  try {
    const removeWorktree = !!job.cleanup?.worktree
    // The worktree's teardown runs first, for up to its timeout
    const teardownMs = removeWorktree
      ? await teardownAllowance(job.worktree?.groupId)
      : 0
    const done = await finishJobByUser(
      job.id,
      {
        updated: job.updated,
        close: !!job.cleanup?.tab,
        removeWorktree,
        agent: !!job.live.status && job.live.status !== 'gone',
        readTs: job.live.lastTs ?? '',
      },
      teardownMs,
    )
    return cleanedUp(done)
  } catch (err) {
    await reloadJobs()
    throw err
  }
}

// Drops the cleanup of job waiting for the user's yes. Throws RequestError.
export function dismissJobEnv(job: Job): Promise<Job> {
  return write(() => saved(dismissFinishEnv(job.id)))
}

// The job held now by id, or the one given when it is gone: a sheet opened
// on a job shows it as the last read has it.
export function useCurrentJob(job: Job): Job {
  const { jobs } = useJobs()
  return jobs.find((j) => j.id === job.id) ?? job
}

// Answers ask as it was read, with a choice (1-based) or text (a review:
// its choice and an optional note as text); the ask is shown answered at
// once. queued: the agent was working and reads it when it is ready;
// delivered false: the server keeps it and types it in later. Throws
// RequestError: after ask_conflict, ask_closed or ask_not_found the asks are
// read again first.
export async function answerQuestion(
  ask: Ask,
  answer: { choice: number; text?: string } | { text: string },
): Promise<{ queued: boolean; delivered: boolean }> {
  try {
    const r = await answerAsk(ask.id, { ...answer, updated: ask.updated ?? '' })
    askSeq++
    // Not recorded (the server could not save it), the ask is still open
    // there: the orchestrator has the answer and closes it itself, so it is
    // not offered again until a read says otherwise
    const answered: Ask =
      r.ask?.id === ask.id && r.ask.state === 'answered'
        ? r.ask
        : { ...ask, state: 'answered' }
    set({
      asks: state.asks.map((a) => (a.id === ask.id ? answered : a)),
    })
    return { queued: r.queued, delivered: r.delivered !== false }
  } catch (err) {
    await reloadAsksAfter(err)
    throw err
  }
}

// Dismisses ask as it was read: the ask is shown dismissed at once.
// Throws RequestError: after ask_conflict, ask_closed or ask_not_found the
// asks are read again first.
export async function dismissQuestion(ask: Ask): Promise<void> {
  try {
    const r = await dismissAsk(ask.id, ask.updated ?? '')
    askSeq++
    const dismissed: Ask =
      r.ask?.id === ask.id && r.ask.state === 'dismissed'
        ? r.ask
        : { ...ask, state: 'dismissed' }
    set({
      asks: state.asks.map((a) => (a.id === ask.id ? dismissed : a)),
    })
  } catch (err) {
    await reloadAsksAfter(err)
    throw err
  }
}

// Reads the asks again after a refusal that says the one held is stale.
async function reloadAsksAfter(err: unknown) {
  if (
    err instanceof RequestError &&
    (err.code === 'ask_conflict' ||
      err.code === 'ask_closed' ||
      err.code === 'ask_not_found')
  )
    await reloadAsks()
}

// Forgets what was read (tests).
export function resetJobs() {
  stopFollowing?.()
  stopFollowing = undefined
  listeners.clear()
  state = INITIAL
  readSeq = 0
  askSeq = 0
  askReadAt = 0
  askLeftUntil = 0
  jobsReadAt = 0
  orchestratorReaders = 0
  polling = false
  asksMissing = false
  keptJobs = null
  clearTimeout(askTimer)
  askTimer = undefined
  askListeners.clear()
  document.removeEventListener('visibilitychange', onAsksVisibility)
}
