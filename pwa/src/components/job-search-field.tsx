import { Search, X } from 'lucide-react'
import { type KeyboardEvent, useRef } from 'react'
import type { Job } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import { IconButton } from './ui/button'

// What a search for query looks for: trimmed, any case
export function jobNeedle(query: string): string {
  return query.trim().toLowerCase()
}

// The jobs whose title or id holds query; every job for an empty one
export function searchJobs(jobs: readonly Job[], query: string): Job[] {
  const needle = jobNeedle(query)
  if (!needle) return [...jobs]
  return jobs.filter(
    (j) =>
      j.title.toLowerCase().includes(needle) ||
      j.id.toLowerCase().includes(needle),
  )
}

interface Props {
  value: string
  onChange: (value: string) => void
}

// Beside the workspace filter: the jobs shown are those of the workspace
// picked whose title or id holds the text typed. Only how this browser
// shows the plan, never saved: a view-only device has it too. Esc clears a
// box with text in it; preventDefault keeps that Esc from the overview
// (which skips handled keys). An empty box leaves Esc to the page.
export function JobSearchField({ value, onChange }: Props) {
  const { t } = useT()
  const input = useRef<HTMLInputElement>(null)
  const label = t('jobs.search.label')

  const onKey = (e: KeyboardEvent) => {
    if (e.nativeEvent.isComposing || e.key !== 'Escape' || !value) return
    onChange('')
    e.preventDefault()
  }

  return (
    <div className="relative w-full max-w-72 min-w-0 sm:w-60">
      <Search
        size={14}
        aria-hidden="true"
        className="pointer-events-none absolute top-1/2 left-2 -translate-y-1/2 text-fg-subtle"
      />
      <input
        ref={input}
        type="search"
        aria-label={label}
        placeholder={t('jobs.search.placeholder')}
        value={value}
        spellCheck={false}
        autoCapitalize="off"
        autoCorrect="off"
        autoComplete="off"
        enterKeyHint="search"
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={onKey}
        // 16px on a phone: iOS zooms the page into a smaller field
        className="h-8 w-full min-w-0 rounded-control border border-border bg-bg pr-8 pl-7 text-base text-fg outline-none placeholder:text-fg-subtle focus:border-accent md:text-[13px] pointer-coarse:h-touch [&::-webkit-search-cancel-button]:hidden"
      />
      {value && (
        <IconButton
          size="sm"
          onClick={() => {
            onChange('')
            input.current?.focus()
          }}
          aria-label={t('shell.search.clear')}
          title={t('shell.search.clearShort')}
          className="absolute top-1/2 right-0.5 -translate-y-1/2"
        >
          <X size={14} aria-hidden="true" />
        </IconButton>
      )}
    </div>
  )
}
