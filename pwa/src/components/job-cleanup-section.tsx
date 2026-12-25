import { useState } from 'react'
import { cleanUpJob, cleanupWaits, useCleanupUnsaved } from '../hooks/use-jobs'
import { type Job, RequestError } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import { formatAgo } from '../utils/format-ago'
import { jobFinished } from '../utils/jobs'
import { serverErrorText } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { Button } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'

interface Props {
  job: Job
  // The server's now (ms), for how long ago the agent answered
  now: number
}

// These may wait for one more yes, which JobEnvConfirmNotice asks for: not
// when the server found more files than it can name
const WAITS = ['finish_worktree_env', 'finish_tabs_open', 'finish_tabs_changed']

// One text for each agent a job had, and for none
const agentOf = (j: Job) => JSON.stringify([j.agent])

// The user's own cleanup of a job in review or finished that left its tab
// or worktree behind: the orchestrator that gave it may be gone. Shown only
// where the browser may do it (as a grant), and not while one already waits
// for a yes.
export function JobCleanupSection({ job, now }: Props) {
  const { t } = useT()
  // The job as it was when the dialog opened: the yes is for what it said,
  // not for what a later read of the jobs brought
  const [asked, setAsked] = useState<Job | null>(null)
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState<string | null>(null)
  // The agent of the job cleaned up: a read may still show its tab for a
  // moment, but another agent the job got since left things of its own
  const [cleaned, setCleaned] = useState<string>()
  const done = cleaned === agentOf(job)
  const run = async (j: Job) => {
    setAsked(null)
    setBusy(true)
    setProblem(null)
    try {
      await cleanUpJob(j)
      setCleaned(agentOf(j))
    } catch (err) {
      if (!(err instanceof RequestError))
        setProblem(t('jobs.cleanup.unanswered'))
      else if (!WAITS.some((c) => c === err.code) || !cleanupWaits(j.id))
        setProblem(serverErrorText(err, t))
    } finally {
      setBusy(false)
    }
  }
  // Said until a write saves the job as finished
  const unsaved = useCleanupUnsaved(job.id)
  const offered = !!job.cleanup && !job.envConfirm && !done
  if (!offered && !busy && !problem && !done && !unsaved) return null

  const tab = asked?.cleanup?.tab
  const tree = asked?.cleanup?.worktree ? asked.worktree : undefined
  const answered = Date.parse(asked?.live.lastTs ?? '')
  return (
    <div className="flex flex-col items-start gap-2">
      {(offered || busy) && (
        <Button
          variant="danger"
          disabled={busy}
          onClick={() => {
            setProblem(null)
            setAsked(job)
          }}
          className="border border-danger/40 bg-danger/5"
        >
          {t(busy ? 'jobs.cleanup.running' : 'jobs.cleanup.button')}
        </Button>
      )}
      {problem && (
        <p role="alert" className="m-0 text-[12px] text-danger">
          {problem}
        </p>
      )}
      {unsaved && (
        <p role="alert" className="m-0 text-[12px] text-danger">
          {t(
            jobFinished(job.state)
              ? 'jobs.cleanup.unsavedFinished'
              : 'jobs.cleanup.unsaved',
          )}
        </p>
      )}
      {done && !unsaved && (
        <p role="status" className="m-0 text-[12px] text-fg-muted">
          {t('jobs.cleanup.done')}
        </p>
      )}
      <ConfirmDialog
        isOpen={!!asked}
        title={t('jobs.cleanup.title')}
        confirmLabel={t('jobs.cleanup.button')}
        destructive
        // Deleting a worktree never defaults to the destructive button
        defaultAction="cancel"
        onConfirm={asked ? () => void run(asked) : undefined}
        onCancel={() => setAsked(null)}
      >
        <ul className="m-0 flex list-disc flex-col gap-2 pl-4">
          {tab && (
            <li className="break-words">
              {t('jobs.cleanup.tab', {
                tab: visibleUnsafe(tab.name),
                workspace: visibleUnsafe(tab.group),
              })}
            </li>
          )}
          {tree && (
            <>
              <li className="break-words">
                {t('jobs.cleanup.worktree', { dir: visibleUnsafe(tree.dir) })}
              </li>
              <li className="break-words">
                {t('jobs.cleanup.branch', {
                  branch: visibleUnsafe(tree.branch),
                })}
              </li>
            </>
          )}
          {asked?.state === 'review' && <li>{t('jobs.cleanup.review')}</li>}
        </ul>
        {asked?.live.unread && (
          <p className="m-0 mt-3 text-warning">
            {Number.isFinite(answered)
              ? t('jobs.cleanup.unread', {
                  ago: formatAgo(Math.max(0, now - answered), t),
                })
              : t('jobs.cleanup.unreadNoTime')}
          </p>
        )}
      </ConfirmDialog>
    </div>
  )
}
