import { useState } from 'react'
import type { Job } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { formatAgo } from '../utils/format-ago'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { Button } from './ui/button'
import { WorktreeSetupLogSheet } from './worktree-setup-log-sheet'

// The messages the server sends the agent at most (checkRoundsMost)
export const CHECK_ROUNDS = 3

// Why a check did not pass or stopped, by the server's code; one this
// version does not know is told by its code
const CHECK_ERRORS: Record<string, MessageKey> = {
  check_failed: 'jobs.check.error.check_failed',
  check_timed_out: 'jobs.check.error.check_timed_out',
  not_committed: 'jobs.check.error.not_committed',
  no_mark: 'jobs.check.error.no_mark',
  agent_stopped: 'jobs.check.error.agent_stopped',
  agent_gone: 'jobs.check.error.agent_gone',
  agent_interrupted: 'jobs.check.error.agent_interrupted',
  session_live: 'jobs.check.error.session_live',
  prompt_not_sent: 'jobs.check.error.prompt_not_sent',
  nudge_failed: 'jobs.check.error.nudge_failed',
  check_interrupted: 'jobs.check.error.check_interrupted',
  branch_changed: 'jobs.check.error.branch_changed',
  worktree_gone: 'jobs.check.error.worktree_gone',
  check_submodules: 'jobs.check.error.check_submodules',
  unapproved: 'jobs.check.error.unapproved',
  check_no_room: 'jobs.check.error.check_no_room',
}

// How the check of a job's work goes: its state, the commit it ran on, why it
// did not pass, how often the agent was told, and the newest run's log.
export function JobCheckSection({ job, now }: { job: Job; now: number }) {
  const { t } = useT()
  const [log, setLog] = useState(false)
  const c = job.check ?? {}
  let state: string
  let tone = 'text-fg-muted'
  if (c.state === 'running' && c.waiting)
    state = t('jobs.check.slotSince', {
      ago: formatAgo(Math.max(0, now - Date.parse(c.waiting)), t),
    })
  else if (c.state === 'running') state = t('jobs.check.running')
  else if (c.state === 'passed') {
    state = t('jobs.check.passed')
    tone = 'text-success'
  } else if (c.state === 'failed') {
    state = t('jobs.check.failed')
    tone = 'text-danger'
  } else if (c.state === 'stopped') {
    state = t('jobs.check.stopped')
    tone = 'text-warning'
  } else if (job.state === 'active')
    state = t(job.checkPending ? 'jobs.check.waiting' : 'jobs.check.held')
  else state = t('jobs.check.none')
  const known = c.error && Object.hasOwn(CHECK_ERRORS, c.error)
  const branch = visibleUnsafe(job.worktree?.branch ?? job.title)
  return (
    <section
      aria-label={t('jobs.check.title')}
      className="flex flex-col gap-2 rounded-control border border-border px-3 py-2.5 text-[12px]"
    >
      <h4 className="m-0 text-[12px] font-semibold text-fg-muted">
        {t('jobs.check.title')}
      </h4>
      <p role="status" className={`m-0 ${tone}`}>
        {state}
        {c.head && (c.state === 'running' || c.state === 'passed') && (
          <span className="font-term text-[11px]">
            {' '}
            {visibleUnsafe(c.head.slice(0, 12))}
          </span>
        )}
      </p>
      {c.error && (
        <p className="m-0">
          {known
            ? t(CHECK_ERRORS[c.error])
            : t('jobs.check.error.other', { code: visibleUnsafe(c.error) })}
        </p>
      )}
      {!!c.rounds && (
        <p className="m-0 text-fg-muted">
          {t('jobs.check.rounds', { count: c.rounds, most: CHECK_ROUNDS })}
        </p>
      )}
      {c.runId && (
        <div>
          <Button size="sm" onClick={() => setLog(true)}>
            {t('worktree.log.check')}
          </Button>
        </div>
      )}
      {log && c.runId && (
        <WorktreeSetupLogSheet
          run={{
            runId: c.runId,
            // What its end was is the run's own to say
            state: c.state === 'running' ? 'running' : runEnd(c.state, c.error),
          }}
          kind="check"
          name={branch}
          onClose={() => setLog(false)}
        />
      )}
    </section>
  )
}

function runEnd(state: string | undefined, error: string | undefined) {
  if (state === 'passed') return 'ok'
  if (error === 'check_timed_out') return 'timeout'
  if (error === 'check_failed') return 'failed'
  return 'stopped'
}
