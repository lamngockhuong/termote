---
title: "Command gate"
status: IN REVIEW
owner: Lam Ngoc Khuong
approver: Lam Ngoc Khuong
created: 2026-12-23
updated: 2026-12-24
---

# Command gate

`termote gate -- <cmd>` runs a heavy command, such as a build or a test run, once the machine has room for it.
Several agents on one machine each start their own; without a gate they all run at once and every one gets
slower. The gate lets a few run at a time, makes the next ones wait in a queue, and also waits while the
machine is overloaded by something else. Then the command runs as if it had been typed: same terminal, same
output, same exit status. It works without the server running, and nothing calls it by itself: a person or an
agent has to put it before the command.

Related: [host-stats.md](host-stats.md), [tasks.md](tasks.md), [worktrees.md](worktrees.md),
[container-mode.md](container-mode.md), [server-lifecycle.md](server-lifecycle.md).

## Where it is reached

| Entry point                                                                 | Who                             | Source                                   |
| --------------------------------------------------------------------------- | ------------------------------- | ---------------------------------------- |
| `termote gate [options] -- <cmd>`                                           | The machine's user, their agent | `server/cli_gate.go#cli.cmdGate`         |
| `termote gate config list, get, set, unset`                                 | The same                        | `server/cli_gate.go#cli.cmdGateConfig`   |
| `termote gate guard` and `gate held`, started by the gate and never by hand | The gate                        | `server/gate_guard_unix.go#runGateGuard` |

## Behaviour

### Starting

1. The command is what follows the first `--`; flags before it are the gate's, after it the command's
   (`server/cli_gate.go#cli.cmdGate`).
2. The program is looked for first, so a wrong name fails at once
   (`server/gate_command.go#findGateCommand`).
3. A gate inside a command another gate runs only runs its own command: no wait, no slot, no priority
   (`server/cli_gate.go#cli.gateNested`). Otherwise a build whose script calls the gate again would wait for
   itself.
4. The gate writes a record of itself and touches it every second (`server/gate_run.go#gateRun.register`,
   `server/gate_entry.go#gateBeat`).
5. It measures the machine. While a number is past its `hold` threshold it waits and looks again after 15 s,
   30 s, then every minute (`server/gate_run.go#cli.newGateRun`, `#gateRun.admit`).
6. It asks for a slot every second. Numbers older than 5 s when it gets one are measured again; if it has to
   wait after all, it gives the slot back and keeps its place (`server/gate_run.go#gateRun.admit`).
7. Once `maxWait` has passed the command does not start, even if the machine and a slot are free by then, unless
   `runAnyway` is on. That is looked at last, after the record is saved. A measurement takes a second, so with a
   `maxWait` of about a second or less no command ever starts; `0` is not such a wait: it takes a free slot without measuring the load
   (`server/gate_run.go#gateRun.command`).
8. It starts the command and ends with its status (`server/gate_run.go#gateRun.command`).

### What counts as overloaded

`judgeGate` turns one measurement into a verdict (`server/gate_pressure.go#judgeGate`):

| Verdict    | Meaning                   | What the gate does                             |
| ---------- | ------------------------- | ---------------------------------------------- |
| `go`       | Room for a heavy command  | Runs it                                        |
| `throttle` | Busy                      | Runs it at a low priority (`lowPriority` auto) |
| `clean`    | A disk is almost full     | Warns once and runs it                         |
| `hold`     | Overloaded                | Waits                                          |
| `unknown`  | Nothing could be measured | Runs it                                        |

| Number                                            | Throttle | Hold   | Where                                                                  |
| ------------------------------------------------- | -------- | ------ | ---------------------------------------------------------------------- |
| CPU                                               | 85%      | 95%    | Every OS                                                               |
| Memory                                            | 85%      | 92%    | Every OS                                                               |
| Disk busy                                         | 75%      | 90%    | Linux, Windows                                                         |
| Time per disk request                             | 50 ms    | 100 ms | Every OS, from 10 requests a second (`server/gate_disk.go#gateMinOps`) |
| Share of time every task stood still for memory   | 5%       | 15%    | Linux (`server/gate_psi.go#gatePSI`)                                   |
| Share of time every task stood still for the disk | 30%      | 60%    | Linux                                                                  |
| Share of time a task waited for the CPU           | 60%      | -      | Linux                                                                  |

The defaults are `server/gate_config.go#gateSettings`. A busy CPU keeps a command waiting only when no other
gated command runs: a build uses every core it finds, and must not keep the second slot empty
(`server/gate_pressure.go#gateResult.blockers`). Only the disks behind the working directory, the home
directory, the temporary directory and the folders of `volumes` count
(`server/gate_pressure.go#gateVolumes`).

A look at a disk whose server or drive is gone may never come back. Each look at the machine is given 5 s, and
what gave no answer by then counts as not measured; while it still hangs it is not asked again, so nothing piles
up over a long wait (`server/gate_look.go#gateLooks`). The folders in a project's `volumes` have the same limit
as the settings are read; without an answer that setting is ignored, with a warning
(`server/gate_config.go#projectVolumes`).

Free space is checked on the same volumes. Under `minFree` (10 GB, or a tenth of a smaller disk) the gate
warns; under `hardFree` (2 GB, or a fiftieth) nothing starts, whatever the options
(`server/gate_pressure.go#gateFloors`, `server/gate_run.go#gateRun.checkSpace`). A floor the user sets for a
folder in `volumes` replaces `minFree` on its disk; one a project sets only raises the floor in effect, and never
lowers it. The user's `0` for a folder sets no floor of its own. A folder named twice has the stricter of its
floors (`server/gate_config.go#mergeFloors`).

### Slots and the queue

Two commands run at once by default. A slot is a locked file in `<state dir>/gate`, shared by every process of
the user that uses that directory (`server/gate_slots.go#gateTicket.take`). The gate that asked first goes
first; one stopped with Ctrl-Z is passed over until it goes on. Lowering `slots` stops nothing: no new command
starts until enough have ended. The number is read again at each try, so every waiting gate follows a change; while
the file cannot be read, the last number read stays (`server/gate_run.go#cli.gateSlots`).

A gate inside a gated command does not wait: it finds its parent's record by `TERMOTE_GATE_ENTRY`. When the parent
could not save that its command runs, the variable names the parent's process instead
(`server/gate_run.go#gateRun.command`, `server/cli_gate.go#cli.gateNested`).

### Running, and being killed

- The command shares the gate's terminal, input and output. Ctrl-C reaches it once, whether its input is the
  terminal or a file; a signal sent to the gate alone is passed on
  (`server/gate_run.go#gateInterrupts.forward`, `server/gate_signal_unix.go#fromTerminal`).
- Files the caller opened for the command (make's job server, `3<file`) keep their numbers on Linux and macOS
  (`server/gate_guard_unix.go#inheritFiles`).
- Ctrl-Z stops the gate as it stops the command. Where no shell could continue it, as in a terminal that runs
  only this command, both go on (`server/gate_guard_unix.go#orphanedGroup`).
- On Linux and macOS a guard process stands between the gate and the command and shares the slot. When the
  gate is killed, even with `kill -9`, the guard ends every process of the command and only then frees the slot
  (`server/gate_guard_unix.go#guardCommand`, `#endTree`). On Windows a Job Object does it
  (`server/gate_guard_windows.go#startGateChild`).
- The guard starts the command as a held process, which becomes the command, with the same PID, group and
  standard files, only after the gate was told its PID and start time. When the guard alone is killed, the gate
  ends the command, and one still held ends by itself without having run anything
  (`server/gate_guard_unix.go#heldCommand`, `#runGateHeld`).
- Without a start time after a second of asking, the command does not run. A process is stopped, continued,
  killed or given a signal sent to the gate only after a look at that PID shows the start time it is known by; a
  signal for the command waits while there is no answer
  (`server/gate_guard_unix.go#gateProc.signal`).
- A command that ends by itself, or is killed itself, has nothing else killed. A daemon it leaves goes on and holds no slot.
- Low priority is nice 10 with idle disk priority on Linux, `taskpolicy -b` on macOS, and below-normal CPU with
  low disk priority on Windows (`server/gate_guard_linux.go#startAtPriority`,
  `server/gate_guard_darwin.go#startAtPriority`, `server/gate_guard_windows.go#releaseProcess`).
- On Windows a `.cmd` or `.bat` file (`npm`, `pnpm`) runs through `cmd.exe` with every argument quoted
  (`server/gate_command.go#batchLine`).

### Pausing

With `pauseOnHold` a running command is stopped when memory, the disk or their stall shares are past `hold` in
two looks 30 s apart, never for the CPU. It goes on when that is over, when a signal arrives, or after
`maxPause`, and is then left alone for as long again, whichever it was. A pause that cannot stop every process of
the command stops none, says so and is tried again after `maxPause`; on Linux a process the kernel holds for a
disk counts as stopped, since it runs nothing more before it stops (`server/gate_guard_unix.go#freezeTree`,
`server/gate_guard_windows.go#jobChild.pause`). A process that cannot be looked up as the command is to go on
is kept and tried again. A new pause looks at all processes again, whatever an earlier one had stopped. One
command on the machine is paused at a time
(`server/gate_run.go#gateRun.pauseLoop`). A paused command keeps its memory and its slot.
Ctrl-C ends the pause and reaches the command. macOS can hold back a signal that came while a program with
several threads was stopped, so there the guard gives it again right as the command goes on, to the
processes of the terminal's group only; the two count as one (`server/gate_guard_unix.go#continueProcs`).

## States

The state of a record (`server/gate_entry.go#gateWaitLoad`):

| State          | When                                                     |
| -------------- | -------------------------------------------------------- |
| `waiting-load` | Just started, or waiting for the machine                 |
| `waiting-slot` | In the queue                                             |
| `running`      | The command runs in a slot                               |
| `paused`       | The command is stopped until the machine has room        |
| `over`         | The command runs past the limit, as `--run-anyway` asked |

## Permissions

| Who                          | May                                                      | May not                                                                                                                                 |
| ---------------------------- | -------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| The machine's user           | Run commands, change their settings and a project's      | -                                                                                                                                       |
| A repository's settings file | Make its own commands wait more carefully, within limits | Set `slots` or `runAnyway`, or loosen a value (`server/gate_config.go#gateLevel`); its `maxWait` does not count while `runAnyway` is on |
| A browser or a paired device | -                                                        | Anything: no route reaches the gate                                                                                                     |

## Validation and messages

Everything the gate says goes to stderr, after `[gate]`; stdout is the command's alone.

| Exit status   | Meaning                                                                                                   |
| ------------- | --------------------------------------------------------------------------------------------------------- |
| The command's | It ran; 128 plus the signal's number when a signal ended it                                               |
| 2             | Wrong use of `termote gate`                                                                               |
| 75            | It did not run: `maxWait` passed, or a disk is under `hardFree` (`server/gate_command.go#gateExitNotRun`) |
| 126, 127      | It cannot be started, or was not found                                                                    |
| 130, 143, 129 | Ctrl-C, SIGTERM or SIGHUP while it waited: it did not run                                                 |

A waiting gate says why, for how long, and which commands hold the slots or, on Linux, which program writes
most to a busy disk (`server/gate_run.go#gateRun.slotReason`, `#gateRun.loadReason`). It names commands by the
label Termote makes: the program and a known first word, never an argument, since that may be a password
(`server/gate_label.go#gateAutoLabel`). A program whose name is not one short word is "a command"
(`server/gate_run.go#gateToldName`).

A damaged settings file or value is ignored with one line saying which; the command still runs. A wrong flag
is refused.

## Data touched

| Where                                       | What                                                                                                                                                     |
| ------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `<config dir>/gate.json`                    | The user's settings (`server/gate_config.go#cli.gateConfigFile`)                                                                                         |
| `.termote/gate.json` in the repository      | The project's (`server/gate_config.go#readProjectGate`)                                                                                                  |
| `<state dir>/gate/slot-NN.lock`             | One per slot, kept                                                                                                                                       |
| `<state dir>/gate/entry-<id>.json`, `.lock` | One command: label, worktree, agent, state, times and PID, removed when it ends or by the next gate (`server/gate_entry.go#gateEntry`, `#gateDir.sweep`) |
| `TERMOTE_GATE_ENTRY`                        | Set for the command: the record it runs under                                                                                                            |

A setting is taken from the flag, else the `TERMOTE_GATE_*` variable, else the tighter of the user's file (or
the default) and the project's (`server/gate_config.go#cli.resolveGate`). `slots` comes from the user's file
only: with a number of its own, each command would follow another limit.

## Known limits

- The gate protects from commands that go through it. An agent that does not use it, and any other program,
  runs as before.
- `kill -9` on the guard as well as on the gate leaves the command running without a slot. Killed alone, the
  guard is noticed by the gate, which ends the command.
- When the system gives no answer about a process, the guard leaves it alone rather than signal another one: a
  paused process that cannot be looked up until a second after the command has ended stays stopped, and one that
  cannot be found when the gate or the guard is killed is not ended.
- macOS gives an orphan to `launchd`: a process whose parent had ended before the gate was killed is not found
  and keeps running (`server/gate_guard_darwin.go#becomeSubreaper`). macOS also gives no busy share for a disk.
- SIGINT or SIGQUIT sent to the gate's process alone (`kill -INT <pid>`) while it is in the foreground of a
  terminal does not reach the command: it is taken for the terminal's own Ctrl-C, which the command already has.
  Go does not say who sent a signal, and a guess could give the command Ctrl-C twice. SIGTERM and SIGHUP are
  always passed on (`server/gate_signal_unix.go#fromTerminal`).
- A gate stopped with SIGSTOP in the few milliseconds it holds the queue's lock stops the queue until it goes
  on. Ctrl-Z waits for that moment to pass (`server/gate_signal_unix.go#stopSelf`).
- On Windows the lock and the Job Object are let go together, in no fixed order: the next command may start
  while the last processes of a killed one end.
- A container, WSL and Windows each have their own state directory, so their own slots.
- Where the state directory cannot be written, as in Codex's default sandbox, the gate says once that it does
  not limit the number of commands, and still waits for the machine (`server/gate_run.go#gateRun.unlimited`).
- A quote (`"`) in an argument to a `.cmd` file reaches Node.js and other programs that read `""` as one quote;
  a program that reads it otherwise may split it differently.
- A script without a `#!` line gives 126; a shell would have run it itself.
- A low disk priority can hold a command's writes for a long time while something else keeps the disk busy.
- A filesystem over several disks (btrfs) counts by its first one.
- The program that writes most to a busy disk is named on Linux only.

## Open questions

1. The gate has no command yet that lists what runs and what waits. Which output should it have?
   (Lam Ngoc Khuong)
