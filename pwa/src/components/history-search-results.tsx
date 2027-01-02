import { useLayoutEffect, useRef } from 'react'
import { agentLabel } from '../chat-agents'
import type { HistorySearch } from '../hooks/use-history-search'
import {
  type HistoryFound,
  type HistoryHit,
  RequestError,
} from '../hooks/use-mux-api'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import { olderMachine } from '../utils/machine-version'
import { AgentHistoryRow } from './agent-history-row'
import { MarkedText } from './marked-text'
import { Button } from './ui/button'

// The sessions a search of the history found, each with excerpts of its
// newest matching messages, and how far the search got. Each button carries
// its key in data-history-id, for the arrow keys and the way back.
export function HistorySearchResults({
  search,
  now,
  onOpen,
}: {
  search: HistorySearch
  now: number
  // hit: the message to open the session at; key: the button pressed
  onOpen: (s: HistoryFound, key: string, hit?: HistoryHit) => void
}) {
  const { t, locale } = useT()
  const { sessions, searched, searching, hasMore, error } = search
  // The button pressed to search, stop or go on is gone: focus stays here,
  // where the arrow keys go to the results
  const barRef = useRef<HTMLDivElement>(null)
  // biome-ignore lint/correctness/useExhaustiveDependencies: a button goes away as it changes
  useLayoutEffect(() => {
    if (document.activeElement === document.body)
      barRef.current?.focus({ preventScroll: true })
  }, [searching])
  return (
    <>
      <div
        ref={barRef}
        tabIndex={-1}
        className="flex min-h-11 items-center justify-between gap-2 border-b border-border px-4 py-1 text-[12px] text-fg-muted outline-none"
      >
        <p className="m-0" role="status">
          {searching
            ? t('chat.history.find.searching', { count: searched })
            : t('chat.history.find.found', {
                count: sessions.length,
                searched,
              })}
        </p>
        {searching && (
          <Button size="sm" variant="ghost" onClick={search.stop}>
            {t('chat.history.find.stop')}
          </Button>
        )}
      </div>
      {search.titlesOnly && (
        <p className="m-0 px-4 pt-2 text-[12px] text-fg-muted">
          {t('chat.history.find.titlesOnly')}
        </p>
      )}
      <div className="divide-y divide-border">
        {sessions.map((s) => (
          <div key={s.id}>
            <AgentHistoryRow
              session={s}
              now={now}
              onOpen={() => onOpen(s, s.id, s.hits[0])}
            />
            {s.hits.length > 0 && (
              <div className="pb-2 pl-11">
                <p className="m-0 px-2 text-[12px] text-fg-subtle">
                  {t('chat.history.find.messages', { count: s.matches })}
                </p>
                {s.hits.map((hit, i) => {
                  const key = `${s.id}#${i}`
                  return (
                    <button
                      key={key}
                      type="button"
                      data-history-id={key}
                      onClick={() => onOpen(s, key, hit)}
                      className="block w-full px-2 py-1.5 text-left text-[13px] hover:bg-surface-hover focus-visible:bg-surface-hover focus-visible:outline-none pointer-coarse:min-h-touch"
                    >
                      <span className="line-clamp-3 break-words text-fg-muted">
                        <span className="font-medium text-fg">
                          {hit.role === 'user'
                            ? t('chat.history.find.you')
                            : agentLabel(s.agent)}
                          {LANGUAGES[locale].colon}
                        </span>
                        <MarkedText text={hit.text} ranges={hit.ranges} />
                      </span>
                    </button>
                  )
                })}
              </div>
            )}
          </div>
        ))}
      </div>
      {!searching && (hasMore || search.truncated) && (
        <div className="flex flex-col items-center gap-2 p-4 text-center text-[12px] text-fg-muted">
          {!!error && (
            <p role="alert" className="m-0">
              {t(
                olderMachine(error)
                  ? 'chat.history.find.outdated'
                  : error instanceof RequestError && error.code === 'busy'
                    ? 'chat.history.find.busy'
                    : error instanceof RequestError &&
                        error.code === 'view_only'
                      ? 'errors.view_only'
                      : 'chat.history.find.failed',
              )}
            </p>
          )}
          {hasMore ? (
            <Button size="sm" onClick={search.more}>
              {error ? t('chat.history.retry') : t('chat.history.find.more')}
            </Button>
          ) : (
            <p className="m-0">{t('chat.history.truncated')}</p>
          )}
        </div>
      )}
    </>
  )
}
