# Waiting: background work, `--job`, `--mine` and exit statuses

Part of the `termote-orchestrator` skill. The rules of `SKILL.md`, above all Never, hold here too.

- A pane that wrote its answer and only waits on background work is reported once too (exit 0, "only
  waits on background work") when it started that turn after its mark: `read` it; it stays in the
  `next:` line with a new mark, so the next `wait` tells you when its turn ends.
- A Claude Code pane whose turn ended while work it started still runs in the background (`list`:
  `done` or `idle` with `background: "1 shell"`) is still waited on: that work ending starts its
  next turn, which ends the wait; 6 only once the work is over with no new turn.
- A pane that waits on a dialog stays in the `next:` line with a new mark, so after you answer it
  the next `wait` reports what follows.
- `--after <seq>` sets the mark of every pane named without one, and with neither a pane waits from
  now.
- **`wait --mine`.** It skips a job with no agent, and one whose lost agent it reported before (exit
  5 once: give the job another pane or set its state); exit 6 only when no job of yours has an agent
  that can end a turn, or you made none. Without `self` (psmux) it is refused: then name the jobs
  with `--job`, putting the list together from the last `next:` line and the jobs you started or
  sent work to since; that is the fallback, never the first choice.
- **`wait --job`.** Exit 4 prints the `wait again:` line to run next; a report prints a `next:` line
  for the jobs it did not report. Exit 6: every job's agent is idle, its last turn was read and
  nothing it started still runs in the background, so nothing would end the wait: give one work or
  set its state; 4: the timeout passed while one still works, or still waits on a dialog or
  background work reported before (each job's line says which).
- **An ordinary command.** Claude Code itself stops an ordinary command after 10 minutes at most,
  sooner than the default `--timeout` (30 minutes for panes, 20 for `--job` and `--mine`): one more
  reason to wait in the background there.
