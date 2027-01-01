---
title: "Terminal backends (mux)"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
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

| Entry point                                        | Who                  | Note                                                                                                                     |
| -------------------------------------------------- | -------------------- | ------------------------------------------------------------------------------------------------------------------------ |
| `termote start --mux <tmux\|herdr\|zellij\|hc>`    | Machine owner        | Native server (`server/cli_start.go#cli.parseOptionArgs`)                                                                |
| `termote restart --mux <...>`                      | Machine owner        | Changes the saved backend without registering the service again (`server/cli_start.go#cli.planStart`, `#cli.cmdRestart`) |
| `termote container up --mux <tmux\|herdr\|zellij>` | Machine owner        | Container server (`server/cli_container.go#cli.parseContainerArgs`)                                                      |
| `termote start --dry-run --json`                   | Desktop app, scripts | Prints `availableMuxes` (`server/cli_start.go#dryRunResult.AvailableMuxes`)                                              |
| `TERMOTE_MUX` in the service environment           | Nobody (the service) | What `serve` reads; default `tmux` (`server/serve.go#newServeConfigFromEnv`)                                             |
| `caps` in `GET /api/mux/snapshot`                  | The PWA              | Which actions the backend allows (`server/mux.go#Caps`)                                                                  |
| `GET`/`PUT /api/mux/hc/layout-source`              | Full client          | herdr-core only: who keeps the layout (`server/hc_layout_source.go#registerHcLayoutSourceRoute`)                         |

## Behaviour

### Choosing the backend

- When `--mux` is given, it is saved in the config; a later start without it keeps the saved one
  (`server/cli_start.go#mergeSaved`).
- When no backend was ever chosen, start picks one (`server/cli_start.go#cli.planStart`,
  `#cli.detectMux`):
  - The candidates are the backends whose check passes (`#cli.availableMuxes`). With sign-in off,
    Herdr and herdr-core are left out unless their flag accepts it (`#validateMux`); when nothing else
    is installed, start is refused, naming that flag.
  - Their order: a herdr-core or Herdr whose server already runs, then herdr-core, Herdr, tmux or psmux,
    Zellij (`#osMuxes`). On Windows on ARM, where herdr-core has no build, Herdr comes first; the
    machine's own processor counts, not the emulated Termote's (`server/host_arch_windows.go#hostArch`).
  - One candidate: it is used. Several, at an interactive terminal: it asks, the first being the default.
  - Several, not interactive: the first, with a line that says how to switch.
  - None: an error that names what to install, the preferred one first, and `termote backend install`.
- `start` and `restart` start a stopped Herdr or herdr-core at once and wait for it, up to 40 s
  (`server/cli_start.go#cli.waitStarted`, `server/backend_start.go#registerBackendStartRoute`). One that does not
  start is a warning: Termote keeps running and tries again when a page opens. The service's own start at
  login, and `update`, leave it to the page.
- While the backend's server is on its way, `/api/mux/health` answers `degraded` with `starting`
  (`server/backend_start.go#serverStarter`). The desktop app takes a `degraded` server as started and
  opens it (`desktop/internal/core/webtoggle.go#ServerStatus.answers`).
- A backend is looked for on `PATH`, then where its installer puts it (`server/backend_find.go#backendSearch.dirs`), by
  `start` and by the service (`#addBackendToPath`), so one just installed is found before `PATH` names it.
- Each backend has a check before it is accepted (`server/cli_start.go#cli.preflight`): tmux or
  psmux found; `herdr` found; `zellij` found at 0.45.0 or later
  (`server/mux_zellij_cmd.go#zellijMinVersion`); a usable `hc` for herdr-core, 0.1.16 or later
  (`server/hc_conn.go#hcMinVersion`).
- `availableMuxes` lists the backends whose check passes on this OS
  (`server/cli_start.go#cli.availableMuxes`).
- The service process builds the backend from `TERMOTE_MUX`; an unknown value stops it with
  "unsupported TERMOTE_MUX" (`server/serve.go#newMux`).

### Listing and installing a backend

- `termote backend list [--json]` tells, for each backend of this OS, whether it is there, whether Termote can use
  it and why not, and how to install it here: by Termote, by a command to run, or not at all
  (`server/cli_backend.go#cli.backendList`). It never fails for lack of a backend, and marks the preferred one and
  the one a first start would pick.
- `termote backend install <hc|herdr|tmux|zellij> [--yes] [--json]` installs one for this user after a yes
  (`server/cli_backend_install.go#cli.backendInstall`). herdr-core and Herdr go through the copy of their own installer
  that Termote carries (`server/backend_scripts/README.md`), once the newest release is one this Termote drives
  (`#cli.backendRelease`); tmux and Zellij through a Homebrew this user may write, psmux through winget.
- It ends with 3 when nothing was tried (root, a container, no yes, one too old is there), 4 for a release this Termote does not
  drive, 5 when it could not be downloaded or did not end in time (`server/backend_run.go#backendTimeLimits`), 6 when the installer failed or what it left does not run
  (`#backendRefused`).
- It never changes the saved backend.
- The desktop app runs both for its startup screen ([desktop-app.md](desktop-app.md)).

### Moving to another backend

- `termote backend switch <backend> [--agents] [--dry-run] [--yes] [--json]` (`server/cli_backend_switch.go#cli.backendSwitch`)
  says what moves, what stays and why, installs the backend when it is missing, asks, then restarts Termote on it.
  `termote restart --mux` changes the backend too, and makes nothing there.
- Moving to herdr-core or Herdr makes the workspaces of the old backend again: tabs, names, each pane's folder and about the
  same splits (`server/cli_backend_recreate.go#cli.recreateMove`, `server/backend_layout.go#readBackendLayout`).
  Programs, their output and the agents' conversations stay in the old backend, which is never stopped, nor changed but
  for the agents the user takes along (below).
- A pane whose folder is gone, or that Termote may not open, is skipped and named. Where panes cannot be split
  (Herdr on Windows, or before 0.9.3; the preview counts them), or have no room, a pane becomes a tab of the same workspace (`#switchRun.ownTab`).
- A tmux or psmux without a session has nothing to move, and the backend still changes. psmux then answers nothing, as when it
  cannot read its sessions, so that counts only while nothing listens on a port psmux recorded
  (`server/psmux_owner.go#psmuxGuard.noSession`).
- Going back to the backend a move came from, or to tmux, psmux or Zellij, changes the backend only. Workspaces made since
  stay in the newer one, and the preview counts them.
- Moving again makes only what the last move did not, or what is gone since; workspaces that were there already are
  never touched (`#switchRun.forgetGone`). What the old backend does not have at one move (it started again, empty) stays
  noted while it is in the newer one, so it is known by its name and folder when it is back
  (`server/backend_switch_record.go#switchMove.takeTargets`).
- A backend that does not come up healthy is given up: the saved option goes back and Termote starts with the old one
  (`server/cli_backend_switch.go#cli.runBackend`, exit 7; the JSON's `cause` is why, in one line). A move cut short goes on with the same command (exit 8);
  the record of each step is in `backend-switch.json` of the state folder
  (`server/backend_switch_record.go#switchRecord`).
- Agents that do not come along, with their jobs and questions, wait as agents that cannot be seen until Termote is back
  there (`server/mux_key_backend.go#keptElsewhere`).
- Settings suggests the move to users of tmux, psmux and Zellij. The desktop app has the buttons, and the way back
  (`pwa/src/components/backend-switch-card.tsx#BackendSwitchCard`,
  `desktop/internal/core/backend_switch.go#ServerControl.Switch`); a browser, a phone and a machine's view show the
  command in About (`pwa/src/components/backend-switch-card.tsx#BackendMoveHint`). After a move the state and the
  options form of that screen are read again: what was typed stays, except a backend chosen before
  (`pwa/src/components/start-options-section.tsx#carryDraft`). "Not now" is kept on the device, per server and
  backend.

#### Agents that come along

- Only when the user chooses it: `--agents`, a question of its own at the prompt (default no; `--yes` alone never implies it),
  or a button of its own in the desktop app's dialog. Without it no agent is touched.
- An agent comes along when it is Claude Code, Codex or OpenCode, idle, with an empty input box and nothing in the background,
  with a conversation the history finds and no other process has open, and with a process that is known
  (`server/switch_agent.go#agentAPI.readMoving`). Any doubt means it stays; the preview says why
  (`server/cli_switch_agents.go#staysWords`). The agent that runs the command always stays, and every agent of a native
  Windows, both ways: nothing ends one cleanly there, and the result has the line that resumes it. psmux numbers panes per
  session, so an agent there is read by its tab, whose active pane it runs in (`server/backend_layout.go#layoutPaneInfo.readAs`).
- No agent is touched until the new backend runs and has its workspaces. Then, one at a time
  (`server/cli_switch_agents.go#agentsMove.one`): it is checked again to be the same process with the same conversation, ended
  (`server/switch_agent.go#agentAPI.endMoving`: SIGTERM for Claude Code and OpenCode, one Ctrl+D in the empty input box for Codex,
  never harder), and once it is gone its conversation is resumed in its new pane
  (`server/switch_agent_routes.go#agentAPI.resumeForSwitch`). Each step is in the record first, so a run cut short goes on.
- What is not read yet right after the restart keeps no agent back: an unknown status gets a few seconds
  (`server/switch_agent.go#agentAPI.readMovingBy`), and a new pane the time a new tab's shell gets
  (`server/switch_agent_routes.go#paneReady`). A pane that runs something else makes the agent stay, and nothing is typed there.
- Agents of one kind in one workspace are told apart by their tab, and by their pane within one
  (`server/cli_switch_agents.go#layoutLabels`; `tab` in the JSON).
- It starts again in the default permission mode, the one Termote resumes in: how it was started is not known. The result says
  that the mode may differ. One that was ended and did not start is named with the command that resumes it.
- Its jobs and questions follow it (`server/switch_agent_relink.go#jobStore.relink`): the job's agent and workspace, the jobs
  it owns, here and on machines, and its questions. What an agent that stayed owns stays its own. Grants on those jobs end, and
  Termote no longer checks or resumes an agent it had started for a job, which goes to review. `jobs.before-switch.json` in the jobs
  folder is the ledger as it was before.
- Herdr tells a Claude Code's conversation only with its own integration installed (`herdr integration install claude`). Without it
  the agent comes along all the same, by its process, and the result warns that Termote cannot follow its jobs there yet.
- Meanwhile no job starts, no check runs and no answer or message is typed (409 `agents_moving`,
  `server/switch_hold.go#readSwitchHold`); an answer given then is typed once the agent is in its new pane. `termote agents wait`
  waits on and follows the agent (`server/cli_switch_agents.go#cli.followSwitch`).
- Going back with the same choice returns the agents that came along to their old pane when it still waits at an empty prompt,
  else to a new tab of the same workspace (`server/cli_switch_agents.go#cli.returnAgents`). Agents started in the newer backend
  stay there.

What a move does not carry over, kept on a device by the old ids: tab icons and descriptions, the last tab and pane,
collapsed workspaces, the agent remembered for a workspace's tasks, chat and file drafts, review comments, the files open per
pane, and the Chat view's list of shell commands. Links in old notifications open nothing. Hidden
workspaces, collapsed tab groups and the command history stay, since they go by name or belong to no tab.

### Refusals

| Condition                          | Outcome                                                                                                                                                                                                                                                                    |
| ---------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--mux zellij` natively on Windows | Refused by start and restart, and by the service if the config says so: Zellij is offered natively on Linux and macOS only (`server/cli_start.go#osMuxes`, `#cli.validateStart`, `#cli.cmdRestart`, `server/serve.go#newMux`, `server/mux_zellij_cmd.go#errZellijWindows`) |
| `--mux hc` in `container up`       | Refused: herdr-core has no auth of its own and belongs to this machine's user (`server/cli_container.go#cli.mergeContainer`); the server also refuses `hc` when it runs in a container (`server/serve.go#newMux`)                                                          |
| `--mux herdr --no-auth`            | Refused unless `--allow-herdr-no-auth` is also given (`server/cli_start.go#validateMux`)                                                                                                                                                                                   |
| `--mux hc --no-auth`               | Refused unless `--allow-hc-no-auth` is also given (`server/cli_start.go#validateMux`)                                                                                                                                                                                      |
| Any other value                    | "unknown --mux" (`server/cli_start.go#validateMux`, `server/cli_container.go#cli.mergeContainer`)                                                                                                                                                                          |

Zellij in a container is accepted on any host, since the container runs Linux
(`server/cli_start.go#validateMux`).

### What differs between backends

The flags come from each backend (`server/mux_tmux.go#tmuxMux.Caps`,
`server/mux_herdr.go#herdrMux.Caps`, `server/mux_zellij.go#zellijMux.Caps`,
`server/mux_hc_ops.go#hcMux.Caps`):

| Behaviour                                           | tmux                                  | psmux (Windows) | Herdr                          | Zellij                 | herdr-core                                                            |
| --------------------------------------------------- | ------------------------------------- | --------------- | ------------------------------ | ---------------------- | --------------------------------------------------------------------- |
| Switching a tab                                     | Shared by every client of the session | Same            | Per device                     | Per device             | Per device                                                            |
| Rename a tab or workspace                           | Yes                                   | Yes             | Yes                            | Yes                    | Yes with Termote's layout; with herdr-app's, once its document exists |
| Move tabs                                           | tmux 3.2 or later                     | No              | 0.8.0 or later, not on Windows | Yes                    | Yes with Termote's layout; with herdr-app's, once its document exists |
| Move workspaces                                     | No (tmux has no session order)        | No              | 0.8.0 or later, not on Windows | No                     | Yes with Termote's layout; with herdr-app's, once its document exists |
| Split, close pane                                   | Yes                                   | No              | 0.9.3 or later, not on Windows | Zellij 0.45.1 or later | Yes                                                                   |
| Name a pane                                         | tmux 3.0 or later                     | No              | 0.9.3 or later                 | Zellij 0.45.1 or later | Termote's own layout only                                             |
| Pane text (history as text)                         | Yes                                   | No              | Yes                            | Yes                    | Yes                                                                   |
| Pane size fixed by the backend, device may drive it | No                                    | No              | Yes                            | No                     | Yes                                                                   |
| Worktrees                                           | Through git                           | Through git     | 0.9.2 or later                 | Through git            | Through git                                                           |
| View-only stream                                    | tmux 3.2 or later                     | No              | Yes                            | Yes                    | Yes                                                                   |

herdr-core's rename and move flags are on whenever Termote keeps its own layout (the default), and
with herdr-app's layout once its document has been read (`server/mux_hc_ops.go#hcMux.Caps`). The
view-only stream row is each backend's `CanView`, which sets `ViewStream` for a view-only client and
which the stream checks (`server/mux.go#registerMuxRoutes`, `server/stream.go#handleStream`,
`server/mux_tmux.go#tmuxCanReorder`, `#tmuxServerFrom32`, `#tmuxMux.CanView`,
`server/herdr_stream.go#herdrMux.CanView`, `server/zellij_view.go#zellijMux.CanView`,
`server/hc_stream.go#hcMux.CanView`).

Version gates: `server/mux_herdr.go#herdrWorktreesMin`, `#herdrCanPaneMeta`,
`server/mux_herdr_layout.go#herdrCanPaneLayout`, `server/mux_tmux.go#tmuxReorderMin` (pane names
from tmux 3.0), `server/mux_zellij_layout.go#zellijPaneLayoutMin`, `#zellijCanPaneLayout` (Zellij
0.45.1), used at `server/mux_zellij.go#zellijMux.Caps`; the flags are described in
`server/mux.go#Caps`. Herdr on Windows names panes without the layout actions, on purpose
(`pwa/src/App.tsx#paneRenameOn`).

### Agent status per backend

Each pane's snapshot may carry the agent running in it and its status (`idle`, `working`, `blocked`,
`done` or `unknown`); the PWA's badges and the overview read it (`server/mux.go#AgentInfo`).

- **Herdr** reports `agent_status` itself; Termote subscribes to its changes and reports any value
  Herdr does not document as `unknown` (`server/mux_herdr.go#herdrEventTypes`,
  `#herdrAgentStatuses`, `#herdrMux.AgentSession`).
- **herdr-core** reports each terminal's state, which Termote maps the same way; an idle or done
  agent reads as `done` until a person has looked at it, then `idle`. A blocked agent also carries
  what it waits for (`server/mux_hc_model.go#hcAgent`).
- **tmux, Zellij** (and herdr-core terminals without a status) find the agent from the pane's
  process and its transcript, Claude Code and the other agents Termote reads
  (`server/mux_tmux.go#lookupAgents`, `#lookupAgentsWith`,
  `server/mux_zellij_agent.go#zellijMux.fillAgents`, `server/mux_hc_agent.go#hcMux.startingAgents`).
  How a transcript is found is in [chat-view](chat-view.md).

### Per-backend notes

- **tmux**: Termote's own session (`main` unless `TMUX_SESSION` says otherwise,
  `server/mux_tmux.go#tmuxSession`) is created by the first snapshot when it is missing, and by a
  new tab when that fails on the default session (`server/mux_tmux.go#ensureSession`,
  `#tmuxMux.NewTab`). Names and paths given to tmux are escaped so tmux does not expand `#{...}` in
  them (`server/mux_tmux.go#tmuxLiteral`).
- **psmux**: before running psmux, Termote checks that every port psmux recorded is free or held by
  the current user; otherwise psmux does not run, because another user could pose as the session's
  server (`server/psmux_owner.go`, `server/mux_tmux.go#startTmuxTerminal`).
- **Herdr**: reached on its socket, `HERDR_SOCKET_PATH` or `herdr.sock` in its config folder
  (`server/herdr_socket_unix.go#herdrSocketPath`), a named pipe on Windows
  (`server/herdr_socket_windows.go#herdrSocketPath`). A Unix socket served by another user (not this
  uid or root) is refused (`server/herdr_socket_unix.go#dialHerdr`). When Herdr is not running,
  Termote may start `herdr server` itself: when `termote start` or `restart` asks, at once, or when a full
  client opens the page, but not in the first 15 seconds after Termote starts unless `start` or `restart`
  asked before; never where starting is disabled (the container's entrypoint
  starts it), and after a failure only after a delay of 30 s doubling to 10 minutes
  (`server/herdr_autostart.go#errHerdrStarting`, `#herdrStartBackoffMin`, `#herdrStartBackoffMax`,
  `#herdrStartServer`, `#herdrStarter`). Closing a workspace's last tab may need Herdr's own
  confirmation (see [session-tabs](session-tabs.md)).
- **Zellij**: a new tab needs a client attached to that session, else the server answers 409
  `no_client` (`server/mux_zellij.go#errZellijNoClient`).
- **herdr-core**: only a full client's snapshot, or `termote start` and `restart`, may start the core when it is
  not running (`server/hc_autostart.go#hcClient.get`, `server/backend_start.go#registerBackendStartRoute`). The layout (spaces, tabs, panes) is kept either by
  Termote or by herdr-app; the choice is shared by every client of the core
  (`server/hc_layout_source.go#registerHcLayoutSourceRoute`, `server/mux_hc_ops.go#hcMux.Caps`).
  Reading the choice is refused to a view-only client; changing it needs the write role and a
  browser that may grant (`server/hc_layout_source.go#registerHcLayoutSourceRoute`).

## Permissions

| Role                | May                                                                                                                                                             | May not                                                                                                    |
| ------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| Machine owner (CLI) | Choose and change the backend                                                                                                                                   | Run Zellij natively on Windows, or herdr-core in a container                                               |
| Full client         | Use what the capability flags allow; switch herdr-core's layout source from a browser signed in here (`server/hc_layout_source.go#registerHcLayoutSourceRoute`) | Change the backend from the PWA                                                                            |
| View-only client    | See the capability flags                                                                                                                                        | Any write; Places, pane naming and pane arranging are never set for it (`server/mux.go#registerMuxRoutes`) |

## Validation and messages

| Rule                     | Where                                        | Message                                         |
| ------------------------ | -------------------------------------------- | ----------------------------------------------- |
| Zellij on Windows        | `server/mux_zellij_cmd.go#errZellijWindows`  | `errZellijWindows`                              |
| hc in a container        | `server/cli_container.go#cli.mergeContainer` | "--mux hc is not available in a container; ..." |
| No backend installed     | `server/cli_start.go#cli.detectMux`          | Error naming what to install, per OS            |
| Action the backend lacks | `server/mux.go#muxError`                     | 501                                             |

## Data touched

The chosen backend is the `mux` field of the saved config (`server/cli_start.go#dryRunResult.Mux`).
`termote backend switch` keeps `backend-switch.json` (0600) in the state folder: the ids, names, folders and layout it moved,
with no command line and no output (`server/backend_switch_record.go#switchRecord`).

## Known limits

- One server runs one backend; switching needs a restart with another `--mux`
  (`server/serve.go#newMux`).
- Several capabilities depend on the backend's version, read at run time (tmux's retried after 30 s,
  `server/mux_tmux.go#tmuxVersionRetry`, `#tmuxVersion`; Herdr's,
  `server/mux_herdr.go#herdrMux.Caps`), so an upgrade of the backend can change what the PWA offers
  without a Termote change.
- The `ViewStream` comment in the capabilities names only Herdr and tmux 3.2 or later
  (`server/mux.go#Caps.ViewStream`); it is out of date, since Zellij and herdr-core attach view-only
  clients too (see the table above).

## Open questions

None.
