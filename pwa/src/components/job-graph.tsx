import { Link2 } from 'lucide-react'
import {
  Fragment,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { useIsMobile } from '../hooks/use-media-query'
import type { Job, JobState } from '../hooks/use-mux-api'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import { Trans } from '../i18n/trans'
import type { SessionGroup } from '../types/session'
import {
  type JobGraphBlock,
  type JobGraphEdge,
  type JobGraphNode,
  layoutJobGraph,
} from '../utils/job-graph'
import {
  jobFinished,
  jobNames,
  jobReady,
  jobWaits,
  jobWaitsOnYou,
} from '../utils/jobs'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { JOB_STATE_WORDS } from './job-card'
import { chainsOf } from './job-chain'
import { Button, FOCUS_RING } from './ui/button'

interface Props {
  // Every job the Plan keeps, those of hidden workspaces too: drawn as
  // "Hidden" where a shown job connects to one
  jobs: readonly Job[]
  // The Plan's workspace filter, as effectiveFilter gives it
  filter: string
  hidden: ReadonlySet<string>
  // The Plan's search, and the workspaces it finds jobs by the name of
  search?: string
  groups?: readonly SessionGroup[]
  // The job whose details are open
  selectedId?: string
  // Opens a job's details, as its card does; absent on a view-only device
  onSelect?: (job: Job) => void
  // Opens the approval of the chain a job is in; absent where this browser
  // may not approve one
  onApproveChain?: (id: string) => void
  // Back to the columns, where the jobs without a dependency are
  onShowColumns: () => void
}

// Each state's colour, beside its words. A job to do is ready (nothing to
// wait on) or waiting.
const STATE_DOT: Record<JobState | 'ready', string> = {
  ready: 'bg-success',
  todo: 'bg-fg-subtle',
  active: 'bg-warning',
  review: 'bg-accent',
  done: 'bg-success/50',
  failed: 'bg-danger',
  abandoned: 'bg-danger/60',
}

const EDGE_STROKE: Record<JobGraphEdge['kind'], string> = {
  open: 'stroke-fg-muted',
  done: 'stroke-fg-subtle opacity-50',
  failed: 'stroke-danger',
}

interface Line {
  key: string
  d: string
  kind: JobGraphEdge['kind']
}

const round = (n: number) => Math.round(n * 10) / 10

// The edges of box's nodes ([data-node]): from the right of the job waited
// on to the left of the one waiting, as box's own coordinates
function measureLines(box: HTMLElement, edges: JobGraphEdge[]): Line[] {
  const origin = box.getBoundingClientRect()
  const rects = new Map<string, DOMRect>()
  for (const el of box.querySelectorAll<HTMLElement>('[data-node]'))
    rects.set(el.dataset.node as string, el.getBoundingClientRect())
  // Every node of the part is drawn: each edge has both ends
  return edges.map((e) => {
    const a = rects.get(e.from) as DOMRect
    const b = rects.get(e.to) as DOMRect
    const x1 = round(a.right - origin.left)
    const y1 = round(a.top + a.height / 2 - origin.top)
    const x2 = round(b.left - origin.left)
    const y2 = round(b.top + b.height / 2 - origin.top)
    const dx = round(Math.max(16, (x2 - x1) / 2))
    return {
      key: `${e.from}>${e.to}`,
      d: `M${x1} ${y1} C${x1 + dx} ${y1} ${x2 - dx} ${y2} ${x2} ${y2}`,
      kind: e.kind,
    }
  })
}

// One job of the graph: its title, state and flags, its relations in words
// for a screen reader. A button opening its details on a full client; a
// job of a hidden workspace is "Hidden" only, never pressed.
function GraphNode({
  node,
  block,
  jobs,
  hidden,
  selected,
  onSelect,
}: {
  node: JobGraphNode
  block: JobGraphBlock
  jobs: readonly Job[]
  hidden: ReadonlySet<string>
  selected: boolean
  onSelect?: (job: Job) => void
}) {
  const { t, locale } = useT()
  const detailsId = useId()
  const box = 'w-full rounded-panel border p-2.5 text-left text-[12px]'
  const job = node.job
  if (!job)
    return (
      <div
        data-node={node.id}
        className={`${box} border-dashed border-border-strong text-fg-subtle`}
      >
        {t('shell.hidden.label')}
      </div>
    )
  const title = visibleUnsafe(job.title)
  const names = (ids: string[]) =>
    jobNames(ids, jobs, hidden, t('shell.hidden.label')).join(
      LANGUAGES[locale].listComma,
    )
  const waitsOn = block.edges.filter((e) => e.to === job.id).map((e) => e.from)
  const unlocks = block.edges.filter((e) => e.from === job.id).map((e) => e.to)
  const waits = jobWaits(job)
  const ready = jobReady(job)
  // Why a job to do is not ready: the jobs it waits on, or a question for
  // the user; nothing more for one that has an agent already
  const why = ready
    ? t('jobs.graph.ready')
    : waits > 0
      ? t('jobs.card.waitsOn', { count: waits })
      : jobWaitsOnYou(job) > 0
        ? t('jobs.card.waitsOnYou')
        : ''
  const state =
    job.state === 'todo'
      ? why
        ? `${t(JOB_STATE_WORDS.todo)} · ${why}`
        : t(JOB_STATE_WORDS.todo)
      : t(JOB_STATE_WORDS[job.state])
  const failed = job.state === 'todo' ? (job.waitsOnFailed?.length ?? 0) : 0
  const dialog = !jobFinished(job.state) && job.live.status === 'blocked'

  const body = (
    <>
      <span className="block break-words font-semibold text-fg">{title}</span>
      <span id={detailsId} className="contents">
        <span className="flex items-center gap-1.5 text-fg-muted">
          <span
            aria-hidden="true"
            className={`size-2 shrink-0 rounded-full ${STATE_DOT[ready ? 'ready' : job.state]}`}
          />
          {state}
        </span>
        {dialog && (
          <span className="block text-danger">{t('jobs.live.blocked')}</span>
        )}
        {failed > 0 && (
          <span className="block text-danger">
            {t('jobs.card.waitsOnFailed', { count: failed })}
          </span>
        )}
        {node.outside && (
          <span className="sr-only">{t('jobs.graph.outside')}</span>
        )}
        {waitsOn.length > 0 && (
          <span className="sr-only">
            {t('jobs.card.waitsOnNames', { names: names(waitsOn) })}
          </span>
        )}
        {unlocks.length > 0 && (
          <span className="sr-only">
            {t('jobs.card.unlocksNames', { names: names(unlocks) })}
          </span>
        )}
      </span>
    </>
  )
  const tone = `${box} bg-surface ui-terminal:bg-bg ${
    selected ? 'border-accent ring-[3px] ring-accent/15' : 'border-border'
  } ${node.outside ? 'opacity-60' : ''}`

  return onSelect ? (
    <button
      type="button"
      data-node={node.id}
      onClick={() => onSelect(job)}
      aria-label={title}
      aria-describedby={detailsId}
      aria-pressed={selected}
      title={node.outside ? t('jobs.graph.outside') : undefined}
      className={`${tone} flex min-h-touch flex-col gap-1 transition-colors duration-(--duration-fast) ease-standard hover:bg-surface-raised ${FOCUS_RING}`}
    >
      {body}
    </button>
  ) : (
    <article
      data-node={node.id}
      aria-label={title}
      aria-describedby={detailsId}
      title={node.outside ? t('jobs.graph.outside') : undefined}
      className={`${tone} flex flex-col gap-1`}
    >
      {body}
    </article>
  )
}

interface BlockProps {
  block: JobGraphBlock
  jobs: readonly Job[]
  hidden: ReadonlySet<string>
  selectedId?: string
  onSelect?: (job: Job) => void
}

// One connected part, its layers as columns left to right, its edges an SVG
// drawn over them from where the nodes are (measured again whenever the
// part's size changes, and once the fonts are in). It scrolls sideways in
// its own frame, never the Plan.
function GraphBlock({ block, jobs, hidden, selectedId, onSelect }: BlockProps) {
  const boxRef = useRef<HTMLDivElement>(null)
  const [drawn, setDrawn] = useState<{
    lines: Line[]
    width: number
    height: number
  }>({ lines: [], width: 0, height: 0 })

  useLayoutEffect(() => {
    const box = boxRef.current as HTMLDivElement
    let live = true
    const measure = () => {
      if (!live) return
      const { width, height } = box.getBoundingClientRect()
      const next = { lines: measureLines(box, block.edges), width, height }
      // Only a change draws again: a new array each time would loop
      setDrawn((cur) =>
        JSON.stringify(cur) === JSON.stringify(next) ? cur : next,
      )
    }
    measure()
    const ro =
      typeof ResizeObserver === 'undefined'
        ? undefined
        : new ResizeObserver(measure)
    ro?.observe(box)
    document.fonts?.ready.then(measure)
    return () => {
      live = false
      ro?.disconnect()
    }
  }, [block])

  return (
    <div className="overflow-x-auto rounded-panel border border-border p-3 scrollbar-hover">
      <div
        ref={boxRef}
        data-testid="job-graph-block"
        className="relative flex w-max gap-12"
      >
        <svg
          aria-hidden="true"
          data-testid="job-graph-edges"
          width={drawn.width}
          height={drawn.height}
          className="pointer-events-none absolute top-0 left-0 overflow-visible fill-none"
        >
          {drawn.lines.map((l) => (
            <path
              key={l.key}
              d={l.d}
              data-kind={l.kind}
              strokeWidth={1.5}
              className={EDGE_STROKE[l.kind]}
            />
          ))}
        </svg>
        {block.layers.map((ids, layer) => (
          <ul
            // Layers keep their place: keyed by it
            // biome-ignore lint/suspicious/noArrayIndexKey: a layer is its index
            key={layer}
            data-testid="job-graph-layer"
            className="relative m-0 flex w-52 list-none flex-col justify-center gap-3 p-0"
          >
            {ids.map((id) => (
              <li key={id}>
                <GraphNode
                  node={block.nodes.get(id) as JobGraphNode}
                  block={block}
                  jobs={jobs}
                  hidden={hidden}
                  selected={id === selectedId}
                  onSelect={onSelect}
                />
              </li>
            ))}
          </ul>
        ))}
      </div>
    </div>
  )
}

// The way into the approval of each chain of a part with something to
// approve; one of a hidden workspace's jobs alone is left out
function ChainButtons({
  block,
  jobs,
  onApproveChain,
}: {
  block: JobGraphBlock
  jobs: readonly Job[]
  onApproveChain: (id: string) => void
}) {
  const { t } = useT()
  const shown = block.layers
    .flat()
    .filter((id) => block.nodes.get(id)?.job !== undefined)
  const chains = chainsOf(shown, jobs)
  if (chains.length === 0) return null
  return (
    <div className="-mt-1 flex flex-wrap gap-2">
      {chains.map((chain) => {
        const first = chain.find((j) => shown.includes(j.id)) as Job
        return (
          <Button
            key={first.id}
            size="sm"
            aria-label={t('jobs.chain.openFor', {
              title: visibleUnsafe(first.title),
            })}
            onClick={() => onApproveChain(first.id)}
          >
            <Link2 size={14} aria-hidden="true" />
            {t('jobs.chain.open')}
            <span className="text-fg-muted">
              {t('jobs.chain.count', { count: chain.length })}
            </span>
          </Button>
        )
      })}
    </div>
  )
}

// The Plan's graph view: the jobs that wait on others, or that others wait
// on, as chains left to right, one framed part per connected group; on a
// phone the same as an indented outline. Only reads: what a job waits on is
// changed in its editor. The jobs with no dependency are only counted, with
// those of them waiting on a dialog, so none goes unseen.
export function JobGraph({
  jobs,
  filter,
  hidden,
  search,
  groups,
  selectedId,
  onSelect,
  onApproveChain,
  onShowColumns,
}: Props) {
  const { t } = useT()
  const mobile = useIsMobile()
  const graph = useMemo(
    () => layoutJobGraph(jobs, { filter, hidden, search, groups }),
    [jobs, filter, hidden, search, groups],
  )
  const nameOf = (block: JobGraphBlock, id: string) => {
    const job = (block.nodes.get(id) as JobGraphNode).job
    return job ? visibleUnsafe(job.title) : t('shell.hidden.label')
  }

  const buttons = (block: JobGraphBlock) =>
    onApproveChain && (
      <ChainButtons block={block} jobs={jobs} onApproveChain={onApproveChain} />
    )

  return (
    <section
      aria-label={t('jobs.graph.label')}
      data-testid="job-graph"
      className="flex min-w-0 flex-col gap-3"
    >
      {graph.blocks.length === 0 && (
        <p className="m-0 rounded-panel border border-dashed border-border-strong px-3 py-6 text-center text-[12px] text-fg-subtle">
          {t('jobs.graph.empty')}
        </p>
      )}
      {mobile
        ? graph.blocks.map((block, b) => (
            <Fragment key={block.layers[0][0]}>
              <ul
                data-testid="job-graph-outline"
                className="m-0 flex list-none flex-col gap-1.5 rounded-panel border border-border p-2"
              >
                {graph.outline[b].map((row, n) => (
                  <li
                    // A node shows once, its refs as often as it waits
                    // biome-ignore lint/suspicious/noArrayIndexKey: rows repeat ids
                    key={n}
                    style={{ paddingInlineStart: `${row.depth * 1.25}rem` }}
                  >
                    {row.ref ? (
                      <p className="m-0 px-2.5 py-1 text-[12px] text-fg-subtle">
                        {t('jobs.graph.seeAbove', {
                          title: nameOf(block, row.id),
                        })}
                      </p>
                    ) : (
                      <GraphNode
                        node={block.nodes.get(row.id) as JobGraphNode}
                        block={block}
                        jobs={jobs}
                        hidden={hidden}
                        selected={row.id === selectedId}
                        onSelect={onSelect}
                      />
                    )}
                  </li>
                ))}
              </ul>
              {buttons(block)}
            </Fragment>
          ))
        : graph.blocks.map((block) => (
            <Fragment key={block.layers[0][0]}>
              <GraphBlock
                block={block}
                jobs={jobs}
                hidden={hidden}
                selectedId={selectedId}
                onSelect={onSelect}
              />
              {buttons(block)}
            </Fragment>
          ))}
      {graph.isolated > 0 && (
        <p className="m-0 text-[12px] text-fg-muted">
          <Trans
            k="jobs.graph.isolated"
            vars={{ count: graph.isolated }}
            tags={{
              link: (s) => (
                <button
                  type="button"
                  onClick={onShowColumns}
                  className={`text-accent hover:underline ${FOCUS_RING}`}
                >
                  {s}
                </button>
              ),
            }}
          />
          {graph.dialogWaiting > 0 && (
            <>
              {' · '}
              <span className="text-danger">
                {t('jobs.graph.dialogWaiting', { count: graph.dialogWaiting })}
              </span>
            </>
          )}
        </p>
      )}
    </section>
  )
}
