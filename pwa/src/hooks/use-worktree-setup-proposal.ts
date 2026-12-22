import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  dismissWorktreeSetupProposal,
  getWorktreeSetupProposal,
  RequestError,
  type SettingsProposalRef,
  type WorktreeSetupProposal,
} from './use-mux-api'
import { PROPOSAL_RETRY_MS, proposalExpired } from './use-settings-proposal'

// The worktree setup proposals this browser dismissed without the right to
// drop them on the server, newest last: one is never shown again here
export const SETUP_PROPOSAL_SEEN_KEY = 'termote-worktree-setup-proposal-seen'
const SEEN_MAX = 10

function readSeen(): string[] {
  try {
    const v: unknown = JSON.parse(
      localStorage.getItem(SETUP_PROPOSAL_SEEN_KEY) ?? '[]',
    )
    return Array.isArray(v)
      ? v.filter((id): id is string => typeof id === 'string')
      : []
  } catch {
    return []
  }
}

// The agent's proposal of a worktree setup to show: the one the snapshot
// names (ref, of the server the page works on, a machine's when one is
// open; sent to full clients only), read once,
// unless this browser dismissed it or it expired. latestId is the
// snapshot's, for a dialog opened on an older one; reload reads it again
// (the setup it would replace may have changed).
export function useWorktreeSetupProposal(
  ref: SettingsProposalRef | undefined,
  enabled: boolean,
  clockOffset: number,
  load: () => Promise<WorktreeSetupProposal | null> = getWorktreeSetupProposal,
): {
  proposal: WorktreeSetupProposal | null
  latestId: string | undefined
  markSeen: (id: string) => void
  reload: () => void
} {
  const [seen, setSeen] = useState(readSeen)
  const [fetched, setFetched] = useState<WorktreeSetupProposal | null>(null)
  // Bumped when the shown proposal's time is up, to read the clock again
  const [tick, setTick] = useState(0)
  // Bumped to read again: after a failed read, or when asked
  const [reads, setReads] = useState(0)
  const wanted =
    enabled &&
    !!ref &&
    !seen.includes(ref.id) &&
    !proposalExpired(ref.expiresAt, clockOffset)
  const refId = wanted ? ref?.id : undefined

  useEffect(() => {
    void reads
    if (!refId) return
    let live = true
    let timer: ReturnType<typeof setTimeout> | undefined
    load().then(
      (p) => {
        if (live) setFetched(p)
      },
      () => {
        if (live)
          timer = setTimeout(() => setReads((n) => n + 1), PROPOSAL_RETRY_MS)
      },
    )
    return () => {
      live = false
      clearTimeout(timer)
    }
  }, [refId, reads, load])

  const proposal = useMemo(() => {
    void tick
    return refId &&
      fetched?.id === refId &&
      !proposalExpired(fetched.expiresAt, clockOffset)
      ? fetched
      : null
  }, [refId, fetched, clockOffset, tick])

  // Hide it when its time is up, polled or not
  useEffect(() => {
    if (!proposal) return
    const left = Date.parse(proposal.expiresAt) - (Date.now() + clockOffset)
    const timer = setTimeout(() => setTick((n) => n + 1), Math.max(left, 0))
    return () => clearTimeout(timer)
  }, [proposal, clockOffset])

  const markSeen = useCallback((id: string) => {
    setSeen((prev) => {
      if (prev.includes(id)) return prev
      const next = [...prev, id].slice(-SEEN_MAX)
      try {
        localStorage.setItem(SETUP_PROPOSAL_SEEN_KEY, JSON.stringify(next))
      } catch {
        // storage full or blocked: it shows again after a reload
      }
      return next
    })
  }, [])
  const reload = useCallback(() => setReads((n) => n + 1), [])
  return {
    proposal,
    latestId: enabled ? ref?.id : undefined,
    markSeen,
    reload,
  }
}

// Drops proposal p on the server when this browser may (one already gone is
// fine); the caller hides it here either way. Throws any other refusal.
export async function dismissSetupProposal(
  p: WorktreeSetupProposal,
): Promise<void> {
  if (!p.canGrant) return
  try {
    await dismissWorktreeSetupProposal(p.id)
  } catch (err) {
    if (!(err instanceof RequestError && err.code === 'proposal_gone'))
      throw err
  }
}
