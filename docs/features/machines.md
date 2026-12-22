---
title: "Machines"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Machines

One Termote can reach the Termote of other computers the user owns over SSH. For example, `termote
machine add pi` installs a key on the computer `pi` that may run nothing but `termote bridge`; from then
on `pi` appears under **Machines** in the sidebar, and opening it makes the whole app (terminals, Chat,
Files) work on that computer, through the one address and sign-in of the main Termote. Machines are added
and removed only from the CLI (or the desktop app, which runs the CLI); the PWA picks a machine but never
sees its host name, user or key.

## Where it is reached

| Entry point                                                                       | Who                                 | Note                                                                                                                                                                                                   |
| --------------------------------------------------------------------------------- | ----------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `termote machine add/list/remove/status/update/import --herdr/user-key/ssh-hosts` | The machine's owner                 | `server/cli_machine.go:42`                                                                                                                                                                             |
| `termote bridge`                                                                  | Termote's key on the other computer | The SSH forced command; never typed by hand (`server/cli_bridge.go:18`)                                                                                                                                |
| `GET /api/mux/machines`                                                           | Any signed-in client                | Machines with status and agents (`server/machine_routes.go:211`)                                                                                                                                       |
| `POST /api/mux/machines/reload`                                                   | The CLI over the local socket       | Reads `machines.json` again (`server/machine_routes.go:226`)                                                                                                                                           |
| `/api/machines/{id}/mux/*`                                                        | The PWA with a machine open         | Only the routes in the allowlist `machineRouteRe` are forwarded to that machine's `/api/mux/*` (`server/machine_proxy.go:21-29`, `server/machine_proxy.go:43-60`)                                      |
| Sidebar **Machines**, `?machine=<id>`                                             | Any signed-in client                | Status dot, busy agents, switch (`pwa/src/components/sidebar-machines.tsx:92`, `pwa/src/utils/api-base.ts:45`)                                                                                         |
| Settings > Machines (desktop app)                                                 | Desktop app user                    | See [desktop-app.md](desktop-app.md)                                                                                                                                                                   |
| Snapshot poll                                                                     | Nobody                              | Every 5 s (15 s on Windows) while a client listed machines in the last 60 s, or Web Push needs it (`server/machine_routes.go:53`, `server/machine_routes.go:60-62`, `server/machine_routes.go:96-100`) |

## Behaviour

### Adding a machine at a terminal

1. **Termote's own key.** The first add makes `~/.config/termote/ssh/id_ed25519` with `ssh-keygen`
   (`server/cli_machine.go:30`, `server/cli_machine.go:379`).
2. **Host key.** Keys for that host already in the user's own `known_hosts` are copied into Termote's own
   `known_hosts` under `termote-<id>`; otherwise OpenSSH asks (`StrictHostKeyChecking=ask`)
   (`server/cli_machine.go:497`, `server/machine_ssh_args.go:95`). An alias using `ProxyCommand` or
   `ProxyJump` is warned about (`server/cli_machine.go:427`).
3. **Find Termote there** with the user's own ssh. If none is found, the add asks to install this
   computer's release; if the remote one is too old or older, it asks to update it
   (`server/cli_machine.go:286`, `server/cli_machine.go:327`, `server/cli_machine.go:352`). A remote
   Termote with no saved config, or on another API version, is warned about (`server/cli_machine.go:217`,
   `server/cli_machine.go:220`). With `--remote-exe` this step is skipped: the add only connects to learn
   the host key (`server/cli_machine.go:197-210`).
4. **Install the key line** after a yes: `command="'<exe>' bridge [--socket-dir '<dir>']",restrict <key>`
   (`server/cli_machine.go:225`, `server/machine_ssh_args.go:250`, `server/machine_ssh_args.go:263`).
   `--print-key` only prints the line; a Windows machine always gets the printed line, with
   `--remote-exe` naming its `termote.exe` (`server/cli_machine.go:198`, `server/cli_machine.go:226`).
5. **Check and save.** It connects the way the server will and saves the machine only when that works;
   otherwise "…; not added (fix it and add again, or add with --no-check)" (`server/cli_machine.go:243`).
   On success the record goes to `machines.json` and the running server is told to reload
   (`server/cli_machine.go:249`, `server/cli_machine.go:773`).

`--yes` answers every question yes. A failed add removes the host key lines it wrote
(`server/cli_machine.go:181`).

### Adding without a terminal (consent flags)

Used by the desktop app and by scripts that want to see every question first (`server/cli_machine_consent.go:18`):

- `--scan-host-key --json` reads the host key with the user's ssh, logs in nowhere, writes nothing of
  Termote's, and prints its SHA256 fingerprint.
- `--host-key <fp>` pins the accepted key: the key offered is read again and must match, and every later
  ssh runs without a prompt. A different key stops with "the machine's host key is not the one accepted:
  nothing was written" (`server/cli_machine_consent.go:99`).
- `--dry-run --json` with `--host-key` logs in and lists the questions the add would ask, each with the
  flag that agrees to it.
- With `--host-key` nothing is asked: `--allow-key`, `--allow-install=<v>`, `--allow-update=<v>` each
  agree to one question, and a question reached without its flag, or with another version, stops the add
  (`server/cli_machine_consent.go:122`). `--yes` is refused with `--host-key`
  (`server/cli_machine_consent.go:148`).
- A Windows machine cannot be added this way (`server/cli_machine_consent.go:102`).
- `machine user-key [--create] [--json]` prints the user's own public key, making an ed25519 one without
  passphrase with `--create` (`server/cli_machine_consent.go:494`).

### The bridge (forced command)

- `termote bridge` reads no command from SSH and runs nothing else. It needs a native server here ("no
  native Termote here: run 'termote start' on this machine first"), connects to its bridge socket, writes
  the greeting `TERMOTE-BRIDGE 1 <version>`, then joins stdin/stdout to the socket (`server/cli_bridge.go:11`,
  `server/cli_bridge.go:38`, `server/cli_bridge.go:45`, `server/bridge_socket.go:26`).
- The bridge socket is `<stateDir>/run/<port>.bridge.sock` (Windows: a named pipe). A request arriving
  there signs in as a machine, carrying the role the main Termote sends, view when it sends none
  (`server/bridge_socket.go:13`). The main Termote sends the role of the client that made the request, so a
  view-only device here is view-only there (`server/machine_proxy.go:311`).
- Over the bridge, signing in or out, pairing, sign-in links, the devices and sign-ins lists, Web Push,
  alert destinations (`/api/mux/alerts`), settings proposals and worktree-setup proposals are never
  reached. A job's finish is allowed only from the other Termote's CLI, and a finish's `.env` confirm,
  a job's grants and approving or retrying its run only from a browser signed in there with a full role. A
  request refused here gets 403 `machine_forbidden` (`server/bridge_socket.go:80`,
  `server/bridge_socket.go:109-142`). Automation's settings do pass the bridge: a full client there reads
  them, and a change from anything but such a browser gets 403 `run_user_only` from the handler itself
  (`handleDispatch` in `server/job_dispatch_gate.go`).
- The main Termote's proxy runs the cross-site checks itself and strips this server's credentials and
  headers before forwarding (`server/machine_proxy.go:21-29`, `server/machine_proxy.go:310`).
- The server's own ssh runs with `BatchMode=yes`, `StrictHostKeyChecking=yes`, Termote's key only, and
  forwarding, TTY and local commands off (`server/machine_ssh_args.go:32`, `server/machine_ssh_args.go:52`).

### Status and retries

| Status         | When                                                                                                                                   | Citation                                                                                        |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| `connecting`   | Not tried yet                                                                                                                          | `server/machine_link.go:40`                                                                     |
| `online`       | It answers                                                                                                                             | `server/machine_conn.go:39`                                                                     |
| `unauthorized` | Termote's key is refused                                                                                                               | `server/machine_conn.go:41`                                                                     |
| `hostkey`      | The host key is not the saved one                                                                                                      | `server/machine_conn.go:43`                                                                     |
| `incompatible` | Different API versions, or no bridge greeting: a key without the forced command, a Termote too old to bridge, or a first line too long | `server/machine_conn.go:45`, `server/machine_conn.go:167-171`, `server/machine_conn.go:250-265` |
| `offline`      | Anything else, no Termote server running there included                                                                                | `server/machine_conn.go:47`                                                                     |

After a failure the next try waits 5 seconds, doubling up to 5 minutes; requests meanwhile fail at once
(`server/machine_link.go:46`, `server/machine_link.go:362`). A change of status is logged with ssh's
stderr; the same status again is logged as `still <status>` at most every 10 minutes, and always after a
retry (`server/machine_link.go:53`, `server/machine_link.go:425`). The sidebar shows an unknown status as
`offline` and, under a machine that cannot be reached, its status, a hint and a Retry button (none for a
view-only device); Settings > Machines offers Retry beside a machine not online. Both call
`POST /api/mux/machines/retry`, which tries the machine once at once, whatever the backoff (also one
another request's failure set meanwhile), its apiVersion compared again, up to 15 s, and answers that
try's own status; it never writes the snapshot other clients see, which the poller reads at its next
round. A record removed or replaced connects no more, with or without a master: reload retires its link
before it closes its connections, and a master is registered, reused and forgotten only for the record
that started it, so none outlives a machine removed or replaced during a retry or a poll, and a replaced
record never stops its replacement's (`server/machine_link.go:425`,
`server/machine_routes.go:257`,
`pwa/src/components/sidebar-machines.tsx:305`, `pwa/src/components/machines-section.tsx:299`).

### List, status, remove, import

- `machine list [--json]` prints the saved records (id, label, alias, added) (`server/cli_machine.go:594`).
- `machine status [--json]` prints what the running server sees (`server/cli_machine.go:712`).
- `machine remove <id|label>` forgets the record, reloads the server, asks whether to remove Termote's key
  line from that computer over the user's ssh, never for a Windows machine (`--yes` removes,
  `--keep-remote-key` keeps), then forgets
  its host key (`server/cli_machine.go:629`, `server/cli_machine.go:656`, `server/cli_machine.go:663`).
  Reload also drops the jobs of removed machines (`server/machine_routes.go:246`). It reminds that the
  machine goes on: its agents run, and its Automation starts approved jobs until it is turned off.
- To stop a machine's Automation: turn it off in Settings > Automation with the machine open, before removing
  it, or run `termote agents automation off` on that computer. A start already under way goes on: look at its
  Plan tab before removing it.
- Who approved a run there is in that computer's log as
  `by="machine:<instance id>/<password|device:<id>>"`: `termote status` on the main Termote prints its instance id,
  `termote devices` its devices' ids. The instance id is new at every start where the state directory cannot be
  written.
- `machine import --herdr` reads `herdr machine list --json`, asks about each alias, and runs the add for
  each one agreed (`server/cli_machine.go:783`).

### Update a machine

`machine update <id|label> [--version X.Y.Z] [--yes]` runs that computer's own `termote update` over the
user's ssh, then reads its version again and checks the server still reaches it
(`server/cli_machine_update.go:8`). It refuses a Windows machine (update it there or from Settings > About),
needs `--yes` without a terminal, and names the command to run there for a Homebrew install or a checkout
(`server/cli_machine_update.go:39`, `server/cli_machine_update.go:42`, `server/cli_machine_update.go:64`).
It warns when the machine is now newer than this Termote or on another API version
(`server/cli_machine_update.go:99`, `server/cli_machine_update.go:105`). Update rules are in
[self-update.md](self-update.md).

## States

N/A as a diagram: a machine record has no lifecycle beyond saved or removed; the link status above
changes on each connection attempt (`server/machine_link.go:362`, `server/machine_link.go:402`).

## Permissions

| Role                       | May                                                                                                                                                                | May not                                                                                                          |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------- |
| The CLI (server's OS user) | Add, remove, update, reload machines                                                                                                                               | N/A                                                                                                              |
| Full client in the PWA     | List machines, open one and act there with a full role; signed in with the password or as a paired device, also approve runs, set Automation and give grants there | Add or remove a machine (`server/machine_routes.go:232`)                                                         |
| View-only device           | List machines, open one with a view role there                                                                                                                     | Any write on the machine (`server/machine_proxy.go:311`)                                                         |
| Another Termote (bridge)   | What its forwarded role allows here                                                                                                                                | Sign-in, pairing, sign-ins, push, alerts, proposals: 403 `machine_forbidden` (`server/bridge_socket.go:109-142`) |

## Validation and messages

| Rule                                          | Message / code                                                                                                                                                           |
| --------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Label holding the machine separator           | "invalid label …: … separates a machine from a pane" (`server/cli_machine.go:135`)                                                                                       |
| More than 32 machines                         | "at most 32 machines can be added" at add (`server/cli_machine.go:146-147`); "at most 32 machines" at save (`server/machine_store.go:25`, `server/machine_store.go:139`) |
| Alias not a plain host name                   | "invalid alias …" unless it matches `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$` (`server/machine_store.go:48-58`)                                                                |
| Label empty, over 64, padded or not printable | "invalid label …" (`server/machine_store.go:60-70`)                                                                                                                      |
| Alias or label already added                  | "a machine named … is already added (remove it first: …)" (`server/cli_machine.go:141-145`)                                                                              |
| No `ssh` or `ssh-keygen` on PATH              | "… was not found: install the OpenSSH client" (`server/cli_machine.go:149-153`)                                                                                          |
| Unknown id or label                           | "no machine … (list them: termote machine list)" (`server/cli_machine.go:647`)                                                                                           |
| Reload not from the local socket              | `cli_only` (`server/machine_routes.go:233`)                                                                                                                              |
| Flags that do not go together                 | `server/cli_machine_consent.go:138`                                                                                                                                      |

## Data touched

- `~/.config/termote/machines.json`, written atomically with mode 0600: id, label, alias, remote exe,
  socket dir, remote OS, added at (`server/cli_machine.go:24`, `server/machine_store.go:32`,
  `server/machine_store.go:162`).
- `~/.config/termote/ssh/id_ed25519` and Termote's own `known_hosts` (`server/cli_machine.go:30`).
- One line in `~/.ssh/authorized_keys` on each machine.

## Known limits

- A Termote in container mode cannot be reached as a machine; the add warns when the remote Termote has no saved config (`server/cli_machine.go:218`).
- At most 16 ssh connections per machine (`server/machine_link.go:56`).
- A job made or started by another Termote's orchestrator cannot be approved to run on its own (`run_remote`):
  that orchestrator starts it. A job another Termote's CLI made without naming a pane there is stored as
  `createdBy: "machine"` and can be approved (`server/job_run.go`).
- A machine's push notifications (a job whose start failed, for one) go to the devices subscribed on that
  machine, never to the main Termote's; with `--web=false` it has none, so its Plan tab is where to look.
- Only a Termote that sends `caps.bridgeRuns` over the bridge takes an approval or an Automation change from
  the main Termote; the PWA asks to update an older one.
- A Windows machine's key line names one version's `termote.exe`, so after an update there it is added
  again (`website/src/content/docs/usage/machines.mdx:176`).

- The PWA shows `unauthorized`, `hostkey` and `incompatible` as "Key refused", "Host key changed" and
  "Another Termote release", as `machines.mdx` does; "no Termote server" shows as `offline`
  (`pwa/src/components/sidebar-machines.tsx:34-41`, `pwa/src/i18n/messages/en/shell.ts:364-369`).
- Only the API version is enforced, not the release: the add warns on another API version, and the health
  check and the link fail only on it (`server/cli_machine.go:220-221`, `server/cli_machine.go:573-574`,
  `server/machine_link.go:270-272`).

## Open questions

- `machines.mdx:24-25` says "Both computers on the same Termote release", but only the API version is
  enforced (see Known limits). Should the doc say "the same API version"? Who answers: Lam Ngoc Khuong.
