---
title: "Orchestrator agents CLI"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Orchestrator agents CLI

`termote agents` lets one coding agent (the "orchestrator", usually Claude Code or Codex running in a
Termote pane) see and drive the coding agents in the other panes of the same native server: list them,
read their last turn, send them a message, wait for them, answer their dialogs, stop a turn, review
their changes and start new ones. It talks to the server only over a local socket that just the
machine's own OS user can open, so it never needs the password (`server/cli_agents.go:19-25`,
`server/local_socket.go:11-20`). Termote ships a Claude Code and Codex skill that teaches an agent to
use it (`termote skills`). The job ledger it writes is in
[orchestrator-jobs.md](orchestrator-jobs.md), the questions it records for the user in
[orchestrator-asks.md](orchestrator-asks.md), and the PWA page that shows all of it in
[agent-overview.md](agent-overview.md).

## Where it is reached

| Entry point                                        | Who                                | Note                                                                                                                                   |
| -------------------------------------------------- | ---------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| `termote agents <command>`                         | An agent or the user, same OS user | Full usage text at `server/cli_agents.go:27-53`                                                                                        |
| `termote agents --machine <label \| id> <command>` | Same                               | Runs the command on one of the user's machines, see [machines.md](machines.md)                                                         |
| `termote skills install \| uninstall \| status`    | The user                           | Writes or removes the embedded orchestrator skill (`server/cli_skills.go:34-36`)                                                       |
| Settings > Skills in the desktop app               | The user                           | Same install, run through the target's own CLI (`desktop/internal/core/skills.go:14-20`)                                               |
| `termote uninstall`                                | The user                           | Removes the skill Termote wrote (`server/install_layout.go:370-385`), unless another install remains (`server/cli_start.go:1765-1772`) |
| `termote help agent`                               | An agent                           | The guide that names these commands (`server/agent-guide.md:214-264`)                                                                  |

## Behaviour

### Reaching the server

- When the saved config is a container one and no native service is installed, every `agents`
  command refuses before sending anything, telling the user to run Termote natively
  (`server/cli_agents.go:150-157`).
- Every request goes over the local socket only. When the server does not answer there, the command
  fails with a message naming `termote start` and `termote status`; it never falls back to TCP
  (`server/cli_agents.go:203-206`).
- The socket is `<stateDir>/run/<port>.sock` in a 0700 directory with mode 0600, or a named pipe whose
  ACL names the user and SYSTEM on Windows (`server/local_socket.go:11-20`,
  `server/local_socket_unix.go:33-45`, `server/local_socket_unix.go:78-119`). Before writing, the CLI
  checks that the process holding the other end is the same user or root/SYSTEM
  (`server/local_socket.go:17-18`).
- A write whose answer was lost after it may have been applied is never sent again: the command
  reports it as maybe sent (`server/cli_agents.go:207-208`).

### Naming a pane

- A pane is named by its id, or by a name exactly one agent pane has (its own name, its tab's, or
  `workspace/name`). A shell pane sharing an agent's tab name does not make the name ambiguous
  (`server/cli_agents.go:371-389`).
- When no agent pane has the name, the name is matched against every pane, so a shell pane can match
  and is then refused as running no agent (`server/cli_agents.go:390-392`, `server/cli_agents.go:429-431`).
- No match: the command fails and points to `termote agents list`. Two or more matches: it fails and
  lists each match with its id (`server/cli_agents.go:391-405`).
- `read`, `send`, `answer` and `stop` refuse a pane that runs no agent (`server/cli_agents.go:420-436`).
- `send` (and `job add`/`job set --pane`) refuse the pane the command itself runs in, when the
  environment says so for sure; where it cannot tell (psmux), the pane is let through
  (`server/cli_agents.go:439-448`, `server/cli_agents_self.go:30-35`).

### list

- Prints every pane running an agent: pane id, `workspace/name` (marked "this pane" for its own),
  agent, status, since, directory; then each agent's last words and the workspaces. `--json` adds
  `self` and `latest` (`server/cli_agents.go:503-597`).
- A Claude Code pane that ended its turn but still runs background work is listed as such
  (`server/cli_agents.go:548-550`, `server/cli_agents.go:576-579`).
- It prints the mark a first `wait` should start from (`server/cli_agents.go:588-590`).

### read

- Prints the pane's last turn (from the user's last message on); `--all` prints every entry;
  `--json` adds the conversation `cursor` that `stop` needs (`server/cli_agents.go:731-744`).
- A turn whose last assistant text ends with `?` is marked as a question for the user, and the exit
  status stays 0 (`server/cli_agents.go:735`, `server/cli_agents.go:766-768`,
  `server/cli_agents_question.go:18`).
- On the pane's unfinished jobs it records what was read, so `wait --job` does not report the same
  turn again (`server/cli_agents.go:709-729`).

### send

- Sends text (or stdin with `-`) to the agent. Empty text is a usage error; text longer than the
  agent message limit is refused (`server/cli_agents.go:831-844`).
- It sends with the conversation cursor it just read, and once more only when the server answers
  `session_changed`. An agent with no session yet gets it as a starting agent's first message
  (`server/cli_agents.go:874-915`).
- 204 means sent; 202 means queued because the agent is working (`server/cli_agents.go:860-864`,
  `server/cli_agents.go:897-900`).
- The server refuses a CLI message whose first non-blank text starts with `!` (403 `shell_refused`),
  because the agent would run it as a shell command (`server/agent_input.go:1356`,
  `server/agent_input.go:1385`). Each CLI message is written to the audit log by hash and length,
  never its text (`server/agent_input.go:673-675`).

### wait

- `wait <pane>[@<seq>]...` follows up to 32 panes, by default for 30 minutes
  (`server/cli_agents.go:1013-1035`); `wait --job` and `wait --mine` wait 20 minutes by default
  (`server/cli_agents_jobs.go:27-28`, `server/cli_agents_wait_mine.go:51-54`). `wait --job <id>...` and `wait --mine` follow jobs instead (see
  [orchestrator-jobs.md](orchestrator-jobs.md)); `--mine` refuses when the pane it runs in is not
  known for sure (`server/cli_agents_wait_mine.go:41-47`).
- Exit statuses: 0 a turn ended, 3 a dialog waits, 4 timeout, 5 the agent is gone, 6 nothing to wait
  for, 7 the server dropped the changes after the mark, 12 the machines stopped answering; with
  several panes, the gravest wins (`server/cli_agents.go:52-77`, `server/cli_agents_wait_multi.go:24-29`).
- It always prints a `next:` line naming each pane left with its own mark
  (`server/cli_agents.go:1278-1296`).

### answer

- Without a choice it prints the pane's dialog (`server/cli_agents.go:1480-1483`).
- A choice is an option number, `cancel`, `next`, `--text <answer>`, or one answer per question for a
  form (`server/cli_agents.go:1418-1460`). It sends the dialog id the server issued, so the server's
  own dialog checks decide (`server/cli_agents.go:1506-1510`).
- `--delegated` sends no option, only "answer under the user's grant"; exit 9 when no grant covers the
  dialog (`server/cli_agents.go:1507-1509`, `server/cli_agents.go:1525-1533`). What a grant covers and
  who gives one is in [job-grants.md](job-grants.md).
- An option of a permission dialog that would stop it asking again, or of a trust dialog that trusts
  a folder or hooks, is refused by the server with 403 `answer_always_refused`
  (`server/agent_input.go:1566-1573`, hint at `server/cli_agents.go:267-268`).

### stop

- Needs `--cursor` from `read --json`; without it, nothing is sent (`server/cli_agents.go:1565-1575`).
- Sends one Escape, then watches the pane for up to 8 seconds; exit 8 when the agent still works. It
  never sends a second Escape (`server/cli_agents.go:95-98`, `server/cli_agents.go:1584-1605`).
- For Claude Code it warns that a queued message may be back in the input box
  (`server/cli_agents.go:1610-1614`).

### diff

- Prints the branch's commits since its base, then what is not committed, through the Files routes,
  so their deny lists hold; a sensitive file is named, never shown (`server/cli_agents_diff.go:11-17`).
- File contents follow a fixed line saying they are data written by the agent, capped at 64 KB of
  diff text; `--stat` prints counts only (`server/cli_agents_diff.go:19-24`,
  `server/cli_agents_diff.go:162`).

### start

- `start --workspace <id|name> --kind claude|codex|opencode [<prompt>|-]` opens a tab in the
  workspace and starts the agent there, with the prompt handed to it at start
  (`server/cli_agents.go:1690-1736`, `server/cli_agents.go:1874-1880`).
- `--worktree <branch> [--base <branch>]` makes (or reuses) a git worktree in its own workspace
  first (`server/cli_agents_worktree.go:68`).
- `--mode` takes only a mode that does not loosen the agent's permissions; a loosening mode is
  refused with "only the user picks" before anything is made (`server/cli_agents.go:2012-2031`).
- Refused before anything is made: a prompt starting with `!`, and any prompt on Windows
  (`server/cli_agents.go:1798-1805`).
- `--job <id>` takes up a job that is `todo`, has no agent and waits on no other job; a job made
  from an issue must start in its own workspace (`server/cli_agents.go:1759-1791`).
- Every start records a job; its title is `--title`, never the prompt (`server/cli_agents.go:1821-1825`,
  `server/cli_agents_jobs.go:1540-1545`).

### --machine

- Runs any command but `ask` on one of the user's machines through this server; `ask` and
  `job export`/`job import` are refused under it (`server/cli_agents_machine.go:210-230`).
- `<machine>::<pane>@<seq>` and `--job <machine>::<id>` name another machine's pane or job inside one
  wait (`server/cli_agents_machine.go:76`).

### The orchestrator skill

- The skill text is embedded in the binary and written only on `termote skills install`, to
  `<agent config dir>/skills/termote-orchestrator` with a marker file
  (`server/cli_skills.go:16-31`, `server/cli_skills.go:155-167`).
- `--agent claude|codex|all`; `all` (the default) means every agent whose config directory exists;
  neither set up is an error (`server/cli_skills.go:100-128`).
- A directory of that name Termote did not write is never written to or removed
  (`server/cli_skills.go:156-159`, `server/cli_skills.go:233-237`, `server/cli_skills.go:261-265`).
- Install warns when the same skill is also installed as the termote-plugins plugin
  (`server/cli_skills.go:143-145`). `status` reports configured, installed, foreign, version, whether
  the text is current, and the plugin (`server/cli_skills.go:303-330`).

## States

N/A: the CLI keeps no state of its own; a pane's agent status comes from the server, and jobs have
their states in [orchestrator-jobs.md](orchestrator-jobs.md).

## Permissions

| Role                                 | May                                                                                   | May not                                                                                                                                                                              |
| ------------------------------------ | ------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| The machine's OS user (local socket) | Every command, as a full client without the password (`server/local_socket.go:11-16`) | Pick a mode that loosens permissions; give a job grant; choose a permission option that stops the agent asking (`server/cli_agents.go:2027-2029`, `server/agent_input.go:1566-1573`) |
| Another OS user on the machine       | Nothing: the socket refuses them (`server/local_socket_unix.go:33-45`)                | Any command                                                                                                                                                                          |
| A browser or paired device over TCP  | N/A: `termote agents` never uses TCP (`server/cli_agents.go:203-206`)                 | Run these commands                                                                                                                                                                   |
| A container-mode install             | Nothing (`server/cli_agents.go:152-155`)                                              | Any `agents` command                                                                                                                                                                 |

## Validation and messages

| Rule                               | Where                | Identifier / code                                                                                   |
| ---------------------------------- | -------------------- | --------------------------------------------------------------------------------------------------- |
| Message starts with `!`            | `send`               | `shell_refused` (`server/agent_input.go:1356`)                                                      |
| Prompt starts with `!`             | `start`              | refused by the CLI before sending (`server/cli_agents.go:1798-1800`)                                |
| Input box holds a draft            | `send`               | `input_has_draft` (`server/cli_agents.go:253`)                                                      |
| Conversation changed               | `send`, `stop`       | `session_changed`; `send` retries once (`server/cli_agents.go:257`, `server/cli_agents.go:901-902`) |
| No grant covers a delegated answer | `answer --delegated` | exit 9 (`server/cli_agents.go:66-68`)                                                               |
| More than 32 panes                 | `wait`               | usage error (`server/cli_agents.go:1033-1035`)                                                      |
| Unknown subcommand or bad flags    | every command        | usage error, exit 2 (`server/cli_agents.go:145`)                                                    |

## Data touched

- The server's snapshot, overview, activity, transcripts, dialogs and Files routes, read over the
  local socket (`server/cli_agents.go:19-25`).
- The job ledger: each command notes what it did on the job of its pane
  (`server/cli_agents_jobs.go:210`); see [orchestrator-jobs.md](orchestrator-jobs.md).
- `<agent config dir>/skills/termote-orchestrator/` for the skill (`server/cli_skills.go:44-47`).

## Known limits

- No password and no TCP: it works only against a native server on the same machine and OS user
  (`server/cli_agents.go:150-157`).
- On psmux the pane the command runs in cannot be told, so `--mine`, `jobs --mine` and `job finish`
  refuse (`server/cli_agents_wait_mine.go:47`).
- A prompt cannot be handed to an agent at start on Windows (`server/cli_agents.go:1802-1805`).

## Open questions

- The website page `usage/orchestrator.mdx` and `agent-guide.md` agree with the code on the exit
  codes and limits checked here; nobody has confirmed whether the default `wait` timeouts (30 minutes
  for panes, 20 for jobs) are meant as a product promise or an internal default. Who answers: Lam Ngoc Khuong.
- Should `termote skills install` also be offered from the PWA in a browser (today only the desktop
  app's Settings > Skills runs it)? Who answers: Lam Ngoc Khuong.
