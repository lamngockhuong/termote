# Security invariants: Mux backends and panes

Part of the [security invariants](README.md): tmux, psmux, Herdr, Zellij and herdr-core, panes, groups and worktrees.

- **Herdr guard**: `--mux herdr --no-auth` is refused unless `--allow-herdr-no-auth` is also
  given, since Herdr exposes every workspace on the host
- **Herdr autostart** (`server/herdr_autostart*.go`; the only place serve starts `herdr`): `GET
  /api/mux/snapshot` of a full client (not a view-only device, not `peek=1`) starts `herdr server`
  when nothing listens on Herdr's socket (Unix: `ENOENT` or `ECONNREFUSED`; Windows: pipe not
  found), and so does the CLI's start request (Backend start, below). Never from the stream route, `viewSnapshot`, `peekSnapshot`, the event subscription or any
  other write route, never in a container (the entrypoint starts Herdr with a config dir serve does not
  know), and no flag turns it off. The request answers its old error at once; the start runs
  in the background, one at a time. argv is `[herdr|herdr.exe resolved through PATH, "server"]`,
  never a shell; Windows runs only an `.exe`, and a match through `.` in `PATH` (`exec.ErrDot`) is
  refused. Env is `terminalEnv()` (no `TERMOTE_*`) without any `HERDR_*` variable, plus
  `HERDR_SOCKET_PATH` = the socket serve dials. A Windows pipe owned by another user (the owner of
  the pipe object, `checkPipeOwner`: this user, or the default owner this process's token gives
  what it creates, never only the user of the serving PID, which another process may hold by the
  time it is looked up; that user must be one of them too, since every instance of a pipe shares its
  owner), or on Linux,
  macOS and the BSDs a Unix socket whose peer (`SO_PEERCRED`, `LOCAL_PEERCRED`, `LOCAL_PEEREID`) is
  neither this user nor root (`dialHerdr`, as `HERDR_SOCKET_PATH` in a shared directory could let another user make it
  first), is never treated as missing: it writes an `audit: herdr pipe refused` line (once per reason) and never
  starts Herdr. Not
  within `herdrStartGrace` (15 s) after serve starts, unless the CLI asked; a failed start (not started, no ping within
  `herdrStartWait` (10 s), exited before answering, exited within `herdrStableAfter` (1 min) after
  answering) backs the next one off 30 s, doubling to 10 minutes, reset by an answer only once the
  Herdr Termote started has run `herdrStableAfter`; a Herdr that never answers is killed before the
  backoff, so tries never pile up; a Herdr that exits because another took the socket is not a
  failure. If `<herdr config dir>/session.json` existed before the start, snapshots answer
  "starting" until a workspace is back or `herdrStartWait` passes; the server creates no
  workspace. The process is detached (Unix `Setsid`; Windows `CREATE_NO_WINDOW |
  CREATE_NEW_PROCESS_GROUP`, first with `CREATE_BREAKAWAY_FROM_JOB`, again without it on
  `ERROR_ACCESS_DENIED`), so it outlives `stop`, `restart` and `update`. Its output goes to
  `<stateDir>/herdr-autostart.log` (0600, append mode; on Windows opened with `FILE_SHARE_WRITE` and
  `FILE_SHARE_DELETE`, so `logs clean` empties it and `uninstall --purge` deletes it while Herdr runs; a log that cannot be opened discards the output,
  Herdr still starts); errors are logged only, never returned. Windows flags are
  not yet verified on a real machine
- **Backend start** (`server/backend_start.go`; `POST /api/mux/backend/start`): `termote start` and
  `restart`, which the user ran, ask the server they started to start a stopped Herdr or herdr-core at once.
  Only a request that arrived on the CLI local socket reaches it: over TCP, the desktop socket, the machine
  bridge and the container's CLI socket the route answers 404, whatever the sign-in, so no browser, paired
  device or other Termote starts a program with it (a full client's snapshot does, as before). It takes no
  input: which program, argv, environment and socket are the autostart's own. It goes through the same
  starters as the snapshot, so one start runs at a time, a failed one keeps its backoff, and a socket served by
  another user is refused and audited, never answered with a start; it only ends the 15 s grace after serve
  started. tmux, psmux and Zellij answer 404 `unsupported`. It answers `{ok: true}` before the start ended,
  and writes an `audit: backend_start` line with the backend and the peer pid. `/health` then adds `starting:
  true` to `degraded` while a start runs, or while the server is stopped, may be started (autostart is
  not disabled) and no start of it failed; it names no
  error. Reading health starts nothing. The CLI waits up to `backendStartWait` (40 s) and only warns when the
  backend does not come up. `update` and the service's own start at login never ask.
- **Backend install** (`termote backend list|install|license`, `server/cli_backend.go`, `server/cli_backend_install.go`,
  `server/backend_find.go`, `server/backend_scripts/`): installs a terminal backend for the user who runs it. There is
  no HTTP route for it, on the server or a socket: only the CLI, and the desktop app running it (Desktop
  backend choice in [desktop.md](desktop.md)). Nothing is installed without a yes: the prompt in a terminal
  (default no), or `--yes`; without either it refuses. It refuses root and the container, never runs `sudo`, does
  nothing when the backend is there, and refuses one that is there but too old, naming its own update. It never
  reads or changes the saved backend beyond saying which one is saved (Backend switch, below, changes it, and installs
  through here). herdr-core and Herdr are installed by upstream's own scripts, **the
  reviewed copies in the binary**, never one fetched: `server/backend_scripts/README.md` records each copy's source, date
  and SHA-256, which a test compares with the files (kept byte for byte by `.gitattributes`), with upstream's
  Apache-2.0 license beside them (`termote backend license` prints both). A weekly workflow
  (`backend-scripts.yml`, read-only) fails when upstream's differ and changes nothing. A newer copy is taken by
  hand, after reading the difference. Before the question the CLI reads upstream's manifest from the
  fixed sources of Mux backend update and refuses a release Termote would not drive (Herdr's `protocol`, herdr-core's
  `generation`, the minimum version). The script then downloads the archive over HTTPS and checks its SHA-256
  against the manifest itself; there is no signature on Linux and Windows, which the question says, as it says that
  herdr-core is an early version and turns on systemd linger on Linux. herdr-core's version is pinned to the checked one
  (`HC_VERSION`); Herdr's script takes none, so what it installed is compared with the checked version afterwards, and
  a newer one is checked again. herdr-core's script asks for its archive with `?src=install`, upstream's count of downloads: nothing of
  the user's or of Termote's is in it, and it is kept because the copies stay as upstream published them. The scripts run as `/bin/sh -s`
  with the script on stdin, or on Windows as `powershell -NoProfile -NonInteractive -ExecutionPolicy Bypass -File
  <temporary copy>`, without `TERMOTE_*` and without every variable that would change what they download, check or
  write (`backendScriptDrop`); on Windows `PSModulePath` goes too. A script gets 10 minutes (herdr-core, which sets no
  limit of its own) or 30 (Herdr): then, or when the command is told to end, it is ended with every process it started
  (its process group, on Windows a kill-on-close job), and the lock is released (`runBackendProgram`,
  `TestBackendInstallThatHangs`, `TestBackendRunnerEndsTheTree`). After any failure the program files that were not there
  before the run are removed, so a half-copied one never counts as a backend, and its temporary folder too. Homebrew and
  winget have no limit. tmux and Zellij are installed only by a Homebrew
  whose Cellar this user may write (absolute path, argv), psmux only by winget (`--id marlocarlo.psmux --exact`);
  everywhere else `list` gives the command for the user to run. One install at a time (`backend-install.lock` in the
  state dir); a success writes an `audit:` line `backend_install` with the backend and version. Afterwards the program has to run
  and pass `start`'s own check. `start` and the service look for a backend in PATH, then only in the fixed folders its
  installer uses under this user's home (`~/.local/bin`, `%LOCALAPPDATA%\Programs\herdr-core`,
  `%LOCALAPPDATA%\Programs\Herdr\bin`, winget's) and in a Homebrew this user may write: another
  user's is never run unless PATH names it. The service puts such a folder at the end of its own PATH, never
  before one of the user's.
- **Backend switch** (`termote backend switch <backend>`, `server/cli_backend_switch.go`, `server/cli_backend_recreate.go`,
  `server/backend_switch_record.go`, `server/backend_recreate.go`, `server/backend_layout.go`;
  `GET`/`POST /api/mux/backend/layout`): changes the saved backend and makes the old one's workspaces again in
  herdr-core or Herdr. Only the CLI starts it, or the desktop app running the CLI (Desktop backend switch in
  [desktop.md](desktop.md)): no route of the server changes a backend.
  - **The route** reads the workspaces (GET) or makes one piece of one (POST: a workspace, a tab, a pane beside
    another, or names). Only a request on the CLI local socket reaches it: over TCP, the desktop socket, the machine
    bridge and the container's CLI socket it answers 404, whatever the sign-in. POST goes through `requireWriteRole` and
    the JSON body limit, makes things in herdr-core and Herdr only (501 in the others, so the backend left gets
    nothing from it), and names the backend it is for: another one running answers 409 `backend_changed`, so an id of one
    backend is never used in another. A folder goes through `resolveGroupCwd` and its deny list, as a new workspace's
    does; names lose control and format characters and a leading `-`, and are cut to 64 bytes (`recreateName`). Both
    reach a backend by RPC or argv alone, never a shell or a tmux format. Errors are logged, never returned. Each new
    workspace writes an `audit:` line `backend_recreate`.
  - **Agents that go along** (`server/cli_switch_agents.go`, `server/switch_agent.go`, `server/switch_agent_routes.go`,
    `server/switch_agent_end_*.go`; `POST /api/mux/backend/agent`): only with `--agents` or a yes of their own; `--yes` alone
    never takes one. The route does one step for one agent, with `requireWriteRole` and the JSON body limit, and answers on the
    CLI local socket only, 404 elsewhere, so no browser, phone or machine ends or resumes an agent through it. It refuses unless
    a switch's hold is in force and names the agent's pane (409 `not_switching`), and for a session id, kind, process or
    pane of another form (`TestSwitchAgentRouteGuards`).
    - _Which process._ An agent is ended only while the pane still runs the recorded PID with the recorded start time, kind and
      session, its conversation's file is as it was, it is idle with an empty input box, and no other process has the
      conversation open; else it stays (`TestSwitchAgentChangedMeanwhile`). `endProcess` takes the process handle before it
      checks the start time, and sends SIGTERM to that PID alone: never a group, a name, or a harder signal. Codex gets one
      Ctrl+D, after the same check that its process is in the terminal's foreground. That is the one thing written to the backend left;
      in the moment between check and key the agent could end by itself, and its shell would get the key. On Windows nothing is ended.
    - _One process per conversation._ A session is resumed only once its process is gone and no other has it open, by
      `resumeCommand` with ids in the known formats, in a pane that waits at its shell's prompt, in the default mode
      of `agentModeFlags`, never with a flag that loosens or the ones kept for starts. The pane has to wait at its prompt before the agent is
      ended too, or the agent stays (`TestSwitchAgentPaneNotReadyAtFirst`). A step asked twice ends or types
      nothing twice (`TestSwitchAgentsInterrupted`).
    - _The hold_ (`server/switch_hold.go`, `<state dir>/backend-switch-hold.json`, 0600) names the command's process and the panes that
      move. It counts only while that very process runs, and 30 minutes at most, so a command that died holds nothing
      (`TestSwitchHold`). Audits `backend_switch_agent`.
  - **Refused**, with nothing changed: in a container, as root, without a yes (the prompt, default no, or `--yes`),
    while an update, an install or another switch runs (`update.lock`, `backend-install.lock`, `backend-switch.lock`),
    with sign-in off unless the target's own allow option is on, on a machine where Termote was never started, for a
    backend that cannot run or be installed here, and where the change would move the port or make a new password.
  - **Only `mux` changes** in the config (and `hc`'s path and environment): every other option, the password's hash and
    the paired devices stay. The command never makes, reads or shows a password.
  - **The new backend has to answer healthy** before anything is made in it. When it does not, the old config is
    written back and Termote started with it again (exit 7, `audit:` `backend_switch_rolled_back`). Ctrl+C and a closed
    terminal wait until one of the two runs.
  - **The record** (`<state dir>/backend-switch.json`, 0600, written whole) holds ids, names, folders and layout of
    each move and what was made for it, and for an agent that goes along its kind, session id, folder, PID, start time and the
    size and time of its conversation: no command line, no output, no prompt, no secret. An agent in it with a session id
    of another form makes the whole record invalid (`TestSwitchRecordAgents`). It is saved before each request and after
    each answer, so a run cut short goes on with what is missing (exit 8, then the same command), and looks for what its
    last request made before it asks again. A workspace the record does not hold is never touched; one it holds is made
    again only once it is gone.
  - **Keys of a backend left**: no two backends write a pane or tab key alike (`keyBackend`, `TestKeyBackend`). A key of
    another backend than the running one means "cannot be seen from here", never "gone" (`keptElsewhere`): see Job
    dispatcher, Job ledger and Orchestrator asks in [agents.md](agents.md).
- **Zellij sessions** (`server/mux_zellij*.go`, `server/zellij_*.go`; Zellij 0.45 or later,
  `newMux` and `start` check it; Linux and macOS natively, refused on Windows by `start`/`restart`
  and `newMux`, never by the shared `validateMux`, so `container up --mux zellij` works on any
  host): every running session of the server's user is a group (as tmux; no extra no-auth guard).
  Before every `zellij` command (listing, action, `attach`, `subscribe`) the socket dir
  (`ZELLIJ_SOCKET_DIR`, else `$XDG_RUNTIME_DIR/zellij` on Linux, else `$TMPDIR/zellij-<uid>`) is
  checked (`zellijCheckSocketDir`): made 0700 when missing, it must be a directory (not a
  symlink) of the server's uid that others cannot write; its group write (Zellij makes
  `$XDG_RUNTIME_DIR/zellij` 0775 under umask 002; `$TMPDIR/zellij-<uid>`, the socket dir on macOS,
  it sets to 0700 each time it runs) is then taken away (`zellijOwnSocketDir`: checked and changed through one
  descriptor opened with `O_NOFOLLOW`, then stat'ed again through it: a mount that takes the
  chmod but keeps the mode, some FUSE, SMB or vfat, is refused; logged), so another member of its
  group cannot swap the contract dir after the check; and its `contract_version_1`, where the
  sockets are, when there, must be one of that uid with no group or other access (Zellij makes it
  0700); else no command runs, 503 `zellij_socket_dir`, the reason logged once. Zellij 0.45 makes
  the socket dir only when it is missing and never loosens an existing one (it sets the contract
  dir and `$TMPDIR/zellij-<uid>` to 0700); a dir removed and made again by Zellij is caught by the
  check before the next command.
  Every `zellij` call is argv only, never a shell; a positional value goes after `--` (`attach`
  takes none: there `--` starts a command, so a session name is passed only when
  `zellijPassableName` holds: no leading `-`, not `help`/`options` in any case, no control or
  format character, no `/`, not `.` or `..`, no longer than sun_path (108 Linux, 104 macOS) less
  the socket dir; the same for a name decoded from a client's id, else 400); names Termote
  creates or renames also refuse a trailing `;` (400 `invalid_name`); tab names
  refuse control and format characters (Zellij stores them verbatim). Ids: group `z` +
  base64url(name), tab `<gid>:t<id>`, pane `<gid>:p<N>` (`terminal_N`), `Tab.key`
  `<gid>/terminal_<first N seen>`, kept while the tab id lives (Zellij reuses tab ids). Zellij
  0.45 gives a CLI call the lowest free client id and removes it twice when the call exits, so
  a call or client connecting in between is dropped: every call holds `zellijGate`'s read side,
  a client attaching holds the write side from 150 ms before it starts until it has drawn 1 KiB,
  and Termote's actions on one session run one at a time (two at once can swap outputs), under
  a per-session lock taken only for a session the last `list-sessions` showed running, else
  after one more listing finds it (a session nobody runs: no action, no retry, no lock kept; a
  session `attach -b` just started is waited for, up to 6 listings);
  listings are retried (empty, failed, or not the listing's shape: tabs need `tab_id`/`position`,
  panes `id`/`is_plugin`/`tab_id`) and never answered empty; `Capture` (the screen an agent write
  is checked against) is read twice and must match;
  repeatable actions are retried (`zellijRepeat`), others checked by listing (new tab, move,
  rename and delete session). Typed keys, pastes and Chat messages go only through a Termote
  client's PTY (the stream's, else a hidden one kept 5 s), never argv (`write-chars`, `paste`,
  `send-keys`, `write` are never run, a test checks). A client is placed on its pane (Zellij has
  no per-client CLI target; an action runs as the client that last sent a key): under the
  session's slot, the kitty key Ctrl+Alt+Shift+Pause (`ESC[57362;8u`, unbound, written to no pane
  outside kitty keyboard mode) into its PTY, then `focus-pane-id`; every other client is
  checked on every try, success included, and one moved by a user's key in that window is moved
  back and the try repeated (5, then 503 `busy`); then the no-op key again and at once
  `switch-mode locked` (only that client: the PWA's Ctrl combos reach the pane; the user's own
  locked-mode bindings still act). Dropped clients, empty listings and a session gone mid-write
  answer 503 `busy`. A stream whose client left its pane is
  closed at the next snapshot. The view role runs `subscribe --pane-id terminal_N --ansi -f json`
  (lines ≤ 1 MiB, rows ≤ 64 KiB, size from `list-panes` sent before renders at it; decoding that
  stops early kills it, an exit without `pane_closed` is code -1), never a
  client, and a view-only client's snapshot only peeks (`main` is made only for a full one). On every
  backend, what such a client is not sent (`withoutMeta`: pane folders, metadata, a blocked agent's reason)
  is taken out of its own copy only, after the tracker kept the read whole (`observeFor`, `server/stream.go`):
  the last snapshot serves the other clients and finds jobs' and schedules' repositories, so every route
  that answers a view-only client from it leaves those out itself.
  `SelectTab` and `MoveGroup` are `errUnsupported`, `Caps.Scroll` false (the viewport is shared
  by every client). New tabs need an attached client (409 `no_client`, upstream #5594), and open with
  `--cwd=<dir>`, one argv element, `dir` the folder `list-panes` reports for the first terminal pane of the
  session's first tab (`zellijSessionFolder`, absolute only; never a client value), so a new tab opens
  where the session works, not in Termote's own folder (Zellij's default without `--cwd`); sessions
  of another `contract_version_*` running → 503 `zellij_version_mismatch` before creating.
  Closing a session runs `delete-session --force` (no resurrection entry). Children lose
  `ZELLIJ`, `ZELLIJ_SESSION_NAME`, `ZELLIJ_PANE_ID` (`terminalEnv`); `ZELLIJ_SOCKET_DIR` stays,
  and `serviceEnv` passes it with `XDG_RUNTIME_DIR` (and `TMPDIR` on macOS). `serviceEnv` also
  passes `XDG_CACHE_HOME`, so the service keeps the Files trash and the uploads where
  `uninstall --purge`, reading its own shell's, removes them (`TestServiceEnvKeepsCacheHome`). A `TERMOTE_*`
  variable in a Zellij server's environment is logged at start (it cannot be unset). The Chat
  view finds a pane's shell only among the children of the one same-uid `zellij --server`
  holding the session socket (Linux: `sock_diag` `UNIX_DIAG_VFS` matches the socket file's
  inode, so a rename keeps it; macOS: `lsof -U` by the bound path, so a session renamed under
  Zellij 0.45 is not found) with exactly one `ZELLIJ_PANE_ID=<N>`, failing closed. On macOS, where 27 hides the
  environment of Apple's programs (`/bin/zsh`, `/bin/bash`), a pane no environment names is matched by spawn order
  (`zellijMatchByOrder`, Zellij 0.45/0.46 only: a terminal's id comes from a counter that never goes back and its
  fork follows in the same call): the session's terminal panes listed before and after one `kern.proc.all` read
  must agree, no running pane may be a command pane, the server's live session leaders on a terminal must be
  exactly one per running pane with distinct start times, and each pair's `pane_cwd` must equal the process's cwd
  (`lsof`) and any readable `ZELLIJ_PANE_ID` must name that pane; any doubt fails the whole session, never a
  guess. Linux and the container use the environment only. Zellij 0.45 names the socket after
  the session; 0.46 after a random 12-hex id (`server/zellij_pane_pid.go`): a name not found at
  its own socket, or shaped like an id, is matched against the `name` in each socket's
  `session_info/<id>/session-metadata.kdl` (a regular file of the current user, no symlink, first
  4 KiB), else, only when there is no such file and the socket is at most 5 s old (a server too
  new to have written it), the `ZELLIJ_SESSION_NAME` that server started with, which keeps a
  name renamed since: a file that cannot be read or parsed, or an older socket with none, names
  no session; more than one server matching is not found; the pane command is cut to its
  first word. The reaper matches only `zellij attach <name> options --show-startup-tips false
  --show-release-notes false` and the exact `subscribe` argv. New sessions get their floating
  plugin panes (setup wizard, release notes, tips) closed for 1.2 s after `attach -b`.
  Pane layout (`server/mux_zellij_layout.go`, Zellij 0.45.1 or later, the version checked; else
  501): each action runs once, never through `zellijRepeat`, on the `terminal_N` the listing
  confirmed. Only an action Zellij refused with "There is no active session!" while the pane is
  still listed (a command dropped as another client connects) runs again, at most 3 runs in all, and
  only when the listing has not shown it done within 2.5 s: zoom the pane's `is_fullscreen` as asked,
  swap and resize any terminal pane of the tab moved or resized since the listing before it (a
  resize lists the panes once, then only after a refusal, so a round refused after rounds that
  moved an edge counts as done: one step short at most). A listing refused the same way during that
  check is read again within the 2.5 s; only a session unlisted for all of it, or a listing without
  the pane, is 404. Zellij gives no way to tell a dropped command from one it applies later, so a
  refused action Zellij applies more than 2.5 s late is done twice (a zoom toggled back, a swap
  undone, an edge moved twice); a later action or the user puts it right. Zoom, swap and resize read the pane and act under the session's slot, so no client
  positioning runs in between (its `focus-pane-id` onto another pane of a zoomed tab ends the
  zoom, and `move-pane` in a zoomed tab moves nothing). A client Termote attaches to a zoomed
  pane can land on another pane of the tab, which ends the zoom: once it is placed, a tab listed
  with no fullscreen pane left gets `toggle-fullscreen --pane-id` on that pane again (a failure is
  logged only). Zoom is `toggle-fullscreen --pane-id` only when whether the pane is zoomed
  differs (another zoomed pane of the tab put back first): zoomed is the listing's `is_fullscreen`,
  and when several terminal panes of the tab have it (Zellij 0.46 flags every pane a client
  focuses in a zoomed tab) only the one no other terminal pane of the tab equals or exceeds in both
  columns and rows, checked again after for up to 1 s,
  as the listing can lag the toggle (503 `busy` otherwise, the toggle not run again); Zellij moves every client of the tab onto that pane. Swap is `move-pane` (next) or
  `move-pane-backwards` (prev) `--pane-id`: it turns the panes around on screen, the strip keeps
  its id order, and it wraps (never 409). Resize is `resize increase <dir> --pane-id`, one round
  per 5 cells asked, at most 5, under the session's slot. Split has no pane target: under the
  slot, the session's hidden client is positioned on the pane as for a write, the no-op key goes
  to it and `new-pane --direction right|down` follows at once; the clients are listed before and
  after, any other moved is put back (else 503 `busy`), and exactly one new terminal pane in the
  pane's tab must be listed, else every new one is closed (`close-pane --pane-id`) and the split
  is 503 `busy`. Zellij 0.45.1 ignores `new-pane --cwd`, so the new pane starts in the pane's
  directory and another `cwd` is 501. A failed action with the pane gone is 404 `unknown_pane`
- **herdr-core** (`--mux hc`; `server/hc_*.go`, `server/mux_hc*.go`; hc 0.1.16 or later,
  protocol generation 1): Termote is one more client of the core herdr-app talks to. **hc has no
  auth of its own**: whoever reaches its socket or pipe drives every terminal, so the trust
  boundary is this machine's user. `--mux hc --no-auth` is refused unless `--allow-hc-no-auth` is
  given (`validateMux`), and serve refuses `TERMOTE_NO_AUTH=true` with `TERMOTE_MUX=hc` without
  `TERMOTE_HC_ALLOW_NO_AUTH=true` (`validateConfig`); herdr's flag never allows hc, nor hc's herdr.
  A container never runs it: `container up --mux hc` is refused before anything starts, and
  `newMux` refuses hc when `runningInContainer()`. Remote machines' terminals (`m/t7`) are out of
  scope.
  - Connection: one `hc connect` child (argv `[<absolute hc path> connect]`, never a shell) in
    framed mode; every RPC, the events and each attach share it on credit-counted channels. The
    path is found by `start` through `PATH` (absolute only, so never a match through `.`), checked
    with `hc --version` against `hcMinVersion`, and saved in the config (`TERMOTE_HC_BIN`, Windows
    `HcBin`); `hello` with another generation or an older version refuses the backend. Its
    environment is `terminalEnv()` (no `TERMOTE_*`) without any `HC_*` variable (a pane's
    `HC_TERMINAL_ID` would make Termote that terminal's caller), plus `HC_SESSION` and
    `HC_SOCKET` as saved in the config by `start` from its shell (`TERMOTE_HC_SESSION`,
    `TERMOTE_HC_SOCKET`; a shell without one keeps the saved value), never the service's own
    while a saved config exists. Only `serve` with no config file (`newServeConfigFromEnv`, a
    manual run or a test) takes `HC_SESSION` and `HC_SOCKET` from its own environment.
  - Typed allowlist: the params types are the only calls (`server.status`, `terminal.list`,
    `get`, `run`, `kill`, `label`, `read`, `attach`, `events.subscribe`, `doc.get`, `doc.set`; a
    test checks). No `terminal.on`, `send`, `keys`, `rm`. `doc.get` and `doc.set` name only two
    documents of this machine (no `on`; `hcDocName`, checked in `hcCheck`): `herdr-app` and
    Termote's own `termote-layout`. `doc.set` of `herdr-app` (`server/mux_hc_doc.go`) changes
    only a space's or a tab's `name` (`validHcName`: what the group routes accept, no control or
    format character) or the order of `spaces` or of one space's `tabs`: the document is read
    with `doc.get`, must parse within the snapshot's depth and node limits (else 409 `no_layout`,
    nothing written; an unwritten one too), is edited as generic JSON (numbers kept as read, every
    field Termote does not know written back unchanged), and is written over the version read
    (`hcCheck`: a JSON object of at most 1 MiB, version above 0, so Termote never creates
    `herdr-app`). A `conflict` (another client wrote in between) reads and changes again, at most 3
    times, then 503 `layout_busy`; an edit that changes nothing (the same name, a move to the place
    it holds) writes nothing. A list with an empty or repeated id is not moved (409 `no_layout`).
    The core's own text is only logged. One more change, with herdr-app as the layout source only: a
    tab a full client opened from the PWA (`NewTab`; never a task's or an agent's tab, `NewTaskTab`)
    that herdr-app has not taken in after `nameWait` (15 s) is appended last to its space, in the
    shape herdr-app's own adoption writes (`hcDocNewTab`: a row of one block, the pane id
    `adopt:p:<terminal>` numbered past every id the document holds, every value Termote's), only
    when `herdr-app`'s version did not move during the wait nor before the write (a running
    herdr-app would lose what it had not sent yet), the source is still herdr-app, the terminal is
    still live with the same `herdr.space`/`herdr.tab`, the space is already in the document
    (never one added) and every tab of that space is shaped as herdr-app writes one
    (`hcDocShapeOK`); a terminal the document already shows is not added again. Every refusal is
    logged only.
    `termote-layout` (`server/mux_hc_layout.go`, the same write loop, `writeDoc`) holds the layout
    source setting and Termote's own layout. Its `source` says who keeps the layout, for every
    client of the core: absent (or `termote`) Termote, the default, `herdr-app` herdr-app's
    document. Whether `herdr-app` exists decides nothing. The mode is known only once
    `termote-layout` was read (or written) on the current connection (`ownFresh`; a new connection
    or missed events forget it), and a failed read is tried again with a growing wait (up to 10 s).
    Each mode writes only its own document: with Termote, `herdr-app` is never written; with
    herdr-app, `termote-layout` only for its `source` and `seeded`. Every layout write reads
    `termote-layout` again in each try of its round (`editOwnDoc` and the name labels first,
    `editDoc` last, after the edit): another source → 409 `layout_source_changed`, nothing
    written, and the snapshot follows the source read; left open, on purpose: another client
    changing the source between that read and this write. While the mode is not known (not read
    yet, another schema, a `source` word Termote does not know) no layout is written (409
    `own_layout_unknown`, or `no_layout` before the first read) and the snapshot follows
    `herdr-app` when it parses, else the labels, for viewing only. What Termote knows of
    `herdr-app` is one of four states (`hcAppState`): `unknown` (not read on this connection, or
    its last read failed), `absent`, `parsed`, `foreign`; with herdr-app as source its names and
    order are written only once `parsed`. Once, when the source is Termote and `termote-layout` was
    never `seeded` (its first read on a connection, or the route setting the source to Termote;
    never a later event of either document), Termote makes it from `herdr-app`
    (`server/mux_hc_layout_seed.go`): `herdr-app` is only read; if `termote-layout` holds no layout
    and `herdr-app` parses, the order of its spaces and tabs and each tab's tree (ratios from the
    terminals' sizes) are taken, the result read back through `parseHcLayout` before it is written
    (else the layout is kept as read); either way `seeded` is written, and a failed read is tried
    again with the same growing wait. Names from the document are untrusted text: only one
    `validHcName` accepts, within the label limit, goes to `termote.group`/`termote.tab`, only on
    the terminals of a space or tab none of which has a Termote name yet, and only after the
    `doc.set` went through. `termote-layout` is marshalled from Termote's own
    structs only (schema 1, `source` and `seeded` kept as read, no other field kept), at most 1 MiB,
    may be created (version 0: the only document `hcCheck` lets be created); one of another
    schema, or not shaped as Termote writes it (a pane that is not a local id, a split that is
    not `right`/`down` with two sides, past the depth and node limits), is neither followed nor
    written over (409 `own_layout_unknown`). Ovis' `ovis-layout` is never read or written. A pane is
    dropped from the tree for a terminal the core no longer lists (the list is read after the
    document, so it holds every terminal that document's writer knew), never for one only the
    events stream has not shown yet. `terminal.run` sends only `keep`, `cwd` (absolute) and the
    labels `herdr.space`, `herdr.tab` (checked: non-empty, bounded, no control or format
    character), `herdr.seen=0` and, when given, `termote.group` and `termote.tab` (`validHcName`,
    bounded); never argv or env, so the core runs the machine's own shell. `terminal.label` writes
    exactly one label per call, in one of four typed forms (`hcLabelParams`): `herdr.seen`
    (below); `termote.opencode` (below; `parseHcOpencodeLabel` must take it, or `""`); a name, `termote.group`, `termote.tab` or `termote.pane` (`validHcName`, bounded, or
    `""`, which removes it: hc 0.1.16 and 0.1.23 merge labels and drop an empty one); or the
    `herdr.tab` a lone tab gets on its first split (a fresh id, `freshHcTabID`). A name never goes
    with `herdr.seen`, and no other key can be written. Names read back from the `termote.*`
    labels are cleaned (`cleanPaneName`) and used only while Termote keeps its own layout.
  - Addresses: every call naming a terminal takes a local id (`t` + id characters, at most 16;
    `validHcAddress`), checked in the params (`hcCheck`) before anything is sent; a name or
    `m/t7` never reaches the core. Every pane route goes through `requirePane`: the id must be a
    live terminal of this machine in the snapshot, one of herdr's (a `herdr.space` label,
    `hcShown`; never the reserved `~other`, which hides it) or one without a space
    (`hcUnlabeled`). Another machine's terminal never reaches a client or a route. Closing a pane,
    a tab or a space (`kill`, a full client only) also kills the live terminals each of its panes
    started that carry no `herdr.space` label, and theirs, 17 generations deep (`children`), as
    herdr-app does, so its sub-agents do not run on alone. They are found through the core's
    `parent` field, never through an id the client sent.
  - The CLI's own pane: the snapshot's `hcEndpoint` is the cleaned, absolute endpoint of the live
    connection's post-connect probe (`hcEndpoint` resolved from the same env and `core.lock` just
    before it, kept with the connection and cleared when it ends; `hcMux.selfEndpoint`). It is set
    only over the local socket (`isLocalSocket`): never over TCP (a full client, a view-only device,
    `peek=1`), the machine bridge or the desktop socket (`TestSnapshotHcEndpointOnlyOverTheLocalSocket`,
    on Windows too). On Windows it is a named pipe (`\\.\pipe\...`), whose server the probe's
    `dialHerdr` checked is owned by this user (`checkPipeOwner`). The CLI matches it with `HC_TERMINAL_SOCKET`
    (see `self` in [agents](agents.md)).
  - Terminals without a space (`server/mux_hc_unlabeled.go`): helpers a pane started (`hc run`)
    show as a tab right after their parent's, the rest (another program's: Ovis, an ssh session,
    `hc run` from a shell outside) in the group `~other` (`Group.Other`, tabs `to-<address>` with
    `Tab.Unlabeled`). This widens what Termote controls: every program of this user that runs in
    the core can now be seen by any signed-in device, view-only ones included, and typed into by a
    full one; the trust boundary stays this user, as the core has no auth of its own. By role:

    | Route                                                  | Full client               | View-only           |
    | ------------------------------------------------------ | ------------------------- | ------------------- |
    | Stream                                                 | attach, type              | observe             |
    | Read text, scroll, Chat view                           | yes                       | as a herdr terminal |
    | Keys, paste, type a line, interrupt, start an agent    | yes                       | no                  |
    | Files (the pane's folder)                              | yes                       | git-tracked only    |
    | Close the tab (`closeUnlabeled`)                       | yes                       | no                  |
    | Name the tab or pane (`termote.tab`, `termote.pane`)   | yes, in every layout mode | no                  |
    | Split, zoom, swap, resize, move, a new tab in `~other` | no (`unsupported`)        | no                  |

    Closing reads the terminal again first (`unlabeledTerminal`): still live here, still without a
    space, started by the same terminal as the snapshot said, else `changed`; one already ended
    (with its parent, even before its event came) counts as closed. Closing a group closes the
    helper tabs it shows the same way, after its own tabs. The PWA closes `~other` tab by tab, only the tabs it showed,
    so a terminal that started since is never closed unseen; `CloseGroup`, `NewTab`,
    `NewTaskTab`, `RenameGroup` and `MoveGroup` refuse `~other`, and `groupIndex` (jobs'
    `--workspace`, worktrees, `agents start`) never matches it. No `herdr.*` label is ever written
    on such a terminal (`hcSeenNeed` needs a space), only `termote.tab` and `termote.pane`, and
    `termote-layout` never holds one.
  - Autostart (the only place Termote starts the core): `hc connect` starts a core that does not
    run (`connect_or_start`), so it is spawned only when the core answers, or for a full client's
    page snapshot (`startingSnapshot`) or the CLI's start request (Backend start, above), never for a peek, a view-only device, the stream,
    `/health` or the push watcher. "Runs" is `HC_SOCKET`, else the endpoint the core wrote in
    `<state>/herdr-core/<session>/core.lock`, else (Windows, where a running core's lock on byte 0
    keeps `core.lock` from being read) what hc itself dials: `socket` in herdr-core's
    `config.toml` (`hcConfigSocket`: a regular file of at most 64 KiB, opened without blocking, the key
    matched exactly, a file that does not decode ignored), else
    `\\.\pipe\herdr-core-<USERNAME's ASCII letters and digits>-<session>.sock` (`hcDefaultEndpoint`),
    accepting a connection, and a probe starts nothing. The endpoint counts only when this user
    serves it (`dialHerdr`, as for Herdr): a Windows pipe owned by another user, or on
    Linux, macOS and the BSDs a Unix socket whose peer (`SO_PEERCRED`, `LOCAL_PEERCRED`,
    `LOCAL_PEEREID`) is neither this user nor root (`HC_SOCKET` or `socket` in `config.toml` in a shared directory, or the pipe name every
    user shares, made first by another user), is never treated as missing: `hcCoreRunning` returns
    the refusal, and `hc connect` is neither spawned nor started for it; the client gets 503
    `unavailable` (`errHcRefused`, no OS text) and serve writes an `audit: hc socket refused` line
    (once per reason). hc connect dials the endpoint itself, so once it answers its hello the probe
    runs again before the connection is used; a refusal then closes it (ending `hc connect`)
    before Termote sends anything through it. Left open: an endpoint swapped between hc's own dial
    and that second probe so that the two land on different servers (a pipe instance of another
    user under the same name, or a socket file replaced in a directory both users write), since
    Termote cannot see whom hc connect reached. The second probe finding no core at all (an
    endpoint that answered hc connect's hello, then stopped listening) is a refusal too
    (`errHcGoneAfterConnect`): the core hc connect reached must still answer there. A
    core that stops between the probe and the spawn is started by `hc connect`: an accepted gap.
    A failed start backs off like Herdr's. A core Termote starts inherits the service's
    environment, and the terminals herdr-app opens later inherit it from the core;
    `termote stop` and `uninstall` never stop it.
  - Snapshot: built from the events stream and, as the layout source says, from `termote-layout`
    brought in line with the terminals (`reconcileHcLayout`), or from herdr-app's document (parsed
    with depth and node limits; one that does not parse, or none, falls back to the labels). Its rects are
    cut from a fixed nominal frame by the tree's ratios, never from the terminals' sizes. Names, titles, folders and agent
    words are cleaned (`cleanPaneName`; an unknown app is `other`); argv and pids never reach a
    client. The pane's pid is used server side only, for the Chat view: the process walk under it finds the agent's
    session, and an agent starting before it has one (`StartingAgent`, a trust dialog at start; see
    [agent-chat](agent-chat.md)); a terminal that reports no status shows that starting agent in the snapshot, its
    name and `unknown` only (`startingAgents`: Codex reports none). What an agent reported with
    its OSC 7501 status (any program printing in the terminal can report it) shows only as facts of
    that status: a blocked agent's `kind` from a fixed set (`permission`, `question`, `auth`; any
    other word is `other`, never the program's own) and its `msg` (`Agent.Message`: control and
    format characters stripped, trimmed, at most 200 runes, `cleanAgentMessage`), a working or
    blocked agent's `progress` only as a whole number 0-100. `Message` reaches full clients only
    (`withoutMeta` drops it, for the snapshot route and the view stream alike), never a push
    notification, the activity timeline or `termote agents`; the PWA shows it as a quote of what the
    agent says (`agent-report.tsx`), never as Termote's words or a button.
  - Streams: a full client attaches as a viewer that may type, at the terminal's size (typing
    never resizes the desktop's pane; only drive does); a view-only device attaches with
    `observe` (the core lets it neither type nor resize). Input waiting for an attach is held up
    to 1 MiB. One stream drives a terminal's size at a time (`takeDriver`): the client that asked
    last takes it over and the one before is told `taken-over`; a client that stops driving gives
    the terminal back its size only while herdr-app keeps the layout and no other client drives it,
    else the size stays. Drive goes through the stream's own `drive` request (full role only), no
    route of its own.
  - Pane layout (`Caps.PaneArrange`, masked for a view-only client like `RenamePane`): while
    herdr-app keeps the layout (or the mode is not known) only split and close are
    offered and zoom, swap, resize and a pane's name answer `unsupported`. While Termote keeps its
    own (`ownLayout`, `server/mux_hc_layout_ops.go`) zoom, swap and resize edit `termote-layout`
    (`editOwnTab`: the tree's ratios move by 0.05 per 5 cells, never read back from a terminal's
    size; a step past the limit writes nothing; one that would leave a pane no cell of the
    nominal frame is refused, 409 `no_room`), a split runs the shell (refused first, 409 `no_room`,
    when the pane has fewer than two cells across) then inserts its leaf next
    to the pane (a lone tab first gets a fresh `herdr.tab`, its place kept, before its terminal is
    labelled), a close ends its tab's zoom, and tab and group moves reorder the document. Names
    (pane, tab, group) are `termote.*` labels written on every terminal they name, after a fresh
    `doc.get` of `termote-layout` finds its source still Termote (else 409 `layout_source_changed`); a new tab,
    task tab, group or split pane carries the names it joins in its `terminal.run` labels. The
    PWA's layout view of a full desktop client drives each pane to the cells of its box there;
    used again after another device took it over, it takes it back.
  - Scroll (`Caps.AltScroll`, `server/mux_hc_ops.go`): `/scroll` (write guard, `requireWriteRole`,
    `lines` within ±10000) types only SGR wheel reports, at most 50 per call (`wheelReports`), at the
    middle of the pane's own size, or Claude Code's Ctrl+End for a full scroll down when the
    terminal reports Claude; never the client's bytes. It goes through the pane's input attach, as
    keys do. The PWA calls it only while its xterm.js shows the alternate screen of a program that
    asked for mouse reports, so a plain shell never gets them at its prompt.
  - `herdr.seen` (`server/mux_hc_seen.go`): the stream's `visible` frame, from a full client
    only (a view stream drops it, and the stream ignores it for an observer), counts a viewer per
    terminal. The label is written only for an agent terminal with a local id, only to raise it
    (or when missing), once per turn; a viewer back within 10 s writes only a turn that ended
    meanwhile. A failed write is logged, never returned, and never holds the stream.
  - OpenCode without `--session` (`server/mux_hc_opencode.go`): an OpenCode TUI reports each session it
    works on, or waits in, as a 7501 record keyed by the session id (`records`, a `map<string, Status>`), only
    while that session works or waits. Only keys `isOpencodeSessionID` takes with `app` `opencode` are
    decoded (`hcOpencodeRecords`, at most 32, sorted); every other record and field is dropped. Any program
    printing in the terminal can report one, so an id is untrusted: it is taken only from a report (never from
    screen text, such as the `opencode -s ses_...` OpenCode prints on exit), and bound to the OpenCode TUI
    without `--session` a fresh walk finds under the terminal's program right after (`findOpencodeTUINow`,
    the argv rule of the Chat view; `hcOpencodeOwner`: a hash of its pid and start time); one reported while
    no such TUI runs is dropped, and is never taken by the next OpenCode. While the latest report names more
    than one session (`/new` during a turn) none is chosen; once it names one again, that one is. The chosen
    session stays after the turn's end and is kept in `termote.opencode` (`o1 <owner> <chosen|-> <id>...`,
    at most 32 ids and 1 KiB, the oldest dropped first), written only on a terminal with a space, so the Chat
    view survives a restart of Termote; the label is only a hint, read again with its owner and checked on
    every read. The Chat view gets the session only for the same TUI process, while the latest report names
    at most one, and only once the user's OpenCode service confirms it exists and runs in the pane's folder
    (`confirmOpencode`; both folders compared as long, clean paths, `sameLongPath`: Windows 8.3 short names
    on either side). The state is per terminal and creation (`created_ms`), dropped on `removed`, `lost`,
    `finished` and, for gone terminals, in a fresh snapshot; `restarted` drops it and removes the label. One
    write queue per terminal runs off the event loop (`opencodeLoop`); a failed write is logged, never
    returned, never holds the stream, and is tried again at the next change. OpenCode clears its status as it
    quits, before its process is gone: while its TUI is found with no status, the queue looks again a second
    later, at most `hcOpencodeQuitTries` times, so the label of a TUI gone is removed.
  - Errors: the core's text is logged only; clients get `codedError` codes (503 `unavailable`
    while the core does not answer).
- **herdr-core restore_screen** (`server/hc_restore_screen.go`, `server/small_file.go`; `GET|PUT
  /api/mux/hc/restore-screen`, Settings, `--mux hc` only): `GET` answers `{supported, readable, on, path}`,
  `supported` only where the core answering says hello with 0.1.23 or later and its `core.lock` is a regular
  file in the state directory of Termote's own environment (so the core reads the `config.toml` Termote would
  write; on Windows the core holds a lock on `core.lock`, which `os.Stat` still reads); a view-only client and
  any other backend get the zero value, not even the path (`~` for home). `GET` never creates or writes the file. `PUT {on}` (body at most 1 KiB):
  `requireWriteRole`, then only from a browser signed in with the password or a paired device (`canGrant`, here
  or where the bridge comes from), else 403 `hc_config_browser_only`; not on hc 409 `hc_config_unsupported`.
  It writes only the top-level `restore_screen` line of `$XDG_CONFIG_HOME/herdr-core/config.toml` (without
  it `~/.config/herdr-core/config.toml`, on Windows `%APPDATA%\herdr-core\config.toml`), a file every hc client
  of the user reads: a symlink is followed and stays (its target is written); a file that is not a regular one of at most 64 KiB or does not decode is 409 `hc_config_unreadable` and untouched; the
  value of an existing key line before the first table is replaced (its comment and line ending kept),
  else `restore_screen = true` goes first (`off` without the key writes nothing); the result must decode with
  `restore_screen` equal to the choice and every other key as before, else 409 `hc_config_changed` and nothing
  is written (a key in a multi-line string, or not a boolean). The write is `replaceIfUnchanged`: a temporary
  file with the old mode (0600 for a new file, its folder 0700) renamed over only when the file still holds
  the bytes read, else 409 `hc_config_changed`. A write logs `audit: hc_restore_screen on= by= via=`, never the
  file. The core reads the key at its next recovery (`TestWithRestoreScreen`, `TestHcRestoreScreenSetting`,
  `TestHcRestoreScreenRoute`).
- **herdr-core layout source** (`server/hc_layout_source.go`; `GET|PUT /api/mux/hc/layout-source`, Settings,
  `--mux hc` only): who keeps the layout, Termote or herdr-app, as the `source` of the core's `termote-layout`
  (herdr-core, above), shared by every client of the core. `GET` answers `{supported, source, readable,
  changeable}` from a fresh `doc.get`: `source` only as `termote` or `herdr-app` (a word Termote does not know
  is left out, never echoed), `readable` false for another schema, `changeable` the request's own `canGrant`
  (false without sign-in, `--no-auth`, and over the bridge unless a signed-in browser sent it); a view-only
  client and any other backend get the zero value. `PUT {source}` (body at most 1 KiB): `requireWriteRole`, a
  value other than `termote`/`herdr-app` 400, then only from a browser signed in with the password or a paired
  device (`canGrant`, here or where the bridge comes from), else 403 `hc_config_browser_only`; another backend
  501 `unsupported`. It writes only `source` (absent for Termote) into `termote-layout` over the version read
  (`writeDoc`), keeping its layout and `seeded`; another schema is not written over (409
  `own_layout_unknown`), a `source` Termote does not know is (the way out); the same source writes nothing.
  Only a write that went through (the `doc.set` callback, never a no-op) logs `audit: hc_layout_source source=
  by= via=`, and, set to Termote while never seeded, starts the one seeding (herdr-core, above). The state
  takes the write at once, so caps, snapshot and streams follow without a restart; other clients follow its
  `doc` event (`TestHcLayoutSourceRoute`, `TestHcLayoutSourceSwitchLive`).
- **Pane processes** (`server/mux_process.go`): the snapshot carries each pane's foreground
  process `{name, cwd}`; tmux tabs also carry every pane's in `processes` (on psmux the snapshot
  holds only the window's active pane). The name is the first word of what the OS reports (cut at
  whitespace, `=` or `:`, then after the last `/`; a process can set its own title), at most 32
  bytes, control and format characters (zero-width, bidi) removed; argv and the environment never
  leave the server. tmux: one `list-panes -a`, read by `#{n:}` byte lengths keyed by session id and
  window index (a path can hold `\n` or `:`; psmux numbers panes per session), with `-u` on
  tmux. On macOS tmux tells no folder once the first process of the pane's foreground job has ended
  (`git log | less`, and for a moment after each command): then, in the snapshot, `PaneDir`,
  `paneFolders` and a split, it is the folder the live processes of that job work in
  (`foregroundFolders`, `server/tmux_folder_darwin.go`, from the pane's pid, never a dead pane's),
  read from the system for at most 100 ms. Processes in different folders, or one of another user among
  them, tell none, and no other folder (the pane's first shell, the last one read) stands in for it. psmux expands no `#{n:}`: it gets `psmuxPaneFormat`, one pane a line,
  `<nonce>|#{session_id}|#{window_index}|#{pane_index}|#{pane_active}|#{pane_current_command}|#{pane_current_path}`,
  the nonce 16 hex digits from `crypto/rand`, new for each call (psmux copies text outside `#{}` as
  it is; hex holds no `%`, which would make psmux run strftime over the line). A line runs from the
  nonce to the next line break followed by the nonce, or to the end of the reply, so a line break in
  a path the pane announced (psmux percent-decodes OSC 7, `%0A` included) stays in that path and can
  never start a pane of its own: the pane could not know the nonce when it printed. A path holding a
  control character is dropped (the pane keeps its process name); a line not led by the nonce, of
  fewer than 6 fields or with a control character before the path stops the read, as a bad length
  does on tmux. Herdr: `pane.process_info`, decoding only pids and names (never `argv`, `argv0`,
  `cmdline`), through a 5 s cache read in the background by one refresher at a time, 4 calls at
  once within 1.5 s, never under `fetchMu` and never into the cached view; a snapshot never waits
  for it and serves the names already read (none on the first one), and a read for a pane that left
  the view is dropped; a name whose reads failed for 15 s, or any while an
  `invalid_request` turned the calls off for 5 minutes, is not served. The cwd comes from the
  view (`foreground_cwd`, else `cwd`), never from that read: a pane whose name is not known carries
  `{name: "", cwd}`, and a view-only client, whose copy drops the cwd, gets no process for it.
  herdr-core: the record's `foreground`, else the folder the terminal started in with an empty name (the
  core reads what runs in a new one a moment later; `hcPane`, `TestHcSnapshotFolderBeforeForeground`); a
  finished terminal carries none. macOS names are the kernel's short name. The
  snapshot is a same-site read (`crossSiteRejection`, `Sec-Fetch-Site: none` included). The PWA
  shows names in the sessions list and pane strip and adds "Running: …" to the close
  confirmations, each with its hidden characters as `⟨U+XXXX⟩` (`visibleUnsafe`), since a process
  names itself; the cwd is not shown
- **Host stats** (`server/system*.go`, `GET /api/mux/system`, the PWA's Host chip and sheet,
  `termote status`): `requireMethod(GET)`, `crossSiteRejection`, no parameters, no role check: a
  view-only device reads it by design, as it holds only load and capacity figures (CPU and memory
  shares, load averages, byte counts, battery state) and names no pane, person or path. One sampler
  (`systemSampler`, started by `runServer` and stopped, waiting for a sample in progress, before the
  CLI socket's cleanup: a macOS sample forks `ps`, whose child holds that socket until it execs) reads the host every 5 s and
  keeps 180 points of CPU and memory in memory; requests answer from it and never read the host,
  except one read before the first sample. A disk is labelled with a fixed word (`home`, `windows`),
  never its path. A failed reading is `null` and its error is logged once until it works again, never
  sent. The only commands run are `ps -A -o %cpu=` and `pmset -g batt` on macOS, by argv with a 2 s
  timeout and `LC_ALL=C`; their output is parsed into numbers and never returned or logged. In a
  container the battery is never read (its `/sys` is the VM's); its memory limit, and its CPU use against
  its CPU limit (`cpu.max`, `cpu.stat`), are read from its own cgroup files (`/sys/fs/cgroup`, fixed paths,
  numbers only). `termote status` asks the route the
  way it asks health (local socket, else TCP to a trusted listener) and prints only parsed numbers.
- **Pane text** (`GET /api/mux/panes/{id}/text?lines=N` → `{text, lines, truncated, more, cursor?}`,
  `server/mux_pane_text.go`, `caps.paneText`: tmux, never psmux, Herdr and Zellij): a same-site read
  (`crossSiteRejection`, `Sec-Fetch-Site: none` included, as the snapshot), `requireMethod(GET)`,
  then `requireWriteRole` (a view-only client gets 403 `view_only`: its role shows the screen,
  never the history; the PWA copies it from the xterm.js buffer). `lines` 1–5000, default 1000,
  else 400 `invalid_lines`, checked before the backend is called. tmux: `capture-pane -p -J -S
  -<lines> -t` the exact window target (no `-e`, so no escapes), a missing window → 400; psmux →
  501 `unsupported` (its targets never match exactly). Herdr: `pane.read` `{pane_id, source:
  recent_unwrapped, lines, format: text}` after `requirePane`, `invalid_request` (an older Herdr)
  → 501. Zellij: `dump-screen --pane-id terminal_<n> --full` after `requirePane`, wrapped rows
  joined, its last `lines` rows kept. `more` (history rows past `lines`: tmux `#{history_size}`, Herdr `pane.get`) offers Load
  more. The output is kept to its last 2 MiB while read (`tailBuffer`; Herdr's reply itself is
  bounded by `herdrMaxReply`), cut after a line break (`truncated`, then never `more`); control characters other than tab and line feed, CR and invalid UTF-8 are
  removed, trailing spaces and the blank rows at the bottom dropped; format characters (bidi,
  zero-width) stay, and the Select text sheet shows them as `⟨U+XXXX⟩` while copying the
  character itself. `Cache-Control: no-store`, `muxTimeout`, internal errors logged only. The
  history can hold secrets a program printed: the same a signed-in user saw on the stream. The Chat
  view's commands (`pwa/src/components/shell-chat.tsx`, a pane with no agent; off unless the PWA setting
  `shellChat` is on) add no route: the PWA types the command into that exact pane through the existing
  `POST /api/mux/panes/{id}/keys` (`writeGuard`, `requireWriteRole`, `maxKeysLen` 4096 bytes; tmux
  `send-keys -t %N`, refusing keys that start with `-`, which the PWA refuses first with its own message),
  never through the terminal stream, so another
  client changing tmux's focus does not move it; the PWA refuses a command or reply over 4096 bytes with
  its Enter, or whose JSON body would pass `maxJSONBody` (8192; `\`, `"` and control characters are
  escaped), before asking. `shellChatMode` (`pwa/src/utils/shell-chat.ts`) picks how: the strict mode below
  only on tmux, for a pane named by its own `%N` (`exactPane`): a tab id, which the snapshot falls back to when
  tmux gave no pane id, names the window's focused pane, so the read and the typing could reach different
  panes; no other backend gives the cursor (see **Pane cursor**). Herdr and herdr-core get the simple mode
  (the end of this entry); Zellij and psmux get neither: Zellij's keys go through a client of the session
  that another browser's stream can move to another pane, and psmux reads no pane text. Before
  typing a command it reads this route and types only when `cursor.atEnd` is true (a missing `cursor`, an
  older server or a failed read, refuses) and the pane's last line equals, exactly, a line the user
  confirmed empty in the PWA's dialog (`isKnownPrompt`, `rememberPrompt`: the last 20 per pane, in the
  tab's `sessionStorage` `termote-shell-prompts`, keyed by machine and pane). A line not known is shown to
  the user, never typed after, and is typed at only after they confirm it and a new read still shows that very
  line (`runShellCommand`'s `confirmed`: another line, even one confirmed before, is asked about again). The
  question ends unanswered, nothing typed, when another pane shows (or Chat unmounts), and an answer given after
  the device was cleared (`shellRunsGeneration` changed) is neither kept nor acted on. No
  text heuristic decides it: a prompt and a prompt with text typed after it (`ready:` and `ready: echo >`)
  look alike. Nothing clears the user's line for them (no Ctrl+U). The line can still change between the
  read and the typing (the server does not check it again); the command's output is read through this
  route too (a full client only, as both routes require). The read before a
  command, each typing and each read of a command's output are given up after 15 s (a typing so given up is
  unknown; a read so given up is asked again). A 4xx from the keys
  route is a refusal before anything was typed (the guards, the body, the pane's name, a backend that took
  none of it); a 5xx or no answer leaves it unknown (a backend that timed out may have
  queued the keys; on Herdr, which merges queued input into one batch, a batch that fails after part of it was sent, a batch over 128 KiB going in
  several calls, is `errHerdrInputPartial`, a 500, never the 404 of `pane_not_found`), and Chat then says to
  look at the terminal rather than to send again. One reply is sent
  at a time. A run keeps the prompt line it was typed at, the (up to 3) lines above it and, when that read
  held the pane's whole history (`wholeHistory`: not `more`, not `truncated`; it reads as many lines as the
  output's reads), the prompt's line number (`anchorOf`): its echo is looked for only on that line while the
  reads hold the whole history, else only where it is the one place the prompt could have been (a line
  starting with it under those lines: an earlier run's echo and the prompt still waiting below it make two,
  and none is taken), so an earlier run of the same command is never taken for it, and the run ends only
  when the snapshot shows the shell (both when the read is asked and when it answers), `cursor.atEnd` is true
  and the last line is that prompt, or one a `cd` changed with the same head (before its first space, `:`, `~`
  or `/`) and the same trailing prompt marks (`isPromptAgain`); a script, a `read` or a PS2 continuation keeps
  the pane's shell in the snapshot, so idle alone never ends a run, and the composer for the next command,
  which needs a confirmed line again, comes back only then. A run whose echo is gone (the screen cleared) is
  given up the same way only. The reply box and Ctrl+C are offered only while the latest read found the run
  still going (a read that fails or misses its echo turns them off). **Stop tracking** marks a run done and
  `stopped`, typing nothing; the next command still needs a confirmed line. A reply sent between a command's end and the next read still reaches the shell.
  Terminal is never saved as the start kind picked last (`termote-start-kind`): another pane's composer opens
  on an agent. The Terminal choice's draft is kept apart from the agents' (`termote-shell-drafts`, the tab's
  `sessionStorage`, keyed as the runs, removed on a sign-out that clears the device): a message written for an
  agent is never loaded as a command, and a command that ran clears its draft only at the revision it sent.
  Nothing is sent to an agent. The commands and their output stay in the tab's `sessionStorage`
  (`termote-shell-chat`, keyed by machine and pane) and are removed, with the confirmed lines, on a sign-out
  that clears the device; a
  command whose typing was still on its way then is not kept (a generation the clear changes), and a tab that missed the clear (discarded, then restored with its
  `sessionStorage`) drops on load every run and confirmed line older than the clear's time
  (`termote-signed-out`). The simple mode (Herdr and herdr-core, `pwa/src/components/shell-chat-simple.tsx`,
  the same `shellChat` setting) has no cursor to know a prompt by, so it types the command and its Enter
  through the same keys route into that pane's own id (a Herdr pane id, an hc local terminal id), as a
  keyboard would, whatever runs there: a program reading the terminal gets the line, which the composer says
  under its box. It refuses, before typing, a command with `\r` or `\n` in it, one over the keys limit, a read
  of this route that fails or takes over 15 s, and a pane whose last non-blank line is a password prompt
  (`secretPromptLine`, `pwa/src/utils/secret-prompt.ts`: a narrow list of whole-line prompts ending in `:`,
  `sudo`, `doas`, ssh, `su`/`passwd`, passphrases, PINs; a line with `?` or `[y/n]` is a question, not one).
  The check is best effort: a prompt that appears between the read and the typing, or one of another shape,
  still gets the line. It shows the pane's last 200 lines from this route, read every second only while the
  view shows and the page is visible, each read given up after 15 s or when the view goes; a failed read keeps
  what was shown. A command sent is kept as a run already done (`recordSentCommand`, no output, the same
  `termote-shell-chat` store, cleared by **Clear** and by a sign-out that clears the device, a typing still on
  its way then not kept); no prompt is confirmed or remembered, and there is no Ctrl+C button
- **Pane cursor** (the `cursor` `{col, row, atEnd}` of `GET /api/mux/panes/{id}/text`,
  `server/mux_pane_text.go` `paneCursorReader`, `server/mux_tmux.go` `ReadCursor`; tmux only, never psmux):
  read after the text, under the same route's guards, role and `muxTimeout`, by a backend that implements
  `paneCursorReader`; Herdr (0.9.5's `pane.read` has no terminal cursor, only copy mode's), herdr-core
  (`terminal.read` has none) and Zellij do not, and their reply has no `cursor`. tmux: one argv-only call,
  `display-message -p -t <%N or exact window target> '#{cursor_x} #{cursor_y} #{pane_in_mode}' ; capture-pane -p -t <same>`
  (`;` a separate argument, no shell, no `-e`, no `-J`), so tmux answers the cursor and the visible screen
  from the same moment; the target comes from `parseTmuxPaneID` (an invalid id is 400, a missing pane 404,
  logged only); the output is kept to 1 MiB (`maxCursorScreen`, past it no cursor; an answer without all three
  numbers, none). `atEnd` is true only when the pane is in no mode (`pane_in_mode` 0: in copy mode, keys go to
  the mode, never the shell), the cursor's row holds text, every row below it is blank, the row (cleaned as the text is) ends at or
  before the cursor's column, in cells as the terminal draws them (`cellWidth`: a wide or fullwidth letter
  two, a combining mark none, any other one), and the row is how the text's last line ends (text typed between the two reads makes them
  differ). A failed cursor read is logged and leaves `cursor` out: the text is still answered, and the PWA
  types nothing. Only cell numbers and a boolean are added: nothing the text does not already show
- **Pane layout** (`POST /api/mux/panes/{id}/split` `{direction, cwd?}` → `{ok, id}`, `zoom`
  `{mode}`, `swap` `{direction}`, `resize` `{direction, amount}` → `{ok}`;
  `server/mux_pane_layout.go`, `caps.paneLayout`: Herdr 0.9.3 or later and not on Windows, tmux
  (never psmux), Zellij 0.45.1 or later): auth, `hostGuard`, `writeGuard` (same-site JSON), 8 KB
  body, `requireWriteRole` first (a view-only client gets 403 `view_only`), then
  `requireMethod(POST)`, `muxTimeout`. Every argument is one of a few words, read before the
  backend is asked: `direction` `right|down` (split), `prev|next` (swap), `left|right|up|down`
  (resize), else 400 `invalid_direction`; `mode` `toggle|on|off`, else 400 `invalid_mode`;
  `amount` a whole number of cells 1–50 (1.5, 0, 51 or missing: 400 `invalid_amount`). A
  non-empty `cwd` goes through the groups' `resolveGroupCwd` (absolute or `~/…`, existing directory,
  symlinks resolved, the files deny list: 400 `invalid_cwd`/`not_found`, 409 `not_directory`, 403
  `not_allowed`, 503 `busy` when the directory does not answer in time); an empty one stays empty and the new pane starts in the pane's own directory
  (never the home a new group gets). It is no boundary: the shell can `cd` anywhere. A pane id
  that names no pane (or no longer does) is 404 `unknown_pane`, as on every `/api/mux/panes/{id}`
  route (an id of the wrong form is 400, and the stream keeps 400); a backend or version
  without the action, or an argument it cannot honour (Zellij's `cwd`), 501 `unsupported`; a swap
  past either end 409 `no_neighbor` (tmux, Herdr); a tmux window too small for another pane 409
  `no_room`; anything else is logged and answered 500. The snapshot's `tab.layout` (Herdr) carries
  numbers and pane ids only, sent to a view-only client like the rest of the snapshot. Herdr's
  layout view never drives a pane's size (no `drive`, no `control`), and picking a pane in it never
  calls `pane.focus` (herdr-core's while Termote keeps the layout drives each pane, in its entry). Hiding the layout view from a view-only device is UI behaviour; the
  invariant stays 2 streams per view device and a view stream dropping input
  without the backend's text. No lock of their own and no cap on the number of panes, as new
  tabs. A split never moves the focus; a zoom may, for every client (tmux, Herdr, Zellij), and
  the commands each backend runs are in its entry (tmux panes, Zellij sessions; Herdr
  `pane.split` with `focus:false`, `pane.zoom`, `pane.swap` with the neighbour in the strip's
  order and its `reason` mapped, `pane.resize` with `amount` cells as a share of the tab from
  `pane.layout`)
- **Pane names and Herdr metadata** (`PATCH /api/mux/panes/{id}` `{name}` → `{ok}`,
  `server/mux_pane_name.go`, `caps.renamePane`: tmux 3.0 or later (the server's version, never
  psmux), Herdr 0.9.3 or later, Zellij 0.45.1 or later; `Pane.Name`, `Pane.Meta`, `Group.Meta` in
  the snapshot): auth, `hostGuard`, `writeGuard` (same-site JSON), 8 KB body, `requireWriteRole`
  first (403 `view_only`), `muxTimeout`; `DELETE` on the same path still closes the pane, any
  other method is 405 with `Allow: PATCH, DELETE`. `validPaneName` runs before the backend is
  asked: `""` clears the name, else at most 64 bytes of valid UTF-8 with no control or format
  character (`unicode.IsControl` or `Cf`: C0, C1, bidi, zero-width), no leading `-` and no
  trailing `;`, else 400 `invalid_name`. A pane that names no pane is 404 `unknown_pane`; a
  backend or version without names 501, nothing run; anything else is logged and answered 500.
  Herdr: `pane.rename` `{pane_id, label}` after `requirePane` (`label: null` clears),
  `*_not_found` 404, `unknown_method` or an `invalid_request` naming `` `pane. `` 501. tmux: the
  pane is read as `tmuxPaneRef` (`resolveTmuxPane`; a tab id names the window's active pane),
  then `set-option -p -t %N @termote-name <name>` (`-u` to clear) as argv. Without `-F`,
  `set-option` stores the value verbatim, so the name does not go through `tmuxLiteral` (which
  would double its `#`): an exception to the rule for names in tmux formats, as nothing expands
  it. `select-pane -T` is not used: what runs in the pane overwrites its title. `no such pane` is
  404. The names are read back, with each pane's title, with one `tmux -u list-panes -a -F
  '#{pane_id}:#{n:@termote-name}:#{@termote-name}#{n:pane_title}:#{pane_title}'` per snapshot
  (only where names are offered), by the byte lengths `#{n:}` gives, never split into lines: any
  process on the server can set the option, and the program in a pane its title, to a value
  holding `:` or a newline, and a forged entry stays inside the name or title (a title equal to
  the host's name, tmux's own, is dropped);
  `-u` keeps the lengths right without a UTF-8 locale. A reply that cannot be read keeps the
  names before it; a failing one shows no names, never fails the snapshot. Zellij:
  `rename-pane --pane-id terminal_N -- <name>` or `undo-rename-pane --pane-id terminal_N`
  after `requirePane`; `list-panes -j` has no name field, so the server keeps the names it set
  in memory and shows one only while the pane's title still is that name (a program that sets a
  title read more than 2 s after the rename, a session rename or a restart of the server forgets
  it). Every name a backend reports (another process
  can set Herdr's label over its socket, or the tmux option) is `stripUnsafeRunes` and capped
  at 64 bytes (`cleanPaneName`), as is every pane title a backend reports (Herdr, hc, tmux and Zellij,
  whose `list-panes` title is the one a program in the pane set, `TestZellijPaneTitleCapped`). The
  PWA shows an agent pane's title only as text: the pane's label and the page's `document.title`. So is every tab and group name (tmux window and session, Herdr tab
  and workspace label, Zellij tab), which a pane's output can set through a terminal title, but
  not trimmed (`cleanLabel`). Metadata is read only, never written by Termote: Herdr's
  `panes[].tokens` and `workspaces[].tokens`, which any process that reaches Herdr's socket
  can report, go through `cleanMeta`: keys outside `^[A-Za-z0-9_-]{1,32}$` dropped, values
  `stripUnsafeRunes`, trimmed, cut to 64 runes, empty ones dropped, at most 8 per pane or
  workspace, in key order. `workspace.metadata_updated` is subscribed only from Herdr 0.9.3
  (an older one refuses the whole subscription for a type it does not know); a pane's
  metadata and rename come as `pane.updated`. A view-only client gets the names but no
  metadata (`viewSnapshot` returns a copy through `withoutMeta`, never changing the backend's
  cached snapshot) and `caps.renamePane` false. The PWA shows names and tokens as text only
  (`visibleUnsafe`, never markup or a link); a token is a chip with a dashed border, unlike
  Termote's own badges, titled "Reported by a Herdr plugin", three at most and `+N`. Existing
  limit, not addressed here: a token of several MB still makes `session.snapshot` exceed
  `herdrMaxReply` (16 MiB), which fails the read as before
- **Groups** (`POST /api/mux/groups` `{name, cwd}` → `{ok, id}`, `PATCH /api/mux/groups/{id}`
  `{name}`, `DELETE /api/mux/groups/{id}`; `server/mux_groups.go`, `caps.groups`): auth,
  `hostGuard`, `writeGuard` (same-site JSON), 8 KB body, `requireWriteRole` first (a view-only
  client gets 403 `view_only`), `muxTimeout`; creates, renames and closes run one at a time
  (one mutex), with no cap on the number of groups. Errors the handler or backend raises carry a
  `code` (`invalid_name`, `invalid_cwd`, `not_found`, `not_directory`, `not_allowed`, `busy`,
  `invalid_group_id`, 404 `unknown_group` also when the group vanishes between check and command,
  409 `exists`/`default_session`/`has_worktrees`, 501 `unsupported`), through the shared
  `codedError` (also the uploads' and `files/raw`'s); guard and JSON errors keep `{error}` without
  one. The name is 1–64 bytes, no control character, no trailing `;`; tmux also refuses `:` `.`
  `*` `?` `[` `\` (stored escaped) and a leading `=` or `-` in a new session's name. The `cwd` check is against
  mistakes, **not a security boundary** (the shell that opens can `cd` anywhere; signing in is
  the boundary): spaces and invisible format characters (Unicode Cf, such as the LRM marks a path
  copied from the Files header carries) are trimmed from both ends first (`trimCwdInput`, also what
  the recent groups record); then empty or `~` → the server user's home, `~/dir` (Windows also `~\dir`) → `dir` under it (`~user` is refused, no shell expands anything), otherwise absolute only, on Windows only `X:\…` (a UNC
  `\\host\share`, `\\?\` or `\\.\` would make the stat send the NTLM hash to that host),
  `EvalSymlinks` + `Stat` in a goroutine bounded by `muxTimeout` (a hung mount → 503 `busy`; a local symlink to a UNC path still reaches it, an accepted gap:
  only someone with the host can make one), and
  neither the path nor its resolved form under the files deny list (`files.deny`); the resolved
  path goes to the backend through argv/RPC, never a shell. tmux expands formats in
  `new-session -s`, `-c` and `rename-session`, running `#()` through `/bin/sh`: name and `cwd` go
  through `tmuxLiteral` (`#` doubled), and the new session's name and `session_path` are read back
  (anything else → `kill-session`, 500); psmux, unchecked, refuses `#` in both. A new session gets
  `terminalEnv()`, is checked to be free by exact name in `list-sessions`, and is addressed by its
  `$N` (`-P -F '#{session_id}'`); close and rename find it by exact id/name first. The default
  session cannot be renamed (409 `default_session`); closing it is allowed (the next snapshot
  makes it again, empty, and the PWA's confirmation says so). Herdr: `workspace.create`
  `{label, cwd, focus:false}`, `workspace.rename`, `workspace.close` without `close_group` (linked
  worktrees → 409 `has_worktrees`, closed in Herdr), `workspace_not_found` → 404 (Herdr answers a method it lacks with
  `invalid_request`, so an older Herdr gets a 500, not 501). A request that waited past
  `muxTimeout` for another group change gets 503 `busy`. hc: a new group takes the name sent only
  with Termote's own layout (the `termote.group` label, when `validHcName` takes it); with herdr-app as
  the layout source one sent is dropped (herdr-app names a space after its folder). It is a
  `terminal.run` with new space and tab labels, and it is recorded in the recent groups under its
  folder's name. Renaming writes, as the layout source says, the `termote.group` label (Termote's
  own layout, above) or the space's `name` into herdr-app's document (`doc.set`, above;
  `caps.renameGroup` only once that document is read, a space not in it → 404 `unknown_group`). A group created with a directory is
  recorded in the recent groups (below), after the mutex is released. Closing a group ends every process in it
- **Reordering** (`POST /api/mux/tabs/{id}/move` and `POST /api/mux/groups/{id}/move`, both
  `{index}` → `{ok, id}`; `server/mux_reorder.go`, `caps.reorderTabs`/`caps.reorderGroups`):
  `writeGuard` (same-site JSON), `requireWriteRole` first (a view-only
  client gets 403 `view_only`), `requireMethod(POST)`, the cap checked before the 8 KB body (501 `unsupported`, nothing
  sent). `index` is the final 0-based position (a tab among its group's tabs, a group among the
  movable ones), a JSON integer with `0 <= index < n`, else 400 `invalid_index` (also a list that
  changed under the move); the current place is 200 with nothing done. One slot for both routes
  (`reorderLockWait`, `muxTimeout`, then 503 `busy`); once held, the backend runs under
  `WithoutCancel` for `muxTimeout`. Malformed ids 400 `invalid_tab_id`/`invalid_group_id`,
  unknown 404 `unknown_tab`/`unknown_group`. Herdr (≥ 0.8.0 from `ping`, never on Windows until
  checked): the order is read after `invalidate()`; `tab.move` with `insert_index` (`index + 1`
  moving down; only the canonical `wN:tX` id, never Herdr's positional forms);
  `workspace.move_block` with the workspace plus every other one of its `repo_key` (as Herdr's
  drag sends it), before the movable workspace at `index`; a linked worktree → 409
  `linked_worktree`; `tab_not_found` → 404, `tab_move_failed`/`workspace_not_found` → 400
  `invalid_index`, `invalid_request` naming the method → 501, else 500 (Herdr's text logged,
  never returned). The snapshot keeps Herdr's tab order (`number` is a creation number); its group
  order lists a repository's linked worktrees after its checkout, so a move reads the view's order, never
  the snapshot's. hc (`caps.reorderTabs`/`reorderGroups` with Termote's own layout, which moves them
  in `termote-layout`, or with herdr-app as the layout source only once its document is
  read): the snapshot gives which tabs or spaces show and checks `index`; the move is made on the
  order of herdr-app's `tabs` or `spaces` as read for the write (`doc.set`, above), so a move
  herdr-app made meanwhile is kept: the shown ones in their new order in the places they held,
  the others (a tab without a terminal) left where they are. One placed by labels alone (not in
  the document; the snapshot lists those last) → 404 `unknown_tab`/`unknown_group`, and an
  `index` among them lands last among the document's. The id never changes. tmux
  (the server's version from `display-message -p '#{version}'`, ≥ 3.2 for `-b`, cached once
  parsed, a failed read retried after 30 s; psmux never, its `move-window` ignores `-s`):
  `list-windows -t <session>`, one `move-window -b|-a -s <exact> -t <exact window at index>`,
  `-d` only for a window that is not current, then the window found again by `@N` and checked
  like `tmuxWindow.matches`; the answer is its new id. The ids of the shifted run change:
  `Tab.key` (tmux `@N`, Herdr the id) lets every device follow them (`pwa/src/utils/pane-remap.ts`:
  drafts, attachments, file edits, the Files/Changes stores and the page's last agent statuses
  move; transcript, prompt and command caches of a shifted id are dropped; rename form and close
  dialog follow the key), and the push watcher
  keys statuses by the pane's `%N`. `DELETE /tabs/{id}?key=` and `PATCH /tabs/{id}` `{name,
  key}` act on `@N` only while it sits at the id's index, else 409 `changed` (Herdr and hc: key ≠
  id → 409); without a key, as before. `CloseTab` has a second caller, job finish, which passes the
  key its snapshot read. Herdr's `confirmation_required` for `tab.close` (the last tab of a workspace
  with `ui.confirm_close` on; its API takes no confirmation) is 409 `tab_confirm_required`, the user
  closing it in Herdr; the other replies map as before (`herdrInputError`: `pane_not_found` →
  `unknown_pane`, any other `*_not_found` → 400 with a text of Termote's own from a fixed table,
  "not found" for a code it does not know, never Herdr's code or text). hc renames a tab, as the
  layout source says, with the `termote.tab` label (Termote's own layout) or by writing its `name`
  into herdr-app's document (`doc.set`, above; `caps.renameTab` only once that document is read; a
  tab placed by its labels alone → 404 `unknown_tab`). Accepted gaps: deep links and saved selections to a shifted
  index open another tab; `send-keys` and the stream carry no key, so keys typed on another
  device within one poll of a move can reach the window that took the id
- **Worktrees** (`GET /api/mux/worktrees?groupId=` → `{repoName, worktrees, branches}`, each linked
  worktree with its newest setup run's state (`setup: {runId, state, ...}`, no output, Worktree
  setup below); a view-only client gets no worktree's `path` and no `setup`, as a snapshot sends it no
  pane's folder (`withoutMeta`), `POST /api/mux/worktrees` `{groupId, branch, base, label}` → `{ok, id, setup?}`, `POST
  /api/mux/worktrees/open` `{groupId, branch}` → `{ok, id, alreadyOpen}`, `DELETE
  /api/mux/worktrees/{id}` `{force, path, branch, closed?}` → `{ok, teardown?}`; `server/mux_worktrees.go`, two
  implementations behind `worktreeMux`, picked by `worktreeMuxFor`). `caps.worktrees`: Herdr ≥
  0.9.2 from the `ping` version, on every OS; tmux and psmux, Zellij and hc through Termote's own
  git (`gitWorktreeBackend`), on every OS they run on; any other backend 501 `unsupported`.
  Shared route rules: writes go through `writeGuard` (same-site JSON), `requireWriteRole` first (a
  view-only client gets 403 `view_only`), the 8 KB body; the GET through `crossSiteRejection` (so
  `Sec-Fetch-Site: none` too). Everything is checked before the slot: `branch` by
  `validBranchName` (git's `check-ref-format --branch` rules, 1–255 bytes, no leading `-`, not
  `HEAD` or `@`, and no Unicode control, format or space character, which git accepts and would
  let a name pose as another in the Remove confirmation), `base` empty (HEAD), `HEAD` or the same
  check (Herdr passes it to git positionally without `--`), a non-empty `label` by
  `validateTmuxTarget`. No path comes from the client. Creates, opens and removes take one slot (a
  one-slot channel, `worktreeSlot`, waited for at most `muxTimeout`, then 503 `busy`; `termote agents
  job finish` takes the same slot for its remove, see Finishing a job in agents.md); once held, the read deadline
  grows and the change runs under `WithoutCancel` for 60 s (open: `muxTimeout`), so a client
  leaving never cuts git short; past that 504 `unknown` (the change may still finish; the PWA
  treats its own 75 s abort the same). Create with a non-empty `base` first runs `git show-ref
  --verify refs/heads/<branch>` on the repository root the list names: an existing branch is
  checked out as it is, so that is 409 `branch_exists`. Every create (`createChecks`) then refuses
  with 409 `branch_clash` a name git would refuse as a folder of another local branch's or the other
  way round (`test` and `test/x`): `show-ref --verify` of each prefix and `for-each-ref --count=1
  refs/heads/<branch>/` (the name passed `validBranchName`, so it holds no pattern character), and
  Herdr's `worktree_create_failed` with git's `cannot lock ref ... exists; cannot create` maps to it
  too; a list or git failure there leaves the create to say what is wrong. The DELETE needs the first three fields (400
  `invalid_request`; only a JSON `true` forces) and lists again under the slot: unless the entry
  whose group is the id is linked with that path and branch → 409 `changed` (`not_linked` for the
  repo's own). A worktree holding the binary this server runs (`runningExe`, links resolved, in the
  confirmed path by `dirInTree`: a dev shim there ran `termote start`) is 409 `worktree_runs_termote`
  (`runsFromTree`), after that check and before the teardown: removed, the service could not start again.
  With the worktree setup on, the same check runs once before the slot too, and only a
  worktree that passes it gets its teardown (out of the slot, Worktree setup below); the check under
  the slot still decides the remove. Without `force`, once that check passes, the links the
  repository's setup made there (`heldSetupLinks`, the worktree's path as the list names it, never
  the body's alone) are unlinked through the worktree's `os.Root` (`dropSetupLinks`), only when the
  worktree is clean but for them (`worktreeDirtyExcept`); any other change keeps them, and the
  remove refuses as `dirty`. Codes: `unknown_group`, `not_found`, `not_git`, `linked_source`, `not_linked`, `worktree_folder_moved`, `worktree_runs_termote`,
  `ambiguous`, `create_failed`, `open_failed`, `dirty` (the PWA asks again, then sends `force`),
  `in_use` (409, git backend on Windows, below), `busy`, `unsupported`, else 500 `worktree_failed`; the backend's or git's message (git's stderr,
  with paths) is logged, never returned. The GET's `branches` come from the files routes'
  `gitRunner` (`for-each-ref --count=500`, heavy, no backoff, 160 KiB, the last line dropped when
  cut, names failing `validBranchName` dropped, `[]` when git refuses). A remove deletes ignored
  files too; the branch is kept.
  - _A worktree no workspace shows_ (the DELETE with `closed: true`, `server/worktree_closed.go`): the id is only a
    workspace of the repository and is never closed. The path and branch pick an entry of the backend's own list, which
    must be linked, on that branch, openable and shown by no workspace (`confirmedClosed`; `not_linked`, else
    `changed`, one opened since included), before the teardown and again under the slot, as is `notOccupied`: a pane or
    process of any workspace whose folder is in it is 409 `worktree_occupied`, `force` or not, since nothing here ends it (tmux: read afresh in one reply, `paneFolders`, never the
    folders the snapshot keeps after a failed read; a read that fails, or tells no folder for a live pane, removes nothing). The folder is resolved
    again (`repoInfo`: linked, that very work tree), `dirty` is checked without `force`, and git alone removes the
    path of its own list, on Herdr too (`removeUnopenedWorktree`: hooks and filters off, a locked one refused).
    `removable` in the list goes to a full client only. An older server ignores `closed` and refuses, since the id's own
    checkout is not the one named. Accepted gap: a program with no pane (an editor, a server started elsewhere) is not seen, but on Windows a
    file it holds is `in_use`.
  - _Repositories in ignored folders_ (`GET /api/mux/worktrees/{id}/nested-repos` → `{repos, total, cut}`,
    `server/worktree_nested_repos.go`): a git repository of its own in a folder git ignores goes with the
    worktree, any history stored in it too (a linked worktree's stays in its own repository), and git's status does not show it, so neither Termote's `dirty` check
    nor Herdr's (0.9.5 checked, with and without `force`) holds the remove back. The route is a same-site read
    (`crossSiteRejection`, `no-store`) for a full client only (`requireWriteRole`: it names folders). The client
    names the group, never a folder (with `?closed=<branch>`, checked by `validBranchName`, the one worktree on it that
    no workspace shows, `closedOnBranch`): the worktree is the linked one the backend lists for it, resolved again
    by `repoInfo` (`not_linked`, `changed`). Names only, from `ls-files --others --ignored` through `gitRunner`
    (filters off, 1 MiB, no backoff, so a slow list never fails the remove's own check), at most 20 with the
    `total`; git does not enter such a repository and Termote opens nothing in it. A failure is an error (out of
    time: 503 `busy`), and a list cut short, or one git gave with a warning (it skips a folder it cannot open and
    exits 0, `gitCall.warned`; the text is logged only), says `cut`, never an empty list. The 15 s cover the
    lookups before the list too: the caller gives up (`waitNestedRepos`), while a lookup shared with other callers
    goes on for them under git's own timeout. It warns, it does not
    guard: the DELETE neither needs it nor checks it, so an older PWA still removes, and one made after the
    dialog opened goes unnamed. The PWA keeps Remove disabled until the read ends, in both questions, and says
    it could not check on any failure, an older server's 404 included. Accepted gap: git lists a bare
    repository there as plain ignored files, so it is not named.
  - _Herdr_ (`server/mux_herdr.go`): on Windows Herdr ends the panes before git runs even without
    `force`, and reports `dirty` itself. Herdr codes map to the list above (`unsupported` also for
    `invalid_request` naming a `worktree.` method). Herdr never gets `trust_repository`
    or `close_group`, and a `cwd` or `path` only from `callWorktree`: when git cannot enter the folder Herdr keeps for the
    workspace (renamed since), list, create and open go again from the folder Herdr itself reports for the
    workspace's first pane, never one the client names, and not one `processCwd` would change. A create or open
    goes again only once a `worktree.list` by workspace fails the same way, so a hook's failure never makes a
    second one; a create first opens, by `path`, the main checkout Herdr's own list says the workspace shows
    (`relearnFolder`), so Herdr reads its folder again. A job's worktree is made only when the backend's list
    for the workspace holds the job's repository (`inJobRepo`, `server/job_dispatch.go`), else the start fails. In no repository: 409 `worktree_folder_moved`. The pane's folder is what its programs report, as in
    Herdr's own reading of a workspace's repository. Create and remove run git with the user's config (hooks, LFS
    filters), as typing the command would; with `force` (on Windows always) the panes end first.
    The snapshot's `worktree: {linked, branch?, parent?}` comes from `session.snapshot`'s
    membership (kept across a Herdr restart); the branch from a cache apart from the view
    (`herdr_worktree_branches.go`): served stale while one background `worktree.list` per
    repository refreshes it (10 s fresh, 1.5 s budget, 30 s kept after failures, 5 minutes off
    after `worktree_busy`/`invalid_request`), never filled by `peekSnapshot` (push watcher,
    `snapshot?peek=1`). The `worktree.*` event types are subscribed only when the gate holds (an
    older Herdr would refuse the subscription); an event or a change makes the branches stale.
    Closing a workspace with worktrees stays 409 `has_worktrees`.
  - _git, for tmux/psmux, Zellij and hc_ (`server/git_worktrees.go`, `server/git_worktree_mux.go`): a
    group's repository is the one its first pane (first tab) works in, resolved through the files
    routes' `rootResolver`; on Windows a folder off a drive letter outside a Place is never looked up
    (409 `not_git`), as the psmux paragraph below says. A new checkout's path is built by the server only:
    `<base>/<main checkout's base name>/<branchSlug(branch)>`, base fixed per backend
    (`worktreeBase`: hc `~/.herdr/worktrees`, tmux and Zellij `~/.termote/worktrees`, in the
    container under `/workspace`; `termote uninstall`, `--purge` included, never removes the base,
    the user's code, and only prints `~/.termote/worktrees`); refused (`create_failed`) when the repository name is not one
    clean path element, the target exists, or it (as given, or resolved for the part that exists)
    is under a files deny dir (on Windows a junction on the way is resolved too, `resolveLinkedDir`
    through an open handle: `filepath.EvalSymlinks` leaves one as it is), when a folder between the
    trust root and it is a symlink, a junction or not a plain directory (`checkWorktreeTarget`; the
    trust root is `/workspace` in the container, where the base is inside a repository the user did
    not write and one committed as a link would send the checkout to its target, and natively the
    base itself, which may be the user's own link), or when it leads into the repository's git
    directory or common dir (a checkout among its config and hooks); the folder made for the
    repository is the user's only (`makeWorktreeParent`: mode 0700, on Windows a protected
    owner-only DACL its checkouts inherit, `D:P(A;OICI;FA;;;<user SID>)`, since traverse checking
    is off there; no ACE for SYSTEM or Administrators; a folder whose ACL could not be set is
    removed again, never reused); the slug refuses, on Windows, one ending in `.` or naming a
    device (`deviceName`), and everywhere a name left empty, dots only or a git directory's name
    (`invalid_name`). On tmux and Zellij the new group's name (the label, else the slug) is checked
    with the backend's own name rule before `git worktree add` (`invalid_name`); hc ignores the label.
    The group opens through `resolveGroupCwd` with the same deny list. A create or open from a
    linked worktree is 409 `linked_source`. git runs only through the files routes' `gitRunner`
    (hooks, fsmonitor off; `GIT_*`/`TERMOTE_*` stripped; `safe.directory` from the resolver):
    `worktree list --porcelain -z` (newline form on a git without `-z`; output capped, a cut list
    is an error; an entry whose `.git` does not lead back to the repository is dropped, and on
    Windows one off a drive letter, so a UNC path is never resolved, as `validCwdForm`),
    `worktree add --no-checkout [-b]`, then `reset --hard --no-recurse-submodules` run in the new
    worktree, and `worktree remove --force` (`write`, `--` before the path, filters off, so Git LFS
    gives pointer files). The checkout runs in the worktree, never inside `worktree add`, and the
    remove always takes one `--force` (after the dirty check below, which also counts a submodule),
    so git never checks out or runs `status` in a child process: `gitRunner` lists the filters to
    turn off from the config read in its own root, and a filter the repository declares for its
    worktrees only (an `includeIf` on `gitdir:worktrees/`, a `config.worktree`) is listed only in
    the worktree. A failed checkout removes the new worktree again. `ls-files --stage -z` (the index only;
    a gitlink or a list cut at 16 MiB is `dirty`, as is an initialized submodule, `gitDir/modules`),
    then `status --porcelain -z --untracked-files=normal --ignore-submodules=all` (filters off, and
    never entering a submodule, whose own config can define filters `gitRunner` does not know of;
    any output or a cut one is `dirty`; on Windows, unless the user's or the repository's config
    sets `core.autocrlf`, status runs with `-c core.autocrlf=true`, as Git for Windows' system config,
    which `gitRunner` never reads, checked the worktree out (Herdr's or the user's own `git worktree
    add`): only a change of line endings reads as none, `windowsCheckoutEOL`), `show-ref
    --verify`, `symbolic-ref -q --short HEAD`, and `rev-parse --show-toplevel --absolute-git-dir`
    (the resolver). Remove re-derives the path from git's own list for the group's work tree,
    never from the body; the main checkout is `not_linked`; without `force` a dirty one is 409
    `dirty` and nothing changes (the check is Termote's own, since git's is skipped by `--force`); a
    locked one is refused (500) before anything closes, and one `--force` still refuses a lock. Every group
    whose first pane works in that worktree (the remove may name any of them) is closed, its
    processes ended, before `git worktree remove`, so nothing runs in a deleted folder; a remove
    git refuses after that leaves the checkout and the groups closed. On Windows (psmux, hc) git
    deletes file by file and stops at the first one a process holds, the `.git` file usually gone
    by then, which leaves a checkout git no longer removes: so after the close Termote waits up to
    10 s for the folder to be free (`waitWorktreeFree`: renaming it to a random sibling and back,
    which Windows refuses while a file in it is open or a process works there; the move back is
    retried for 30 s, past a scanner's look, and failing that the log names where the whole
    checkout was left), and answers 409 `in_use` with nothing deleted when it does not get free,
    with or without `force` (a permission error on the rename reads the same as a held file, and so
    does a request cancelled during the wait). The
    `dirty` check still runs before anything closes. Accepted gap: a program (a scanner, an
    editor) opening a file between the probe and git's delete still makes git stop halfway. The route's branch list and
    existing-branch check pass the resolver's `safe.directory` too. On tmux and Zellij a group name taken already is
    `open_failed` with the checkout kept. `RemoveWorktree` has a second caller, job finish, always
    without `force`; once a finish's remove failed after its workspace closed, a finish again removes
    the checkout with git alone (`removeUnopenedWorktree`: only a worktree git lists as linked and
    unlocked at the ledger's folder, made by the job, clean and pushed or merged), opening nothing.
    Nesting (`server/git_worktree_nest.go`): the snapshot
    route nests by a cache only; lookups run in the background (at most 4 at once, `muxTimeout`
    each, 10 s fresh, 30 s after a failure, 512 folders, cleared after every worktree change),
    started only by a full client's non-peek read; a view-only or peek read uses what is cached.
    A repository's key (its shared git dir) ignores case on Windows and macOS, as `underDir` does.
    hc's `MoveGroup` reads the same nested view: a linked worktree alone is 409
    `linked_worktree`. Closing a repository's group with linked worktrees open is not refused.
- **Worktree setup** (`server/worktree_setup_*.go`, `server/cli_worktree_setup.go`; `GET|PUT|DELETE
  /api/mux/worktree-setup`, `GET /api/mux/worktree-setup/suggest`, `POST
  /api/mux/worktree-setup/rerun`, `GET /api/mux/worktree-setup/runs/{runId}[/log]`, `GET|POST|DELETE
  /api/mux/worktree-setup/proposal`, `POST /api/mux/worktree-setup/proposal/apply`; `caps.worktreeSetup`
  for a full client on a backend with worktrees). Files copied from the main checkout into a
  worktree Termote makes, symlinks made there, setup commands run after the create, teardown
  commands run before Termote removes it, and check commands run in a job's worktree once its agent says
  it is done (only for a job whose approved run asks for it, and once it has a slot, or without one where the
  gate's state directory cannot be used, Checks in agents.md).
  - _No path from a client_: every route names a repository by `groupId` only, the run by its 16-hex
    `runId`; the key is the real path (`EvalSymlinks`, `worktreeSetupKey`, compared without case on
    Windows and macOS) of the entry `Linked == false` in `ListWorktrees(groupId)`, else the list's
    `RepoRoot` (`repoFor`; none, or gone, is 409 `not_git`), so a group of the main checkout and of
    any of its worktrees name the same setup on both implementations. The rerun's `path` and `branch`
    are only compared with a linked entry the server lists for that group. `termote worktree-setup
    show|propose` finds the workspace on the CLI side (`--workspace`, `selfPaneID`, then the folder it
    runs in compared with the folders of the snapshot's first panes, `worktreeSetupGroup`) and never
    sends a folder.
  - _Store_ (`worktree_setup_store.go`): `<stateDir>/worktree-setup/worktree-setup.json` (0600, folder
    0700, `v`, `worktree-setup.lock`, `updated` compared on every write, a newer version's file read
    only, 409 `newer_format`), never a file in the repository. At most 200 repositories, 100 copies, 20
    symlinks, 20 commands per block, 4096 bytes per command, 1024 per path; timeouts in minutes, setup
    1–60 (default 10), teardown 1–30 (default 5), check 1–60 (default 20). A file holding a check is `v: 2`
    (`worktreeSetupFormatCheck`), which an older Termote only reads, so it never drops the check; without one it
    stays `v: 1`. A save or a proposal that names no `check` keeps the one there (`keepCheck`), since a page or a
    CLI older than this server does not know it. `validateWorktreeSetup`: a path is relative with `/`,
    no empty, `.` or `..` part, no `.git` part in any case, no `\` or `:`, no control or hidden
    character, listed once, a symlink not inside or around another item; a command is valid UTF-8, one
    line, without a control or hidden character (`hiddenRune`), any space but the plain one, or more
    than 8 spaces in a row (`maxSetupSpaces`; a long run would push the rest of a command far from its
    start). Where the PWA shows a setup to be approved (`SetupDiffTable`: a proposal, of this server or
    a machine, and a save refused with a conflict), each command is whole: it wraps within the view,
    nothing is cut or left to a sideways scroll, on any screen width, a hidden character is `⟨U+XXXX⟩`
    (`visibleUnsafe`), and a rule and the mark's own column tell one command from the next. Every read
    checks a saved entry again: one that fails (the file edited by hand) counts as none, logged by
    repository name only.
  - _Who changes it_: `PUT`/`DELETE` (64 KiB body), the proposal's `apply` and dismiss, and the rerun
    go through `writeGuard`, `requireWriteRole`, then `canGrant` (403 `worktree_setup_pwa_only`: never
    the local socket, Basic auth or a server without sign-in). Over the machine bridge `canGrant` takes
    a full role from a browser signed in on the other Termote (`X-Termote-Origin-Auth` `password` or
    `device`, `signedInBrowserOrigin`), never its CLI (`socket`), Basic auth, a server without sign-in
    there (`none`) or an older Termote that names no origin; the Machine proxy forwards the setup, the
    suggestions, the rerun, the runs and the proposal. Its client could already type the
    commands in a terminal of that machine, so the setup gives it nothing new. A stale `updated`
    is 409 `worktree_setup_conflict` with the entry as it is now. The GET, the suggestions, a run's
    state and its log need a full client (view-only 403 `view_only`), same-site (`crossSiteRejection`),
    `Cache-Control: no-store`; the local socket reads them (show, and agents start waiting). The GET
    answers the server's `PATH` (what commands run with) and `canGrant`. Audit lines
    (`worktree_setup_changed`, `worktree_setup_rerun`, `worktree_setup_proposed`,
    `worktree_setup_proposal_dismissed`) name the repository, the fields changed and who, never a
    command or a copied path.
  - _Suggestions_: `ls-files -z --others --ignored --exclude-standard --directory` through the files
    routes' `gitRunner` in the main checkout (`safe.directory` from the list, 256 KiB, a cut last name
    dropped), names only: no folder entry, none that fails the path check, at most 200, nothing read.
  - _Proposal_ (`worktree_setup_proposal.go`, shaped on Settings proposals in pwa.md but applied by
    the server): the POST is the local socket's only (`isLocalSocket` first, 403 `cli_only` for TCP
    and the bridge whoever signed in), checked by `validateWorktreeSetup`; one proposal for the whole
    server in memory, a new one replaces the old (any repository), 15 minutes on the wall clock; the
    push is `{"kind":"worktree-setup"}` (no id, no content, at most once in 5 minutes); the snapshot
    carries `{id, expiresAt}` to a full client, the bridge's too (an older machine sends none). Over the
    bridge the GET answers a full client, which can open a terminal there anyway, and `apply` and the
    dismissal take `canGrant` only, as the setup does: never the other Termote's CLI, Basic auth, a
    server without sign-in there or a second bridge (`TestWorktreeSetupProposalOverTheBridge`,
    `TestMachineWorktreeSetupProposal`). Accepted gap: an agent on a machine, or the machine itself,
    can show a proposal to the user of another Termote; the bar and the dialog name the machine, the
    dialog shows every command whole, and what is applied runs on that machine only. The GET answers the proposal
    beside the current entry (`stale` when it changed since); `apply` saves it only while the entry's
    `updated` is still the one the proposal was made against (409 `worktree_setup_conflict`), and a
    replaced or expired id is 409 `proposal_gone`. A proposal that changes the check is applied only when the
    page says it showed it (`shown: ["check"]`, else 409 `client_too_old`, `checkChanged`,
    `TestProposalApplyNeedsTheCheckShown`): a page older than this server, another Termote's say, would have
    the user approve a command it does not show.
  - _Copies and symlinks_ (`worktree_setup_copy.go`): both checkouts open as `os.Root`; the path check
    runs again; every part on the way is `Lstat`ed in the source (no symlink, folders only) and the
    file is regular and at most 8 MiB (`maxEnvCompare`, so job finish still sees it as the main
    checkout's, job_finish_env.go); in the worktree no part on the way may be a symlink or a file,
    folders are made 0700 through the root, the file is created with `O_EXCL` and the source's mode,
    and a source that changes size while read is removed again. Nothing is overwritten (`exists` is no
    warning: the Herdr plugin may have copied first); a refused item counts as a warning of the run and
    the commands still run. The log names each item and what happened, never a content. A symlink's
    target is `<main>/<item>` resolved and inside the main checkout (`underDir`); on Windows a folder
    gets a junction (`setJunction`, which opens the folder by path, so every folder above it must
    resolve to the worktree's own first; checked with `isJunction`), a file symlink Windows refuses
    is reported, never copied instead. Job finish and the remove without `force` leave such a
    link out of their dirty check and unlink it before the remove only while it still leads to that
    item (Finishing a job in agents.md, Worktrees above). The form names a linked `node_modules` while a setup command installs packages
    (`linksWrittenBySetup`, `pnpm|npm|bun install|i|ci|add`, `yarn`): a hint only, nothing refused.
  - _Commands_ (`worktree_setup_run.go`, `worktree_setup_proc_*.go`): `/bin/sh -c` or Windows
    PowerShell by its absolute path in the system dir (`GetSystemDirectory`, never PATH or the
    worktree) with `-NoProfile -NonInteractive -Command`; the folder is the worktree, stdin
    `os.DevNull`; the environment is `terminalEnv()` without any `TERMOTE_*` or `GIT_*` (any case)
    and with `WORKTREE_BRANCH`, `WORKTREE_PATH`, `WORKTREE_NAME`, `WORKTREE_SLUG`, `REPO_PATH`,
    `REPO_NAME`, `WORKTREE_PORT` (10000 + FNV-1a of the branch mod 10000); Termote puts nothing into a
    command's text. One after another, the first failure ends the block; one timeout for the block,
    past which, or on a stop, the command's process group gets SIGTERM, then SIGKILL after 5 s
    (Windows: a kill-on-close Job Object, terminated); what a command leaves running is ended the same
    way when it exits. No variable turns any of this off.
  - _Runs_ (`worktree_setup_registry.go`): one run at a time per worktree (409 `setup_running`), kept
    as `<runId>.json` beside its log so a restart shows it (`interrupted` when it was running);
    `serve` stops every run as it ends (`stopAll`). Only the copies and symlinks run in
    `worktreeSlot` (the create's, or the rerun's own take); the commands run after it is released. A check
    is a run of its own kind (`startCheck`): it copies and links nothing, is never the worktree's setup
    (`setupRunChanged`), counts for the one-at-a-time rule, and starts only with the digest of the commands the
    user approved (`checkSum`, `check_missing` when they changed or are gone, never a pass). No route starts one.
  - _Output_: only in `<stateDir>/worktree-setup/logs/<runId>.log` (0600, `O_EXCL`, the first and last
    512 KiB of at most 1 MiB kept, 50 runs or 7 days kept), headed by the branch, the worktree, the
    server's `PATH` and the Herdr plugin note; never the server log, an audit line, the job ledger or
    an error answer. The log route opens it through an `os.Root` on the logs folder and answers
    `text/plain; charset=utf-8`, `nosniff`, `no-store`. The job ledger keeps a run's state only
    (`jobTree.setup`, `job.teardown`, `setupRunRef`), which every role reads.
  - _Rerun_: `canGrant` only; the group's list must hold a linked worktree with that path (404
    `not_found`) and branch (409 `changed`); 409 `setup_running` while a run goes on, 409
    `worktree_setup_none` without copies or setup commands. Copies only add what is missing. No route
    reruns a teardown, and none runs a setup over the CLI or the socket.
  - _Teardown_: in the remove route (after the check before the slot) and in job finish (after its
    first checks, before the pane's lock and the slot, `finishTeardown`): a setup or check still running in the
    worktree stops first (10 s), another remove's teardown going on there is waited for rather than
    cut short, then the teardown runs there and is waited for, at most its timeout
    (the read deadline grows by it; `agents job finish` waits longer). Its failure or timeout never
    keeps the worktree; its state is the remove's `teardown` and the job's `teardown`. Holding the
    slot, both stop again a setup a rerun started since (`stopSetup`), so none runs on in a removed
    folder. A remove refused
    after it (`dirty`) runs it again next time. Never in a worktree an older build made for a pull request
    review (under `~/.termote/pr-worktrees`, `inLegacyPRTrees`; PR triggers in agents.md): it holds the
    author's code.
  - _Herdr plugin_ (`worktree_setup_herdr.go`, Herdr only): `herdr plugin list --json --plugin
    lamngockhuong.worktree-setup` through `herdrResolveBin`, argv only, the server's socket
    (`herdrServerEnv`), `muxTimeout`, 64 KiB, remembered 60 s; an answer it cannot read counts as off,
    logged once. `.herdr-worktree.toml` at the main checkout is only `Lstat`ed through a root, never
    read. Termote warns (form, log head) and never changes the plugin.
  - _Accepted_: the commands run the branch's code with the user's rights (no sandbox); an agent of the
    same OS user can edit `worktree-setup.json` directly (the routes and the CLI add no way to); a
    secret file copied in is readable by every agent working in that worktree.
- **Base fetch** (`server/base_fetch.go`, `baseFetcher`; only the dispatcher's start of a job a pull request
  trigger made with a worktree, PR triggers in agents.md): the one place Termote's git reaches the network.
  `gitRunner` stays closed to it; the fetcher is a runner of its own on top of it (hooks, filters and fsmonitor
  off, `GIT_*` stripped, `GIT_CONFIG_NOSYSTEM`), with a 3-minute timeout and one fetch at a time.
  - **https and gh's credential only.** `GIT_ALLOW_PROTOCOL=https` and `protocol.https.allow=always`; the URL is
    built from the repository gh read (`https://<host>/<owner>/<name>.git`), never a remote's URL of the
    checkout. `credential.helper` is reset and set to `!'<gh>' auth git-credential` (gh's path refused when it
    holds a quote or a newline), `credential.interactive=false`, `core.askPass` empty, `SSH_ASKPASS` and gh's
    own variables dropped, `GH_PROMPT_DISABLED=1`, `GCM_INTERACTIVE=never`, `http.followRedirects=false`,
    `http.<url>.sslVerify=true`, `gc.auto=0`, `maintenance.auto=false`, no submodule.
  - **The checkout's own config cannot steer it.** A repository whose own config (local and worktree scopes,
    with their includes; the user's global and system config are theirs) sets any `http.*` key, or a key of a
    remote named by a URL (`remote.<url>.proxy`), is refused (409 `base_fetch_config`,
    `repoHTTPConfigRefused`), and so is one whose list of `http.*` and `remote.*` keys (every scope's, the user's too) is longer than the
    1 MiB that is read, and one whose `url.*.insteadOf` rewrites the URL (`ls-remote --get-url`
    must give it back unchanged).
  - **Only the trigger's base.** `fetch --no-tags --no-recurse-submodules --no-write-fetch-head -- <url>
    +refs/heads/<base>:refs/remotes/<remote>/<base>`, the base the user approved in the trigger (a valid
    branch name) and `<remote>` the remote the server reads the repository's GitHub repository from
    (`upstream`, then `origin`, then the only one; a valid remote name), in the main checkout only (never a
    linked worktree) and only while that remote still names the GitHub repository the job was approved for;
    nothing is checked out by the fetch; a remote name long enough to make `refs/remotes/<remote>/<base>` an
    invalid branch name is refused before any fetch (a trigger's base keeps room for `upstream`). The worktree
    is then made from `refs/remotes/<remote>/<base>`, its
    branch left with no upstream (PR triggers in agents.md). gh's
    text and git's never reach a client (`base_fetch_failed`).
- **tmux sessions**: every session on the tmux server is a group, the user's own ones made
  outside Termote included, so anyone signed in sees, switches to and types into them (as Herdr
  exposes every workspace; accepted). `TMUX_SESSION` (default `main`; no `:`, `.`, leading `=`
  or `$`) keeps group id = its name and bare tab ids (`0`), so links, saved selections and E2E
  keep working; any other session is tmux's own session id: group `$3`, tab `$3:1`, which
  a rename keeps and a tmux server restart changes. A window name is never an id. A window
  index shifts with a move or `renumber-windows`, so each tab also carries `Tab.key`, tmux's
  window id `@N` (read in `tmuxListFormat` before the names; psmux keys a tab by its id until
  its window ids are checked to be unique on the server). `tmuxListFormat` also reads
  `#{automatic-rename}`, before the names, into `Tab.autoNamed` (snapshot `autoNamed`): 1 while
  tmux still names the window itself, never true on psmux (it reports the option on for named
  windows too). Herdr sets it for a label that is empty or the tab's position, herdr-core for a tab
  without a name in its document, Zellij for `Tab #<n>`. It is display only: the PWA may show a
  pane's agent title (`pwa/src/utils/tab-auto-name.ts`, plain text through `visibleUnsafe`) in
  place of the name, and never targets, renames or matches a tab by it.
  Every command
  targets exactly: `$N:=i`, or `=<TMUX_SESSION>:=i` (each `=` turns off tmux's prefix and
  pattern matching, so `ma` never reaches `main` nor a missing index 9 a window named `9x`), and
  `new-window -t <session>:`, with `-c #{session_path}` (a fixed format tmux expands once, no client value in it,
  so a new tab opens in the session's start folder as an attached client's would, not in Termote's own; not on
  psmux); psmux (Windows, `tmuxIsPsmux`) has no `=` before an index and
  never matches a window name, so it gets `$N:i`/`=<TMUX_SESSION>:i`, `SelectTab` checks the
  window with `display-message` first (psmux's `select-window` exits 0 on a missing one), and
  the agent routes read and type into that window (`$N:i` from psmux's reply, so one window has
  one pane lock) instead of `%N` (psmux numbers panes per session, `-t %1` reaches the most
  recent one); the default session's existence is checked by exact
  name in the `list-windows -a` reply, and `ensureSession` uses `has-session -t =<name>`.
  `display-message` (agent routes, Files) asks for `#{session_id}`/`#{session_name}` with the
  window index and refuses a reply that is not the window asked for: tmux answers a missing
  target with another window or nothing. A stream runs `attach -E -t <$N|=name>`; the macOS
  reaper matches exactly that, plus `attach -t <TMUX_SESSION>` left by older releases, never a
  user's own `tmux attach`
- **tmux panes** (`server/mux_tmux.go`, `tmuxPaneRef`): every pane of a window is a pane, its
  id tmux's own `%N`, unique on the server and kept through a kill, swap or window move, so an
  old id reaches no other pane; psmux keeps one pane per window with the tab's id (its pane ids
  are per session). Every pane route and the stream also take a bare tab id (`0`, `$3:2`) for
  the window's active pane (`parseTmuxPaneID`; the stream, task runs and the overview through
  `findSnapshotPane`, only where tabs are selected on the server), so links, notifications and
  older clients keep working; the tab routes (`parseTmuxID`) never take `%N`. The panes come
  from one `list-panes -a` per snapshot, never cached (fields that cannot hold a `:`); a window
  with a line that cannot be read, or an index or id listed twice, keeps its active pane only,
  as every window does when the command fails (logged once a minute). Commands target `%N`
  exactly, and a reply naming another pane (tmux answers a missing `%N` with nothing, exit 0)
  or `can't find pane` is 404 `unknown_pane`. Picking a pane is `POST /tabs/{id}/select` with
  its `%N` (`select-window -t %N`, then `select-pane -t %N`): a write (`requireWriteRole`) that
  moves the focus every client of the session shares, so the PWA's pane strip only shows the
  panes to a view-only device, and the pane it shows follows that focus; opening a given pane
  (Overview, a task, a link) selects its `%N` the same way, refused as `view-only` to such a
  device. `DELETE /panes/{id}`
  reads the pane's `%N` and `#{window_panes}` with `display-message`, checks the reply, then
  runs `kill-pane -t %N`; a window's last pane is 409 `last_pane` (closing the tab is
  `CloseTab`); psmux 501. Accepted gap: a pane closed elsewhere between that check and the kill
  makes it close the window's last pane, which closes the window too. The layout actions
  (`layoutPane`, never on psmux: 501) read the pane the same way first, then target its `%N`
  only, argv through `tmuxCmd`: `split-window -d -h|-v -t %N -c <dir> -P -F '#{pane_id}'` (`-d`
  keeps the focus; without a cwd `<dir>` is, on macOS, the folder of the pane's foreground job when
  `foregroundFolders` tells it, through `tmuxLiteral`, else the format `#{pane_current_path}`, which tmux
  expands; with one, the checked directory through `tmuxLiteral`, so tmux expands nothing in it; the
  reply must be a `%N`); `resize-pane -Z -t %N` once or twice from the reply's
  `#{window_zoomed_flag}` and `#{pane_active}` (zooming focuses the pane, for every client);
  `list-panes -t %N` for the order and the focused pane, `swap-pane -d -s %N -t <neighbour>`
  with the neighbour found there (tmux's own `-U`/`-D` wrap around: past either end is 409
  `no_neighbor`, nothing run), then `select-pane` back to the pane that had the focus;
  `resize-pane -t %N -L|-R|-U|-D <1..50>`. `can't find pane` from any of them is 404
  `unknown_pane`
- **Recent groups** (`GET /api/mux/recent-groups` → `{groups:[{id,name,cwd}], readOnly}`,
  `DELETE /api/mux/recent-groups/{id}`; `server/recent_group_store.go`,
  `server/recent_group_routes.go`, `caps.recentGroups`; PWA `group-dialog.tsx`): the groups created
  last with a directory, which the New group dialog fills in on a tap (the user still presses
  Create). Only the server writes the list: `POST /api/mux/groups` records `{name, cwd, real}`
  after the group was made and after it released the group mutex (the file lock never holds up
  another group change, and a panic in the backend still releases it); an empty `cwd` (home), a
  refused create, or an entry the reply would hide (below) records nothing, and a failed write is
  only logged. No route takes a path. `cwd` is the directory as typed (`filepath.Clean`),
  shown and filled in; `real` is it resolved by the create's own check, used to merge two
  spellings of one directory (`EqualFold` on Windows) and never sent to a client. One file
  `<stateDir>/recent-groups/recent-groups.json`, at most 20 entries, newest first (dir 0700
  through `checkPrivateDir`, file 0600 through `writeStateFile`, a symlinked file or dir refused,
  stale `.recent-groups-*.part` removed; `recent-groups.lock` around every write, 2 s then logged
  `busy`; a read never waits for it, its prune only takes a free lock). Unlike the templates these are suggestions: a file that
  cannot be read (corrupt JSON, no `v`, larger than 1 MiB) is renamed
  `recent-groups.json.bad-<unix ns>` under the lock and the list starts again, never written
  over; `v` is read first, and a `v` above 1 is read only (also when its list does not decode) (`record` and the prune skip it silently, `DELETE` 409
  `newer_format`, `readOnly` hides the remove buttons). An entry whose id is not 16 hex digits,
  whose name fails `validateTmuxTarget` or whose `cwd`/`real` fails `validCwdForm` is left out of
  the reply (kept in the file), so a hand-edited file shows no control character. Both routes are
  a full client's only (`requireWriteRole` first, before the method, 403 `view_only`; `caps.recentGroups` false for
  `view`, without a store or without `caps.groups`): the list names projects. `GET` also goes
  through `crossSiteRejection`; `DELETE` through `writeGuard`, no body, a bad or unknown id 404
  `unknown_recent`. `GET` never stats: each entry is checked as strings against the same
  `files.deny` slice the create uses (`underDirName` on `cwd` and `real`: case-folded on Windows
  and macOS, exact on Linux, where `underDir` would stat), a denied one is left out and pruned from
  the file when the lock is free; a directory gone since is listed and Create answers `not_found`, so a hung
  mount cannot hold the list up and on Windows no symlink is followed to a share outside a
  create. Without a store every route is 503 `recent_unavailable`. Not under
  `/api/mux/groups/`: `/api/mux/groups/recent/{id}` would clash with `/api/mux/groups/{id}/move`.
  Names and directories are shown through `visibleUnsafe`; a name an open group uses is filled in
  as `name-2`, `name-3`… Errors carry their code, anything else is a logged generic 500. Plain
  `uninstall` keeps the list and says where; `--purge` removes it with the state dir. Native and
  container keep separate lists
- **Mux backend update** (`server/mux_update*.go`, `GET /api/mux/mux-update`; the run is the
  `mux-update` task in [agents.md](agents.md)): `requireMethod(GET)`, `crossSiteRejection`,
  `requireWriteRole` (a view-only device is 403 `view_only`: the answer names paths under home),
  `Cache-Control: no-store`; `caps.muxUpdate` is set for a full client only, when the backend has an
  updater (tmux, psmux, Herdr, Zellij, herdr-core). `switchTo` (`hc` or `herdr`, for tmux, psmux and Zellij only, never in a
  container) is the backend Settings suggests; the page writes the command itself and takes only those two ids. One evaluation at a time (the route's and a
  run's share the lock), bounded at 30 s; it
  takes nothing from the client (no path, command, version or `fresh` flag: a page cannot make the
  server ask the sources more often than the cache allows). The binary is the one the backend runs,
  found as the backend finds it (`tmuxBin`/`zellijBin` by `LookPath`, Herdr `herdrResolveBin`,
  herdr-core the saved `HcBin`), absolute only (`muxIsAbs`, else `not-found`), then `EvalSymlinks`; it is
  classified by its path alone (Homebrew's `<prefix>/Cellar/<formula>/` with `<prefix>/bin/brew` beside it,
  Nix, mise, Herdr's and herdr-core's installer dirs, cargo's bin dir with the crate in `.crates2.json`,
  winget, scoop, choco, psmux's setup, snap, MacPorts) and, on Linux, by asking the package manager
  which package owns it (`/usr/bin/dpkg-query -S`, `/usr/bin/rpm -qf`, `/usr/bin/pacman -Qo`,
  `/sbin/apk info --who-owns`: fixed absolute paths, argv only, 5 s each); a prefix or an install dir
  is compared as written and with its symlinks resolved (Fedora Atomic's `/home` is `/var/home`);
  a container is `container`
  with nothing to run. Its version comes from `<bin> -V`/`--version` (5 s, then at most 1 s more for a
  child that keeps its output open, 4 KiB, a strict pattern, else none); the running tmux server's from `display-message -p '#{version}'`, Herdr's from its
  last ping; a binary newer than its server says to restart it, which Termote never does. Another
  Termote's full client reads a machine's through the Machine proxy (`GET`/`HEAD` only,
  `TestMachineBackendUpdateAndStartFlags`). What a machine answers is untrusted: the PWA would show its
  command to be copied into a terminal of this computer. So on a machine it shows no command and no link
  of the machine's (`fromMachine` in `pwa/src/components/mux-update-block.tsx`): the backend's name and the
  versions only as one short word each, the install kind and the warnings from its own tables, a release
  page from its own table, and how to update by hand as a sentence that names the machine; the button
  starts the task there, whose line that machine builds. The newer
  version is read only when the route is asked, never at start, from fixed sources with no cookie
  or credential, 10 s and 1 MiB each, not cut short by the page leaving (a cancelled read would be
  kept as a failure), redirects followed on HTTPS only (5 at most), a version taken
  only as three numbers and a short pre-release part (`muxReleaseVersion`), kept 1 h (10 min after a
  failure): Herdr's
  `https://herdr.dev/latest.json`, herdr-core's `https://releases.herdr.dev/core/latest.json` (its
  releases carry a SHA-256 from that manifest and no signature), GitHub's latest release of Zellij
  (cargo or a copy by hand) and psmux (drafts and pre-releases refused), and for Homebrew
  `<prefix>/bin/brew outdated --json=v2 --formula <f>` with `HOMEBREW_NO_AUTO_UPDATE=1` (64 KiB; never
  run by a root server, which shows brew's command only);
  a distro's package has no source (its command only). A **button** (`action: button`) only for a
  kind this user updates without admin rights: Homebrew tmux, Zellij or Herdr when `<prefix>/Cellar`
  is writable by this user (`access(W_OK)`, never a probe file) and the server is not root; Herdr's
  installer (`<herdr> update`, never `--handoff`); herdr-core's installer (`<hc> update --version
  <checked> --json`, never `--force`: the version the guards checked); a cargo Zellij
  (`<cargo bin dir>/cargo-binstall -y --disable-strategies quick-install zellij`, else
  `<dir>/cargo install --locked zellij`, both beside the binary, never PATH's). Only for a newer
  release that is not pinned and passes the guards: at or above Termote's minimum (Zellij 0.45.0,
  herdr-core `hcMinVersion`), Herdr's manifest `protocol` equal to `herdrProtocol` (also for a brew
  Herdr, only when the manifest's version is brew's: else the command), herdr-core's `generation` equal to `hcGeneration`; a failed guard shows a warning and no
  button (a failed read shows the command). Every argv is absolute paths and fixed words, no shell,
  no sudo; it is typed by the task quoted like Termote's own update. Every other kind (a distro,
  MacPorts, snap, Nix, mise, a read-only Cellar, winget, scoop, choco, a copy by hand) gets the
  command to run by hand, `sudo` written out where the manager needs it, or a fixed release page;
  psmux never gets a button (its running server locks its exe, so updating it ends every session),
  and always says so. Nothing restarts a backend server: only `hc update` restarts its core, which
  keeps its terminals (the task's run is followed across that restart: same shell pid, its exit
  read, `TestHcRealTaskRunSurvivesCoreRestart`). Errors are logged only; the answer carries codes.
- **Command gate** (`termote gate`, `server/cli_gate.go`, `server/gate_*.go`): runs one command of the
  user's, as the user, without a shell and without raising a right. It listens on nothing, asks the
  server nothing (`gate status --machine` and `--all-machines` do, over the local socket) and sends nothing anywhere (the tools `gate caches` runs may, see the privacy page); the server reads and writes the same files, takes a slot for a job's check
  (Checks in agents.md), and two routes read them: `GET /api/mux/gate` and `/api/mux/gate/slots`, below. No route starts, stops or pauses anything, and the only thing one changes is the user's number of slots (`PUT /api/mux/gate/slots`). Slots, records and settings are an agreement between one
  user's own processes, **not** a security boundary: any of them can remove the files.
  - The command is what follows the first `--`, split off before any flag is read, and is passed as
    argv. It never goes into a record, a log or a message: the label Termote makes holds the program's
    base name and, only from a fixed list, its first word (`gateSubcommands`), so no password or path
    does; a script run directly is named. What the user wrote with `--label` is kept in the record and never shown to
    another command's caller: a gate that waits names the others by Termote's own label, or that line
    could carry an instruction to the agent reading it, and says "a command" for a name that is not one
    short word (`gateToldName`), with a second one only where Termote itself writes it (`gateToldLabel`). `gate status` shows it in a terminal only, never in `--json`, also another machine's; a full client's Host sheet shows it too, never a view-only one. Every name goes through `plainText`
  - On Windows a program found only in the current directory is refused (`exec.ErrDot`), and `cmd.exe`
    is taken from the system directory. A `.cmd` or `.bat` file runs through it with one line made by
    `batchLine`: each argument in quotes, a quote doubled, every `%` followed by an empty expansion,
    delayed expansion and AutoRun off; a line break, a line over 8191 characters and a network
    directory are refused. No argument can end the quotes or name a variable (`TestGateProcessBatchFile`
    tries on Windows)
  - A project's `.termote/gate.json` is somebody else's input. It can only tighten the user's settings,
    within limits (`gateLevel`: at most half the default threshold; `maxWait` at least a minute), and
    never sets `slots` or `runAnyway`; its `maxWait` is ignored while `runAnyway` is on, where a shorter
    wait only starts the command sooner. It is opened through `os.Root` under the nearest `.git`, never
    through a link, at most 64 KB, and only when it, its folder, the repository and the `.git` belong
    to the user (in a container also when the workspace mount does). `.termote` is
    looked at before anything in it. A floor in its `volumes` only raises the one in effect
    (`gateFloors`, `AtLeast`), and its `volumes` are first asked for through the `os.Root`: a link to
    a network share is refused without being visited, and one that does not answer is given up (`projectVolumes`).
    They must lie in the project on a local disk. Messages print the values Termote parsed; the one text of the
    repository's own they can hold is the name of an
    existing folder in `gate config`, without hidden characters
  - The state directory is `<state dir>/gate`, 0700, its files 0600. A slot is taken while its file is
    locked, and only then; no PID is trusted for it. One PID read from a file is ever signalled: a standalone watcher's
    (`endGateWatch`), after it did not answer a request to end, and only while the process with that PID has
    the start time written beside it (`endGateProcess`: every signal through `gateProc.signal`, on Windows on one open
    handle). A start time that is 0, differs or cannot be read, or a lock that cannot be probed, ends nothing and is
    an error. A watcher of kind `server` is never signalled. `uninstall` keeps the directory while anything uses it
    or that is not known
  - A look at a filesystem that hangs ends the wait for it, not the gate's (`gateLooks`): it counts as not
    measured, and one goroutine at most is left behind for each thing looked at
  - The watcher's lock works as a slot does: what `watch.json` says counts only while `watch.lock` is held.
    A request to go names the lock's present holder by a random id, so it cannot reach the next one
  - `snapshot.json` holds numbers, never a verdict or a threshold: a gate judges with its own settings, so no
    project's or older version's limits reach another command. A damaged, old or foreign one is not used, and a reading with a number missing never lets a command start (`gateReading.whole`)
  - `history.jsonl` holds numbers, times and words of Termote's own lists only: the name goes through `gateKnownName` when
    written and when read, so no argument, label, path, script's name, worktree, agent or PID gets in. It is written under
    `history.lock`, never through a link, by the gate only once its slot is free, and at most 2 MB. Only its owner may read it, on Windows too, whatever the
    folder allows (`makeOwnerOnly`). A line that cannot be
    written, or a disk that hangs, changes neither the command's status nor its output (`rememberGate`). The reader takes
    each line as damaged input (`gateHistoryRow.clean`)
  - `gate advise` only reads the history and the user's own settings (`ownGate`, no project's file or variable), and changes
    nothing: it prints the command for the user. `--json` holds numbers and fixed words, never a command's name
    (`TestGateAdviseCommand`)
  - What cannot be read is told as null with a reason (`gateReport`), never as 0, an empty list or "no watcher", and
    never as idle, roomy or over
  - Of another process Termote reads its counters, directory, and whether it is a coding agent. Only the
    program's base name is kept (`gateProgramName`, "a program" when it is not one short word), never an
    argument, and only while its start time is the one it was measured with (`whoIs`). Its worktree goes into
    `snapshot.json` and `gate status`, for the user's own terminal; the route gives its last folder name only. All that `gate status` tells from other processes
    and from the gate's files loses its hidden characters, in `--json` too, and a word that is not one is "unknown"
    (`gateReading.told`, `gateToldWord`)
  - A notice holds a level, a number and a program's name; the gate makes the sentence. Its file name is a
    hash of the worktree, so it is said only there, and it holds no path and no text of a repository
  - A desktop notification holds fixed words and numbers, no name, path or label. `notify-send` gets them as argv
    after `--`, `osascript` and PowerShell quoted (`appleQuote`, `psQuote`); PowerShell is taken from the system
    directory. Only `gate watch --notify`, which the user starts, shows any
  - The guard and the Job Object signal or suspend only processes under the command, found in the
    system's own process list by parentage, and continue only the ones they stopped (PID and start
    time). `gateProc.signal` is the only way they send SIGSTOP, SIGCONT, SIGKILL or a signal the gate got: it
    looks the PID up just before and sends nothing when the start time differs, was never known, or cannot be read.
    Never fall back to a bare PID: a process left over is better than a signal to somebody else's. The command
    is held (`heldCommand`) until the gate has its PID and start time and says that it may run, and ends unrun when
    there is no start time, or the guard or the gate goes first, so no process is ever guessed to be the command and
    none runs that its gate does not know (`TestGateProcessNotReleased`).
    A pause that does not stop every process is undone and told as failed. A command that ended by itself has nothing killed: a daemon it
    left goes on, also when the command was killed during a pause
  - Lock and pipe descriptors are close-on-exec before the command starts: it can neither hold a slot
    nor give the guard orders. The server gives them to a check's guard through `ExtraFiles` only (`extraFiles`), never
    as inheritable copies in itself: another program it starts at that moment would keep them open
  - A check's slot count comes from the user's settings only, never from the project's file. Its record holds the fixed
    name `job check` and the worktree; `TERMOTE_GATE_ENTRY` is added after `setupEnv` took every `TERMOTE_*` out. When
    the record cannot be saved as running, that variable names the server's process instead (`checkSlot.begun`)
  - A check's command and what it leaves behind are ended by their process group, and only while the group's leader
    is still the guard, by PID and start time, or no process has that PID (`checkGroup.same`). The guard also ends those
    below it that left the group but not its session (`endOwnGroup`), which it finds on Linux only: on macOS a
    background process that calls `setpgid` goes on, and one that calls `setsid` does on both. A guard that hangs is ended with everything below
    it (`guardedChild.end`), also before it told that the command began: a start heeds its caller's end
    (`startGuard`, `guardStartWait`), and returns, so the slot is freed, only once the command is gone. When the group cannot be told,
    nothing is sent and the guard ends the command itself (`guardedChild.leave`). The command runs without a
    guard only when the guard told that it never ran (`errGateGuard`), so never twice
  - `TERMOTE_GATE_ENTRY` only makes an inner gate skip the wait when it names a live record that runs a
    command, or a process above this one; anything else is ignored. The process is named only when no record
    could be made or saved
  - The settings are written under a lock, to a new file renamed into place, and a file that cannot be
    read is never written over
  - `gate caches clean` runs a cleaning command only after a `y` or `yes` ended by Enter, typed for that one cache after its question (`dropTyped`, and what `c.in` holds already is dropped) with
    stdin and stdout both a terminal, and not in a coding agent's shell (`gateAgent`). No flag, setting, variable or file answers instead, no route reaches it, and
    Termote deletes no file of a cache itself. The question shows the program, the resolved place, the size and the
    command; program (path, target, size, time) and place are read again right before the run and must be the same, and the
    program with all it runs (`programRuns`) is compared again (`sameProgram`) once the user said yes, before the tool is run for
    anything, after it was asked for the last time, and after the cleaning before an engine is asked for its size: when it changed
    by then the size is left out, and the cleaning is still told as run, with its result. The queries before the question
    (`locateCache`) come after one check of the program. The question says that only commands in the gate's queue are seen
  - A cache's tool, asked or cleaning, is started by its absolute path as argv, in the home directory, with the
    variables `cacheEnv` lists and no others. A variable of the shell that names the cache's folder (`movers`) is only used
    to show where, and then nothing is cleaned. One that names settings (`settings`, and the `XDG` folders and Windows'
    `APPDATA` ones for every tool, `cacheDirVars`), or any of a tool that would reach an engine through it (`opaque`), never
    reaches the tool: a project's settings could have it run a program. A program in a repository, a virtual environment or
    `node_modules/.bin` is refused and never started, also through a link, and such folders are taken out of the
    tool's `PATH` (`projectProgram`; git clones of known package managers are named there one by one)
  - So is what runs that program: the interpreter of its `#!` line, through `env` too, and each file a shell or batch
    launcher may mean, links resolved (`server/gate_cache_program.go#cacheRuns`). A shell counts as one by its name or by that of
    the file it links to, also when another program of the first line starts it (`cacheRuns.shell`). An interpreter that cannot be told or found refuses the tool, also that of a
    program a launcher only names, however deep (`errCacheRunsUnsure`); so does one that may be run but not read, as the system starts its
    interpreter all the same, unless it has a set-user-ID or set-group-ID bit (`sudo`, `closedProgram`). Windows
    gives a first line no meaning, so only batch files, `.vbs` and `.wsf` are followed there. Not seen: a name the launcher builds as it runs,
    a copy of a shell under another name, the text of a file without the right to execute (one that `.` reads) or of a `.ps1`, a script that is itself the interpreter and hands the text to a shell, and what a tool's own JavaScript or Python starts
  - The place shown is the one the tool deletes, not always the one it names (Yarn 1 deletes the folder above).
    One that is or holds the home directory or the current project, links resolved, is refused (`holdsMore`), and so is
    a link where the command would delete the link (`whole`), and a path with hidden characters
  - Only a container engine on this machine is asked for its size or pruned (`localEngine`); Docker's address is passed
    on as `DOCKER_HOST`, so a context chosen in between changes nothing. An address is shown without its user
    name and password (`engineText`)
  - Cleaning holds every slot of the gate (`takeAll`), and is refused while one is taken, a command runs without one, or the queue cannot be read; only a gate the user told
    to run anyway can start meanwhile. Not seen: a build outside the gate, and a command of a gate that could not use its
    state directory when it began (`gateRun.unlimited`), also once the directory works again
  - A tool that fails or hangs is never told as having cleaned, and a size that could not be read is null, not 0
    (`cleanCache`, `measureFolders`). `gate watch --caches` only measures; its notification holds a sum, no path
  - `GET /api/mux/gate` (`server/gate_routes.go`): `requireMethod(GET)`, `crossSiteRejection`, no parameters, `no-store`.
    Each role has a Go type of its own, down to its nested values (`gateBoard`, `gateBoardView`): a field added for one
    never reaches the other. A view-only client gets the verdict, reason kinds, numbers, the fixed volume labels, slots
    and two counts; no name of a command, label, worktree, agent, program or disk, and no size or label of a volume the
    user added, though one that is short of space shows as the reason `space` (`TestGateRouteRoles` checks the exact keys and the values, `TestMachineGateRoles` through the proxy).
    No role gets a path (a folder is its last name, the home directory `~`), a PID or an error's text (a fixed word in `missing`).
    The home directory is told apart by its real path, and one below `Users` or `home` by that (`gateWatch.places`): a
    folder that cannot be looked at in time is left out, since its last name may be the user's
  - What the route cannot read is null with a word in `missing`, never 0 or an empty queue, on both ends
    (`TestGateBoardNotKnown`, `missingOf` in `pwa/src/utils/gate.ts`)
  - The route never measures per request: `gateWatch.ask` shares one measurement, `gateBoards` one look at the files a
    second, and a look held up by a disk that does not answer is waited for once, 4 s at most (`gateBoardMost`), and by nobody longer than their request
  - What a machine answers is somebody else's text: `readGateBoard` takes at most 256 KB and `gateBoard.clean`, the PWA's
    `parseGate` too, keeps known words, bounded lists and short names; the PWA shows them through `visibleUnsafe`,
    the CLI through `plainText` under a line that says whose words they are. An answer without a verdict is refused by both.
    Without a terminal, and in `--json`, the CLI also drops every name of a folder or disk that is not one short word
    (`gateBoard.quiet`), as it does labels: an agent reads that. A machine's refusal is read as bounded text and never as
    this server's (`fetchGate`)
  - `/api/mux/gate/slots` (`server/gate_slots_route.go`) takes `GET` and `PUT`. Both refuse a view-only client
    (`requireWriteRole`: it reads the limit in `GET /api/mux/gate`) and another site (`crossSiteRejection`, `writeGuard`). `PUT` is the
    user's own say: `canGrant`, so never the CLI's socket, Basic auth, a server without sign-in or another Termote's CLI
    (`run_user_only`), looked at before the body. As for a schedule that is no wall against a process of the same user, who can
    write the file (`TestGateSlotsWho`, `TestGateSlotsServer`, `TestMachineGateSlots`)
  - Its body is 1 KB at most and exactly `{"slots": <1 to 16>}` or `{"slots": null}` (the default): a body without the key,
    with another one, with the key twice, with a text or a fraction is `gate_slots_invalid` and changes nothing (`readGateSlots`, `TestGateSlotsBadBody`).
    No other setting can be reached, nor a project's file
  - The CLI and the route save through one function (`saveGateSetting`) under `gate.lock`, which changes one key and keeps the
    others. A file system that cannot lock is logged, not refused, as in every store (`lockStateFile`): there two changes at the
    same moment can undo one another. A file that cannot be read is never written over (`gate_settings_unreadable`, 409). What is wrong with it, its path and
    the system's errors are not told; the last only go to the log (`gateUnreadableError`, `TestGateSlotsUnreadableFile`, `TestGateSlotsDamagedFile`, `TestGateSlotsSystemError`)
  - A change that was made is never answered as a failure, also when the settings cannot be read again in time (`TestGateSlotsStuckSettings`)
  - A change leaves an `audit: gate_slots` line with the old and the new number, never the text of a damaged one. It is
    written after the file, so a server that stops between the two leaves a change without its line. A look
    of `GET /api/mux/gate` that began before it is not kept for anybody who asks after it (`gateBoards.changed`, `TestGateBoardsAfterChange`)
  - Its `advice` holds numbers and fixed words (`gateAdvice`), null when the history cannot be read
  - The proxy ends a question to a machine (`gate`, and a `GET` of `gate/slots`; a `PUT` waits as any write, so one without an answer is `machine_maybe_sent`, `TestMachineProxyGateSlots`) after `machineGateWait` (10 s), answer and all: it is asked every few seconds
    and shares the machine's `machineMaxConns` with its terminals and jobs (`TestMachineProxyGateWait`)
  - Only `gate status` takes `--machine` and `--all-machines`: anything else is refused before it is read further
    (`refuseGateMachine`), so nobody believes a command ran or a cache was cleaned elsewhere
