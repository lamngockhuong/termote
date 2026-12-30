# Security invariants: Machines

Part of the [security invariants](README.md): other Termote servers reached over SSH.

- **Machine bridge** (`server/bridge_socket.go`, `server/cli_bridge.go`): beside the CLI's socket the
  native server opens `<stateDir>/run/<port>.bridge.sock` or the pipe `termote-<SID>-<port>-bridge`
  through the same `openLocalSocket` (same modes, owner, SDDL, exclusive first instance, cleanup); the
  container opens none. A connection there gets its own context mark (`bridgeKey`, from the connection
  type only), never the CLI's: `isLocalSocket` is false, so `basicAuth` never makes it `authLocal`.
  `bridgeAuth` sits outside `basicAuth` (applies with `--no-auth` too) and signs every bridge request in
  as `authMachine` with the role of `X-Termote-Role` (`full|view`; missing → `view`; anything else
  400); the header is ignored on every other connection. `X-Termote-Origin-Auth` (`password|device|none|basic|socket`,
  anything else dropped; the forwarding Termote sends `socket` for its local socket whatever its sign-in,
  `none` for a client of a server without sign-in, `originAuth`) reaches the audit `via`
  (`machine:<origin>`), is never stored in a job's grant, and decides: an answer to a permission dialog from
  `password`, `device` or `none` (a browser there) may pick any option, every other origin (its CLI, or
  an older Termote that names none) is held to `cliMayChoose`; and a full role with `password` or
  `device` (a browser signed in there, `signedInBrowserOrigin`) passes `canGrant` (a repository's
  worktree setup, see Worktree setup), changes plan limits' consent and status line and gets the
  accounts' emails in the overview (see Plan limits), starts or resumes an agent in a mode that loosens
  and reads the extra flags' tokens (see Starting an agent in agents.md; changing them stays on the desktop
  socket), approves or retries a job's run and changes the dispatcher's settings (Job dispatcher in
  agents.md), never `none`, `basic`, `socket` or no origin. The forwarding Termote already holds the
  role and can type any key into the pane, and so run whatever a worktree setup or plan limits would,
  so the header gives it nothing it lacks; the origin keeps those decisions with a person in a
  browser, not an agent there. This machine takes the other Termote's word that a browser is signed in
  there, and with which password or device: it has nothing to check either against.
  `X-Termote-Origin-By` says who that was, as `<instance id>/<password|device:<id>|cli>` (`bridgeOriginBy`:
  the forwarding Termote's snapshot `instanceId`, a paired device's id). It is kept only from a full role,
  well formed, and in agreement with `X-Termote-Origin-Auth` (`parseOriginBy`); anything else is dropped,
  never an error. It is a claim, never a condition: it names the user in the audit `by`
  (`machine:<instance id>/<who>`, plain `machine` without it, as from an older Termote) and in a run's
  `approval.by` (`auditBy`), and no check reads it (`TestBridgeOriginByHeader`, `TestMachineRunsFromSignedInBrowser`).
  The lines an audit writes for a CLI (`cliAuditBy`) keep `machine`. `termote status` prints this Termote's
  instance id and `termote devices` its devices' ids; the id is new at every start where the state dir cannot
  be written. `isCLI` is false for `authMachine`. On the bridge, sign-in and sign-out
  (`/login`, `/pair`, `/login/link`, `/api/mux/logout`), `login-links`, `devices*`, `signins*`, `push*`,
  `settings*`, anything under `dispatch/` (turning Automation off by the machine's own CLI; `dispatch` itself is
  reached, and its handler takes a change only for `canGrant`, Job dispatcher in agents.md;
  `schedules*`, `schedule-preview`, `schedule-proposals*`, `pr-triggers*`, `pr-trigger-proposals*`, `pr-trigger-authors` and `pr-trigger-matches` are reached too, and their handlers
  decide by role and origin, the table under Schedules in agents.md; so is `worktree-setup/proposal*`, read by a
  full client and changed for `canGrant` only, Worktree setup in mux.md. `alerts*` and `settings*` stay closed
  for good: an alert destination makes the machine send to an address, from its own network, with a secret it
  keeps, and a settings proposal changes the browser that reads it, never the server), `debug*` (the UI debug log of the machine's own devices, UI debug
  mode in pwa.md) answer 403 `machine_forbidden` before any handler,
  whatever the role and origin (cleaned path, `machineForbidden(p, a)`, run after the role and origin are
  read). Of a job (`/api/mux/jobs/{id}/...`, see Dialog delegation): `finish` only from the other
  Termote's CLI (`originCLIAuth`: full role, origin `socket`), `finish/env`, `finish/user`, `grants*`, `run/approve`,
  `run/retry` and `/api/mux/jobs/runs/approve` (several at once) only from a full browser signed in there (`signedInBrowserOrigin`: `password` or `device`), any other
  `finish/*`, and `run` with any other `run/*`, never, else 403 `machine_forbidden` (`TestMachineForbiddenJobRoutesByOrigin`,
  `TestBridgeAuthForbidsByOrigin`); their handlers check the same (`canGrant`, which is false for the
  CLI's socket and every origin but a signed-in browser, `TestJobGrantsOverTheBridgeByHandler`), and
  the job list's `canGrant` says it. A confirm (`finish/env`) forwarded while a question about that job is
  open on the Termote that forwards it carries `X-Termote-Open-Ask` (`bridgeOpenAskHeader`, set by
  `machineProxy` after a client's own `X-Termote-*` are dropped): the machine, which alone knows who asked for
  the finish, answers 409 `finish_open_ask` for the user's own and keeps it waiting, and runs the CLI's, which the confirm
  answers. It only ever refuses, and is read from the bridge alone (`TestJobFinishEnvConfirmHeldByOrigin`,
  `TestMachineProxyConfirmSaysOpenAsk`). A machine run with `--web=false` has no browser of its own, so its
  user grants, confirms, approves runs and sets Automation from the browser of the Termote that reaches it; an
  agent there never does.
  `plan-limits*` are reached (the report answers 404 off the local socket). The rest of the job ledger
  is held as a browser's, except for that CLI (`originCLI`): a view role gets the brief, `PATCH` and
  `DELETE` need `updated` (not from that CLI, which removes a finished job only, as the local CLI does,
  `TestJobRemoveFromOriginCLI`), `/event` is 403 `socket_only` but from that CLI, which names its origin
  key `origin:<instance-id>` in `by` and writes the history only of a job that key made or started
  (403 `job_not_mine`, `TestJobEventFromOriginCLI`; a `PATCH` from it, like the local CLI's, takes
  any job as it is and may set its `startedBy` to that key, as `start --job` does here); a finish from it names that key too and finishes only
  such a job (`errFinishNotMine`, `TestJobFinishFromOriginCLI`), a worktree it names is taken, and an
  answer under a grant (`answer --delegated`) is taken from it as from the local socket
  (`TestDelegatedFromOriginTermote`). A job it makes is `createdBy: "pwa"` from a browser origin,
  its origin key when that CLI sends one (`createdBy`/`startedBy` matching `originKeyRe` only), and
  `"machine"` from any other; the local socket can never set a key starting `origin:`
  (`checkOriginKeys`, which checks the value as it is stored, after `clipJobText`, so a leading space,
  tab or hidden character cannot hide the prefix, `TestLocalSocketRefusesHiddenOriginKeys`), so a pane
  here never owns another Termote's jobs (`TestJobLedgerOverBridge`, `TestJobsFromOriginCLI`). Every such write is an `audit: machine_job` line. The owner key is not a
  wall between Termotes that reach this machine (any full one can type into every pane, accepted);
  it keeps their orchestrators' jobs apart; adding, closing or reporting an orchestrator's question
  is 403 `socket_only`, and an answer to one, or its dismissal, is taken from a browser origin only (403
  `ask_browser_only` otherwise, see Orchestrator asks); a snapshot read over the
  bridge carries `caps.bridgeRuns` true (on no other connection: the PWA offers Approve and Automation on a machine
  only then, and asks to update it otherwise, `TestSnapshotBridgeRuns`) and `caps.bridgeSchedules` true (the same
  for its schedules and pull request triggers), no `settingsProposal` and
  `caps.settingsProposals` false, so a machine's settings
  proposal never reaches a browser open on it through another Termote. `hostGuard` takes
  `termote.local-socket` on the bridge as on the CLI's socket; audit `ip=machine by=machine`. A
  permission dialog answered over the bridge by another Termote's CLI never takes an option that stops
  it asking (`answer_always_refused`), nor any but a refusal on a card marked `cut`
  (`answer_dialog_cut`), and every answer to one over the bridge is an `audit:
  dialog_answer` line.
  `termote bridge` (the forced command of the key `machine add` installs) takes only
  `--socket-dir <abs>`, reads the saved config for the port (none → error, nothing on stdout),
  dials the bridge with the owner check of `dialSocketOS`, writes `TERMOTE-BRIDGE 1 <version>\n`
  then copies bytes both ways until the server's side closes (stdin closing only half-closes the way to
  the server, where the connection can, so its last answer still goes out); it never reads `SSH_ORIGINAL_COMMAND` or
  runs anything else. A process of the same user can open the bridge too, and it gets more there
  than on the CLI's socket: `bridgeAuth` takes the role and the origin's sign-in from the request's
  own headers, so the process can claim a full browser signed in with the password; `canGrant` then
  lets it give grants, confirm a finish, approve a run and turn Automation on, and `cliRequest` is false, so a `!` message and an option
  that stops a dialog asking are no longer refused. Accepted: the bridge cannot tell such a process
  from `termote bridge`, and a process of the same user can pair a device or set a new password and
  sign in as a browser anyway (`server/job_grants.go`, `canGrant`). Every other route stays open on the bridge, the machine proxy
  (`/api/machines/<id>/mux/*`) included: a Termote that reaches this one over the bridge also reaches
  the machines this one added, with the role it was signed in with here, so a view role stays view
  (`server/machine_proxy.go`). A full role here can already run commands as this user and use this
  server's SSH key, so it gains no access it did not have (accepted)
- **Desktop link** (`server/cli_desktop_link.go`): `termote desktop-link` is what the desktop app
  starts to reach the desktop socket (see Desktop socket in [access](access.md)), natively or through
  `wsl.exe` for a server inside WSL; never by hand. It takes only `--socket-dir <abs>` (`socketDirArg`,
  shared with `bridge`), reads the saved config for the port (none → error, nothing on stdout), dials
  the desktop socket once with the owner check of `dialSocketOS` (the socket dir is the user's own
  0700 dir, the server end belongs to the user or root/SYSTEM; on Windows the pipe object's owner)
  before it writes `TERMOTE-DESKTOP 1 <version>\n`, so a missing or foreign socket is an error and
  not a greeting. It then runs a yamux session (`github.com/hashicorp/yamux`, pinned in `go.mod`, its
  log silenced) on stdin/stdout: the app opens streams, and each is joined (`joinConn`, the bridge's
  copy loop, half-close included) to a new connection to the desktop socket, dialled with the same
  owner check; a failed dial reads the saved config again and, when its port changed (a restart on
  another port), dials that port's desktop socket with the same check and keeps that port for the
  next streams; otherwise, or when that dial fails too, it closes that stream only. The link ends when the app's session ends. It
  runs nothing else and reads no command from the app. The socket signs nobody in, so the link gives
  a caller nothing it could not get from TCP on loopback; through `wsl.exe` it runs as the WSL user,
  who owns that server
- **Machines CLI** (`server/cli_machine.go`, `server/cli_machine_update.go`, `server/machine_store.go`, `server/machine_ssh_args.go`):
  only `termote machine add|remove|disable|enable|import --herdr` change `machines.json` (config dir, 0600, temp file
  renamed, at most 32, id 16 random hex); a record failing a check (alias
  `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`, printable label ≤ 64, remote paths absolute with no quote,
  backslash, dollar or backtick) fails the whole read. A remote path also holds no control character (C1
  included) and no bidi control (`errPathHidden`), since the key's line is printed for the user to copy: a
  machine's answer or a `--remote-exe` with one is refused, and a machine stored with one is left out
  alone (`splitMachines`: the server logs it, `machine list` warns, never printing the path) while the
  others load; `add` and `remove` start from the whole store (`storedMachines`), so it stays there, is not added
  twice and can be removed (`TestMachineHiddenPathCLI`, `TestMachineManagerLeavesOutHiddenPaths`). Every ssh/ssh-keygen argv is built in
  `machine_ssh_args.go`: the alias always follows `--`, no `-o` takes data, and each ssh overrides the
  alias's config block (`ClearAllForwardings`, `ForwardAgent=no`, `ForwardX11=no`,
  `PermitLocalCommand=no`, `RemoteCommand=none`, `RequestTTY=no`, `Tunnel=no`, `ControlMaster=no`,
  `ControlPath=none`, `UpdateHostKeys=no`, `CheckHostIP=no`) and keys the host as
  `HostKeyAlias=termote-<id>` in Termote's own `ssh/known_hosts`. Termote's key (`ssh/id_ed25519`, dir
  0700, no passphrase) is made by `ssh-keygen` and never printed. Before its first ssh, `add` copies
  what the user's own known_hosts files (`ssh -G`'s `userknownhostsfile` and `globalknownhostsfile`)
  hold for the host (`ssh-keygen -F` on its `HostKeyAlias`, else its host, `[host]:port` off port 22)
  into Termote's, as `termote-<id>`, a `@revoked` marker kept and `@cert-authority` lines left out (a
  certificate never names `termote-<id>`) (`seedHostKeys`), so a host whose key the user already
  trusts is checked against that key and a changed one refused. `add` runs the user's ssh at the
  terminal (`StrictHostKeyChecking=ask`: the only TOFU, for a host none of those files knows), asks `termote machine whereami` there for its
  stable path (Windows: `termote.exe`, never the `.cmd` shim) and socket dir; the version and OS it reports are
  kept only as plain words (`reportedVersionRe`, `reportedOSRe` in `parseWhereami`: ASCII letters, digits and,
  for a version, `.+_-`), else dropped as if not said and the command goes on, since `add` and `update` print
  the version at the terminal and `add --dry-run` gives both to its caller (`TestParseWhereamiVersionAndOS`); whereami from a binary the registered
  service does not run (an install on PATH while a checkout's dev shim registered the service) runs the registered
  one's `machine whereami` (no shell, fixed words; on Windows only the binary of a `Termote` task whose principal
  is this user, `taskSupervisor.RegisteredExe`, since task names are machine-wide) and passes on its JSON answer, its own only when that one gives
  none, and says `noUpdate` for a binary `update` refuses (a checkout, Homebrew), which is told, never offered an
  update. Where that Unix script says
  `TERMOTE-NOT-FOUND` (exit 3, reported as such, never as ssh failing), only after a yes (or `--yes`) it
  runs the online installer there over the same ssh, downloaded to a `mktemp` file first (a failed
  download fails the step) and pinned with `TERMOTE_VERSION` to this release when that matches
  `versionRe`, then `'<exe>' start` without stdin when it has no saved config; where whereami's version is older than this release,
  or the script says `TERMOTE-OLD` (exit 4: a Termote without `machine whereami`, its `exe=` path checked
  by `validRemotePath` and its `Termote v<X>` line by `versionRe`; `add` stops unless it is updated),
  after a yes `'<exe>' update --version <this>`. `<exe>` is whereami's path, passed as `$0` to `sh -c`
  after `validRemotePath`, and the only arguments are fixed words and a `versionRe` version; their output,
  the new password included, goes to the user's terminal (stderr), never to a log. Then, after a yes (or
  `--yes`) appends `command="'<exe>' bridge --socket-dir '<dir>'",restrict <pub>` once, sent on stdin;
  `--print-key` (and every Windows machine) only prints it. A machine is saved only after the
  service's own connection (`BatchMode`, `StrictHostKeyChecking=yes`, `IdentitiesOnly`,
  `IdentityAgent=none`) read the bridge greeting and an equal `apiVersion` (`--no-check` skips it);
  an alias with a `ProxyCommand`/`ProxyJump` is warned about. `remove <id|label>` matches an id before a
  label, since a label may look like another machine's id (`findMachine`), and asks before dropping the key's
  lines there (matched on the key's base64; the file is rewritten only from a whole copy, so a full disk
  never empties it) and drops the host key (`forgetMachineHost`: `ssh-keygen -R`, then the `@revoked` lines
  it keeps, the file rewritten from a whole copy), as a failed `add` does for the lines it copied or learnt. The running
  server is told over the local socket only (`machines/reload`). `uninstall --purge` removes the store
  and key with the config dir; the lines on the machines stay. Without a terminal
  (`server/cli_machine_consent.go`, what the desktop app runs): `add <alias> --scan-host-key [--json]` takes no
  other flag and runs the user's ssh once with every way to authenticate off (`BatchMode`,
  `StrictHostKeyChecking=accept-new`, publickey, password, keyboard-interactive, GSSAPI and hostbased off), the
  hardening above and `HostKeyAlias=termote-scan` into an empty known_hosts of its own (a dir of its own, 0700,
  `os.MkdirTemp`, removed after; `GlobalKnownHostsFile` and `UserKnownHostsFile` both point there), so it never logs in and writes
  nothing of Termote's; one connection only, since OpenSSH 9.8+ penalises an address that connects without
  authenticating. It prints the key's type and `SHA256:` fingerprint, whether the user's own known_hosts already
  hold it, and refuses a key they mark `@revoked`. `--host-key=<SHA256:43 base64>` (repeatable, checked by
  `fingerprintRe`) pins the add: the key the machine offers is read again and must be one of them, else nothing is
  written (`errHostKeyChanged`); every later ssh of that add (`sshPinnedUserArgv`, the service's own included)
  uses `BatchMode`, `StrictHostKeyChecking=yes` and a known_hosts holding only that key, under `termote-<id>`, which
  is the only name written to Termote's known_hosts. A pinned add never asks: `--yes`, `--print-key`, `--no-check`,
  `--remote-exe` are refused with it (a Windows machine is added at a terminal), and each question takes its own
  flag: `--allow-key` (the key's line), `--allow-install=<version|latest>`, `--allow-update=<version>` (`versionRe`);
  a question reached without its flag, or with another version (the machine changed since it was checked), stops
  the add before that step. `--dry-run --json` with `--host-key` pins the same way, logs in with the user's key and
  asks whereami, then prints `{hostKey, login, version, os, questions[{flag, value, text}], message}` and writes
  nothing (`login:false` for a refused login, never a password prompt). `machine user-key [--create] [--json]`
  prints the user's own public key (`~/.ssh/id_ed25519.pub`, then `id_ecdsa`, `id_rsa`), never a private one;
  `--create` runs `ssh-keygen -q -t ed25519 -N "" -f ~/.ssh/id_ed25519` only when no key is found and that path
  is free (a private key without its `.pub` is refused, never overwritten). `machine ssh-hosts [--json]` only
  reads files: the `Host` names of `~/.ssh/config` and what it `Include`s (`~`, relative to `~/.ssh`, globs; regular
  files only, at most 1 MiB each without a cut last line, 64 files, 16 levels, 256 patterns; quotes and backslashes as
  ssh splits them), never a block's other lines (HostName, User, Port,
  IdentityFile); a pattern (`*`, `?`, `!`), a name `aliasRe` refuses and an alias already added are left out, each
  name once, at most 200; it runs no ssh and reaches nothing (`server/cli_machine_ssh_hosts.go`). `machine update <id|label>
  [--version <X.Y.Z>] [--yes]` changes nothing of Termote's here: it runs the machine's own `termote update`
  over the user's ssh (`sshUserArgv`, `termote-<id>` in Termote's known_hosts; Termote's key runs only
  `bridge`), after a yes (or `--yes`; without a terminal and without `--yes` it refuses before any ssh).
  Its whereami first (`TERMOTE-NOT-FOUND` stops it; `TERMOTE-OLD` goes on with its `exe=` path checked by
  `validRemotePath`); a Windows machine and a `noUpdate` install (Homebrew, a checkout) are told how to
  update by hand, nothing run. The command is `remoteExeScript('<exe>', update [--version <v>])`: `<exe>`
  passed as `$0` after `validRemotePath`, fixed words and a `versionRe` version only (a bad `--version` is a
  usage error); the machine's update applies its own rules (never older without `--version`, signed
  releases, its lock and rollback). Its output reaches the user's terminal (stderr), never a log. Then
  whereami again and the service's own check (greeting, `apiVersion`): a machine left speaking another API,
  or newer than this Termote, is a warning naming `termote update` here; the running server is told over
  the local socket (`machines/reload`)
- **Machine transport** (`server/machine_link.go`, `server/machine_conn.go`, `server/machine_serve.go`,
  `server/machine_proc_*.go`): the server reads `machines.json` only with a saved config (never in the
  container). Each machine gets one master `ssh -M -N -S <ctl> -o ControlPersist=no` (Unix) at
  `<stateDir>/run/ssh/<id>` (dir 0700, `ensureSocketDir`), at most 86 bytes since OpenSSH binds
  `<path>.<16 chars>` first, else `$TMPDIR/termote-<uid>/<id>`, else no multiplexing; a socket left
  there gets `-O exit` and is removed before a new master. Every HTTP connection is one
  `ssh -S <ctl> ... -- <alias> bridge` (Windows: its own ssh) with the service options of the Machines
  CLI entry, used only after the greeting line (10 s, read up to the reader's 4 KB buffer: a longer first
  line is incompatible, greeting or not, never read to its end; the release after its prefix is the
  bridge binary's, not the server's, and is not used) and, after any failure, an equal `apiVersion` over a
  connection of its own; at most 16 per machine (a forwarded stream frees its slot once upgraded), idle
  90 s, and an answer's headers awaited at most 8 min (`machineResponseHeaderWait`, above the longest agent
  message, `messageBudget`, and a worktree change, a test checks), a health answer at most 20 s
  (`machineHealthWait`), so a machine that never answers does not hold them. Once the headers came,
  each read of an answer's body (a WebSocket upgrade excepted) gets 2 min and the whole body 30 min
  (`machineResponseIdleWait`, `machineResponseBodyMost`, a download's own `downloadIdleTimeout` and
  `downloadMaxDuration`): the request's context ends then, which closes the connection and its ssh,
  since an ssh pipe has no read deadline, so a machine that stalls its body does not hold them either. Every ssh runs in its own process
  group with `Pdeathsig` (Linux), is reaped as an orphan at start on macOS (`HostKeyAlias=termote-`
  in its command line) or sits in a kill-on-close Job Object (Windows), and is stopped (SIGTERM, then
  SIGKILL after 1 s) when its connection closes, its machine is removed, or the server stops. ssh's
  stderr (4 KB) is classified (`unauthorized|hostkey|incompatible|offline`) and logged (5 lines, 200
  B each, control characters removed by `stripUnsafeRunes` so the machine cannot rewrite the log in a
  terminal) on a status change, never sent to a client. After a failure requests fail at once for a
  backoff of 5 s doubling to 5 min. Masters stop after 10 min with no request or stream forwarded
  (counted while each runs), unless a device has a Web Push subscription the watcher would send to
  (`pushStore.anySendable`: not one of an ended sign-in or device; every machine is then polled).
  Removing a machine closes every connection open to it, a forwarded stream too, then stops its master.
  stdout is read from a pipe of Termote's own, so `Wait` never drops what ssh wrote last; `WaitDelay`
  bounds a child holding stderr, and an exited ssh's pid is never signalled again. `TERMOTE_E2E_MACHINE_BRIDGE` (`<label>=<port>@<dir>`, comma-separated)
  joins bridge sockets of this machine instead of ssh: read only without a saved config, like every
  `TERMOTE_*`, and scrubbed from the environment
- **Machine proxy** (`server/machine_proxy.go`, `/api/machines/{id}/mux/{rest}`): an ordinary route
  behind `basicAuth`, `writeGuard`, `securityHeaders` and `hostGuard`; `writeGuard`'s raw-body cases
  (`uploads`, `files/upload`, `files/image`) match on the path with the prefix removed
  (`machineRest`). The id is 16 hex of a stored machine (else 404 `machine_unknown`); `rest` must
  match the allowlist (`snapshot`, `overview`, `activity`, `system`, `gate`, `gate/slots` (its `PUT` from a browser signed in
  here only, Command gate in mux.md), `stream-token`, `stream`,
  `health`, `uploads`, `files/places`, `tabs*`, `panes*`, `groups*`, `worktrees*`, `tasks*`,
  `templates*`, `recent-groups*`, `usage` (every session's token totals), of the job ledger `jobs`,
  `jobs/{id}`, `jobs/{id}/ci`, `jobs/{id}/event`, `jobs/{id}/finish`, `jobs/{id}/finish/env`, `jobs/{id}/finish/user` and
  `jobs/{id}/grants*`, and `jobs/runs/approve` (the machine decides each by origin on the bridge, Machine bridge), `schedules`,
  `schedules/{id}`, `schedules/{id}/missed`, `schedule-preview`, `schedule-proposals`,
  `schedule-proposals/{id}`, `pr-triggers`, `pr-triggers/{id}` (`legacy` and `default-base` among them) and `pr-triggers/{id}/reviewers`,
  `pr-trigger-proposals`, `pr-trigger-proposals/{id}`, `pr-trigger-authors` and `pr-trigger-matches` (decided
  there too, `TestMachineSchedulesFromSignedInBrowser`, `TestMachineSchedulesRefusals`; the audit's
  `machine-request` leaves the id out, `machineAuditPath`), of
  the orchestrator's questions `asks`, `asks/{id}/files/content` and `asks/{id}/files/raw` (a review's files, Review
  ask files in files-read.md), `asks/{id}/answer` and `asks/{id}/dismiss` only; `mux-update` (Mux backend update in
  mux.md) and `agent-start-flags` (its tokens for `canGrant` only, else the counts, Extra flags in agents.md);
  `cli-start-mode` (a mode that loosens from a browser signed in here only, The mode of CLI starts in agents.md); of
  these the reads (`machineReadRe`: `gate` (Command gate in mux.md), `asks`, a review's files, `mux-update`, `agent-start-flags`) take `GET`/`HEAD`
  only, the one method check of the allowlist, so a machine's extra flags are never changed from here
  (`TestMachineBackendUpdateAndStartFlags`); `plan-limits` and its `refresh`, `consent` and
  `statusline`, never `report`; `hc/restore-screen` and `hc/layout-source` (their `PUT` from a browser
  signed in where the bridge comes from only, herdr-core restore_screen and herdr-core layout source); `worktree-setup` and its `suggest`, `rerun`, `runs/{id}`,
  `runs/{id}/log`, `proposal` and `proposal/apply` (`TestMachineWorktreeSetupProposal`)),
  hold no `.`/`..` segment, empty segment, `%2F` or `%5C`, else 404
  `machine_route_forbidden` (so never `devices*`, `signins*`, `push*`, `login-links`, `logout`,
  `machines*`, `remote-jobs` (this server's index, Remote jobs index), `alerts*`, `settings*`, a job's other routes; nor plan
  limits' `report`, `TestMachineProxyJobs`,
  `TestMachineProxySetupLimitsUsage`). A `POST jobs/{id}/finish` while this server holds an open
  question to the user about that job of that machine (`ask.Machine`, Orchestrator asks) is 409
  `finish_open_ask` before anything is forwarded (`TestMachineProxyFinishOpenAsk`). Before forwarding it runs `crossSiteRejection` on every method, refuses
  `stream-token` as a navigation, checks a stream's Origin, refuses a view role's writes, caps the
  body (100 MiB for `files/upload`, else the largest other route limit; the machine applies its
  own) and extends the read deadline for a write (a finish's, and the wait for its answer's header,
  to `machineFinishWait`: the repository's teardown runs there first). It removes `Cookie`, `Authorization`, `Origin`,
  `Referer`, `Forwarded`, every `Sec-Fetch-*`, `X-Termote-*`, `X-Forwarded-*`, `CF-Connecting-IP`,
  `X-Real-IP` and the configured proxy client header, sets `X-Termote-Role` from `requestRole` and
  `X-Termote-Origin-Auth`, with `X-Termote-Origin-By` (the Machine bridge entry; neither for a request that
  itself came over a bridge, so nobody approves through two Termotes, `TestMachineRunsThroughTwoBridges`), sends the escaped path to `termote.local-socket`, and passes on only the
  answer headers in `machineResponseKeep` (content type, length, disposition, encoding and range,
  caching and validators, `Vary`, `Allow`, `Retry-After`, `Date` and `nosniff`; never the machine's
  own CSP, whose `report-uri`/`report-to` would send this origin's violation reports to a host it names,
  replaced by the sandbox policy; on a 101 only the WebSocket upgrade headers; a 2xx of `files/raw` gets the
  type this server's own `files/raw` would send, parameters dropped, else `application/octet-stream`,
  `confineMachineImageType`): an allow list, since every header a
  deny list kept missing could act on this origin (`Set-Cookie`, `Service-Worker-Allowed`,
  `Clear-Site-Data`, `NEL`/`Report-To` sending later requests' URLs to the machine's collector,
  `WWW-Authenticate` asking for a password in this origin's name) or navigate the tab (`Refresh`,
  `Location`: Termote redirects on no route a machine serves); no trailer either (`resp.Trailer`
  emptied before `ReverseProxy` announces it and again when the body closes,
  `machineTrailerDrop`: a proxy in front may pass a trailer on as a header); no interim answer (a 1xx but 101, such as 103 Early
  Hints) is passed on (`machineInterimDrop`: `httputil.ReverseProxy` would send one with every header
  the machine gave it, before `ModifyResponse`, and clear this server's own headers, which are put
  back in front of the final answer's); every
  answer but a 101 gets `Content-Security-Policy: sandbox; default-src 'none'` (plus inline style and
  `data:` images) and `nosniff`, so nothing a machine serves runs as a page of this origin. A 2xx of
  `files/html` (exactly `isHTMLPreviewPath`, `machineHTMLPreview`) gets this server's HTML preview policy
  instead, picked from the query this server forwarded (`scripts=1`, the browser's), never from the
  machine, with `Content-Type: text/html` (`; charset=utf-8` only when the machine sent exactly that);
  `securityHeaders` set the same policy without `X-Frame-Options` on that path already, so the
  machine's copy is dropped and the answer carries it once (`machineInterimDrop.dropSame`); a refusal
  keeps its JSON type and `svgPolicy` beside this server's preview policy; the `rootId` its check gave
  goes back to it in the frame's query as it came, and only that machine can check it (Previewing an HTML file in
  [`files-read.md`](files-read.md)). A client asks
  one machine for at most 16 stream tokens per 30 s (4 for the view role; else 429 `busy`): on the machine
  every forwarded token has the same empty device. A machine that cannot be reached answers 502 `machine_offline|machine_unauthorized|
  machine_incompatible` (a changed host key is `machine_unauthorized`); a write the machine took whole
  whose answer never came is 502 `machine_maybe_sent` instead (it may have taken effect: the CLI says
  so and checks before sending again, `TestMachineProxyHeaderWaitAndMaybeSent`); transport errors are
  logged only. Writes are logged `audit: machine-request id method path=<first segment> by`
  (`jobs/*/run/approve` and `jobs/*/run/retry` whole but the job's id, `jobs/runs/approve` whole, `machineAuditPath`). An
  answer's body is passed on as the machine wrote it: the agents CLI checks the pane and job ids in it
  before it prints a command holding one (Agents CLI in [`agents.md`](agents.md))
- **Remote jobs index** (`server/remote_jobs.go`, `GET|POST|PATCH|DELETE /api/mux/remote-jobs`): which pane of
  this server made or started each job its orchestrator owns on a machine (`termote agents --machine`),
  kept in `jobs.json` (`jobFile.Remote`) under the ledger's lock and file rules, at most `maxJobs` rows
  (the oldest goes). The route is the local socket's only (403 `socket_only` elsewhere), a write needs
  the full role, the machine is a stored one (else `machine_unknown`), the job id `validTemplateID`, and
  the owner a pane's activity key here, never one starting `origin:`; the proxy never forwards it
  (`localMuxPaths` keeps it on this server for the CLI, `machineRouteRe` has no such route). It is the
  only source of `jobs --mine`, `wait --mine` and `ask add --job <machine>::<id>` for a machine's jobs:
  what a machine says of a job (`createdBy`, `startedBy`) never adds it to an orchestrator's round
  (`TestRemoteJobsRoute`, `TestWaitMultiMine`). A machine removed (machines reload) takes its rows and
  dismisses the open asks about its jobs (`forgetMachines`); a Zellij group renamed renames the owners
  (`TestRemoteJobsRenameAndForget`). The machine keeps only `origin:<instance-id>` for those jobs, never
  a pane of this server. `GET /api/mux/jobs` also reads the index for a full client's `remoteOwned`
  (`{machine, machineLabel, job, owner}`, the owner resolved in this server's snapshot, a row of a
  machine no longer stored left out), never a view-only one's, and asks no machine anything. A row's
  `finished` note (`PATCH {machine, job, finished}`, same checks as a write, never adds a row nor changes
  its owner) is what this server's CLI last read or wrote there (`noteRemoteJobs`: a job's state, or a job
  left out of the machine's listing, unless indexed after the listing was asked for); a row noted
  finished is left out of `remoteOwned` only, the owner checks above still take it, and a new start
  clears it (`TestRemoteJobsRoute`, `TestJobListRemoteOwned`, `TestAgentsOnMachine`). A job finished on
  the machine by its own agent or the user there stays counted until the CLI here next reads it
- **Disabled machine** (`server/cli_machine_disable.go`, `server/machine_link.go`): `disabled` in its record, set by
  the CLI only (the desktop app runs it). The manager keeps no link for it: reload retires the one it had as for a
  removed record (connections closed, master stopped, none registered since `isCurrent` is false), so no poll,
  retry or proxied request reaches ssh; both routes answer 502 `machine_disabled`. It stays listed as
  `{id, label, status: "disabled"}`, and its jobs and open asks stay, unlike a removed machine's
  (`TestMachineDisabledServer`, `TestMachineDisableEnableCLI`). Reloads run one at a time, each reading the store itself, so an older
  list is never published over a newer one and an enabled machine gets its link after the old one's ssh stopped; a
  poll of a retired link keeps and notifies nothing (`TestMachinePollRetired`). The store is changed under its
  lock (`changeMachines`, `TestChangeMachinesConcurrent`). `disable` and `enable` fail when a running server refuses,
  does not answer the reload or cannot be reached, and take an id as an id only, never as a label
- **Machines list** (`server/machine_routes.go`): `GET /api/mux/machines` (same-site read, every role)
  → `{machines: [{id, label, status, version?, groups?}]}`, `version` an online machine's Termote release
  from its server's own `health` (`versionRe` only; cleared when it goes offline, read again by the poll after
  a new connection; never the bridge's greeting, whose binary may be another install), groups cut to group/tab/pane ids and names and the
  agent's name, status and since (no title, process, metadata or path); never an alias, user or
  path. The snapshot carries `machines: [{id, label, status}]` and `caps.machines`. Listing keeps
  every machine's snapshot polled (`peek=1`, as view) every 5 s (Windows 15 s) for 60 s, or always
  with Web Push; a failed poll only changes the machine's status. `POST /api/mux/machines/reload` is
  the local socket's only (403 `cli_only` otherwise, with or without sign-in). `POST
  /api/mux/machines/retry` (`writeGuard`'s same-site JSON, `requireWriteRole`, a 1 KiB body `{id}`, the whole body: `decodeJSONMax` refuses anything after the value but
  whitespace) only
  tries a stored machine once, whatever its backoff: the health check and one bridge connection, closed
  at once, up to 15 s; it reads no snapshot and never writes the one other clients see, and a record
  removed or replaced connects no more: its link is retired before reload closes its connections (one made
  meanwhile is closed), and the ssh dialer starts no ssh for it, registers a master only for the stored
  record (checked under its lock), reuses a master only for the record that started it, and forgets or idles a
  record's own master only, never its replacement's; the janitor stops an idle master under the link's
  lock, so a request that begins meanwhile waits and starts its own; a retry always compares the
  apiVersion itself; the health check's connection is tracked like any
  other, a dial still waiting for the bridge's greeting ends when its link retires, a retired link records no failure, and a wait for another request's master start ends with the
  request (`TestSSHDialerRetiredRecord`,
  `TestSSHDialerReplacedRecord`, `TestSSHDialerRetiredWithoutMaster`, `TestMachineManagerReloadReplacesMaster`,
  `TestMachineLinkRetired`). It names no alias, user or path, adds or changes no machine, and answers `{status}` only (that try's own), an
  unknown id 404 `machine_unknown`; it is this server's own route, never forwarded to a machine
  (`machineRouteRe`). ssh's stderr goes to the log only (`logSSHStderr`), on a change of status, at most
  every 10 minutes while it stays, and after a retry (`TestMachineRetryRoute`,
  `TestMachineLinkRepeatedFailureLog`). Web Push events of a
  machine's agents go to this server's subscriptions with `machineId` (panes keyed `<id>/<paneKey>`,
  the topic too)
