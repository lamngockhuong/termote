// The server names a pane "workspace/tab" with its backend's own names
// (snapPane.ref), as termote agents takes it: for a tab nobody named, often
// a number. Here such a pane goes by the title its tab shows. Display only:
// what the ledger keeps (job.agent) and every request stay as they are.

import type { Ask, Job } from '../hooks/use-mux-api'
import type { Session, SessionGroup } from '../types/session'
import { tabName } from './tab-auto-name'

type Groups = readonly Pick<SessionGroup, 'id' | 'name'>[]

// ref, or "workspace / title" when the pane has no name of its own and its
// tab shows its conversation's title; the title alone for a workspace groups
// does not hold.
export function shownPaneRef(
  ref: string | undefined,
  paneId: string | undefined,
  sessions: readonly Session[],
  groups: Groups = [],
): string | undefined {
  if (!paneId) return ref
  for (const s of sessions) {
    const pane = s.panes?.find((p) => p.id === paneId)
    if (!pane) continue
    if (pane.name || !s.autoName) return ref
    const group = groups.find((g) => g.id === s.groupId)?.name
    return group ? `${group} / ${tabName(s)}` : tabName(s)
  }
  return ref
}

// jobs with the panes of their agents and orchestrators that still run named
// as shown; a job nothing changes in stays the same object. sessions: without
// the workspaces hidden on this browser, whose titles are not to be shown.
export function jobsWithShownPanes(
  jobs: Job[],
  sessions: readonly Session[],
  groups: Groups,
): Job[] {
  return jobs.map((job) => {
    const { live } = job
    const ref =
      live.status === 'gone'
        ? live.ref
        : shownPaneRef(live.ref, live.paneId, sessions, groups)
    const owners = job.owners?.map((o) => {
      const shown =
        o.status === 'running'
          ? shownPaneRef(o.ref, o.paneId, sessions, groups)
          : o.ref
      return shown === o.ref ? o : { ...o, ref: shown }
    })
    if (ref === live.ref && !owners?.some((o, i) => o !== job.owners?.[i]))
      return job
    return { ...job, live: { ...live, ref }, ...(owners && { owners }) }
  })
}

// asks with the panes they were asked from named the same way
export function asksWithShownPanes(
  asks: Ask[],
  sessions: readonly Session[],
  groups?: Groups,
): Ask[] {
  return asks.map((ask) => {
    const { live } = ask
    if (live?.status !== 'running') return ask
    const ref = shownPaneRef(live.ref, live.paneId, sessions, groups)
    return ref === live.ref ? ask : { ...ask, live: { ...live, ref } }
  })
}
