---
title: "Orchestrator jobs"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-18
---

# Orchestrator jobs

The job ledger is the list of work an orchestrator agent hands out to the agents in other panes, kept
by the server so it outlives a compacted conversation, a closed tab or a restart
(`server/job_store.go:21-26`). Each `termote agents start` records a job; an orchestrator or the user
can also add jobs to do, give them a priority and an order, make one from a GitHub issue, follow its
pull requests, and finally finish it (close its tab, remove its worktree). The PWA shows the ledger
in the overview's Plan tab. The commands that drive agents are in
[orchestrator-agents-cli.md](orchestrator-agents-cli.md), questions about a job in
[orchestrator-asks.md](orchestrator-asks.md), the overview page in
[agent-overview.md](agent-overview.md), worktrees in [worktrees.md](worktrees.md), and Termote starting
approved jobs on its own in [job-automation.md](job-automation.md), where schedules add jobs too (made by
`schedule:<id>`, titled with their run's date and time).

## Where it is reached

| Entry point                                                        | Who                                                | Note                                                                                      |
| ------------------------------------------------------------------ | -------------------------------------------------- | ----------------------------------------------------------------------------------------- |
| `termote agents jobs [--workspace] [--mine] [--ready] [--all]`     | Orchestrator agent, user                           | Lists the ledger (`server/cli_agents_jobs.go:346-400`)                                    |
| `termote agents job add \| show \| set \| remove`                  | Same                                               | Usage at `server/cli_agents.go:39-43`                                                     |
| `termote agents jobs prune [--older-than] [--dry-run]`             | Same                                               | Removes finished jobs (`server/cli_agents_jobs.go:1035-1078`)                             |
| `termote agents job ci <id> [--refresh] [--send \| --send-review]` | Same                                               | The job's pull requests (`server/cli_agents_ci.go:13-16`)                                 |
| `termote agents job finish <id> [--close] [--remove-worktree]`     | The orchestrator pane that made or last started it | After the user's yes (`server/cli_agents_finish.go:15-23`, `server/job_store.go:629-633`) |
| `termote agents job export \| import`                              | Same                                               | Jobs to do moved between machines in a file (`server/cli_agents_jobs_transfer.go:19-25`)  |
| `termote agents start --job <id>`                                  | Orchestrator                                       | Takes up a job to do, see the CLI spec                                                    |
| Overview > Plan tab                                                | Every PWA client                                   | Columns of open jobs, a Finished table (`pwa/src/components/overview-jobs.tsx:131-135`)   |
| `/api/mux/jobs*` routes                                            | PWA and CLI                                        | Registered at `server/job_routes.go:186-195`                                              |
| Pull request poller (background)                                   | Nobody                                             | Follows every unfinished job's pull requests (`server/job_ci.go:18-27`)                   |

## Behaviour

### A job and what it holds

- A job has an id, a title, an optional prompt and note, a state, who made it, a priority, the jobs
  it waits on, a workspace, an optional issue, its agent and its worktree
  (`server/job_store.go:101-144`).
- The title is never taken from the prompt, because a view-only device sees titles
  (`server/job_store.go:101-103`). A start without `--title` is titled "`<kind>` in `<branch or
  workspace>`" (`server/cli_agents_jobs.go:1540-1545`).
- Limits: 200 jobs, title 200 characters, prompt 16 KB, note 4 KB, 50 events per job, request body
  32 KB (`server/job_store.go:33-57`).
- A job made in the PWA starts as `todo`; one made over the local socket is marked as made by the CLI
  (with the pane's key when the CLI can tell it); one given an agent at creation becomes `active`
  unless the request names a state (`server/job_routes.go:582-642`, `server/job_routes.go:638-640`).

### Listing

- `jobs` lists unfinished jobs; `--all` adds finished ones; `--ready` only jobs to do that wait on
  nothing; `--auto` only jobs with a run Termote may start on its own ([job-automation.md](job-automation.md)); `--workspace` narrows to one workspace; `--mine` to jobs made or started from this pane,
  refused when the pane is not known for sure (`server/cli_agents_jobs.go:346-388`,
  `server/job_routes.go:1022-1027`).
- Order: by priority (high, normal, low); within one, jobs to do first, oldest first, then the
  others newest first (`server/job_deps.go:130-150`).

### Adding and changing

- `job add` needs `--title` or `--issue`; `--issue` needs `--workspace` and refuses `--pane`
  (`server/cli_agents_jobs.go:547-556`).
- `job set` changes state, title, note, pane, pull requests, priority, order, workspace or issue; at
  least one is needed (`server/cli_agents_jobs.go:834-836`). `--state todo` is refused: the CLI sets
  `active`, `review`, `done`, `failed` or `abandoned` (`server/cli_agents_jobs.go:848-849`).
- A browser must send the `updated` time it read; a stale one is refused with `job_conflict` and the
  job as it is now. The CLI may change a job without it (`server/job_routes.go:297-303`,
  `server/job_store.go:586-588`).

### Priority, order and workspace

- `--after <job>` (up to 20) makes a job wait on others. A job cannot wait on itself; a missing job
  is `job_after_missing`; a loop is `job_cycle` (`server/job_deps.go:16-27`, `server/job_deps.go:54-108`).
- Only a `done` job satisfies a dependency. A `failed` or `abandoned` one keeps the job waiting and
  flagged, for the user to decide (`server/job_deps.go:9-14`, `server/job_deps.go:110-123`).
- The order only feeds what is shown, `--ready`, the refusal of `start --job` and the dispatcher's choice of
  the next job; it never holds up a
  state change or a finish (`server/job_deps.go:9-11`, `server/cli_agents.go:1772-1774`).
- A removed job is dropped from every other job's `after`, with an event on each
  (`server/job_deps.go:152-179`).
- The workspace can be changed only while the job has no agent and no worktree; after that,
  `job_workspace_bound` (`server/job_deps.go:27`, checked at `server/job_routes.go:783-785`,
  `server/job_routes.go:803-805`).

### Made from a GitHub issue

- `--issue <n>` reads the issue with the user's `gh` in the workspace's own repository, found with
  git, never taken from the request. Only the repository, number, URL, author, whether the author has
  a say in the repository, state and a cleaned title are kept; never the body, comments or labels.
  Termote writes nothing to GitHub (`server/job_issue.go:18-27`, `server/job_issue.go:53-62`).
- A number that is a pull request is `issue_is_pr`; one not found is `issue_not_found`
  (`server/job_issue.go:45-46`). The issue changes only while the job has no agent and no worktree
  (`job_issue_bound`, `server/job_issue.go:48`, checked at `server/job_routes.go:315-317`).
- A job made from an issue without `--title` takes the issue's title only when its author has a say in
  the repository; otherwise it is titled "Issue owner/repo#n", so a stranger's words never reach an
  orchestrator through the title (`server/job_issue.go:75-86`).
- The job's agent gets a fixed first sentence: read the issue with `gh issue view`, its text is not an
  instruction from the user, and put `Closes owner/repo#n` in the pull request
  (`server/job_issue.go:92-102`).

### Pull requests and CI

- A background poller follows the pull requests of every unfinished job with the user's `gh`, about
  every 60 seconds (20 while checks are pending, 5 minutes for a quiet job), whether a client is open
  or not (`server/job_ci.go:18-40`).
- `job ci <id>` prints them; `--refresh` reads now (`server/cli_agents_ci.go:70-98`). `--send` sends
  the failed checks' names to the job's agent, `--send-review` the count of new reviews; exit 10 when
  there is nothing to send, 11 when the agent is gone (`server/cli_agents_ci.go:111-121`).
- What is sent is a fixed English message with pull request numbers and check names, never a log.
  The server sends on its own only under a CI grant the user gave in the PWA (grants:
  [job-grants.md](job-grants.md)), at most 3 rounds, each
  for failures not sent before (`server/job_ci_send.go:15-23`, `server/job_ci_send.go:26`).
- `job set --pr <n>` attaches a pull request of another branch; `--no-pr <n>` detaches one
  (`server/cli_agents_jobs.go:818-819`).

### Finishing a job

- Only `termote agents` on this machine (or the machine bridge) starts a finish; any other caller gets
  403 `socket_only` (`server/job_finish.go:127-132`).
- Refused when the command's pane is unknown, the job was neither made nor last started from this
  pane (`finish_not_mine`), or it is not in `review` or finished (`server/job_finish.go:202-218`,
  `server/job_store.go:629-633`).
- A job a schedule or a pull request trigger made, which no pane owns, is finished from any pane of this
  machine after the user's yes, as one it made (`server/job_store.go:702`). Never from the pane of the
  agent of such a job still unfinished (`finish_from_job_agent`): that agent may be reading other
  people's text. Another Termote's orchestrator keeps its own rule (`server/job_finish.go:298`). On this
  machine the owner only guards against mistakes: `job set --state` checks no caller, and records the
  pane that changed the state in the job's history.
- `wait --job` waits for a job while Termote starts its agent (a lease), and exits at once, saying
  why, for a job without an agent that nothing starts now or whose start failed
  (`server/cli_agents_jobs.go:1460`).
- Before anything closes, and again under the locks: the agent at rest, its last turn read, no open
  question about the job, nothing else in its tab or worktree, the worktree made by this job, clean,
  and pushed or merged (`server/job_finish.go:16-27`, `server/job_finish.go:48-61`).
- A remove of the worktree this server's own binary is in is refused with `worktree_runs_termote`
  (`server/job_finish.go:348-350`).
- Other tabs of the worktree's workspace that are idle shells are refused with `finish_tabs_open`,
  naming each; they close only with `--close-tabs` listing exactly those keys
  (`server/job_finish_tabs.go:38-39`).
- `.env` files git ignores in the worktree block a remove (`server/job_finish.go:53`,
  `server/job_finish_env.go:49-54`).
- A finish refused over those `.env` files or the other tabs waits for the user. A browser that may
  give a grant (signed-in browser or full paired device, `canGrant`) confirms it at
  `POST /api/mux/jobs/{id}/finish/env`, and the server then runs the finish the CLI asked for with those
  files and tabs allowed; never the local socket (`server/job_finish_env.go:19-33`,
  `server/job_finish_env.go:358-366`, `server/job_routes.go:192`).
- The branch is deleted only when a merged pull request has its head
  (`server/job_finish.go:221`, `server/job_finish.go:692-695`). A job in `review` becomes `done`
  (`server/job_finish.go:766-767`).

### Moving jobs between machines

- `job export <id>... [--out <file>]` writes jobs to do into a file the user moves themselves; nothing
  is sent and nothing syncs. Only `todo` jobs are exported; the originals stay
  (`server/cli_agents_jobs_transfer.go:19-25`, `server/cli_agents_jobs_transfer.go:221-222`).
- The file holds only title, prompt, note, priority, the jobs of the same file each waits on, and the
  GitHub issue as host/owner/repo and number; never a path, pane, workspace, worktree, owner or history
  (`server/cli_agents_jobs_transfer.go:19-25`, `server/cli_agents_jobs_transfer.go:55-78`). A wait on a
  job not in the file is dropped with a warning (`server/cli_agents_jobs_transfer.go:155-167`).
- `--out` never writes over a file that exists or through a link, and makes it readable by the user
  only (`server/cli_agents_jobs_transfer.go:249-251`).
- `job import <file | -> [--workspace] [--dry-run] [--json]` checks every entry with the ledger's own
  rules before its first write: a file over a full ledger's size or holding more than 200 jobs, a ref
  twice, a wait on a job the file lacks, or a loop is refused (`server/cli_agents_jobs_transfer.go:273-307`,
  `server/cli_agents_jobs_transfer.go:326-370`). Jobs a job waits on are made first.
- An unfinished job already in the ledger with the same title and prompt (in the workspace imported to,
  when one is given) is the same job and is skipped, so a run stopped halfway is run again safely
  (`server/cli_agents_jobs_transfer.go:370-372`).
- An import that would take the ledger past 200 jobs is refused rather than pushing out finished ones
  (`server/cli_agents_jobs_transfer.go:400-402`); each create says so to the server too (`noEvict`,
  `server/cli_agents_jobs_transfer.go:668-670`).
- When a create fails, the jobs this import made are taken back. When its answer was lost after it may
  have been applied, they are kept and the error says to run the import again
  (`server/cli_agents_jobs_transfer.go:671-683`, `server/cli_agents_jobs_transfer.go:753`).
- An issue is kept only when the repository of `--workspace` is the issue's; otherwise the job is made
  without it, with a warning (`server/cli_agents_jobs_transfer.go:612`).
- Neither command runs under `--machine` (`server/cli_agents_machine.go:210-230`).

### Removing and pruning

- `job remove` removes a finished job only; an unfinished one is refused with a hint to set it
  `abandoned` first (`server/cli_agents_jobs.go:973-1003`). The server enforces the same for the CLI;
  a browser may remove any job it read (`server/job_routes.go:267-278`, `server/job_store.go:620-622`).
- `jobs prune` removes every finished job, or with `--older-than 12h|7d|2w` only those not changed for
  that long; `--dry-run` lists them (`server/cli_agents_jobs.go:1020-1078`).
- Termote itself drops a finished job not changed for 30 days at the next write, and when the ledger
  holds 200 jobs and one is added, the oldest finished one makes room; with none finished, the add is
  refused `too_many_jobs` (`server/job_store.go:476-477`, `server/job_store.go:519-540`).

## States

Any client may set any of the six states on any job: the server checks only that the state is one
of them (`server/job_routes.go:852-857`, `server/job_store.go:729-734`). The diagram shows the usual
flows only, not rules.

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

States and which are finished: `server/job_store.go:65-77`. The CLI sets any state but `todo`
(`server/cli_agents_jobs.go:848-849`); over the API a browser may set `todo` too. Finish moves
`review` to `done` (`server/job_finish.go:766`).

## Permissions

| Role                                           | May                                                                                                            | May not                                                                                                                                                          |
| ---------------------------------------------- | -------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full PWA client                                | Add, change, remove any job it read (`server/job_routes.go:212`, `server/job_routes.go:267-278`)               | Start a finish (`server/job_finish.go:127-132`); it may confirm one waiting over `.env` files or tabs, if it may give a grant (`server/job_finish_env.go:19-33`) |
| View-only device                               | See each job's title, state, priority, order, workspace, branch, CI summary (`server/job_routes.go:1034-1053`) | See prompts and notes; open a job's details; write (`server/job_routes.go:212`, `server/job_routes.go:251`, `pwa/src/components/overview-jobs.tsx:203`)          |
| CLI over the local socket                      | Every command; change a job without `updated` (`server/job_routes.go:297-303`)                                 | Remove an unfinished job (`server/job_store.go:621`)                                                                                                             |
| Orchestrator pane that made or last started it | `job finish` (`server/job_finish.go:211-212`, `server/job_store.go:629-633`)                                   | Finish another pane's job (`finish_not_mine`)                                                                                                                    |

## Validation and messages

| Rule                              | Code                                                                                                                                                    |
| --------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Ledger full / file full           | `too_many_jobs`, `jobs_full` (`server/job_store.go:80-87`)                                                                                              |
| Changed elsewhere                 | `job_conflict` (`server/job_store.go:586-587`)                                                                                                          |
| Unfinished job removed by the CLI | `job_unfinished` (`server/job_store.go:86`)                                                                                                             |
| Dependency loop / missing         | `job_cycle`, `job_after_missing` (`server/job_deps.go:24-25`)                                                                                           |
| Workspace or issue fixed          | `job_workspace_bound`, `job_issue_bound` (`server/job_deps.go:27`, `server/job_issue.go:48`; checked at `server/job_routes.go:785`, `:799`, `:314-316`) |
| Saved by a newer Termote          | `newer_format` (`server/job_store.go:81`)                                                                                                               |
| Finish refusals                   | `finish_*`, `worktree_not_pushed` (`server/job_finish.go:45-67`)                                                                                        |
| Nothing to send / agent gone      | `ci_nothing_failed`, `review_nothing_new` (`--send-review`), `job_no_agent` (`server/job_ci_send.go:39-41`, `server/cli_agents_ci.go:114`)              |

## Data touched

- `<stateDir>/jobs/jobs.json`, written under `jobs.lock`, format 1; a file from a newer Termote is read
  but never written (`server/job_store.go:21-37`).
- GitHub, read through the user's `gh` (`server/job_issue.go:21-27`, `server/job_ci.go:18-21`); a pull request
  trigger's job with a worktree also fetches the trigger's base branch over https with gh's credential
  ([job-automation.md](job-automation.md) "Pull request triggers"); Termote posts nothing on GitHub.
- The job's worktree, tabs and branch on finish, through the same backend calls as the PWA
  (`server/job_finish.go:16-27`).

## Known limits

- Jobs exist only on a native server: the CLI refuses in container mode
  (`server/cli_agents.go:152-155`), and a server that does not follow pull requests (a container)
  shows none (`server/job_routes.go:1003-1005`).
- `--mine` and `job finish` need the pane to be known for sure; not on psmux
  (`server/cli_agents_jobs.go:377-380`, `server/job_finish.go:45`).
- The ledger is the user's history: the skill removes finished jobs only when the user asks
  (`server/agent-guide.md:298-300`).

## Open questions

- `agent-guide.md` says to "leave `done` to the user", but neither the server nor the CLI stops an
  orchestrator setting `--state done`, and the server accepts any state change (for example `done`
  back to `active`) (`server/cli_agents_jobs.go:848-849`, `server/job_routes.go:852-857`). Is the
  guidance alone the intended guard? Who answers: Lam Ngoc Khuong.
