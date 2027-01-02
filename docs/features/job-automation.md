---
title: "Job automation"
status: IN REVIEW
owner: Lam Ngoc Khuong
approver: Lam Ngoc Khuong
created: 2026-12-18
updated: 2026-12-24
---

# Job automation

Termote can start the agent of a job in the ledger on its own, with no orchestrator and no browser
open: the user approves how the job runs (its run), turns Automation on, and the server's dispatcher
starts approved jobs one at a time while the machine has room (`server/job_dispatch.go`). The ledger
itself is in [orchestrator-jobs.md](orchestrator-jobs.md), questions about a job in
[orchestrator-asks.md](orchestrator-asks.md), and the security rules in the Job dispatcher entry of
[the agents invariants](../security-invariants/agents.md).

## Where it is reached

| Entry point                                                                                                    | Who                       | Note                                                                                                                           |
| -------------------------------------------------------------------------------------------------------------- | ------------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| `termote agents job add\|set --kind --mode --worktree --base --setup --check --after-check [--no-run]`         | Orchestrator agent, user  | Proposes a run (`server/cli_agents_job_run.go#runFlags`)                                                                       |
| `termote agents jobs --auto`                                                                                   | Same                      | Only the jobs with a run (`server/cli_agents_jobs.go#jobsUsage`)                                                               |
| The job's detail in the Plan tab, section "Run on its own"                                                     | User, a signed-in browser | Approve, try again (`pwa/src/components/job-run-section.tsx`)                                                                  |
| Settings → Automation                                                                                          | User, a signed-in browser | On/off and the gate's thresholds (`pwa/src/components/dispatch-settings-section.tsx`)                                          |
| `termote agents start --job <id>` (`POST /api/mux/jobs/{id}/run/start`)                                        | The CLI on that computer  | Starts an approved job as approved, Automation off too (`server/job_run_start.go#agentAPI.handleRunStart`)                     |
| `termote agents automation off` (`POST /api/mux/dispatch/off`)                                                 | The CLI on that computer  | Turns Automation off; no command turns it on (`server/cli_agents_automation.go`)                                               |
| `POST /api/mux/jobs/{id}/run/approve\|retry`, `POST /api/mux/jobs/runs/approve`, `GET`/`PUT /api/mux/dispatch` | The PWA                   | `server/job_routes.go#agentAPI.registerJobRoutes`                                                                              |
| `termote agents schedule list [--json]`, `schedule propose <json\|->`                                          | Orchestrator agent, user  | Reads schedules, proposes one (`server/cli_agents_schedule.go#cli.agentsScheduleList`, `#cli.agentsSchedulePropose`)           |
| `termote agents trigger list [--json]`, `trigger propose <json\|->`                                            | Orchestrator agent, user  | Reads triggers, proposes one (`server/cli_agents_trigger.go#cli.agentsTriggerList`, `#cli.agentsTriggerPropose`)               |
| The overview's Plan, section Schedules                                                                         | User, full client         | Create, change, turn on/off, run or skip a missed run, apply a proposal                                                        |
| `/api/mux/schedules*`, `/api/mux/schedule-preview`, `/api/mux/schedule-proposals*`                             | The PWA, the CLI          | `server/schedule_routes.go#agentAPI.registerScheduleRoutes`                                                                    |
| The overview's Plan, section Pull request triggers                                                             | User, full client         | Create, change, turn on/off, remove, look at a proposed one; the pull requests that got a job                                  |
| `/api/mux/pr-trigger-proposals*`, `/api/mux/pr-trigger-authors`, `/api/mux/pr-trigger-matches`                 | The CLI, the PWA          | `server/pr_trigger_proposal.go#agentAPI.registerPRProposalRoutes`, `server/pr_trigger_match.go#agentAPI.registerPRMatchRoutes` |
| `/api/mux/pr-triggers*`                                                                                        | The PWA                   | `server/pr_trigger_routes.go#agentAPI.registerPRTriggerRoutes`                                                                 |

## Behaviour

### Proposing a run

A run names the agent's kind, its permission mode (empty is the kind's default), the worktree to
make (a branch and its base), whether the workspace's worktree setup runs in it, and whether the
repository's check commands run once the agent is done (only with a worktree)
(`server/job_run.go#jobRun`). Anyone with the write role proposes or clears one, only while the job
waits for its first agent (`server/job_run.go#applyRunInput`); a request never carries an approval
(`server/job_run.go#jobRunInput`). The CLI merges the flags with the job's current run, and changing
the kind drops the mode (`server/cli_agents_job_run.go#runFlags.body`).

### Approving

The PWA shows what an approval covers: agent and mode, worktree, the start of the prompt (the
issue's sentence first) with every line starting with `!` marked, those further down listed under it, and, for a mode that loosens the
agent's permissions, a warning that a worktree is no boundary
(`pwa/src/components/job-run-section.tsx`). The mode has the name the forms give it; one this version does not know shows
the server's id (`pwa/src/utils/agent-modes.ts#runModeText`). It says that approving also lets an orchestrator start the
job with `start --job`, and that such a mode's approval is good for one start. Approve sends the digest the server gave
(`server/job_run.go#runDigest`), which covers the repository, issue, prompt, kind, mode, worktree
and setup; a change made meanwhile is refused with `run_changed`, and any later change leaves the
job unapproved (`server/job_run.go#agentAPI.handleJobRun`, `#runApproved`).

A run without a worktree is approved for one folder, the one its workspace is in, which the PWA shows and
the approval names. However it is started, it starts there and nowhere else: a job moved to a workspace in
another folder, a linked worktree of the same repository included, waits for another approval, and another
workspace in the same folder keeps it (`server/job_run_folder.go#agentAPI.startGroup`, `#agentAPI.folderMoved`).
While the folder cannot be told (the workspace closed, its panes in different folders) nothing is approved or
started (`run_no_folder`), and the job says which of the two it is (`runView.waits`, below). A run of this kind approved by a Termote from before approvals named the folder has to
be approved again, and a schedule or trigger without a branch saved again; a job it made before and did not
start stays unapproved, and a schedule's holds up its next runs until the user ends or removes it.

An approval is refused
while the job could not run on its own here (`server/job_run.go#agentAPI.checkRunStartable`): no
repository, a worktree bound to the job outside its run, a job of another Termote's orchestrator, an
empty, too long or shell prompt, or a backend that cannot start the kind unattended
(`server/job_dispatch_gate.go#unattendedSupport`).

A run's prompt has no character its reader would not see (invisible, or changing how the text reads;
`server/pr_trigger_proposal.go#hidesText`), while emoji and scripts that need a joiner are ordinary text. Such a
prompt is refused (`run_prompt_hidden`) when the job is added, changed or imported, when a run is set on it
(`server/job_run.go#checkRunPrompt`) and when it is approved. A job without a run may have one. The PWA marks each
such character with its code wherever the prompt is shown, in the form while it is typed, and in the rest of what an approval covers
(`pwa/src/utils/unsafe-chars.ts#markHidden`, `#markHiddenLine`). A job approved before this rule is not started
and says why; its prompt is never changed for the user. One whose agent was still waiting for its prompt goes to
review. A schedule or trigger is not saved with such a prompt either; one saved before can be turned off as it is,
and saving the schedule with another prompt ends its job that could not start.

### The gate

Automation is off by default; its thresholds are 2 job agents working, CPU 70 %, memory 80 % and
plan limits 90 % (`server/job_dispatch_gate.go#defaultDispatchSettings`). The gate reads the mean of
the last 12 host samples, at least 6 of them measured (`server/job_dispatch_gate.go#average`), the
job agents working (a start under way or an agent still waiting for its prompt counts as working; a
Codex whose rollout has not grown for 10 minutes counts as waiting,
`server/job_dispatch_gate.go#agentAPI.jobsWorking`, `#agentAPI.codexQuiet`) and the highest plan
limit use of the windows not reset since (`server/plan_limits.go#planLimits.gateUse`). It stays
closed when the machine cannot be measured, and says why it waits
(`server/job_dispatch_gate.go#gateOf`).

### Starting

Every 15 seconds the dispatcher reads the panes, settles unfinished starts, sends prompts still due,
and, with the gate open and a minute since its last start, takes the first ready approved job in the
ledger's order (`server/job_dispatch.go#agentAPI.dispatchRound`, `#agentAPI.nextDispatch`). The
start runs beside the rounds. A start is a lease written before its first step
(`server/job_dispatch.go#jobStore.takeLease`): it makes the job's worktree (and runs its setup),
opens a tab in the workspace's folder without focusing it (`newTabIn`: a backend's `NewTaskTab`;
psmux a plain new tab; any tab is waited for until its pane shows that folder, and refused when it
still shows another at the end), starts the agent without a prompt
(`server/job_dispatch.go#agentAPI.dispatchSteps`, `#agentAPI.newTabIn`,
`server/agent_start.go#agentAPI.startAgentIn`), then gives the job its agent
(`server/job_dispatch.go#jobStore.bindDispatched`). A trust or folder dialog is left to the user;
closing it stops the job until the user's Try again (a new approval, in a mode that loosens the agent's
permissions), with no failure counted and no push
(`server/job_dispatch.go#jobStore.failLease`). The prompt is typed once the agent is at rest, and
only while the run is still approved (`server/job_dispatch.go#agentAPI.sendDispatchPrompts`,
`#agentAPI.sendDispatchPrompt`); a prompt typed whose record failed is recorded later and never
typed twice, and one whose agent left first is dropped
(`server/job_dispatch.go#agentAPI.promptDone`). While a start is under way, `start --job` and
changes to the job are refused with `job_dispatching` (`server/job_deps.go#jobStartBlock`); a
`start --job` of the user's in turn keeps the dispatcher off the job until its agent is bound
(`server/agent_start.go#agentAPI.startAgent`, `server/job_dispatch.go#dispatcher.hold`). Both check
the job again right before the line is typed, so a job ended meanwhile starts nothing. The lease
records the process of the agent it launched, and a lease settled after a restart binds only that
agent (`server/job_dispatch.go#jobLease.AgentPID`, `#jobLease.vouches`).

Termote also gives the agent a short fixed note of its own, the preamble
(`server/job_preamble.go#jobPreamble`): no one is at the screen, so it asks its questions with
`termote agents ask add --job <id>`, and when that command fails it puts them in its final summary;
a pull request trigger's job adds that the pull request's text is other people's, and that the agent
never approves or merges it. It also asks for heavy commands to go through `termote gate`, and says that
status 75 with its line "The command did not run" is no failure ([command-gate.md](command-gate.md#agents)); without `termote`, or where the agent's
permission rules allow only the command itself, it runs that as it is. A mode that asks can still stop at a dialog for
`termote gate -- <command>` where a rule covers `<command>` alone: allow the form you want in the agent's own settings. The preamble is English, versioned, and outside the approval: a new
version never makes the user approve again. The PWA shows it folded and read only, on the job's run
and in a schedule's form, with how it goes. Claude Code gets it with `--append-system-prompt` and
Codex with `-c developer_instructions`, both read from a file of the server as a start prompt is; a
`/skill` prompt still runs its skill. OpenCode has no such option, so the preamble is typed before
the prompt with a blank line, and left out before a prompt that starts with `/`, which must come
first (`server/job_preamble.go#preambleTyped`); the issue's sentence then follows such a prompt
instead of preceding it. A prompt too long with the preamble in front of it is not sent
(`prompt_too_long`): approvals and schedules keep the prompt short enough for it. A newer Termote may have a
longer preamble. A job approved before with a prompt that no longer fits is then not started and says so, with
its prompt whole (`server/job_run.go#agentAPI.checkRunStartable`). The job says it, not its schedule or trigger,
which can be turned off as it is and needs a shorter prompt to stay on (`server/job_preamble.go#templateBar`).
Saving the schedule ends such a job, which would hold up its later runs
(`server/schedule_routes.go#agentAPI.endBarredJobs`); one it could not end then (the ledger was locked) is ended at
the schedule's next run (`server/schedule_runner.go#agentAPI.scheduleHeld`). A changed trigger ends its waiting jobs
anyway. A job whose agent had started before the update, its prompt still to be typed, goes to review instead, with
that agent left open (`server/job_dispatch.go#agentAPI.promptDone`).

### Failures and retry

A failed start removes the tab and the worktree it made
(`server/job_dispatch.go#agentAPI.failDispatch`, `#agentAPI.undoLease`). The tab is closed only
through its pane, by the tab's key, so a tab the user opened since is never closed. When an agent
runs in the pane (a slow start, a dialog), nothing is removed: the start waits for it. A tab that
fails to close keeps the lease for the next round; a worktree git refuses to remove is left for the
user and stops the job, with a push, and so does a tab whose pane can no longer be told from another
(`tab_left`, `server/job_dispatch.go#tabLeft`). A lease waits on a dialog only once the agent was
seen blocked; one waiting on its session, or on a failed write, is never read as a closed dialog.
Ending a job waits for a start already past its last check to type its line
(`server/job_routes.go#agentAPI.handleJob`). A start the server's stop cut short, or whose process
died or is older than 5 minutes, is settled at the next round
(`server/job_dispatch.go#agentAPI.settleLeases`).

The ledger keeps why the last start or resume failed as a code (`dispatch.error`). A start that got no pane
says which way: `run_no_folder` (the workspace's panes are in different folders), `tab_open_failed`,
`pane_other_folder` or `pane_not_shown` (`server/job_run_folder.go#errRunNoFolder`, `server/job_failure.go#tabOpenFailed`); an older Termote kept them all
as `tab`. When a tab or a worktree was left (`tab_left`, `worktree_left`), `dispatch.cause` keeps the code of
what failed before that (`server/job_dispatch.go#jobDispatch.Cause`). While the panes cannot be read to undo a
failed start, its lease keeps that code for the round that does (`server/job_failure.go#jobStore.keepLeaseCode`). Each code has a sentence with the reason
and what to do about it, in the PWA (`pwa/src/utils/job-failure.ts#failureText`) and in `job show`,
`wait --job` and `start --job` (`server/job_failure.go#startFailureText`); a code a version does not know is
shown as it is. What the system, git or the backend said is in the server's log only. While the job still
waits to start, its card in the Plan and its pull request's row in a trigger show **Start failed** with the
reason (`pwa/src/components/job-start-failed.tsx#JobStartFailed`, `server/job_failure.go#job.startFailed`); a
view-only device does not get it.

An approved job that no round picks because of its workspace or its folder says so, though nothing failed:
`runView.waits` holds the code (`server/job_start_wait.go#agentAPI.startWait`). `run_no_workspace`: no workspace of
its repository is open; `checkout_closed`: a schedule's or trigger's job without a branch, with only other worktrees
of the repository open; `workspace_elsewhere`: its workspace is open but has left the repository;
`run_no_folder`: the workspace's panes are in different folders; `folder_moved`: they are in another folder than the
one approved. The job's card shows **Cannot start yet** with the reason and what to do
(`pwa/src/components/job-start-failed.tsx#JobNotStarted`), in place of an older failure but never of a start
given up; the run section and `job show` say it instead of that Termote starts the job, and `wait --job` gives it
as why the job has no agent. A folder the server has not read yet is not said to be closed or elsewhere. A job not
approved yet waits for the user, and has a reason of this kind only when its folder cannot be told, which keeps it
from being approved.

After 3 failures in a row the job waits for the
user's Try again, and a push and the alert webhook say so
(`server/job_dispatch.go#dispatchMaxFails`,
`server/push_watch.go#pushWatcher.notifyJobDispatchFailed`,
`server/alert_webhook.go#webhookEvents.wants`). Marking the job done, failed or abandoned ends a
start waiting on a dialog; its tab and agent are left to the user
(`server/job_routes.go#agentAPI.handleJob`).

### Starting an approved job from the CLI

`termote agents start --job <id>` of a job whose run is approved starts it exactly as approved: its
workspace, prompt, agent, mode (bypass included), worktree and setup, with Automation off too and
without waiting for the gate (`server/job_run_start.go#agentAPI.startRun`). The command sends no mode;
what else it names (`--workspace`, `--kind`, `--mode`, `--worktree`, `--base`, a prompt) is compared with
the run, and any difference refuses the start with `run_mismatch`; the workspace is compared again once
the job is taken, before anything opens. Leave `--mode` out for a mode that loosens the agent's
permissions: the CLI refuses to name one, `--mode bypass` too, even when it is the approved one
(`server/cli_agents.go#cliStartMode`). A job changed since its approval,
or a bypass one never approved, starts nothing: the command says it waits for the user in the PWA
(`server/cli_agents_start_run.go#cli.approvedStart`). A run in another mode that was never approved is
not waited for: the command then needs `--workspace` and `--kind`, and starts the job as one without a
run, never in the run's mode. A start as approved is followed: the command prints the mode and the
pane, and exits 3 when the agent waits on a dialog (`#cli.startAsApproved`).

An approval of a mode that loosens the agent's permissions is good for one start, by Automation or by
this command, also when both ask at once (`server/job_run_start.go#jobStore.spendRun`). It is
used right before the agent's line is typed: a start that fails before that leaves it as it was. Once
the line may have been typed nothing gives it back, whether or not an agent was seen: the job stops and the
user approves it again (`server/job_dispatch.go#jobStore.failLease`). A schedule's or a trigger's job
in such a mode has one start only; in another mode an approval is not used up.
An agent started this way is not resumed when it is gone.

### Resuming

When a job's agent is gone while an answer to one of its questions waits to be typed, the dispatcher
resumes the agent's session in a new tab of its worktree's workspace (the job's workspace, in the
folder approved, for a run without a worktree) with the approved mode, only for the agent it
bound itself, of the run's kind (`server/job_dispatch.go#agentAPI.needsResume`,
`#agentAPI.resumeJob`, `#agentAPI.resumeSteps`). Where the kind or the backend cannot resume, the
job goes back to To do with a note and keeps its worktree, so it is not started again until the user
decides (`server/job_dispatch.go#agentAPI.jobBackToTodo`).

### Checking the work

A run with `check` has Termote judge the agent's work before the user sees it
(`server/job_check.go#agentAPI.checkRound`). The commands are the repository's own, kept beside its
[worktree setup](worktrees.md); the switch and the commands are in the job's "Run on its own", and an
approval names the commands the page showed (`checkSum`): once they change, a job still to do loses its
approval and the user is told (`server/job_check.go#agentAPI.endCheckApprovals`).

The preamble then asks the agent to commit its work and end its last message with the line
`TERMOTE-JOB: done`, or `TERMOTE-JOB: stopped` when it cannot go further
(`server/job_preamble.go#unattendedCheckText`). The mark counts only as the last line of the agent's
newest message (`server/job_check.go#transcriptMark`), and only once the agent was at rest, with nothing
in the background, in two rounds in a row. Termote then reads the worktree
(`server/job_check_git.go#agentAPI.checkTree`): on the branch the job started, with a commit since then,
and with nothing uncommitted but what the setup put there and what earlier checks left. The commands run
there, once the check has a slot, one check at a time on the server, and the job moves to review as passed when all exit 0, the
commit is still the same and its tracked files are as committed (`server/job_check.go#agentAPI.runCheck`).
When the agent went on meanwhile, that run counts for nothing and its next turn is judged.

A check takes one of the slots of [`termote gate`](command-gate.md), so checks and the commands run by hand
never use more together than the user allows (`server/job_check_slot.go#checkGate.wait`). Only where the gate's
state directory cannot be used does the check run without a slot, not limited, which its log and the server's say. It waits for a slot
only, whatever the machine's load or free disk space. The wait is not part of the check's timeout. The job
says that its check waits, and since when. When the slot comes, Termote looks again: Automation still on, the
same commit, the approval in force, the agent still there and at rest, with nothing in the background. The part of this look that keeps Automation from being
turned off reads for 10 seconds at most; writing the job to the ledger comes on top, as for every start. If all of that holds, the commands begin in the
same step (`server/job_check.go#agentAPI.beginCheck`). A wait ends without a command run, and with nothing
spent, when:

- Automation is turned off (also when it is on again by then), the work or the approval changed, the agent is gone or has something in the background, or
  the server stopped: the turn is judged again.
- The job has a question open for the user, asked during that look too: the turn is judged once it is answered.
- The job's setup runs again, or the user moves the job out of active: neither is held up by a check that only
  waits. A check that only waits is recorded as a running one, so an older Termote started meanwhile takes it for a run lost with the server: it counts
  as one of the 5, though no command ran, and untracked files added meanwhile, the user's own too, then count as made by the check.
- An hour went by without a free slot: the job goes to review with `check_no_room` and the user is told. The
  agent gets no message.

Otherwise Termote types one of three fixed messages to the agent: it did not say whether it is done, its
work is not committed, or the commands did not pass (`server/job_check.go#checkNudgeText`). No output of
the commands is in it. After 3 messages the job goes to review as failed. An agent that stopped
without the mark may have reached a usage limit, so it is told after 2, 15 and 60 minutes; no message
goes out while the plan limits are over Automation's threshold, nor within 10 minutes of somebody typing
in the pane. A message that cannot be typed (a draft in the box) spends none of the 3; after 5 tries the
job goes to review.

A turn the user stopped in the terminal is left to them, and its job goes to review 10 minutes later.

An agent gone before it is done is resumed once, as under Resuming, and told to go on; gone again,
closed in Termote, not resumable, resumed by hand in another pane, or told 3 times already, its job goes
to review. A job with no news for 6 hours is told to
the user once (`server/job_check.go#agentAPI.checkStall`). A run lost with the server is run again, up
to 5 times (`server/job_check.go#agentAPI.lostCheck`). A change to the job's state, prompt or agent by
anyone drops the result, and the same turn is never judged twice (`server/job_check.go#job.dropCheck`).
Meanwhile `wait --job` and `wait --mine` report no ended turn of it, and `job finish` is refused, as for every active job, also while the check only waits for its slot. To finish
the job then, the user moves it to review first, which ends the wait. Once the commands run, that move would stop
them: wait for them instead. A finish reads the job again right before the worktree's teardown commands start, and one
changed meanwhile is left alone with `job_conflict` (`server/job_finish.go#agentAPI.finishStill`). A check that did not pass, or stopped, has a push of its own (`job_check`); a pass is
the usual one for a review.

### Chains: going on once a check passed

By default a job that waits on others (`after`) starts once they are all `done`, from its own base. With
**Run right after the job before passes its check** (`afterCheck`, only with a worktree and a job it waits
on), it starts from their work as soon as that passed (`server/job_chain.go#autoWaits`):

- A job it waits on counts when it is in review or done with a passed check. Done without one counts only
  when the user set it in the PWA, with **Let the next jobs go on**: the server then keeps the commit of its
  branch, and refuses (`chain_head_unread`) when the worktree is gone, on another branch or has
  something left to commit (`server/job_chain.go#agentAPI.clearedFor`). For a pass whose worktree is gone it keeps the commit
  that passed; when an older Termote kept no repository with it, only if the commit is in the one repository of the jobs waiting
  on it, else it refuses (`chain_head_unknown`). `job set --state done`, which any agent runs, does not
  count. A job without a worktree has no commit to keep: the next one starts from its own base and may lack work
  not merged there, which the dialog says before the user confirms.
- A pass counts only for the work it was about (`server/job_chain_now.go#agentAPI.passNow`). It is looked at again at each
  start, by Automation or `start --job`:
  - Its agent went on (resumed, asked for more, an answer typed in): the pass is over. A resume takes it back in the
    ledger (`server/job_check.go#jobCheck.again`), and while Automation is on a job in review whose agent goes on by itself is
    active again, for the check to judge its next turn (`server/job_chain_now.go#agentAPI.checkAgain`). The rounds and resumes spent stay spent.
  - Its worktree is there but on another commit or branch, or has something left to commit: the next job waits
    (`changed`) for another check, or for **Let the next jobs go on**, which then keeps the commit the branch is at now.
  - Its worktree was cleaned up: the commit that passed counts.
  - Its agent or worktree cannot be read: the next job waits (`unread`), and the dialog says that Termote cannot tell
    whether the check still counts.
- At most one of them may still be in review: one worktree starts from one branch that is not merged.
- The base is the commit that passed. For jobs that are done, it is the run's own base when that holds
  their work already, else the one commit that holds all of it, merged work included; with none, the job waits until the user
  merges (`server/job_chain.go#agentAPI.chainBase`). After a squash merge no commit ever does: the user turns `afterCheck` off.
  A job in another repository only has to be found good; its commit is not used (`server/job_chain.go#chainFrom`); the repository is the one kept with that commit. For a pass an older Termote kept
  without it, the worktree tells, else the commit being in the next job's repository; with neither, the next job waits for the
  user (`repo`, `server/job_chain_now.go#agentAPI.workNow`), never guessing from the workspace. The base is written in the lease, so what happens to the branch before
  later changes nothing, and the job's details name the commit and the job it came from.
- The branch has to be new, and the worktree has to start at that commit. Otherwise the start stops at once,
  with a push: `chain_base_missing`, `chain_branch_exists`, `chain_base_other`
  (`server/job_chain.go#agentAPI.chainStart`, `#chainStarted`). A start that fails later also deletes the branch it made, so the next
  try can make it again (`server/job_chain.go#agentAPI.dropChainBranch`).

The PWA approves a chain in one go: the sheet, opened from a job's details or from the dependency graph, lists every
unfinished job of it with all that a single approval shows, in the order they run (`pwa/src/utils/jobs.ts#chainOf`,
`pwa/src/components/job-chain-approve-sheet.tsx#JobChainApproveSheet`). Its switch, off at first, turns on the check and
`afterCheck` of the jobs that can take them, and the jobs are read again before anything is approved. When the chain changes in any other way
while the sheet is open, the button stays off until the user says they read it again. Above the button it names each job that
cannot be approved yet, and why (`pwa/src/utils/jobs.ts#runApproveBlock`). One request then
approves up to 20, all or none (`server/job_chain.go#agentAPI.handleRunsApprove`). Each job
keeps its own approval, which also names the jobs it waits on: when that list changes, the
approval ends and the user is told once (`server/job_chain.go#jobStore.tidyChains`). A job waited on that is not checked
keeps the approval from being given (`chain_no_check`). When the user removes a job whose work was found good, the job after keeps its commit
(`afterHeads`, shown before the approval and covered by it) until the jobs it waits on are changed while it is still to do; when its pass does not count any more, the approval ends instead (`server/job_chain_now.go#agentAPI.vouchWork`). The card then says that it changed since it was approved (`runView.changed`). The list tells what such a job waits for apart, as `autoWaits`; what only git or the agent tells of it is found each round, Automation off too (`server/job_chain_now.go#agentAPI.chainRound`).

`start --job` goes by the same rule, not by whether the jobs before are `done`, and from the same commit
(`server/job_run_start.go#agentAPI.runStartRefusal`, `server/job_chain.go#agentAPI.chainLease`): it is refused with
`job_waits`, `chain_unmerged` when no one commit holds the work of them all, or `chain_work_changed`, `chain_work_unread` and
`chain_repo_unknown` when a pass does not count now. Such a job never starts as
one without a run, not with `--machine` either: that start would know no commit
(`server/job_run_start.go#agentAPI.cliRunStart`, `#agentAPI.checkCLIJobStart`). `jobs --ready` lists it by this rule
too, with what the last round found (`server/job_chain_now.go#agentAPI.startBlock`). An
approval of the whole chain is one for each job: in a mode that loosens, each is used by its own job's
one start.

When the branch before is squash-merged, the job after keeps its old base: Termote rebases nothing.

## Schedules

A schedule adds a job to the ledger on a cron expression, and the dispatcher starts it like any
approved job (`server/schedule_runner.go`). It keeps a title, a five-field cron expression, an IANA
time zone, its repository (the main checkout, read by the server from the workspace the user picked), the prompt, the run (kind, mode, worktree branch and base, setup), how
many of its jobs to keep (5) and whether it is on (`server/schedule_store.go#schedule`).

### Cron expressions

Five fields, minute, hour, day of month, month and day of week, each `*`, a number, a range, a step
or a list; months and days by their three-letter names, Sunday as 0 or 7; both days restricted means
either one; `@hourly`, `@daily`, `@weekly`, `@monthly` and `@yearly`
(`server/cron_expr.go#cronExpr`, `#parseCron`). Times are wall-clock times of the schedule's zone.
On the day daylight saving starts, a time the clock skips runs right after the jump, as cron does:
02:30 in New York runs at 03:00 daylight time, never before the time set. The skipped times of that
day all fall on that one instant, so they run once together, with a run due at 03:00 itself:
`*/15 2 * * *` runs once at 03:00, not four times. On the day it ends, a time the clock passes twice
runs once (`server/cron_expr.go`, `cronWallTime`). The form previews the next five runs
(`GET /api/mux/schedule-preview`, `server/schedule_routes.go#agentAPI.handleSchedulePreview`).

### Making and approving

Saving a schedule in the PWA approves it: only a browser signed in to this server, or to a
Termote that reaches it as a machine, does
(`server/schedule_routes.go#userOnly`, `#agentAPI.handleSchedules`). The approval names a digest of
the rule `schedule-v1`, the title and the job it makes (`server/job_run.go#templateDigest`), so a
change to its title, prompt, repository or run leaves its waiting jobs unapproved (a new time or
time zone does not), and the dispatcher derives each job again from the schedule as it is before it
starts it (`server/job_run.go#derivedApproved`, `#deriveJob`). Each run's job is titled
`<title> <yyyy-mm-dd hh:mm>` in the schedule's zone; the prompt is the schedule's. Only a schedule
with a worktree branch makes a worktree, on branch `<branch>-<yyyymmdd-hhmm>`; one without works in
the repository's main checkout, which the form names. An agent proposes one with `termote agents schedule propose`; the proposal
waits 7 days in the Plan, where the user edits and saves it, or dismisses it
(`server/schedule_proposal.go#agentAPI.handleScheduleProposals`). With `--machine <m>` and that machine's
`--workspace`, the proposal waits in that machine's Plan, marked as another Termote's; the same proposal
sent again while the first waits adds none. A proposal whose prompt has characters its reader would not see
(invisible, or changing how the text reads) is refused (`server/pr_trigger_proposal.go#hidesText`), and the form
marks any in the prompt it holds, as a trigger's form does (`pwa/src/utils/unsafe-chars.ts#markHidden`).

The switch on a schedule's or a trigger's row turns it on or off at once while it is approved as it is. When it is
not (after an update that changed what an approval covers, say), the switch opens the form instead: saving there
approves it and turns it on or off as asked, and closing the form changes nothing
(`pwa/src/components/overview-schedules.tsx#OverviewSchedules`,
`pwa/src/components/overview-pr-triggers.tsx#OverviewPRTriggers`).

The form gives a new schedule or trigger its id, kept for every try. When a save gets no answer (a slow
link to a machine), the PWA reads the list again before it says anything: the entry is there, or it is not
known and saving again makes no second one (`pwa/src/utils/settled-save.ts#settleSave`).

### Runs

Every 30 seconds the loop compares the wall clock with each schedule's next run after its last one
(`server/schedule_runner.go#agentAPI.scheduleRound`):

- A run due no more than 2 minutes ago is recorded first (`pendingFire`, with the job's id), then
  its job is made, then the run is recorded as the last one; a server that stopped in between makes
  that same job when it starts again, never a second one
  (`server/schedule_runner.go#agentAPI.completeFire`, `#agentAPI.completeFireLocked`,
  `server/job_run.go#jobStore.createDerived`).
- It runs in a workspace open on the schedule's repository, the main checkout's first
  (`server/job_run_folder.go#openRunGroup`); a schedule without a branch only in the main checkout's. With none open it waits within the 2 minutes, then
  the run is missed as `repo_closed`; it never runs in another repository. A run recorded before a
  restart waits the same 2 minutes after the server starts, while the workspaces' repositories are
  looked up.
- A run due while a job of the schedule is still to do or under way is skipped; one in review does
  not count. The first skip in a row is pushed, every one is audited
  (`server/schedule_runner.go#scheduleBusy`, `#agentAPI.skipRun`). One held up only by a job that can
  never start, which the locked ledger did not let end, waits within the 2 minutes, then it is missed as
  `failed` (`server/schedule_runner.go#agentAPI.scheduleHeld`).
- A run found later than 2 minutes (the machine slept, the server was off) makes no job: it is
  recorded as missed (so are the runs before one still on time, which runs), folded with the missed
  runs before it (their count, the latest time), pushed and sent to the alert webhook without the
  prompt (`server/schedule_runner.go#agentAPI.missRuns`, `#foldMissed`). The Plan shows a banner
  with Run now and Skip; Run now makes one job for the latest missed run
  (`server/schedule_routes.go#agentAPI.handleScheduleMissed`). Both name the missed run the banner
  showed: one folded with a newer miss meanwhile is refused, and the Plan reads it again.
- A schedule turned off makes nothing; turned on again, or given another time, it owes no run from before.
  It can be turned off or changed while its repository is closed: a form that names no workspace keeps
  its repository.

The Plan lists each schedule's jobs and points out the finished ones past the newest Keep, for the
user to clean up: open the job, then remove its worktree from the workspace's worktrees in the PWA
(the dispatcher started it, so `job finish --remove-worktree` from an agent's pane refuses it);
nothing is removed on its own (`server/schedule_routes.go#scheduleView`).

## Pull request triggers

A trigger is an event source that makes jobs from a template, as a schedule makes them from a cron
expression: it watches the open pull requests of one repository, and for each new one opened by an
author it names into its base branch it adds a job from its template; when the author pushes again,
it adds another round (`server/pr_trigger.go`). The dispatcher starts the job like any approved job;
the trigger never starts an agent itself, and Termote posts nothing on the pull request.

### Making one

The trigger keeps a title, its repository (read from the workspace the user picked, as a
schedule's), the authors, the reviewers if any, the base branch, whether drafts count (off), whether a new head makes
another round (on), how long the head must stay quiet before that (10 minutes), how many rounds at
most (5), and the template: the prompt and the run, as a schedule's (the agent's kind and mode, a
worktree branch and whether it runs the workspace's setup) (`server/pr_trigger_store.go#prTrigger`,
`#prTriggerInput.Run`). The mode is never `bypass`, nor OpenCode's `auto`, which approves whatever
its config does not deny: the agent reads other people's text
(`server/pr_trigger_store.go#checkPRTriggerInput`, checked again at each start,
`server/job_run.go#agentAPI.checkRunStartable`). The setup is off unless the form asks for it, since
it may copy secrets such as a `.env` file where the agent reads that text. The base is required; the
form offers the GitHub repository's default branch, read with gh
(`GET /api/mux/pr-triggers/default-base`,
`server/pr_trigger_routes.go#agentAPI.handlePRTriggersDefaultBase`); a worktree's base, when given,
must be the trigger's. Authors are typed as GitHub logins; the server reads each one's numeric id
when the trigger is saved and matches pull requests by that id only, so a login someone else takes
later never matches (`server/pr_trigger_routes.go#agentAPI.resolveAuthors`). A bot counts only when
named. Saving approves the trigger, as a schedule
(`server/pr_trigger_routes.go#agentAPI.handlePRTriggers`); removing an author leaves that author's
jobs still to do unapproved (`server/pr_trigger_store.go#prTriggerTemplates.runParamsOK`). Changing
the base forgets the pull requests read so far, and only those opened after the change count. The
form warns, whatever the mode, that the agent reads the pull request and its comments, which people
outside the team can write; that it runs the author's code when what it runs checks out the pull
request or runs a test or a build; that the setup may copy secrets; and to name only authors the
user trusts.

### Reviewers

A trigger may name reviewers too, as GitHub logins kept by their numeric ids like the authors
(`server/pr_trigger_store.go#prTrigger`). With none, who is asked to review does not matter. With some, a pull
request makes its first round only while at least one of them is asked to review it; one asked after the pull
request was opened counts at the next read. Only people asked directly count, never a team they are in, and the
form says so. A read lists the 100 newest open pull requests, so in a repository with more of them an older one
asked late is not seen. The ids come with the list the loop reads already (`requested_reviewers`,
`server/pr_trigger_gh.go#ghRepoPRsJq`), so a read costs no more gh calls.

GitHub takes a reviewer out of that list once their review is in. Termote therefore remembers everyone asked on a
pull request it made a round for, at the first round and at each read since, and never asks again for the further
rounds, which follow `rereview` and the maximum as without reviewers (`server/pr_trigger.go#decidePRRounds`).

Changing the reviewers follows the rules of the authors: saving approves the trigger again, and pull requests
opened since it was made can get a job. A pull request that never asked any of the reviewers now named gets no
further round, and its job still to do is ended once its pull requests were read again; until that read the job
waits unapproved (`server/pr_trigger_store.go#prTrigger.unreadReviewers`). A job ended that way never ran: once one of
the reviewers is asked, the pull request gets a new one, with no new commit needed. Who was asked is remembered on a
trigger without reviewers too, so one given its first reviewers goes on with the pull requests that asked them before,
their review in or not; requests from before this version are known only while GitHub still lists them.

The reviewers are saved only as the accounts the form showed, for a trigger the user writes too, and at a path of
their own (`POST /api/mux/pr-triggers/{id}/reviewers`, `server/pr_trigger_routes.go#agentAPI.handlePRTriggerReviewers`).
A Termote from before them does not have that path, so it refuses the trigger rather than keep it without its
condition; the form then says to update it. An agent's proposal with reviewers goes to
`POST /api/mux/pr-trigger-proposals/reviewers` for the same reason, and the CLI says which Termote to update
(`server/cli_agents_trigger.go#cli.proposeTrigger`). A page from before reviewers keeps the ones a trigger has when
it changes it, and cannot save a proposal that names some.

### Draft triggers: an agent proposes one

An agent cannot save a trigger, but it can propose one with `termote agents trigger propose`, on this server
or on a machine (`--machine`, with a workspace of that machine)
(`server/cli_agents_trigger.go#cli.agentsTriggerPropose`). The server checks it at once as a save would, and
that its base is a branch of the GitHub repository: the remote-tracking branch in the main checkout, else one
read with gh (`server/pr_trigger_proposal.go#agentAPI.handlePRProposals`, `#ciPoller.baseExists`). A proposal is
no trigger: it is kept in its own file and neither the loop nor the dispatcher reads it
(`server/pr_trigger_proposal_store.go#prProposalStore`). At most 10 wait, 7 days each; an eleventh is refused,
and the same one proposed again keeps the first (`server/pr_trigger_proposal_store.go#prProposalStore.add`).

The Plan lists them above the triggers as draft triggers, with where each came from: the pane, another
Termote, or a shell outside Termote (`pwa/src/components/overview-pr-triggers.tsx#OverviewPRTriggers`). **Review**
opens the trigger's form filled in, to change and save; **Dismiss** removes the proposal. The agent gave only
logins, so the form reads the GitHub account each one names and shows it, and saves only once every login has
one (`pwa/src/components/pr-trigger-edit-sheet.tsx#PRTriggerEditSheet`,
`server/pr_trigger_match.go#agentAPI.handlePRAuthors`). The save names those accounts, each with its GitHub host; the server reads them
again and refuses when one is another by then (`pr_author_changed`,
`server/pr_trigger_match.go#accountsAsShown`). Saving makes the trigger, under the proposal's id, and approves it.

### Checking the conditions

**See matching pull requests**, on a draft and in the form of any trigger, reads the open pull requests once
with gh and lists those the conditions take: the authors by account, a reviewer asked now when the trigger names some, the base, drafts or not
(`server/pr_trigger_match.go#agentAPI.handlePRMatches`, `pwa/src/components/pr-trigger-matches.tsx#PRTriggerMatches`).
It only checks the conditions: it makes no job, and a new trigger takes only pull requests opened after it is saved. One already saved takes those opened since it was made, last turned on, or given another base or repository, so adding an author, changing the reviewers or taking drafts can add jobs for pull requests already open: the note under the list says so.
These reads and the accounts' take at most 200 gh calls an hour (`server/pr_trigger_match.go#prLooksPerHour`).

### Prompt variables

The prompt may name the pull request's values, filled in by the server for each job
(`server/pr_trigger_vars.go#fillPRPrompt`):

| Variable   | Value                                         |
| ---------- | --------------------------------------------- |
| `{pr}`     | its number                                    |
| `{head}`   | its head commit, 40 hex                       |
| `{head7}`  | the same, its first 7                         |
| `{repo}`   | its repository, `owner/name`                  |
| `{base}`   | the branch it goes into (the trigger's base)  |
| `{author}` | its author's login                            |
| `{round}`  | the round: 1, then 2 and on after new commits |
| `{url}`    | `https://<host>/<owner>/<name>/pull/<n>`      |

`{{` and `}}` write a brace. A name the list does not have, or a lone brace, is refused when the
trigger is saved (`pr_trigger_placeholder`, `server/pr_trigger_vars.go#checkPRPrompt`), and the form
says so as it is typed. The prompt filled with the longest value of each variable must still fit
with the preamble (`prompt_too_long`). Every value comes from the pull request's numbers, commit,
base and author only, never its title, description or a comment, and is checked before its round is
recorded (`prRunValuesOK`, `server/pr_trigger_vars.go#prRunValuesOK`): a pull request with a value
that does not check (a login, a branch name or a commit of an unexpected form) makes no job and is
logged once. Each job is titled `<title> · PR #<n>`, `<title> · PR #<n> (round k)` after the first,
and its worktree branch, when the template names one, ends in `-pr<n>-r<round>-<job6>` (the first 6
characters of the job's id), so a pull request opened again or two triggers of one branch never make
the same name (`server/pr_trigger_vars.go#prJobTitle`, `#prBranchSuffix`).

### Rounds

Every 30 seconds the loop reads, for each trigger whose turn came, the repository's open pull
requests through `gh api` (every 2 minutes, longer with many triggers, so their regular reads aim at
half of gh's hourly budget, `server/pr_trigger.go#prPollInterval`; a save has only that trigger read
once sooner, and gh's own budget still bounds every read). It keeps only numbers, commits, the base
branch, the draft flag, the author's id and login and the ids of the people asked to review (`server/pr_trigger_gh.go#ghRepoPRsJq`). A pull
request opened after the trigger was saved by one of its authors into its base, and asked of one of its
reviewers when it names some, makes a job, the `opened` event; one into another base is left out, logged once
(`server/pr_trigger.go#decidePRRounds`). The round is marked made only once its job follows the pull
request (`server/pr_trigger.go#agentAPI.makePRJobs`). Its head moved since its last round makes the
`head` event, round k, once the head was quiet for the trigger's minutes, the round before is over
(its job in review or finished, or its agent at rest: gone, or idle with nothing left in the
background), and fewer than the maximum rounds ran. A job waits for a workspace open on the
repository; a server stopped in between makes the same job when it starts again.

A job still waiting to start that the trigger no longer approves (the trigger changed or turned off,
its pull request closed) is ended, `abandoned`, and its round is over: the next head makes the next
round (`server/pr_trigger.go#agentAPI.endStalePRRounds`). A pull request turned back to a draft,
with drafts left out, holds its waiting job instead, while the rest of its approval holds:
unapproved while it is a draft, it starts once the pull request is ready
(`server/pr_trigger.go#agentAPI.prRoundHeld`). A pull request moved to another base ends its waiting
job the same way. One ready again at another head than its waiting job's (pushed while a draft) ends
that job instead, and the new head makes the next round once quiet, even with further rounds turned
off. A round whose job was not made yet (no workspace open) when the head moves is never made at the
old head: once quiet, the new head makes that same round with a new job. A pull request no longer
open is forgotten; when the list is cut at 100, only those newer than its oldest are known closed,
and at most 200 are kept (`server/pr_trigger.go#prForgetClosed`).

### Where it runs

As a schedule's job: in a tab of the workspace, or in a worktree of its own when the template names
a branch. That worktree is made from the trigger's base, fetched first: the dispatcher fetches
`+refs/heads/<base>:refs/remotes/<remote>/<base>` from `https://<host>/<owner>/<name>.git` with gh's
credential only (no tags, no submodules, no `FETCH_HEAD`), into the remote the server reads the
repository's GitHub repository from (`upstream`, then `origin`, then the only one), and makes the
worktree from `refs/remotes/<remote>/<base>`, its branch left with no upstream, whatever happened to
the start (git made the branch and failed its checkout, the workspace did not open, the server
stopped midway), so a plain `git push` or `git pull` never goes to the base
(`server/base_fetch.go#baseFetcher.fetch`, `#agentAPI.fetchTriggerBase`,
`server/job_dispatch.go#agentAPI.dispatchSteps`, `#agentAPI.dispatchWorktree`). It refuses a
repository whose own git config sets `http.*` options or rewrites the URL, or whose `http.*` and
`remote.*` keys, the user's own included, are too many to check (over 1 MiB) (`base_fetch_config`), and
one whose GitHub repository is no longer the one the job was approved for. The pull request's own
code is never fetched or checked out by Termote: what the agent runs does that, if anything.

### Older triggers

A trigger of the review kind an earlier build made (its run with `postReview`) is dropped when
`schedules.json` is read, logged once, and the Plan shows a note until the user dismisses it
(`DELETE /api/mux/pr-triggers/legacy`, kept as `legacyTriggersDropped` in the file, so it is gone on
every device, `server/schedule_store.go#scheduleStore.dropLegacyTriggers`). Its jobs that never
started are ended, `abandoned`; one that started stays as it is
(`server/pr_trigger.go#agentAPI.endLegacyPRJobs`). An open review of one whose approval posted its
draft (`TERMOTE_REVIEW.md`) is closed as dismissed by Termote, with an event on the job: approving
it would post nothing now, and the file stays in the worktree. A worktree under
`~/.termote/pr-worktrees` it left is never removed or torn down by Termote: remove it by hand
([worktrees.md](worktrees.md)).

### Cleaning up

As a schedule's jobs: the Plan lists the trigger's jobs; finishing one removes its worktree only after the
user's yes, as any job's.

## Permissions

| Action                                                    | Who                                                                                                                                                       |
| --------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Propose or clear a run                                    | Any client with the write role, the CLI, an orchestrator agent                                                                                            |
| Approve, try again                                        | A browser signed in with the password or as a full paired device (`canGrant`), on this server or on a Termote that reaches it as a [machine](machines.md) |
| Start an approved job                                     | The dispatcher while Automation is on, and the CLI on that computer (`start --job`), never a machine's CLI through `--machine`                            |
| Read Automation's settings                                | A full client of this server or of that Termote                                                                                                           |
| Change them                                               | Same as approving                                                                                                                                         |
| Turn Automation off                                       | Same as approving, and the CLI on that computer (`termote agents automation off`)                                                                         |
| Create, change a schedule                                 | Same as approving; an agent only proposes                                                                                                                 |
| Propose a schedule                                        | The CLI on this computer, or that Termote's with `--machine`; never a browser                                                                             |
| Run a missed run                                          | Same as a schedule                                                                                                                                        |
| Skip a missed run, remove                                 | Any client with the write role                                                                                                                            |
| Read schedules                                            | A full client of this server or of that Termote, the CLI of either                                                                                        |
| Create, change a trigger                                  | Same as a schedule                                                                                                                                        |
| Remove a trigger                                          | Any client with the write role                                                                                                                            |
| Read triggers                                             | A full client of this server or of that Termote                                                                                                           |
| Read a trigger's default base                             | Same as reading triggers                                                                                                                                  |
| Propose a trigger                                         | As proposing a schedule                                                                                                                                   |
| Dismiss a draft trigger                                   | Any client with the write role                                                                                                                            |
| Read a trigger form's accounts and matching pull requests | Same as saving a trigger                                                                                                                                  |
| Dismiss the dropped note                                  | Any client with the write role                                                                                                                            |

## Data touched

`jobs.json`: the job's `run`, the dispatcher's `dispatch` record (lease, failures, prompt still
to send) and the `check` (`server/job_store.go`); format 4 while a job's run is checked, which an older
Termote only reads. `dispatch.json` in the jobs dir: Automation's settings
(`server/job_dispatch_gate.go#dispatchSettings`). Audit lines: `job_run_approve`, `job_run_retry`,
`dispatch_config`, `job_dispatched`, `agent_start ... by=dispatcher`, `job_prompt_sent`,
`job_resumed`, `job_dispatch_failed`, `job_back_to_todo`, `job_check_started`, `job_check_done`,
`job_check_nudged`, `job_check_nudge_failed`, `job_check_stalled`, `job_run_unapproved`. `schedules.json` in the jobs dir: the
schedules and the agents' proposals (`server/schedule_store.go#scheduleFile`); audit lines
`schedule_created`, `schedule_updated`, `schedule_removed`, `schedule_fired`, `schedule_missed`,
`schedule_skipped`, `schedule_missed_run`, `schedule_missed_skip`, `schedule_proposed`,
`schedule_proposal_dismissed`. The pull request triggers are in `schedules.json` too (format 2 once
there is one); audit lines `pr_trigger_created`, `pr_trigger_updated`, `pr_trigger_removed`,
`pr_trigger_job`, `pr_trigger_proposed`, `pr_trigger_proposal_dismissed`, `pr_triggers_legacy_dismissed`, and `legacyTriggersDropped` once triggers of the
older review kind were dropped. The proposed triggers are in `pr-trigger-proposals.json`, in the same dir
(`server/pr_trigger_proposal_store.go#prProposalFile`). A trigger's job with a worktree fetches its base into
`refs/remotes/<remote>/<base>` of the main checkout.

## Known limits

- A schedule's or a trigger's job is not checked; nor is a repository with submodules, or with
  an index too long to look for them (16 MiB of `git ls-files --stage -z`).
- A process the agent leaves running in the background (a dev server) keeps its job from being checked; the
  user is told after 6 hours.
- One check at a time: while one waits for a slot, the checks of other jobs wait behind it.
- A check that waits for a slot counts as an agent at work, so Automation may start one job less meanwhile.
- A process of a check that nobody may end (`sudo`) keeps the slot. The check runs no further command beside it: it has
  passed when that was its last one and it exited 0, else it failed. A setup run again or a removal of the worktree does
  not wait for that process: its commands may run beside it.
- The agent can change the tests the check runs: a pass says the commands passed on its commit, not that
  the work is right.
- The desktop app keeps this computer awake for the next job, a job's check or a start under way, but at most 60
  minutes after the last agent worked ([desktop app](desktop-app.md)): a gate closed for longer, such as a used-up
  plan limit, lets it sleep, and the job starts once it is awake.
- Only a native server runs the dispatcher; in a container the Automation page is absent
  (`server/serve.go#buildServerWith`).
- With a machine open, the Automation page and Approve are that machine's. A machine whose Termote is too old for
  it shows a notice to update it instead (`pwa/src/components/machine-too-old.tsx`).
- Turning Automation off takes no more jobs to start; a start already under way and the agents already running go on, and schedules and triggers may
  still add jobs to the plan.
- With `--machine`, `start --job` never uses a run's approved mode: it starts the job as one without a
  run, and warns when the run is approved or in bypass; a job that goes on from checked ones is refused.
- An approval given before `start --job` used it allows that start too.
- An approved agent runs with the user's rights: the approved mode is what limits it, not a sandbox.
- Codex's default sandbox (`workspace-write`, `read-only`) cannot reach Termote's local socket, so its
  `termote agents ask add` fails: its questions are in its final summary. Termote loosens no sandbox
  for it.
- An agent Termote resumes (an answer waiting for an agent that left) gets no preamble again.
- A job approved before this version, with an issue and a prompt starting with `/`, needs a new
  approval: its issue's sentence now follows the prompt.
- Codex counts as waiting after 10 quiet minutes, so a long silent step lets another job start.
- Schedules and triggers run only on a native server with the dispatcher.
- With a machine open, the Plan's schedules and triggers are that machine's: kept in its `schedules.json`, run there,
  in its workspaces and with its `gh`. A machine whose Termote is too old for it shows one notice to update it
  instead (`pwa/src/components/schedules-too-old.tsx#SchedulesTooOld`).
- A machine's schedules and triggers go on after it is removed from the Termote that saved them. To stop them, turn them off
  first with the machine open, or run `termote agents automation off` there: their jobs are still added, and wait.
- A missed, skipped or proposed schedule, or a proposed trigger, of a machine is pushed only to the devices subscribed on that machine,
  never to those of the Termote that reaches it. A missed run also goes to that machine's own alert webhook, when
  one is set up for it.
- A schedule's prompt is the same for every run; nothing of the run (its date) is added to it.
- A pull request trigger reads the newest 100 open pull requests, and at most 5 new ones get a job per
  read. A repository whose own git config (or its worktree's) sets `http.*`, a proxy for GitHub's URL or
  rewrites that URL, or has too many of these keys to check (the user's own included), gets no base fetched (`base_fetch_config`): its trigger's jobs with a worktree fail to
  start.
- The pull request is other people's text: what it says can steer the agent. A prompt whose skill checks out
  the pull request, or runs its tests or a build, runs the author's code with the user's rights; the
  worktree setup, when turned on, may put secrets where that code runs.
- A trigger's job still waiting ends when its trigger is changed, turned off or its pull request closes; its
  round is over, and only a new head makes the next one.
- A trigger's job never runs in bypass, nor in OpenCode's auto mode, which approves whatever its config does
  not deny. Codex's default sandbox cannot reach Termote, so a Codex job asks nothing: read its last turn.
- Going back to a Termote from before pull request triggers: once a trigger is saved, or while the note
  about dropped triggers of the older kind is shown, `schedules.json` is format 2, which an older server
  reads as newer: it changes nothing and runs none of the schedules either. Remove every trigger and
  dismiss that note first, on this version (the file goes back to format 1), then go back. Going back to a
  build with the older review triggers drops this version's triggers there in turn.
