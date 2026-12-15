---
title: "Terminal backends (mux)"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-15
---

# Terminal backends (mux)

Termote does not run terminals itself: it drives a terminal multiplexer that already keeps them,
and shows its sessions as workspaces, tabs and panes. Four backends exist: tmux (psmux on
Windows), Herdr, Zellij and herdr-core (`hc`). One server runs exactly one backend, chosen with
`--mux` when Termote starts. The backends differ in what they allow, so the server tells the PWA
which actions work through a set of capability flags in every snapshot, and the PWA offers only
those. This spec covers how the backend is chosen, what each refuses, and where they differ. Tabs
are in [session-tabs](session-tabs.md), the stream in [terminal-stream](terminal-stream.md).

## Where it is reached

| Entry point                                        | Who                  | Note                                                                                                                    |
| -------------------------------------------------- | -------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| `termote start --mux <tmux\|herdr\|zellij\|hc>`    | Machine owner        | Native server (`server/cli_start.go:99`)                                                                                |
| `termote restart --mux <...>`                      | Machine owner        | Changes the saved backend without registering the service again (`server/cli_start.go:495`, `server/cli_start.go:1476`) |
| `termote container up --mux <tmux\|herdr\|zellij>` | Machine owner        | Container server (`server/cli_container.go:109`)                                                                        |
| `termote start --dry-run --json`                   | Desktop app, scripts | Prints `availableMuxes` (`server/cli_start.go:859-861`)                                                                 |
| `TERMOTE_MUX` in the service environment           | Nobody (the service) | What `serve` reads; default `tmux` (`server/serve.go:178`)                                                              |
| `caps` in `GET /api/mux/snapshot`                  | The PWA              | Which actions the backend allows (`server/mux.go:97-240`)                                                               |
| `GET`/`PUT /api/mux/hc/layout-source`              | Full client          | herdr-core only: who keeps the layout (`server/hc_layout_source.go:9-16`)                                               |

## Behaviour

### Choosing the backend

- When `--mux` is given, it is saved in the config; a later start without it keeps the saved one
  (`server/cli_start.go:159-161`).
- When no backend was ever chosen, start picks one (`server/cli_start.go:513-517`,
  `server/cli_start.go:303-341`):
  - Herdr running and tmux installed, at an interactive terminal: it asks which one.
  - Both, not interactive: tmux, with a hint to switch.
  - Only Herdr running: Herdr. Only tmux installed: tmux.
  - Neither: the first other backend whose check passes, else an error that names what to install.
- Each backend has a check before it is accepted (`server/cli_start.go:423-454`): tmux or psmux on
  `PATH`; `herdr` on `PATH`; `zellij` on `PATH` at 0.45.0 or later
  (`server/mux_zellij_cmd.go:31`); a usable `hc` for herdr-core, 0.1.16 or later
  (`server/hc_conn.go:28`).
- `availableMuxes` lists the backends whose check passes on this OS
  (`server/cli_start.go:288-301`).
- The service process builds the backend from `TERMOTE_MUX`; an unknown value stops it with
  "unsupported TERMOTE_MUX" (`server/serve.go:497-528`).

### Refusals

| Condition                          | Outcome                                                                                                                                                                                                                                                                              |
| ---------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `--mux zellij` natively on Windows | Refused by start and restart, and by the service if the config says so: Zellij is offered natively on Linux and macOS only (`server/cli_start.go:279-286`, `server/cli_start.go:206-208`, `server/cli_start.go:1506-1508`, `server/serve.go:521-524`, `server/mux_zellij_cmd.go:58`) |
| `--mux hc` in `container up`       | Refused: herdr-core has no auth of its own and belongs to this machine's user (`server/cli_container.go:192-199`); the server also refuses `hc` when it runs in a container (`server/serve.go:500-505`)                                                                              |
| `--mux herdr --no-auth`            | Refused unless `--allow-herdr-no-auth` is also given (`server/cli_start.go:263-269`)                                                                                                                                                                                                 |
| `--mux hc --no-auth`               | Refused unless `--allow-hc-no-auth` is also given (`server/cli_start.go:269-272`)                                                                                                                                                                                                    |
| Any other value                    | "unknown --mux" (`server/cli_start.go:273-274`, `server/cli_container.go:197-198`)                                                                                                                                                                                                   |

Zellij in a container is accepted on any host, since the container runs Linux
(`server/cli_start.go:258-262`).

### What differs between backends

The flags come from each backend (`server/mux_tmux.go:323-331`, `server/mux_herdr.go:163-172`,
`server/mux_zellij.go:135-157`, `server/mux_hc_ops.go:50-66`):

| Behaviour                                           | tmux                                  | psmux (Windows) | Herdr                          | Zellij                 | herdr-core                      |
| --------------------------------------------------- | ------------------------------------- | --------------- | ------------------------------ | ---------------------- | ------------------------------- |
| Switching a tab                                     | Shared by every client of the session | Same            | Per device                     | Per device             | Per device                      |
| Rename a tab or workspace                           | Yes                                   | Yes             | Yes                            | Yes                    | Once a layout with names exists |
| Move tabs                                           | tmux 3.2 or later                     | No              | 0.8.0 or later, not on Windows | Yes                    | Once a layout with names exists |
| Move workspaces                                     | No (tmux has no session order)        | No              | 0.8.0 or later, not on Windows | No                     | Once a layout with names exists |
| Split, close pane                                   | Yes                                   | No              | 0.9.3 or later, not on Windows | Zellij 0.45.1 or later | Yes                             |
| Name a pane                                         | tmux 3.0 or later                     | No              | 0.9.3 or later                 | Zellij 0.45.1 or later | Termote's own layout only       |
| Pane text (history as text)                         | Yes                                   | No              | Yes                            | Yes                    | Yes                             |
| Pane size fixed by the backend, device may drive it | No                                    | No              | Yes                            | No                     | Yes                             |
| Worktrees                                           | Through git                           | Through git     | 0.9.2 or later                 | Through git            | Through git                     |

Version gates: `server/mux.go:161-235`, `server/mux_herdr.go:181-207`, `server/mux_herdr.go:1658-1662`,
`server/mux_herdr_layout.go:12-16`, `server/mux_tmux.go:333-365`. Herdr on Windows names panes
without the layout actions, on purpose (`pwa/src/App.tsx:677-679`).

### Per-backend notes

- **tmux**: Termote's own session (`main` unless `TMUX_SESSION` says otherwise) is created by the
  first snapshot when it is missing (`server/mux_tmux.go:462-466`). Names and paths given to tmux
  are escaped so tmux does not expand `#{...}` in them (`server/mux_tmux.go:65-79`).
- **psmux**: before running psmux, Termote checks that every port psmux recorded is free or held
  by the current user; otherwise psmux does not run, because another user could pose as the
  session's server (`server/psmux_owner.go:1-20`, `server/mux_tmux.go:265-272`).
- **Herdr**: reached on its socket, `HERDR_SOCKET_PATH` or `herdr.sock` in its config folder
  (`server/herdr_socket_unix.go:15-20`), a named pipe on Windows
  (`server/herdr_socket_windows.go:27`). When Herdr is not running, Termote may start
  `herdr server` itself, never in the first 15 seconds after it starts
  (`server/herdr_autostart.go:17-30`, `server/herdr_autostart.go:43-46`). Closing a workspace's
  last tab may need Herdr's own confirmation (see [session-tabs](session-tabs.md)).
- **Zellij**: a new tab needs a client attached to that session, else the server answers 409
  `no_client` (`server/mux_zellij.go:656-657`).
- **herdr-core**: only a full client's snapshot may start the core when it is not running
  (`server/hc_autostart.go:224-232`). The layout (spaces, tabs, panes) is kept either by Termote
  or by herdr-app; the choice is shared by every client of the core
  (`server/hc_layout_source.go:9-16`, `server/mux_hc_ops.go:50-63`).

## Permissions

| Role                | May                                                                                                                                       | May not                                                              |
| ------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------- |
| Machine owner (CLI) | Choose and change the backend                                                                                                             | Run Zellij natively on Windows, or herdr-core in a container         |
| Full client         | Use what the capability flags allow; switch herdr-core's layout source from a browser signed in here (`server/hc_layout_source.go:14-16`) | Change the backend from the PWA                                      |
| View-only client    | See the capability flags                                                                                                                  | Any write; some flags are never set for it (`server/mux.go:188-200`) |

## Validation and messages

| Rule                     | Where                         | Message                                         |
| ------------------------ | ----------------------------- | ----------------------------------------------- |
| Zellij on Windows        | `server/mux_zellij_cmd.go:58` | `errZellijWindows`                              |
| hc in a container        | `server/cli_container.go:196` | "--mux hc is not available in a container; ..." |
| No backend installed     | `server/cli_start.go:337-340` | Error naming what to install, per OS            |
| Action the backend lacks | `server/mux.go:830-831`       | 501                                             |

## Data touched

The chosen backend is the `mux` field of the saved config (`server/cli_start.go:847`). Nothing
else is stored by this feature.

## Known limits

- One server runs one backend; switching needs a restart with another `--mux`.
- Several capabilities depend on the backend's version, read at run time, so an upgrade of the
  backend can change what the PWA offers without a Termote change.

## Open questions

1. The `ViewStream` comment in the capabilities names only Herdr and tmux 3.2 or later
   (`server/mux.go:236-240`); Zellij and herdr-core also attach view-only clients
   (`server/zellij_view.go:55`, `server/hc_stream.go:49`). Which list is intended? (Lam Ngoc
   Khuong)
