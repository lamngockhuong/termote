# The rarer errors

Part of the `termote-orchestrator` skill. The rules of `SKILL.md`, above all Never, hold here too.

- `(input_busy)`: another message to that pane is still being typed; try again shortly.
- `(session_changed)` or `(target_changed)`: the pane runs something else now; `list` again.
- `answer --delegated` exit 9 (`delegation_out_of_scope`): no grant covers this dialog; nothing was
  answered. Show it to the user as any other.
- `(answer_always_refused)`: you chose an option that stops a dialog asking again ("always allow",
  "Don't show again"); only the user picks one. Answer another option (Yes this once, No, Not now),
  or ask the user. Also the option that delivers a held message from another session (`Dialog
  (held)`): tell the user it waits; only they read and deliver it.
- `(answer_dialog_cut)`: the card does not hold the whole dialog (it is taller than the pane, or the
  agent shortened the command), so only a refusal is taken. Ask the user to read and answer it in
  the terminal.
- `(held_same_dialog)`: your Deny was sent, but an identical dialog shows: a second message like it,
  or the first not closed yet. Read the dialog again before another answer.
- `the job ledger was not updated` (a warning): the command itself went through; check `jobs`.
- `(agent_not_working)`: nothing to stop. `(agent_blocked)`: it waits on a dialog (from `send`, the
  error names it, and nothing was typed); show it with `answer`. `(interrupt_pending)`: it was just
  stopped; check with `list`. `(agent_no_turn)`: no turn runs that a stop would end; it has likely
  written its answer and only waits on background work: `read` it and tell the user; a stop cannot
  end that work.
- When Termote knows your pane, `send` to it and `job add`/`job set --pane` naming it are refused: a
  job goes to the agent that does the work.
