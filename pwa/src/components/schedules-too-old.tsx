import { CalendarClock } from 'lucide-react'
import { useId } from 'react'
import { useT } from '../i18n/i18n-context'
import { MachineTooOld } from './machine-too-old'

// In place of the Plan's schedules, missed runs and pull request triggers
// on a machine whose Termote keeps them to its own browsers: told once
export function SchedulesTooOld() {
  const { t } = useT()
  const titleId = useId()
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-2">
      <h4
        id={titleId}
        className="m-0 flex items-center gap-1.5 text-[12px] font-semibold text-fg-muted"
      >
        <CalendarClock size={14} aria-hidden="true" />
        {t('jobs.schedules.withTriggers')}
      </h4>
      <MachineTooOld />
    </section>
  )
}
