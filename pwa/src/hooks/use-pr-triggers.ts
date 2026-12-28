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
import {
  createPRTrigger,
  deletePRTrigger,
  dismissLegacyPRTriggers,
  dismissPRTriggerProposal,
  fetchPRTriggers,
  type PRTrigger,
  type PRTriggerInput,
  type PRTriggerList,
  type PRTriggerProposal,
  RequestError,
  type ScheduleList,
  updatePRTrigger,
} from './use-mux-api'

// The pull request triggers of the open machine, else this server's, and the
// ones agents proposed (/pr-triggers), read while
// the agent overview polls, every PR_TRIGGERS_POLL at most, and at once
// after each change made here. One copy, shared by every reader.

export interface PRTriggersState {
  triggers: PRTrigger[]
  // A newer Termote saved them: nothing can be changed
  readOnly: boolean
  // This browser may save a trigger
  canGrant: boolean
  // Triggers of the older review kind were dropped, not yet dismissed
  legacyDropped: boolean
  // Termote's preamble for a trigger's jobs (shown read only)
  preamble?: ScheduleList['preamble']
  // Each open workspace's main checkout, where a run without a worktree works
  checkouts?: ScheduleList['checkouts']
  // The triggers agents proposed, none saved yet; undefined when the server
  // sends none: it is older, or could not read them
  proposals?: PRTriggerProposal[]
  loaded: boolean
  // The last read failed; the triggers are the last ones read
  error: boolean
  // The server keeps none (an older Termote, a container without the
  // ledger) or this device may not read them (view-only): the section is
  // not shown
  unavailable: boolean
  // The open machine runs a Termote that keeps them to its own browsers, or
  // does not know them: to be updated
  outdated: boolean
}

const INITIAL: PRTriggersState = {
  triggers: [],
  readOnly: false,
  canGrant: false,
  legacyDropped: false,
  loaded: false,
  error: false,
  unavailable: false,
  outdated: false,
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

// Reads the triggers again. Never rejects: the list read, or
// none when it could not be.
export async function reloadPRTriggers(): Promise<PRTriggerList | undefined> {
  const id = ++readSeq
  readAt = Date.now()
  try {
    const list = await fetchPRTriggers()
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

// The overview's poll: a read once PR_TRIGGERS_POLL has gone by
async function follow(): Promise<void> {
  if (Date.now() - readAt >= PR_TRIGGERS_POLL - 250) await reloadPRTriggers()
}

function subscribe(fn: () => void) {
  listeners.add(fn)
  if (listeners.size === 1) {
    // A reader shown reads at once, whatever the last read; the overview's
    // poll then reads every PR_TRIGGERS_POLL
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

// The triggers, read while the agent overview polls (call useAgentOverview
// too, before this).
export function usePRTriggers(): PRTriggersState {
  return useSyncExternalStore(subscribe, get)
}

// Trigger id as last read (a refused write reads them again first)
export function prTriggerById(id: string): PRTrigger | undefined {
  return state.triggers.find((t) => t.id === id)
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

// The refusals that say what was read is stale
const STALE = new Set([
  'pr_trigger_changed',
  'pr_trigger_not_found',
  'proposal_gone',
])

// A refusal for its caller to explain; one that says what was read is
// stale, or no answer at all, reads the triggers again first.
async function write<T>(run: () => Promise<T>): Promise<T> {
  try {
    return await run()
  } catch (err) {
    if (unanswered(err) || STALE.has((err as RequestError).code))
      await reloadPRTriggers()
    throw err
  }
}

// Whether t holds what input asks for
function holds(t: PRTrigger, input: PRTriggerInput): boolean {
  const names = (logins: string[]) => logins.map((l) => l.toLowerCase()).sort()
  const key = (
    x: PRTriggerInput | PRTrigger,
    authors: string[],
    reviewers: string[],
  ) =>
    JSON.stringify([
      oneLine(x.title),
      names(authors),
      names(reviewers),
      x.base,
      x.drafts,
      x.rereview,
      x.quietMinutes,
      x.maxRounds,
      x.prompt,
      x.enabled ?? true,
      x.run.kind,
      x.run.mode || 'default',
      x.run.branch || '',
      x.run.setup === 'full',
    ])
  return (
    key(
      t,
      t.authors.map((a) => a.login),
      t.reviewers.map((r) => r.login),
    ) === key(input, input.authors, input.reviewers) &&
    onWorkspace(t, input.workspace) &&
    // The accounts shown, not only their logins: one may have changed hands
    (!input.accounts ||
      [...t.authors, ...t.reviewers].every((a) =>
        input.accounts?.some(
          (s) =>
            s.id === a.id &&
            s.host === a.host &&
            s.login.toLowerCase() === a.login.toLowerCase(),
        ),
      ))
  )
}

// Takes out proposal id: dismissed, or its trigger is saved
function dropProposal(id: string) {
  readSeq++
  set({ proposals: state.proposals?.filter((p) => p.id !== id) })
}

// Saves entry, a new trigger (proposal: it is an agent's proposal, whose id
// it takes), or changes trigger as it was read. Saving approves it. Throws
// RequestError (pr_trigger_changed: read again, it holds something else, an
// earlier try of entry too) or UnansweredSave.
export async function savePRTrigger(
  input: PRTriggerInput,
  to: PRTrigger | (NewEntry & { proposal?: boolean }),
): Promise<PRTrigger> {
  const change = 'updated' in to
  const proposal = !change && to.proposal
  try {
    const t = await settleSave<PRTrigger>({
      send: () =>
        change
          ? updatePRTrigger(to.id, { ...input, updated: to.updated })
          : createPRTrigger({
              ...input,
              id: to.id,
              ...(proposal && { proposal: to.id }),
            }),
      reread: async () => (await reloadPRTriggers())?.triggers,
      id: to.id,
      // Another tab may have saved the same proposal: what is there is
      // compared even on the first try
      ...(change ? { was: to.updated } : { again: to.again || proposal }),
      changedCode: 'pr_trigger_changed',
      holds: (x) => holds(x, input),
    })
    put(t)
    if (proposal) dropProposal(t.id)
    return t
  } catch (err) {
    // pr_trigger_changed has been read again already
    if (
      err instanceof RequestError &&
      err.code !== 'pr_trigger_changed' &&
      STALE.has(err.code)
    )
      await reloadPRTriggers()
    throw err
  }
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
    reviewers: t.reviewers.map((r) => r.login),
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
// again: only for one approved as it is, any other is shown in the form
// first. Throws RequestError.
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

// Dismisses an agent's proposal. Throws RequestError.
export function dismissPRProposal(proposal: PRTriggerProposal): Promise<void> {
  return write(async () => {
    await dismissPRTriggerProposal(proposal.id)
    dropProposal(proposal.id)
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
