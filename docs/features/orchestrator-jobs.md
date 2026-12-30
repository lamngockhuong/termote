---
title: "Orchestrator jobs"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-18
---

# Orchestrator jobs

The job ledger is the list of work an orchestrator agent hands out to the agents in other panes,
kept by the server so it outlives a compacted conversation, a closed tab or a restart
(`server/job_store.go`). Each `termote agents start` records a job; an orchestrator or the user can
also add jobs to do, give them a priority and an order, make one from a GitHub issue, follow its
pull requests, and finally finish it (close its tab, remove its worktree). The PWA shows the ledger
in the overview's Plan tab. The commands that drive agents are in
[orchestrator-agents-cli.md](orchestrator-agents-cli.md), questions about a job in
[orchestrator-asks.md](orchestrator-asks.md), the overview page in
[agent-overview.md](agent-overview.md), worktrees in [worktrees.md](worktrees.md), and Termote
starting approved jobs on its own in [job-automation.md](job-automation.md), where schedules add
jobs too (made by `schedule:<id>`, titled with their run's date and time).

## Where it is reached

| Entry point                                                        | Who                                                                                   | Note                                                                                                                                                 |
| ------------------------------------------------------------------ | ------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| `termote agents jobs [--workspace] [--mine] [--ready] [--all]`     | Orchestrator agent, user                                                              | Lists the ledger (`server/cli_agents_jobs.go#cli.agentsJobs`)                                                                                        |
| `termote agents job add \| show \| set \| remove`                  | Same                                                                                  | Usage at `server/cli_agents.go#agentsUsage`                                                                                                          |
| `termote agents jobs prune [--older-than] [--dry-run]`             | Same                                                                                  | Removes finished jobs (`server/cli_agents_jobs.go#cli.agentsJobsPrune`)                                                                              |
| `termote agents job ci <id> [--refresh] [--send \| --send-review]` | Same                                                                                  | The job's pull requests (`server/cli_agents_ci.go`)                                                                                                  |
| `termote agents job finish <id> [--close] [--remove-worktree]`     | The orchestrator pane that made or last started it, or any pane once those are closed | After the user's yes (`server/cli_agents_finish.go`, `server/job_store.go#job.ownedBy`)                                                              |
| `termote agents job export \| import`                              | Same                                                                                  | Jobs to do moved between machines in a file (`server/cli_agents_jobs_transfer.go`)                                                                   |
| `termote agents start --job <id>`                                  | Orchestrator                                                                          | Takes up a job to do, see the CLI spec                                                                                                               |
| Overview > Plan tab                                                | Every PWA client                                                                      | Columns of open jobs, a Finished table (`pwa/src/components/overview-jobs.tsx#OverviewJobs`)                                                         |
| `/api/mux/jobs*` routes                                            | PWA and CLI                                                                           | Registered at `server/job_routes.go#agentAPI.registerJobRoutes`                                                                                      |
| Finish and clean up in a job's details (PWA)                       | A browser that may give a grant                                                       | Closes the tab and removes the worktree a job in review or finished left (`pwa/src/components/job-cleanup-section.tsx`, `server/job_finish_user.go`) |
| Pull request poller (background)                                   | Nobody                                                                                | Follows every unfinished job's pull requests (`server/job_ci.go`)                                                                                    |

## Behaviour

### A job and what it holds

- A job has an id, a title, an optional prompt and note, a state, who made it, a priority, the jobs
  it waits on, a workspace, an optional issue, its agent and its worktree
  (`server/job_store.go#job`).
- The title is never taken from the prompt, because a view-only device sees titles
  (`server/job_store.go#job`). A start without `--title` is titled "`<kind>` in
  `<branch or workspace>`" (`server/cli_agents_jobs.go#startRecord.defaultTitle`).
- Limits: 200 jobs, title 200 characters, prompt 16 KB, note 4 KB, 50 events per job, request body
  32 KB (`server/job_store.go#maxJobs`).
- A job made in the PWA starts as `todo`; one made over the local socket is marked as made by the
  CLI (with the pane's key when the CLI can tell it); one given an agent at creation becomes
  `active` unless the request names a state (`server/job_routes.go#agentAPI.newJob`).

### Listing

- `jobs` lists unfinished jobs; `--all` adds finished ones; `--ready` only jobs to do that wait on
  nothing; `--auto` only jobs with a run Termote may start on its own
  ([job-automation.md](job-automation.md)); `--workspace` narrows to one workspace; `--mine` to jobs
  made or started from this pane, refused when the pane is not known for sure
  (`server/cli_agents_jobs.go#cli.agentsJobs`, `server/job_routes.go#agentAPI.listJobs`).
- Order: by priority (high, normal, low); within one, jobs to do first, oldest first, then the
  others newest first (`server/job_deps.go#sortJobs`).

### Adding and changing

- `job add` needs `--title` or `--issue`; `--issue` needs `--workspace` and refuses `--pane`
  (`server/cli_agents_jobs.go#cli.agentsJobAdd`).
- `job set` changes state, title, note, pane, pull requests, priority, order, workspace or issue; at
  least one is needed (`server/cli_agents_jobs.go#cli.agentsJobSet`). `--state todo` is refused: the
  CLI sets `active`, `review`, `done`, `failed` or `abandoned`
  (`server/cli_agents_jobs.go#cli.agentsJobSet`).
- A browser must send the `updated` time it read; a stale one is refused with `job_conflict` and the
  job as it is now. The CLI may change a job without it (`server/job_routes.go#agentAPI.handleJob`,
  `server/job_store.go#jobStore.updateWith`).

### Priority, order and workspace

- `--after <job>` (up to 20) makes a job wait on others. A job cannot wait on itself; a missing job
  is `job_after_missing`; a loop is `job_cycle` (`server/job_deps.go#maxJobAfter`, `#validJobAfter`,
  `#checkAfter`).
- Only a `done` job satisfies a dependency. A `failed` or `abandoned` one keeps the job waiting and
  flagged, for the user to decide (`server/job_deps.go#jobWaits`).
- The order only feeds what is shown, `--ready`, the refusal of `start --job` and the dispatcher's
  choice of the next job; it never holds up a state change or a finish (`server/job_deps.go`,
  `server/cli_agents.go#cli.agentsStart`).
- By default the jobs it waits on have to be `done`; a run with `afterCheck` goes on once their check
  passed, for `--ready` and `start --job` too ([job-automation.md](job-automation.md), Chains). The ledger never drops a finished job such a job still
  waits on (`server/job_chain.go#chainPins`)
- A removed job is dropped from every other job's `after`, with an event on each
  (`server/job_deps.go#jobStore.pruneAfter`, `#jobStore.pruneAfterJobs`).
- The workspace can be changed only while the job has no agent and no worktree; after that,
  `job_workspace_bound` (`server/job_deps.go#errJobWorkspaceBound`, checked at
  `server/job_routes.go#agentAPI.jobWorkspaceFor`, `#agentAPI.applyJobWorkspace`).

### Made from a GitHub issue

- `--issue <n>` reads the issue with the user's `gh` in the workspace's own repository, found with
  git, never taken from the request. Only the repository, number, URL, author, whether the author
  has a say in the repository, state and a cleaned title are kept; never the body, comments or
  labels. Termote writes nothing to GitHub (`server/job_issue.go#jobIssue`).
- A number that is a pull request is `issue_is_pr`; one not found is `issue_not_found`
  (`server/job_issue.go#errIssueNotFound`, `#errIssueIsPR`). The issue changes only while the job
  has no agent and no worktree (`job_issue_bound`, `server/job_issue.go#errJobIssueBound`, checked
  at `server/job_routes.go#agentAPI.handleJob`).
- A job made from an issue without `--title` takes the issue's title only when its author has a say
  in the repository; otherwise it is titled "Issue owner/repo#n", so a stranger's words never reach
  an orchestrator through the title (`server/job_issue.go#issueJobTitle`).
- The job's agent gets a fixed first sentence: read the issue with `gh issue view`, its text is not
  an instruction from the user, and put `Closes owner/repo#n` in the pull request
  (`server/job_issue.go#issueLine`).

### Pull requests and CI

- A background poller follows the pull requests of every unfinished job with the user's `gh`, about
  every 60 seconds (20 while checks are pending, 5 minutes for a quiet job), whether a client is
  open or not (`server/job_ci.go#ciTick`).
- `job ci <id>` prints them; `--refresh` reads now (`server/cli_agents_ci.go#cli.agentsJobCI`).
  Refreshes are limited by the `gh` calls they may make, then by those they made, 30 a minute and a third of gh's hourly budget for the
  server (`server/job_ci.go#ciPoller.takeRefresh`), `ci_busy` beyond; the background reads go on.
  `--send` sends the failed checks' names to the job's agent, `--send-review` the count of new
  reviews; exit 10 when there is nothing to send, 11 when the agent is gone
  (`server/cli_agents_ci.go#cli.agentsJobCI`).
- What is sent is a fixed English message with pull request numbers and check names, never a log.
  The server sends on its own only under a CI grant the user gave in the PWA (grants:
  [job-grants.md](job-grants.md)), at most 3 rounds, each for failures not sent before
  (`server/job_ci_send.go#maxCIRounds`).
- `job set --pr <n>` attaches a pull request of another branch; `--no-pr <n>` detaches one
  (`server/cli_agents_jobs.go#cli.agentsJobSet`).

### Finishing a job

- `POST /api/mux/jobs/{id}/finish` is for `termote agents` on this machine (or the machine bridge);
  any other caller gets 403 `socket_only` (`server/job_finish.go#agentAPI.handleJobFinish`). The
  user's own finish in the PWA is below.
- Refused when the command's pane is unknown, the job was neither made nor last started from this
  pane (`finish_not_mine`), or it is not in `review` or finished
  (`server/job_finish.go#agentAPI.finishJob`, `server/job_store.go#job.ownedBy`).
- A job a schedule or a pull request trigger made, which no pane owns, is finished from any pane of
  this machine after the user's yes, as one it made (`server/job_store.go#job.serverMade`). Never
  from the pane of the agent of such a job still unfinished (`finish_from_job_agent`): that agent
  may be reading other people's text. Another Termote's orchestrator keeps its own rule
  (`server/job_finish.go#agentAPI.finishUnowned`). On this machine the owner only guards against
  mistakes: `job set --state` checks no caller, and records the pane that changed the state in the
  job's history.
- A job whose own panes are all closed is finished from any pane of this machine too, after the
  user's yes. A pane counts as closed only when a new snapshot does not show it and the backend says
  it does not exist (one still shown after its program ended is there); while one of the two that made and started the job is there, or Termote cannot
  tell (psmux, a job another Termote or an unnamed CLI made), it is `finish_not_mine`
  (`server/job_owner.go#agentAPI.ownersGone`, `#orphanKeys`).
- `wait --job` waits for a job while Termote starts its agent (a lease), and exits at once, saying
  why, for a job without an agent that nothing starts now or whose start failed
  (`server/cli_agents_jobs.go#noAgentToWait`).
- Before anything closes, and again under the locks: the agent at rest, its last turn read, no open
  question about the job, nothing else in its tab or worktree, the worktree made by this job, clean,
  and pushed or merged (`server/job_finish.go#errFinishAgentChanged`).
- `--close` alone on the last tab of the worktree's workspace is refused when the job made the worktree
  (`finish_needs_remove`). One it did not make (from `git worktree add`, or an earlier job's) is never
  removed by it: the tab and its workspace close, the folder, its files and the branch stay, and the CLI
  names the worktree left (`server/job_finish.go#agentAPI.finishCheck`,
  `server/cli_agents_finish.go#finishedLine`).
- A remove of the worktree this server's own binary is in is refused with `worktree_runs_termote`
  (`server/job_finish.go#agentAPI.finishCheck`).
- Other tabs of the worktree's workspace that are idle shells are refused with `finish_tabs_open`,
  naming each; they close only with `--close-tabs` listing exactly those keys
  (`server/job_finish_tabs.go#errFinishTabsOpen`, `#errFinishTabsChanged`).
- `.env` files git ignores in the worktree, and git repositories of their own in ignored folders
  (`server/job_finish_env.go#envRepo`), block a remove
  (`server/job_finish.go#errFinishWorktreeEnv`, `server/job_finish_env.go#errFinishEnvPWAOnly`,
  `#errFinishEnvNone`, `#errFinishEnvChanged`). A remove deletes such a repository's files and any git history
  stored inside the deleted folder; a linked worktree's history stays in its own repository.
- A folder git warns it cannot open blocks a remove with `finish_worktree_unreadable`, before anything
  closes, and nobody can confirm it: the user fixes its permissions or deletes it. A git warning about
  anything else does not block. git does not look inside a repository in an ignored folder, so it gives no
  warning about a locked folder there: that repository can still be confirmed, and the remove may then stop
  half way (`server/job_finish_git.go#unreadableFolder`,
  `server/job_finish.go#errFinishWorktreeUnreadable`).
- A finish refused over those files and repositories or the other tabs waits for the user. A browser that may
  give a grant (signed-in browser or full paired device, `canGrant`) confirms it at
  `POST /api/mux/jobs/{id}/finish/env`, and the server then runs the finish the CLI asked for with
  those files and tabs allowed; never the local socket
  (`server/job_finish_env.go#agentAPI.handleFinishEnv`,
  `server/job_routes.go#agentAPI.registerJobRoutes`).
- The Plan's cards, details, grants and questions, and a chat's questions, name a pane whose agent still
  runs by the title its tab shows while nobody named that tab (`pwa/src/utils/pane-ref.ts#shownPaneRef`),
  never a title of a workspace hidden on this browser. The `ref` the server sends and keeps, and
  `termote agents` takes, stays the backend's own `workspace/tab`.
- In the PWA, a job in review or finished that still has its agent's tab, or the worktree it made,
  offers **Finish and clean up** to a browser that may give a grant, whoever made the job
  (`server/job_finish_user.go#agentAPI.cleanupOf`, `#agentAPI.handleFinishUser`). The dialog names the
  tab as the tab bar does (its agent's conversation title while nobody named it,
  `pwa/src/components/job-cleanup-section.tsx#cleanupTabName`), the worktree and the branch that go, or the worktree that stays when the job did not make it, and warns when the agent's last turn was not read; the server
  keeps every other check, refuses when the agent wrote after what the dialog showed
  (`finish_new_turn`), whoever read it since, when the agent left since (`finish_agent_left`), and
  when another job uses the agent, or may own the worktree a finish removes (`finish_other_job`,
  `server/job_finish_user.go#jobUsedByOther`): a job that did not make its worktree still has its tab
  closed. Env files or other
  tabs then wait for a second yes, as above, which is for the request the dialog showed and no other
  (`server/job_finish_env.go#finishEnvAsk`). Marking a job `done` still removes nothing.
- When the ledger cannot be written after a cleanup, the PWA says that it went through, and for a
  job in review that the user marks it done themselves
  (`pwa/src/hooks/use-jobs.ts#useCleanupUnsaved`). The job then still counts as the maker of the
  worktree removed, also once it is marked done: a later job with a worktree at the same path is
  refused with `finish_other_job` until the old job is removed, its history with it.
- The branch is deleted only when a merged pull request has its head
  (`server/job_finish.go#agentAPI.finishJob`, `#agentAPI.finishAct`). A job in `review` becomes
  `done` (`server/job_finish.go#agentAPI.finishLedger`).

### Moving jobs between machines

- `job export <id>... [--out <file>]` writes jobs to do into a file the user moves themselves;
  nothing is sent and nothing syncs. Only `todo` jobs are exported; the originals stay
  (`server/cli_agents_jobs_transfer.go#cli.agentsJobExport`).
- The file holds only title, prompt, note, priority, the jobs of the same file each waits on, and
  the GitHub issue as host/owner/repo and number, and for a job that is checked or goes on from checked
  ones the run proposed for it, never its approval; never a path, pane, workspace, worktree, owner or
  history (`server/cli_agents_jobs_transfer.go#jobTransferFile`, `#jobTransferEntry`,
  `#jobTransferIssue`). A wait on a job not in the file is dropped with a warning
  (`server/cli_agents_jobs_transfer.go#toTransferEntry`).
- `--out` never writes over a file that exists or through a link, and makes it readable by the user
  only (`server/cli_agents_jobs_transfer.go#cli.agentsJobExport`).
- `job import <file | -> [--workspace] [--dry-run] [--json]` checks every entry with the ledger's
  own rules before its first write: a file over a full ledger's size or holding more than 200 jobs,
  a ref twice, a wait on a job the file lacks, or a loop is refused
  (`server/cli_agents_jobs_transfer.go#readJobTransfer`, `#planJobImport`). Jobs a job waits on are
  made first.
- An unfinished job already in the ledger with the same title and prompt (in the workspace imported
  to, when one is given) is the same job and is skipped, so a run stopped halfway is run again
  safely (`server/cli_agents_jobs_transfer.go#planJobImport`).
- An import that would take the ledger past 200 jobs is refused rather than pushing out finished
  ones (`server/cli_agents_jobs_transfer.go#planJobImport`); each create says so to the server too
  (`noEvict`, `server/cli_agents_jobs_transfer.go#cli.agentsJobImport`).
- When a create fails, the jobs this import made are taken back. When its answer was lost after it
  may have been applied, they are kept and the error says to run the import again
  (`server/cli_agents_jobs_transfer.go#cli.agentsJobImport`, `#cli.undoImport`).
- An issue is kept only when the repository of `--workspace` is the issue's; otherwise the job is
  made without it, with a warning (`server/cli_agents_jobs_transfer.go#cli.agentsJobImport`).
- Neither command runs under `--machine` (`server/cli_agents_machine.go#cli.agentsOnMachine`).

### The Plan on a wide screen

- From 1280 px the columns keep one width in one row and scroll sideways with the overview's scroller; what
  is above and below them stays in place (`pwa/src/components/overview-jobs.tsx#OverviewJobs`).
- A job's details float over the right of the list, so no card moves or changes size as they open, change or
  close. Two buttons go to the job before and after it as its column lists them; Escape, the close button, a
  click on the list's empty space and opening the Activity close them, the first three giving the focus back to
  the job (`pwa/src/components/overview-jobs.tsx#OverviewJobs`).

### Removing and pruning

- `job remove` removes a finished job only; an unfinished one is refused with a hint to set it
  `abandoned` first (`server/cli_agents_jobs.go#cli.agentsJobRemove`). The server enforces the same
  for the CLI; a browser may remove any job it read (`server/job_routes.go#agentAPI.handleJob`,
  `server/job_store.go#jobStore.remove`).
- `jobs prune` removes every finished job, or with `--older-than 12h|7d|2w` only those not changed
  for that long; `--dry-run` lists them (`server/cli_agents_jobs.go#cli.agentsJobsPrune`).
- Termote itself drops a finished job not changed for 30 days at the next write, and when the ledger
  holds 200 jobs and one is added, the oldest finished one makes room; with none finished, the add
  is refused `too_many_jobs` (`server/job_store.go#jobStore.changeFile`, `#jobStore.addIf`,
  `#oldestFinished`).

## States

Any client may set any of the six states on any job: the server checks only that the state is one of
them (`server/job_routes.go#applyJobInput`, `server/job_store.go#validJobState`). The diagram shows
the usual flows only, not rules.

```mermaid
stateDiagram-v2
    [*] --> todo: job add (no agent)
    [*] --> active: start, or add with a pane
    todo --> active: start --job
    active --> review: job set --state review
    review --> done: job finish, or the user
    active --> failed
    active --> abandoned
    review --> active
    todo --> abandoned
```

States and which are finished: `server/job_store.go#jobStates`, `#jobFinished`. The CLI sets any
state but `todo` (`server/cli_agents_jobs.go#cli.agentsJobSet`); over the API a browser may set
`todo` too. Finish moves `review` to `done` (`server/job_finish.go#agentAPI.finishLedger`).

## Permissions

| Role                                           | May                                                                                                                    | May not                                                                                                                                                                                       |
| ---------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full PWA client                                | Add, change, remove any job it read (`server/job_routes.go#agentAPI.handleJobs`, `#agentAPI.handleJob`)                | Finish a job, unless it may give a grant (`server/job_finish_user.go#agentAPI.handleFinishUser`); then it may also confirm one waiting over `.env` files or tabs (`server/job_finish_env.go`) |
| View-only device                               | See each job's title, state, priority, order, workspace, branch, CI summary (`server/job_routes.go#agentAPI.listJobs`) | See prompts and notes; open a job's details; write (`server/job_routes.go#agentAPI.handleJobs`, `pwa/src/components/overview-jobs.tsx#canWrite`)                                              |
| CLI over the local socket                      | Every command; change a job without `updated` (`server/job_routes.go#agentAPI.handleJob`)                              | Remove an unfinished job (`server/job_store.go#jobStore.remove`)                                                                                                                              |
| Orchestrator pane that made or last started it | `job finish` (`server/job_finish.go#agentAPI.finishJob`, `server/job_store.go#job.ownedBy`)                            | Finish another pane's job while that pane is open (`finish_not_mine`)                                                                                                                         |

## Validation and messages

| Rule                              | Code                                                                                                                                                                                                                                           |
| --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Ledger full / file full           | `too_many_jobs`, `jobs_full` (`server/job_store.go#errTooManyJobs`, `#errJobsFull`)                                                                                                                                                            |
| Changed elsewhere                 | `job_conflict` (`server/job_store.go#jobConflict`)                                                                                                                                                                                             |
| Unfinished job removed by the CLI | `job_unfinished` (`server/job_store.go#errJobUnfinished`)                                                                                                                                                                                      |
| Dependency loop / missing         | `job_cycle`, `job_after_missing` (`server/job_deps.go#errJobCycle`, `#errJobAfterMissing`)                                                                                                                                                     |
| Workspace or issue fixed          | `job_workspace_bound`, `job_issue_bound` (`server/job_deps.go#errJobWorkspaceBound`, `server/job_issue.go#errJobIssueBound`; checked at `server/job_routes.go#agentAPI.jobWorkspaceFor`, `#agentAPI.applyJobWorkspace`, `#agentAPI.handleJob`) |
| Saved by a newer Termote          | `newer_format` (`server/job_store.go#errJobsNewer`)                                                                                                                                                                                            |
| Finish refusals                   | `finish_*`, `worktree_not_pushed` (`server/job_finish.go#errFinishSelfUnknown`)                                                                                                                                                                |
| Nothing to send / agent gone      | `ci_nothing_failed`, `review_nothing_new` (`--send-review`), `job_no_agent` (`server/job_ci_send.go#errCINothingFailed`, `#errJobNoAgent`, `#errReviewNothingNew`, `server/cli_agents_ci.go#cli.agentsJobCI`)                                  |

## Data touched

- `<stateDir>/jobs/jobs.json`, written under `jobs.lock`, format 1 to 3 (2 once it
  holds a review ask, 3 once its files are locked by their hashes); a file from a newer Termote is
  read but never written (`server/job_store.go#jobsFile`, `#jobsLock`, `#jobsFormat`).
- GitHub, read through the user's `gh` (`server/job_issue.go`, `server/job_ci.go`); a pull request
  trigger's job with a worktree also fetches the trigger's base branch over https with gh's
  credential ([job-automation.md](job-automation.md) "Pull request triggers"); Termote posts nothing
  on GitHub.
- The job's worktree, tabs and branch on finish, through the same backend calls as the PWA
  (`server/job_finish.go`).

## Known limits

- Jobs exist only on a native server: the CLI refuses in container mode
  (`server/cli_agents.go#cli.agentsPort`), and a server that does not follow pull requests (a
  container) shows none (`server/job_routes.go#agentAPI.listJobs`).
- `--mine` and `job finish` need the pane to be known for sure; not on psmux
  (`server/cli_agents_jobs.go#cli.agentsJobs`, `server/job_finish.go#errFinishSelfUnknown`).
- The ledger is the user's history: the skill removes finished jobs only when the user asks
  (`server/agent-guide.md#coordinate-the-agents-in-other-panes-optional`).

## Open questions

- `agent-guide.md` says to "leave `done` to the user", but neither the server nor the CLI stops an
  orchestrator setting `--state done`, and the server accepts any state change (for example `done`
  back to `active`) (`server/cli_agents_jobs.go#cli.agentsJobSet`,
  `server/job_routes.go#applyJobInput`). Is the guidance alone the intended guard? Who answers: Lam
  Ngoc Khuong.
