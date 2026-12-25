import { useEffect, useSyncExternalStore } from 'react'
import {
  fetchOverview,
  type OverviewAccount,
  type OverviewPane,
} from './use-mux-api'

// Every agent's summary (/api/mux/overview), polled while the overview is
// shown and the page is visible: one read for every card, shared by every
// reader of the store. While only the plan limits chip reads it (the overview
// is closed), the reads ask for the accounts alone.

export const OVERVIEW_POLL = 5000
// While the server is still asking a provider for an account's limits: the
// numbers land in the background, so the next read comes this soon
export const OVERVIEW_LOADING_POLL = 1000

// The poll's period: the session list's (Settings), set by the readers.
let period = OVERVIEW_POLL
// The readers show plan limits (Settings: not off): only then may a read let
// the server ask the providers.
let limits = false
// The read under way, or the last one, asked for the plan limits
let asked = false
// A read for the plan limits or the panes is wanted once the one under way
// ends
let again = false

export interface OverviewState {
  // By pane id, as the last read of the panes gave them
  panes: ReadonlyMap<string, OverviewPane>
  // The rate limits of every Codex account a pane uses
  accounts: readonly OverviewAccount[]
  // The agents whose accounts the server is still asking a provider for
  // (only while the readers show the plan limits)
  accountsLoading: readonly OverviewAccount['agent'][]
  // The panes were read
  loaded: boolean
  // The last read failed; the panes are the last ones read
  error: boolean
}

const INITIAL: OverviewState = {
  panes: new Map(),
  accounts: [],
  accountsLoading: [],
  loaded: false,
  error: false,
}

let state = INITIAL
const listeners = new Set<() => void>()
// The readers that show the panes; the others need the accounts alone
let paneReaders = 0
let timer: ReturnType<typeof setTimeout> | undefined
let reading = false

function emit() {
  for (const fn of listeners) fn()
}

function schedule() {
  clearTimeout(timer)
  const soon = limits && state.accountsLoading.length > 0
  timer = listeners.size
    ? setTimeout(read, soon ? Math.min(OVERVIEW_LOADING_POLL, period) : period)
    : undefined
}

async function read() {
  // A hidden page reads nothing; it reads again once shown.
  if (reading || document.hidden) return
  reading = true
  const withLimits = limits
  const withPanes = paneReaders > 0
  asked = withLimits
  try {
    const o = withPanes
      ? await fetchOverview(undefined, withLimits)
      : await fetchOverview(undefined, withLimits, true)
    state = {
      // Without them the panes held stay, whatever the server sent (one from
      // before accounts-only reads sends them all)
      panes: withPanes
        ? new Map(o.panes.map((p) => [p.paneId, p]))
        : state.panes,
      accounts: o.accounts ?? [],
      accountsLoading: withLimits ? (o.accountsLoading ?? []) : [],
      loaded: withPanes || state.loaded,
      error: false,
    }
  } catch {
    state = { ...state, error: true }
  }
  // The reads that ride on this one (the job ledger): one timer for all
  await Promise.all([...followers].map((fn) => fn(period)))
  reading = false
  emit()
  for (const fn of trailers) trail(fn)
  const more = again && listeners.size > 0
  again = false
  if (more) void read()
  else schedule()
}

// Reads now rather than a period away, after the read under way.
function readNow() {
  if (reading) again = true
  else void read()
}

// The readers just started showing the plan limits.
function readLimits() {
  if (limits && !asked && listeners.size > 0) readNow()
}

// Reads run right after each overview read, while it polls, told the poll's
// period (ms). Each handles its own failure: it never rejects.
type Follower = (period: number) => Promise<void>
const followers = new Set<Follower>()

// Runs read after every overview read until the returned function is
// called; at once too when the overview polls and no read is under way
// (the next one would be a period away).
export function followOverview(read: Follower): () => void {
  followers.add(read)
  if (listeners.size > 0 && !reading) void read(period)
  return () => {
    followers.delete(read)
  }
}

// Reads that nothing on the overview waits for, run once a read is drawn and
// one at a time: over a machine each read under way may be an SSH process of
// its own. A follower's rules otherwise.
const trailers = new Set<() => Promise<void>>()
// Those waiting for their turn: one slower than the poll is queued once
const waiting = new Set<() => Promise<void>>()
let turn: Promise<void> = Promise.resolve()

function trail(read: () => Promise<void>) {
  if (waiting.has(read)) return
  waiting.add(read)
  turn = turn.then(() => {
    waiting.delete(read)
    return trailers.has(read) ? read() : undefined
  })
}

// Runs read in its turn, now and after every overview read until the
// returned function is called.
export function trailOverview(read: () => Promise<void>): () => void {
  trailers.add(read)
  trail(read)
  return () => {
    trailers.delete(read)
  }
}

function onVisibility() {
  if (!document.hidden) void read()
}

function subscribe(fn: () => void) {
  listeners.add(fn)
  if (listeners.size === 1) {
    document.addEventListener('visibilitychange', onVisibility)
    void read()
  }
  return () => {
    listeners.delete(fn)
    if (listeners.size === 0) {
      clearTimeout(timer)
      timer = undefined
      document.removeEventListener('visibilitychange', onVisibility)
    }
  }
}

function subscribePanes(fn: () => void) {
  paneReaders++
  // The accounts alone were polled until now: read the panes at once, once
  // the followers mounted with this reader have run between two reads
  if (paneReaders === 1 && listeners.size > 0)
    queueMicrotask(() => {
      if (paneReaders > 0) readNow()
    })
  const stop = subscribe(fn)
  return () => {
    paneReaders--
    stop()
  }
}

const get = () => state

function useOverview(
  sub: typeof subscribe,
  interval: number,
  showLimits: boolean,
): OverviewState {
  period = interval > 0 ? interval : OVERVIEW_POLL
  limits = showLimits
  useEffect(() => {
    if (showLimits) readLimits()
  }, [showLimits])
  return useSyncExternalStore(sub, get)
}

// Everything: the panes and the accounts.
export function useAgentOverview(
  interval = OVERVIEW_POLL,
  showLimits = false,
): OverviewState {
  return useOverview(subscribePanes, interval, showLimits)
}

// The plan limits' accounts alone: the panes are read only while someone
// else reads them, and both then share those reads.
export function useOverviewAccounts(
  interval = OVERVIEW_POLL,
): Pick<OverviewState, 'accounts' | 'accountsLoading'> {
  return useOverview(subscribe, interval, true)
}

// Forgets what was read (tests).
export function resetAgentOverview() {
  clearTimeout(timer)
  timer = undefined
  state = INITIAL
  reading = false
  period = OVERVIEW_POLL
  limits = false
  asked = false
  again = false
  followers.clear()
  trailers.clear()
  waiting.clear()
  turn = Promise.resolve()
}
