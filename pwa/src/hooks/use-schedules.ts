import { useSyncExternalStore } from 'react'
import { followOverview } from './use-agent-overview'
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

// This server's schedules and the proposals waiting (/api/mux/schedules),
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
  loaded: boolean
  // The last read failed; the schedules are the last ones read
  error: boolean
  // The server keeps none (an older Termote, a container without the
  // ledger) or this device may not read them (view-only): the section is
  // not shown
  unavailable: boolean
}

const INITIAL: SchedulesState = {
  schedules: [],
  proposals: [],
  readOnly: false,
  canGrant: false,
  loaded: false,
  error: false,
  unavailable: false,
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

function set(next: Partial<SchedulesState>) {
  state = { ...state, ...next }
  for (const fn of listeners) fn()
}

// Reads the schedules again. Never rejects.
export async function reloadSchedules(): Promise<void> {
  const id = ++readSeq
  readAt = Date.now()
  try {
    const list = await fetchSchedules()
    if (id !== readSeq) return
    set({ ...list, loaded: true, error: false, unavailable: false })
  } catch (err) {
    if (id !== readSeq) return
    const unavailable =
      err instanceof RequestError &&
      (err.status === 404 ||
        err.status === 403 ||
        err.code === 'schedules_unavailable')
    set({ error: true, unavailable })
  }
}

// The overview's poll: a read once SCHEDULES_POLL has gone by
function follow(): Promise<void> {
  return Date.now() - readAt >= SCHEDULES_POLL - 250
    ? reloadSchedules()
    : Promise.resolve()
}

function subscribe(fn: () => void) {
  listeners.add(fn)
  if (listeners.size === 1) {
    // A reader shown reads at once, whatever the last read; the overview's
    // poll then reads every SCHEDULES_POLL
    void reloadSchedules()
    stopFollowing = followOverview(follow)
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

// Puts the schedule a write answered with in place of the one held
function put(s: Schedule) {
  readSeq++
  const at = state.schedules.findIndex((x) => x.id === s.id)
  set({
    schedules:
      at === -1
        ? [...state.schedules, s]
        : state.schedules.map((x, i) => (i === at ? s : x)),
  })
}

// A refusal for its caller to explain; one that says what was read is
// stale reads the schedules again first.
async function write<T>(run: () => Promise<T>): Promise<T> {
  try {
    return await run()
  } catch (err) {
    if (
      err instanceof RequestError &&
      (err.code === 'schedule_changed' ||
        err.code === 'schedule_not_found' ||
        err.code === 'schedule_no_missed' ||
        err.code === 'schedule_run_pending' ||
        err.code === 'proposal_gone')
    )
      await reloadSchedules()
    throw err
  }
}

// Saves a new schedule (proposal: the agent's proposal it applies), or
// changes schedule as it was read. Saving approves it. Throws
// RequestError.
export function saveSchedule(
  input: ScheduleInput,
  schedule?: Schedule,
  proposal?: string,
): Promise<Schedule> {
  return write(async () => {
    const s = schedule
      ? await updateSchedule(schedule.id, {
          ...input,
          updated: schedule.updated,
        })
      : await createSchedule(proposal ? { ...input, proposal } : input)
    put(s)
    if (proposal)
      set({ proposals: state.proposals.filter((p) => p.id !== proposal) })
    return s
  })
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
// repository open (the server reads the repository from the workspace).
// Throws RequestError.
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
}
