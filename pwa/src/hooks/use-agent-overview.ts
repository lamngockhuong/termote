import { useEffect, useSyncExternalStore } from 'react'
import {
  fetchOverview,
  type OverviewAccount,
  type OverviewPane,
} from './use-mux-api'

// Every agent's summary (/api/mux/overview), polled while the overview is
// shown and the page is visible: one read for every card, shared by every
// reader of the store.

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
// A read for the plan limits is wanted once the one under way ends
let again = false

export interface OverviewState {
  // By pane id
  panes: ReadonlyMap<string, OverviewPane>
  // The rate limits of every Codex account a pane uses
  accounts: readonly OverviewAccount[]
  // The agents whose accounts the server is still asking a provider for
  // (only while the readers show the plan limits)
  accountsLoading: readonly OverviewAccount['agent'][]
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
  asked = withLimits
  try {
    const o = await fetchOverview(undefined, withLimits)
    state = {
      panes: new Map(o.panes.map((p) => [p.paneId, p])),
      accounts: o.accounts ?? [],
      accountsLoading: withLimits ? (o.accountsLoading ?? []) : [],
      loaded: true,
      error: false,
    }
  } catch {
    state = { ...state, error: true }
  }
  // The reads that ride on this one (the job ledger): one timer for all
  await Promise.all([...followers].map((fn) => fn()))
  reading = false
  emit()
  for (const fn of trailers) trail(fn)
  if (again) {
    again = false
    void read()
  } else schedule()
}

// The readers just started showing the plan limits: read them now rather
// than a period away (after the read under way, when it did not ask).
function readLimits() {
  if (!limits || asked || listeners.size === 0) return
  if (reading) again = true
  else void read()
}

// Reads run right after each overview read, while it polls. Each handles
// its own failure: it never rejects.
const followers = new Set<() => Promise<void>>()

// Runs read after every overview read until the returned function is
// called; at once too when the overview polls and no read is under way
// (the next one would be a period away).
export function followOverview(read: () => Promise<void>): () => void {
  followers.add(read)
  if (listeners.size > 0 && !reading) void read()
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

const get = () => state

export function useAgentOverview(
  interval = OVERVIEW_POLL,
  showLimits = false,
): OverviewState {
  period = interval > 0 ? interval : OVERVIEW_POLL
  limits = showLimits
  useEffect(() => {
    if (showLimits) readLimits()
  }, [showLimits])
  return useSyncExternalStore(subscribe, get)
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
