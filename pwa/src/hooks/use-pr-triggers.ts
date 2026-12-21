import { useSyncExternalStore } from 'react'
import { followOverview } from './use-agent-overview'
import {
  createPRTrigger,
  deletePRTrigger,
  dismissLegacyPRTriggers,
  fetchPRTriggers,
  type PRTrigger,
  type PRTriggerInput,
  RequestError,
  type ScheduleList,
  updatePRTrigger,
} from './use-mux-api'

// This server's pull request triggers (/api/mux/pr-triggers), read while
// the agent overview polls, every PR_TRIGGERS_POLL at most, and at once
// after each change made here. One copy, shared by every reader.

export interface PRTriggersState {
  triggers: PRTrigger[]
  // A newer Termote saved them: nothing can be changed
  readOnly: boolean
  // This browser may save a trigger (signed in to this server)
  canGrant: boolean
  // Triggers of the older review kind were dropped, not yet dismissed
  legacyDropped: boolean
  // Termote's preamble for a trigger's jobs (shown read only)
  preamble?: ScheduleList['preamble']
  loaded: boolean
  // The last read failed; the triggers are the last ones read
  error: boolean
  // The server keeps none (an older Termote, a container without the
  // ledger) or this device may not read them (view-only): the section is
  // not shown
  unavailable: boolean
}

const INITIAL: PRTriggersState = {
  triggers: [],
  readOnly: false,
  canGrant: false,
  legacyDropped: false,
  loaded: false,
  error: false,
  unavailable: false,
}

// How often the overview's poll reads the triggers again: the server reads
// a trigger's pull requests every two minutes at most
export const PR_TRIGGERS_POLL = 15_000

let state = INITIAL
const listeners = new Set<() => void>()
let stopFollowing: (() => void) | undefined
// Only the latest read lands: one begun before a write would undo it
let readSeq = 0
let readAt = 0
// The triggers removed here: a write's answer that comes after (a create
// that a read showed first, then removed) never puts one back
const removed = new Set<string>()

function set(next: Partial<PRTriggersState>) {
  state = { ...state, ...next }
  for (const fn of listeners) fn()
}

// Reads the triggers again. Never rejects.
export async function reloadPRTriggers(): Promise<void> {
  const id = ++readSeq
  readAt = Date.now()
  try {
    const list = await fetchPRTriggers()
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

// The overview's poll: a read once PR_TRIGGERS_POLL has gone by
function follow(): Promise<void> {
  return Date.now() - readAt >= PR_TRIGGERS_POLL - 250
    ? reloadPRTriggers()
    : Promise.resolve()
}

function subscribe(fn: () => void) {
  listeners.add(fn)
  if (listeners.size === 1) {
    // A reader shown reads at once, whatever the last read; the overview's
    // poll then reads every PR_TRIGGERS_POLL
    void reloadPRTriggers()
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

// The triggers, read while the agent overview polls (call useAgentOverview
// too, before this).
export function usePRTriggers(): PRTriggersState {
  return useSyncExternalStore(subscribe, get)
}

// Trigger id as last read (a refused write reads them again first)
export function prTriggerById(id: string): PRTrigger | undefined {
  return state.triggers.find((t) => t.id === id)
}

// A trigger's revision as a string that sorts in time order: the server
// stamps it in UTC, later on each change, with up to 9 fraction digits.
function revision(updated: string): string {
  const m = /^([^.Z]+)(?:\.(\d{1,9}))?Z$/.exec(updated)
  return m ? m[1] + (m[2] ?? '').padEnd(9, '0') : ''
}

// Puts the trigger a write answered with in place of the one held, unless
// that one is newer (a read that came first already holds a later change).
function put(t: PRTrigger) {
  if (removed.has(t.id)) return
  const at = state.triggers.findIndex((x) => x.id === t.id)
  if (at !== -1 && revision(state.triggers[at].updated) > revision(t.updated))
    return
  readSeq++
  set({
    triggers:
      at === -1
        ? [...state.triggers, t]
        : state.triggers.map((x, i) => (i === at ? t : x)),
  })
}

// A refusal for its caller to explain; one that says what was read is
// stale reads the triggers again first.
async function write<T>(run: () => Promise<T>): Promise<T> {
  try {
    return await run()
  } catch (err) {
    if (
      err instanceof RequestError &&
      (err.code === 'pr_trigger_changed' || err.code === 'pr_trigger_not_found')
    )
      await reloadPRTriggers()
    throw err
  }
}

// Saves a new trigger, or changes trigger as it was read. Saving approves
// it. Throws RequestError.
export function savePRTrigger(
  input: PRTriggerInput,
  trigger?: PRTrigger,
): Promise<PRTrigger> {
  return write(async () => {
    const t = trigger
      ? await updatePRTrigger(trigger.id, {
          ...input,
          updated: trigger.updated,
        })
      : await createPRTrigger(input)
    put(t)
    return t
  })
}

// The input that saves trigger as it is, enabled or not. No workspace: the
// server keeps the trigger's repository, open or not.
export function prTriggerInput(
  t: PRTrigger,
  enabled = t.enabled,
): PRTriggerInput {
  return {
    title: t.title,
    workspace: '',
    authors: t.authors.map((a) => a.login),
    base: t.base,
    drafts: t.drafts,
    rereview: t.rereview,
    quietMinutes: t.quietMinutes,
    maxRounds: t.maxRounds,
    prompt: t.prompt,
    run: {
      kind: t.run.kind,
      ...(t.run.mode && { mode: t.run.mode }),
      ...(t.run.branch && { branch: t.run.branch, base: t.base }),
      setup: t.run.setup === 'full' ? 'full' : 'none',
    },
    enabled,
  }
}

// Turns trigger on or off: a change like any other, which approves it
// again. Throws RequestError.
export function enablePRTrigger(
  trigger: PRTrigger,
  enabled: boolean,
): Promise<PRTrigger> {
  return savePRTrigger(prTriggerInput(trigger, enabled), trigger)
}

// Removes trigger as it was read; its jobs stay. Throws RequestError.
export function removePRTrigger(trigger: PRTrigger): Promise<void> {
  return write(async () => {
    await deletePRTrigger(trigger.id, trigger.updated)
    removed.add(trigger.id)
    readSeq++
    set({ triggers: state.triggers.filter((t) => t.id !== trigger.id) })
  })
}

// Dismisses the note that triggers of the older kind were dropped: gone on
// every device, since the server keeps it. Throws RequestError.
export async function dismissLegacyTriggers(): Promise<void> {
  await dismissLegacyPRTriggers()
  readSeq++
  set({ legacyDropped: false })
}

// Forgets what was read (tests).
export function resetPRTriggers() {
  stopFollowing?.()
  stopFollowing = undefined
  listeners.clear()
  state = INITIAL
  readSeq = 0
  readAt = 0
  removed.clear()
}
