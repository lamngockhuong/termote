import type { Job, JobDispatch } from '../hooks/use-mux-api'
import { en, type MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { errorKey } from './server-error'
import { visibleUnsafe } from './unsafe-chars'

// Why a start or a resume of a job's agent failed and what to do about it, by
// the code the server recorded (server/job_failure.go); a refusal's sentence
// for a code with none of its own; the code itself when this version does not
// know it.
export function failureText(code: string, t: Translate<MessageKey>): string {
  const key = `jobs.run.error.${code}`
  if (Object.hasOwn(en, key) && code !== 'other') return t(key as MessageKey)
  const refusal = errorKey(code)
  return refusal === 'errors.unknown'
    ? t('jobs.run.error.other', { code: visibleUnsafe(code) })
    : t(refusal)
}

// The code of what failed before the tab or the worktree the error says was
// left; none with any other error
export function leftCause(dispatch: JobDispatch): string | undefined {
  const { error, cause } = dispatch
  return error === 'tab_left' || error === 'worktree_left' ? cause : undefined
}

// The code of job's last start, when it failed and the job still waits to
// start (job.startFailed on the server)
export function startFailed(job: Job): string | undefined {
  const d = job.dispatch
  if (!d?.error || d.lease || job.state !== 'todo' || job.agent) return
  if (d.error === 'resume_unsupported') return
  return leftCause(d) || d.error
}
