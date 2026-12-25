import { useState } from 'react'
import { confirmJobEnv, dismissJobEnv } from '../hooks/use-jobs'
import {
  type Job,
  type JobEnvConfirm,
  RequestError,
} from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import { serverErrorText } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { Button } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'

interface Props {
  // A job whose envConfirm names files or tabs
  job: Job
  // This browser may confirm: signed in with the password or a full paired
  // device (as for a grant), and the job can change
  canConfirm: boolean
}

// The cleanup the orchestrator, or the user (job-cleanup-section.tsx),
// asked for, held back by other tabs of the
// worktree's workspace, shells waiting at their prompt, or by ignored .env
// files the main checkout does not hold the same: the tabs and the files'
// names (never their contents, which the server never sends), and the
// user's yes, which runs the cleanup, closing the tabs and deleting the
// files with the worktree. Only the user answers it here: the agent's own
// command cannot.
export function JobEnvConfirmNotice({ job, canConfirm }: Props) {
  const { t } = useT()
  const files = job.envConfirm?.files ?? []
  const tabs = job.envConfirm?.tabs ?? []
  // The user's own cleanup names no orchestrator
  const mine = !!job.envConfirm?.user
  const both = tabs.length > 0 && files.length > 0
  // The job as it was when the dialog opened, its request with it: the yes
  // is for that one, though the job or the request may have changed since
  const [asked, setAsked] = useState<AskedJob>()
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState<string | null>(null)
  const [done, setDone] = useState(false)
  const confirm = async (asked: AskedJob) => {
    setAsked(undefined)
    setBusy(true)
    setProblem(null)
    try {
      await confirmJobEnv(asked)
      setDone(true)
    } catch (err) {
      setProblem(
        err instanceof RequestError
          ? serverErrorText(err, t)
          : t('jobs.cleanup.unanswered'),
      )
    } finally {
      setBusy(false)
    }
  }
  const dismiss = async () => {
    setBusy(true)
    setProblem(null)
    try {
      await dismissJobEnv(job)
    } catch (err) {
      setProblem(
        err instanceof RequestError
          ? serverErrorText(err, t)
          : t('jobs.envConfirm.failed'),
      )
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="flex flex-col gap-2 rounded-panel border border-warning/40 bg-warning/5 p-3">
      <p className="m-0 text-warning">
        {tabs.length > 0
          ? t(
              mine ? 'jobs.envConfirm.myTabsNote' : 'jobs.envConfirm.tabsNote',
              { count: tabs.length },
            )
          : t(mine ? 'jobs.envConfirm.myNote' : 'jobs.envConfirm.note', {
              count: files.length,
            })}
      </p>
      {both && (
        <p className="m-0 text-warning">
          {t('jobs.envConfirm.alsoFiles', { count: files.length })}
        </p>
      )}
      {canConfirm ? (
        <div className="flex flex-wrap gap-2">
          <Button
            variant="danger"
            disabled={busy}
            onClick={() => setAsked(job as AskedJob)}
            className="border border-danger/40 bg-danger/5"
          >
            {t(
              both
                ? 'jobs.envConfirm.reviewBoth'
                : tabs.length > 0
                  ? 'jobs.envConfirm.reviewTabs'
                  : 'jobs.envConfirm.review',
            )}
          </Button>
          <Button disabled={busy} onClick={() => void dismiss()}>
            {t('jobs.envConfirm.dismiss')}
          </Button>
        </div>
      ) : (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('jobs.envConfirm.noGrant')}
        </p>
      )}
      {problem && (
        <p role="alert" className="m-0 text-[12px] text-danger">
          {problem}
        </p>
      )}
      {done && (
        <p role="status" className="m-0 text-[12px] text-fg-muted">
          {t('jobs.envConfirm.done')}
        </p>
      )}
      {asked && (
        <EnvConfirmDialog
          asked={asked.envConfirm}
          onConfirm={() => void confirm(asked)}
          onCancel={() => setAsked(undefined)}
        />
      )}
    </div>
  )
}

// Shown only for a job with a request
type AskedJob = Job & { envConfirm: JobEnvConfirm }

interface DialogProps {
  asked: JobEnvConfirm
  onConfirm: () => void
  onCancel: () => void
}

function EnvConfirmDialog({ asked, onConfirm, onCancel }: DialogProps) {
  const { t } = useT()
  const files = asked.files
  const tabs = asked.tabs ?? []
  const both = tabs.length > 0 && files.length > 0
  return (
    <ConfirmDialog
      isOpen
      title={t(
        both
          ? 'jobs.envConfirm.bothTitle'
          : tabs.length > 0
            ? 'jobs.envConfirm.tabsTitle'
            : 'jobs.envConfirm.title',
      )}
      confirmLabel={t(
        files.length > 0
          ? 'jobs.envConfirm.confirm'
          : 'jobs.envConfirm.closeConfirm',
      )}
      destructive
      // Deleting files or closing tabs never defaults to the destructive
      // button
      defaultAction="cancel"
      onConfirm={onConfirm}
      onCancel={onCancel}
    >
      {tabs.length > 0 && (
        <>
          <ul className="m-0 mb-3 flex list-none flex-col gap-1 p-0 text-[12px] text-fg">
            {tabs.map((tab) => (
              <li key={tab.key} className="break-all">
                {visibleUnsafe(tab.name || tab.id)}
              </li>
            ))}
          </ul>
          <p className={files.length > 0 ? 'm-0 mb-3' : 'm-0'}>
            {t('jobs.envConfirm.tabsBody')}
          </p>
        </>
      )}
      {files.length > 0 && (
        <>
          <ul className="m-0 mb-3 flex list-none flex-col gap-1 p-0 font-term text-[12px] text-fg">
            {files.map((f) => (
              <li key={f} className="break-all">
                {visibleUnsafe(f)}
              </li>
            ))}
          </ul>
          <p className="m-0">
            {t(asked.user ? 'jobs.envConfirm.myBody' : 'jobs.envConfirm.body')}
          </p>
        </>
      )}
    </ConfirmDialog>
  )
}
