import { Check, Copy, ScrollText, X } from 'lucide-react'
import { type ReactNode, useEffect, useState } from 'react'
import { agentLabel } from '../chat-agents'
import { revokeJobGrant } from '../hooks/use-jobs'
import {
  type Job,
  type JobGrant,
  type JobState,
  RequestError,
} from '../hooks/use-mux-api'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import type { Session, SessionGroup } from '../types/session'
import { copyText } from '../utils/copy-text'
import { formatAgo } from '../utils/format-ago'
import { ciSetNumbers } from '../utils/job-ci'
import {
  activeGrants,
  grantLabel,
  grantLeft,
  grantUsed,
  issueLink,
  issueRef,
  type JobAssigner,
  jobAgentRef,
  jobAssignedBy,
  jobExpiry,
  jobPaneRef,
  jobsNeeding,
  jobWorkspace,
  safeIssueUrl,
  workspaceName,
} from '../utils/jobs'
import { serverErrorText } from '../utils/server-error'
import { markAllUnsafe, markHidden, visibleUnsafe } from '../utils/unsafe-chars'
import {
  JOB_STATE_WORDS,
  jobBranch,
  jobLiveWords,
  jobSetupRuns,
  LIVE_TONE,
} from './job-card'
import { JobChainSection } from './job-chain'
import { JobCheckSection } from './job-check-section'
import { JobCISection } from './job-ci-section'
import { JobCleanupSection } from './job-cleanup-section'
import { JobEnvConfirmNotice } from './job-env-confirm'
import { JobRunSection } from './job-run-section'
import { Button, FOCUS_RING, IconButton } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'
import { WorktreeSetupLogSheet } from './worktree-setup-log-sheet'
import { SetupRunChip, type SetupRunKind } from './worktree-setup-status'

// A history line's words, by its kind; one this version does not know is
// told by its kind alone
const PRIORITY_WORDS: Record<string, MessageKey> = {
  high: 'jobs.edit.priority.high',
  normal: 'jobs.edit.priority.normal',
  low: 'jobs.edit.priority.low',
}

const EVENT_WORDS: Record<string, MessageKey> = {
  created: 'jobs.event.created',
  started: 'jobs.event.started',
  continued: 'jobs.event.continued',
  sent: 'jobs.event.sent',
  read: 'jobs.event.read',
  answered: 'jobs.event.answered',
  delegated: 'jobs.event.delegated',
  reported: 'jobs.event.reported',
  stopped: 'jobs.event.stopped',
  diff: 'jobs.event.diff',
  state: 'jobs.event.state',
  agent: 'jobs.event.agent',
  note: 'jobs.event.note',
  grant: 'jobs.event.grant',
  revoked: 'jobs.event.revoked',
  pr: 'jobs.event.pr',
  ci: 'jobs.event.ci',
  ci_sent: 'jobs.event.ci_sent',
  ci_failed_send: 'jobs.event.ci_failed_send',
  review: 'jobs.event.review',
  review_sent: 'jobs.event.review_sent',
  review_failed_send: 'jobs.event.review_failed_send',
  priority: 'jobs.event.priority',
  after: 'jobs.event.after',
  workspace: 'jobs.event.workspace',
  issue: 'jobs.event.issue',
  deps: 'jobs.event.deps',
  run: 'jobs.event.run',
  check: 'jobs.event.check',
}

interface Props {
  job: Job
  // Server time (ms)
  now: number
  // Opens the pane of the job's agent; absent when the overview does not
  // show it
  onOpenPane?: (paneId: string) => void
  // Absent where the job cannot be changed, or takes no grant
  onEdit?: (job: Job) => void
  onGrants?: (job: Job) => void
  // This browser may end a grant here (signed in with the password or a
  // full paired device, and the job can change)
  canEndGrants?: boolean
  // The server follows the jobs' pull requests
  ciAvailable?: boolean
  // Every job held: those this one waits on and those waiting on it
  jobs?: readonly Job[]
  // The workspaces, for their names
  groups?: readonly SessionGroup[]
  // The tabs open here, for the name the cleanup's tab shows
  sessions?: readonly Session[]
  // Opens another job's details
  onOpenJob?: (id: string) => void
  // The server takes runs that go on from checked jobs (jobFields)
  canChain?: boolean
  // Opens the approval of the whole chain a job is in
  onApproveChain?: (id: string) => void
  // How long the server keeps a finished job not changed (ms); null or
  // absent when it does not say
  finishedKeepMs?: number | null
}

// What a full client knows of one job, under the title its panel gives it:
// what its agent does and since when beside Edit, its pane and Grants, then each
// field it has: state, agent, branch, folder, changes, prompt, note, the
// grants in force, the answers given under one, and its history.
export function JobDetail({
  job,
  now,
  onOpenPane,
  onEdit,
  onGrants,
  canEndGrants,
  ciAvailable,
  jobs = [],
  groups = [],
  sessions,
  onOpenJob,
  canChain,
  onApproveChain,
  finishedKeepMs = null,
}: Props) {
  const { t, locale } = useT()
  // The grant whose end waits for a yes, and how the last end went
  const [ending, setEnding] = useState<JobGrant | null>(null)
  const [problem, setProblem] = useState<string | null>(null)
  const [ended, setEnded] = useState(false)
  // The setup or teardown run whose log is open
  const [log, setLog] = useState<Exclude<SetupRunKind, 'check'> | null>(null)
  // How the last copy of a job's reference went; kept with that job's id so
  // another job's panel does not show it
  const [copied, setCopied] = useState<{ id: string; ok: boolean } | null>(null)
  useEffect(() => {
    if (!copied) return
    const id = setTimeout(() => setCopied(null), 2000)
    return () => clearTimeout(id)
  }, [copied])
  const end = async (g: JobGrant) => {
    setEnding(null)
    setEnded(false)
    try {
      await revokeJobGrant(job, g.id)
      setProblem(null)
      setEnded(true)
    } catch (err) {
      setProblem(
        err instanceof RequestError
          ? serverErrorText(err, t)
          : t('jobs.grant.failed'),
      )
    }
  }
  const title = visibleUnsafe(job.title)
  // A line an agent can act on without the skill: the id, the title a person
  // knows the job by, and the command that shows the rest. It may be pasted
  // into a shell, so no control character goes in, whatever a machine sent
  const copyRef = async () => {
    const line = markAllUnsafe(t('jobs.detail.idLine', { id: job.id, title }))
    setCopied({ id: job.id, ok: (await copyText(line)) === 'ok' })
  }
  const copy = copied?.id === job.id ? copied : null
  const CopyIcon = copy ? (copy.ok ? Check : X) : Copy
  const status = job.live.status
  const live = jobLiveWords(job, t)
  const ref = jobPaneRef(job)
  const paneId = job.live.paneId
  const branch = jobBranch(job)
  const tree = job.live.outsideWorktree ? undefined : job.worktree
  const dir = tree?.dir ?? job.live.dir
  const grants = activeGrants(job, now)
  const runs = jobSetupRuns(job)
  const logRun = log ? runs[log] : undefined
  // The answers given under a grant, and the failed checks a ci grant sent
  const uses = (job.grants ?? [])
    .flatMap((g) => (g.uses ?? []).map((u) => ({ ...u, kind: g.kind })))
    .sort((a, b) => Date.parse(b.at) - Date.parse(a.at))
  const events = [...(job.events ?? [])].reverse()
  const workspace = jobWorkspace(job)
  const assigned = assignedWords(jobAssignedBy(job), t)
  // The jobs it waits on as set (done ones too), and those waiting on it
  const after = (job.after ?? []).map(
    (id) => jobs.find((j) => j.id === id) ?? id,
  )
  const neededBy = jobsNeeding(job, jobs)
  const jobLink = (j: Job | string) => (
    <li
      key={typeof j === 'string' ? j : j.id}
      className="flex items-baseline gap-2"
    >
      {typeof j === 'string' ? (
        <span className="min-w-0 flex-1 text-fg-muted">
          {t('jobs.detail.jobGone')}
        </span>
      ) : (
        <>
          <span className="min-w-0 flex-1 break-words">
            {onOpenJob ? (
              <button
                type="button"
                onClick={() => onOpenJob(j.id)}
                className={`rounded-control text-left text-accent hover:underline ${FOCUS_RING}`}
              >
                {visibleUnsafe(j.title)}
              </button>
            ) : (
              visibleUnsafe(j.title)
            )}
          </span>
          <span
            className={`shrink-0 ${j.state === 'failed' || j.state === 'abandoned' ? 'text-danger' : 'text-fg-muted'}`}
          >
            {t(JOB_STATE_WORDS[j.state])}
          </span>
        </>
      )}
    </li>
  )
  // An event's detail in words: a state or priority as the UI names it,
  // the jobs it waits on by title (+ added, - removed), else as recorded
  const eventText = (kind: string, text: string) => {
    if (kind === 'state' && Object.hasOwn(JOB_STATE_WORDS, text))
      return t(JOB_STATE_WORDS[text as JobState])
    if (kind === 'priority' && Object.hasOwn(PRIORITY_WORDS, text))
      return t(PRIORITY_WORDS[text])
    if (kind === 'after')
      return text
        .split(' ')
        .map((w) => {
          const title = jobs.find((j) => j.id === w.slice(1))?.title
          return title ? `${w[0]}${visibleUnsafe(title)}` : visibleUnsafe(w)
        })
        .join(LANGUAGES[locale].listComma)
    return visibleUnsafe(text)
  }
  const ago = (at: string) => {
    const ms = Date.parse(at)
    return Number.isFinite(ms) ? formatAgo(Math.max(0, now - ms), t) : ''
  }
  const changed = ago(job.live.lastTs ?? job.updated)
  const expiry = jobExpiry(job, finishedKeepMs, now)
  // The agent the job was given: its product's name (else the kind the
  // server recorded) and its pane
  const kind = job.agent && agentLabel(job.agent.kind)
  const agent = job.agent
    ? [
        kind === 'agent' ? visibleUnsafe(job.agent.kind) : kind,
        jobAgentRef(job, job.agent),
      ]
        .filter(Boolean)
        .join(' · ')
    : undefined

  return (
    <div className="flex flex-col gap-4 text-[13px]">
      {/* Edit sits at the end of the status line, out of the actions on
          the agent below it */}
      {(live || changed || onEdit) && (
        <div className="-mt-2 flex items-center gap-2">
          <p className="m-0 min-w-0 flex-1">
            {status && live && (
              <span className={LIVE_TONE[status]}>{live}</span>
            )}
            {live && changed && <span className="text-fg-muted"> · </span>}
            {changed && <span className="text-fg-muted">{changed}</span>}
          </p>
          {onEdit && (
            <Button
              size="sm"
              onClick={() => onEdit(job)}
              aria-label={t('jobs.card.editFor', { title })}
            >
              {t('jobs.card.edit')}
            </Button>
          )}
        </div>
      )}
      {expiry && (
        <p className="m-0 text-[12px] text-warning">
          {expiry.kind === 'soon'
            ? t('jobs.expiry.soonLong', { count: expiry.days })
            : t(onEdit ? 'jobs.expiry.dueLong' : 'jobs.expiry.dueLongNoEdit')}
        </p>
      )}
      {job.envConfirm &&
        job.envConfirm.files.length + (job.envConfirm.tabs?.length ?? 0) >
          0 && <JobEnvConfirmNotice job={job} canConfirm={!!canEndGrants} />}
      {((ref && paneId && onOpenPane) || onGrants) && (
        <div className="flex flex-wrap items-center gap-2">
          {ref && paneId && onOpenPane && (
            <Button
              variant="primary"
              className="max-w-full"
              onClick={() => onOpenPane(paneId)}
              aria-label={t('jobs.card.openPane', { ref })}
            >
              <span className="truncate">
                {t('jobs.card.openPane', { ref })}
              </span>
            </Button>
          )}
          {onGrants && (
            <Button
              onClick={() => onGrants(job)}
              aria-label={t('jobs.card.grantsFor', { title })}
            >
              {grants.length > 0
                ? t('jobs.detail.grantsCount', { count: grants.length })
                : t('jobs.card.grantsButton')}
            </Button>
          )}
        </div>
      )}
      {canEndGrants && (
        <JobCleanupSection
          key={`cleanup-${job.id}`}
          job={job}
          now={now}
          sessions={sessions}
        />
      )}
      {job.run && (
        <JobRunSection
          key={job.id}
          job={job}
          canApprove={!!canEndGrants}
          canChange={!!onEdit}
          canChain={canChain}
          jobs={jobs}
        />
      )}
      {job.run?.check && job.dispatch && (
        <JobCheckSection key={`check-${job.id}`} job={job} now={now} />
      )}
      <JobChainSection
        key={`chain-${job.id}`}
        job={job}
        jobs={jobs}
        canApprove={!!canEndGrants}
        canChain={!!canChain}
        onApproveChain={onApproveChain}
      />
      {/* Two groups of fields, the job's own then where its agent works,
          with one rule between them */}
      <div className="flex flex-col gap-2.5 text-[12px]">
        <dl className={DETAIL_FIELDS}>
          <Row label={t('jobs.detail.state')}>
            {t(JOB_STATE_WORDS[job.state])}
          </Row>
          <Row label={t('jobs.detail.id')}>
            {/* The button's negative margin keeps the row one line high, as
              the others, while its touch area stays full size */}
            <span className="flex items-center gap-1">
              <span className="break-all font-term text-[11px]">
                {visibleUnsafe(job.id)}
              </span>
              <IconButton
                size="sm"
                onClick={() => void copyRef()}
                aria-label={t('jobs.detail.copyIdFor', { title })}
                title={t('jobs.detail.copyId')}
                className={`-my-2 pointer-coarse:-my-3 ${copy ? (copy.ok ? 'text-success' : 'text-danger') : 'text-fg-subtle'}`}
              >
                <CopyIcon size={14} aria-hidden="true" />
              </IconButton>
              {copy && (
                <span
                  role={copy.ok ? 'status' : 'alert'}
                  className={`text-[11px] ${copy.ok ? 'text-fg-muted' : 'text-danger'}`}
                >
                  {t(
                    copy.ok
                      ? 'jobs.detail.idCopied'
                      : 'jobs.detail.idCopyFailed',
                  )}
                </span>
              )}
            </span>
          </Row>
          {(job.priority === 'high' || job.priority === 'low') && (
            <Row label={t('jobs.detail.priority')}>
              {t(
                job.priority === 'high'
                  ? 'jobs.priority.high'
                  : 'jobs.priority.low',
              )}
            </Row>
          )}
          {workspace && (
            <Row label={t('jobs.detail.workspace')}>
              {workspaceName(workspace, groups)}
            </Row>
          )}
          {assigned && (
            <Row label={t('jobs.detail.assignedBy')}>{assigned}</Row>
          )}
          {job.issue && (
            <Row label={t('jobs.detail.issue')}>
              <IssueRow job={job} />
            </Row>
          )}
        </dl>
        {(agent ||
          branch ||
          dir ||
          runs.setup ||
          runs.teardown ||
          job.diff) && (
          <dl className={`${DETAIL_FIELDS} border-t border-border pt-2.5`}>
            {agent && <Row label={t('jobs.detail.agent')}>{agent}</Row>}
            {branch && (
              <Row label={t('jobs.detail.branch')}>
                <span className="break-all font-term text-[11px]">
                  {visibleUnsafe(branch)}
                </span>
              </Row>
            )}
            {dir && (
              <Row label={t('jobs.detail.folder')}>
                <span className="break-all font-term text-[11px]">
                  {visibleUnsafe(dir)}
                </span>
              </Row>
            )}
            {(['setup', 'teardown'] as const).map((kind) => {
              const run = runs[kind]
              if (!run) return null
              const name = visibleUnsafe(branch ?? '')
              return (
                <Row key={kind} label={t(`worktree.run.${kind}`)}>
                  <span className="flex flex-wrap items-center gap-1.5">
                    <SetupRunChip run={run} kind={kind} stateOnly />
                    <button
                      type="button"
                      onClick={() => setLog(kind)}
                      aria-label={t(
                        kind === 'setup'
                          ? 'worktree.run.setupLogFor'
                          : 'worktree.run.teardownLogFor',
                        { name: name || title },
                      )}
                      className={`inline-flex items-center gap-1 rounded-control text-accent hover:underline ${FOCUS_RING}`}
                    >
                      <ScrollText size={12} aria-hidden="true" />
                      {t('worktree.run.log')}
                    </button>
                  </span>
                </Row>
              )
            })}
            {job.diff && (
              <Row label={t('jobs.detail.changes')}>
                {t('jobs.card.commits', { count: job.diff.commits })}
                {' · '}
                {t('jobs.card.files', { count: job.diff.files })}
              </Row>
            )}
          </dl>
        )}
      </div>
      {after.length > 0 && (
        <Section label={t('jobs.detail.waitsOn')}>
          <ul className="m-0 flex list-none flex-col gap-1.5 p-0 text-[12px]">
            {after.map((j) => jobLink(j))}
          </ul>
        </Section>
      )}
      {neededBy.length > 0 && (
        <Section label={t('jobs.detail.neededBy')}>
          <ul className="m-0 flex list-none flex-col gap-1.5 p-0 text-[12px]">
            {neededBy.map((j) => jobLink(j))}
          </ul>
        </Section>
      )}
      {ciAvailable && <JobCISection job={job} now={now} />}
      {job.prompt && (
        <Section label={t('jobs.card.prompt')}>
          <p className="m-0 max-h-48 overflow-y-auto whitespace-pre-wrap break-words rounded-control bg-surface-raised px-3 py-2.5 leading-normal ui-terminal:bg-bg">
            {markHidden(job.prompt).text}
          </p>
        </Section>
      )}
      {job.note && (
        <Section label={t('jobs.card.note')}>
          <p className="m-0 max-h-48 overflow-y-auto whitespace-pre-wrap break-words rounded-control bg-surface-raised px-3 py-2.5 leading-normal ui-terminal:bg-bg">
            {visibleUnsafe(job.note, true)}
          </p>
        </Section>
      )}
      {grants.length > 0 && (
        <Section label={t('jobs.card.grants')}>
          <ul className="m-0 flex list-none flex-col gap-2 p-0">
            {grants.map((g) => (
              <li
                key={g.id}
                className="flex items-center gap-2.5 rounded-control border border-border px-3 py-2.5"
              >
                <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                  <span className="break-all font-term text-[12px]">
                    {grantLabel(g, t)}
                  </span>
                  <span className="text-[11px] text-fg-muted">
                    {grantLeft(g.expires, now, t)}
                    {' · '}
                    {grantUsed(g, t)}
                  </span>
                </span>
                {canEndGrants && (
                  <Button
                    size="sm"
                    variant="danger"
                    onClick={() => setEnding(g)}
                    aria-label={t('jobs.grant.revokeName', {
                      label: grantLabel(g, t),
                    })}
                  >
                    {t('jobs.grant.revoke')}
                  </Button>
                )}
              </li>
            ))}
          </ul>
        </Section>
      )}
      {problem && (
        <p role="alert" className="m-0 text-[12px] text-danger">
          {problem}
        </p>
      )}
      {ended && (
        <p role="status" className="m-0 text-[12px] text-fg-muted">
          {t('jobs.grant.revoked')}
        </p>
      )}
      <ConfirmDialog
        isOpen={!!ending}
        title={t('jobs.grant.revokeTitle')}
        confirmLabel={t('jobs.grant.revoke')}
        destructive
        onConfirm={() => void end(ending as JobGrant)}
        onCancel={() => setEnding(null)}
      >
        <p className="m-0 break-all">{ending && grantLabel(ending, t)}</p>
      </ConfirmDialog>
      {log && logRun && (
        <WorktreeSetupLogSheet
          run={logRun}
          kind={log}
          name={visibleUnsafe(branch ?? '') || title}
          onClose={() => setLog(null)}
        />
      )}
      {uses.length > 0 && (
        <Section label={t('jobs.card.delegated')}>
          <ol className="m-0 flex list-none flex-col gap-1.5 p-0 text-[12px]">
            {uses.map((u, i) => (
              <li
                // biome-ignore lint/suspicious/noArrayIndexKey: answers have no id and never move
                key={i}
                className="grid grid-cols-[minmax(0,1fr)_auto] items-baseline gap-2"
              >
                <span className="min-w-0 break-all font-term">
                  {u.kind === 'ci'
                    ? t('jobs.ci.autoSent', {
                        prs: ciSetNumbers(u.command ?? '', locale),
                      })
                    : u.kind === 'review'
                      ? t('jobs.review.autoSent', {
                          prs: ciSetNumbers(u.command ?? '', locale),
                        })
                      : visibleUnsafe(u.command ?? u.path ?? '')}
                </span>
                <span className="shrink-0 text-fg-muted">{ago(u.at)}</span>
              </li>
            ))}
          </ol>
        </Section>
      )}
      {events.length > 0 && (
        <Section label={t('jobs.card.history')}>
          <ol className="m-0 flex list-none flex-col gap-2 p-0 text-[12px]">
            {events.map((e, i) => (
              <li
                // biome-ignore lint/suspicious/noArrayIndexKey: the history only grows at its end
                key={i}
                className="grid grid-cols-[0.75rem_minmax(0,1fr)_auto] items-baseline gap-2"
              >
                <span
                  aria-hidden="true"
                  className="size-1.5 rounded-full bg-border-strong"
                />
                <span className="min-w-0 break-words">
                  {Object.hasOwn(EVENT_WORDS, e.kind)
                    ? t(EVENT_WORDS[e.kind])
                    : visibleUnsafe(e.kind)}
                  {e.text && (
                    <span className="text-fg-muted">
                      {LANGUAGES[locale].colon}
                      {eventText(e.kind, e.text)}
                    </span>
                  )}
                </span>
                <span className="shrink-0 tabular-nums text-fg-muted">
                  {ago(e.at)}
                </span>
              </li>
            ))}
          </ol>
        </Section>
      )}
    </div>
  )
}

// The job's issue: a link only to that issue of its repository (another
// machine's ledger comes through Machines as it wrote it), its title as
// plain text, and how the job's pull requests stand with it
function IssueRow({ job }: { job: Job }) {
  const { t, locale } = useT()
  const issue = job.issue as NonNullable<Job['issue']>
  const short = visibleUnsafe(issueRef(issue))
  const url = safeIssueUrl(issue)
  const { closing, missing } = issueLink(job)
  return (
    <span className="flex min-w-0 flex-col gap-0.5">
      <span className="flex flex-wrap items-baseline gap-x-1.5">
        {url ? (
          <a
            href={url}
            target="_blank"
            rel="noopener noreferrer"
            className={`font-term text-[11px] text-accent underline ${FOCUS_RING}`}
          >
            {short}
          </a>
        ) : (
          <span className="font-term text-[11px]">{short}</span>
        )}
        {issue.state === 'closed' && (
          <span className="text-warning">{t('jobs.issue.closed')}</span>
        )}
      </span>
      {issue.title && (
        <span className="break-words">{visibleUnsafe(issue.title)}</span>
      )}
      {closing.length > 0 && (
        <span className="text-fg-muted">
          {t('jobs.issue.closes', {
            prs: closing.map((n) => `#${n}`).join(LANGUAGES[locale].listComma),
          })}
        </span>
      )}
      {missing && (
        <span className="text-warning">
          {t('jobs.issue.missing', { number: issue.number, issue: short })}
        </span>
      )}
    </span>
  )
}

// Who gave the job, as its details say: the orchestrator's pane here while
// it runs (its name in the terminal font), one no longer running, or one of
// another Termote; nothing for a job of the user, a CLI or a machine
function assignedWords(
  by: JobAssigner | undefined,
  t: Translate<MessageKey>,
): ReactNode {
  if (!by) return undefined
  if (by.kind === 'pane')
    return by.ref ? (
      <span className="break-all font-term text-[11px]">{by.ref}</span>
    ) : (
      t('jobs.detail.assignedByRunning')
    )
  return t(
    by.kind === 'gone'
      ? 'jobs.detail.assignedByGone'
      : 'jobs.detail.assignedFromOther',
  )
}

// A group of the job's fields: names in a narrow column, values beside
const DETAIL_FIELDS = 'm-0 grid grid-cols-[6rem_minmax(0,1fr)] gap-y-2.5'

// One field of the job: its name in a narrow column, then its value
function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <>
      <dt className="text-fg-muted">{label}</dt>
      <dd className="m-0 min-w-0">{children}</dd>
    </>
  )
}

// A longer part of the job under its own heading
function Section({ label, children }: { label: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-1.5">
      <h4 className="m-0 text-[12px] font-semibold text-fg-muted">{label}</h4>
      {children}
    </section>
  )
}
