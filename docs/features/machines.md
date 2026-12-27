---
title: "Machines"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-23
---

# Machines

One Termote can reach the Termote of other computers the user owns over SSH. For example, `termote
machine add pi` installs a key on the computer `pi` that may run nothing but `termote bridge`; from then
on `pi` appears under **Machines** in the sidebar, and opening it makes the whole app (terminals, Chat,
Files) work on that computer, through the one address and sign-in of the main Termote. Machines are added
and removed only from the CLI (or the desktop app, which runs the CLI); the PWA picks a machine but never
sees its host name, user or key.

## Where it is reached

| Entry point                                                                                      | Who                                 | Note                                                                                                                                                                                           |
| ------------------------------------------------------------------------------------------------ | ----------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `termote machine add/list/remove/disable/enable/status/update/import --herdr/user-key/ssh-hosts` | The machine's owner                 | `server/cli_machine.go#cli.cmdMachine`                                                                                                                                                         |
| `termote bridge`                                                                                 | Termote's key on the other computer | The SSH forced command; never typed by hand (`server/cli_bridge.go#cli.cmdBridge`)                                                                                                             |
| `GET /api/mux/machines`                                                                          | Any signed-in client                | Machines with status and agents (`server/machine_routes.go#registerMachineRoutes`)                                                                                                             |
| `POST /api/mux/machines/reload`                                                                  | The CLI over the local socket       | Reads `machines.json` again (`server/machine_routes.go#registerMachineRoutes`)                                                                                                                 |
| `/api/machines/{id}/mux/*`                                                                       | The PWA with a machine open         | Only the routes in the allowlist `machineRouteRe` are forwarded to that machine's `/api/mux/*` (`server/machine_proxy.go#machineRouteRe`)                                                      |
| Sidebar **Machines**, `?machine=<id>`                                                            | Any signed-in client                | Status dot, busy agents, switch (`pwa/src/components/sidebar-machines.tsx#SidebarMachines`, `pwa/src/utils/api-base.ts#machineURL`)                                                            |
| Settings > Machines (desktop app)                                                                | Desktop app user                    | See [desktop-app.md](desktop-app.md)                                                                                                                                                           |
| Settings > Machines (browser)                                                                    | Any signed-in client                | Lists the machines and their status, **Retry** for a full client; changes none (`pwa/src/components/machine-list-section.tsx#MachineListSection`)                                              |
| Snapshot poll                                                                                    | Nobody                              | Every 5 s (15 s on Windows) while a client listed machines in the last 60 s, or Web Push needs it (`server/machine_routes.go#machinePollEvery`, `#machineListActive`, `#machinePoller.active`) |

## Behaviour

### Adding a machine at a terminal

1. **Termote's own key.** The first add makes `~/.config/termote/ssh/id_ed25519` with `ssh-keygen`
   (`server/cli_machine.go#cli.machineSSHPaths`, `#cli.ensureMachineKey`).
2. **Host key.** Keys for that host already in the user's own `known_hosts` are copied into
   Termote's own `known_hosts` under `termote-<id>`; otherwise OpenSSH asks
   (`StrictHostKeyChecking=ask`) (`server/cli_machine.go#cli.seedHostKeys`,
   `server/machine_ssh_args.go#sshUserArgv`). An alias using `ProxyCommand` or `ProxyJump` is warned
   about (`server/cli_machine.go#cli.warnProxy`).
3. **Find Termote there** with the user's own ssh. If none is found, the add asks to install this
   computer's release; if the remote one is too old or older, it asks to update it
   (`server/cli_machine.go#cli.findRemoteTermote`). A remote Termote with no saved config, or on
   another API version, is warned about (`server/cli_machine.go#cli.addMachine`). With
   `--remote-exe` this step is skipped: the add only connects to learn the host key
   (`server/cli_machine.go#cli.addMachine`).
4. **Install the key line** after a yes:
   `command="'<exe>' bridge [--socket-dir '<dir>']",restrict <key>`
   (`server/cli_machine.go#cli.addMachine`, `server/machine_ssh_args.go#forcedCommand`,
   `#authorizedKeyLine`). `--print-key` only prints the line; a Windows machine always gets the
   printed line, with `--remote-exe` naming its `termote.exe`
   (`server/cli_machine.go#cli.addMachine`).
5. **Check and save.** It connects the way the server will and saves the machine only when that
   works; otherwise "…; not added (fix it and add again, or add with --no-check)"
   (`server/cli_machine.go#cli.addMachine`). On success the record goes to `machines.json` and the
   running server is told to reload (`server/cli_machine.go#cli.addMachine`, `#cli.reloadMachines`).

`--yes` answers every question yes. A failed add removes the host key lines it wrote
(`server/cli_machine.go#cli.addMachine`).

### Adding without a terminal (consent flags)

Used by the desktop app and by scripts that want to see every question first
(`server/cli_machine_consent.go`):

- `--scan-host-key --json` reads the host key with the user's ssh, logs in nowhere, writes nothing of
  Termote's, and prints its SHA256 fingerprint.
- `--host-key <fp>` pins the accepted key: the key offered is read again and must match, and every
  later ssh runs without a prompt. A different key stops with "the machine's host key is not the one
  accepted: nothing was written" (`server/cli_machine_consent.go#errHostKeyChanged`).
- `--dry-run --json` with `--host-key` logs in and lists the questions the add would ask, each with the
  flag that agrees to it.
- With `--host-key` nothing is asked: `--allow-key`, `--allow-install=<v>`, `--allow-update=<v>`
  each agree to one question, and a question reached without its flag, or with another version,
  stops the add (`server/cli_machine_consent.go#cli.agree`). `--yes` is refused with `--host-key`
  (`server/cli_machine_consent.go#machineAddOpts.checkFlags`).
- A Windows machine cannot be added this way (`server/cli_machine_consent.go#errWindowsPinned`).
- `machine user-key [--create] [--json]` prints the user's own public key, making an ed25519 one
  without passphrase with `--create` (`server/cli_machine_consent.go#cli.machineUserKey`).

### The bridge (forced command)

- `termote bridge` reads no command from SSH and runs nothing else. It needs a native server here
  ("no native Termote here: run 'termote start' on this machine first"), connects to its bridge
  socket, writes the greeting `TERMOTE-BRIDGE 1 <version>`, then joins stdin/stdout to the socket
  (`server/cli_bridge.go#cli.cmdBridge`, `server/bridge_socket.go#bridgeGreeting`).
  That version is the bridge binary's, which may be another install than the server's: the machines list
  and its update button take the server's, from its health (`server/machine_link.go#machineLink.refreshVersion`).
- The bridge socket is `<stateDir>/run/<port>.bridge.sock` (Windows: a named pipe). A request
  arriving there signs in as a machine, carrying the role the main Termote sends, view when it sends
  none (`server/bridge_socket.go`). The main Termote sends the role of the client that made the
  request, so a view-only device here is view-only there
  (`server/machine_proxy.go#registerMachineProxy`).
- Over the bridge, signing in or out, pairing, sign-in links, the devices and sign-ins lists, Web
  Push, alert destinations (`/api/mux/alerts`) and settings proposals are never reached: a
  destination makes that machine send from its own network with a secret it keeps, and a settings
  proposal changes the browser that reads it, not the server. A job's finish is allowed only from the other Termote's CLI, and a finish's `.env`
  confirm, a job's grants and approving or retrying its run only from a browser signed in there with
  a full role. A request refused here gets 403 `machine_forbidden`
  (`server/bridge_socket.go#errMachineForbidden`, `#machineForbidden`). Automation's settings do
  pass the bridge: a full client there reads them, and a change from anything but such a browser
  gets 403 `run_user_only` from the handler itself (`handleDispatch` in
  `server/job_dispatch_gate.go`). So do its schedules and pull request triggers
  (`server/schedule_routes.go#userOnly`); who may do what is in
  [job-automation.md](job-automation.md#permissions).
- A machine's review files, an agent's worktree setup proposal, its terminal backend's version and
  its agents' extra flags are read here by a full client. Applying or dismissing the proposal needs
  a browser signed in here; the extra flags are only read, their words by such a browser and their
  count by any other (`server/machine_proxy.go#machineRouteRe`, `#machineReadRe`). What a machine
  says of its backend is shown without its command or its link
  (`pwa/src/components/mux-update-block.tsx#fromMachine`).
- A machine's load and heavy commands (`gate`) are read only: a full client sees the commands' names, a view-only
  one how many there are. The Host sheet asks every machine that is not disabled, each on its own with 5 s, and
  `termote gate status --machine` does the same from a terminal
  ([command-gate.md](command-gate.md#from-a-phone-and-on-other-machines)).
- The main Termote's proxy runs the cross-site checks itself and strips this server's credentials
  and headers before forwarding (`server/machine_proxy.go#registerMachineProxy`).
- The server's own ssh runs with `BatchMode=yes`, `StrictHostKeyChecking=yes`, Termote's key only,
  and forwarding, TTY and local commands off (`server/machine_ssh_args.go#sshHardenOpts`,
  `#sshServiceOpts`).

### Status and retries

| Status         | When                                                                                                                                   | Citation                                                                       |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------ |
| `connecting`   | Not tried yet                                                                                                                          | `server/machine_link.go#machineConnecting`                                     |
| `online`       | It answers                                                                                                                             | `server/machine_conn.go#machineStatus`                                         |
| `unauthorized` | Termote's key is refused                                                                                                               | `server/machine_conn.go#machineStatus`                                         |
| `hostkey`      | The host key is not the saved one                                                                                                      | `server/machine_conn.go#machineStatus`                                         |
| `incompatible` | Different API versions, or no bridge greeting: a key without the forced command, a Termote too old to bridge, or a first line too long | `server/machine_conn.go#machineStatus`, `#classifySSHError`, `#dialMachineSSH` |
| `offline`      | Anything else, no Termote server running there included                                                                                | `server/machine_conn.go#machineStatus`                                         |
| `disabled`     | The user disabled it: never tried                                                                                                      | `server/machine_link.go#machineDisabled`                                       |

After a failure the next try waits 5 seconds, doubling up to 5 minutes; requests meanwhile fail at
once (`server/machine_link.go#machineBackoffMin`, `#machineLink.failLogged`). A change of status is
logged with ssh's stderr; the same status again is logged as `still <status>` at most every 10
minutes, and always after a retry (`server/machine_link.go#machineRepeatLogEvery`,
`#machineLink.retry`). The sidebar shows an unknown status as `offline` and, under a machine that
cannot be reached, its status, a hint and a Retry button (none for a view-only device); Settings >
Machines offers Retry beside a machine not online. Both call `POST /api/mux/machines/retry`, which
tries the machine once at once, whatever the backoff (also one another request's failure set
meanwhile), its apiVersion compared again, up to 15 s, and answers that try's own status; it never
writes the snapshot other clients see, which the poller reads at its next round. A record removed or
replaced connects no more, with or without a master: reload retires its link before it closes its
connections, and a master is registered, reused and forgotten only for the record that started it,
so none outlives a machine removed or replaced during a retry or a poll, and a replaced record never
stops its replacement's (`server/machine_link.go#machineLink.retry`,
`server/machine_routes.go#registerMachineRoutes`,
`pwa/src/components/sidebar-machines.tsx#SidebarMachines`,
`pwa/src/components/machines-section.tsx#MachinesSection`).

### List, status, remove, import

- `machine list [--json]` prints the saved records (id, label, alias, added)
  (`server/cli_machine.go#cli.machineList`).
- `machine disable <id|label>` keeps the record, marked `disabled`, and reloads the server, which closes the
  connections to it and stops polling it; `machine enable` undoes it
  (`server/cli_machine_disable.go#cli.machineSetDisabled`, `server/machine_link.go#machineManager.reload`). Its jobs
  and asks stay. The sidebar leaves it out unless it is the one open; Settings > Machines lists it with **Enable**,
  which also tries it at once (`pwa/src/components/machines-section.tsx#MachinesSection`); a browser's only lists it. `wait --mine` warns, exits 12 rather than 6 and
  leaves its jobs out. `machine update` still reaches it, over the user's own ssh.
- `machine status [--json]` prints what the running server sees
  (`server/cli_machine.go#cli.machineStatusCmd`).
- `machine remove <id|label>` forgets the record, reloads the server, asks whether to remove
  Termote's key line from that computer over the user's ssh, never for a Windows machine (`--yes`
  removes, `--keep-remote-key` keeps), then forgets its host key
  (`server/cli_machine.go#cli.machineRemove`). Reload also drops the jobs of removed machines
  (`server/machine_routes.go#registerMachineRoutes`). It reminds that the machine goes on: its
  agents run, and its Automation starts approved jobs until it is turned off.
- To stop a machine's Automation: turn it off in Settings > Automation with the machine open, before removing
  it, or run `termote agents automation off` on that computer. A start already under way goes on: look at its
  Plan tab before removing it. Its schedules and pull request triggers stay on too and go on adding jobs, which wait
  while Automation is off: turn them off or remove them in that Plan tab first.
- Who approved a run there is in that computer's log as
  `by="machine:<instance id>/<password|device:<id>>"`: `termote status` on the main Termote prints its instance id,
  `termote devices` its devices' ids. The instance id is new at every start where the state directory cannot be
  written.
- `machine import --herdr` reads `herdr machine list --json`, asks about each alias, and runs the
  add for each one agreed (`server/cli_machine.go#cli.machineImport`).

### Update a machine

`machine update <id|label> [--version X.Y.Z] [--yes]` runs that computer's own `termote update` over
the user's ssh, then reads its version again and checks the server still reaches it
(`server/cli_machine_update.go#cli.machineUpdate`). It refuses a Windows machine (update it there or
from Settings > About), needs `--yes` without a terminal, and names the command to run there for a
Homebrew install or a checkout (`server/cli_machine_update.go#cli.machineUpdate`). It warns when the
machine is now newer than this Termote or on another API version
(`server/cli_machine_update.go#cli.machineUpdate`). Update rules are in
[self-update.md](self-update.md).

## States

N/A as a diagram: a machine record is enabled or disabled until it is removed; the link status above
changes on each connection attempt (`server/machine_link.go#machineLink.failLogged`,
`#machineLink.succeed`).

## Permissions

| Role                       | May                                                                                                                                                                                             | May not                                                                                                                               |
| -------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| The CLI (server's OS user) | Add, remove, disable, enable, update, reload machines                                                                                                                                           | N/A                                                                                                                                   |
| Full client in the PWA     | List machines, open one and act there with a full role; signed in with the password or as a paired device, also approve runs, save schedules and triggers, set Automation and give grants there | Add or remove a machine (`server/machine_routes.go#registerMachineRoutes`)                                                            |
| View-only device           | List machines, open one with a view role there                                                                                                                                                  | Any write on the machine (`server/machine_proxy.go#registerMachineProxy`)                                                             |
| Another Termote (bridge)   | What its forwarded role allows here                                                                                                                                                             | Sign-in, pairing, sign-ins, push, alerts and settings proposals: 403 `machine_forbidden` (`server/bridge_socket.go#machineForbidden`) |

## Validation and messages

| Rule                                          | Message / code                                                                                                                                                                  |
| --------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Label holding the machine separator           | "invalid label …: … separates a machine from a pane" (`server/cli_machine.go#cli.machineAddCheck`)                                                                              |
| More than 32 machines                         | "at most 32 machines can be added" at add (`server/cli_machine.go#cli.machineAddCheck`); "at most 32 machines" at save (`server/machine_store.go#maxMachines`, `#saveMachines`) |
| Alias not a plain host name                   | "invalid alias …" unless it matches `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$` (`server/machine_store.go#machineIDRe`, `#validAlias`)                                                  |
| Label empty, over 64, padded or not printable | "invalid label …" (`server/machine_store.go#validLabel`)                                                                                                                        |
| Alias or label already added                  | "a machine named … is already added (remove it first: …)" (`server/cli_machine.go#cli.machineAddCheck`)                                                                         |
| No `ssh` or `ssh-keygen` on PATH              | "… was not found: install the OpenSSH client" (`server/cli_machine.go#cli.machineAddCheck`)                                                                                     |
| Unknown id or label                           | "no machine … (list them: termote machine list)" (`server/cli_machine.go#cli.machineRemove`)                                                                                    |
| Reload not from the local socket              | `cli_only` (`server/machine_routes.go#registerMachineRoutes`)                                                                                                                   |
| Flags that do not go together                 | `server/cli_machine_consent.go#machineAddOpts.checkFlags`                                                                                                                       |

## Data touched

- `~/.config/termote/machines.json`, written atomically with mode 0600: id, label, alias, remote
  exe, socket dir, remote OS, added at, disabled (`server/cli_machine.go#cli.machinesFile`,
  `server/machine_store.go#machineRecord.ID`, `#writePrivateFile`).
- `~/.config/termote/ssh/id_ed25519` and Termote's own `known_hosts`
  (`server/cli_machine.go#cli.machineSSHPaths`).
- One line in `~/.ssh/authorized_keys` on each machine.

## Known limits

- A machine whose Termote or socket path holds a control character or one that changes the text's
  direction cannot be added, and one stored so before is left out of the list; `machine list` names it
  so it can be removed (`server/machine_store.go#splitMachines`).
- A Termote in container mode cannot be reached as a machine; the add warns when the remote Termote
  has no saved config (`server/cli_machine.go#cli.addMachine`).
- At most 16 ssh connections per machine (`server/machine_link.go#machineMaxConns`).
- A job made or started by another Termote's orchestrator cannot be approved to run on its own (`run_remote`):
  that orchestrator starts it. A job another Termote's CLI made without naming a pane there is stored as
  `createdBy: "machine"` and can be approved (`server/job_run.go`).
- A machine's push notifications (a job whose start failed or a missed scheduled run, for one) go to the devices subscribed on that
  machine, never to the main Termote's; with `--web=false` it has none, so its Plan tab is where to look.
- Only a Termote that sends `caps.bridgeRuns` over the bridge takes an approval or an Automation change from
  the main Termote, and only one that sends `caps.bridgeSchedules` its schedules and pull request triggers; the PWA
  asks to update an older one.
- A Windows machine's key line names one version's `termote.exe`, so after an update there it is
  added again (`website/src/content/docs/usage/machines.mdx#a-windows-machine`).

- The PWA shows `unauthorized`, `hostkey` and `incompatible` as "Key refused", "Host key changed"
  and "Another Termote release", as `machines.mdx` does; "no Termote server" shows as `offline`
  (`pwa/src/components/sidebar-machines.tsx#STATUS_LABEL`,
  `pwa/src/i18n/messages/en/shell.ts#shell.machines.status.online`).
- Only the API version is enforced, not the release: the add warns on another API version, and the
  health check and the link fail only on it (`server/cli_machine.go#cli.addMachine`,
  `#checkMachineHealth`, `server/machine_link.go#machineLink.dial`).

- A Termote older than `machine disable` ignores the `disabled` mark: going back to one connects to those machines again,
  and its `machine add` or `remove` drops the mark (`server/machine_store.go#machineRecord.Disabled`).

## Open questions

- `website/src/content/docs/usage/machines.mdx#before-you-start` says "Both computers on the same
  Termote release", but only the API version is enforced (see Known limits). Should the doc say "the
  same API version"? Who answers: Lam Ngoc Khuong.
