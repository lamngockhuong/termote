---
title: "Tasks"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Tasks

The Tasks view lists what the pane's folder offers to run: the scripts of its `package.json`, the
targets of its Makefile, the standard tasks of other build tools (Gradle, Maven, Cargo, Go, just
and others), and commands the user saved. **Run** starts one in a tab of its own, at that folder,
by typing its command into the tab's shell. When the run is over, **Send to agent** passes its
output to a coding agent. It is for a user who would otherwise type `pnpm run test` or `make build`
on a phone keyboard, and then copy the failure out of the terminal for the agent.

## Where it is reached

| Entry point                                            | Who                   | Note                                                                                                        |
| ------------------------------------------------------ | --------------------- | ----------------------------------------------------------------------------------------------------------- |
| **Tasks** view of a pane                               | Full-access device    | Offered only when the backend runs tasks and the device can write (`pwa/src/app-views.ts#APP_VIEWS`)        |
| **Settings > Tasks** and the **+** beside **My tasks** | Full-access device    | The user's own tasks; see [Settings](settings.md)                                                           |
| `GET /api/mux/panes/{id}/tasks`                        | Same, through the API | The list (`server/tasks.go#registerTaskRoutes`, `#tasksAPI.handleList`)                                     |
| `POST /api/mux/panes/{id}/tasks/run`                   | Same                  | Runs one (`server/tasks.go#registerTaskRoutes`, `server/tasks_run.go#tasksAPI.handleRun`)                   |
| `GET /api/mux/tasks/runs/{runId}`                      | Same                  | The run's state (`server/tasks.go#registerTaskRoutes`, `server/tasks_run_state.go#tasksAPI.handleRunState`) |
| `/api/mux/tasks`, `/api/mux/tasks/{id}`                | Same                  | Read, add, change, delete the user's tasks (`server/task_routes.go#registerUserTaskRoutes`)                 |

Termote's own update and the terminal backend's update also run as tasks of their own kind, in no
folder's list (`server/tasks_run.go#taskKindTermote`, `#taskNameUpdate`, `#taskNameMuxUpdate`); they
belong to [Self-update](self-update.md).

## Behaviour

### Which folder

The folder is the root Files uses: the top of the git repository the pane is in, else the pane's
folder (`server/tasks.go#registerTaskRoutes`, `#tasksAPI.start`). See [Files and Changes](files-and-changes.md).

### What is listed

- Nothing runs to list the tasks. The server reads the files through `os.Root`, skipping any path
  Files never serves (`server/tasks.go#tasksAPI.discover`, `#tasksAPI.discoverRoot`).
- **Scripts**: the `scripts` of `package.json`, in the file's order, each naming its `pre<name>` and
  `post<name>` scripts (`server/tasks_discover.go#parsePackageJSON`, `#withHooks`). The package
  manager is the one the `packageManager` field names, else the one whose lock file is in the
  folder, else npm (`server/tasks_discover.go#detectPackageManager`).
- **Make targets**: from the file make would read (`GNUmakefile`, `makefile`, then `Makefile`), only
  targets written out. `.PHONY` and other special targets, pattern rules and names built from
  variables are left out (`server/tasks_discover.go#makefileNames`).
- **Other tools**: one section per tool whose file is in the folder, in a fixed order
  (`server/tasks.go#paneTasks.ToolGroups`, `server/tasks_tools.go`).
- **My tasks**: the user's saved tasks, the same in every pane
  (`server/tasks.go#tasksAPI.discoverRoot`).
- The last run of each task in this folder, so every device shows the same status
  (`server/tasks.go#paneTasks.Runs`, `#tasksAPI.handleList`).

### What is left out

- A name a shell would read differently: a name must start with a letter or digit and hold only
  letters, digits and `: _ . @ / + -`, at most 100 characters. Names left out are counted, and the
  list says how many (`server/tasks_discover.go#taskNameRe`, `server/tasks.go#paneTasks.Skipped`).
- Past 500 scripts, or 500 targets (`server/tasks_discover.go#maxTaskItems`).
- A `package.json` or Makefile larger than 1 MiB, or a TOML file larger than 256 KiB, is not read,
  and is named in the list (`server/tasks_discover.go#maxTaskFile`,
  `server/tasks_tools_toml.go#maxTaskTOML`, `server/tasks.go#paneTasks.TooLarge`). A file that
  cannot be read as its tool's is named too (`server/tasks.go#paneTasks.Unreadable`).

### Running a task

- The client names the task by kind and name, or by id for a saved task, never by its command. The
  server reads the folder again and refuses a task it no longer finds, 404 `task_not_found`
  (`server/tasks_run.go#taskRunRequest`, `#tasksAPI.resolve`).
- A request whose folder is no longer the pane's root is answered 409 with the new root
  (`server/tasks_run.go#tasksAPI.handleRun`).
- The tab is named `task:<name>`, or `task:<tool>:<name>` for another tool's task, and opens at the
  folder in the pane's group (`server/tasks_run.go#tasksAPI.run`).
- The line typed is `<package manager> run <name>`, `make <name>`, the tool's program with its
  arguments, or for a saved task `eval` of the command (`Invoke-Expression` in PowerShell), each
  name quoted for the shell (`server/tasks_shell.go#taskCommand`).
- The command runs between two marker lines that carry a random code for this run; the end marker
  carries the exit status (`server/tasks_shell.go#buildTaskLine`, `#taskExitRe`, `#parseTaskExit`).
- Each run writes one `audit: task-run` line with the kind and name, or id
  (`server/tasks_run.go#tasksAPI.handleRun`).

### Running again, and two devices at once

- When the last run's tab still exists, its shell is the same one and it waits at its prompt, the
  task runs in that tab again; a half-typed line there is cleared first
  (`server/tasks_run.go#tasksAPI.run`, `#tasksAPI.typeTask`).
- When the last run still runs, the server answers 409 `task_running` with its tab; the user may ask
  for a new tab instead (`server/tasks_run.go#tasksAPI.run`, `#tasksAPI.handleRun`).
- Each task holds a lock from looking up its last run until the new one is typed, so two devices
  pressing Run at once open one tab (`server/tasks_run.go#taskRuns.lockKey`).
- Typing holds the pane's input lock that the agent routes use, so nothing else types in between
  (`server/tasks_run.go#tasksAPI.typeTask`).

### Shells

- Supported: `bash`, `zsh`, `sh`, `dash`, `ash`, `ksh`, `mksh`, `yash`, `fish` and PowerShell 7
  (`pwsh`). Any other shell is refused with `unsupported_shell`, since its quoting and exit status
  are unknown (`server/tasks_shell.go#shellPOSIX`, `server/tasks_run.go#errTaskShell`).
- A new tab's shell gets up to 15 seconds to draw its prompt; still busy, the run is refused with
  `shell_busy` and the tab is kept for the next Run (`server/tasks_run.go#taskNewShellWait`,
  `#tasksAPI.run`, `#waitTaskShell`).
- psmux on Windows lists and runs no tasks (`server/tasks.go#tasksAPI.handleList`,
  `server/mux_tmux_tasks.go#runsTasks`, `#tmuxMux.NewTaskTab`).

### The run's state

- A run is `running`, `exited` with a status, `ended` (the shell came back without the end marker),
  or `gone` (the tab was closed) (`server/tasks_run_state.go#taskStateRunning`).
- The markers are a hint: a program in the same terminal could print one
  (`server/tasks_run_state.go#tasksAPI.check`).
- Runs are kept in memory: at most 200, for 24 hours; a restart forgets them and the client shows
  the last state as unknown (`server/tasks_run.go#maxTaskRuns`, `#taskRunTTL`, `#taskRuns`).

### Send to agent

- The browser takes the run's output between its own two markers only
  (`pwa/src/utils/task-failure-message.ts#taskRunOutput`), writes hidden characters out as
  `⟨U+XXXX⟩` (`pwa/src/utils/task-failure-message.ts#revealHidden`), and keeps the end of the
  message, dropping earlier lines, to fit 16 KB
  (`pwa/src/utils/task-failure-message.ts#MAX_TASK_MESSAGE_BYTES`, `#taskFailureMessage`).
- It reads 400 lines of the tab by default; the user can pick 100 to 5000
  (`pwa/src/hooks/use-settings.ts#TASK_HISTORY_LINES_MIN`, `#TASK_HISTORY_LINES_MAX`,
  `#TASK_HISTORY_LINE_CHOICES`).
- The message goes to the agent through the Chat view's send
  (`pwa/src/components/tasks-view.tsx#send`); see [Chat view](chat-view.md).

### The user's own tasks

- Name up to 64 characters, unique (else 409 `name_taken`), command of one line up to 4096 bytes, at
  most 100 tasks; no control or hidden character (`server/task_store.go#maxTasks`, `#maxTaskName`,
  `#maxTaskCommand`, `#errTaskNameTaken`, `#validateTask`). A request body over 16 KiB is 413
  `too_large` (`server/task_store.go#taskBody`, `#errTasksTooLarge`).
- A change or delete carries the `updated` value it read; when another device changed the task
  since, the answer is a conflict carrying the current task
  (`server/task_store.go#taskConflict.task`, `server/task_routes.go#writeTaskError`).
- A server whose state dir cannot hold the tasks answers 503 `tasks_unavailable`
  (`server/task_routes.go#registerUserTaskRoutes`, `server/task_store.go`).
- Saved on the server, in `tasks/tasks.json` under the state dir, shared by every device
  (`server/main.go#runServe`, `server/task_store.go#tasksFile`). A file written by a newer Termote
  is read but never written (`server/task_store.go#tasksFormat`).
- A saved task is checked again before it runs; one that no longer passes is `invalid_task`
  (`server/tasks_run.go#tasksAPI.resolve`).

## Permissions

| Role                                   | May                                                                 | May not                                                                                                                                                                                                                                                           |
| -------------------------------------- | ------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full-access device or password sign-in | List, run, see run state, save tasks                                | Run a command the server did not read from the folder or the store                                                                                                                                                                                                |
| View-only device                       | Nothing: the view is not offered (`pwa/src/app-views.ts#APP_VIEWS`) | List or run (`server/tasks.go#tasksAPI.start`, `server/tasks_run.go#tasksAPI.handleRun`), read saved tasks (`server/task_routes.go#registerUserTaskRoutes`)                                                                                                       |
| Another site                           | Nothing                                                             | Same-site check on every route: the GET (`server/task_routes.go#registerUserTaskRoutes`, `server/files.go#filesAPI.startAt`), the writes through `writeGuard` (`server/guard.go#writeGuard`), the run state (`server/tasks_run_state.go#tasksAPI.handleRunState`) |

## Validation and messages

Codes: `task_not_found`, `run_not_found`, `invalid_root`, `unsupported_shell`, `shell_busy`,
`invalid_task`, `update_unsupported` (`server/tasks_run.go#errNoSuchTask`), `task_running`
(`server/tasks_run.go#tasksAPI.handleRun`); for saved tasks `tasks_unavailable`, `newer_format`,
`busy`, `not_found`, `name_taken`, `too_many`, `too_large`
(`server/task_store.go#errTasksUnavailable`), `tab_gone`
(`server/tasks_shell.go#errTaskTargetGone`), `too_large` for a run request over 4 KiB
(`server/tasks_run.go#taskRunBody`, `#tasksAPI.handleRun`). The PWA's texts are under the `tasks.*`
keys of `pwa/src/i18n/messages/en/tasks.ts`.

## Data touched

- Reads `package.json`, the Makefile and other tools' files in the pane's root.
- Writes `tasks.json` in the state dir (saved tasks).
- Opens tabs in the pane's group, and types into them.
- Run states in memory only.

## Known limits

- Only the folder's own files count: a package inside a monorepo is not listed
  (`website/src/content/docs/usage/tasks.mdx` "Where Tasks Come From").
- Gradle and Maven are never run, so their list is a fixed standard one
  (`website/src/content/docs/usage/tasks.mdx` "Where Tasks Come From").
- With Zellij a tab can only be added to a session a terminal is attached to
  (`website/src/content/docs/usage/tasks.mdx` "Running a Task").
- Send to agent sends the output as printed; a secret the task printed goes too
  (`website/src/content/docs/usage/tasks.mdx` "Send to Agent").

## Open questions

- The user doc says a file larger than "1 MB (256 KB for a TOML file)" is not read; the code's
  limits are 1 MiB and 256 KiB (`server/tasks_discover.go#maxTaskFile`,
  `server/tasks_tools_toml.go#maxTaskTOML`). Should the doc say MiB and KiB? (Lam Ngoc Khuong)
- The error text for `unsupported_shell` names "bash, zsh, sh, fish, pwsh" only
  (`server/tasks_run.go#errTaskShell`), while `ksh`, `mksh`, `yash`, `dash` and `ash` are accepted
  too (`server/tasks_shell.go#taskShellKind`). Should the message list them? (Lam Ngoc Khuong)
