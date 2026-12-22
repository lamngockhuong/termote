import { CalendarX } from 'lucide-react'
import { useId, useState } from 'react'
import type { Schedule, ScheduleMissedReason } from '../hooks/use-mux-api'
import { settleMissed, useSchedules } from '../hooks/use-schedules'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { scheduleTime } from '../utils/schedules'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { scheduleErrorText } from './schedule-edit-sheet'
import { Button } from './ui/button'

const MISSED_WORDS: Record<ScheduleMissedReason, MessageKey> = {
  late: 'jobs.schedules.missed.late',
  repo_closed: 'jobs.schedules.missed.repoClosed',
  failed: 'jobs.schedules.missed.failed',
}

interface Props {
  // Workspaces hidden on this browser: their schedules are left out, as in
  // the Schedules section
  hiddenGroupIds: ReadonlySet<string>
}

// The schedules' missed runs, near the top of the Plan where what waits on
// the user is: each told with Run now (a browser signed in to the
// server the page came from only) and Skip.
export function ScheduleMissedBanners({ hiddenGroupIds }: Props) {
  const { t, locale } = useT()
  const titleId = useId()
  const store = useSchedules()
  // The schedule being settled, one at a time
  const [busy, setBusy] = useState<string | null>(null)
  // A refusal, by the schedule it was about
  const [problem, setProblem] = useState<{ id: string; text: string } | null>(
    null,
  )
  if (store.unavailable || !store.loaded) return null
  const missed = store.schedules.filter(
    (s) => s.missed && (!s.workspace || !hiddenGroupIds.has(s.workspace)),
  )
  if (missed.length === 0) return null
  const canWrite = !store.readOnly
  const canRun = canWrite && store.canGrant

  const settle = async (s: Schedule, action: 'run' | 'skip') => {
    setBusy(s.id)
    setProblem(null)
    try {
      await settleMissed(s, action)
    } catch (err) {
      setProblem({ id: s.id, text: scheduleErrorText(err, t) })
    } finally {
      setBusy(null)
    }
  }

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-2">
      <h4
        id={titleId}
        className="m-0 flex items-center gap-1.5 text-[13px] font-semibold text-fg"
      >
        <CalendarX size={14} aria-hidden="true" className="text-warning" />
        {t('jobs.schedules.missed.title', { count: missed.length })}
      </h4>
      <ul className="m-0 flex list-none flex-col gap-2 p-0">
        {missed.map((s) => {
          const m = s.missed as NonNullable<Schedule['missed']>
          return (
            <li
              key={s.id}
              role="status"
              className="flex flex-col gap-1.5 rounded-control border border-warning/40 bg-warning/5 px-2.5 py-2 text-[12px]"
            >
              <p className="m-0">
                <span className="font-medium text-fg">
                  {visibleUnsafe(s.title)}
                </span>
                {' · '}
                {t(MISSED_WORDS[m.reason] ?? MISSED_WORDS.failed, {
                  count: m.count,
                  time: scheduleTime(m.at, s.timezone, locale),
                })}
              </p>
              {canWrite && (
                <div className="flex flex-wrap gap-2">
                  {canRun && (
                    <Button
                      size="sm"
                      variant="primary"
                      disabled={busy !== null}
                      onClick={() => void settle(s, 'run')}
                    >
                      {t('jobs.schedules.missed.run')}
                    </Button>
                  )}
                  <Button
                    size="sm"
                    disabled={busy !== null}
                    onClick={() => void settle(s, 'skip')}
                  >
                    {t('jobs.schedules.missed.skip')}
                  </Button>
                </div>
              )}
              {problem?.id === s.id && (
                <p role="alert" className="m-0 text-danger">
                  {problem.text}
                </p>
              )}
            </li>
          )
        })}
      </ul>
    </section>
  )
}
