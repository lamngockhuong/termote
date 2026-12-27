import { useState } from 'react'
import { cleanUpJob, cleanupWaits, useCleanupUnsaved } from '../hooks/use-jobs'
import { type Job, type JobCleanup, RequestError } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { Session } from '../types/session'
import { formatAgo } from '../utils/format-ago'
import { jobFinished } from '../utils/jobs'
import { serverErrorText } from '../utils/server-error'
import { tabName } from '../utils/tab-auto-name'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { Button } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'

interface Props {
  job: Job
  // The server's now (ms), for how long ago the agent answered
  now: number
  // The tabs open where the job is, for the name the job's tab shows
  sessions?: readonly Session[]
}

// These may wait for one more yes, which JobEnvConfirmNotice asks for: not
// when the server found more files than it can name
const WAITS = ['finish_worktree_env', 'finish_tabs_open', 'finish_tabs_changed']

// What the job's tab is called here: its agent's title while nobody named it,
// else the name the server gave with the job.
function cleanupTabName(
  tab: NonNullable<JobCleanup['tab']>,
  sessions: readonly Session[],
): string {
  const open = tab.key ? sessions.find((s) => s.key === tab.key) : undefined
  return tabName({ name: tab.name, autoName: open?.autoName })
}

// One text for each agent a job had, and for none
const agentOf = (j: Job) => JSON.stringify([j.agent])

// The user's own cleanup of a job in review or finished that left its tab
// or worktree behind: the orchestrator that gave it may be gone. Shown only
// where the browser may do it (as a grant), and not while one already waits
// for a yes.
export function JobCleanupSection({ job, now, sessions = [] }: Props) {
  const { t } = useT()
  // The job as it was when the dialog opened: the yes is for what it said,
  // not for what a later read of the jobs brought
  const [asked, setAsked] = useState<Job | null>(null)
  const [askedTab, setAskedTab] = useState('')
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
  const left = asked?.cleanup?.worktreeLeft ? asked.worktree : undefined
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
            setAskedTab(
              job.cleanup?.tab ? cleanupTabName(job.cleanup.tab, sessions) : '',
            )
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
                tab: visibleUnsafe(askedTab),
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
          {left && (
            <li className="break-words">
              {t('jobs.cleanup.worktreeLeft', {
                dir: visibleUnsafe(left.dir),
                branch: visibleUnsafe(left.branch),
              })}
            </li>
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
