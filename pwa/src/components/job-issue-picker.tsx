import { useEffect, useId, useState } from 'react'
import {
  type Job,
  type JobIssueItem,
  listJobIssues,
  RequestError,
} from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import { jobFinished, jobWorkspace } from '../utils/jobs'
import { serverErrorText } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { Button, FOCUS_RING } from './ui/button'

// The wait after a key before the query is sent: GitHub's search allows a
// few calls a minute, and the server spaces them too
export const ISSUE_SEARCH_DELAY_MS = 400

interface Props {
  // The workspace whose repository's issues are listed
  workspace: string
  // Every job held: an issue another unfinished job of the workspace has
  // already is marked
  jobs: readonly Job[]
  // The job being changed, never marked as having its own issue
  selfId?: string
  onPick: (issue: JobIssueItem, repo: string) => void
  onClose: () => void
}

// What the server is asked: a number without its #, words of two
// characters or more; a single letter lists the issues as no query does
export function issueQuery(typed: string): string {
  const q = typed.trim().replace(/^#(?=[0-9]+$)/, '')
  return /^[0-9]+$/.test(q) || q.length >= 2 ? q : ''
}

type Read =
  | { kind: 'loading' }
  | { kind: 'done'; repo: string; issues: JobIssueItem[] }
  | { kind: 'failed'; text: string }

// The open issues of a workspace's repository, read with the user's gh on
// the server, the newest first, or those a query finds. Their titles are
// strangers' words: shown as plain text, never as markdown or HTML.
export function JobIssuePicker({
  workspace,
  jobs,
  selfId,
  onPick,
  onClose,
}: Props) {
  const { t } = useT()
  const ids = useId()
  const [query, setQuery] = useState('')
  const [read, setRead] = useState<Read>({ kind: 'loading' })
  const q = issueQuery(query)

  useEffect(() => {
    const ctl = new AbortController()
    setRead({ kind: 'loading' })
    const timer = window.setTimeout(
      () => {
        listJobIssues(workspace, q, ctl.signal).then(
          (r) => setRead({ kind: 'done', ...r }),
          (err: unknown) => {
            if (ctl.signal.aborted) return
            setRead({
              kind: 'failed',
              text:
                err instanceof RequestError
                  ? serverErrorText(err, t)
                  : t('jobs.issue.failed'),
            })
          },
        )
      },
      q ? ISSUE_SEARCH_DELAY_MS : 0,
    )
    return () => {
      window.clearTimeout(timer)
      ctl.abort()
    }
  }, [workspace, q, t])

  // The unfinished jobs of the workspace with an issue, by its number, of
  // the repository listed
  const linked = (repo: string, n: number) =>
    jobs.find(
      (j) =>
        j.id !== selfId &&
        !jobFinished(j.state) &&
        jobWorkspace(j) === workspace &&
        j.issue?.number === n &&
        j.issue.repo.toLowerCase() === repo.toLowerCase(),
    )

  return (
    <div className="flex flex-col gap-2 rounded-control border border-border p-2">
      <div className="flex items-center gap-2">
        <input
          type="search"
          value={query}
          autoComplete="off"
          aria-label={t('jobs.issue.search')}
          placeholder={t('jobs.issue.search')}
          aria-controls={`${ids}-list`}
          onChange={(e) => setQuery(e.target.value)}
          className="h-9 w-full min-w-0 rounded-control border border-border bg-bg px-2.5 text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent pointer-coarse:h-touch"
        />
        <Button size="sm" onClick={onClose}>
          {t('jobs.issue.close')}
        </Button>
      </div>
      <div id={`${ids}-list`} aria-live="polite">
        {read.kind === 'loading' && (
          <p className="m-0 text-[12px] text-fg-muted">
            {t('jobs.issue.loading')}
          </p>
        )}
        {read.kind === 'failed' && (
          <p role="alert" className="m-0 text-[12px] text-danger">
            {read.text}
          </p>
        )}
        {read.kind === 'done' && read.issues.length === 0 && (
          <p className="m-0 text-[12px] text-fg-subtle">
            {t(q ? 'jobs.issue.noMatch' : 'jobs.issue.none')}
          </p>
        )}
        {read.kind === 'done' && read.issues.length > 0 && (
          <ul className="m-0 flex max-h-64 list-none flex-col gap-0.5 overflow-y-auto p-0">
            {read.issues.map((issue) => {
              const other = linked(read.repo, issue.number)
              return (
                <li key={issue.number}>
                  <button
                    type="button"
                    onClick={() => onPick(issue, read.repo)}
                    className={`flex min-h-touch w-full flex-col items-start gap-0.5 rounded-control px-2 py-1.5 text-left text-sm text-fg hover:bg-surface-raised ${FOCUS_RING}`}
                  >
                    <span className="break-words">
                      <span className="font-term text-fg-muted">
                        #{issue.number}
                      </span>{' '}
                      {visibleUnsafe(issue.title)}
                    </span>
                    <span className="flex flex-wrap gap-x-2 text-[11px] text-fg-muted">
                      {issue.author && (
                        <span>{visibleUnsafe(issue.author)}</span>
                      )}
                      {!issue.trusted && (
                        <span className="text-warning">
                          {t('jobs.issue.stranger')}
                        </span>
                      )}
                      {issue.updated && (
                        <span>{visibleUnsafe(issue.updated.slice(0, 10))}</span>
                      )}
                    </span>
                    {other && (
                      <span className="text-[11px] text-fg-muted">
                        {t('jobs.issue.linked', {
                          title: visibleUnsafe(other.title),
                        })}
                      </span>
                    )}
                  </button>
                </li>
              )
            })}
          </ul>
        )}
      </div>
    </div>
  )
}
