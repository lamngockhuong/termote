import {
  ChevronsDown,
  ChevronsUp,
  Link2,
  LockOpen,
  MessageCircleQuestion,
  SquareStack,
} from 'lucide-react'
import { useId, useRef } from 'react'
import type { Job, JobLiveStatus, JobState } from '../hooks/use-mux-api'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import {
  activeGrants,
  jobAssignedBy,
  jobFinished,
  jobNames,
  jobPaneRef,
  jobUnlocks,
} from '../utils/jobs'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { JobChainWait, JobCheckMark } from './job-chain'
import { JobPRChip } from './job-pr-chip'
import { JobNotStarted } from './job-start-failed'
import { OrchestratorChip } from './orchestrator-icon'
import { FOCUS_RING } from './ui/button'
import { SetupRunChip } from './worktree-setup-status'

export const JOB_STATE_WORDS: Record<JobState, MessageKey> = {
  todo: 'jobs.state.todo',
  active: 'jobs.state.active',
  review: 'jobs.state.review',
  done: 'jobs.state.done',
  failed: 'jobs.state.failed',
  abandoned: 'jobs.state.abandoned',
}

const LIVE_WORDS: Record<JobLiveStatus, MessageKey> = {
  working: 'jobs.live.working',
  blocked: 'jobs.live.blocked',
  background: 'jobs.live.background',
  idle: 'jobs.live.idle',
  gone: 'jobs.live.gone',
  unknown: 'jobs.live.unknown',
}

export const LIVE_TONE: Record<JobLiveStatus, string> = {
  working: 'text-warning',
  blocked: 'text-danger',
  background: 'text-warning',
  idle: 'text-fg-muted',
  gone: 'text-fg-subtle',
  unknown: 'text-fg-subtle',
}

// What the job's agent does now, in words
export function jobLiveWords(job: Job, t: Translate<MessageKey>) {
  const status = job.live.status
  if (job.check?.state === 'running')
    return t(job.check.waiting ? 'jobs.check.slot' : 'jobs.check.running')
  if (!status) return undefined
  if (job.checkPending && (status === 'idle' || status === 'gone'))
    return t('jobs.check.pending')
  return job.live.unread && status === 'idle'
    ? t('jobs.live.unread')
    : t(LIVE_WORDS[status])
}

// The branch a job's card and details show: its worktree's while its agent
// is in it, else its pane's (or a view-only client's brief one)
export function jobBranch(job: Job): string | undefined {
  const tree = job.live.outsideWorktree ? undefined : job.worktree
  return tree?.branch ?? job.branch ?? job.live.branch
}

// The setup and teardown runs of a job's worktree, their states only: a
// full client reads them from the worktree and the job, a view-only one
// from its brief job
export function jobSetupRuns(job: Job) {
  return { setup: job.worktree?.setup ?? job.setup, teardown: job.teardown }
}

// A job's priority marker, high and low only (normal is unmarked)
export function JobPriorityMark({ job }: { job: Job }) {
  const { t } = useT()
  if (job.priority !== 'high' && job.priority !== 'low') return null
  const high = job.priority === 'high'
  const Icon = high ? ChevronsUp : ChevronsDown
  return (
    <span
      className={`inline-flex items-center gap-0.5 text-[11px] ${high ? 'font-medium text-warning' : 'text-fg-subtle'}`}
    >
      <Icon size={13} aria-hidden="true" />
      {t(high ? 'jobs.priority.high' : 'jobs.priority.low')}
    </span>
  )
}

const NO_JOBS: readonly Job[] = []
const NO_IDS: ReadonlySet<string> = new Set()

// What a job still waits on: "Waits on 2 jobs", flagged when one of them
// failed or was abandoned while the job is still to do. On a job already
// started or finished it only informs (it never holds a state back). Their
// names (from jobs, those of a hidden workspace by a common label) go to a
// screen reader and the chip's tooltip, so the card grows no longer.
export function JobWaitsChip({
  job,
  jobs = NO_JOBS,
  hidden = NO_IDS,
}: {
  job: Job
  jobs?: readonly Job[]
  hidden?: ReadonlySet<string>
}) {
  const { t, locale } = useT()
  const waits = job.waitsOn ?? []
  const count = waits.length
  if (count === 0) return null
  const failed = job.waitsOnFailed?.length ?? 0
  const todo = job.state === 'todo'
  const tone = !todo
    ? 'border-border text-fg-subtle'
    : failed > 0
      ? 'border-danger/50 text-danger'
      : 'border-border-strong text-fg'
  const names = t('jobs.card.waitsOnNames', {
    names: jobNames(waits, jobs, hidden, t('shell.hidden.label')).join(
      LANGUAGES[locale].listComma,
    ),
  })
  return (
    <span
      data-testid="job-waits"
      title={names}
      className={`pointer-events-auto inline-flex items-center gap-1 rounded-full border px-2 text-[11px] ${tone}`}
    >
      <Link2 size={12} aria-hidden="true" />
      <span aria-hidden="true">{t('jobs.card.waitsOn', { count })}</span>
      {failed > 0 && ` · ${t('jobs.card.waitsOnFailed', { count: failed })}`}
      <span className="sr-only">{names}</span>
    </span>
  )
}

// A question about the job still open: it waits on the user's answer (a
// job to do starts only once it is answered or dismissed)
export function JobAsksChip({ job }: { job: Job }) {
  const { t } = useT()
  const asks = job.openAsks ?? []
  if (asks.length === 0 || jobFinished(job.state)) return null
  return (
    <span
      data-testid="job-asks"
      title={t('jobs.card.waitsOnYouIds', { ids: asks.join(' ') })}
      className="pointer-events-auto inline-flex items-center gap-1 rounded-full border border-danger/50 px-2 text-[11px] text-danger"
    >
      <MessageCircleQuestion size={12} aria-hidden="true" />
      {t('jobs.card.waitsOnYou')}
      <span className="sr-only">
        {t('jobs.card.waitsOnYouIds', { ids: asks.join(' ') })}
      </span>
    </span>
  )
}

// The unfinished jobs waiting on a job not done yet: "Unlocks 2 jobs", named
// as JobWaitsChip names its own
export function JobUnlocksChip({
  job,
  jobs,
  hidden = NO_IDS,
}: {
  job: Job
  jobs: readonly Job[]
  hidden?: ReadonlySet<string>
}) {
  const { t, locale } = useT()
  if (job.state === 'done') return null
  const unlocks = jobUnlocks(job, jobs)
  if (unlocks.length === 0) return null
  const names = t('jobs.card.unlocksNames', {
    names: jobNames(
      unlocks.map((j) => j.id),
      jobs,
      hidden,
      t('shell.hidden.label'),
    ).join(LANGUAGES[locale].listComma),
  })
  return (
    <span
      data-testid="job-unlocks"
      title={names}
      className="pointer-events-auto inline-flex items-center gap-1 rounded-full border border-border px-2 text-[11px] text-fg-muted"
    >
      <LockOpen size={12} aria-hidden="true" />
      <span aria-hidden="true">
        {t('jobs.card.unlocks', { count: unlocks.length })}
      </span>
      <span className="sr-only">{names}</span>
    </span>
  )
}

interface Props {
  job: Job
  // Server time (ms)
  now: number
  // The name of the job's workspace (its group's, else its id); none for a
  // job without one
  workspace?: string
  // Opens the job's details; absent on a view-only device, whose card has
  // nothing to press
  onSelect?: (job: Job) => void
  // Its details are the ones open
  selected?: boolean
  // Every job the Plan keeps, those of hidden workspaces too: the names of
  // the jobs this one waits on and of those waiting on it
  jobs?: readonly Job[]
  // The workspaces hidden on this browser: their jobs are never named
  hidden?: ReadonlySet<string>
  // Shows the Plan for one orchestrator's pane alone (its chip was clicked)
  onFilterOwner?: (paneId: string) => void
}

// The orchestrator's pane that gave a job, while its agent runs: its name
// in the orchestrator chip. With its id and onFilter, the chip shows the
// Plan for that pane alone, as the pane's mark in the sidebar does.
export function JobOwnerChip({
  job,
  onFilter,
}: {
  job: Job
  onFilter?: (paneId: string) => void
}) {
  const { t, locale } = useT()
  const by = jobAssignedBy(job)
  if (by?.kind !== 'pane' || !by.ref) return null
  const assigned = t('jobs.card.assignedBy', { ref: by.ref })
  const paneId = by.paneId
  const open = paneId && onFilter ? () => onFilter(paneId) : undefined
  return (
    <OrchestratorChip
      testId="job-owner-chip"
      label={
        open
          ? `${assigned}${LANGUAGES[locale].stop}${t('shell.orchestrator.open')}`
          : assigned
      }
      onOpen={open}
    >
      <span className="truncate font-term">{by.ref}</span>
    </OrchestratorChip>
  )
}

// One job of the Plan: its title and state, what its agent does, its pane
// and branch, and (a full client) its last diff and grants in force. A full
// client's card opens the job's details from a button under its whole area,
// so the orchestrator chip is a button beside that one rather than inside
// it. The content above lets the pointer through to that button, but for
// the chips with a tooltip (waits, unlocks), whose click the card takes, and
// the orchestrator chip.
export function JobCard({
  job,
  now,
  onSelect,
  selected,
  workspace,
  jobs = NO_JOBS,
  hidden = NO_IDS,
  onFilterOwner,
}: Props) {
  const { t } = useT()
  const detailsId = useId()
  const openRef = useRef<HTMLButtonElement>(null)
  const title = visibleUnsafe(job.title)
  const status = job.live.status
  const ref = jobPaneRef(job)
  const by = jobAssignedBy(job)
  const owner = by?.kind === 'pane' && !!by.ref
  const branch = jobBranch(job)
  const live = jobLiveWords(job, t)
  const runs = jobSetupRuns(job)
  const grants = onSelect ? activeGrants(job, now).length : 0
  // The figures, as one line: "2 commits · 3 files · 1 grant"
  const counts = [
    onSelect &&
      job.diff &&
      `${t('jobs.card.commits', { count: job.diff.commits })} · ${t('jobs.card.filesShort', { count: job.diff.files })}`,
    grants > 0 && t('jobs.card.grantCount', { count: grants }),
  ]
    .filter(Boolean)
    .join(' · ')

  const marks =
    job.priority === 'high' ||
    job.priority === 'low' ||
    (job.waitsOn?.length ?? 0) > 0 ||
    (job.openAsks?.length ?? 0) > 0 ||
    (job.state !== 'done' && jobUnlocks(job, jobs).length > 0) ||
    !!workspace ||
    owner

  const body = (
    <>
      <span className="flex w-full items-center gap-2">
        <span className="min-w-0 flex-1 break-words font-semibold text-fg">
          {title}
        </span>
        <span className="shrink-0 rounded-full border border-border px-2 text-[11px] text-fg-muted">
          {t(JOB_STATE_WORDS[job.state])}
        </span>
      </span>
      <span id={detailsId} className="contents">
        {marks && (
          <span className="flex min-w-0 max-w-full flex-wrap items-center gap-x-2.5 gap-y-1">
            <JobPriorityMark job={job} />
            <JobWaitsChip job={job} jobs={jobs} hidden={hidden} />
            <JobAsksChip job={job} />
            <JobUnlocksChip job={job} jobs={jobs} hidden={hidden} />
            {workspace && (
              <span className="inline-flex min-w-0 items-center gap-1 text-[11px] text-fg-muted">
                <SquareStack size={12} aria-hidden="true" />
                <span className="sr-only">
                  {t('jobs.card.workspace', { name: workspace })}
                </span>
                <span aria-hidden="true" className="truncate">
                  {workspace}
                </span>
              </span>
            )}
            <JobOwnerChip job={job} onFilter={onFilterOwner} />
          </span>
        )}
        <JobNotStarted job={job} />
        <JobCheckMark job={job} />
        <JobChainWait job={job} jobs={jobs} hidden={hidden} />
        {status && live && <span className={LIVE_TONE[status]}>{live}</span>}
        {(ref || branch || job.ciSummary) && (
          <span className="flex min-w-0 max-w-full flex-wrap items-center gap-x-2.5 gap-y-1 font-term text-[11px] text-fg-muted">
            {ref && <span className="truncate">{ref}</span>}
            {branch && (
              <span className="truncate">{visibleUnsafe(branch)}</span>
            )}
            <JobPRChip summary={job.ciSummary} />
          </span>
        )}
        {(runs.setup || runs.teardown) && (
          <span className="flex flex-wrap items-center gap-1.5">
            {runs.setup && <SetupRunChip run={runs.setup} kind="setup" />}
            {runs.teardown && (
              <SetupRunChip run={runs.teardown} kind="teardown" />
            )}
          </span>
        )}
        {counts && <span className="text-[12px] text-fg-subtle">{counts}</span>}
      </span>
    </>
  )

  const frame = `rounded-panel border bg-surface text-[13px] ui-terminal:bg-bg ${
    selected ? 'border-accent ring-[3px] ring-accent/15' : 'border-border'
  }`
  if (!onSelect)
    return (
      <article aria-label={title} data-testid="job-card" className={frame}>
        <div className="flex flex-col items-start gap-1.5 p-3">{body}</div>
      </article>
    )
  return (
    // A click anywhere on the card is the pointer's way in; the keyboard's
    // is the button under it
    <article
      aria-label={title}
      data-testid="job-card"
      onClick={() => {
        // A chip's tooltip shown, the card's button clicked all the same
        openRef.current?.focus({ preventScroll: true })
        onSelect(job)
      }}
      className={`relative cursor-pointer transition-colors duration-(--duration-fast) ease-standard hover:bg-surface-raised ${frame}`}
    >
      <button
        ref={openRef}
        type="button"
        onClick={(e) => {
          e.stopPropagation()
          onSelect(job)
        }}
        aria-label={title}
        aria-describedby={detailsId}
        aria-pressed={!!selected}
        className={`absolute inset-0 rounded-panel ${FOCUS_RING}`}
      />
      <div className="pointer-events-none relative flex min-h-touch flex-col items-start gap-1.5 p-3 text-left">
        {body}
      </div>
    </article>
  )
}
