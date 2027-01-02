import {
  CalendarClock,
  CircleAlert,
  Pencil,
  Plus,
  ShieldAlert,
  Trash2,
} from 'lucide-react'
import { useId, useState } from 'react'
import { agentLabel } from '../chat-agents'
import type { Schedule, ScheduleProposal } from '../hooks/use-mux-api'
import {
  dismissProposal,
  enableSchedule,
  removeSchedule,
  useSchedules,
} from '../hooks/use-schedules'
import { useT } from '../i18n/i18n-context'
import type { SessionGroup } from '../types/session'
import { runModeText } from '../utils/agent-modes'
import { workspaceName } from '../utils/jobs'
import { scheduleTime } from '../utils/schedules'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { JOB_STATE_WORDS } from './job-card'
import {
  type ScheduleDraftSource,
  ScheduleEditSheet,
  scheduleErrorText,
} from './schedule-edit-sheet'
import { SchedulesTooOld } from './schedules-too-old'
import { Button, FOCUS_RING, IconButton } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'
import { Switch } from './ui/switch'

interface Props {
  // The workspaces a schedule can be given (the open ones not hidden here)
  groups: readonly SessionGroup[]
  // Every workspace, a hidden one under a common name
  named: readonly SessionGroup[]
  // Workspaces hidden on this browser: their schedules and proposals are
  // left out, as their jobs are
  hiddenGroupIds: ReadonlySet<string>
  // Opens a job's details in the Plan, as its card would
  onOpenJob?: (id: string) => void
}

const NOTE = 'm-0 flex items-start gap-1.5 text-[12px]'

// The Plan's schedules: the open machine's, else this server's, each adding a job at the times
// its cron expression names, which the dispatcher then starts (a missed
// run is told near the top of the Plan, ScheduleMissedBanners), and the
// schedules an agent proposed wait here for the user to edit and save.
// Only a browser signed in to the server the page came from saves one
// (saving approves it).
export function OverviewSchedules({
  groups,
  named,
  hiddenGroupIds,
  onOpenJob,
}: Props) {
  const { t, locale } = useT()
  const titleId = useId()
  const store = useSchedules()
  // undefined: no editor
  const [editing, setEditing] = useState<ScheduleDraftSource | undefined>()
  const [deleting, setDeleting] = useState<Schedule | null>(null)
  // What is being changed (a schedule's or a proposal's id), one at a time
  const [busy, setBusy] = useState<string | null>(null)
  // A refusal, by the id of what it was about
  const [problem, setProblem] = useState<{ id: string; text: string } | null>(
    null,
  )
  // For the triggers too, which came in the same release
  if (store.outdated) return <SchedulesTooOld />
  if (store.unavailable) return null
  const heading = (
    <h4
      id={titleId}
      className="m-0 flex items-center gap-1.5 text-[12px] font-semibold text-fg-muted"
    >
      <CalendarClock size={14} aria-hidden="true" />
      {t('jobs.schedules.title')}
    </h4>
  )
  const readFailed = store.error && (
    <p role="status" className="m-0 text-[12px] text-fg-muted">
      {t('jobs.schedules.readFailed')}
    </p>
  )
  // Never read yet: the first read's failure is told, with nothing to do
  // until one succeeds
  if (!store.loaded)
    return store.error ? (
      <section aria-labelledby={titleId} className="flex flex-col gap-2">
        {heading}
        {readFailed}
      </section>
    ) : null

  const visible = (workspace?: string) =>
    !workspace || !hiddenGroupIds.has(workspace)
  const schedules = store.schedules.filter((s) => visible(s.workspace))
  const proposals = store.proposals.filter((p) => visible(p.workspace))
  const canChange = store.canGrant && !store.readOnly
  const canWrite = !store.readOnly

  const act = async (id: string, op: () => Promise<unknown>) => {
    setBusy(id)
    setProblem(null)
    try {
      await op()
    } catch (err) {
      setProblem({ id, text: scheduleErrorText(err, t) })
    } finally {
      setBusy(null)
    }
  }
  const remove = (s: Schedule) => {
    setDeleting(null)
    void act(s.id, () => removeSchedule(s))
  }
  const problemOf = (id: string) =>
    problem?.id === id && (
      <p role="alert" className="m-0 text-[12px] text-danger">
        {problem.text}
      </p>
    )

  const row = (s: Schedule) => {
    const title = visibleUnsafe(s.title)
    const repo = visibleUnsafe(s.repoLabel)
    const open = !!s.workspace
    const latest = s.jobs[0]
    const stale = s.stale ?? []
    return (
      <li
        key={s.id}
        className="flex flex-col gap-1.5 rounded-panel border border-border bg-surface px-3 py-2.5 ui-terminal:bg-bg"
      >
        <div className="flex items-start gap-2">
          <div className="flex min-w-0 flex-1 flex-col gap-0.5">
            <span className="break-words font-medium text-fg">{title}</span>
            <span className="break-all font-term text-[11px] text-fg-muted">
              {t('jobs.schedules.when', {
                repo,
                cron: visibleUnsafe(s.cron),
                timezone: visibleUnsafe(s.timezone),
              })}
            </span>
            <span className="text-[12px] text-fg-muted">
              {t('jobs.run.summary', {
                kind: agentLabel(s.run.kind),
                mode: runModeText(s.run, t, visibleUnsafe),
              })}
            </span>
          </div>
          <Switch
            label={t('jobs.schedules.switch', { title })}
            checked={s.enabled}
            disabled={!canChange || busy !== null}
            onChange={(on) => {
              // Saving approves: what is not approved as it is, the user
              // sees first
              if (s.approved) void act(s.id, () => enableSchedule(s, on))
              else setEditing({ schedule: s, enable: on })
            }}
          />
          {canWrite && (
            <>
              <IconButton
                size="sm"
                onClick={() => setEditing({ schedule: s })}
                aria-label={t('jobs.schedules.editLabel', { title })}
                title={t('jobs.schedules.editLabel', { title })}
              >
                <Pencil size={14} aria-hidden="true" />
              </IconButton>
              <IconButton
                size="sm"
                disabled={busy !== null}
                onClick={() => setDeleting(s)}
                aria-label={t('jobs.schedules.deleteLabel', { title })}
                title={t('jobs.schedules.deleteLabel', { title })}
              >
                <Trash2 size={14} aria-hidden="true" />
              </IconButton>
            </>
          )}
        </div>
        <p className="m-0 text-[12px] text-fg-muted">
          {s.enabled && s.next
            ? t('jobs.schedules.next', {
                time: scheduleTime(s.next, s.timezone, locale),
              })
            : t('jobs.schedules.off')}
          {s.lastFire &&
            ` · ${t('jobs.schedules.last', {
              time: scheduleTime(s.lastFire, s.timezone, locale),
            })}`}
        </p>
        {latest && (
          <p className="m-0 flex flex-wrap items-center gap-1 text-[12px] text-fg-muted">
            {t('jobs.schedules.latest')}
            {onOpenJob ? (
              <button
                type="button"
                onClick={() => onOpenJob(latest.id)}
                className={`text-accent hover:underline ${FOCUS_RING}`}
              >
                {visibleUnsafe(latest.title)}
              </button>
            ) : (
              <span>{visibleUnsafe(latest.title)}</span>
            )}
            <span>{`· ${t(JOB_STATE_WORDS[latest.state] ?? 'jobs.state.todo')}`}</span>
          </p>
        )}
        {!open && (
          <p className={`${NOTE} text-warning`}>
            <CircleAlert
              size={14}
              aria-hidden="true"
              className="mt-px shrink-0"
            />
            <span>{t('jobs.schedules.repoClosed', { repo })}</span>
          </p>
        )}
        {s.busy && (
          <p className={`${NOTE} text-fg-muted`}>{t('jobs.schedules.busy')}</p>
        )}
        {s.checkoutClosed && s.checkout && (
          <p className={`${NOTE} text-warning`}>
            <CircleAlert
              size={14}
              aria-hidden="true"
              className="mt-px shrink-0"
            />
            <span className="break-words">
              {t('jobs.schedules.checkoutClosed', {
                path: visibleUnsafe(s.checkout),
              })}
            </span>
          </p>
        )}
        {!s.approved && (
          <p className={`${NOTE} text-warning`}>
            {t('jobs.schedules.unapproved')}
          </p>
        )}
        {s.unsupported && (
          <p className={`${NOTE} text-warning`}>
            {t('jobs.schedules.unsupported')}
          </p>
        )}
        {s.loosens && (
          <p className={`${NOTE} text-warning`}>
            <ShieldAlert
              size={14}
              aria-hidden="true"
              className="mt-px shrink-0"
            />
            <span>{t('jobs.schedules.loosens')}</span>
          </p>
        )}
        {stale.length > 0 && (
          <div className="flex flex-col gap-1 text-[12px] text-fg-muted">
            <p className="m-0">
              {t('jobs.schedules.stale', { count: stale.length, keep: s.keep })}
            </p>
            <ul className="m-0 flex list-none flex-wrap gap-x-3 gap-y-1 p-0">
              {stale.map((id) => {
                const job = s.jobs.find((j) => j.id === id)
                const name = visibleUnsafe(job?.title || id)
                return (
                  <li key={id}>
                    {onOpenJob ? (
                      <button
                        type="button"
                        onClick={() => onOpenJob(id)}
                        className={`text-accent hover:underline ${FOCUS_RING}`}
                      >
                        {name}
                      </button>
                    ) : (
                      name
                    )}
                  </li>
                )
              })}
            </ul>
          </div>
        )}
        {problemOf(s.id)}
      </li>
    )
  }

  const proposalRow = (p: ScheduleProposal) => {
    const title = visibleUnsafe(p.title)
    return (
      <li
        key={p.id}
        className="flex flex-col gap-1.5 rounded-panel border border-dashed border-border-strong px-3 py-2.5"
      >
        <span className="break-words font-medium text-fg">{title}</span>
        <span className="break-all font-term text-[11px] text-fg-muted">
          {t('jobs.schedules.when', {
            repo: p.repoLabel
              ? visibleUnsafe(p.repoLabel)
              : workspaceName(p.workspace, named),
            cron: visibleUnsafe(p.cron),
            timezone: visibleUnsafe(p.timezone),
          })}
        </span>
        <span className="text-[12px] text-fg-muted">
          {t('jobs.schedules.proposal.expires', {
            time: scheduleTime(p.expires, p.timezone, locale),
          })}
          {p.from && ` · ${t('jobs.schedules.proposal.from')}`}
        </span>
        {canWrite && (
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              variant="primary"
              aria-label={t('jobs.schedules.proposal.openLabel', { title })}
              onClick={() => setEditing({ proposal: p })}
            >
              {t('jobs.schedules.proposal.open')}
            </Button>
            <Button
              size="sm"
              disabled={busy !== null}
              aria-label={t('jobs.schedules.proposal.dismissLabel', { title })}
              onClick={() => void act(p.id, () => dismissProposal(p))}
            >
              {t('jobs.schedules.proposal.dismiss')}
            </Button>
          </div>
        )}
        {problemOf(p.id)}
      </li>
    )
  }

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        {heading}
        <span className="flex-1" />
        {canWrite && (
          <Button size="sm" onClick={() => setEditing(null)}>
            <Plus size={14} aria-hidden="true" />
            {t('jobs.schedules.new')}
          </Button>
        )}
      </div>
      {readFailed}
      {store.readOnly && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('jobs.schedules.readOnly')}
        </p>
      )}
      {!store.readOnly && !store.canGrant && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('jobs.schedules.userOnly')}
        </p>
      )}
      {proposals.length > 0 && (
        <div className="flex flex-col gap-1.5">
          <h5 className="m-0 text-[11px] font-medium text-fg-subtle">
            {t('jobs.schedules.proposals')}
          </h5>
          <ul className="m-0 flex list-none flex-col gap-2 p-0">
            {proposals.map(proposalRow)}
          </ul>
        </div>
      )}
      {schedules.length > 0 ? (
        <ul className="m-0 flex list-none flex-col gap-2 p-0">
          {schedules.map(row)}
        </ul>
      ) : (
        <p className="m-0 rounded-panel border border-dashed border-border-strong px-3 py-4 text-center text-[12px] text-fg-subtle">
          {t('jobs.schedules.none')}
        </p>
      )}
      {editing !== undefined && (
        <ScheduleEditSheet
          source={editing}
          groups={groups}
          named={named}
          canGrant={store.canGrant}
          readOnly={store.readOnly}
          preamble={store.preamble}
          checkouts={store.checkouts}
          onClose={() => setEditing(undefined)}
        />
      )}
      <ConfirmDialog
        isOpen={deleting !== null}
        title={t('jobs.schedules.deleteTitle', {
          title: visibleUnsafe(deleting?.title ?? ''),
        })}
        confirmLabel={t('jobs.schedules.delete')}
        destructive
        onConfirm={deleting ? () => remove(deleting) : undefined}
        onCancel={() => setDeleting(null)}
      >
        <p className="m-0">{t('jobs.schedules.deleteBody')}</p>
      </ConfirmDialog>
    </section>
  )
}
