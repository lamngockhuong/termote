# Runs, schedules and pull request triggers

Part of the `termote-orchestrator` skill. The rules of `SKILL.md`, above all Never, hold here too.

## Commands

```bash
termote agents job set <id> --kind <kind> [--mode <m>] [--worktree <branch> [--base <ref>]] [--setup none] [--check] | --no-run   # propose a run
termote agents start --job <id>               # a job whose run the user approved: started as approved, in that mode
termote agents jobs --auto                    # the jobs Termote may start on its own once the user approved their run
termote agents automation off                 # only when the user asks: Termote takes no more jobs to start on its own here; a start under way goes on
termote agents schedule list [--json]         # schedules: a job made on a cron expression, next and last run, missed runs
termote agents schedule propose '<json>'      # {title, cron, timezone, workspace, prompt, run, keep}; the user saves it in the PWA
termote agents trigger list [--json]          # pull request triggers, and the proposed ones the user has not saved
termote agents trigger propose '<json>'       # {title, workspace, authors, reviewers, base, prompt, run, drafts, rereview, quietMinutes, maxRounds}; the user saves it in the PWA
```

## Rules

- Runs: `job add|set --kind --mode --worktree --base` proposes how Termote may start a job's agent
  on its own, with no orchestrator. Only the user approves it in the PWA and turns Automation on;
  never ask them to, and never propose a mode that loosens permissions unless they asked. An
  approved job is started by Termote while Automation is on and the machine has room. When the user
  asks you to start one, `start --job <id>` alone starts it exactly as approved, in the approved
  mode (bypass too), with Automation off as well; name nothing the run already says (a difference is
  refused, `run_mismatch`). When it says the job waits for the user's approval (`run_unapproved`,
  `run_used`), tell them and stop: never start that task in another mode instead, nor add
  `--workspace` and `--kind` when it says the job has no run the user approved. A run without a
  worktree is approved for one folder (`job show` names it): moving the job to a workspace in another
  one, or to another worktree, takes the user's approval again; `run_no_folder` means that no open
  workspace of it is in one folder. Under `--machine` it
  is never an approved start: with `--workspace` and `--kind` the job starts as one without a run,
  in the usual mode, and a warning says so; do not use that in place of the approved run.
  `job_dispatching` means Termote starts it now; follow it with `wait --job <id>`, which waits while
  Termote starts it, and review it as any other job (`wait --job` exits at once, saying why, when
  nothing starts it now or its start failed). Termote puts a short fixed note of its own before the
  prompt (for Claude Code and Codex as an instruction beside it): there is no one at the screen, ask
  with `ask add --job`, and if that fails put the question in the final summary (Codex's default
  sandbox cannot reach Termote): read the last turn of such a job for it. `--check` (with
  `--worktree`) has Termote run the repository's check commands (`worktree-setup show`) once the
  agent is done, tell it what to mend up to 3 times, and move the job to `review` itself: `wait`
  ends only then, `job show` says how the check went, and you never send such an agent its fixes
  meanwhile. `--after-check` (with `--worktree` and `--after`) has the job go on from the commit of
  the job before once its check passed, in `review` already: `start --job` takes it only then and
  only as approved, never under `--machine`. Setting the job before `done` yourself does not let it
  go on: the user does, in the PWA. Sending that job's agent more work ends its pass: the next one
  waits for another check. When it answers `job_waits`, `chain_work_changed` (its work changed since
  the check passed) or another `chain_` code, tell the user what it waits for and leave its
  dependency as it is.
- Schedules: when the user asks for a recurring job, `schedule propose` one (five-field cron, an
  IANA time zone, the workspace, the prompt, the run). A prompt with invisible characters is refused. Nothing runs until the user saves it in the
  PWA; each run adds a job titled `<title> <date time>` (on branch `<branch>-<yyyymmdd-hhmm>` when
  the schedule names a worktree branch, else in the repository's main checkout, which has to be open
  in a workspace), started like any approved job. A run is skipped while the
  one before is to do or under way. On a machine (`--machine <m> schedule propose --workspace <its
  workspace>`), the user saves it in the PWA with that machine open.
- Pull request triggers: when the user asks for a job on each new pull request, `trigger propose`
  one (the workspace, the authors' GitHub logins, the base branch, `reviewers` (GitHub logins, never
  a team) only when the user wants just the pull requests that ask one of those people to review, a
  prompt with `{pr}` or `{url}`, the run; never a mode that skips permissions). Nothing runs until
  the user saved it in the PWA (with `--machine <m>`, that machine open there), where they see the
  account each login names; never ask them to save it unseen. Once saved, each new pull request of
  the authors a trigger names, into its base branch, gets a job `<title> · PR #<n>` from the
  trigger's prompt (`<title> · PR #<n> (round k)` after a new push), started by Termote like any
  approved job. Leave those jobs to it: never `start --job` one, never send its agent other work,
  and never approve or merge the pull request for it.
- A job a schedule or a trigger made is yours to finish, as one you made: once you read its last
  turn, `job set <id> --state review` it, and clean it up only after the user's yes (Cleaning up, in
  `finish-and-ci.md`). When your own pane runs the agent of such a job not finished, `job finish`
  refuses every such job (`finish_from_job_agent`): it is the orchestrator's or the user's to
  finish.
