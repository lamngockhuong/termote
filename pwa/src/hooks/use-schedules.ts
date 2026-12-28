import { useSyncExternalStore } from 'react'
import { refusedByOlderMachine } from '../utils/machine-version'
import {
  type NewEntry,
  oneLine,
  onWorkspace,
  revision,
  settleSave,
  unanswered,
} from '../utils/settled-save'
import { trailOverview } from './use-agent-overview'
import { reloadJobs } from './use-jobs'
import {
  createSchedule,
  deleteSchedule,
  dismissScheduleProposal,
  fetchSchedules,
  RequestError,
  type Schedule,
  type ScheduleInput,
  type ScheduleList,
  type ScheduleProposal,
  scheduleMissedAction,
  updateSchedule,
} from './use-mux-api'

// The schedules of the open machine, else this server's, and the proposals
// waiting (/schedules),
// read while the agent overview polls, every SCHEDULES_POLL at most, and
// at once after each change made here. One copy, shared by every reader.

export interface SchedulesState {
  schedules: Schedule[]
  proposals: ScheduleProposal[]
  // A newer Termote saved them: nothing can be changed
  readOnly: boolean
  // This browser may save a schedule and run a missed one
  canGrant: boolean
  // Termote's preamble for the jobs a run makes, as the form shows it
  preamble?: ScheduleList['preamble']
  // Each open workspace's main checkout, where a run without a worktree works
  checkouts?: ScheduleList['checkouts']
  loaded: boolean
  // The last read failed; the schedules are the last ones read
  error: boolean
  // The server keeps none (an older Termote, a container without the
  // ledger) or this device may not read them (view-only): the section is
  // not shown
  unavailable: boolean
  // The open machine runs a Termote that keeps them to its own browsers, or
  // does not know them: to be updated
  outdated: boolean
}

const INITIAL: SchedulesState = {
  schedules: [],
  proposals: [],
  readOnly: false,
  canGrant: false,
  loaded: false,
  error: false,
  unavailable: false,
  outdated: false,
}

// How often the overview's poll reads the schedules again: they change
// at most once a minute on their own
export const SCHEDULES_POLL = 15_000

let state = INITIAL
const listeners = new Set<() => void>()
let stopFollowing: (() => void) | undefined
// Only the latest read lands: one begun before a write would undo it
let readSeq = 0
let readAt = 0
// The schedules removed here: a write's answer that comes after (a create
// that a read showed first, then removed) never puts one back
const removed = new Set<string>()

function set(next: Partial<SchedulesState>) {
  state = { ...state, ...next }
  for (const fn of listeners) fn()
}

// Reads the schedules again. Never rejects: the list read, or
// none when it could not be.
export async function reloadSchedules(): Promise<ScheduleList | undefined> {
  const id = ++readSeq
  readAt = Date.now()
  try {
    const list = await fetchSchedules()
    if (id === readSeq)
      set({
        ...list,
        loaded: true,
        error: false,
        unavailable: false,
        outdated: false,
      })
    return list
  } catch (err) {
    if (id !== readSeq) return
    const outdated = refusedByOlderMachine(err)
    const unavailable =
      !outdated &&
      err instanceof RequestError &&
      (err.status === 404 ||
        err.status === 403 ||
        err.code === 'schedules_unavailable')
    set({ error: true, unavailable, outdated })
  }
}

// The overview's poll: a read once SCHEDULES_POLL has gone by
async function follow(): Promise<void> {
  if (Date.now() - readAt >= SCHEDULES_POLL - 250) await reloadSchedules()
}

function subscribe(fn: () => void) {
  listeners.add(fn)
  if (listeners.size === 1) {
    // A reader shown reads at once, whatever the last read; the overview's
    // poll then reads every SCHEDULES_POLL
    readAt = 0
    stopFollowing = trailOverview(follow)
  }
  return () => {
    listeners.delete(fn)
    if (listeners.size === 0) {
      stopFollowing?.()
      stopFollowing = undefined
    }
  }
}

const get = () => state

// The schedules, read while the agent overview polls (call
// useAgentOverview too, before this).
export function useSchedules(): SchedulesState {
  return useSyncExternalStore(subscribe, get)
}

// Schedule id as last read (a refused write reads them again first)
export function scheduleById(id: string): Schedule | undefined {
  return state.schedules.find((s) => s.id === id)
}

// Puts the schedule a write answered with in place of the one held, unless
// that one is newer (a read that came first already holds a later change).
function put(s: Schedule) {
  if (removed.has(s.id)) return
  const at = state.schedules.findIndex((x) => x.id === s.id)
  if (at !== -1 && revision(state.schedules[at].updated) > revision(s.updated))
    return
  readSeq++
  set({
    schedules:
      at === -1
        ? [...state.schedules, s]
        : state.schedules.map((x, i) => (i === at ? s : x)),
  })
}

// The refusals that say what was read is stale
const STALE = new Set([
  'schedule_changed',
  'schedule_not_found',
  'schedule_no_missed',
  'schedule_run_pending',
  'proposal_gone',
])

// A refusal for its caller to explain; one that says what was read is
// stale, or no answer at all, reads the schedules again first.
async function write<T>(run: () => Promise<T>): Promise<T> {
  try {
    return await run()
  } catch (err) {
    if (unanswered(err) || STALE.has((err as RequestError).code))
      await reloadSchedules()
    throw err
  }
}

// Whether s holds what input asks for
function holds(s: Schedule, input: ScheduleInput): boolean {
  const key = (x: ScheduleInput | Schedule) =>
    JSON.stringify([
      oneLine(x.title),
      x.cron.split(/\s+/),
      x.timezone,
      x.prompt,
      x.keep,
      x.enabled ?? true,
      x.run.kind,
      x.run.mode || 'default',
      x.run.branch || '',
      x.run.base || '',
      x.run.setup === 'none',
    ])
  return key(s) === key(input) && onWorkspace(s, input.workspace)
}

// Saves entry, a new schedule (proposal: the agent's proposal it applies),
// or changes schedule as it was read. Saving approves it. Throws
// RequestError (schedule_changed: read again, it holds something else, an
// earlier try of entry too) or UnansweredSave.
export async function saveSchedule(
  input: ScheduleInput,
  to: Schedule | (NewEntry & { proposal?: string }),
): Promise<Schedule> {
  const change = 'updated' in to
  const proposal = change ? undefined : to.proposal
  try {
    const s = await settleSave<Schedule>({
      send: () =>
        change
          ? updateSchedule(to.id, { ...input, updated: to.updated })
          : createSchedule({
              ...input,
              id: to.id,
              ...(proposal && { proposal }),
            }),
      reread: async () => (await reloadSchedules())?.schedules,
      id: to.id,
      ...(change ? { was: to.updated } : { again: to.again }),
      changedCode: 'schedule_changed',
      holds: (x) => holds(x, input),
    })
    put(s)
    if (proposal)
      set({ proposals: state.proposals.filter((p) => p.id !== proposal) })
    return s
  } catch (err) {
    // schedule_changed has been read again already
    if (
      err instanceof RequestError &&
      err.code !== 'schedule_changed' &&
      STALE.has(err.code)
    )
      await reloadSchedules()
    throw err
  }
}

// The input that saves schedule as it is, enabled or not
export function scheduleInput(s: Schedule, enabled = s.enabled): ScheduleInput {
  return {
    title: s.title,
    cron: s.cron,
    timezone: s.timezone,
    workspace: s.workspace ?? '',
    prompt: s.prompt,
    run: s.run,
    keep: s.keep,
    enabled,
  }
}

// Turns schedule on or off: a change like any other, so it needs its
// repository open (the server reads the repository from the workspace), and
// it approves the schedule again: only for one approved as it is, any other
// is shown in the form first. Throws RequestError.
export function enableSchedule(
  schedule: Schedule,
  enabled: boolean,
): Promise<Schedule> {
  return saveSchedule(scheduleInput(schedule, enabled), schedule)
}

// Removes schedule as it was read; its jobs stay. Throws RequestError.
export function removeSchedule(schedule: Schedule): Promise<void> {
  return write(async () => {
    await deleteSchedule(schedule.id, schedule.updated)
    removed.add(schedule.id)
    readSeq++
    set({ schedules: state.schedules.filter((s) => s.id !== schedule.id) })
  })
}

// Runs schedule's missed run now (its job is made and the jobs read again)
// or drops it, the missed run as schedule shows it. Throws RequestError.
export function settleMissed(
  schedule: Schedule,
  action: 'run' | 'skip',
): Promise<Schedule> {
  return write(async () => {
    if (!schedule.missed)
      throw new RequestError(409, 'schedule_no_missed', 'no missed run')
    const r = await scheduleMissedAction(schedule.id, action, schedule.missed)
    put(r.schedule)
    if (r.job) await reloadJobs()
    return r.schedule
  })
}

// Dismisses an agent's proposal. Throws RequestError.
export function dismissProposal(proposal: ScheduleProposal): Promise<void> {
  return write(async () => {
    await dismissScheduleProposal(proposal.id)
    readSeq++
    set({ proposals: state.proposals.filter((p) => p.id !== proposal.id) })
  })
}

// Forgets what was read (tests).
export function resetSchedules() {
  stopFollowing?.()
  stopFollowing = undefined
  listeners.clear()
  state = INITIAL
  readSeq = 0
  readAt = 0
  removed.clear()
}
