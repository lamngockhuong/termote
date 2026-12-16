---
title: "Job grants"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-16
updated: 2026-12-16
---

# Job grants

A job grant is the user's leave, given ahead in the PWA, for the orchestrator to answer one narrow kind
of permission dialog of one job's agent, or for the server to send that agent new failed checks or
reviews (`server/job_grants.go:13-16`, `server/job_grants.go:318-327`). For example, the user gives job
`a1b2` a grant to run `pnpm test` for 4 hours; when the job's Claude Code agent asks "Bash command:
pnpm test", the orchestrator runs `termote agents answer <pane> --delegated` and the server
itself presses "Yes" once, after checking the dialog, the agent's transcript and the command against
the grant. A word after the prefix that looks like an option (`pnpm test --run x`) is refused with
reason `option`, so such a dialog is never answered (`server/agent_delegate_rules.go:375-389`).

> The job ledger itself is in [orchestrator-jobs.md](orchestrator-jobs.md); the `termote agents`
> commands, `answer --delegated` among them, are in
> [orchestrator-agents-cli.md](orchestrator-agents-cli.md).

## Where it is reached

| Entry point                                     | Who                                             | Note                                                                                                                                           |
| ----------------------------------------------- | ----------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| Job details > Grants sheet ("Give a grant")     | A browser signed in with the password or device | `pwa/src/components/job-grant-sheet.tsx:97`, kinds at `pwa/src/components/job-grant-sheet.tsx:286-298` (ci and review only when `ciAvailable`) |
| Revoke button on a grant (sheet or job details) | Same                                            | `pwa/src/components/job-grant-sheet.tsx:248-255`, `pwa/src/components/job-detail.tsx:491`                                                      |
| `POST /api/mux/jobs/{id}/grants`                | Same, through the API                           | `server/job_routes.go:192`                                                                                                                     |
| `DELETE /api/mux/jobs/{id}/grants/{gid}`        | Same, through the API                           | `server/job_routes.go:193`                                                                                                                     |
| `termote agents answer <pane> --delegated`      | The orchestrator agent (local socket)           | `server/cli_agents.go:1507-1508`                                                                                                               |
| Server start                                    | Nobody                                          | Revokes bash grants the rules no longer accept (`server/job_store.go:262`)                                                                     |

## Behaviour

### Giving a grant

- The route takes `kind`, `prefix`, `minutes` and `bots` (`server/job_grants.go:87-92`). A kind is
  `bash` (run a command), `edit` (edit files), `ci` (send failed checks) or `review` (send new
  reviews); anything else is refused (`server/job_grants.go:241-266`).
- `bash`: the prefix is trimmed, at most 200 bytes, and must pass the same command rules as a
  delegated command (`server/job_grants.go:242-250`, `server/agent_delegate_rules.go:409`,
  `server/agent_delegate_rules.go:357-359`). `edit` and `ci` take no prefix; `review` takes no prefix
  and up to 10 GitHub logins of review bots, each once whatever its case
  (`server/job_grants.go:251-263`, `server/job_grants.go:281-296`). Bots on any other kind are
  refused (`server/job_grants.go:238-240`).
- Length: 1 minute to 24 hours; 0 or no value means 24 hours (`server/job_grants.go:267-274`). The
  PWA offers 30 minutes, 1, 4, 8 and 24 hours, 24 by default
  (`pwa/src/components/job-grant-sheet.tsx:53-54`, `pwa/src/components/job-grant-sheet.tsx:83`).
- The job's agent must run (not `gone` or `unknown`), and an `edit` grant is refused while the agent's
  pane is outside the job's worktree (`server/job_grants.go:159-167`).
- Under the ledger's lock the job must be unfinished and still have the same agent; the grant is then
  pinned to the job and that agent record (`server/job_grants.go:169-173`).
- A `bash` grant keeps a folder: the job's worktree while the agent's pane is in it, else the pane's
  folder now. For a "tool" program (`rg`, `grep`, `ls`, `cat`, ...) the folder must be known and must
  not be the home folder or above it (`server/job_grants.go:174-191`,
  `server/delegate_programs.json:2`).
- An `edit` grant needs the job's worktree and keeps its folder (`server/job_grants.go:192-197`).
- One `ci` and one `review` grant per job: a new one revokes the one before
  (`server/job_grants.go:199-210`).
- At most 20 grants are kept per job; past that, ended grants are dropped first, then the oldest
  (`server/job_grants.go:44-45`, `server/job_grants.go:307-316`).
- The job gets a `grant` event; the log gets `audit: grant_created` with the kind, the prefix (for a
  review grant only the number of bots, never their logins) and `expires`; a replaced unexpired `ci` or
  `review` grant is logged `grant_revoked reason=replaced` (`server/job_grants.go:213`,
  `server/job_grants.go:219-229`). The answer is 201 with the job and the grant's id
  (`server/job_grants.go:230-232`).

### Ending a grant

- `DELETE .../grants/{gid}` sets `revoked`, adds a `revoked` event and logs `audit: grant_revoked`;
  revoking an already revoked grant changes no grant, but the audit line is still written and the
  answer is 200 (`server/job_grants.go:126-145`).
- Every grant of a job ends when the job gets another agent or is finished, logged with reason
  `agent_changed` or `job_finished` (`server/job_routes.go:374-389`, `server/job_routes.go:398-402`,
  `server/job_routes.go:438-465`, `server/job_finish.go:767-787` for `job finish`), and when an unfinished job is removed (`job_removed`,
  `server/job_routes.go:291`).
- A grant is in force only while not revoked, the job unfinished, the job's agent the one it was
  pinned to, a bash prefix still accepted by the rules, and before it expires
  (`server/agent_delegate.go:197-206`). Expiry changes nothing stored; it is checked at each use.
- When the job ledger opens, every unexpired bash grant the rules refuse is revoked with reason
  `rules_changed`, `by=server` (`server/job_store.go:266-310`).

### Answering a dialog under a grant (`answer --delegated`)

- Only the CLI may ask, on the local socket or from the Termote that reaches this machine, and it
  names no option; otherwise 400 `invalid_request` (`server/agent_input.go:1476-1479`). An answer from
  a desktop notification is never a delegated one (`server/agent_input.go:1485-1488`).
- Under the pane's lock, a question held for Claude Code's hook is refused as `unparsed`; the session
  and screen are read again and the `promptId` must be the dialog on screen now, else 409
  `prompt_changed` (`server/agent_input.go:1494-1505`, `server/agent_delegate.go:442-467`).
- The server refuses with 409 `delegation_out_of_scope` and a `reason`, sending no key, unless all of
  these hold (`server/agent_delegate_rules.go:24-25`, `server/agent_delegate.go:218-337`):

| Check                                                                                           | Reason when it fails                   | Source                                                               |
| ----------------------------------------------------------------------------------------------- | -------------------------------------- | -------------------------------------------------------------------- |
| The agent is Claude Code                                                                        | `not_claude`                           | `server/agent_delegate.go:219-221`                                   |
| A permission dialog with a known header (`Bash command`, `Edit file`, `Write file`, ...)        | `unparsed`                             | `server/agent_delegate.go:32-42`, `server/agent_delegate.go:222-229` |
| Exactly one option labelled `Yes`                                                               | `no_yes`                               | `server/agent_delegate.go:231-241`                                   |
| No subagent of the session runs                                                                 | `subagent`                             | `server/agent_delegate.go:242-248`                                   |
| Exactly one tool call waits in the transcript, and the header names its tool                    | `unparsed`, `pending_many`, `mismatch` | `server/agent_delegate.go:249-259`                                   |
| Bash: input only `command`, `description`, `timeout`                                            | `input_keys`                           | `server/agent_delegate.go:46`, `server/agent_delegate.go:261-266`    |
| Bash: the command passes the rules and equals the command on screen                             | rule code, `mismatch`                  | `server/agent_delegate.go:267-274`                                   |
| Bash: it equals a grant's prefix or starts with it plus a space, and no later word is an option | `no_grant`, `option`                   | `server/agent_delegate_rules.go:365-400`                             |
| Bash, a tool program: its files stay in the grant's folder                                      | tool code                              | `server/agent_delegate.go:278-282`                                   |
| Edit: an absolute clean path inside the grant's folder, equal to the path on screen             | `mismatch`, `denied_path`              | `server/agent_delegate.go:297-316`                                   |
| Edit: not a denied path, file, hook or a file under `core.hooksPath`                            | the check's code                       | `server/agent_delegate.go:317-332`                                   |

- Only grants in force, of the dialog's kind, whose pinned agent is the one the pane runs now
  (`server/agent_delegate.go:421-437`).
- When a grant covers it, the server picks the `Yes` option and answers once
  (`server/agent_input.go:1509-1512`). Once the key is sent, the use is kept on the grant (at most 50,
  the newest; the command cut to 4096 characters), a `delegated` event goes on the job, and the log
  gets `audit: dialog_delegated` with the SHA-256 of command and path, never the command (the edit's
  `path` and `confirmed` are logged in clear, `server/agent_delegate.go:495-499`)
  (`server/agent_input.go:1517-1523`, `server/agent_delegate.go:493-520`,
  `server/job_grants.go:33-34`, `server/agent_delegate_rules.go:408`).
- The CLI prints "Answered the dialog of ... under the user's grant: Yes, this once" on success; on
  `delegation_out_of_scope` it prints the dialog and "No grant of the user covers this dialog
  (<reason>); nothing was answered: ask the user", exit 9 (`server/cli_agents.go:1514-1533`,
  `server/cli_agents.go:66-68`).

## States

A grant is **in force**, **expired** (past `expires`, nothing stored changes) or **revoked** (has a
`revoked` time) (`server/job_grants.go:17-31`, `server/agent_delegate.go:197-206`). It never comes
back from revoked.

## Permissions

`canGrant` is true only for a request that is not on the local socket, comes with the full role, and
is a password session or a paired device, or comes over the bridge from a browser signed in on the
Termote that reaches this machine (`server/job_grants.go:60-85`). For a request over the bridge, `canGrant` checks
this server's role plus the origin `password` or `device`, not the origin device's own role
(`server/job_grants.go:78-83`, `server/agent_input.go:1557-1562`). Every other bridge request is
refused with 403 `machine_forbidden` before any handler; the machine proxy forwards `jobs/{id}/grants*`
for the machine to decide (`docs/security-invariants/agents.md:1373-1377`).

| Role                                                    | May                    | May not                                                                                                                        |
| ------------------------------------------------------- | ---------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| Browser, password session or full paired device         | Give and revoke grants | Give one to a finished job or one without a running agent                                                                      |
| View-only device                                        | Nothing                | Write role required first (`server/job_grants.go:103-105`)                                                                     |
| CLI (local socket, or `originCLI` from another Termote) | Answer `--delegated`   | Give or revoke a grant: 403 `grant_pwa_only` (`server/job_grants.go:52-53`, `server/job_grants.go:106-109`)                    |
| Basic auth, no sign-in                                  | Nothing here           | Answer `--delegated` (400 `invalid_request`, `server/agent_input.go:1474-1479`); give or revoke a grant (403 `grant_pwa_only`) |

The job list tells the PWA `canGrant` for the request (`server/job_routes.go:1065`), and the sheet
gives only when it is true, the job is unfinished and has an agent
(`pwa/src/components/job-grant-sheet.tsx:97`).

## Validation and messages

| Code                      | Status | When                                                                                                          |
| ------------------------- | ------ | ------------------------------------------------------------------------------------------------------------- |
| `grant_pwa_only`          | 403    | Not a signed-in browser (`server/job_grants.go:52-53`)                                                        |
| `grant_invalid`           | 400    | Prefix refused (`(<rule>)`) or bad bots (`server/job_grants.go:298-305`)                                      |
| `grant_outside_worktree`  | 409    | Edit grant while the agent is outside the worktree (`server/job_grants.go:57-58`)                             |
| `grant_not_found`         | 404    | Revoke of an unknown grant id (`server/job_grants.go:138`)                                                    |
| `delegation_out_of_scope` | 409    | No grant covers the dialog, with `reason` (`server/agent_delegate_rules.go:24-25`)                            |
| `prompt_changed`          | 409    | The dialog on screen is no longer the one named (`server/agent_delegate.go:457-461`)                          |
| `invalid_request`         | 400    | `--delegated` not from the CLI, with a choice, or from a notification (`server/agent_input.go:1477`, `:1486`) |

Other refusals ("the job's agent does not run", "a grant lasts 1 minute to 24 hours", "a grant to edit
files needs the job's worktree") come as the job ledger's invalid-input error with that text
(`server/job_grants.go:161`, `server/job_grants.go:272`, `server/job_grants.go:194`), and so do "the job
changed: look at it again" (`:171`), the tool-folder refusals (`:184`, `:189`) and the kind refusal
(`:265`).

## Data touched

- The job ledger `jobs.json` in the state dir's `jobs` folder: each job's `grants`, with uses and
  events (`server/job_store.go:33`, `server/main.go:94`).
- The server log: `audit: grant_created`, `grant_revoked`, `dialog_delegated`, `dialog_answer`.

## Known limits

- Only Claude Code dialogs are answered under a grant (`server/agent_delegate.go:219-221`).
- A dialog for two tool calls of one message is refused (`pending_many`,
  `server/agent_delegate.go:253-254`).
- A bash grant runs code the agent can edit: a test or build command runs the project's own files
  (`website/src/content/docs/usage/orchestrator.mdx:342-347`).

## Open questions

- The "Dialog delegation" entry in `docs/security-invariants/agents.md:1369-1386` says a grant is "a
  bash prefix the command rules accept or 'edit'" and that `replaced` is logged for a `ci` grant,
  while the code also has `review` grants with bot logins and replaces those too
  (`server/job_grants.go:199-210`, `server/job_grants.go:255-263`). Should the entry name the `ci` and
  `review` kinds? (Lam Ngoc Khuong)
- The user doc's "Grants for permission dialogs" names only the run and edit kinds
  (`website/src/content/docs/usage/orchestrator.mdx:284-289`); `ci` and `review` grants are described
  later under "Pull requests and CI". Is that split intended? (Lam Ngoc Khuong)
- A grant answered once but whose dialog was not seen to close still records a use
  (`server/agent_input.go:1513-1523`). Should the PWA show such a use differently? (Lam Ngoc Khuong)
