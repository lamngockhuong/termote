import type { Ask, Job, RemoteOwned } from '../hooks/use-mux-api'
import { jobFinished, jobWorkspace, visibleAsks } from './jobs'

// What one pane orchestrates now: the unfinished jobs it made or started
// and its open questions, by id, and how many jobs on machines it owns
export interface Orchestration {
  jobs: string[]
  asks: string[]
  remote: number
}

// The panes that orchestrate, by pane id: a pane that runs an agent now and
// owns an unfinished job of this ledger, an open ask, or a job on a machine
// (counted apart; the server leaves out the ones its CLI last saw finished
// there, it asks no machine itself).
// Jobs and asks of hidden workspaces (hidden: the groups' ids) are left out.
export function orchestratorsByPane(
  jobs: readonly Job[],
  asks: readonly Ask[],
  remoteOwned: readonly RemoteOwned[],
  hidden: ReadonlySet<string>,
): Map<string, Orchestration> {
  const out = new Map<string, Orchestration>()
  const of = (paneId: string) => {
    let o = out.get(paneId)
    if (!o) {
      o = { jobs: [], asks: [], remote: 0 }
      out.set(paneId, o)
    }
    return o
  }
  for (const j of jobs) {
    if (jobFinished(j.state) || hidden.has(jobWorkspace(j))) continue
    // A pane that both made and started it counts it once
    const panes = new Set(
      (j.owners ?? [])
        .filter((o) => o.status === 'running' && o.paneId)
        .map((o) => o.paneId as string),
    )
    for (const p of panes) of(p).jobs.push(j.id)
  }
  const open = visibleAsks(
    asks.filter((a) => a.state === 'open'),
    jobs,
    hidden,
  )
  for (const a of open) {
    if (a.live?.status === 'running' && a.live.paneId)
      of(a.live.paneId).asks.push(a.id)
  }
  for (const r of remoteOwned) {
    if (r.owner.status === 'running' && r.owner.paneId)
      of(r.owner.paneId).remote++
  }
  return out
}

// Whether paneId, running now, made or started job (the Plan's
// orchestrator filter)
export function jobOwnedByPane(job: Job, paneId: string): boolean {
  return (job.owners ?? []).some(
    (o) => o.status === 'running' && o.paneId === paneId,
  )
}
