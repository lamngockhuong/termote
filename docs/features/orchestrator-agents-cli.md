---
title: "Orchestrator agents CLI"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Orchestrator agents CLI

`termote agents` lets one coding agent (the "orchestrator", usually Claude Code or Codex running in
a Termote pane) see and drive the coding agents in the other panes of the same native server: list
them, read their last turn, send them a message, wait for them, answer their dialogs, stop a turn,
review their changes and start new ones. It talks to the server only over a local socket that just
the machine's own OS user can open, so it never needs the password (`server/cli_agents.go`,
`server/local_socket.go`). Termote ships a Claude Code and Codex skill that teaches an agent to use
it (`termote skills`). The job ledger it writes is in [orchestrator-jobs.md](orchestrator-jobs.md),
the questions it records for the user in [orchestrator-asks.md](orchestrator-asks.md), and the PWA
page that shows all of it in [agent-overview.md](agent-overview.md).

## Where it is reached

| Entry point                                        | Who                                | Note                                                                                                                                                            |
| -------------------------------------------------- | ---------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `termote agents <command>`                         | An agent or the user, same OS user | Full usage text at `server/cli_agents.go#agentsUsage`                                                                                                           |
| `termote agents --machine <label \| id> <command>` | Same                               | Runs the command on one of the user's machines, see [machines.md](machines.md)                                                                                  |
| `termote skills install \| uninstall \| status`    | The user                           | Writes or removes the embedded orchestrator skill (`server/cli_skills.go#skillsUsage`)                                                                          |
| `termote skills refresh`                           | An update, `start`, `restart`      | Rewrites an installed skill nobody changed (`server/cli_skills.go#cli.refreshSkills`)                                                                           |
| Settings > Skills in the desktop app               | The user                           | Same install, run through the target's own CLI (`desktop/internal/core/skills.go`)                                                                              |
| `termote uninstall`                                | The user                           | Removes the skill Termote wrote (`server/install_layout.go#cli.removeInstalledSkills`), unless another install remains (`server/cli_start.go#cli.cmdUninstall`) |
| `termote help agent`                               | An agent                           | The guide that names these commands (`server/agent-guide.md#coordinate-the-agents-in-other-panes-optional`)                                                     |

## Behaviour

### Reaching the server

- When the saved config is a container one and no native service is installed, every `agents`
  command refuses before sending anything, telling the user to run Termote natively
  (`server/cli_agents.go#cli.agentsPort`).
- Every request goes over the local socket only. When the server does not answer there, the command
  fails with a message naming `termote start` and `termote status`; it never falls back to TCP
  (`server/cli_agents.go#cli.agentsCallOn`).
- The socket is `<stateDir>/run/<port>.sock` in a 0700 directory with mode 0600, or a named pipe
  whose ACL names the user and SYSTEM on Windows (`server/local_socket.go`,
  `server/local_socket_unix.go#checkSocketDir`, `#openLocalSocket`). Before writing, the CLI checks
  that the process holding the other end is the same user or root/SYSTEM (`server/local_socket.go`).
- A write whose answer was lost after it may have been applied is never sent again: the command
  reports it as maybe sent (`server/cli_agents.go#cli.agentsCallOn`).

### Naming a pane

- A pane is named by its id, or by a name exactly one agent pane has (its own name, its tab's, or
  `workspace/name`). A shell pane sharing an agent's tab name does not make the name ambiguous
  (`server/cli_agents.go#resolvePane`).
- When no agent pane has the name, the name is matched against every pane, so a shell pane can match
  and is then refused as running no agent (`server/cli_agents.go#resolvePane`, `#cli.agentsPaneIn`).
- No match: the command fails and points to `termote agents list`. Two or more matches: it fails and
  lists each match with its id (`server/cli_agents.go#resolvePane`).
- `read`, `send`, `answer` and `stop` refuse a pane that runs no agent
  (`server/cli_agents.go#cli.agentsPaneIn`).
- `send` (and `job add`/`job set --pane`) refuse the pane the command itself runs in, when the
  environment says so for sure; where it cannot tell (psmux), the pane is let through
  (`server/cli_agents.go#cli.agentsOtherPane`, `server/cli_agents_self.go#cli.selfPaneID`).

### list

- Prints every pane running an agent: pane id, `workspace/name` (marked "this pane" for its own),
  agent, status, since, directory; then each agent's last words and the workspaces. `--json` adds
  `self` and `latest` (`server/cli_agents.go#cli.agentsList`).
- A Claude Code pane that ended its turn but still runs background work is listed as such
  (`server/cli_agents.go#cli.agentsList`).
- It prints the mark a first `wait` should start from (`server/cli_agents.go#cli.agentsList`).

### read

- Prints the pane's last turn (from the user's last message on); `--all` prints every entry;
  `--json` adds the conversation `cursor` that `stop` needs (`server/cli_agents.go#cli.agentsRead`).
- A turn whose last assistant text ends with `?` is marked as a question for the user, and the exit
  status stays 0 (`server/cli_agents.go#cli.agentsRead`,
  `server/cli_agents_question.go#endsWithQuestion`).
- On the pane's unfinished jobs it records what was read, so `wait --job` does not report the same
  turn again (`server/cli_agents.go#cli.agentsRead`).

### send

- Sends text (or stdin with `-`) to the agent. Empty text is a usage error; text longer than the
  agent message limit is refused (`server/cli_agents.go#cli.agentsSend`).
- It sends with the conversation cursor it just read, and once more only when the server answers
  `session_changed`. An agent with no session yet gets it as a starting agent's first message
  (`server/cli_agents.go#cli.sendToAgent`, `#agentsWaitMost`, `#waitEnd`).
- 204 means sent; 202 means queued because the agent is working
  (`server/cli_agents.go#cli.agentsSend`, `#cli.sendToAgent`).
- The server refuses a CLI message whose first non-blank text starts with `!` (403 `shell_refused`),
  because the agent would run it as a shell command (`server/agent_input.go#errShellFromCLI`,
  `#shellEscape`). Each CLI message is written to the audit log by hash and length, never its text
  (`server/agent_input.go#agentAPI.handleMessage`).

### wait

- `wait <pane>[@<seq>]...` follows up to 32 panes, by default for 30 minutes
  (`server/cli_agents.go#cli.agentsWait`); `wait --job` and `wait --mine` wait 20 minutes by default
  (`server/cli_agents_jobs.go#agentsJobsWait`, `server/cli_agents_wait_mine.go#cli.parseWaitMine`).
  `wait --job <id>...` and `wait --mine` follow jobs instead (see
  [orchestrator-jobs.md](orchestrator-jobs.md)); `--mine` refuses when the pane it runs in is not
  known for sure (`server/cli_agents_wait_mine.go#cli.agentsWaitMine`, `#errWaitMineSelf`).
- Exit statuses: 0 a turn ended, 3 a dialog waits, 4 timeout, 5 the agent is gone, 6 nothing to wait
  for, 7 the server dropped the changes after the mark, 12 the machines stopped answering; with
  several panes, the gravest wins (`server/cli_agents.go#agentsExitDialog`,
  `server/cli_agents_wait_multi.go#agentsExitOffline`).
- It always prints a `next:` line naming each pane left with its own mark
  (`server/cli_agents.go#cli.waitNext`).
- While nothing it waits on changes, the server holds its request, for up to 20 seconds, and reads the
  panes every 2 seconds once for all the waits; it polls again as soon as something may have changed,
  such as the check of a job that ended or Automation turned off
  (`server/cli_agents_wait_hold.go#cli.waitNextPoll`, `#agentsHoldMost`,
  `server/agent_activity_hold.go#agentAPI.handleActivityHold`). It polls every 2 seconds a machine, an
  older server, and a server that already holds 32 waits (`server/agent_activity_hold.go#activityHoldsMost`).

### answer

- Without a choice it prints the pane's dialog (`server/cli_agents.go#cli.agentsAnswer`).
- A choice is an option number, `cancel`, `next`, `--text <answer>`, or one answer per question for
  a form (`server/cli_agents.go#cli.agentsAnswer`). It sends the dialog id the server issued, so the
  server's own dialog checks decide (`server/cli_agents.go#cli.agentsAnswer`).
- `--delegated` sends no option, only "answer under the user's grant"; exit 9 when no grant covers
  the dialog (`server/cli_agents.go#cli.agentsAnswer`). What a grant covers and who gives one is in
  [job-grants.md](job-grants.md).
- An option of a permission dialog that would stop it asking again, of a trust dialog that trusts
  a folder or hooks, or that delivers a message Claude Code holds from another session, is refused by
  the server with 403 `answer_always_refused`
  (`server/agent_input.go#errAnswerAlwaysRefused`, `#errAnswerTrustRefused`,
  `server/agent_claude_held.go#errAnswerDeliverRefused`, hint at `server/cli_agents.go#agentsRefusal`).
  Such a message and its sender are not printed; the CLI may refuse it (`Deny`)
  (`server/agent_claude_held.go#heldFor`).
- On a dialog the card does not hold whole (`cut`: taller than the pane, or a command the agent shortened),
  only a refusal or `cancel` goes through; any other option is 403 `answer_dialog_cut`
  (`server/agent_input.go#cutChoice`, `#errAnswerDialogCut`). The user reads and answers it in the terminal.

### stop

- Needs `--cursor` from `read --json`; without it, nothing is sent
  (`server/cli_agents.go#cli.agentsStop`).
- Sends one Escape, then watches the pane for up to 8 seconds; exit 8 when the agent still works. It
  never sends a second Escape (`server/cli_agents.go#agentsStopEvery`, `#agentsStopWait`,
  `#cli.agentsStop`).
- For Claude Code it warns that a queued message may be back in the input box
  (`server/cli_agents.go#cli.agentsStop`).

### diff

- Prints the branch's commits since its base, then what is not committed, through the Files routes,
  so their deny lists hold; a sensitive file is named, never shown (`server/cli_agents_diff.go`).
- File contents follow a fixed line saying they are data written by the agent, capped at 64 KB of
  diff text; `--stat` prints counts only (`server/cli_agents_diff.go#agentsDiffBudget`,
  `#agentsDataNote`, `#cli.agentsDiff`).

### start

- `start --workspace <id|name> --kind claude|codex|opencode [<prompt>|-]` opens a tab in the
  workspace and starts the agent there, with the prompt handed to it at start
  (`server/cli_agents.go#cli.agentsStart`, `#cli.tabTarget`).
- `--worktree <branch> [--base <branch>]` makes a git worktree on a new branch in its own workspace
  first, or opens the linked worktree that has the branch checked out, whoever made it; `--base` is
  then not used and a line on stderr says so. A branch without a worktree is refused
  (`server/cli_agents_worktree.go#cli.worktreeTarget`).
- `--mode` takes only a mode that does not loosen the agent's permissions; a loosening mode is
  refused with "only the user picks" before anything is made (`server/cli_agents.go#cliStartMode`).
- Without `--mode`, Claude Code starts in the mode the user set in Settings → Permissions, `auto` until
  they change it (`server/cli_start_mode_store.go#cliStartModeStore.forStart`); `--mode default` always asks
  first. The setting takes a mode that loosens only from a signed-in browser or the desktop app
  (`server/cli_start_mode_routes.go#agentAPI.putCLIStartMode`).
- Refused before anything is made: a prompt starting with `!`, and any prompt on Windows
  (`server/cli_agents.go#cli.agentsStart`).
- `--job <id>` takes up a job that is `todo`, has no agent and waits on no other job; a job made
  from an issue must start in its own workspace (`server/cli_agents.go#cli.agentsStart`). When the user
  approved the job's run, the server starts it as approved, in the approved mode, bypass included, and
  `--workspace` and `--kind` can be left out; a bypass run never approved, or an approval changed or used, starts nothing. A run in another mode that was
  never approved is not used: `--workspace` and `--kind` are needed, and the job starts as one without a run
  (`server/cli_agents_start_run.go#cli.approvedStart`), see [job-automation.md](job-automation.md).
- Every start records a job; its title is `--title`, never the prompt
  (`server/cli_agents.go#cli.agentsStart`, `server/cli_agents_jobs.go#startRecord.defaultTitle`).

### --machine

- Runs any command but `ask` on one of the user's machines through this server; `ask` and
  `job export`/`job import` are refused under it
  (`server/cli_agents_machine.go#cli.agentsOnMachine`).
- `<machine>::<pane>@<seq>` and `--job <machine>::<id>` name another machine's pane or job inside
  one wait (`server/cli_agents_machine.go#machineSep`).

### The orchestrator skill

- The skill is `SKILL.md`, which an agent loads whole, and `references/*.md`, each read only before
  the task it is about; `SKILL.md` names each one and keeps every rule that holds for any task. A
  test keeps `SKILL.md` at 24 KB (`server/skills/orchestrator/`,
  `server/cli_skills_test.go#skillMaxBytes`).
- It is embedded in the binary and installed only on `termote skills install`, to
  `<agent config dir>/skills/termote-orchestrator` with a marker file that lists each file Termote
  wrote and its SHA-256 (`server/cli_skills.go#skillFiles`, `#skillDirName`, `#skillMarkerName`,
  `#skillMarker`, `#cli.installSkill`). An install removes the files the marker lists and this
  version no longer has.
- An update refreshes it: `termote update` runs `skills refresh` with the binary it installed, once
  the server is healthy (at once when no service is registered), and `start` and `restart`
  do the same, which covers Homebrew (`server/cli_skills.go#cli.refreshSkillsAfterUpdate`, `#cli.refreshSkillsOnStart`). Only a skill
  whose every file matches its SHA-256 is rewritten; one the user changed, or installed before the
  marker had hashes, is named with `termote skills install`, and so is one marked with this version
  whose files are not this version's (an install cut short, or an edit by hand: the marker cannot
  tell which); none is installed that was not there (`#cli.refreshSkills`, `#skillUnchanged`).
  A failure is a warning. A checkout's build never does it.
- `--agent claude|codex|all`; `all` (the default) means every agent whose config directory exists;
  neither set up is an error (`server/cli_skills.go#cli.skillTargets`).
- A directory of that name Termote did not write is never written to or removed, nor a file in it
  that Termote did not write, and no link is followed
  (`server/cli_skills.go#cli.installSkill`, `#skillCollision`, `#cli.skillsUninstall`,
  `#removeSkill`).
- Install warns when the same skill is also installed as the termote-plugins plugin
  (`server/cli_skills.go#cli.skillsInstall`). `status` reports configured, installed, foreign,
  version, whether every file is current, and the plugin (`server/cli_skills.go#cli.skillsStatus`).
- Claude Code asks the user before it reads a reference in the `default` and `acceptEdits` permission
  modes, not in `auto` or `plan` (measured with 2.1.358). The rule
  `Read(~/.claude/skills/termote-orchestrator/**)` avoids it; Termote never writes it to the user's
  settings. `SKILL.md` tells the agent to say so when it cannot read one.

## States

N/A: the CLI keeps no state of its own; a pane's agent status comes from the server, and jobs have
their states in [orchestrator-jobs.md](orchestrator-jobs.md).

## Permissions

| Role                                 | May                                                                             | May not                                                                                                                                                                                                                        |
| ------------------------------------ | ------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| The machine's OS user (local socket) | Every command, as a full client without the password (`server/local_socket.go`) | Pick a mode that loosens permissions; give a job grant; choose a permission option that stops the agent asking (`server/cli_agents.go#cliStartMode`, `server/agent_input.go#errAnswerAlwaysRefused`, `#errAnswerTrustRefused`) |
| Another OS user on the machine       | Nothing: the socket refuses them (`server/local_socket_unix.go#checkSocketDir`) | Any command                                                                                                                                                                                                                    |
| A browser or paired device over TCP  | N/A: `termote agents` never uses TCP (`server/cli_agents.go#cli.agentsCallOn`)  | Run these commands                                                                                                                                                                                                             |
| A container-mode install             | Nothing (`server/cli_agents.go#cli.agentsPort`)                                 | Any `agents` command                                                                                                                                                                                                           |

## Validation and messages

| Rule                               | Where                | Identifier / code                                                                                 |
| ---------------------------------- | -------------------- | ------------------------------------------------------------------------------------------------- |
| Message starts with `!`            | `send`               | `shell_refused` (`server/agent_input.go#errShellFromCLI`)                                         |
| Prompt starts with `!`             | `start`              | refused by the CLI before sending (`server/cli_agents.go#cli.agentsStart`)                        |
| Input box holds a draft            | `send`               | `input_has_draft` (`server/cli_agents.go#agentsRefusal`)                                          |
| Conversation changed               | `send`, `stop`       | `session_changed`; `send` retries once (`server/cli_agents.go#agentsRefusal`, `#cli.sendToAgent`) |
| The start differs from the run     | `start --job`        | `run_mismatch` (`server/job_run_start.go#runMismatch`)                                            |
| The run waits for the user         | `start --job`        | `run_unapproved`, `run_used` (`server/cli_agents_start_run.go#cli.approvedStart`)                 |
| No grant covers a delegated answer | `answer --delegated` | exit 9 (`server/cli_agents.go#agentsExitNotDelegated`)                                            |
| More than 32 panes                 | `wait`               | usage error (`server/cli_agents.go#cli.agentsWait`)                                               |
| Unknown subcommand or bad flags    | every command        | usage error, exit 2 (`server/cli_agents.go#cli.agentsDispatch`)                                   |

## Data touched

- The server's snapshot, overview, activity, transcripts, dialogs and Files routes, read over the
  local socket (`server/cli_agents.go`).
- The job ledger: each command notes what it did on the job of its pane
  (`server/cli_agents_jobs.go#cli.jobNote`); see [orchestrator-jobs.md](orchestrator-jobs.md).
- `<agent config dir>/skills/termote-orchestrator/` for the skill
  (`server/cli_skills.go#skillAgent.skillDir`).

## Known limits

- No password and no TCP: it works only against a native server on the same machine and OS user
  (`server/cli_agents.go#cli.agentsPort`).
- On psmux the pane the command runs in cannot be told, so `--mine`, `jobs --mine` and `job finish`
  refuse (`server/cli_agents_wait_mine.go#errWaitMineSelf`).
- With `--machine`, `start --job` never uses the mode of an approved run
  (`server/cli_agents_start_run.go#cli.approvedStart`), and refuses a job that goes on from checked ones
  (`#cli.startJob`).
- A prompt cannot be handed to an agent at start on Windows
  (`server/cli_agents.go#cli.agentsStart`).

## Open questions

- The website page `usage/orchestrator.mdx` and `agent-guide.md` agree with the code on the exit
  codes and limits checked here; nobody has confirmed whether the default `wait` timeouts (30 minutes
  for panes, 20 for jobs) are meant as a product promise or an internal default. Who answers: Lam Ngoc Khuong.
- Should `termote skills install` also be offered from the PWA in a browser (today only the desktop
  app's Settings > Skills runs it)? Who answers: Lam Ngoc Khuong.
