---
title: "Job grants"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-16
updated: 2026-12-16
---

# Job grants

A job grant is the user's leave, given ahead in the PWA, for the orchestrator to answer one narrow
kind of permission dialog of one job's agent, or for the server to send that agent new failed checks
or reviews (`server/job_grants.go#grant`, `#grantText`). For example, the user gives job `a1b2` a
grant to run `pnpm test` for 4 hours; when the job's Claude Code agent asks "Bash command: pnpm
test", the orchestrator runs `termote agents answer <pane> --delegated` and the server itself
presses "Yes" once, after checking the dialog, the agent's transcript and the command against the
grant. A word after the prefix that looks like an option (`pnpm test --run x`) is refused with
reason `option`, so such a dialog is never answered
(`server/agent_delegate_rules.go#checkDelegateCommand`).

> The job ledger itself is in [orchestrator-jobs.md](orchestrator-jobs.md); the `termote agents`
> commands, `answer --delegated` among them, are in
> [orchestrator-agents-cli.md](orchestrator-agents-cli.md).

## Where it is reached

| Entry point                                     | Who                                             | Note                                                                                                                                                         |
| ----------------------------------------------- | ----------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Job details > Grants sheet ("Give a grant")     | A browser signed in with the password or device | `pwa/src/components/job-grant-sheet.tsx#canGive`, kinds at `pwa/src/components/job-grant-sheet.tsx#SegmentedControl` (ci and review only when `ciAvailable`) |
| Revoke button on a grant (sheet or job details) | Same                                            | `pwa/src/components/job-grant-sheet.tsx#JobGrantSheet`, `pwa/src/components/job-detail.tsx#JobDetail`                                                        |
| `POST /api/mux/jobs/{id}/grants`                | Same, through the API                           | `server/job_routes.go#agentAPI.registerJobRoutes`                                                                                                            |
| `DELETE /api/mux/jobs/{id}/grants/{gid}`        | Same, through the API                           | `server/job_routes.go#agentAPI.registerJobRoutes`                                                                                                            |
| `termote agents answer <pane> --delegated`      | The orchestrator agent (local socket)           | `server/cli_agents.go#cli.agentsAnswer`                                                                                                                      |
| Server start                                    | Nobody                                          | Revokes bash grants the rules no longer accept (`server/job_store.go#jobStore.revokeRefusedGrants`)                                                          |

## Behaviour

### Giving a grant

- The route takes `kind`, `prefix`, `minutes` and `bots` (`server/job_grants.go#grantInput`). A kind
  is `bash` (run a command), `edit` (edit files), `ci` (send failed checks) or `review` (send new
  reviews); anything else is refused (`server/job_grants.go#newGrant`).
- `bash`: the prefix is trimmed, at most 200 bytes, and must pass the same command rules as a
  delegated command (`server/job_grants.go#newGrant`,
  `server/agent_delegate_rules.go#maxGrantPrefix`, `#checkGrantPrefix`). `edit` and `ci` take no
  prefix; `review` takes no prefix and up to 10 GitHub logins of review bots, each once whatever its
  case (`server/job_grants.go#newGrant`, `#grantBots`). Bots on any other kind are refused
  (`server/job_grants.go#newGrant`).
- Length: 1 minute to 24 hours; 0 or no value means 24 hours (`server/job_grants.go#newGrant`). The
  PWA offers 30 minutes, 1, 4, 8 and 24 hours, 24 by default
  (`pwa/src/components/job-grant-sheet.tsx#MOST_MINUTES`, `#minutes`).
- The job's agent must run (not `gone` or `unknown`), and an `edit` grant is refused while the
  agent's pane is outside the job's worktree (`server/job_grants.go#agentAPI.handleGrants`).
- Under the ledger's lock the job must be unfinished and still have the same agent; the grant is
  then pinned to the job and that agent record (`server/job_grants.go#agentAPI.handleGrants`).
- A `bash` grant keeps a folder: the job's worktree while the agent's pane is in it, else the pane's
  folder now. For a "tool" program (`rg`, `grep`, `ls`, `cat`, ...) the folder must be known and
  must not be the home folder or above it (`server/job_grants.go#agentAPI.handleGrants`,
  `server/delegate_programs.json`).
- An `edit` grant needs the job's worktree and keeps its folder
  (`server/job_grants.go#agentAPI.handleGrants`).
- One `ci` and one `review` grant per job: a new one revokes the one before
  (`server/job_grants.go#agentAPI.handleGrants`).
- At most 20 grants are kept per job; past that, ended grants are dropped first, then the oldest
  (`server/job_grants.go#maxGrantsPerJob`, `#trimGrants`).
- The job gets a `grant` event; the log gets `audit: grant_created` with the kind, the prefix (for a
  review grant only the number of bots, never their logins) and `expires`; a replaced unexpired `ci`
  or `review` grant is logged `grant_revoked reason=replaced`
  (`server/job_grants.go#agentAPI.handleGrants`). The answer is 201 with the job and the grant's id
  (`server/job_grants.go#agentAPI.handleGrants`).

### Ending a grant

- `DELETE .../grants/{gid}` sets `revoked`, adds a `revoked` event and logs `audit: grant_revoked`;
  revoking an already revoked grant changes no grant, but the audit line is still written and the
  answer is 200 (`server/job_grants.go#agentAPI.handleGrants`).
- Every grant of a job ends when the job gets another agent or is finished, logged with reason
  `agent_changed` or `job_finished` (`server/job_routes.go#agentAPI.handleJob`, `#agentAPI.giveJob`,
  `#revokeGrants`, `server/job_finish.go#agentAPI.finishLedger` for `job finish`), and when an
  unfinished job is removed (`job_removed`, `server/job_routes.go#agentAPI.handleJob`).
- A grant is in force only while not revoked, the job unfinished, the job's agent the one it was
  pinned to, a bash prefix still accepted by the rules, and before it expires
  (`server/agent_delegate.go#grantInForce`). Expiry changes nothing stored; it is checked at each
  use.
- When the job ledger opens, every unexpired bash grant the rules refuse is revoked with reason
  `rules_changed`, `by=server` (`server/job_store.go#jobStore.revokeRefusedGrants`).

### Answering a dialog under a grant (`answer --delegated`)

- Only the CLI may ask, on the local socket or from the Termote that reaches this machine, and it
  names no option; otherwise 400 `invalid_request` (`server/agent_input.go#agentAPI.handleAnswer`).
  An answer from a desktop notification is never a delegated one
  (`server/agent_input.go#agentAPI.handleAnswer`).
- Under the pane's lock, a question held for Claude Code's hook is refused as `unparsed`; the
  session and screen are read again and the `promptId` must be the dialog on screen now, else 409
  `prompt_changed` (`server/agent_input.go#agentAPI.handleAnswer`,
  `server/agent_delegate.go#agentAPI.delegatedAnswer`).
- The server refuses with 409 `delegation_out_of_scope` and a `reason`, sending no key, unless all
  of these hold (`server/agent_delegate_rules.go#refuseDelegation`,
  `server/agent_delegate.go#agentAPI.checkDelegation`):

| Check                                                                                           | Reason when it fails                   | Source                                                                   |
| ----------------------------------------------------------------------------------------------- | -------------------------------------- | ------------------------------------------------------------------------ |
| The agent is Claude Code                                                                        | `not_claude`                           | `server/agent_delegate.go#agentAPI.checkDelegation`                      |
| A permission dialog with a known header (`Bash command`, `Edit file`, `Write file`, ...)        | `unparsed`                             | `server/agent_delegate.go#delegateHeaders`, `#agentAPI.checkDelegation`  |
| Exactly one option labelled `Yes`                                                               | `no_yes`                               | `server/agent_delegate.go#agentAPI.checkDelegation`                      |
| No subagent of the session runs                                                                 | `subagent`                             | `server/agent_delegate.go#agentAPI.checkDelegation`                      |
| Exactly one tool call waits in the transcript, and the header names its tool                    | `unparsed`, `pending_many`, `mismatch` | `server/agent_delegate.go#agentAPI.checkDelegation`                      |
| Bash: input only `command`, `description`, `timeout`                                            | `input_keys`                           | `server/agent_delegate.go#delegateBashKeys`, `#agentAPI.checkDelegation` |
| Bash: the command passes the rules and equals the command on screen                             | rule code, `mismatch`                  | `server/agent_delegate.go#agentAPI.checkDelegation`                      |
| Bash: it equals a grant's prefix or starts with it plus a space, and no later word is an option | `no_grant`, `option`                   | `server/agent_delegate_rules.go#checkDelegateCommand`, `#optionLike`     |
| Bash, a tool program: its files stay in the grant's folder                                      | tool code                              | `server/agent_delegate.go#agentAPI.checkDelegation`                      |
| Edit: an absolute clean path inside the grant's folder, equal to the path on screen             | `mismatch`, `denied_path`              | `server/agent_delegate.go#agentAPI.checkDelegation`                      |
| Edit: not a denied path, file, hook or a file under `core.hooksPath`                            | the check's code                       | `server/agent_delegate.go#agentAPI.checkDelegation`                      |

- Only grants in force, of the dialog's kind, whose pinned agent is the one the pane runs now
  (`server/agent_delegate.go#agentAPI.grantsFor`).
- When a grant covers it, the server picks the `Yes` option and answers once
  (`server/agent_input.go#agentAPI.handleAnswer`). Once the key is sent, the use is kept on the
  grant (at most 50, the newest; the command cut to 4096 characters), a `delegated` event goes on
  the job, and the log gets `audit: dialog_delegated` with the SHA-256 of command and path, never
  the command (the edit's `path` and `confirmed` are logged in clear,
  `server/agent_delegate.go#agentAPI.recordDelegation`)
  (`server/agent_input.go#agentAPI.handleAnswer`,
  `server/agent_delegate.go#agentAPI.recordDelegation`, `server/job_grants.go#maxGrantUses`,
  `server/agent_delegate_rules.go#maxGrantCommand`).
- The CLI prints "Answered the dialog of ... under the user's grant: Yes, this once" on success; on
  `delegation_out_of_scope` it prints the dialog and "No grant of the user covers this dialog
  (<reason>); nothing was answered: ask the user", exit 9 (`server/cli_agents.go#cli.agentsAnswer`,
  `#agentsExitNotDelegated`).

## States

A grant is **in force**, **expired** (past `expires`, nothing stored changes) or **revoked** (has a
`revoked` time) (`server/job_grants.go#grant`, `server/agent_delegate.go#grantInForce`). It never
comes back from revoked.

## Permissions

`canGrant` is true only for a request that is not on the local socket, comes with the full role, and
is a password session or a paired device, or comes over the bridge from a browser signed in on the
Termote that reaches this machine (`server/job_grants.go#canGrant`). For a request over the bridge,
`canGrant` checks this server's role plus the origin `password` or `device`, not the origin device's
own role (`server/job_grants.go#canGrant`, `server/agent_input.go#signedInBrowserOrigin`). Every
other bridge request is refused with 403 `machine_forbidden` before any handler; the machine proxy
forwards `jobs/{id}/grants*` for the machine to decide
(`docs/security-invariants/agents.md#security-invariants-agents`).

| Role                                                    | May                    | May not                                                                                                                                    |
| ------------------------------------------------------- | ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| Browser, password session or full paired device         | Give and revoke grants | Give one to a finished job or one without a running agent                                                                                  |
| View-only device                                        | Nothing                | Write role required first (`server/job_grants.go#agentAPI.handleGrants`)                                                                   |
| CLI (local socket, or `originCLI` from another Termote) | Answer `--delegated`   | Give or revoke a grant: 403 `grant_pwa_only` (`server/job_grants.go#errGrantPWAOnly`, `#agentAPI.handleGrants`)                            |
| Basic auth, no sign-in                                  | Nothing here           | Answer `--delegated` (400 `invalid_request`, `server/agent_input.go#agentAPI.handleAnswer`); give or revoke a grant (403 `grant_pwa_only`) |

The job list tells the PWA `canGrant` for the request (`server/job_routes.go#agentAPI.listJobs`),
and the sheet gives only when it is true, the job is unfinished and has an agent
(`pwa/src/components/job-grant-sheet.tsx#canGive`).

## Validation and messages

| Code                      | Status | When                                                                                                                  |
| ------------------------- | ------ | --------------------------------------------------------------------------------------------------------------------- |
| `grant_pwa_only`          | 403    | Not a signed-in browser (`server/job_grants.go#errGrantPWAOnly`)                                                      |
| `grant_invalid`           | 400    | Prefix refused (`(<rule>)`) or bad bots (`server/job_grants.go#invalidGrant`)                                         |
| `grant_outside_worktree`  | 409    | Edit grant while the agent is outside the worktree (`server/job_grants.go#errGrantOutsideWorktree`)                   |
| `grant_not_found`         | 404    | Revoke of an unknown grant id (`server/job_grants.go#agentAPI.handleGrants`)                                          |
| `delegation_out_of_scope` | 409    | No grant covers the dialog, with `reason` (`server/agent_delegate_rules.go#refuseDelegation`)                         |
| `prompt_changed`          | 409    | The dialog on screen is no longer the one named (`server/agent_delegate.go#agentAPI.delegatedAnswer`)                 |
| `invalid_request`         | 400    | `--delegated` not from the CLI, with a choice, or from a notification (`server/agent_input.go#agentAPI.handleAnswer`) |

Other refusals ("the job's agent does not run", "a grant lasts 1 minute to 24 hours", "a grant to
edit files needs the job's worktree") come as the job ledger's invalid-input error with that text
(`server/job_grants.go#agentAPI.handleGrants`, `#newGrant`), and so do "the job changed: look at it
again" (`server/job_grants.go#agentAPI.handleGrants`), the tool-folder refusals
(`server/job_grants.go#agentAPI.handleGrants`) and the kind refusal
(`server/job_grants.go#newGrant`).

## Data touched

- The job ledger `jobs.json` in the state dir's `jobs` folder: each job's `grants`, with uses and
  events (`server/job_store.go#jobsFile`, `server/main.go#runServe`).
- The server log: `audit: grant_created`, `grant_revoked`, `dialog_delegated`, `dialog_answer`.

## Known limits

- Only Claude Code dialogs are answered under a grant
  (`server/agent_delegate.go#agentAPI.checkDelegation`).
- A dialog for two tool calls of one message is refused (`pending_many`,
  `server/agent_delegate.go#agentAPI.checkDelegation`).
- A bash grant runs code the agent can edit: a test or build command runs the project's own files
  (`website/src/content/docs/usage/orchestrator.mdx#grants-for-permission-dialogs`).

## Open questions

- The "Dialog delegation" entry in `docs/security-invariants/agents.md#security-invariants-agents`
  says a grant is "a bash prefix the command rules accept or 'edit'" and that `replaced` is logged
  for a `ci` grant, while the code also has `review` grants with bot logins and replaces those too
  (`server/job_grants.go#agentAPI.handleGrants`, `#newGrant`). Should the entry name the `ci` and
  `review` kinds? (Lam Ngoc Khuong)
- The user doc's "Grants for permission dialogs" names only the run and edit kinds
  (`website/src/content/docs/usage/orchestrator.mdx#grants-for-permission-dialogs`); `ci` and
  `review` grants are described later under "Pull requests and CI". Is that split intended? (Lam
  Ngoc Khuong)
- A grant answered once but whose dialog was not seen to close still records a use
  (`server/agent_input.go#agentAPI.handleAnswer`). Should the PWA show such a use differently? (Lam
  Ngoc Khuong)
