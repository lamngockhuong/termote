import {
  ChevronDown,
  ChevronUp,
  CircleArrowUp,
  CircleCheck,
  CircleHelp,
  GitFork,
  ListTodo,
  Plus,
  SearchX,
  X,
} from 'lucide-react'
import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { createPortal } from 'react-dom'
import { useMachineSupport } from '../contexts/open-machine-context'
import { useJobs } from '../hooks/use-jobs'
import type { Job } from '../hooks/use-mux-api'
import { useNow } from '../hooks/use-now'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { Trans } from '../i18n/trans'
import type { Session, SessionGroup } from '../types/session'
import { searchJobs } from '../utils/job-search'
import {
  groupJobs,
  jobExpiry,
  jobFinished,
  jobsByWorkspace,
  jobWorkspace,
  visibleAsks,
  workspaceName,
} from '../utils/jobs'
import { jobOwnedByPane } from '../utils/orchestrators'
import { asksWithShownPanes, jobsWithShownPanes } from '../utils/pane-ref'
import { sessionAge } from '../utils/session-age'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { JOB_STATE_WORDS, JobCard, jobBranch } from './job-card'
import { JobChainApproveSheet } from './job-chain-approve-sheet'
import { JobDetail } from './job-detail'
import { type JobAgentChoice, JobEditSheet } from './job-edit-sheet'
import { JobGrantSheet } from './job-grant-sheet'
import { JobGraph } from './job-graph'
import { JobSearchField } from './job-search-field'
import {
  effectiveFilter,
  filterJobs,
  JobWorkspaceFilter,
  usePlanView,
} from './job-workspace-filter'
import { OrchestratorSetupSheet } from './orchestrator-setup-sheet'
import { OverviewAsks } from './overview-asks'
import { OverviewPRTriggers } from './overview-pr-triggers'
import { OverviewSchedules } from './overview-schedules'
import { ScheduleMissedBanners } from './schedule-missed-banners'
import { SchedulesTooOld } from './schedules-too-old'
import { Button, FOCUS_RING, IconButton } from './ui/button'
import { Sheet } from './ui/sheet'

interface Props {
  // View-only: the jobs' brief data, nothing to change
  readOnly: boolean
  // The agents a job can be given to
  agents: JobAgentChoice[]
  // Opens the pane of one of agents, as its card would
  onOpenPane: (paneId: string) => void
  // A new object brings the section into view and focuses its title, or
  // shows the job it names (a job's notification was tapped); onFocused says
  // it was taken, so the same request is not met again
  focus?: { job?: string }
  onFocused?: () => void
  // The overview's Activity is open, and the screen wide enough for it to
  // be a column (1280px)
  activityOpen?: boolean
  wide?: boolean
  // Another tab of the overview is shown: Escape is not the details' then
  covered?: boolean
  // Where a wide screen's job details go: over the right of the Overview's
  // scrolling body, as the Activity is, so the details scroll on their own
  // and the list's scrollbar is not beside theirs. None yet: no column
  detailSlot?: HTMLElement | null
  // Closes the Activity column
  onCloseActivity?: () => void
  // The workspaces: their names on the cards, and the filter's
  groups?: SessionGroup[]
  // The tabs open here, but those of hidden workspaces: the names its panes
  // and a job's cleanup show
  sessions?: readonly Session[]
  // Workspaces hidden on this browser: their jobs are left out, and their
  // names are never shown
  hiddenGroupIds?: ReadonlySet<string>
  // The pane whose jobs and questions are shown alone (an orchestrator's
  // mark was clicked), over the workspace filter, until onClearOwner
  ownerFilter?: string
  onClearOwner?: () => void
  // Shows one orchestrator's jobs and questions alone (a card's chip)
  onFilterOwner?: (paneId: string) => void
}

type OpenGroup = 'unread' | 'running' | 'review' | 'todo'

const OPEN_GROUPS: readonly OpenGroup[] = [
  'unread',
  'running',
  'review',
  'todo',
]

const GROUP_WORDS: Record<OpenGroup, MessageKey> = {
  unread: 'jobs.group.unread',
  running: 'jobs.group.running',
  review: 'jobs.group.review',
  todo: 'jobs.group.todo',
}

const GROUP_NAMES: Record<'waiting' | OpenGroup | 'finished', MessageKey> = {
  waiting: 'jobs.groupName.waiting',
  unread: 'jobs.groupName.unread',
  running: 'jobs.groupName.running',
  review: 'jobs.groupName.review',
  todo: 'jobs.groupName.todo',
  finished: 'jobs.groupName.finished',
}

// Each group's colour, beside its heading
const GROUP_DOT = {
  waiting: 'bg-danger',
  unread: 'bg-success',
  running: 'bg-warning',
  review: 'bg-accent',
  todo: 'bg-fg-subtle',
} as const

// A click on one of these is not one on the list's empty space
const NOT_GROUND =
  'button,a,input,select,textarea,label,summary,fieldset,table,article,dialog,[data-node],[role="menu"],[role="listbox"]'

const TH = 'px-3 py-2 font-medium'

const NO_GROUPS: SessionGroup[] = []
const NO_SESSIONS: Session[] = []
const NO_IDS: ReadonlySet<string> = new Set()

// The nearest ancestor that scrolls on its own (overflow auto or scroll)
function scrollParent(el: HTMLElement): HTMLElement | null {
  for (let p = el.parentElement; p; p = p.parentElement) {
    const { overflowY } = getComputedStyle(p)
    if (overflowY === 'auto' || overflowY === 'scroll') return p
  }
  return null
}

// Under a column's sticky heading (h-7), with some room
const JOB_TOP = 40

// The scroller's px-3 (overview-screen.tsx)
const EDGE = 12

// How long the list stays on the job a notification asked for: past the read
// after it and what loads late above it
const FOLLOW_MS = 15_000

// Scrolls the overview's own scroller, the one around list, and nothing else,
// until el is offset below its top. Found from list, not el: a finished job's
// table and the graph scroll sideways in boxes of their own, which count as
// scrollers. scrollIntoView (and a plain focus) also scroll every overflow:
// hidden ancestor up to the root when that scroller cannot bring el there
// (the columns scroll on their own, so it rarely can): the whole app went up
// by the header's height, cutting it off under the title bar above a blank
// band.
function scrollPlan(
  list: HTMLElement,
  el: HTMLElement,
  offset: (scroller: HTMLElement) => number,
) {
  const scroller = scrollParent(list)
  if (scroller)
    scroller.scrollTop +=
      el.getBoundingClientRect().top -
      scroller.getBoundingClientRect().top -
      offset(scroller)
}

// Sideways, on a wide screen: brings a card of the columns into what the
// details leave of the scroller, no further than it takes
function scrollAcross(list: HTMLElement, el: HTMLElement, aside: number) {
  const scroller = scrollParent(list)
  if (!scroller || !el.closest('[data-columns]')) return
  const box = scroller.getBoundingClientRect()
  const card = el.getBoundingClientRect()
  const right = card.right - (box.right - aside) + EDGE
  const left = card.left - box.left - EDGE
  if (left < 0) scroller.scrollLeft += left
  else if (right > 0) scroller.scrollLeft += Math.min(right, left)
}

// The overview's Plan: the jobs an orchestrator agent handed out, kept by
// the server (use-jobs.ts), in columns by what they need from the user
// (on a phone one under another), the finished ones in a table. A full
// client's job opens its details: over the right of a wide screen's list, in a
// sheet anywhere else.
export function OverviewJobs({
  readOnly,
  agents,
  onOpenPane,
  focus,
  onFocused,
  activityOpen,
  wide,
  covered,
  detailSlot,
  onCloseActivity,
  groups = NO_GROUPS,
  sessions = NO_SESSIONS,
  hiddenGroupIds = NO_IDS,
  ownerFilter,
  onClearOwner,
  onFilterOwner,
}: Props) {
  const { t, locale } = useT()
  const store = useJobs()
  // Their panes named as the tabs show them, not by the backend's own names
  const allJobs = useMemo(
    () => jobsWithShownPanes(store.jobs, sessions, groups),
    [store.jobs, sessions, groups],
  )
  const allAsks = useMemo(
    () => asksWithShownPanes(store.asks, sessions, groups),
    [store.asks, sessions, groups],
  )
  // Without the hidden workspaces' jobs; their groups left out of what can
  // be picked, and named by a common label wherever an id is shown
  const hiding = hiddenGroupIds.size > 0
  const visibleJobs = hiding
    ? allJobs.filter((j) => !hiddenGroupIds.has(jobWorkspace(j)))
    : allJobs
  // Nor the questions about those jobs: their text may name the project
  const visibleQuestions = visibleAsks(allAsks, allJobs, hiddenGroupIds)
  // One orchestrator's alone: an empty list once it no longer runs
  const jobs =
    ownerFilter === undefined
      ? visibleJobs
      : visibleJobs.filter((j) => jobOwnedByPane(j, ownerFilter))
  const asks =
    ownerFilter === undefined
      ? visibleQuestions
      : visibleQuestions.filter((a) => a.live?.paneId === ownerFilter)
  const ownerRef =
    ownerFilter === undefined
      ? ''
      : visibleUnsafe(
          visibleJobs
            .flatMap((j) => j.owners ?? [])
            .find((o) => o.paneId === ownerFilter)?.ref ||
            visibleQuestions.find((a) => a.live?.paneId === ownerFilter)?.live
              ?.ref ||
            ownerFilter,
        )
  const pickable = hiding
    ? groups.filter((g) => !hiddenGroupIds.has(g.id))
    : groups
  const named = hiding
    ? groups.map((g) =>
        hiddenGroupIds.has(g.id) ? { ...g, name: t('shell.hidden.label') } : g,
      )
    : groups
  const now = useNow(store.clockOffset)
  const titleId = useId()
  const finishedId = useId()
  const detailTitleId = useId()
  const titleRef = useRef<HTMLHeadingElement>(null)
  const listRef = useRef<HTMLDivElement>(null)
  // The details over a wide screen's list
  const asideRef = useRef<HTMLElement>(null)
  const [showFinished, setShowFinished] = useState(false)
  // undefined: no editor; null: a new job
  const [editing, setEditing] = useState<Job | null | undefined>()
  const [granting, setGranting] = useState<Job | null>(null)
  // A job of the chain whose approval is open
  const [chaining, setChaining] = useState<string | null>(null)
  // The job whose details are open, by id: read again from each read
  const [selectedId, setSelectedId] = useState<string | null>(null)
  // The job a notification asked for, until it is shown: a page that slept
  // may hear of it before the read that lists it. laidOut: what hid it was
  // put aside, so the next render draws it
  const [asked, setAsked] = useState<{ id: string; laidOut?: boolean }>()
  const askedJob = asked && visibleJobs.find((j) => j.id === asked.id)
  // The last one shown so: marked on a view-only device, which opens no
  // details, and shown over the workspace filter until that is changed
  const [revealedId, setRevealedId] = useState<string>()
  // The job the list stays on for a while once shown: the list a page that
  // slept holds is old, and the next read may move the job to another column
  // or to the finished ones
  const [followedId, setFollowedId] = useState<string>()
  // The sheet on how an agent fills the Plan
  const [setupOpen, setSetupOpen] = useState(false)
  const canWrite = !readOnly && !store.readOnly
  const shown = store.loaded && !store.unavailable
  // Any job not hidden, not only the orchestrator's: a schedule's or a
  // question's link opens one outside its filter too
  const selected = canWrite
    ? visibleJobs.find((j) => j.id === selectedId)
    : undefined
  const editorOpen = editing !== undefined || granting !== null
  // The workspace shown and the grouping, unless the server keeps no
  // workspace a client sets (an older one): every job then, flat
  const [view, setView] = usePlanView()
  const byWorkspace = store.jobFields.includes('workspace')
  // A workspace with no job now shows every workspace; the choice stays
  // saved, for when its job is listed there again (a workspace opened again,
  // a list read before its repository was known)
  const chosenFilter =
    byWorkspace && ownerFilter === undefined
      ? effectiveFilter(view.filter, jobs, named)
      : 'all'
  const revealedJob = jobs.find((j) => j.id === revealedId)
  const filter =
    revealedJob && filterJobs([revealedJob], chosenFilter).length === 0
      ? 'all'
      : chosenFilter
  const markedId = canWrite ? selected?.id : revealedId
  const grouped = byWorkspace && view.grouped
  // The words the jobs shown hold: this page's only
  const [query, setQuery] = useState('')
  const searching = query.trim() !== ''
  const graphView = view.layout === 'graph'
  const schedules = useMachineSupport('bridgeSchedules')

  useEffect(() => {
    if (!focus || !shown) return
    // Shown, so the title is drawn
    const title = titleRef.current!
    scrollPlan(listRef.current!, title, () => 0)
    title.focus({ preventScroll: true })
    setAsked(focus.job ? { id: focus.job } : undefined)
    setFollowedId(undefined)
    onFocused?.()
  }, [focus, shown, onFocused])
  // Scrolls to a job and gives its element; none when it is not drawn (the
  // graph leaves out a job with no dependency). In the middle, but at the
  // top where the sheet of its details covers what is below
  const sheeted = canWrite && !wide
  const showJob = useCallback(
    (id: string) => {
      const list = listRef.current
      const el = list?.querySelector<HTMLElement>(
        `[data-job="${id}"], [data-node="${id}"]`,
      )
      if (!list || !el) return null
      scrollPlan(list, el, (scroller) =>
        sheeted
          ? JOB_TOP
          : Math.max(JOB_TOP, (scroller.clientHeight - el.offsetHeight) / 2),
      )
      if (wide) scrollAcross(list, el, asideRef.current?.offsetWidth ?? 0)
      return el
    },
    [sheeted, wide],
  )
  useEffect(() => {
    if (!asked || !askedJob) return
    if (!asked.laidOut) {
      // First what hides the job goes, and what changes the layout comes
      setQuery('')
      if (ownerFilter !== undefined && !jobOwnedByPane(askedJob, ownerFilter))
        onClearOwner?.()
      if (jobFinished(askedJob.state)) setShowFinished(true)
      onCloseActivity?.()
      if (canWrite && wide) setSelectedId(asked.id)
      setRevealedId(asked.id)
      setAsked({ id: asked.id, laidOut: true })
      return
    }
    const el = showJob(asked.id)
    const button = el?.matches('button')
      ? el
      : el?.querySelector<HTMLElement>('button[aria-pressed]')
    button?.focus({ preventScroll: true })
    // After the focus: the sheet gives it back to the job as it closes
    if (sheeted) setSelectedId(asked.id)
    setFollowedId(asked.id)
    setAsked(undefined)
  }, [
    asked,
    askedJob,
    canWrite,
    wide,
    sheeted,
    showJob,
    ownerFilter,
    onClearOwner,
    onCloseActivity,
  ])
  const followedFinished = visibleJobs.some(
    (j) => j.id === followedId && jobFinished(j.state),
  )
  useEffect(() => {
    if (followedFinished) setShowFinished(true)
  }, [followedFinished])
  // Each render may have moved it (a read), and so may what draws itself
  // later (the schedules' banners, the observer below)
  useLayoutEffect(() => {
    if (followedId) showJob(followedId)
  })
  useEffect(() => {
    const list = listRef.current
    if (!followedId || !list) return
    const observer =
      typeof ResizeObserver === 'undefined'
        ? undefined
        : new ResizeObserver(() => showJob(followedId))
    observer?.observe(list)
    const stop = () => setFollowedId(undefined)
    const timer = setTimeout(stop, FOLLOW_MS)
    // The user takes the list over. Not from the details' sheet, a dialog
    // drawn inside the same scroller
    const scroller = scrollParent(list) ?? list
    const onInput = (e: Event) => {
      if (!(e.target as Element).closest('dialog')) stop()
    }
    const inputs = ['wheel', 'touchstart', 'pointerdown', 'keydown']
    for (const type of inputs)
      scroller.addEventListener(type, onInput, { passive: true })
    return () => {
      observer?.disconnect()
      clearTimeout(timer)
      for (const type of inputs) scroller.removeEventListener(type, onInput)
    }
  }, [followedId, showJob])
  // A job gone from the ledger closes its details, unless its editor shows
  // why (removed elsewhere) and is still open
  useEffect(() => {
    if (selectedId && !selected && !editorOpen) setSelectedId(null)
  }, [selectedId, selected, editorOpen])
  // A wide screen's details float over the list, which does not move as they
  // open, change or close: the focus goes back to the job's card or row
  const floating = !!wide && !!selected
  const closeDetails = useCallback(() => {
    setSelectedId(null)
    setFollowedId(undefined)
    const el = listRef.current?.querySelector<HTMLElement>(
      `[data-job="${selectedId}"], [data-node="${selectedId}"]`,
    )
    const button = el?.matches('button')
      ? el
      : el?.querySelector<HTMLElement>('button')
    button?.focus({ preventScroll: true })
  }, [selectedId])
  // Escape closes them before it closes the overview (App.tsx listens on the
  // window, after the document), and so does a click on the list's empty space
  useEffect(() => {
    if (!floating || covered) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented || e.isComposing) return
      const target = e.target as Element | null
      if (
        target?.closest?.(
          'dialog,[role="dialog"],[role="menu"],[role="listbox"]',
        ) ||
        document.querySelector('dialog[open]')
      )
        return
      e.preventDefault()
      closeDetails()
    }
    const onClick = (e: MouseEvent) => {
      if ((e.target as Element).closest(NOT_GROUND)) return
      // The end of a selection of text
      if (window.getSelection()?.isCollapsed === false) return
      closeDetails()
    }
    const list = listRef.current
    const ground = list && (scrollParent(list) ?? list)
    document.addEventListener('keydown', onKey)
    ground?.addEventListener('click', onClick)
    return () => {
      document.removeEventListener('keydown', onKey)
      ground?.removeEventListener('click', onClick)
    }
  }, [floating, covered, closeDetails])
  // Another job's details start at their top
  useEffect(() => {
    if (selectedId && asideRef.current) asideRef.current.scrollTop = 0
  }, [selectedId])
  // The Activity opened: the details make room for it
  useEffect(() => {
    if (activityOpen) setSelectedId(null)
  }, [activityOpen])

  // A machine whose Termote keeps no ledger yet: what to run there, and
  // nothing to change here
  if (store.outdated)
    return (
      <section aria-labelledby={titleId} className="flex flex-col pb-4">
        <h3 id={titleId} className="sr-only">
          {t('jobs.title')}
        </h3>
        <div className="flex flex-col items-center gap-1.5 rounded-panel border border-dashed border-border-strong px-4 py-8 text-center">
          <CircleArrowUp
            size={22}
            aria-hidden="true"
            className="text-fg-subtle"
          />
          <p className="m-0 mt-1 font-medium text-fg">
            {t('jobs.outdated.title')}
          </p>
          <p className="m-0 text-[12px] text-fg-muted">
            {t('jobs.outdated.hint')}
          </p>
        </div>
      </section>
    )
  if (store.unavailable || (!store.loaded && !store.error)) return null
  const shownJobs = searchJobs(filterJobs(jobs, filter), query, groups)
  const jobGroups = groupJobs(shownJobs)
  const groupIds = groups.map((g) => g.id)
  // An ask's job opens as its card would, never closed by it
  const openJob = (id: string) => {
    setFollowedId(undefined)
    setSelectedId(id)
    if (wide) onCloseActivity?.()
  }
  const choose = (job: Job) => {
    if (job.id === selectedId) {
      setSelectedId(null)
      return
    }
    setSelectedId(job.id)
    if (wide) onCloseActivity?.()
  }
  // scroll-mt-7: a card scrolled to, or its button focused, stops below its
  // column's sticky heading (h-7), never under it. On the button too: a
  // margin counts only on the element brought into view
  const card = (job: Job) => (
    <li key={job.id} data-job={job.id} className="scroll-mt-7 **:scroll-mt-7">
      <JobCard
        job={job}
        now={now}
        onSelect={canWrite ? choose : undefined}
        selected={job.id === markedId}
        jobs={allJobs}
        hidden={hiddenGroupIds}
        onFilterOwner={onFilterOwner}
        workspace={
          jobWorkspace(job)
            ? workspaceName(jobWorkspace(job), named)
            : undefined
        }
      />
    </li>
  )
  const cards = (jobs: Job[]) => (
    <ul className="m-0 flex list-none flex-col gap-2 p-0">{jobs.map(card)}</ul>
  )
  // Keyed by group, not by its heading: a count changing keeps the column,
  // and the focus on its cards
  const column = (
    group: keyof typeof GROUP_DOT,
    heading: string,
    jobs: Job[],
    empty?: string,
  ) => (
    <div key={group} className="flex min-w-0 flex-col gap-2">
      {/* Stays at the top of the overview's scroller while its column is on
        screen. -top-3 cancels that scroller's py-3 (overview-screen.tsx),
        which a sticky box keeps clear of: the cards would show through the
        gap above it. bg-bg is the overview's own, in every theme */}
      <h4 className="sticky -top-3 z-10 m-0 flex h-7 shrink-0 items-center gap-1.5 bg-bg text-[12px] font-semibold text-fg-muted">
        <span
          aria-hidden="true"
          className={`size-2 shrink-0 rounded-full ${GROUP_DOT[group]}`}
        />
        {heading}
      </h4>
      {jobs.length > 0 && grouped ? (
        jobsByWorkspace(jobs, groupIds).map((w) => (
          <div key={w.workspace} className="flex flex-col gap-1.5">
            <h5 className="m-0 truncate text-[11px] font-medium text-fg-subtle">
              {w.workspace
                ? workspaceName(w.workspace, named)
                : t('jobs.filter.none')}
            </h5>
            {cards(w.jobs)}
          </div>
        ))
      ) : jobs.length > 0 ? (
        cards(jobs)
      ) : (
        <p className="m-0 rounded-panel border border-dashed border-border-strong px-3 py-4 text-center text-[12px] text-fg-subtle">
          {empty}
        </p>
      )}
    </div>
  )
  const open =
    jobGroups.waiting.length +
    OPEN_GROUPS.reduce((n, g) => n + jobGroups[g].length, 0)
  const emptyGroups = OPEN_GROUPS.filter((g) => jobGroups[g].length === 0)

  // The finished jobs' table leaves out a column no row has a value for
  const finishedCols = {
    tree: jobGroups.finished.some((j) => jobBranch(j)),
    changes: jobGroups.finished.some((j) => j.diff),
    updated: jobGroups.finished.some((j) =>
      Number.isFinite(Date.parse(j.updated)),
    ),
  }
  // When each finished job may be removed, and how many soon or now
  const expiries = new Map(
    jobGroups.finished.map((j) => [
      j.id,
      jobExpiry(j, store.finishedKeepMs, now),
    ]),
  )
  const expiring = [...expiries.values()].filter(Boolean).length
  const keepDays =
    store.finishedKeepMs === null
      ? 0
      : Math.max(1, Math.round(store.finishedKeepMs / 86_400_000))

  const canChain = store.jobFields.includes('afterCheck')
  const detail = selected && (
    <JobDetail
      // Nothing begun in one job's details stays for the next one's
      key={selected.id}
      job={selected}
      now={now}
      onOpenPane={
        selected.live.paneId &&
        agents.some((a) => a.paneId === selected.live.paneId)
          ? onOpenPane
          : undefined
      }
      onEdit={setEditing}
      finishedKeepMs={store.finishedKeepMs}
      canEndGrants={store.canGrant}
      ciAvailable={store.ciAvailable}
      jobs={allJobs}
      groups={named}
      sessions={sessions}
      onOpenJob={openJob}
      canChain={canChain}
      onApproveChain={setChaining}
      onGrants={
        !jobFinished(selected.state) &&
        (selected.agent || selected.grants?.length)
          ? setGranting
          : undefined
      }
    />
  )
  const selectedTitle = selected ? visibleUnsafe(selected.title) : ''
  // The jobs of the selected one's column (or of the finished ones) as they
  // are listed, for the details' buttons to the job before and after it
  const stepGroup =
    selected &&
    (['waiting', ...OPEN_GROUPS, 'finished'] as const).find((g) =>
      jobGroups[g].some((j) => j.id === selected.id),
    )
  const steps = !stepGroup
    ? []
    : grouped && stepGroup !== 'finished'
      ? jobsByWorkspace(jobGroups[stepGroup], groupIds).flatMap((w) => w.jobs)
      : jobGroups[stepGroup]
  const stepAt = steps.findIndex((j) => j.id === selected?.id)
  const step = (by: 1 | -1) => {
    const next = steps[stepAt + by]
    if (!next) return
    setFollowedId(undefined)
    setSelectedId(next.id)
    // Up or down only, and only when it is out of sight
    const list = listRef.current!
    const el = list.querySelector<HTMLElement>(
      `[data-job="${next.id}"], [data-node="${next.id}"]`,
    )
    const scroller = scrollParent(list)
    if (!el || !scroller) return
    const box = scroller.getBoundingClientRect()
    const at = el.getBoundingClientRect()
    if (at.top < box.top + JOB_TOP) scrollPlan(list, el, () => JOB_TOP)
    else if (at.bottom > box.bottom - EDGE)
      scrollPlan(list, el, (s) =>
        Math.max(JOB_TOP, s.clientHeight - at.height - EDGE),
      )
  }
  // A search shows every finished job it matches, as the open ones
  const finishedOpen = showFinished || searching

  return (
    <section aria-labelledby={titleId} className="@container flex h-full">
      {/* On a wide screen the columns keep their width and go past the right
        edge, where the overview's scroller takes them; what is above and
        below them stays in place meanwhile, as wide as the screen's part */}
      <div
        ref={listRef}
        className={`flex flex-col gap-4 pb-4 ${
          wide
            ? 'w-max min-w-full shrink-0 [&>:not([data-columns])]:sticky [&>:not([data-columns])]:left-0 [&>:not([data-columns])]:w-[100cqw]'
            : 'min-w-0 flex-1'
        }`}
      >
        <div className="flex flex-wrap items-center gap-3">
          {/* The tab says Plan: its name is for a screen reader, and where a
            job's notification puts the focus */}
          <h3 id={titleId} ref={titleRef} tabIndex={-1} className="sr-only">
            {t('jobs.title')}
          </h3>
          {open > 0 && (
            <p className="m-0 text-fg-muted">
              {t('jobs.openCount', { count: open })}
              {emptyGroups.length > 0 && (
                <span className="text-fg-subtle">
                  {' · '}
                  {emptyGroups
                    .map((g) =>
                      t('jobs.groupEmpty', { name: t(GROUP_NAMES[g]) }),
                    )
                    .join(' · ')}
                </span>
              )}
            </p>
          )}
          <span className="flex-1" />
          {/* Every role and mode: a view-only device reads it too */}
          <IconButton
            onClick={() => setSetupOpen(true)}
            aria-label={t('jobs.setup.open')}
            title={t('jobs.setup.open')}
            className="text-fg-subtle"
          >
            <CircleHelp size={16} aria-hidden="true" />
          </IconButton>
          {canWrite && (
            <Button variant="primary" onClick={() => setEditing(null)}>
              <Plus size={14} aria-hidden="true" />
              {t('jobs.new')}
            </Button>
          )}
        </div>
        {ownerFilter !== undefined && (
          <div className="flex">
            <span
              data-testid="plan-owner-chip"
              className="inline-flex min-w-0 items-center gap-1.5 rounded-full border border-border bg-accent-soft py-0.5 pr-0.5 pl-2.5 text-[12px] text-accent-text"
            >
              <GitFork size={12} aria-hidden="true" className="shrink-0" />
              <span className="truncate">
                {t('jobs.owner.chip', { ref: ownerRef })}
              </span>
              <button
                type="button"
                onClick={onClearOwner}
                aria-label={t('jobs.owner.clear')}
                title={t('jobs.owner.clear')}
                className={`flex size-5 shrink-0 items-center justify-center rounded-full hover:bg-surface-raised pointer-coarse:size-8 ${FOCUS_RING}`}
              >
                <X size={12} aria-hidden="true" />
              </button>
            </span>
          </div>
        )}
        {store.error && (
          <p role="status" className="m-0 text-[12px] text-fg-muted">
            {t('jobs.readFailed')}
          </p>
        )}
        <OverviewAsks
          asks={asks}
          readOnly={!canWrite || store.asksReadOnly}
          canReview={store.asksCanReview}
          outdated={store.asksOutdated}
          now={now}
          onOpenJob={canWrite ? openJob : undefined}
          openableJobs={new Set(visibleJobs.map((j) => j.id))}
          onOpenPane={canWrite ? onOpenPane : undefined}
          openablePanes={new Set(agents.map((a) => a.paneId))}
        />
        {/* The schedules' missed runs, beside what else waits on the user:
          none on a view-only device */}
        {!readOnly && schedules === 'ready' && (
          <ScheduleMissedBanners hiddenGroupIds={hiddenGroupIds} />
        )}
        {jobs.length > 0 && (
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            <JobSearchField value={query} onChange={setQuery} />
            {/* A view-only device has both too: only how this browser shows
              the plan */}
            <fieldset className="m-0 flex rounded-control border border-border p-0.5">
              <legend className="sr-only">{t('jobs.layout.label')}</legend>
              {(['columns', 'graph'] as const).map((layout) => (
                <button
                  key={layout}
                  type="button"
                  aria-pressed={view.layout === layout}
                  onClick={() => setView({ ...view, layout })}
                  className={`h-7 rounded-control px-2.5 text-[12px] pointer-coarse:h-touch ${
                    view.layout === layout
                      ? 'bg-surface-raised font-medium text-fg'
                      : 'text-fg-muted hover:text-fg'
                  } ${FOCUS_RING}`}
                >
                  {t(
                    layout === 'graph'
                      ? 'jobs.layout.graph'
                      : 'jobs.layout.columns',
                  )}
                </button>
              ))}
            </fieldset>
            {byWorkspace && ownerFilter === undefined && (
              <JobWorkspaceFilter
                jobs={jobs}
                groups={named}
                view={{ ...view, filter, grouped }}
                onChange={(next) => {
                  setRevealedId(undefined)
                  setView(next)
                }}
              />
            )}
          </div>
        )}
        {/* A search with no open job to show: whether a finished one holds
          it, below, rather than every job being finished */}
        {searching && open === 0 && (
          <div
            role="status"
            className="flex flex-col items-center gap-1.5 rounded-panel border border-dashed border-border-strong px-4 py-8 text-center"
          >
            <SearchX size={22} aria-hidden="true" className="text-fg-subtle" />
            <p className="m-0 mt-1 font-medium text-fg">
              {t('jobs.search.none', { query: query.trim() })}
            </p>
            <p className="m-0 text-[12px] text-fg-muted">
              {jobGroups.finished.length > 0
                ? t('jobs.search.finishedHint', {
                    count: jobGroups.finished.length,
                  })
                : t(
                    readOnly
                      ? 'jobs.search.noneHintBrief'
                      : 'jobs.search.noneHint',
                  )}
            </p>
          </div>
        )}
        {store.loaded && !searching && open === 0 && (
          <div className="flex flex-col items-center gap-1.5 rounded-panel border border-dashed border-border-strong px-4 py-8 text-center">
            {jobs.length === 0 ? (
              <ListTodo
                size={22}
                aria-hidden="true"
                className="text-fg-subtle"
              />
            ) : (
              <CircleCheck
                size={22}
                aria-hidden="true"
                className="text-success"
              />
            )}
            <p className="m-0 mt-1 font-medium text-fg">
              {jobs.length === 0 ? t('jobs.none') : t('jobs.noneOpen')}
            </p>
            <p className="m-0 text-[12px] text-fg-muted">
              {jobs.length === 0 ? (
                <Trans
                  k="jobs.noneHint"
                  tags={{
                    link: (s) => (
                      <button
                        type="button"
                        onClick={() => setSetupOpen(true)}
                        className={`text-accent hover:underline ${FOCUS_RING}`}
                      >
                        {s}
                      </button>
                    ),
                  }}
                />
              ) : (
                t('jobs.noneOpenHint')
              )}
            </p>
          </div>
        )}
        {open > 0 && graphView && (
          <JobGraph
            jobs={allJobs}
            filter={filter}
            hidden={hiddenGroupIds}
            search={query}
            groups={groups}
            selectedId={markedId}
            onSelect={canWrite ? choose : undefined}
            onApproveChain={
              canWrite && store.canGrant && canChain ? setChaining : undefined
            }
            onShowColumns={() => setView({ ...view, layout: 'columns' })}
          />
        )}
        {open > 0 && !graphView && (
          <>
            {/* Columns stretch to their row: side by side, each heading stays
              while the row's longest column scrolls by. On a wide screen of
              one width, in one row, whatever room there is; with the details
              open, room after the last one to scroll it out from under them */}
            <div
              data-columns
              className={`grid gap-3.5 ${
                wide
                  ? `w-max auto-cols-[20rem] grid-flow-col ${floating ? 'pr-[min(28.25rem,42cqw)]' : ''}`
                  : 'grid-cols-[repeat(auto-fit,minmax(min(100%,15rem),1fr))]'
              }`}
            >
              {column(
                'waiting',
                t('jobs.group.waiting', { count: jobGroups.waiting.length }),
                jobGroups.waiting,
                t('jobs.waitingNone'),
              )}
              {OPEN_GROUPS.map(
                (g) =>
                  jobGroups[g].length > 0 &&
                  column(
                    g,
                    t(GROUP_WORDS[g], { count: jobGroups[g].length }),
                    jobGroups[g],
                  ),
              )}
            </div>
          </>
        )}
        {jobGroups.finished.length > 0 && (
          <div className="flex flex-col gap-1.5">
            <Button
              size="sm"
              variant="ghost"
              className="self-start"
              aria-expanded={finishedOpen}
              aria-controls={finishedId}
              disabled={searching}
              onClick={() => setShowFinished((v) => !v)}
            >
              <ChevronDown
                size={14}
                aria-hidden="true"
                className={finishedOpen ? 'rotate-180' : ''}
              />
              {expiring > 0
                ? t('jobs.group.finishedExpiring', {
                    total: jobGroups.finished.length,
                    count: expiring,
                  })
                : t('jobs.group.finished', {
                    count: jobGroups.finished.length,
                  })}
            </Button>
            {finishedOpen && store.finishedKeepMs !== null && (
              <p className="m-0 text-[12px] text-fg-subtle">
                {t('jobs.finishedKeep', { count: keepDays })}
                {store.jobsMax !== null &&
                  `${LANGUAGES[locale].sentenceGap}${t('jobs.finishedCap', { max: store.jobsMax })}`}
              </p>
            )}
            {finishedOpen && (
              <div
                id={finishedId}
                className="overflow-x-auto rounded-panel border border-border bg-surface ui-terminal:bg-bg"
              >
                <table className="w-full border-collapse text-left text-[12px]">
                  <caption className="sr-only">{t('jobs.table.label')}</caption>
                  <thead className="text-fg-subtle">
                    <tr className="border-b border-border">
                      <th scope="col" className={TH}>
                        {t('jobs.table.job')}
                      </th>
                      <th scope="col" className={TH}>
                        {t('jobs.table.state')}
                      </th>
                      {finishedCols.tree && (
                        <th scope="col" className={TH}>
                          {t('jobs.table.worktree')}
                        </th>
                      )}
                      {finishedCols.changes && (
                        <th scope="col" className={TH}>
                          {t('jobs.table.changes')}
                        </th>
                      )}
                      {finishedCols.updated && (
                        <th scope="col" className={`${TH} text-right`}>
                          {t('jobs.table.updated')}
                        </th>
                      )}
                    </tr>
                  </thead>
                  <tbody>
                    {jobGroups.finished.map((job) => {
                      const title = visibleUnsafe(job.title)
                      const branch = jobBranch(job)
                      const isSelected = job.id === markedId
                      const expiry = expiries.get(job.id)
                      return (
                        <tr
                          key={job.id}
                          data-job={job.id}
                          className={`border-b border-border last:border-b-0 ${isSelected ? 'bg-accent/10' : ''}`}
                        >
                          <th scope="row" className="px-2.5 py-1 font-medium">
                            {canWrite ? (
                              <button
                                type="button"
                                onClick={() => choose(job)}
                                aria-pressed={isSelected}
                                className={`min-h-touch rounded-control text-left text-accent hover:underline ${FOCUS_RING}`}
                              >
                                {title}
                              </button>
                            ) : (
                              title
                            )}
                          </th>
                          <td className="px-2.5 py-1 text-fg-muted">
                            {t(JOB_STATE_WORDS[job.state])}
                          </td>
                          {finishedCols.tree && (
                            <td className="px-2.5 py-1 font-term text-fg-muted">
                              {branch && visibleUnsafe(branch)}
                            </td>
                          )}
                          {finishedCols.changes && (
                            <td className="whitespace-nowrap px-2.5 py-1 text-fg-muted">
                              {job.diff &&
                                `${t('jobs.card.commits', { count: job.diff.commits })} · ${t('jobs.card.files', { count: job.diff.files })}`}
                            </td>
                          )}
                          {finishedCols.updated && (
                            <td className="px-3 py-1 text-right text-fg-muted">
                              <span className="whitespace-nowrap">
                                {sessionAge(job.updated, now, t)}
                              </span>
                              {expiry && (
                                <span className="block whitespace-normal text-warning">
                                  {expiry.kind === 'soon'
                                    ? t('jobs.expiry.soon', {
                                        count: expiry.days,
                                      })
                                    : t('jobs.expiry.due')}
                                </span>
                              )}
                            </td>
                          )}
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        )}
        {/* None on a view-only device, which may not read them; a machine
          without them for this page is told so once */}
        {!readOnly && schedules === 'old' && <SchedulesTooOld />}
        {!readOnly && schedules === 'ready' && (
          <>
            <OverviewSchedules
              groups={pickable}
              named={named}
              hiddenGroupIds={hiddenGroupIds}
              onOpenJob={canWrite ? openJob : undefined}
            />
            <OverviewPRTriggers
              groups={pickable}
              named={named}
              hiddenGroupIds={hiddenGroupIds}
              onOpenJob={canWrite ? openJob : undefined}
            />
          </>
        )}
      </div>
      {wide &&
        detail &&
        detailSlot &&
        createPortal(
          <aside
            ref={asideRef}
            aria-labelledby={detailTitleId}
            className="absolute inset-y-0 right-0 z-20 flex w-[min(27.5rem,40%)] flex-col gap-4 overflow-y-auto border-l border-border bg-surface px-5 py-4 shadow-[-12px_0_28px_rgb(0_0_0/0.14)] transition-[translate,opacity] duration-(--duration-base) ease-standard scrollbar-hover motion-safe:starting:translate-x-8 motion-safe:starting:opacity-0 ui-terminal:bg-bg ui-terminal:shadow-none"
          >
            <div className="-mx-2 -mt-1 flex items-center gap-0.5">
              {stepGroup && (
                <>
                  {/* aria-disabled, not disabled: the last step keeps the
                    focus on its button */}
                  <IconButton
                    size="sm"
                    onClick={() => step(-1)}
                    aria-disabled={stepAt === 0}
                    aria-label={t('jobs.detail.previous')}
                    title={t('jobs.detail.previous')}
                    className="aria-disabled:cursor-default aria-disabled:opacity-40"
                  >
                    <ChevronUp size={16} aria-hidden="true" />
                  </IconButton>
                  <IconButton
                    size="sm"
                    onClick={() => step(1)}
                    aria-disabled={stepAt === steps.length - 1}
                    aria-label={t('jobs.detail.next')}
                    title={t('jobs.detail.next')}
                    className="aria-disabled:cursor-default aria-disabled:opacity-40"
                  >
                    <ChevronDown size={16} aria-hidden="true" />
                  </IconButton>
                  <p
                    role="status"
                    className="m-0 min-w-0 truncate pl-1.5 text-[12px] text-fg-muted"
                  >
                    {t('jobs.detail.place', {
                      group: t(GROUP_NAMES[stepGroup]),
                      n: stepAt + 1,
                      total: steps.length,
                    })}
                  </p>
                </>
              )}
              <span className="flex-1" />
              <IconButton
                size="sm"
                onClick={closeDetails}
                aria-label={t('jobs.detail.close')}
                title={t('jobs.detail.close')}
              >
                <X size={16} aria-hidden="true" />
              </IconButton>
            </div>
            <h3
              id={detailTitleId}
              className="m-0 break-words text-[17px] font-semibold"
            >
              {selectedTitle}
            </h3>
            {detail}
          </aside>,
          detailSlot,
        )}
      {/* On a narrow screen a sheet, out of the way while the job's editor
        or grants show (never two modals at once) */}
      <Sheet
        isOpen={!wide && !!detail && !editorOpen}
        onClose={() => setSelectedId(null)}
        title={selectedTitle}
        closeLabel={t('jobs.detail.close')}
      >
        {/* Top padding too: the detail's status line sits 8px up to hug the
          aside's title, and would slip under the sheet's header without it */}
        <div className="overflow-y-auto p-4">{detail}</div>
      </Sheet>
      {editing !== undefined && (
        <JobEditSheet
          job={editing}
          agents={agents}
          jobs={allJobs}
          groups={pickable}
          fields={store.jobFields}
          ciAvailable={store.ciAvailable}
          onClose={() => setEditing(undefined)}
        />
      )}
      {chaining !== null && (
        <JobChainApproveSheet
          jobId={chaining}
          jobs={allJobs}
          groups={groups}
          onClose={() => setChaining(null)}
        />
      )}
      {granting && (
        <JobGrantSheet
          job={granting}
          sessions={sessions}
          groups={groups}
          canGrant={store.canGrant}
          ciAvailable={store.ciAvailable}
          now={now}
          onClose={() => setGranting(null)}
        />
      )}
      <OrchestratorSetupSheet
        isOpen={setupOpen}
        onClose={() => setSetupOpen(false)}
      />
    </section>
  )
}
