---
title: "Worktrees"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-31
---

# Worktrees

A group whose first pane works in a git repository can open git worktrees of that repository as
groups of their own: a new branch checked out in its own folder, with its own terminals, beside the
main checkout. It is for a user who runs several agents on several branches of one repository at
once, each in its own checkout. A repository can also have a worktree setup: files copied or linked
from the main checkout into each new worktree, commands run after it is made, and commands run
before it is removed. An agent may read that setup or propose a new one from the command line; only
the user applies it, in the PWA.

## Where it is reached

| Entry point                                                                                       | Who                                          | Note                                                                                                                                   |
| ------------------------------------------------------------------------------------------------- | -------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| **New worktree**, **Open worktree**, **Remove worktree** in a group's **⋯** menu                  | Full-access device                           | `website/src/content/docs/usage/sessions.mdx` "Worktrees"                                                                              |
| The bin on a row of **Open worktree**                                                             | Full-access device                           | `pwa/src/components/worktree-dialog.tsx#WorktreeDialog`; the list stays open                                                           |
| **Setup** in the worktree dialog: read the form, Suggest ignored files, Log                       | Any full client                              | `server/worktree_setup_routes.go#worktreeSetupAPI.readGuard`                                                                           |
| **Setup**: save the form, Rerun setup, apply a proposal                                           | Password sign-in or full paired device       | `server/worktree_setup_routes.go#worktreeSetupAPI.changeGuard`                                                                         |
| `GET`/`POST /api/mux/worktrees`, `POST /api/mux/worktrees/open`, `DELETE /api/mux/worktrees/{id}` | Same, through the API                        | `server/mux_worktrees.go#registerWorktreeRoutes`                                                                                       |
| `GET /api/mux/worktrees/{id}/nested-repos`, read by the Remove dialog                             | Full-access device                           | `server/worktree_nested_repos.go#worktreeAPI.handleNestedRepos`                                                                        |
| `termote worktree-setup show [--workspace <id>] [--json]`                                         | An agent or the user on the server's machine | `server/cli_worktree_setup.go#worktreeSetupUsage`                                                                                      |
| `termote worktree-setup propose [--workspace <id>] <json \| ->`                                   | Same                                         | Proposal applied in the PWA (`server/worktree_setup_proposal.go`)                                                                      |
| `termote agents start --worktree <branch>` and `agents job finish --remove-worktree`              | Orchestrator agent                           | Make and remove worktrees too; see [Orchestrator agents CLI](orchestrator-agents-cli.md) and [Orchestrator jobs](orchestrator-jobs.md) |

## Behaviour

### Which backends

- Herdr 0.9.2 or later makes and removes worktrees itself, over its own RPC
  (`server/mux_herdr.go#herdrWorktreesMin`, `#herdrCanWorktrees`, `#herdrMux.CreateWorktree`,
  `#herdrMux.RemoveWorktree`).
- Herdr keeps the folder a workspace's repository had when it was opened. Once that folder is renamed or
  moved, Termote lists, creates and opens from the folder of the workspace's first pane instead
  (`server/mux_herdr.go#herdrMux.callWorktree`), and answers `worktree_folder_moved` when that is in no
  repository.
- tmux (psmux on Windows), Zellij and herdr-core: Termote runs git itself and opens or closes the
  group through the backend (`server/git_worktree_mux.go#gitWorktreeMux`, `#gitWorktreeBackend`).
- Any other backend, or an older Herdr, answers 501 `unsupported`
  (`server/mux_worktrees.go#errWorktreeUnsupported`, `#worktreeAPI.supported`). See [Mux backends](mux-backends.md).

### Listing

- The list names the repository's worktrees, the groups showing each, and up to 500 of its local
  branches, newest commit first (names the server refuses as branches are dropped), as bases for a
  new branch (`server/mux_worktrees.go#worktreeAPI.handleList`, `#worktreeAPI.branches`).
- A view-only client gets no worktree's folder and no setup state
  (`server/mux_worktrees.go#worktreeAPI.handleList`).

### New worktree

- The client sends the group, a branch, an optional base and an optional group name
  (`server/mux_worktrees.go#worktreeAPI.handleCreate`).
- The branch must pass git's own rules and more: no space, control, bidi or zero-width character, at
  most 255 bytes, so a name cannot pose as another in a confirmation
  (`server/mux_worktrees.go#validBranchName`, `#maxBranchName`). The base is empty, `HEAD`, or a
  branch name (`server/mux_worktrees.go#validBase`).
- A branch that exists is checked out as it is. When the client also sent a base, the server answers
  `branch_exists` rather than ignore the base (`server/mux_worktrees.go#worktreeAPI.createChecks`).
- A branch whose name is a folder of another (`test` and `test/x`) is refused with `branch_clash`
  (`server/mux_worktrees.go#worktreeAPI.createChecks`, `#branchClash`).
- On tmux, Zellij and herdr-core the folder is `~/.termote/worktrees/<repo>/<slug>`, or
  `~/.herdr/worktrees/<repo>/<slug>` for herdr-core, and under the container's workspace in a
  container (`server/git_worktrees.go#worktreeBase`, `#worktreeBaseFor`). The slug is the branch
  with each run of characters other than letters, digits, `.`, `_` and `-` made one `-`
  (`server/git_worktrees.go#branchSlugRe`, `#branchSlugFor`). A folder that exists, or one under a
  denied folder, is refused (`server/git_worktrees.go#newWorktreePath`); so is a folder on the way
  that is a symlink, a junction or not a plain directory, and a target inside the repository's git
  directories (`server/git_worktrees.go#checkWorktreeTarget`). The source group must not itself show
  a linked worktree: `linked_source` (`server/git_worktree_mux.go#gitWorktreeMux.CreateWorktree`).
- The repository's folder under that base is made for the current user only, 0700
  (`server/git_worktrees.go#makeWorktreeParent`).
- git runs with hooks and filters off: a Git LFS repository gets pointer files
  (`server/git_worktrees.go#addWorktree`, `server/files_root.go#gitRunner.argv`,
  `#gitRunner.repoOverrides`). A failed checkout removes the new folder again
  (`server/git_worktrees.go#addWorktree`).
- The group is named after the label, or the slug with `.` made `-`, at most 64 bytes; a name the
  backend would refuse is `invalid_name`, checked before anything is made, and herdr-core gets no
  name (`server/git_worktree_mux.go#gitWorktreeMux.groupName`). When the checkout is made but the
  group does not open, the answer is `open_failed` and **Open worktree** recovers it
  (`server/git_worktree_mux.go#gitWorktreeMux.openGroup`).

### One change at a time

Every create, open and remove, from the routes or from a job finish, takes one server-wide slot,
waiting a short while; otherwise `busy` (`server/mux_worktrees.go#worktreeSlot`, `#newWorktreeSlot`,
`#worktreeAPI.acquire`). A change keeps running when the client leaves, up to 60 seconds for a
create or remove and the mux timeout for an open (`server/mux_worktrees.go#worktreeTimeout`,
`#worktreeLockWait`, `#worktreeCallTimeout`, `#worktreeAPI.handleCreate`, `#worktreeAPI.handleOpen`,
`#worktreeAPI.handleRemove`, `#worktreeAPI.acquire`).

### Remove worktree

- The client must send the folder and branch it confirmed; nothing is removed unless the group still
  shows that linked checkout, else `changed` or `not_linked`
  (`server/mux_worktrees.go#worktreeAPI.handleRemove`, `#worktreeAPI.confirmed`,
  `#confirmedWorktree`).
- A worktree that holds the binary this server runs (a dev shim there ran `termote start`) is
  refused with `worktree_runs_termote`, before the teardown: removed, the service could not start
  again (`server/mux_worktrees.go#runningExe`, `#runsFromTree`, `#worktreeAPI.handleRemove`).
- Without `force`, a worktree with uncommitted or untracked changes is refused with `dirty`; links
  the setup made do not count as changes and are removed first, never their targets
  (`server/mux_worktrees.go#worktreeAPI.handleRemove`, `#worktreeAPI.dropSetupLinks`).
- **Open worktree** lists a bin on each row, always shown, and keeps Setup and Cancel in view under a long
  list (`pwa/src/components/worktree-dialog.tsx#WorktreeDialog`). An open worktree goes through its own group,
  as from its menu. One no group shows is sent with `closed: true` through a group of its repository, which
  stays: Termote's own git removes it on every backend, Herdr included, and opens nothing
  (`server/worktree_closed.go#confirmedClosed`, `#worktreeAPI.removeClosed`). The list marks those
  `removable`, for a full client only, so the PWA offers no bin for one a server cannot remove
  (`server/worktree_closed.go#Worktree.removable`).
- A closed one is refused with `changed` once a group shows it, and with `worktree_occupied`, `force` too,
  while a pane of any group works in its folder, before the teardown and again before the delete
  (`server/worktree_closed.go#worktreeAPI.notOccupied`).
- On tmux, Zellij and herdr-core every group working there closes first, then the folder is deleted,
  ignored files included; the branch stays. On Windows the delete waits for the closed group's
  programs to let go of the folder, else `in_use` and nothing is deleted
  (`server/git_worktree_mux.go#gitWorktreeMux.RemoveWorktree`).

- Before the user can press Remove, the dialog names the git repositories of their own in the worktree's
  ignored folders (a clone, a demo, another linked worktree) and says they are deleted: their files, and any
  git history stored inside the deleted folder, commits never pushed included (a linked worktree's history
  stays in its own repository, when that one is elsewhere). git calls the worktree clean, and Herdr removes them without a word too. The
  second question, for a worktree with changes, names them again
  (`pwa/src/components/worktree-dialog.tsx#NestedReposNote`, `#RemoveConfirm`, `#ForceConfirm`,
  `server/worktree_nested_repos.go#worktreeAPI.handleNestedRepos`, `#listNestedRepos`).
- It shows ten names and counts the rest; the server sends at most 20 and the total
  (`pwa/src/components/worktree-dialog.tsx#MAX_REPOS_SHOWN`,
  `server/worktree_nested_repos.go#nestedReposShown`). Nothing inside a repository is read.
- When the read fails, runs out of time, is cut short, meets a folder git cannot open, or the server is too
  old to answer it, the dialog
  says it could not check (or that there may be more), and Remove works all the same
  (`pwa/src/hooks/use-mux-api.ts#listNestedRepos`, `server/worktree_nested_repos.go#nestedReposTimeout`,
  `#worktreeAPI.waitNestedRepos`, `server/files_root.go#gitCall.warned`).
  When there is something to warn about, Enter does not press Remove.

### Worktree setup: what it holds

- Per repository, keyed by the main checkout's real path, kept in `<stateDir>/worktree-setup`, never
  in the repository (`server/worktree_setup_store.go#worktreeSetupKey`, `#worktreeSetupStore`).
- Copy (up to 100 items), symlink (up to 20), setup, teardown and check commands (up to 20 each, 4096 bytes
  each), timeouts in minutes: setup 10 by default, up to 60; teardown 5, up to 30; check 20, up to 60
  (`server/worktree_setup_store.go#worktreeSetupFile`, `#worktreeSetupConfig`). At most 200
  repositories (`server/worktree_setup_store.go#maxSetupRepos`, `#errSetupTooMany`).

### Worktree setup: when it runs

- After a create, the copies and links are made before the create answers and the commands after; a
  setup failure never fails the create (`server/mux_worktrees.go#worktreeAPI.startSetup`).
- A copy is a regular file of at most 8 MiB, written only where nothing is there yet, its mode kept
  (`server/worktree_setup_copy.go#copySetupFile`, `server/job_finish_env.go#maxEnvCompare`).
- Commands run one after another and stop at the first failure
  (`server/worktree_setup_run.go#runSetupCommands`). They get `WORKTREE_BRANCH`, `WORKTREE_PATH`,
  `WORKTREE_NAME`, `WORKTREE_SLUG`, `REPO_PATH`, `REPO_NAME` and `WORKTREE_PORT`, a port from 10000
  to 19999 drawn from the branch, and none of the `TERMOTE_*` or `GIT_*` variables
  (`server/worktree_setup_run.go#setupPort`, `#setupEnv`).
- Teardown runs before a remove, in the worktree the client confirmed
  (`server/mux_worktrees.go#worktreeAPI.handleRemove`).
- Check commands run only in the worktree of a job whose approved run asks for it, once its agent says it
  is done; they copy and link nothing, and never count as the worktree's setup
  (`server/worktree_setup_hooks.go#worktreeSetup.startCheck`).
- The form shows the check only when the server says it keeps one
  (`pwa/src/utils/worktree-setup.ts#emptySetup`); a save or a proposal that names none keeps the one there
  (`server/worktree_setup_store.go#worktreeSetupConfig.keepCheck`).
- **Rerun setup** runs it again in a worktree the server lists; it is refused with `setup_running`
  while a setup, teardown or check of that worktree runs
  (`server/worktree_setup_routes.go#worktreeSetupAPI.handleRerun`,
  `server/worktree_setup_registry.go#errSetupRunning`, `#worktreeSetupRuns.start`).

### Worktree setup: who changes it

- Reading the setup, its runs and logs, and suggesting ignored files (names only, nothing read) need
  a full client, same-site (`server/worktree_setup_routes.go#worktreeSetupAPI.readGuard`,
  `#worktreeSetupAPI.handleSuggest`, `#worktreeSetupAPI.handleRun`, `#worktreeSetupAPI.handleLog`).
- Changing it, rerunning it, and applying or dismissing a proposal need a browser that may give a
  grant: signed in with the password or a full paired device, here or through a Termote that has
  this one as a machine. Never the local socket, Basic auth or a server without sign-in:
  `worktree_setup_pwa_only` (`server/worktree_setup_routes.go#worktreeSetupAPI.changeGuard`,
  `server/worktree_setup_store.go#errSetupPWAOnly`).

### The `worktree-setup` CLI

- `show` prints the setup of a workspace's repository; `propose` sends a new one. The workspace is
  `--workspace`, else this pane's, else the one whose folder holds the current folder; no path is
  ever sent (`server/cli_worktree_setup.go#cli.worktreeSetupGroup`).
- A proposal is JSON with only the setup's fields; an unknown field or a second JSON value is
  refused, and so is one over 64 KiB (`server/cli_worktree_setup.go#parseWorktreeSetupJSON`,
  `server/worktree_setup_store.go#worktreeSetupBody`).
- The server takes a proposal only over its local socket, so only from the CLI on its own machine;
  TCP and the machine bridge get `cli_only`
  (`server/worktree_setup_proposal.go#worktreeSetupAPI.postProposal`).
- With a machine open, the page shows that machine's proposal, names the machine, and applies it
  there (`pwa/src/components/worktree-setup-proposal-bar.tsx#WorktreeSetupProposalBar`).
- One proposal is kept for the whole server, in memory, for 15 minutes; a new one replaces it
  (`server/worktree_setup_proposal.go`, `server/settings_proposal.go#settingsProposalTTL`).
- The PWA shows it beside the setup it replaces, every command whole: a long one wraps instead of
  running past the edge of the screen
  (`pwa/src/components/worktree-setup-diff-dialog.tsx#SetupDiffTable`); applying needs the same grant as a change. It is
  refused with `proposal_gone` once replaced or expired, with `client_too_old` when it changes the check and the
  page is too old to show it, and with `worktree_setup_conflict` when the
  setup changed since (`server/worktree_setup_proposal.go#worktreeSetupAPI.handleProposalApply`,
  `server/worktree_setup_store.go#worktreeSetupStore.put`).

## Permissions

| Role                                                                | May                                                                            | May not                                                                                                                                                                                                          |
| ------------------------------------------------------------------- | ------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Password sign-in or full paired device                              | Create, open, remove; read, change, rerun the setup; apply a proposal          | Remove a worktree other than the one confirmed                                                                                                                                                                   |
| Full client without a grant (local socket, Basic auth, `--no-auth`) | Create, open, remove; read the setup, its runs and logs; suggest ignored files | Change it or rerun it (`server/worktree_setup_routes.go#worktreeSetupAPI.changeGuard`)                                                                                                                           |
| View-only device                                                    | See the list without folders or setup states                                   | Create, open, remove (`server/mux_worktrees.go#worktreeAPI.handleCreate`, `#worktreeAPI.handleOpen`, `#worktreeAPI.handleRemove`); read the setup (`server/worktree_setup_routes.go#worktreeSetupAPI.readGuard`) |
| The CLI on the server's machine                                     | `worktree-setup show`, `propose`                                               | Change or run a setup                                                                                                                                                                                            |

## Validation and messages

Worktree codes: `unsupported`, `invalid_name`, `invalid_request`, `not_found`, `not_git`,
`linked_source`, `not_linked`, `changed`, `branch_exists`, `branch_clash`, `ambiguous`,
`create_failed`, `open_failed`, `dirty`, `in_use`, `busy`, `unknown`, `worktree_failed`,
`worktree_folder_moved`, `worktree_runs_termote` (`server/mux_worktrees.go#errWorktreeUnsupported`),
`worktree_occupied` (`server/worktree_closed.go#errWorktreeOccupied`). Setup codes:
`worktree_setup_unavailable`, `newer_format`, `busy`, `too_many`, `too_large`,
`worktree_setup_pwa_only`, `invalid_worktree_setup`, `worktree_setup_conflict`
(`server/worktree_setup_store.go#errSetupUnavailable`), `setup_running`
(`server/worktree_setup_registry.go#errSetupRunning`), `proposal_gone`
(`server/worktree_setup_proposal.go#errSetupProposalGone`), `cli_only`
(`server/worktree_setup_proposal.go#worktreeSetupAPI.postProposal`), `worktree_setup_none`, `not_found`,
`invalid_request` (`server/worktree_setup_routes.go#errSetupNone`, `#errSetupRunGone`,
`#errSetupInvalid`). git's own text is logged, never answered
(`server/git_worktrees.go#removeWorktree`).

## Data touched

- Linked worktree folders under the worktree base, and the repository's worktree list and branches.
- `<stateDir>/worktree-setup` (setups) and the setup runs' logs (`docs/key-files.md`,
  `server/worktree_setup_log.go`).
- Groups of the backend: opened on create and open, closed on remove.
- A pull request trigger's job with a worktree: made from the trigger's base, fetched first into
  `<remote>/<base>` ([job-automation.md](job-automation.md) "Pull request triggers", `server/base_fetch.go`).
  Older builds made review worktrees, detached, under `~/.termote/pr-worktrees`; Termote no longer makes,
  tears down, sets up or removes them there (`inLegacyPRTrees`). Remove them by hand: the folder is not a worktree
  itself, so from each repository list them (`git worktree list`), run `git worktree remove <path>` for each one
  under it (`--force` when it still holds `TERMOTE_REVIEW.md` or another untracked file), then delete the empty
  folders left.

## Known limits

- In a container, git records the container's path; git on the host sees such a worktree as
  prunable (`website/src/content/docs/usage/sessions.mdx` "Worktrees").
- With Herdr, creating and removing run git with the user's own config and hooks; the
  herdr-worktree-setup plugin may also set up each new worktree, which Termote only warns about
  (`server/worktree_setup_herdr.go`, `website/src/content/docs/usage/sessions.mdx` "Setup and teardown").
- With Herdr, when a workspace already had worktrees before its repository's folder was renamed, the next
  one created or opened also opens a second workspace of the main checkout: Herdr keeps the first under the old
  folder. The worktrees made before the rename need `git worktree repair`, run in the repository.
- Setup commands run the branch's own code with the user's rights
  (`website/src/content/docs/usage/sessions.mdx#setup-and-teardown`).

- The Remove dialog names no bare repository in an ignored folder (git lists its files as plain ignored
  ones), and none made after the dialog looked. One in a folder git does not ignore counts as an untracked
  change, so it is asked about a second time, but not named
  (`server/worktree_nested_repos.go#listNestedRepos`).

## Open questions

- The user doc ("Setup and teardown") says "a view-only device sees the states, not the commands or
  the logs", but a view-only client gets no setup state anywhere: the list sends none
  (`server/mux_worktrees.go#worktreeAPI.handleList`), and runs and logs need a full client
  (`server/worktree_setup_routes.go#worktreeSetupAPI.handleRun`, `#worktreeSetupAPI.handleLog`).
  Which is intended? (Lam Ngoc Khuong)
- The copy size limit of a setup reuses the job finish's `.env` comparison limit
  (`server/worktree_setup_copy.go#copySetupFile`, `server/job_finish_env.go#maxEnvCompare`). Should
  the two limits stay tied together? (Lam Ngoc Khuong)
