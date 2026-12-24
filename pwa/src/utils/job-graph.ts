import { filterJobs } from '../components/job-workspace-filter'
import type { Job } from '../hooks/use-mux-api'
import type { SessionGroup } from '../types/session'
import { searchJobs } from './job-search'
import { jobFinished, jobWorkspace } from './jobs'

// The Plan's dependency graph: which jobs wait on which (a job's after), laid
// out in layers for the graph view and as an indented outline for a phone.
// Only reads the jobs a client already has; editing what a job waits on
// stays in job-edit-sheet.tsx.

// A job the graph draws. job is absent for one of a hidden workspace: its
// title may name the project, so the graph never gets it. outside: drawn
// because a job the filter shows waits on it, or it on one, though the
// filter does not show it.
export interface JobGraphNode {
  id: string
  job?: Job
  outside: boolean
  hidden: boolean
  layer: number
}

// to waits on from. kind is from's state: done lets to go on, failed (or
// abandoned) never will, open is anything else
export interface JobGraphEdge {
  from: string
  to: string
  kind: 'open' | 'done' | 'failed'
}

// One connected part of the graph: its layers left to right, each the ids
// of its nodes top to bottom
export interface JobGraphBlock {
  layers: string[][]
  nodes: Map<string, JobGraphNode>
  edges: JobGraphEdge[]
}

// One row of a block's outline: a node under the one it waits on, depth
// deep. ref: a node shown higher up already (it waits on more than one)
export interface JobOutlineRow {
  id: string
  depth: number
  ref: boolean
}

export interface JobGraph {
  blocks: JobGraphBlock[]
  // Each block's outline, in the blocks' order
  outline: JobOutlineRow[][]
  // The unfinished jobs the filter shows that wait on none and none waits
  // on: counted, never drawn
  isolated: number
  // Of those, the ones whose agent waits on a dialog
  dialogWaiting: number
}

interface Options {
  // The Plan's workspace filter, as effectiveFilter gives it
  filter: string
  // The workspaces hidden on this browser
  hidden: ReadonlySet<string>
  // The Plan's search: only the jobs that hold its words are shown,
  // their workspace's name (from groups) among what it looks at
  search?: string
  groups?: readonly SessionGroup[]
}

function priorityRank(job: Job): number {
  return job.priority === 'high' ? 0 : job.priority === 'low' ? 2 : 1
}

function createdAt(job: Job): number {
  const at = Date.parse(job.created ?? '')
  return Number.isNaN(at) ? Number.POSITIVE_INFINITY : at
}

// Priority first, then the oldest, as the server sorts the jobs to do
function byPriority(a: Job, b: Job): number {
  return (
    priorityRank(a) - priorityRank(b) ||
    createdAt(a) - createdAt(b) ||
    // Ids are unique: never equal
    (a.id < b.id ? -1 : 1)
  )
}

function edgeKind(from: Job): JobGraphEdge['kind'] {
  if (from.state === 'done') return 'done'
  return from.state === 'failed' || from.state === 'abandoned'
    ? 'failed'
    : 'open'
}

export function layoutJobGraph(
  jobs: readonly Job[],
  { filter, hidden, search = '', groups }: Options,
): JobGraph {
  const byId = new Map(jobs.map((j) => [j.id, j]))
  const isHidden = (j: Job) => hidden.has(jobWorkspace(j))
  const shown = new Set(
    searchJobs(filterJobs(jobs, filter), search, groups).map((j) => j.id),
  )
  // The jobs the filter and the search show, never one of a hidden workspace
  const primary = (j: Job) => shown.has(j.id) && !isHidden(j)

  // An edge counts while the job waiting is not finished: two finished jobs,
  // or a finished one waiting on an open one, draw nothing. An id no longer
  // in jobs (removed, before the server prunes it) is left out.
  const edges: JobGraphEdge[] = []
  for (const to of jobs) {
    if (jobFinished(to.state)) continue
    for (const id of new Set(to.after ?? [])) {
      const from = byId.get(id)
      if (!from || from.id === to.id) continue
      if (!primary(from) && !primary(to)) continue
      edges.push({ from: id, to: to.id, kind: edgeKind(from) })
    }
  }

  const inGraph = new Set(edges.flatMap((e) => [e.from, e.to]))
  let isolated = 0
  let dialogWaiting = 0
  for (const j of jobs)
    if (!jobFinished(j.state) && primary(j) && !inGraph.has(j.id)) {
      isolated++
      if (j.live.status === 'blocked') dialogWaiting++
    }

  // Connected parts, the edges taken either way
  const parent = new Map([...inGraph].map((id) => [id, id]))
  const root = (id: string): string => {
    let r = id
    while (parent.get(r) !== r) r = parent.get(r) as string
    parent.set(id, r)
    return r
  }
  for (const e of edges) parent.set(root(e.from), root(e.to))
  const parts = new Map<string, string[]>()
  for (const id of inGraph) {
    const r = root(id)
    const part = parts.get(r)
    if (part) part.push(id)
    else parts.set(r, [id])
  }

  const blocks = [...parts.values()].map((ids) =>
    layoutBlock(ids, edges, byId, isHidden, primary),
  )
  // The block holding the most urgent job first, then the oldest
  const lead = (b: JobGraphBlock) =>
    [...b.nodes.keys()].map((id) => byId.get(id) as Job).sort(byPriority)[0]
  const leads = new Map(blocks.map((b) => [b, lead(b)]))
  blocks.sort((a, b) => byPriority(leads.get(a) as Job, leads.get(b) as Job))

  return {
    blocks,
    outline: blocks.map(outlineBlock),
    isolated,
    dialogWaiting,
  }
}

// One part's layers: a node's layer is its longest path from a node that
// waits on none (Kahn's order). The first layer by priority, then each by
// where the nodes it waits on stand (their mean position), ties by priority.
function layoutBlock(
  ids: string[],
  allEdges: JobGraphEdge[],
  byId: Map<string, Job>,
  isHidden: (j: Job) => boolean,
  primary: (j: Job) => boolean,
): JobGraphBlock {
  const own = new Set(ids)
  const edges = allEdges.filter((e) => own.has(e.from))
  const parents = new Map<string, string[]>(ids.map((id) => [id, []]))
  const children = new Map<string, string[]>(ids.map((id) => [id, []]))
  const of = (m: Map<string, string[]>, id: string) => m.get(id) as string[]
  for (const e of edges) {
    of(parents, e.to).push(e.from)
    of(children, e.from).push(e.to)
  }

  const layer = new Map<string, number>()
  const waiting = new Map(ids.map((id) => [id, of(parents, id).length]))
  const queue = ids.filter((id) => waiting.get(id) === 0)
  for (const id of queue) layer.set(id, 0)
  while (queue.length > 0) {
    const id = queue.shift() as string
    for (const c of of(children, id)) {
      layer.set(c, Math.max(layer.get(c) ?? 0, (layer.get(id) as number) + 1))
      const left = (waiting.get(c) as number) - 1
      waiting.set(c, left)
      if (left === 0) queue.push(c)
    }
  }
  // A cycle (the server refuses one; a damaged file could still hold it):
  // its nodes after every other layer, so nothing is lost or loops
  const placed = ids
    .filter((id) => waiting.get(id) === 0)
    .map((id) => layer.get(id) as number)
  const last = placed.length > 0 ? Math.max(...placed) + 1 : 0
  for (const id of ids) if (waiting.get(id) !== 0) layer.set(id, last)

  const depth = Math.max(...layer.values()) + 1
  const layers: string[][] = Array.from({ length: depth }, () => [])
  for (const id of ids) layers[layer.get(id) as number].push(id)
  const job = (id: string) => byId.get(id) as Job
  const position = new Map<string, number>()
  layers.forEach((ids, i) => {
    if (i === 0) ids.sort((a, b) => byPriority(job(a), job(b)))
    else {
      const centre = new Map(
        ids.map((id) => {
          const at = of(parents, id)
            .map((p) => position.get(p))
            .filter((p) => p !== undefined)
          return [
            id,
            at.length > 0
              ? at.reduce((s, p) => s + p, 0) / at.length
              : Number.POSITIVE_INFINITY,
          ]
        }),
      )
      ids.sort(
        (a, b) =>
          (centre.get(a) as number) - (centre.get(b) as number) ||
          byPriority(job(a), job(b)),
      )
    }
    for (const [n, id] of ids.entries()) position.set(id, n)
  })

  const nodes = new Map<string, JobGraphNode>(
    ids.map((id) => {
      const j = job(id)
      const hidden = isHidden(j)
      return [
        id,
        {
          id,
          job: hidden ? undefined : j,
          outside: !hidden && !primary(j),
          hidden,
          layer: layer.get(id) as number,
        },
      ]
    }),
  )
  return { layers, nodes, edges }
}

// A block as an indented outline: each node with no parent, then depth
// first the nodes waiting on it, in layer order. A node waiting on several
// sits under the first one reached; the others get a ref row to it.
function outlineBlock(block: JobGraphBlock): JobOutlineRow[] {
  const order = new Map(
    block.layers.flatMap((ids, l) => ids.map((id, n) => [id, l * 1e4 + n])),
  )
  const rank = (id: string) => order.get(id) as number
  const children = new Map<string, string[]>()
  const hasParent = new Set<string>()
  for (const e of block.edges) {
    const list = children.get(e.from)
    if (list) list.push(e.to)
    else children.set(e.from, [e.to])
    hasParent.add(e.to)
  }
  for (const list of children.values()) list.sort((a, b) => rank(a) - rank(b))

  const rows: JobOutlineRow[] = []
  const seen = new Set<string>()
  const visit = (id: string, depth: number) => {
    if (seen.has(id)) {
      rows.push({ id, depth, ref: true })
      return
    }
    seen.add(id)
    rows.push({ id, depth, ref: false })
    for (const c of children.get(id) ?? []) visit(c, depth + 1)
  }
  const all = block.layers.flat()
  for (const id of all) if (!hasParent.has(id)) visit(id, 0)
  // Nodes only a cycle reaches
  for (const id of all) if (!seen.has(id)) visit(id, 0)
  return rows
}
