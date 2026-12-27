# Starting an agent

Part of the `termote-orchestrator` skill. The rules of `SKILL.md`, above all Never, hold here too.

## Commands

```bash
termote agents start --workspace <id> --kind <kind> --worktree <new branch, or one with a worktree> [--base <branch>] '<prompt>'
termote agents start ... --title '<short title>'   # every start records a job; the title is what the user sees
termote agents start --workspace <id> --kind <kind> --job <id>   # take up a job the user added in the PWA
termote agents start ... --mode plan   # Claude Code plans first; read-only for Codex; default: Claude Code asks first
termote agents jobs --ready                   # the jobs to do that wait on nothing: the next one to start
termote agents job add --title '<title>' [--pane <pane>] [--priority high|normal|low] [--after <job>]... [--workspace <id>]
termote agents job set <id> --priority <p> | --after <job> | --no-after <job> | --workspace <id> | --no-workspace
```

## Rules

- **Mode.** Without `--mode`, Claude Code starts in the mode the user set there for these starts
  (auto until they change it): leave it out unless the user wants the agent to ask first (`--mode
  default`) or to plan.
- **Worktree and tab.** With `--worktree`, the agent runs in a new workspace of its own, not in the
  workspace you named (that one only says which repository), and `--name` names that new workspace.
  Herdr puts the worktree under `~/.herdr/worktrees/<repo>/`, not beside the repository. A new
  worktree has no `node_modules`, so its git hooks (lefthook, husky) are skipped until its
  dependencies are installed there; `start` says so when the repository has a lockfile: tell the
  agent to install them first (`pnpm install`, `npm install`, ...) before it commits. Run again
  after a failure, the same command goes on in the worktree it made and with its job; when the agent
  of that worktree still runs there and is idle, the prompt is sent to it ("Continued ... sent the
  prompt"); while it works or waits on a dialog, it is refused and names its pane and job.
  `--worktree` takes a new branch, or one checked out in a linked worktree already, whoever made it
  (`git worktree add` too): that worktree is opened as it is, and `--base` is not used (a line says
  so). A branch that exists without a worktree is refused: pick a new name. For the next task in a
  worktree, name its own workspace (step 7 of How to work), never `--worktree` again. Without
  `--worktree`, `start` opens a new tab in the workspace (`--name` names the tab) and refuses,
  starting nothing, when that tab would open in another directory than the one `list` shows; it
  prints the directory the agent started in.
- **The prompt.** The prompt is the agent's first message, handed to it as it starts (Claude Code,
  Codex and OpenCode alike); a long one can come from stdin (`-`). Give every new agent its task
  this way: Codex and OpenCode cannot be sent a first message with `send`.
- **Heavy commands take turns.** With several agents on one machine, tell each one in its prompt to
  run builds, full test runs and installs, never a server, as `termote gate -- <command>`, in the
  background or with a short `--max-wait`; run your own the same way. Exit status 75 with `The
  command did not run` on stderr is no failure: it is tried again later. `termote gate status` says
  who runs and who waits (`--machine <m>`: on a machine, which has slots of its own). A job's check
  takes a slot too, so it may wait for one before it starts. When the user asks about long waits,
  `termote gate advise --json` says whether more or fewer slots would suit the machine: explain it
  and leave the change to the user.
- Order: record the work you split up with `job add --priority` and `--after <job>` so the user sees
  the order (`job --after` names jobs, unlike `wait <pane>@<seq>` marks), and `--workspace` when you
  add a job: once it has an agent or a worktree its workspace is fixed. At the start of a session,
  after each job reaches `review` and after each `job finish` (the usual way a job becomes `done`,
  which can make the jobs after it ready), pick the next job with `jobs --ready` (the user's jobs
  from the PWA too; `--mine` or `--workspace <id>` narrows it), highest priority first. Never `start
  --job` a job that still waits: it is refused. `--after` on a running or finished job only notes
  the order; it never holds up a state change or `job finish`.

## Errors

- `(prompt_unsupported_shell)`: the new tab's shell is PowerShell, or Termote runs on Windows, where
  an agent cannot be handed a prompt at start; nothing was started. Tell the user.
- `start --worktree`: `(busy)` another worktree change is running, try again shortly; `(unknown)`
  the worktree may still be made, check the user's worktrees before trying again; `(linked_source)`
  run it from the main checkout's workspace; `(branch_exists)` pick a new branch name;
  `(open_failed)` the worktree was made but its workspace did not open: tell the user; `the agent of
  this task still runs in pane <id>`: give it the task with `termote agents send <id> -`;
  `(pane_busy)`: the worktree's first pane runs a program other than its shell, tell the user.
  Whatever fails after the worktree exists, the message names what stays: the branch, with its
  directory (and workspace) when known, else "see the PWA's worktrees". Tell the user, and run the
  same command again rather than a new branch name.
