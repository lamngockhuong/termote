import { useCallback, useEffect, useRef, useState } from 'react'
import {
  fetchAgentHistory,
  type HistoryAgent,
  type HistoryPage,
  type HistorySession,
  RequestError,
} from './use-mux-api'

// The session history of a pane, read once when it is opened (paneId set)
// and page by page after; never polled. agent narrows it to one agent's
// sessions, read again from the first page when it changes. A row can be
// marked as running (a resume refused because another tab runs it).

// view-only: a view-only device may not read this root; failed: anything
// else, which a retry may fix
export type AgentHistoryError = 'view-only' | 'failed'

export interface AgentHistory {
  // While another agent's first page loads (loaded false), the rows of the
  // one before
  sessions: HistorySession[]
  // The agents with a session in the pane's root, whichever one is read:
  // kept while another agent's sessions load
  agents: HistoryAgent[]
  loaded: boolean
  loadingMore: boolean
  error?: AgentHistoryError
  // More sessions can be loaded
  hasMore: boolean
  truncated: boolean
  loadMore: () => void
  retry: () => void
  setLive: (id: string, live: HistorySession['live']) => void
}

const errorOf = (err: unknown): AgentHistoryError =>
  err instanceof RequestError && err.code === 'view_only'
    ? 'view-only'
    : 'failed'

// The agents the history lists, in the order its filter shows them
export const HISTORY_AGENTS: HistoryAgent[] = ['claude', 'codex', 'opencode']

// The agents a page names; a server older than that field names none: the
// agents of the sessions read so far, and the one asked for
const agentsOf = (
  page: HistoryPage,
  known: HistoryAgent[],
  agent: HistoryAgent | undefined,
): HistoryAgent[] => {
  if (page.agents) return page.agents
  const seen = new Set([...known, ...page.sessions.map((s) => s.agent)])
  if (agent) seen.add(agent)
  return HISTORY_AGENTS.filter((a) => seen.has(a))
}

export function useAgentHistory(
  paneId: string | undefined,
  agent?: HistoryAgent,
): AgentHistory {
  const [sessions, setSessions] = useState<HistorySession[]>([])
  const [agents, setAgents] = useState<HistoryAgent[]>([])
  const [loaded, setLoaded] = useState(false)
  const [loadingMore, setLoadingMore] = useState(false)
  const [error, setError] = useState<AgentHistoryError>()
  const [next, setNext] = useState<string>()
  const [truncated, setTruncated] = useState(false)
  const [attempt, setAttempt] = useState(0)
  // The read in flight belongs to this pane and attempt; a later one wins
  const generation = useRef(0)

  // Another pane, or a retry, starts empty; another agent keeps the agents
  // and the rows on screen until its first page replaces them (no flash of
  // an empty list)
  // biome-ignore lint/correctness/useExhaustiveDependencies: attempt asks for a new read
  useEffect(() => {
    setSessions([])
    setAgents([])
  }, [paneId, attempt])

  // biome-ignore lint/correctness/useExhaustiveDependencies: attempt asks for a new read
  useEffect(() => {
    const gen = ++generation.current
    setLoaded(false)
    setLoadingMore(false)
    setError(undefined)
    setNext(undefined)
    setTruncated(false)
    if (!paneId) return
    fetchAgentHistory(paneId, { agent }).then(
      (page) => {
        if (gen !== generation.current) return
        setSessions(page.sessions)
        setAgents((known) => agentsOf(page, known, agent))
        setNext(page.next)
        setTruncated(page.truncated)
        setLoaded(true)
      },
      (err) => {
        if (gen !== generation.current) return
        // The rows kept are another agent's: not this one's to show
        setSessions([])
        setError(errorOf(err))
        setLoaded(true)
      },
    )
  }, [paneId, agent, attempt])

  const loadMore = useCallback(() => {
    if (!paneId || !next || loadingMore) return
    const gen = generation.current
    setLoadingMore(true)
    fetchAgentHistory(paneId, { agent, cursor: next })
      .then(
        (page) => {
          if (gen !== generation.current) return
          setSessions((s) => [...s, ...page.sessions])
          setAgents((known) => agentsOf(page, known, agent))
          setNext(page.next)
          setTruncated(page.truncated)
        },
        (err) => {
          if (gen === generation.current) setError(errorOf(err))
        },
      )
      .finally(() => {
        if (gen === generation.current) setLoadingMore(false)
      })
  }, [paneId, agent, next, loadingMore])

  const retry = useCallback(() => setAttempt((n) => n + 1), [])
  const setLive = useCallback(
    (id: string, live: HistorySession['live']) =>
      setSessions((s) => s.map((x) => (x.id === id ? { ...x, live } : x))),
    [],
  )

  return {
    sessions,
    agents,
    loaded,
    loadingMore,
    error,
    hasMore: !!next,
    truncated,
    loadMore,
    retry,
    setLive,
  }
}
