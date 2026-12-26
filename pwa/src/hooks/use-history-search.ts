import { useCallback, useEffect, useRef, useState } from 'react'
import {
  type HistoryAgent,
  type HistoryFound,
  type HistorySearchPage,
  type HistorySession,
  RequestError,
  searchAgentHistory,
} from './use-mux-api'

// A search of what was said in a pane's old sessions: only when asked for,
// reply after reply until enough sessions are found, then on request.

// Sessions found by one press; the rest on request
export const HISTORY_SEARCH_FOUND = 20
// One reply: the server searches for 3 s, after up to 1 s of waiting
export const HISTORY_SEARCH_TIMEOUT_MS = 15_000
// Another search holds the server: asked again once, this much later
export const HISTORY_SEARCH_BUSY_MS = 1000
// What the server takes (server/agent_history_search.go)
const MIN_CHARS = 2
const MAX_BYTES = 256

// The words as they are searched; '' for those the server refuses
export function historySearchWords(input: string): string {
  const q = input.normalize('NFC').trim().replace(/\s+/g, ' ')
  return [...q.replaceAll(' ', '')].length >= MIN_CHARS &&
    new TextEncoder().encode(q).length <= MAX_BYTES
    ? q
    : ''
}

interface State {
  // '': nothing was searched
  query: string
  agent?: HistoryAgent
  sessions: HistoryFound[]
  // Sessions gone through
  searched: number
  searching: boolean
  // Sessions are left to search
  hasMore: boolean
  // Where they start; undefined: from the newest
  next?: string
  truncated: boolean
  // Some sessions were searched by their title only
  titlesOnly: boolean
  error?: unknown
}

export interface HistorySearch extends Omit<State, 'agent' | 'next'> {
  start: (query: string, agent?: HistoryAgent) => void
  // Goes on with the older sessions, also after a stop or an error
  more: () => void
  stop: () => void
  clear: () => void
  setLive: (id: string, live: HistorySession['live']) => void
}

const IDLE: State = {
  query: '',
  sessions: [],
  searched: 0,
  searching: false,
  hasMore: false,
  truncated: false,
  titlesOnly: false,
}

// One press: its request, dropped when another press or a stop takes over
interface Run {
  live: boolean
  request?: AbortController
}

export function useHistorySearch(paneId: string): HistorySearch {
  const [state, setState] = useState<State>(IDLE)
  const run = useRef<Run>(undefined)
  // The sessions listed
  const known = useRef(new Set<string>())

  const drop = useCallback(() => {
    if (!run.current) return
    run.current.live = false
    run.current.request?.abort()
    run.current = undefined
  }, [])
  useEffect(() => drop, [drop])

  const go = useCallback(
    async (query: string, agent?: HistoryAgent, from?: string) => {
      drop()
      const mine: Run = { live: true }
      run.current = mine
      let cursor = from
      let first = !from
      let found = 0
      let waited = false
      for (;;) {
        const request = new AbortController()
        mine.request = request
        const timer = setTimeout(
          () => request.abort(),
          HISTORY_SEARCH_TIMEOUT_MS,
        )
        let page: HistorySearchPage
        try {
          page = await searchAgentHistory(
            paneId,
            { q: query, agent, cursor },
            request.signal,
          )
        } catch (error) {
          if (!mine.live) return
          const refused = error instanceof RequestError ? error : undefined
          if (refused?.code === 'busy' && !waited) {
            waited = true
            await new Promise((r) => setTimeout(r, HISTORY_SEARCH_BUSY_MS))
            if (!mine.live) return
            continue
          }
          setState((s) => ({
            ...s,
            searching: false,
            error,
            // A place the server no longer takes (it started again since):
            // the next press searches from the newest
            ...(refused?.status === 400 && { next: undefined }),
          }))
          return
        } finally {
          clearTimeout(timer)
        }
        if (!mine.live) return
        waited = false
        cursor = page.next
        // One written to between two replies comes again, as do all of them
        // when the search starts over
        const fresh = page.sessions.filter((x) => !known.current.has(x.id))
        for (const x of fresh) known.current.add(x.id)
        found += fresh.length
        const searching = !!cursor && found < HISTORY_SEARCH_FOUND
        const before = first ? 0 : undefined
        first = false
        setState((s) => ({
          ...s,
          sessions: [...s.sessions, ...fresh],
          searched: (before ?? s.searched) + page.searched,
          searching,
          hasMore: !!page.next,
          next: page.next,
          truncated: page.truncated,
          titlesOnly: s.titlesOnly || !!page.titlesOnly?.length,
        }))
        if (!searching) return
      }
    },
    [paneId, drop],
  )

  const start = useCallback(
    (query: string, agent?: HistoryAgent) => {
      known.current.clear()
      setState({ ...IDLE, query, agent, searching: true, hasMore: true })
      go(query, agent)
    },
    [go],
  )
  const { query, agent, next } = state
  const more = useCallback(() => {
    setState((s) => ({ ...s, searching: true, error: undefined }))
    go(query, agent, next)
  }, [go, query, agent, next])
  const stop = useCallback(() => {
    drop()
    setState((s) => ({ ...s, searching: false }))
  }, [drop])
  const clear = useCallback(() => {
    drop()
    setState(IDLE)
  }, [drop])
  const setLive = useCallback(
    (id: string, live: HistorySession['live']) =>
      setState((s) => ({
        ...s,
        sessions: s.sessions.map((x) => (x.id === id ? { ...x, live } : x)),
      })),
    [],
  )

  return {
    query: state.query,
    sessions: state.sessions,
    searched: state.searched,
    searching: state.searching,
    hasMore: state.hasMore,
    truncated: state.truncated,
    titlesOnly: state.titlesOnly,
    error: state.error,
    start,
    more,
    stop,
    clear,
    setLive,
  }
}
