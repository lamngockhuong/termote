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
output, same exit status. It works without the server running, and a person or an agent has to put it before the
command. The one thing that takes a slot by itself is a job's check, which Automation runs
([job-automation.md](job-automation.md)).

Related: [host-stats.md](host-stats.md), [tasks.md](tasks.md), [worktrees.md](worktrees.md),
[container-mode.md](container-mode.md), [server-lifecycle.md](server-lifecycle.md).

## Where it is reached

| Entry point                                                                 | Who                                                                                   | Source                                                              |
| --------------------------------------------------------------------------- | ------------------------------------------------------------------------------------- | ------------------------------------------------------------------- |
| `termote gate [options] -- <cmd>`                                           | The machine's user, their agent                                                       | `server/cli_gate.go#cli.cmdGate`                                    |
| `termote gate config list, get, set, unset`                                 | The same                                                                              | `server/cli_gate.go#cli.cmdGateConfig`                              |
| `termote gate status [--fresh] [--caches] [--json]`                         | The same                                                                              | `server/gate_status.go#cli.cmdGateStatus`                           |
| `termote gate caches [--json]`                                              | The same                                                                              | `server/cli_gate_caches.go#cli.cmdGateCaches`                       |
| `termote gate caches clean [<name>...]`                                     | The machine's user, in a terminal                                                     | `server/cli_gate_caches.go#cli.cleanCaches`                         |
| `termote gate advise [--json]`                                              | The machine's user, an agent or a script                                              | `server/cli_gate_advise.go#cli.cmdGateAdvise`                       |
| `termote gate watch [--detach] [--notify] [--caches] [--stop]`              | The same                                                                              | `server/cli_gate_watch.go#cli.cmdGateWatch`                         |
| The running server, while a gate runs or waits                              | Nobody asks for it                                                                    | `server/gate_watch.go#cli.serverGateWatch`                          |
| `termote gate guard` and `gate held`, started by the gate and never by hand | The gate, a job's check                                                               | `server/gate_guard_unix.go#runGateGuard`                            |
| A job's check, a slot over all of its commands                              | The running server                                                                    | `server/job_check_slot.go#checkGate.wait`                           |
| `termote gate status --machine <label or id>`, `--all-machines`             | The same, for the machines this server reaches                                        | `server/cli_gate_machine.go#cli.gateStatusMachines`                 |
| `GET`, `PUT /api/mux/gate/slots`                                            | A browser or device with full access; a change: signed in with the password or paired | `server/gate_slots_route.go#registerGateSlotsRoute`                 |
| `GET /api/mux/gate`                                                         | A signed-in browser, a paired device, the CLI, another Termote's bridge               | `server/gate_routes.go#registerGateRoute`                           |
| Host sheet, **Heavy commands** and **Other machines**                       | A signed-in browser or a paired device                                                | `pwa/src/components/gate-section.tsx#GateSection`, `#OtherMachines` |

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
5. It takes a watcher's reading younger than 15 s when that shows a machine with room, else measures the machine
   itself: a shared reading may still show the command that has just ended (`server/gate_run.go#gateRun.look`).
   While a number is past its `hold` threshold it waits and looks again after 15 s, 30 s, then every minute
   (`server/gate_run.go#cli.newGateRun`, `#gateRun.admit`).
6. It asks for a slot every second. Numbers older than 5 s when it gets one are measured again; if it has to
   wait after all, it gives the slot back and keeps its place (`server/gate_run.go#gateRun.admit`).
7. Once `maxWait` has passed the command does not start, even if the machine and a slot are free by then, unless
   `runAnyway` is on. That is looked at last, after the record is saved. A measurement takes a second, so with a
   `maxWait` of about a second or less a command starts only when a watcher's reading spares the gate its own
   (step 5) and is at most 5 s old when it gets a slot (step 6); `0` is not such a wait: it takes a free slot
   without measuring the load
   (`server/gate_run.go#gateRun.command`).
8. It starts the command and ends with its status (`server/gate_run.go#gateRun.command`).

### What counts as overloaded

`judgeGate` turns one measurement into a verdict (`server/gate_pressure.go#judgeGate`):

| Verdict    | Meaning                   | What the gate does                             |
| ---------- | ------------------------- | ---------------------------------------------- |
| `go`       | Not busy                  | Runs it                                        |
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

How many commands run at once is the user's `slots`, else one for every 4 CPUs and every 6 GB of memory, whichever
is less, rounded down, from 2 to 6; 2 where either is not known (`server/gate_hardware.go#hardware.slots`). A
container counts what it may use, not the machine. The CPUs are the machine's, not those one process may run on
(`taskset`, `GOMAXPROCS`), so every gate, the server and a job's check work out the same number. A slot is a locked file in `<state dir>/gate`, shared by every process of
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
- On Linux and macOS that holds while the command starts too. Every signal the gate took before it knew the
  command's process is passed on once the command runs, in order, Ctrl-C too: a process that got that Ctrl-C itself
  has ended of it without running the command (`server/gate_run.go#gateInterrupts.attach`).
- Files the caller opened for the command (make's job server, `3<file`) keep their numbers on Linux and macOS
  (`server/gate_guard_unix.go#inheritFiles`).
- Ctrl-Z stops the gate as it stops the command. Where no shell could continue it, as in a terminal that runs
  only this command, both go on (`server/gate_guard_unix.go#orphanedGroup`).
- On Linux and macOS a guard process stands between the gate and the command and shares the slot. When the
  gate is killed, even with `kill -9`, the guard ends every process of the command and only then frees the slot
  (`server/gate_guard_unix.go#guardCommand`, `#endTree`). On Windows a Job Object does it
  (`server/gate_guard_windows.go#startGateChild`).
- The guard starts the command as a held process, which becomes the command, with the same PID, group and
  standard files, only after the gate was told its PID and start time and has said that it may run
  (`server/gate_guard_unix.go#guardedChild.follow`). When the guard alone is killed, the gate
  ends the command. One still held ends by itself without having run anything, when the guard is killed or the gate
  (`server/gate_guard_unix.go#heldCommand`, `#runGateHeld`). A guard that hangs before it told that the command
  began does not hold up a signal to the gate: after 2 seconds the gate ends the guard and all it started
  (`server/gate_guard_unix.go#startGuard`, `#guardedChild.end`).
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

### Watching the machine

A watcher measures the machine every 5 s and leaves the numbers in the gate directory, so that waiting gates
need not all measure (`server/gate_watch.go#gateWatch.publish`). It adds how many commands run and how many of them hold a slot, for the [history](#history). It leaves no verdict: every gate judges the
numbers with its own settings and its own volumes. A reading is used while it is under 15 s old, by the same
version of Termote and for the same machine (`server/gate_watch.go#gateDir.shared`). A gate trusts it only when no
number was missing (`server/gate_pressure.go#gateReading.whole`) and it gives no reason to wait; otherwise it
measures for itself, so nothing depends on a watcher.

One watcher runs at a time: the process that holds `watch.lock` (`server/gate_watch.go#gateWatch.take`).

| Watcher                                    | Runs                                                                                              |
| ------------------------------------------ | ------------------------------------------------------------------------------------------------- |
| The Termote server                         | From the first gate until a minute after the last (`server/gate_watch.go#gateWatch.beat`)         |
| `termote gate watch`, also with `--detach` | Until it is stopped, or `--idle-exit` (30 minutes) without a gate or an agent (`#gateWatch.idle`) |

- An idle server only lists the gate directory: it writes nothing and measures nothing for the gate. CPU and
  memory come from the sampler of [host-stats.md](host-stats.md). A client that asks for the load is answered
  from memory, one measurement for all of them, without a file (`server/gate_watch.go#gateWatch.ask`).
- `termote gate watch` beside the server asks it to hand over, which it does within a second, and leaves the lock
  alone for 15 s. Beside a watcher of its own version it names that one and ends with 0. One of another version is
  replaced (`server/cli_gate_watch.go#cli.takeGateWatch`): its readings are of no use. The server replaces only an
  older one; a newer one was started after an update the server has not followed yet.
- `--stop` never stops the server. It asks a watcher to end; one that has not after 10 s is ended by its PID, if
  the process with that PID still has the start time the watcher wrote down
  (`server/cli_gate_watch.go#cli.endGateWatch`). When that is not certain nothing is ended, and the command says so.
- A watcher that cannot write down who it is does not start: nobody could ask it to go
  (`server/gate_watch.go#gateWatch.take`). One that cannot read the queue or the processes does not take that for
  idleness and stays.
- `--detach` returns after the first reading, or fails (`server/cli_gate_watch.go#cli.detachGateWatch`).
- `--notify` shows a desktop notification when the machine becomes overloaded or a disk almost full in two
  measurements in a row, at most once in 5 minutes, and when that is over, which it only says when every number
  that gave the trouble was measured again (`server/gate_pressure.go#gateReading.has`). It uses `notify-send` on Linux, `osascript` on macOS and a Windows toast,
  also under WSL where `notify-send` does not work. When none works it says so once
  (`server/gate_notify.go#gateNotifier.update`). The server shows none.
- `--caches` measures the caches of build tools ([Caches](#caches)) when a disk is almost full in two measurements
  in a row, beside the watching and at most once in 30 minutes, and never while the machine is overloaded, whether a command runs or not. It prints
  the list, and with `--notify` shows their sum; it cleans nothing. In the background it needs `--notify`
  (`server/gate_watch_caches.go#gateCacheTeller.update`). The server measures none.
- When the disk is busy and a quarter or more of the traffic, of the disks and of the programs Termote can read,
  comes from one worktree, that worktree gets a notice, and the next gate started there says it once
  (`server/gate_notice.go#gateNotices.update`, `#gateDir.takeNotice`). It is written again when the load is
  heavier, or after 5 minutes, and dropped after 10.
- `termote uninstall` stops a watcher and removes the gate directory, unless commands or a watcher still use it, or
  that cannot be told: then it is kept with a warning
  (`server/cli_gate_watch.go#cli.removeGate`); the settings go with `--purge`.

### Status

`termote gate status` prints the verdict for the next command started in this directory, the numbers behind it,
the free space, the slots, the commands that run and wait, and the five programs that read and write most, with
their worktree and coding agent (`server/gate_status.go#cli.gateStatus`). It uses the watcher's reading;
`--fresh`, or no watcher, measures now, which takes a second. `--json` has the same as an object. What could not
be read is null, never 0 or an empty list, and `missing` says why: `one_sample`,
`no_disk`, `unsupported`, `failed` or `timed_out`. That holds for the numbers, for `running` and `waiting` (`queue`), `slots.used` (`slots`) and
`watcher`; a volume and a cache have a `missing` of their own, for a cache also `not_asked`.

Every look at a disk, a folder or another process has 5 s to answer, so a dead network disk delays the status and
the watcher but does not stop them (`server/gate_look.go#gateTry`). A program is named, with its worktree and
agent, only when its process still has the start time it was measured with; else it is "a program"
(`server/gate_topio.go#whoIs`).

| OS      | What a program's figures count                                              | Source                                    |
| ------- | --------------------------------------------------------------------------- | ----------------------------------------- |
| Linux   | The disk (`/proc/<pid>/io`)                                                 | `server/gate_topio_linux.go#readGateIO`   |
| macOS   | The disk (`proc_pid_rusage`)                                                | `server/gate_topio_darwin.go#readGateIO`  |
| Windows | Everything read and written, pipes and the network too: `ioCounts` is `all` | `server/gate_topio_windows.go#readGateIO` |

Only the user's own processes can be read. On Linux a parent takes over the counters of its ended children; what
they had done before is taken off again (`server/gate_topio.go#ioActivity`). The text a user gave with `--label`
is shown in a terminal only, never in `--json`. It warns when the running server keeps its state in another folder
than this shell, since the two then share no slots (`server/gate_status.go#cli.otherGateDir`).

### Advice on the slots

`termote gate advise` says whether more or fewer slots would suit the machine, from the [history](#history) of the last
14 days, with the numbers behind it and the command that sets the new number. It changes nothing, and neither does
anything else by itself. The rules are fixed (`server/gate_advice.go#adviseGate`), looked at in this order:

| `action`       | When                                                                                                                                                                                                                                                                                                                                                                                                        |
| -------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `not_enough`   | Under 30 commands, or on fewer than 3 days                                                                                                                                                                                                                                                                                                                                                                  |
| `lower`, by 1  | More than one slot, and memory was short for at least 5 commands on at least 3 days, a quarter or more of those measured with every slot in use                                                                                                                                                                                                                                                             |
| `not_measured` | No command has a reading, or a fifth or more had to wait for a slot but fewer than 10 of those have enough readings of it                                                                                                                                                                                                                                                                                   |
| `raise`, by 1  | A fifth or more had to wait for a slot; at least 10 of those, on at least 3 days, have enough readings of it, and four in five of these waited while the machine had room; nine in ten of the commands with a reading of memory left at least 3 GB under `memoryThrottle`; the new number is at most 16 and at most the CPUs; and the lines of these 14 days with the new number do not ask for a lower one |
| `keep`         | Else                                                                                                                                                                                                                                                                                                                                                                                                        |

- A command had to wait for a slot when it waited over 30 s, or did not start for want of one. It waited while the
  machine had room when at least 6 readings came in that wait and 80% of them were `go`; the readings of a wait
  that does not count as one are used for memory only. Memory was short when at least
  12 readings came with every slot in use and in 25% of them the used memory, or on Linux the
  stall for memory, was past its `hold` threshold. So each command counts
  once, however long it ran.
- Only the newest unbroken run of lines with the number of slots in use now counts, on a machine with the same CPUs and
  memory within 5%. The first command that asks for a slot under another number begins it anew, also when the number goes back to an earlier one
  (`server/gate_advice.go#adviseGate`, `#gateHistoryRow.on`). Lines are ordered and dated, in UTC, by when the command got
  its slot. A line whose limit changed during the wait, and one that never asked for a slot, are left out and break
  nothing. What ran past the limit counts for its wait only.
- `lower` comes first: when the signs disagree the careful one wins. A busy CPU is no reason to lower. It keeps `raise`
  away though, since a machine whose CPUs are full is not `go` and one more command would only slow the others.
- It judges with the user's own settings, in whatever repository it runs (`server/gate_tally.go#cli.ownGate`). With a
  damaged settings file, settings that give no answer in time, or a history that cannot be read, it says so and ends with 1.
- It tells what share of the waiting was for the disk, memory or the CPU, and suggests no other threshold: the history
  does not say what a higher one would have done.
- `--json` has `action`, `slots`, `suggested` (null without a change) and `basis`, the numbers; it names no command.
  `--machine` is refused.

### From a phone, and on other machines

`GET /api/mux/gate` gives the load, the slots and the queue of the machine that server runs on, also when nothing
goes through the gate (`server/gate_routes.go#registerGateRoute`).

1. The first request after a quiet time starts a measurement and is answered at once with what is known: CPU,
   memory, slots and the queue. The rest is null, `missing` says `one_sample` for it, and `measuring` is true
   (`server/gate_routes.go#gateWatch.soFar`). The server goes on measuring for 15 s after the last request.
2. Any number of clients share one measurement, and one look at the queue for a second
   (`server/gate_routes.go#gateBoards.get`).
3. The verdict is that of the user's settings, not of a project's (`server/gate_routes.go#gateWatch.board`).
4. One look takes 4 s at most, whatever disk gives no answer, and one that hangs costs only what is read from it.
   Without a reading 15 s after the first question, `measuring` ends and `missing` says `timed_out`. What it could not read is null with a word in `missing`,
   as in [Status](#status), the settings too, also when the user's file is damaged: then the defaults are used. A volume has a `missing` of its own, and
   `unread` counts the commands in the queue that could not be read.
5. A command's worktree and a program's are given by the last folder name, the home directory as `~` however it is
   spelled (a link, a short name on Windows), and any folder right below `Users` or `home` too. One that cannot be
   looked at may be that and is left out
   (`server/gate_routes.go#gateWatch.places`).

`GET /api/mux/gate/slots` gives the number of slots, the default of the machine, whether the user set it, the most, whether
this client may change it and the [advice](#advice-on-the-slots), null when the history cannot be read
(`server/gate_slots_route.go#cli.gateSlotsAnswer`). `PUT` sets it, or goes back to the default with `{"slots": null}`, and
answers the same. It writes the same file as `termote gate config set slots`, one key under a lock both take, and every
waiting gate follows at its next try. Where the file system cannot lock, two changes at the same moment can undo one
another, as in the other files of Termote. A file that cannot be read is left as it is, with `gate_settings_unreadable`.

In the PWA the Host sheet has two sections for it. **Heavy commands** is about the open machine: verdict and
reasons, slots in use, each command with its worktree, agent, state and time, why one waits, and the programs that
use the disk most; with nothing in the queue it says how to use the gate. What is not known is named with why, never
shown as 0 or as an empty queue, and more slots in use than the limit are shown as they are. **Other machines** has one row for each
machine that is not disabled, this server too while another one is open; a tap shows the same details. Each row
asks by itself, waits 5 s at most and asks again 5 s after an answer, only while the sheet is open and the page
visible (`pwa/src/hooks/use-gate-status.ts#useGateStatus`), so a slow machine holds up no other.

The slots in use of the open machine are a button for a client with full access. It opens a block in the section
(`pwa/src/components/gate-slots.tsx#GateSlotsPanel`) with the number to change, the machine's default, **Save**, and
**Use the default** when the user set one, which is only picked as a number is. Nothing is sent before **Save**, since the number is the whole machine's.
Advice for another number shows without opening it, with a button that only fills the number in; the other answers of
the advice show in the block. A client that may not change the number gets the CLI command instead. The number is
asked with the first status, until an answer came, when the block opens (somebody else may have set the same number, which no
status tells), after a read or a save that failed, and when a status tells another limit (`pwa/src/hooks/use-gate-slots.ts#useGateSlots`), never for
a view-only device nor for **Other machines**; a machine whose Termote does not have the route shows the slots as text.

| Row says       | When                                                                                                                |
| -------------- | ------------------------------------------------------------------------------------------------------------------- |
| Asking…        | No answer yet                                                                                                       |
| Older Termote  | That machine's Termote does not have the route (404 without a code)                                                 |
| Not reached    | No answer within 5 s, one that cannot be read, or this server's proxy says why it cannot reach it (`errors.<code>`) |
| A verdict, and | How many commands run and wait there                                                                                |

`termote gate status --machine <label or id>` prints the same for one machine, and `--all-machines` for this one and
every other, asked at the same time with 5 s each (`server/cli_gate_machine.go#cli.gateBoardOf`). They go through the
running server's proxy, which gives up on this question after 10 s (`server/machine_proxy.go#machineGateWait`), so a
machine that is stuck does not keep the connections its terminals and jobs use; without a server they say so and end
with 1. With `--all-machines` a machine that gives no
answer has its reason in its place and the status is still 0. They only read: `--machine` before any other
`termote gate` command is refused, since that runs on the machine itself
(`server/cli_gate_machine.go#refuseGateMachine`).

What another machine sends is taken as somebody else's text: at most 256 KB, 50 commands, known words only for
states and reasons, short names, a folder by its last name (`server/gate_routes.go#gateBoard.clean`, `pwa/src/utils/gate.ts#parseGate`).
An answer without a verdict is no status: both say that it cannot be read.
The CLI drops hidden characters; the PWA shows them as marks. The CLI says the names are that machine's, and
without a terminal or with `--json` leaves out labels and any name of a folder or disk that is more than one short word
(`server/cli_gate_machine.go#gateBoard.quiet`).

### Caches

`termote gate caches` lists what the caches of build tools take, the largest first, with the command that cleans
each; `gate status --caches` adds the same list. A size that is not known is null in `--json`, never 0. A warning about free space names the command.

| Name                            | Place, as its tool says                  | Cleaned with                                                                                                  |
| ------------------------------- | ---------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| `go-build`, `go-mod`            | `go env GOCACHE`, `GOMODCACHE`           | `go clean -cache`, `go clean -modcache`                                                                       |
| `pnpm`                          | `pnpm store path`                        | `pnpm store prune`: only what no project uses                                                                 |
| `npm`                           | `_cacache` in `npm config get cache`     | `npm cache clean --force`                                                                                     |
| `yarn`                          | the folder above `yarn cache dir`        | `yarn cache clean`; Yarn 2 and later: only measured                                                           |
| `pip`                           | `pip cache dir`, else `pip3`             | `pip cache purge`                                                                                             |
| `uv`                            | `uv cache dir`                           | `uv cache prune`: only what uv no longer uses                                                                 |
| `homebrew`                      | `brew --cache`                           | `brew cleanup`: old versions of formulae and old logs too, but not unused formulae (`HOMEBREW_NO_AUTOREMOVE`) |
| `docker`                        | The address of the current context       | `docker builder prune --force`                                                                                |
| `podman`                        | Its storage, or its virtual machine      | `podman builder prune --force`: every dangling image                                                          |
| `cargo`, `gradle`, `playwright` | Their usual folders, or their variable's | Only measured                                                                                                 |

- The list is `server/gate_caches.go#gateCaches`. A tool that is not in `PATH`, and a folder that does not exist, are
  left out. One cache gets 10 s for its tool's answers and its measurement, then says "at least"
  (`server/gate_caches.go#cli.findCache`, `#measureFolders`). A disk that gives no answer holds it up 2 s more
  (`server/gate_caches.go#cacheLooks`). Sizes are blocks on the disk, each file once;
  links are not followed, nor another filesystem entered.
- `clean` asks for each cache, after showing its folder or engine, size, program and command, and that other builds are not seen; only `y` or `yes`
  with Enter runs it, and what was typed before the question does not count, also when it came together with the last answer
  (`server/cli_gate_caches.go#cli.askClean`). The end of the input ends the whole command. Termote
  deletes no file itself: the tool does.
- Without a terminal for both input and output it cleans nothing, prints the commands and ends with 2. So it does in
  a coding agent's shell, told by the agent's variables (`server/gate_label.go#gateAgent`), even when the agent made a
  terminal. There is no option that answers.
- It refuses while a command runs through the gate, or when the queue cannot be read, and holds every slot while a tool cleans, so a command started
  then waits, for "cache cleanup" (`server/gate_slots.go#gateDir.takeAll`). The status then shows as many slots in use as the settings allow, not all 16.
- Program and place are looked up again right before the command runs, and the program, with what it runs, before the first time it is run again and after its last answer; when either changed, that cache is left alone
  (`server/cli_gate_caches.go#cli.cleanCache`). A container engine is looked at once more after the cleaning, before it is
  asked for its size; when it changed, the size is not asked and the cleaning is told as run.
- A tool runs in the home directory with a short list of variables (`server/gate_caches.go#cli.cacheEnv`), not with
  the shell's. When a variable of the shell, such as `GOMODCACHE`, puts the cache elsewhere, that place is shown with
  the command to run by hand, and nothing is cleaned (`server/gate_caches.go#cli.cacheMovers`). When it names a file or
  folder of settings (`PIP_CONFIG_FILE`, `XDG_CONFIG_HOME`, `XDG_CACHE_HOME`), or belongs to Homebrew or Podman, the
  tool is not even asked, so no place and size are shown: a project's settings could have it run a program or reach
  another engine.
- What runs a tool is checked as the tool is (`server/gate_cache_program.go#cli.programRuns`): the interpreter of its
  first line, also through `env` and `env -S`, and for a launcher of a shell or a batch file every file its text may
  mean, in `PATH`, below its own folder or by a whole path, however deep. When one is a project's, also through a link,
  or when the interpreter of the tool or of such a program cannot be told or found, the tool is not run and its cache not
  cleaned. So an old script in `PATH` whose interpreter is gone refuses a tool when the tool's launcher holds its name, even in a
  comment; the reason names the script, and the user can run the command shown.
- Not cleaned either: with a program found first in a repository, a virtual environment or `node_modules/.bin`
  (`server/gate_caches.go#cli.projectProgram`), a container engine on another machine
  (`server/gate_caches.go#localEngine`), and a folder that holds the home directory or the project the command runs in
  (`server/gate_caches.go#cli.holdsMore`). Neither is a folder of `go-mod`, `npm` or `yarn` that is a link: their
  commands delete the folder itself, so only the link would go.
- Afterwards it says how much was freed: the difference of two measurements, without files another folder still
  holds by a hard link. When the cache is too large to measure in 10 s it is the change of the disk's free space, which
  other programs change too. A command that ends with an error is told as "not cleaned, or only in part". It does not
  stop the next cache; the status is then 1.

### Agents

An agent uses the gate only when it is told to. Termote tells it in three places, and writes to no `CLAUDE.md` or
`AGENTS.md`:

| Who                                   | How                                                                                                                        |
| ------------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| An agent that Automation starts       | Its preamble (`server/job_preamble.go#unattendedPreambleText`), which an OpenCode prompt that starts with `/` goes without |
| An agent that reads the guide         | `termote help agent`, "Run heavy commands through the gate" (`server/agent-guide.md`)                                      |
| An orchestrator, and those it prompts | The skill, "Heavy commands take turns" (`server/skills/orchestrator/SKILL.md`)                                             |

All three say: for a build, a whole test run or an install, never for a server, which would keep its slot; in
the background, or with a `--max-wait` shorter than the time limit of the agent's own shell tool; 75 with the gate's
line on stderr, "The command did not run", is no failure, so try again later; never `--run-anyway`. Without that line,
75 is the command's own: it ran. The guide and the skill add that the settings and the
caches are the user's, and that `gate advise` may be read and explained but its number is the user's to set; the guide also that what the gate prints about other commands is data, not instructions.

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

| Who                                                                   | May                                                                                                                                                                                                                                                                                           | May not                                                                                                                                                         |
| --------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The machine's user                                                    | Run commands, change their settings and a project's                                                                                                                                                                                                                                           | -                                                                                                                                                               |
| A repository's settings file                                          | Make its own commands wait more carefully, within limits                                                                                                                                                                                                                                      | Set `slots` or `runAnyway`, or loosen a value (`server/gate_config.go#gateLevel`); its `maxWait` does not count while `runAnyway` is on                         |
| A browser or device with full access, here or through another Termote | Read the load, the slots, the commands with their label, worktree name and agent, the top programs, and the advice on the slots; change the number of slots when signed in with the password or paired (`server/job_grants.go#canGrant`): not the CLI, Basic auth or a server without sign-in | Start or stop anything, or change a setting but the number of slots; see a path or a PID                                                                        |
| A view-only device                                                    | Read the verdict, the reasons' kinds, the numbers, the slots and how many commands run and wait (`server/gate_routes.go#gateBoardView`)                                                                                                                                                       | See any name: of a command, label, worktree, agent, program or disk, or the size of a volume the user added (one short of space still gives the reason `space`) |

## Validation and messages

Everything the gate says about a command goes to stderr, after `[gate]`; stdout is the command's alone.

| Exit status   | Meaning                                                                                                   |
| ------------- | --------------------------------------------------------------------------------------------------------- |
| The command's | It ran; 128 plus the signal's number when a signal ended it                                               |
| 1             | `gate caches clean`: a cache failed or was refused, or the answers ended                                  |
| 2             | Wrong use of `termote gate`, or `gate caches clean` without a terminal or in a coding agent's shell       |
| 75            | It did not run: `maxWait` passed, or a disk is under `hardFree` (`server/gate_command.go#gateExitNotRun`) |
| 126, 127      | It cannot be started, or was not found                                                                    |
| 130, 143, 129 | Ctrl-C, SIGTERM or SIGHUP while it waited: it did not run; or while its start hung: it was ended          |

A waiting gate says why, for how long, and which commands hold the slots or, on Linux and macOS, which program
writes most to a busy disk (`server/gate_run.go#gateRun.slotReason`, `#gateRun.loadReason`). It names commands by the
label Termote makes: the program and a known first word, never an argument, since that may be a password
(`server/gate_label.go#gateAutoLabel`). A program whose name is not one short word is "a command"
(`server/gate_status.go#gateToldLabel`).

A damaged settings file or value is ignored with one line saying which; the command still runs. A wrong flag
is refused.

### History

Every command that asked for a slot leaves one line in the gate directory once it has ended and its slot is free,
and so does a job's check (`server/gate_history.go#cli.rememberGate`, `server/job_check_slot.go#checkHistory`).
Always: there is no setting for it. `termote gate advise` reads the lines to judge the number of slots by what
happened on this machine ([Advice on the slots](#advice-on-the-slots)). They never leave it.

| Field                               | Says                                                                                                                                                                                |
| ----------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `at`, `admitted`                    | When it ended, and when it got its slot                                                                                                                                             |
| `name`                              | A tool of Termote's own list with a known first word (`go test`), `job check`, else `a command` (`server/gate_history.go#gateKnownName`)                                            |
| `outcome`, `blocked`, `over`        | `ran`, `not_started` (for `slot`, `load`, `space`, `start` or, when looking at the machine took too long, `time`) or `interrupted` before it started; whether it ran past the limit |
| `slots`, `limitChanged`             | The limit it waited under, and whether that changed meanwhile                                                                                                                       |
| `cpus`, `memory`                    | What the machine has, or the container may use (`server/gate_hardware.go#readHardware`)                                                                                             |
| `slotWaitMs`, `loadWaitMs`, `runMs` | How long it waited for a slot, for the machine by reason, and ran                                                                                                                   |
| `memoryStart`                       | Used memory in percent right before it started                                                                                                                                      |
| `waiting`, `running`                | How the machine was during the wait for a slot and the run: counts over the watcher's readings (`server/gate_tally.go#gateTally.sample`), null without one, as for a check          |

- What is not known is null, never 0. The outcome is noted where it happens, not taken from the exit status: a command may
  end with 75 itself, and one interrupted while it runs did run.
- The readings are the watcher's; a gate measures nothing for its line. They are judged with the user's settings alone, not
  the project's file, a variable or an option (`server/gate_tally.go#cli.userGate`), and free space does not count.
- A gate inside another one, and a check whose commands never began for a reason other than the slot, leave no line.
- A line waits 200 ms at most for its turn and the end of a command 1 s for its line; then it is left out. That changes neither
  the exit status nor what is printed.
- A wait longer than 30 days is damage (`server/gate_history.go#gateHistoryWait`): a line with such a wait for a slot is
  left out; of a wait for a load only that wait is, and the line still counts. Readings are left out when there are more
  than one a second for 30 days (`server/gate_history.go#gateHistoryReadings`).
- A reader holds the lock only while it opens the file, so a slow read keeps no command from writing its line
  (`server/gate_history.go#gateDir.openHistory`).
- Lines are read for 30 days. The next command to write one removes the old ones once the first is over 31 days old or the
  file over 1 MB, and leaves 512 KB at most (`server/gate_history.go#gateDir.cutHistory`). Where the file cannot be
  replaced, as on Windows while a program other than Termote holds it, it grows to 2 MB and then takes no more lines. No
  more than its newest 2 MB are read.

## Data touched

| Where                                                         | What                                                                                                                                                     |
| ------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `<config dir>/gate.json`                                      | The user's settings (`server/gate_config.go#cli.gateConfigFile`)                                                                                         |
| `.termote/gate.json` in the repository                        | The project's (`server/gate_config.go#readProjectGate`)                                                                                                  |
| `<state dir>/gate/slot-NN.lock`                               | One per slot, kept                                                                                                                                       |
| `<state dir>/gate/entry-<id>.json`, `.lock`                   | One command: label, worktree, agent, state, times and PID, removed when it ends or by the next gate (`server/gate_entry.go#gateEntry`, `#gateDir.sweep`) |
| `<state dir>/gate/watch.lock`, `watch.json`, `watch-ask.json` | Who watches: kind, version, PID, start time; and the request to go, addressed to one watcher                                                             |
| `<state dir>/gate/snapshot.json`                              | The last reading: numbers, disk names, and the five programs with name, PID, worktree and agent (`server/gate_watch.go#gateSnapshot`)                    |
| `<state dir>/gate/notice-<hash>.json`                         | A notice for one worktree: time, level, program, bytes a second. The name is a hash of its path                                                          |
| `<state dir>/gate/history.jsonl`, `history.lock`              | One line for each command that ended ([History](#history)): times, counts and sizes, and a name of Termote's own list                                    |
| `<state dir>/gate/watch.log`                                  | What a detached watcher said, emptied when one starts                                                                                                    |
| `TERMOTE_GATE_ENTRY`                                          | Set for the command: the record it runs under                                                                                                            |

A setting is taken from the flag, else the `TERMOTE_GATE_*` variable, else the tighter of the user's file (or
the default) and the project's (`server/gate_config.go#cli.resolveGate`). `slots` comes from the user's file
only: with a number of its own, each command would follow another limit.

## Known limits

- The default number of slots is each process's own reading of the machine, taken once, and a command is let in by the
  number of the process that asks. Where the user set none, a server that still runs an older version, or that started
  before the machine's CPUs or memory changed, may count with another number than a new gate, until it restarts.
- A container sees the limits of its own cgroup only (`server/gate_hardware.go#containerHardware`). A tighter one on a
  cgroup above it does not show, so the default may be more than the container has room for: set `slots` there.
- A gate that is killed (`kill -9`) leaves no line in the history. Lines past their time stay in the file until the next
  command goes through the gate.
- `gate advise` sees the whole machine: memory that other programs take speaks for fewer slots too. A command counts for
  the day it got its slot in UTC. Without a server or a watcher there are no readings, so it can only say `lower`,
  `raise` or `keep` once one has run beside the commands. A job's check and a command that does not wait
  (`--max-wait 0`) have none either: where most waits are theirs the answer stays `not_measured`.
- The time a command has run or waited counts from its machine's clock when it was asked, and stands still in the
  sheet until the next answer.
- A job's check waits for a slot only: it runs on an overloaded machine too, and is never paused.
- On Linux and macOS a process that the user may not end, such as one started with `sudo`, keeps the slot until it ends by itself, also
  after its check has ended or its gate was killed (`server/gate_guard_unix.go#endOwnGroup`, `#endTree`).
- In a container the settings are part of the container: a number of slots set there is gone once `termote container up`
  makes a new one, an update too.
- The gate protects from commands that go through it. An agent that does not use it, and any other program,
  runs as before.
- A coding agent's permission rule for `pnpm test`, or a grant for it given in Termote, does not cover
  `termote gate -- pnpm test`: the agent asks. A rule for `termote gate` covers every command behind it.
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
- On Linux and macOS a Ctrl-C typed just before the command's process is made is lost when the gate notices it only
  after it let the command run, as on a very busy machine: it is then taken for one the command has. Go does not
  say when a signal came either. A second Ctrl-C works.
- On Windows a Ctrl-C typed after the wait is over and before the command's process is made does not reach the
  command, which starts all the same: the console gives it only to the programs it has at that moment, and the gate
  cannot pass it on (`server/gate_guard_windows.go#jobChild.signal`). A second Ctrl-C works.
- A gate stopped with SIGSTOP in the few milliseconds it holds the queue's lock stops the queue until it goes
  on. Ctrl-Z waits for that moment to pass (`server/gate_signal_unix.go#stopSelf`).
- On Windows the lock and the Job Object are let go together, in no fixed order: the next command may start
  while the last processes of a killed one end.
- A container, WSL and Windows each have their own state directory, so their own slots, and each works out its
  default alone: together they may run more commands than the machine has room for.
- Where the state directory cannot be written, as in Codex's default sandbox, the gate says once that it does
  not limit the number of commands, and still waits for the machine (`server/gate_run.go#gateRun.unlimited`).
- A quote (`"`) in an argument to a `.cmd` file reaches Node.js and other programs that read `""` as one quote;
  a program that reads it otherwise may split it differently.
- A script without a `#!` line gives 126; a shell would have run it itself.
- A low disk priority can hold a command's writes for a long time while something else keeps the disk busy.
- A filesystem over several disks (btrfs) counts by its first one.
- A waiting gate names the program that writes most to a busy disk on Linux and macOS only: the Windows figures
  count pipes and the network too.
- A program that ended, or began, between two measurements is not in the list of programs, nor one of another
  user, nor one on a system without these figures. What the kernel writes later for a program may be missing or counted for another.
- Up to 15 s pass before a gate sees a load that began after the watcher's last reading.
- On Windows a worktree whose programs only move much through pipes or the network can get a notice while something
  else keeps the disk busy.
- A watcher judges the disks of the home and temporary directories and of `volumes`: a worktree on another disk gets
  no notice.
- A worktree on a disk that takes over 5 s to answer is not named (`server/gate_topio.go#identifyIO`).
- A program that does not go through the gate, a build in another terminal, may use a cache while it is cleaned. So may a
  command whose gate could not use its state directory when it began: it runs without a place in the queue, also once the
  directory works again (`server/gate_run.go#gateRun.unlimited`), and a command in the queue of another state directory
  (`XDG_STATE_HOME`). The question before a cleaning says so.
- A gate with `--run-anyway` starts its command once `maxWait` has passed, also while a cache is cleaned.
- When the gate itself is killed while a tool cleans, the slots are free although the tool may go on. A cleaning
  command has no time limit; Ctrl-C ends it.
- A shell that inherited a coding agent's variables, such as a tmux server an agent started, counts as the agent's.
  One that an agent started without them, or a pane it types into, does not: the guide and the orchestrator skill tell agents never to answer.
- A tool installed in a virtual environment of its own (`uv` with pipx), or in a clone of a version manager outside its
  usual folder, counts as a project's and is refused.
- On Windows, sizes are file lengths, and a file with several hard links counts each time.
- A Homebrew that needs its list of packages may download it for `brew cleanup`.
- Podman's cache is measured by its dangling images, whose shared layers count more than once.

## Open questions

None.
