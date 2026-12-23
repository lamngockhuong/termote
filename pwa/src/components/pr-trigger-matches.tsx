import { Search } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import {
  fetchPRTriggerMatches,
  type PRTriggerMatches as Matches,
  type PRTriggerCondition,
} from '../hooks/use-mux-api'
import { formatDateTime } from '../i18n/format'
import { useT } from '../i18n/i18n-context'
import { safeUrl } from '../utils/markdown-safety'
import { prTriggerErrorText } from '../utils/pr-trigger-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { Button } from './ui/button'

interface Props {
  // What a pull request has to meet
  condition: PRTriggerCondition
  // Names the button where several are shown
  label?: string
}

// The open pull requests that meet a trigger's conditions now, read once
// with the user's gh when asked. Only shown: no job is made and no round
// kept. A new trigger takes only those opened after it is saved; one already
// saved also takes those opened since it was, which the note says.
export function PRTriggerMatches({ condition, label }: Props) {
  const { t, locale } = useT()
  const key = JSON.stringify(condition)
  const [read, setRead] = useState<{
    key: string
    matches?: Matches
    problem?: string
  } | null>(null)
  const seq = useRef(0)
  useEffect(
    () => () => {
      seq.current++
    },
    [],
  )
  // What was read for other conditions is not shown for these
  const mine = read?.key === key ? read : null
  const reading = !!mine && !mine.matches && !mine.problem
  const matches = mine?.matches

  const look = async () => {
    const id = ++seq.current
    setRead({ key })
    let next: { matches: Matches } | { problem: string }
    try {
      next = { matches: await fetchPRTriggerMatches(condition) }
    } catch (err) {
      next = { problem: prTriggerErrorText(err, t) }
    }
    if (id === seq.current) setRead({ key, ...next })
  }

  return (
    <div className="flex flex-col gap-1.5 text-[12px] text-fg-muted">
      <div className="flex flex-wrap items-center gap-2">
        <Button
          size="sm"
          disabled={reading || !condition.base || condition.logins.length === 0}
          aria-label={label}
          onClick={() => void look()}
        >
          <Search size={14} aria-hidden="true" />
          {t('jobs.prTriggers.matches.show')}
        </Button>
        {reading && (
          <span role="status">{t('jobs.prTriggers.matches.reading')}</span>
        )}
      </div>
      {mine?.problem && (
        <p role="alert" className="m-0 text-danger">
          {mine.problem}
        </p>
      )}
      {matches && (
        <section
          aria-label={t('jobs.prTriggers.matches.title')}
          className="flex flex-col gap-1.5 rounded-control border border-border px-2.5 py-2"
        >
          {matches.prs.length === 0 ? (
            <p role="status" className="m-0 text-fg">
              {t('jobs.prTriggers.matches.none')}
            </p>
          ) : (
            <ul className="m-0 flex max-h-48 list-none flex-col gap-1 overflow-y-auto p-0">
              {matches.prs.map((pr) => {
                const name = t('jobs.prTriggers.pr', { number: pr.number })
                const href = safeUrl(pr.url)?.href
                return (
                  <li key={pr.number} className="flex flex-wrap gap-1">
                    {href ? (
                      <a
                        href={href}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="font-medium text-accent hover:underline"
                      >
                        {name}
                      </a>
                    ) : (
                      <span className="font-medium text-fg">{name}</span>
                    )}
                    <span>{`@${visibleUnsafe(pr.author)}`}</span>
                    <span>
                      {`· ${t('jobs.prTriggers.matches.opened', {
                        time: formatDateTime(Date.parse(pr.created), locale),
                      })}`}
                    </span>
                    {pr.draft && (
                      <span>{`· ${t('jobs.prTriggers.matches.draft')}`}</span>
                    )}
                  </li>
                )
              })}
            </ul>
          )}
          {matches.more && (
            <p className="m-0">{t('jobs.prTriggers.matches.more')}</p>
          )}
          <p className="m-0">
            {t(
              condition.trigger
                ? 'jobs.prTriggers.matches.noteSaved'
                : 'jobs.prTriggers.matches.note',
            )}
          </p>
        </section>
      )}
    </div>
  )
}
