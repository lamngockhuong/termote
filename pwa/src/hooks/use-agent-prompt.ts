import { useCallback, useEffect, useSyncExternalStore } from 'react'
import { forgetDraft } from '../components/prompt-draft'
import type { AgentStatus } from '../types/session'
import { onPaneRemap } from '../utils/pane-remap'
import {
  type AgentActivity,
  type AgentPrompt,
  fetchAgentPrompt,
} from './use-mux-api'
import { readSettings } from './use-settings'

// The dialog a pane's Claude Code has open, polled from its screen. Like the
// transcript, one store per pane serves every reader, so the composer and
// the view never poll it twice.

// A dialog can open any moment while the agent works or waits; idle or done,
// it rarely does.
export const FAST_POLL = 1000
export const SLOW_POLL = 4000

// One read without a dialog may be a screen caught between two drawings (a
// wizard clearing one tab before it draws the next): the dialog is gone once
// a read begun this long after the first one shows none either.
export const GONE_AFTER = 500

export function promptPollInterval(status: AgentStatus | undefined): number {
  return status === 'blocked' || status === 'working' ? FAST_POLL : SLOW_POLL
}

export interface PromptState {
  prompt: AgentPrompt | null
  loaded: boolean
  // A dialog was shown and two reads GONE_AFTER apart no longer see it:
  // closed, not caught between two drawings. A failed read never says so.
  gone: boolean
  // The message the agent proposes in its empty input box ("" when none);
  // Tab in the composer takes it, as in the terminal
  suggestion: string
  // Only the suggestion's start: the agent cut it to fit a narrow pane, so
  // it is shown but never taken
  suggestionCut: boolean
}

const INITIAL: PromptState = {
  prompt: null,
  loaded: false,
  gone: false,
  suggestion: '',
  suggestionCut: false,
}

// The agent's working line, read with the dialog. Its own readers: the time
// in it changes every read while the agent works, and only the row that
// shows it should render again for that.
export interface ActivityState {
  activity: AgentActivity | null
  // A dialog is open, the agent waits on it rather than works
  dialog: boolean
  // The messages waiting in the agent's queue, oldest first
  queued: string[]
}

const NO_ACTIVITY: ActivityState = { activity: null, dialog: false, queued: [] }

interface Store {
  get: () => PromptState
  subscribe: (fn: () => void) => () => void
  getActivity: () => ActivityState
  subscribeActivity: (fn: () => void) => () => void
  refresh: () => void
  // Shows a dialog the server returned with a refusal, until the next poll
  show: (prompt: AgentPrompt | null) => void
  setStatus: (status: AgentStatus | undefined) => void
}

function createStore(paneId: string): Store {
  let state = INITIAL
  let live = NO_ACTIVITY
  const listeners = new Set<() => void>()
  const liveListeners = new Set<() => void>()
  // Every reader of either part, which polls while there is one
  const readers = () => listeners.size + liveListeners.size
  let timer: ReturnType<typeof setTimeout> | undefined
  let inFlight = false
  let again = false
  let status: AgentStatus | undefined
  // When a read first showed no dialog, none seen and no read failed since
  let noneSince: number | undefined
  // A dialog was read or shown since the first reader came
  let shown = false

  const set = (next: PromptState) => {
    // Same dialog, same id: nothing to re-render.
    if (
      next.loaded === state.loaded &&
      next.gone === state.gone &&
      next.suggestion === state.suggestion &&
      next.suggestionCut === state.suggestionCut &&
      JSON.stringify(next.prompt) === JSON.stringify(state.prompt)
    ) {
      return
    }
    state = next
    for (const fn of listeners) fn()
  }

  const setLive = (activity: AgentActivity | null, queued: string[]) => {
    const next = { activity, dialog: state.prompt !== null, queued }
    if (JSON.stringify(next) === JSON.stringify(live)) return
    live = next
    for (const fn of liveListeners) fn()
  }

  const visible = () => document.visibilityState === 'visible'

  // When the pending poll runs
  let dueAt = 0

  const schedule = (delay: number) => {
    clearTimeout(timer)
    timer = undefined
    if (readers() > 0 && visible()) {
      timer = setTimeout(poll, delay)
      dueAt = Date.now() + delay
    }
  }

  async function poll() {
    inFlight = true
    const begun = Date.now()
    try {
      const read = await fetchAgentPrompt(
        paneId,
        readSettings().chatWritingPreview,
      )
      // The pane has no dialog: what was chosen on the last one's card is
      // not kept for a question asked the same way later (a failed read
      // says nothing of it)
      if (!read.prompt) forgetDraft(paneId)
      if (read.prompt) shown = true
      const gone =
        shown &&
        !read.prompt &&
        noneSince !== undefined &&
        begun - noneSince >= GONE_AFTER
      noneSince = read.prompt ? undefined : (noneSince ?? Date.now())
      set({
        prompt: read.prompt,
        loaded: true,
        gone,
        suggestion: read.prompt ? '' : read.suggestion,
        suggestionCut: !read.prompt && read.suggestionCut,
      })
      setLive(read.activity, read.queued)
    } catch {
      // No session, network: no card. The transcript view reports why.
      noneSince = undefined
      set({ ...INITIAL, loaded: true })
      setLive(null, [])
    } finally {
      inFlight = false
    }
    const delay = again ? 0 : promptPollInterval(status)
    again = false
    schedule(delay)
  }

  const onVisibility = () => (inFlight ? undefined : schedule(0))

  // Adds fn to set; the first reader starts polling, the last one stops it.
  const join = (set: Set<() => void>, fn: () => void) => {
    set.add(fn)
    if (readers() === 1) {
      document.addEventListener('visibilitychange', onVisibility)
      // A poll still in flight from before runs the next one when done.
      if (inFlight) again = true
      else schedule(0)
    }
    return () => {
      set.delete(fn)
      if (readers() === 0) {
        clearTimeout(timer)
        timer = undefined
        document.removeEventListener('visibilitychange', onVisibility)
        // A dialog read long ago is not shown to the next reader.
        state = INITIAL
        noneSince = undefined
        shown = false
        live = NO_ACTIVITY
      }
    }
  }

  return {
    get: () => state,
    subscribe: (fn) => join(listeners, fn),
    getActivity: () => live,
    subscribeActivity: (fn) => join(liveListeners, fn),
    refresh() {
      if (inFlight) again = true
      else schedule(0)
    },
    show(prompt) {
      if (prompt) {
        noneSince = undefined
        shown = true
      }
      set({
        prompt,
        loaded: true,
        gone: false,
        suggestion: prompt ? '' : state.suggestion,
        suggestionCut: !prompt && state.suggestionCut,
      })
      setLive(live.activity, live.queued)
    },
    setStatus(next) {
      status = next
      // Working now: a poll due later than the new pace comes sooner.
      const interval = promptPollInterval(next)
      if (timer && dueAt > Date.now() + interval) schedule(interval)
    },
  }
}

const stores = new Map<string, Store>()

function storeFor(paneId: string): Store {
  let s = stores.get(paneId)
  if (!s) {
    s = createStore(paneId)
    stores.set(paneId, s)
  }
  return s
}

const EMPTY_STORE: Store = {
  get: () => INITIAL,
  subscribe: () => () => {},
  getActivity: () => NO_ACTIVITY,
  subscribeActivity: () => () => {},
  refresh: () => {},
  show: () => {},
  setStatus: () => {},
}

// The open dialog of paneId's agent; status sets how often it is polled.
export function useAgentPrompt(
  paneId: string | undefined,
  status: AgentStatus | undefined,
) {
  const store = paneId ? storeFor(paneId) : EMPTY_STORE
  const state = useSyncExternalStore(store.subscribe, store.get)
  useEffect(() => store.setStatus(status), [store, status])
  const refresh = useCallback(() => store.refresh(), [store])
  const show = useCallback((p: AgentPrompt | null) => store.show(p), [store])
  return { ...state, refresh, show }
}

// The working line of paneId's agent and its queue, polled with its dialog
// (one read serves all); status sets how often.
export function useAgentActivity(
  paneId: string | undefined,
  status: AgentStatus | undefined,
): ActivityState {
  const store = paneId ? storeFor(paneId) : EMPTY_STORE
  const state = useSyncExternalStore(store.subscribeActivity, store.getActivity)
  useEffect(() => store.setStatus(status), [store, status])
  return state
}

// A pane id that names another pane now starts again from the server.
onPaneRemap((shift) => {
  for (const id of shift.stale) stores.delete(id)
})

// For tests: forget every store.
export function resetAgentPromptStores() {
  stores.clear()
}
