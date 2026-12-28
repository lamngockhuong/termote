import { CircleAlert } from 'lucide-react'
import { useT } from '../i18n/i18n-context'
import { failureText } from '../utils/job-failure'

// "Start failed" and why, on a job's card and on a trigger's pull request
export function JobStartFailed({ code }: { code: string | undefined }) {
  const { t } = useT()
  if (!code) return null
  return (
    <span
      data-testid="job-start-failed"
      className="flex min-w-0 max-w-full items-start gap-1.5 text-[12px] text-danger"
    >
      <CircleAlert size={14} aria-hidden="true" className="mt-px shrink-0" />
      <span className="min-w-0 break-words">
        {t('jobs.card.startFailed', { reason: failureText(code, t) })}
      </span>
    </span>
  )
}
