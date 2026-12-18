---
title: "Job automation"
status: IN REVIEW
owner: Lam Ngoc Khuong
approver: Lam Ngoc Khuong
created: 2026-12-18
updated: 2026-12-18
---

# Job automation

Termote can start the agent of a job in the ledger on its own, with no orchestrator and no browser
open: the user approves how the job runs (its run), turns Automation on, and the server's dispatcher
starts approved jobs one at a time while the machine has room (`server/job_dispatch.go:15-38`). The
ledger itself is in [orchestrator-jobs.md](orchestrator-jobs.md), questions about a job in
[orchestrator-asks.md](orchestrator-asks.md), and the security rules in the Job dispatcher entry of
[the agents invariants](../security-invariants/agents.md).

## Where it is reached

| Entry point                                                                      | Who                         | Note                                                                            |
| -------------------------------------------------------------------------------- | --------------------------- | ------------------------------------------------------------------------------- |
| `termote agents job add\|set --kind --mode --worktree --base --setup [--no-run]` | Orchestrator agent, user    | Proposes a run (`server/cli_agents_job_run.go:10-35`)                           |
| `termote agents jobs --auto`                                                     | Same                        | Only the jobs with a run (`server/cli_agents_jobs.go:43`)                       |
| The job's detail in the Plan tab, section "Run on its own"                       | User, full client           | Approve, try again (`pwa/src/components/job-detail.tsx:325`)                    |
| Settings → Automation                                                            | User, this server's browser | On/off and the gate's thresholds (`pwa/src/components/settings-modal.tsx:2215`) |
| `POST /api/mux/jobs/{id}/run/approve\|retry`, `GET`/`PUT /api/mux/dispatch`      | The PWA                     | `server/job_routes.go:207-208`                                                  |

## Behaviour

### Proposing a run

A run names the agent's kind, its permission mode (empty is the kind's default), the worktree to make
(a branch and its base) and whether the workspace's worktree setup runs in it
(`server/job_run.go:30-51`). Anyone with the write role proposes or clears one, only while the job
waits for its first agent (`server/job_run.go:209-227`); a request never carries an approval
(`server/job_run.go:156-207`). The CLI merges the flags with the job's current run, and changing the
kind drops the mode (`server/cli_agents_job_run.go:35`).

### Approving

The PWA shows what an approval covers: agent and mode, worktree, the start of the prompt (the issue's
sentence first) with every line starting with `!` marked, and, for a mode that loosens the agent's
permissions, a warning that a worktree is no boundary (`pwa/src/components/job-run-section.tsx`).
Approve sends the digest the server gave (`server/job_run.go:238-265`), which covers the repository,
issue, prompt, kind, mode, worktree, setup and `postReview`; a change made meanwhile is refused with
`run_changed`, and any later change leaves the job unapproved (`server/job_run.go:365-467`). An
approval is refused while the job could not run on its own here (`server/job_run.go:337-364`): no
repository, a worktree bound to the job outside its run, a job of another Termote's orchestrator, an empty, too long or shell prompt, or a backend
that cannot start the kind unattended (`server/job_dispatch_gate.go:117-136`).

### The gate

Automation is off by default; its thresholds are 2 job agents working, CPU 70 %, memory 80 % and
plan limits 90 % (`server/job_dispatch_gate.go:32`). The gate reads the mean of the last 12 host
samples, at least 6 of them measured (`server/job_dispatch_gate.go:165-183`), the job agents working
(a start under way or an agent still waiting for its prompt counts as working; a Codex whose
rollout has not grown for 10 minutes counts as waiting,
`server/job_dispatch_gate.go:232-268`) and the highest plan limit use of the windows not reset since (`server/plan_limits.go:745`).
It stays closed when the machine cannot be measured, and says why it waits
(`server/job_dispatch_gate.go:202-231`).

### Starting

Every 15 seconds the dispatcher reads the panes, settles unfinished starts, sends prompts still due,
and, with the gate open and a minute since its last start, takes the first ready approved job in the
ledger's order (`server/job_dispatch.go:200-287`). The start runs beside the rounds. A start is a lease written before its first step
(`server/job_dispatch.go:333-362`): it makes the job's worktree (and runs its setup), opens a tab,
starts the agent without a prompt (`server/job_dispatch.go:465-518`, `server/agent_start.go:395`),
then gives the job its agent (`server/job_dispatch.go:407-433`). A trust or folder dialog is left to
the user. The prompt is typed once the agent is at rest, and only while the run is still approved
(`server/job_dispatch.go:860-908`). While a start is under way, `start --job` and changes to the job
are refused with `job_dispatching` (`server/job_deps.go:130-146`).

### Failures and retry

A failed start removes the tab and the worktree it made (`server/job_dispatch.go:694-786`). The tab
is closed only through its pane, by the tab's key, so a tab the user opened since is never closed.
When an agent runs in the pane (a slow start, a dialog), nothing is removed: the start waits for it.
A start the server's stop cut short, or whose process died or is older than 5 minutes, is settled at
the next round (`server/job_dispatch.go:787-821`). After 3 failures in a row the job waits for the
user's Try again, and a push says so (`server/job_dispatch.go:53`, `server/push_watch.go:217`).
Marking the job done, failed or abandoned ends a start waiting on a dialog; its tab and agent are left
to the user (`server/job_routes.go:379`).

### Resuming

When a job's agent is gone while an answer to one of its questions waits to be typed, the dispatcher
resumes the agent's session in a new tab of its worktree's workspace with the approved mode, only
for the agent it bound itself, of the run's kind (`server/job_dispatch.go:288-302`,
`server/job_dispatch.go:940-1010`). Where the kind or the backend cannot resume, the job goes back
to To do with a note and keeps its worktree, so it is not started again until the user decides
(`server/job_dispatch.go:1011-1028`).

## Permissions

| Action                     | Who                                                                                      |
| -------------------------- | ---------------------------------------------------------------------------------------- |
| Propose or clear a run     | Any client with the write role, the CLI, an orchestrator agent                           |
| Approve, try again         | A browser signed in to this server or a full paired device (`canGrant`); never a machine |
| Read Automation's settings | A full client of this server                                                             |
| Change them                | Same as approving                                                                        |

## Data touched

`jobs.json`: the job's `run` and the dispatcher's `dispatch` record (lease, failures, prompt still
to send) (`server/job_store.go`). `dispatch.json` in the jobs dir: Automation's settings
(`server/job_dispatch_gate.go:88-110`). Audit lines: `job_run_approve`, `job_run_retry`,
`dispatch_config`, `job_dispatched`, `agent_start ... by=dispatcher`, `job_prompt_sent`,
`job_resumed`, `job_dispatch_failed`, `job_back_to_todo`.

## Known limits

- Only a native server runs the dispatcher; in a container the Automation page is absent
  (`server/serve.go:751`).
- The alert webhook does not send the "could not start a job's agent" event; Web Push and the
  desktop app do.
- An approved agent runs with the user's rights: the approved mode is what limits it, not a sandbox.
- Codex counts as waiting after 10 quiet minutes, so a long silent step lets another job start.

## Open questions

- Should the alert webhook get its own switch for failed starts?
