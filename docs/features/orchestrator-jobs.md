---
title: "Orchestrator jobs"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-15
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
[agent-overview.md](agent-overview.md), and worktrees in [worktrees.md](worktrees.md).

## Where it is reached

| Entry point                                                        | Who                              | Note                                                                                     |
| ------------------------------------------------------------------ | -------------------------------- | ---------------------------------------------------------------------------------------- |
| `termote agents jobs [--workspace] [--mine] [--ready] [--all]`     | Orchestrator agent, user         | Lists the ledger (`server/cli_agents_jobs.go:346-400`)                                   |
| `termote agents job add \| show \| set \| remove`                  | Same                             | Usage at `server/cli_agents.go:39-43`                                                    |
| `termote agents jobs prune [--older-than] [--dry-run]`             | Same                             | Removes finished jobs (`server/cli_agents_jobs.go:1032-1075`)                            |
| `termote agents job ci <id> [--refresh] [--send \| --send-review]` | Same                             | The job's pull requests (`server/cli_agents_ci.go:13-16`)                                |
| `termote agents job finish <id> [--close] [--remove-worktree]`     | The orchestrator that started it | After the user's yes (`server/cli_agents_finish.go:15-23`)                               |
| `termote agents job export \| import`                              | Same                             | Jobs to do moved between machines in a file (`server/cli_agents_jobs_transfer.go:19-25`) |
| `termote agents start --job <id>`                                  | Orchestrator                     | Takes up a job to do, see the CLI spec                                                   |
| Overview > Plan tab                                                | Every PWA client                 | Columns of open jobs, a Finished table (`pwa/src/components/overview-jobs.tsx:131-135`)  |
| `/api/mux/jobs*` routes                                            | PWA and CLI                      | Registered at `server/job_routes.go:185-194`                                             |
| Pull request poller (background)                                   | Nobody                           | Follows every unfinished job's pull requests (`server/job_ci.go:18-27`)                  |

## Behaviour

### A job and what it holds

- A job has an id, a title, an optional prompt and note, a state, who made it, a priority, the jobs
  it waits on, a workspace, an optional issue, its agent and its worktree
  (`server/job_store.go:97-140`).
- The title is never taken from the prompt, because a view-only device sees titles
  (`server/job_store.go:97-99`). A start without `--title` is titled "`<kind>` in `<branch or
  workspace>`" (`server/cli_agents_jobs.go:1537-1542`).
- Limits: 200 jobs, title 200 characters, prompt 16 KB, note 4 KB, 50 events per job, request body
  32 KB (`server/job_store.go:33-53`).
- A job made in the PWA starts as `todo`; one made over the local socket is marked as made by the CLI
  (with the pane's key when the CLI can tell it); one given an agent at creation becomes `active`
  (`server/job_routes.go:576-636`).

### Listing

- `jobs` lists unfinished jobs; `--all` adds finished ones; `--ready` only jobs to do that wait on
  nothing; `--workspace` narrows to one workspace; `--mine` to jobs made or started from this pane,
  refused when the pane is not known for sure (`server/cli_agents_jobs.go:346-388`,
  `server/job_routes.go:1016-1021`).
- Order: by priority (high, normal, low); within one, jobs to do first, oldest first, then the
  others newest first (`server/job_deps.go:130-150`).

### Adding and changing

- `job add` needs `--title` or `--issue`; `--issue` needs `--workspace` and refuses `--pane`
  (`server/cli_agents_jobs.go:547-556`).
- `job set` changes state, title, note, pane, pull requests, priority, order, workspace or issue; at
  least one is needed (`server/cli_agents_jobs.go:834-836`). `--state todo` is refused: the CLI sets
  `active`, `review`, `done`, `failed` or `abandoned` (`server/cli_agents_jobs.go:848-849`).
- A browser must send the `updated` time it read; a stale one is refused with `job_conflict` and the
  job as it is now. The CLI may change a job without it (`server/job_routes.go:296-302`,
  `server/job_store.go:579-581`).

### Priority, order and workspace

- `--after <job>` (up to 20) makes a job wait on others. A job cannot wait on itself; a missing job
  is `job_after_missing`; a loop is `job_cycle` (`server/job_deps.go:16-27`, `server/job_deps.go:54-108`).
- Only a `done` job satisfies a dependency. A `failed` or `abandoned` one keeps the job waiting and
  flagged, for the user to decide (`server/job_deps.go:9-14`, `server/job_deps.go:110-123`).
- The order only feeds what is shown, `--ready` and the refusal of `start --job`; it never holds up a
  state change or a finish (`server/job_deps.go:9-11`, `server/cli_agents.go:1772-1774`).
- A removed job is dropped from every other job's `after`, with an event on each
  (`server/job_deps.go:152-179`).
- The workspace can be changed only while the job has no agent and no worktree; after that,
  `job_workspace_bound` (`server/job_deps.go:27`).

### Made from a GitHub issue

- `--issue <n>` reads the issue with the user's `gh` in the workspace's own repository, found with
  git, never taken from the request. Only the repository, number, URL, author, whether the author has
  a say in the repository, state and a cleaned title are kept; never the body, comments or labels.
  Termote writes nothing to GitHub (`server/job_issue.go:18-27`, `server/job_issue.go:53-62`).
- A number that is a pull request is `issue_is_pr`; one not found is `issue_not_found`
  (`server/job_issue.go:45-46`). The issue changes only while the job has no agent and no worktree
  (`job_issue_bound`, `server/job_issue.go:48`).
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
  The server sends on its own only under a CI grant the user gave in the PWA, at most 3 rounds, each
  for failures not sent before (`server/job_ci_send.go:15-23`, `server/job_ci_send.go:26`).
- `job set --pr <n>` attaches a pull request of another branch; `--no-pr <n>` detaches one
  (`server/cli_agents_jobs.go:818-819`).

### Finishing a job

- Only `termote agents` on this machine (or the machine bridge) may finish; any other caller gets 403
  `socket_only` (`server/job_finish.go:130-131`).
- Refused when the command's pane is unknown, the job was not started from this pane, or it is not in
  `review` or finished (`server/job_finish.go:45-47`).
- Before anything closes, and again under the locks: the agent at rest, its last turn read, no open
  question about the job, nothing else in its tab or worktree, the worktree made by this job, clean,
  and pushed or merged (`server/job_finish.go:16-27`, `server/job_finish.go:48-61`).
- Other tabs of the worktree's workspace that are idle shells are refused with `finish_tabs_open`,
  naming each; they close only with `--close-tabs` listing exactly those keys
  (`server/job_finish_tabs.go:38-39`).
- `.env` files git ignores in the worktree block a remove unless the user confirms them in the PWA
  (`server/job_finish.go:53`, `server/job_finish_env.go:49-54`).
- The branch is deleted only when a merged pull request has its head
  (`server/job_finish.go:221`, `server/job_finish.go:699-702`). A job in `review` becomes `done`
  (`server/job_finish.go:775-776`).

### Removing and pruning

- `job remove` removes a finished job only; an unfinished one is refused with a hint to set it
  `abandoned` first (`server/cli_agents_jobs.go:970-1000`). The server enforces the same for the CLI;
  a browser may remove any job it read (`server/job_routes.go:266-277`, `server/job_store.go:613-615`).
- `jobs prune` removes every finished job, or with `--older-than 12h|7d|2w` only those not changed for
  that long; `--dry-run` lists them (`server/cli_agents_jobs.go:1017-1075`).
- Termote itself drops a finished job not changed for 30 days at the next write, and when the ledger
  holds 200 jobs and one is added, the oldest finished one makes room; with none finished, the add is
  refused `too_many_jobs` (`server/job_store.go:472-473`, `server/job_store.go:512-533`).

## States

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

States and which are finished: `server/job_store.go:66-73`. The CLI sets any state but `todo`
(`server/cli_agents_jobs.go:848-849`); finish moves `review` to `done` (`server/job_finish.go:775`).
Which transitions the server forbids, if any, is an open question.

## Permissions

| Role                              | May                                                                                                            | May not                                                                                                                                                 |
| --------------------------------- | -------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full PWA client                   | Add, change, remove any job it read (`server/job_routes.go:211`, `server/job_routes.go:266-277`)               | Finish a job (`server/job_finish.go:130-131`)                                                                                                           |
| View-only device                  | See each job's title, state, priority, order, workspace, branch, CI summary (`server/job_routes.go:1028-1047`) | See prompts and notes; open a job's details; write (`server/job_routes.go:211`, `server/job_routes.go:250`, `pwa/src/components/overview-jobs.tsx:203`) |
| CLI over the local socket         | Every command; change a job without `updated` (`server/job_routes.go:296-302`)                                 | Remove an unfinished job (`server/job_store.go:614`)                                                                                                    |
| Orchestrator pane that started it | `job finish` (`server/job_finish.go:45-46`)                                                                    | Finish another pane's job (`finish_not_mine`)                                                                                                           |

## Validation and messages

| Rule                              | Code                                                                                         |
| --------------------------------- | -------------------------------------------------------------------------------------------- |
| Ledger full / file full           | `too_many_jobs`, `jobs_full` (`server/job_store.go:80-83`)                                   |
| Changed elsewhere                 | `job_conflict` (`server/job_store.go:579-580`)                                               |
| Unfinished job removed by the CLI | `job_unfinished` (`server/job_store.go:82`)                                                  |
| Dependency loop / missing         | `job_cycle`, `job_after_missing` (`server/job_deps.go:24-25`)                                |
| Workspace or issue fixed          | `job_workspace_bound`, `job_issue_bound` (`server/job_deps.go:27`, `server/job_issue.go:48`) |
| Saved by a newer Termote          | `newer_format` (`server/job_store.go:77`)                                                    |
| Finish refusals                   | `finish_*`, `worktree_not_pushed` (`server/job_finish.go:45-67`)                             |
| Nothing to send / agent gone      | `ci_nothing_failed`, `job_no_agent` (`server/job_ci_send.go:39-41`)                          |

## Data touched

- `<stateDir>/jobs/jobs.json`, written under `jobs.lock`, format 1; a file from a newer Termote is read
  but never written (`server/job_store.go:21-37`).
- GitHub, read only, through the user's `gh` (`server/job_issue.go:21-27`, `server/job_ci.go:18-21`).
- The job's worktree, tabs and branch on finish, through the same backend calls as the PWA
  (`server/job_finish.go:16-27`).

## Known limits

- Jobs exist only on a native server: the CLI refuses in container mode
  (`server/cli_agents.go:152-155`), and a server that does not follow pull requests (a container)
  shows none (`server/job_routes.go:997-999`).
- `--mine` and `job finish` need the pane to be known for sure; not on psmux
  (`server/cli_agents_jobs.go:377-380`, `server/job_finish.go:45`).
- The ledger is the user's history: the skill removes finished jobs only when the user asks
  (`server/agent-guide.md:298-300`).

## Open questions

- Does the server refuse any state transition (for example `done` back to `active`), or may any
  client set any state? This spec found no transition check in the routes read. Who answers: Lam
  Ngoc Khuong.
- `agent-guide.md` says to "leave `done` to the user", but the CLI accepts `--state done`
  (`server/cli_agents_jobs.go:848-849`). Is the guidance alone the intended guard? Who answers: Lam
  Ngoc Khuong.
