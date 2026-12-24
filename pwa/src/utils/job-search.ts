import type { Job } from '../hooks/use-mux-api'
import type { SessionGroup } from '../types/session'
import { jobPaneRef, jobWorkspace, workspaceName } from './jobs'
import { fold, searchTerms } from './text-fold'

// What a search looks at in a job, folded, but its workspace's name. Kept
// per job object (a read makes new ones): 200 prompts of 16 KB are too much
// to fold again at each key typed.
const folded = new WeakMap<Job, string>()

function jobText(job: Job): string {
  const known = folded.get(job)
  if (known !== undefined) return known
  const { issue, ci, ciSummary, worktree, run } = job
  const prs = [
    ...(ciSummary?.numbers ?? []),
    ...(ci?.prs ?? []).map((pr) => pr.number),
  ]
  const text = fold(
    [
      job.title,
      job.id,
      job.prompt,
      job.note,
      // Its branches: the worktree's, the one its agent is on, the one
      // Termote will make
      worktree?.branch,
      job.branch,
      job.live.branch,
      run?.worktree?.branch,
      // Its agent and the panes
      jobPaneRef(job),
      job.agent?.kind,
      run?.kind,
      ...(job.owners ?? []).map((o) => o.ref),
      issue && `${issue.repo}#${issue.number}`,
      issue?.title,
      ...prs.map((n) => `#${n}`),
    ]
      .filter(Boolean)
      // No term holds a line break: none is found across two fields
      .join('\n'),
  )
  folded.set(job, text)
  return text
}

// The jobs that hold every word of query, any case and without diacritics,
// in any of their fields or their workspace's name (from groups); every job
// for an empty one. A view-only client has fewer fields to look at.
export function searchJobs(
  jobs: readonly Job[],
  query: string,
  groups: readonly SessionGroup[] = [],
): Job[] {
  const terms = searchTerms(query)
  if (terms.length === 0) return [...jobs]
  return jobs.filter((j) => {
    const ws = jobWorkspace(j)
    const name = ws ? fold(workspaceName(ws, groups)) : ''
    const text = jobText(j)
    return terms.every((term) => text.includes(term) || name.includes(term))
  })
}
