import { CircleCheck, CircleSlash, CircleX, Link2 } from 'lucide-react'
import { useState } from 'react'
import { useMachineSupport } from '../contexts/open-machine-context'
import { changeJob } from '../hooks/use-jobs'
import { type Job, type JobAutoWait, RequestError } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { currentMachine } from '../utils/api-base'
import {
  chainToApprove,
  heldUnread,
  jobFinished,
  jobNames,
  jobsHeldBy,
} from '../utils/jobs'
import { serverErrorText } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { MachineTooOld } from './machine-too-old'
import { Button } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'

const NO_IDS: ReadonlySet<string> = new Set()

// What Termote waits for before it starts a job on its own, by the server's
// word; one this version does not know is told as the plain wait
const WAIT_WORDS: Record<string, MessageKey> = {
  done: 'jobs.wait.done',
  failed: 'jobs.wait.failed',
  check: 'jobs.wait.check',
  check_failed: 'jobs.wait.check_failed',
  user: 'jobs.wait.user',
  merge: 'jobs.wait.merge',
  changed: 'jobs.wait.changed',
  unread: 'jobs.wait.unread',
  repo: 'jobs.wait.repo',
}

// The waits the user has to end
const YOURS: ReadonlySet<string> = new Set([
  'failed',
  'check_failed',
  'user',
  'merge',
  'changed',
  'unread',
  'repo',
])

// Where the next jobs start once the user lets them go on from job
function letText(job: Job, unread: boolean): MessageKey {
  if (!job.worktree) return 'jobs.chain.letTextNoTree'
  if (unread) return 'jobs.chain.letTextUnread'
  return job.check?.state === 'passed'
    ? 'jobs.chain.letTextPassed'
    : 'jobs.chain.letText'
}

function waitText(
  w: JobAutoWait,
  jobs: readonly Job[],
  hidden: ReadonlySet<string>,
  t: Translate<MessageKey>,
): string {
  const title = w.job
    ? jobNames([w.job], jobs, hidden, t('shell.hidden.label'))[0]
    : t('jobs.wait.removed')
  const key = Object.hasOwn(WAIT_WORDS, w.reason)
    ? WAIT_WORDS[w.reason]
    : WAIT_WORDS.done
  return t(key, { title })
}

// Each job that job still waits for, and what for
export function JobAutoWaits({
  job,
  jobs,
}: {
  job: Job
  jobs: readonly Job[]
}) {
  const { t } = useT()
  const waits = job.autoWaits ?? []
  if (waits.length === 0) return null
  return (
    <ul
      data-testid="job-auto-waits"
      className="m-0 flex list-none flex-col gap-1 p-0"
    >
      {waits.map((w) => (
        <li
          key={`${w.job}:${w.reason}`}
          className={YOURS.has(w.reason) ? 'text-warning' : 'text-fg-muted'}
        >
          {waitText(w, jobs, NO_IDS, t)}
        </li>
      ))}
    </ul>
  )
}

// The same on the card of a job that goes on from checked ones, the first
// wait the user has to end before the others: the waits chip counts jobs not
// done, which such a job does not wait for
export function JobChainWait({
  job,
  jobs,
  hidden,
}: {
  job: Job
  jobs: readonly Job[]
  hidden: ReadonlySet<string>
}) {
  const { t } = useT()
  const waits = job.run?.afterCheck ? (job.autoWaits ?? []) : []
  if (job.state !== 'todo' || waits.length === 0) return null
  const w = waits.find((x) => YOURS.has(x.reason)) ?? waits[0]
  return (
    <span
      data-testid="job-chain-wait"
      className={`break-words text-[12px] ${YOURS.has(w.reason) ? 'text-warning' : 'text-fg-muted'}`}
    >
      {waitText(w, jobs, hidden, t)}
    </span>
  )
}

const CHECK_MARKS = {
  passed: {
    Icon: CircleCheck,
    words: 'jobs.card.checkPassed',
    tone: 'border-success/50 text-success',
  },
  failed: {
    Icon: CircleX,
    words: 'jobs.card.checkFailed',
    tone: 'border-danger/50 text-danger',
  },
  stopped: {
    Icon: CircleSlash,
    words: 'jobs.card.checkStopped',
    tone: 'border-warning/50 text-warning',
  },
} as const

// How the check of a job to review ended: an icon and words, not a colour
// alone
export function JobCheckMark({ job }: { job: Job }) {
  const { t } = useT()
  const state = job.check?.state
  if (job.state !== 'review' || !state || state === 'running') return null
  const { Icon, words, tone } = CHECK_MARKS[state] ?? CHECK_MARKS.stopped
  return (
    <span
      data-testid="job-check-mark"
      className={`inline-flex items-center gap-1 rounded-full border px-2 text-[11px] ${tone}`}
    >
      <Icon size={12} aria-hidden="true" />
      {t(words)}
    </span>
  )
}

interface Props {
  job: Job
  jobs: readonly Job[]
  // This browser may approve runs and let jobs go on (canGrant)
  canApprove: boolean
  // The server takes runs that go on from checked jobs (jobFields)
  canChain: boolean
  // Opens the approval of the job's whole chain
  onApproveChain?: (id: string) => void
}

// A job among those it is chained to: the commit it started from, the way
// into the approval of the whole chain, and, for a job whose work was not
// found good while others wait on it, the user's word that they go on.
export function JobChainSection({
  job,
  jobs,
  canApprove,
  canChain,
  onApproveChain,
}: Props) {
  const { t } = useT()
  const support = useMachineSupport('bridgeRuns')
  const [asking, setAsking] = useState(false)
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState<string | null>(null)
  const { from = '', base = '' } = job.dispatch?.tree ?? {}
  const chain = canApprove ? chainToApprove(jobs, job.id) : []
  const held = canApprove ? jobsHeldBy(job, jobs) : []
  const unread = heldUnread(job, held)
  // The run's own card says it when the machine takes no approval at all
  const old = !canChain && currentMachine() !== '' && support === 'ready'
  const letGo = async () => {
    setAsking(false)
    setBusy(true)
    setProblem(null)
    try {
      await changeJob(job, { state: 'done' })
    } catch (err) {
      setProblem(
        err instanceof RequestError
          ? serverErrorText(err, t)
          : t('jobs.run.failed'),
      )
    } finally {
      setBusy(false)
    }
  }
  if (!from && chain.length === 0 && held.length === 0 && !problem) return null
  return (
    <div
      data-testid="job-chain"
      className="flex flex-col items-start gap-2 text-[12px]"
    >
      {from && (
        <p className="m-0 break-words text-fg-muted">
          {t('jobs.chain.startedFrom', {
            sha: visibleUnsafe(base.slice(0, 12)),
            title: jobNames([from], jobs, NO_IDS, '')[0],
          })}
        </p>
      )}
      {held.length > 0 && (
        <>
          <p className="m-0 text-warning">
            {t(unread ? 'jobs.chain.letWhyUnread' : 'jobs.chain.letWhy', {
              count: held.length,
            })}
          </p>
          <Button size="sm" disabled={busy} onClick={() => setAsking(true)}>
            {t('jobs.chain.let')}
          </Button>
        </>
      )}
      {chain.length > 0 &&
        (old ? (
          <MachineTooOld />
        ) : (
          canChain &&
          onApproveChain && (
            <Button size="sm" onClick={() => onApproveChain(job.id)}>
              <Link2 size={14} aria-hidden="true" />
              {t('jobs.chain.open')}
              <span className="text-fg-muted">
                {t('jobs.chain.count', { count: chain.length })}
              </span>
            </Button>
          )
        ))}
      {problem && (
        <p role="alert" className="m-0 text-danger">
          {problem}
        </p>
      )}
      <ConfirmDialog
        isOpen={asking}
        title={t('jobs.chain.letTitle')}
        confirmLabel={t('jobs.chain.let')}
        defaultAction="cancel"
        onConfirm={() => void letGo()}
        onCancel={() => setAsking(false)}
      >
        <p className="m-0">{t(letText(job, unread))}</p>
        <ul className="m-0 mt-2 flex flex-col gap-1 pl-5">
          {held.map((j) => (
            <li key={j.id} className="break-words">
              {visibleUnsafe(j.title)}
            </li>
          ))}
        </ul>
      </ConfirmDialog>
    </div>
  )
}

// The chains among the jobs ids names with something to approve, each by its
// first job
export function chainsOf(
  ids: readonly string[],
  jobs: readonly Job[],
): Job[][] {
  const seen = new Set<string>()
  const chains: Job[][] = []
  for (const id of ids) {
    const job = jobs.find((j) => j.id === id)
    if (!job || seen.has(id) || jobFinished(job.state)) continue
    const chain = chainToApprove(jobs, id)
    for (const j of chain) seen.add(j.id)
    if (chain.length > 0) chains.push(chain)
  }
  return chains
}
