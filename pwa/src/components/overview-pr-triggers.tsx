import {
  CircleAlert,
  GitPullRequest,
  Pencil,
  Plus,
  ShieldAlert,
  Trash2,
  X,
} from 'lucide-react'
import { useId, useState } from 'react'
import { agentLabel } from '../chat-agents'
import type { PRTrigger, PRTriggerPR } from '../hooks/use-mux-api'
import {
  dismissLegacyTriggers,
  enablePRTrigger,
  removePRTrigger,
  usePRTriggers,
} from '../hooks/use-pr-triggers'
import { formatDateTime } from '../i18n/format'
import { useT } from '../i18n/i18n-context'
import type { SessionGroup } from '../types/session'
import { errorKey } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { JOB_STATE_WORDS } from './job-card'
import { PRTriggerEditSheet, prTriggerErrorText } from './pr-trigger-edit-sheet'
import { Button, FOCUS_RING, IconButton } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'
import { Switch } from './ui/switch'

interface Props {
  // The workspaces a trigger can be given (the open ones not hidden here)
  groups: readonly SessionGroup[]
  // Every workspace, a hidden one under a common name
  named: readonly SessionGroup[]
  // Workspaces hidden on this browser: their triggers are left out, as
  // their jobs are
  hiddenGroupIds: ReadonlySet<string>
  // Opens a job's details in the Plan, as its card would
  onOpenJob?: (id: string) => void
}

const NOTE = 'm-0 flex items-start gap-1.5 text-[12px]'

// The Plan's pull request triggers: the open machine's, else this
// server's, each reading the
// open pull requests of a repository's GitHub repository and adding a job
// from its template for each new one into its base opened by an author it
// takes, and another round when new commits come, which the dispatcher then
// starts. Only a
// browser signed in to the server the page came from saves one (saving approves it).
export function OverviewPRTriggers({
  groups,
  named,
  hiddenGroupIds,
  onOpenJob,
}: Props) {
  const { t, locale } = useT()
  const titleId = useId()
  const store = usePRTriggers()
  // undefined: no editor; null: a new trigger
  const [editing, setEditing] = useState<PRTrigger | null | undefined>()
  const [deleting, setDeleting] = useState<PRTrigger | null>(null)
  // The trigger being changed, one at a time
  const [busy, setBusy] = useState<string | null>(null)
  // A refusal, by the id of the trigger it was about
  const [problem, setProblem] = useState<{ id: string; text: string } | null>(
    null,
  )
  // A machine too old is told once, by the schedules' section
  if (store.unavailable || store.outdated) return null
  const heading = (
    <h4
      id={titleId}
      className="m-0 flex items-center gap-1.5 text-[12px] font-semibold text-fg-muted"
    >
      <GitPullRequest size={14} aria-hidden="true" />
      {t('jobs.prTriggers.title')}
    </h4>
  )
  const readFailed = store.error && (
    <p role="status" className="m-0 text-[12px] text-fg-muted">
      {t('jobs.prTriggers.readFailed')}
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

  const triggers = store.triggers.filter(
    (tr) => !tr.workspace || !hiddenGroupIds.has(tr.workspace),
  )
  const canChange = store.canGrant && !store.readOnly
  const canWrite = !store.readOnly

  const act = async (id: string, op: () => Promise<unknown>) => {
    setBusy(id)
    setProblem(null)
    try {
      await op()
    } catch (err) {
      setProblem({ id, text: prTriggerErrorText(err, t) })
    } finally {
      setBusy(null)
    }
  }
  const remove = (tr: PRTrigger) => {
    setDeleting(null)
    void act(tr.id, () => removePRTrigger(tr))
  }

  const jobLink = (id: string, name: string) =>
    onOpenJob ? (
      <button
        type="button"
        onClick={() => onOpenJob(id)}
        className={`text-accent hover:underline ${FOCUS_RING}`}
      >
        {name}
      </button>
    ) : (
      <span>{name}</span>
    )

  const prRow = (pr: PRTriggerPR) => (
    <li key={pr.number} className="flex flex-wrap items-center gap-1">
      <span className="font-medium text-fg">
        {pr.round > 1
          ? t('jobs.prTriggers.prRound', {
              number: pr.number,
              round: pr.round,
            })
          : t('jobs.prTriggers.pr', { number: pr.number })}
      </span>
      <span className="font-term text-[11px]">{visibleUnsafe(pr.head)}</span>
      <span>·</span>
      {pr.waiting ? (
        <span>{t('jobs.prTriggers.waiting')}</span>
      ) : pr.jobTitle ? (
        <>
          {jobLink(pr.job, visibleUnsafe(pr.jobTitle))}
          {pr.jobState && (
            <span>{`· ${t(JOB_STATE_WORDS[pr.jobState] ?? 'jobs.state.todo')}`}</span>
          )}
        </>
      ) : (
        <span>{t('jobs.prTriggers.jobGone')}</span>
      )}
    </li>
  )

  const row = (tr: PRTrigger) => {
    const title = visibleUnsafe(tr.title)
    const repo = visibleUnsafe(tr.repoLabel)
    const mode = tr.run.mode || 'default'
    const lastPoll = Date.parse(tr.lastPoll ?? '')
    return (
      <li
        key={tr.id}
        className="flex flex-col gap-1.5 rounded-panel border border-border bg-surface px-3 py-2.5 ui-terminal:bg-bg"
      >
        <div className="flex items-start gap-2">
          <div className="flex min-w-0 flex-1 flex-col gap-0.5">
            <span className="break-words font-medium text-fg">{title}</span>
            <span className="break-all font-term text-[11px] text-fg-muted">
              {tr.ghRepo ? `${repo} · ${visibleUnsafe(tr.ghRepo)}` : repo}
            </span>
            <span className="break-words text-[12px] text-fg-muted">
              {t('jobs.prTriggers.authors', {
                logins: tr.authors
                  .map((a) => `@${visibleUnsafe(a.login)}`)
                  .join(', '),
              })}
            </span>
            <span className="text-[12px] text-fg-muted">
              {t('jobs.prTriggers.base', { base: visibleUnsafe(tr.base) })}
              {' · '}
              {t('jobs.run.summary', {
                kind: agentLabel(tr.run.kind),
                mode: visibleUnsafe(mode),
              })}
              {tr.run.branch && (
                <>
                  {' · '}
                  <span className="break-all font-term text-[11px]">
                    {visibleUnsafe(tr.run.branch)}
                  </span>
                </>
              )}
            </span>
          </div>
          <Switch
            label={t('jobs.prTriggers.switch', { title })}
            checked={tr.enabled}
            disabled={!canChange || busy !== null}
            onChange={(on) => void act(tr.id, () => enablePRTrigger(tr, on))}
          />
          {canWrite && (
            <>
              <IconButton
                size="sm"
                onClick={() => setEditing(tr)}
                aria-label={t('jobs.prTriggers.editLabel', { title })}
                title={t('jobs.prTriggers.editLabel', { title })}
              >
                <Pencil size={14} aria-hidden="true" />
              </IconButton>
              <IconButton
                size="sm"
                disabled={busy !== null}
                onClick={() => setDeleting(tr)}
                aria-label={t('jobs.prTriggers.deleteLabel', { title })}
                title={t('jobs.prTriggers.deleteLabel', { title })}
              >
                <Trash2 size={14} aria-hidden="true" />
              </IconButton>
            </>
          )}
        </div>
        <p className="m-0 text-[12px] text-fg-muted">
          {!tr.enabled
            ? t('jobs.prTriggers.off')
            : Number.isFinite(lastPoll)
              ? t('jobs.prTriggers.lastPoll', {
                  time: formatDateTime(lastPoll, locale),
                })
              : t('jobs.prTriggers.notPolled')}
        </p>
        {tr.error && (
          <p role="status" className={`${NOTE} text-danger`}>
            <CircleAlert
              size={14}
              aria-hidden="true"
              className="mt-px shrink-0"
            />
            <span>
              {t('jobs.prTriggers.error', { reason: t(errorKey(tr.error)) })}
            </span>
          </p>
        )}
        {tr.prs.length > 0 && (
          <ul
            aria-label={t('jobs.prTriggers.prs', { title })}
            className="m-0 flex list-none flex-col gap-1 p-0 text-[12px] text-fg-muted"
          >
            {tr.prs.map(prRow)}
          </ul>
        )}
        {!tr.workspace && (
          <p className={`${NOTE} text-warning`}>
            <CircleAlert
              size={14}
              aria-hidden="true"
              className="mt-px shrink-0"
            />
            <span>{t('jobs.prTriggers.repoClosed', { repo })}</span>
          </p>
        )}
        {!tr.approved && (
          <p className={`${NOTE} text-warning`}>
            {t('jobs.prTriggers.unapproved')}
          </p>
        )}
        {tr.unsupported && (
          <p className={`${NOTE} text-warning`}>
            {t('jobs.prTriggers.unsupported')}
          </p>
        )}
        {tr.loosens && (
          <p className={`${NOTE} text-warning`}>
            <ShieldAlert
              size={14}
              aria-hidden="true"
              className="mt-px shrink-0"
            />
            <span>{t('jobs.prTriggers.loosens')}</span>
          </p>
        )}
        {problem?.id === tr.id && (
          <p role="alert" className="m-0 text-[12px] text-danger">
            {problem.text}
          </p>
        )}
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
            {t('jobs.prTriggers.new')}
          </Button>
        )}
      </div>
      {readFailed}
      {store.legacyDropped && (
        <div
          role="status"
          className="flex items-start gap-1.5 rounded-control border border-warning/40 bg-warning/5 px-2.5 py-2 text-[12px] text-fg"
        >
          <CircleAlert
            size={14}
            aria-hidden="true"
            className="mt-px shrink-0 text-warning"
          />
          <span className="flex-1">{t('jobs.prTriggers.legacyDropped')}</span>
          {canWrite && (
            <IconButton
              size="sm"
              disabled={busy !== null}
              onClick={() => void act('legacy', dismissLegacyTriggers)}
              aria-label={t('jobs.prTriggers.legacyDismiss')}
              title={t('jobs.prTriggers.legacyDismiss')}
            >
              <X size={14} aria-hidden="true" />
            </IconButton>
          )}
        </div>
      )}
      {problem?.id === 'legacy' && (
        <p role="alert" className="m-0 text-[12px] text-danger">
          {problem.text}
        </p>
      )}
      {store.readOnly && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('jobs.prTriggers.readOnly')}
        </p>
      )}
      {!store.readOnly && !store.canGrant && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('jobs.prTriggers.userOnly')}
        </p>
      )}
      {triggers.length > 0 ? (
        <ul className="m-0 flex list-none flex-col gap-2 p-0">
          {triggers.map(row)}
        </ul>
      ) : (
        <p className="m-0 rounded-panel border border-dashed border-border-strong px-3 py-4 text-center text-[12px] text-fg-subtle">
          {t('jobs.prTriggers.none')}
        </p>
      )}
      {editing !== undefined && (
        <PRTriggerEditSheet
          trigger={editing}
          groups={groups}
          named={named}
          canGrant={store.canGrant}
          readOnly={store.readOnly}
          preamble={store.preamble}
          onClose={() => setEditing(undefined)}
        />
      )}
      <ConfirmDialog
        isOpen={deleting !== null}
        title={t('jobs.prTriggers.deleteTitle', {
          title: visibleUnsafe(deleting?.title ?? ''),
        })}
        confirmLabel={t('jobs.prTriggers.delete')}
        destructive
        onConfirm={deleting ? () => remove(deleting) : undefined}
        onCancel={() => setDeleting(null)}
      >
        <p className="m-0">{t('jobs.prTriggers.deleteBody')}</p>
      </ConfirmDialog>
    </section>
  )
}
