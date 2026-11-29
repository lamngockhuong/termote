import { useSyncExternalStore } from 'react'
import {
  fetchOverview,
  type OverviewAccount,
  type OverviewPane,
} from './use-mux-api'

// Every agent's summary (/api/mux/overview), polled while the overview is
// shown and the page is visible: one read for every card, shared by every
// reader of the store.

export const OVERVIEW_POLL = 5000

// The poll's period: the session list's (Settings), set by the readers.
let period = OVERVIEW_POLL
// The readers show plan limits (Settings: not off): only then may a read let
// the server ask the providers.
let limits = false

export interface OverviewState {
  // By pane id
  panes: ReadonlyMap<string, OverviewPane>
  // The rate limits of every Codex account a pane uses
  accounts: readonly OverviewAccount[]
  loaded: boolean
  // The last read failed; the panes are the last ones read
  error: boolean
}

const INITIAL: OverviewState = {
  panes: new Map(),
  accounts: [],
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
  timer = listeners.size ? setTimeout(read, period) : undefined
}

async function read() {
  // A hidden page reads nothing; it reads again once shown.
  if (reading || document.hidden) return
  reading = true
  try {
    const o = await fetchOverview(undefined, limits)
    state = {
      panes: new Map(o.panes.map((p) => [p.paneId, p])),
      accounts: o.accounts ?? [],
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
  schedule()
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
  followers.clear()
}
