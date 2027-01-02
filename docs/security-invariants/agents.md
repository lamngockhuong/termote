# Security invariants: Agents

Part of the [security invariants](README.md): agent status, overview, subagents, starting and resuming agents, usage, prompt templates, tasks and review comments.

- **Agent activity** (`server/agent_activity.go`, `GET /api/mux/activity`): the tracker is fed
  only by snapshot reads that already run (the snapshot route, a stream attaching, the push
  watcher's tick, and `server/agent_activity_follow.go`: after `agent/message` or `agent/start`
  succeeded, a peek of the snapshot, which makes nothing, every 2 s while that agent works, one
  loop for every followed pane, each let go once it stops working, shows no work within a minute,
  or after 2 h; the same loop reads while a wait is held, see Held waits); the tracker never reads tmux, Herdr or Zellij itself and never runs a command, so
  `/activity` costs no mux call. The one change recorded without a read: after `agent/answer`
  answered 204 (the screen moved on), `leftDialog` moves that pane, only if the tracker shows it
  `blocked`, to `working` with a `blocked` → `working` event, and makes every read begun before
  it stale, so the next read showing it blocked (the next question, another tab, a new dialog)
  records a new dialog for `agents wait`; a refused answer records nothing. Each read takes a generation number before it starts and a read
  that finishes after a newer one changes nothing (no false change). `observe` copies the
  snapshot and gives every agent a new `AgentInfo` before setting `since`/`sinceFirstSeen`, so
  Herdr's cached view (shared with streams) is never written; the snapshot gains `serverNow`.
  Statuses are folded with the push watcher's rule (`foldPaneStatus`) and keyed by `paneKey`;
  a group keyed by tab index (psmux, tmux without window ids) is forgotten, without events, when
  its tabs change, and a Zellij rename from Termote moves the group's prefix (`onRename`).
  Memory: 500 events, one state per pane with an agent. The route: `requireMethod(GET)`,
  `crossSiteRejection` (`Sec-Fetch-Site: none` included, as the snapshot), `after` a
  non-negative integer (else 400 `invalid_after`); a cursor past the latest or before the
  oldest kept event answers the whole ring with `reset`. It returns ids, keys, agent names and
  statuses with times, which the snapshot already gives a view-only client, so view-only may
  read it; nothing from a transcript or a screen. **Unseen turns** (tmux, Zellij, Herdr; never
  hc, which keeps `herdr.seen`; the flag comes from `m.Name()` when the tracker is made, never from
  `snap.Backend`, empty at `observe`): a turn that ends (`working` → `idle`, Herdr's `done`) with no
  viewer since the previous fold is kept unseen and annotated `done` on the copy; once seen, Herdr's
  own `done` reads `idle`. It is an annotation only: no event, `since` unchanged, the push watcher
  folds the raw statuses. Two more inputs, both counts and no command: a full stream's `visible`
  frames (`activityWatch`, one per stream, flipped only when its value changes and counted out at
  the stream's end; tmux by group, the stream showing its session's current window; Herdr and
  Zellij by pane), and the snapshot's unexported `viewers`, filled by the mux's own read (below).
  Memory: one viewer entry per stream, so no more than the hub allows, dropped once no stream
  holds it and a fold passed its last sighting; a Zellij rename moves the key of every stream's
  watch, off screen as well as on, until the stream ends.
  **Native viewers** (`server/native_viewers.go`): tmux runs `list-clients -F
  #{client_pid}:#{client_activity}:#{window_id}` through argv (`tmuxCmd`), never a shell; a client
  whose pid is a terminal Termote runs (`ownTerminals`, filled by `startTerminal`) or with no key
  for 5 minutes (`nativeViewerIdle`) is left out; psmux is skipped. Zellij reuses its
  `list-clients`, leaving out Termote's clients (its own and those closed a moment ago) and every
  client of a session whose slot is held (a client starting), and counts every pane of the tab
  holding a client's pane (`panesOfTabsShowing`); sessions are listed 4 at a time. A
  failed listing counts no one and is logged once until it works again. No pid, tty or client id reaches the snapshot JSON (`viewers` is unexported)
- **Held waits** (`server/agent_activity_hold.go`, `GET /api/mux/activity/hold`; the CLI's side
  `server/cli_agents_wait_hold.go`): between two polls `termote agents wait` asks the server to hold its
  request until what it waits on may have changed. Only a request on the CLI local socket is answered:
  over TCP, the desktop socket or the machine bridge the route is 404, so no browser, paired device or
  other Termote can hold a connection with it. It is a read (`requireMethod(GET)`) that decides and
  returns nothing but a mark, 128 bits of a SHA-256 over the activity's number, the panes' agents and
  statuses, the background work and the dialog the screens of the named panes and jobs show, the
  ledger file's time and size, and whether the server still judges each named job's turns
  (`checkPendingNow`, the jobs route's own `checkPending`: Automation and the approved check commands
  are not in the ledger); a random word of this server's run is in it, so a mark never outlives a
  restart. No name, text or path is returned, no prompt id is issued, and no git read is queued.
  Bounds: at most 32 requests held or reading their mark (429 past it, before any read, and the wait
  polls), 64 panes and jobs named, 25 s a hold, under `requestReadTimeout`. A mark's reads that a slow
  backend keeps never keep the request past its end or the server's stop; they keep its slot until
  they end, so they stay bounded too. However many are held, the backend's snapshot is read by the
  follower's one loop, a peek that makes nothing every 2 s, which ends with the last hold; a failed
  read answers the holds at once. A client that leaves frees its hold, and the server's shutdown ends
  every one (`RegisterOnShutdown`), so none holds `srv.Shutdown`. The CLI takes each mark before the
  poll that follows it, so a change that poll missed ends the next hold at once; only its polls say
  what ended. It never polls sooner than every 2 s, and polls that often a server that answers 404 (an
  older one) or refuses, and every machine.
- **Agent overview** (`server/agent_overview.go`, `GET /api/mux/overview`): `requireMethod(GET)`,
  `crossSiteRejection`, `requireAgentRead`; internal errors are logged only. It summarizes the
  panes with an agent in the activity tracker's last snapshot (64 at most) and never reads the
  panes itself: per pane only `AgentSession` and the transcript's tail, through the Chat view's
  read cache (`readCached`), 4 at a time within 3 s (late ones answer `unavailable:
  ["transcript"]`); the whole read is shared for 2 s. A transcript that only grew is read on from the
  rows remembered of it (`server/agent_tail_memo.go`, in memory only, capped by `tailRowsMax` and
  `tailRowsTotal`), and must give the page `readTail` gives: every byte the kept rows were decoded from is
  hashed again before they are used (`tailSums`), so a file cut short, written over or changed in place (a
  secret masked at the same length) is read again once it grows, and rows of a failed read are not
  kept. On Herdr the pass takes the sessions from one `agent.list`
  (`sharedSessions`, `ListAgentSessions`), read anew each pass, never from the snapshot cache, and used
  for `agentCacheTTL` (500 ms) from before it was asked, no longer than any cached lookup;
  `AgentSessionNow`, what every write checks, never answers from it. `menuBlocked`'s pass makes an
  `agent.list` of its own (`ListAgentStates`: agent, status, session id and target, no process looked at)
  and keeps none of it but the key of its check (see [`agent-chat.md`](agent-chat.md)). It returns ids, the last assistant text
  (280 runes, never a tool result, never a sidechain row), the last row's time, the context size,
  window and share (Claude: tokens and model; Codex: its `token_count` rows; OpenCode: the tokens
  and model id of the last settled answer, the window only when the service's `/api/model` lists
  that provider and model, for the session's directory or, when the session cannot be read, the
  service's own list; else no share), and a branch and
  changed-file count, and the signed `cursor` of the transcript read (the session the card sums
  up, which its Stop sends to `agent/interrupt`; the same cursor the transcript route gives every
  role); never a cwd, a root, a transcript path or a file name. The Claude window comes
  from the transcript's last model row (`claudeModels`: the same file `Locate` found, opened
  nonblocking, scanned forward from where the last scan ended, lines over 64 KiB skipped
  undecoded; only the model id is kept), else from the agent process's argv (`--model`),
  read with the process during the walk that finds it (`claudeProcOf`); only the window is kept,
  argv is never returned or logged. `accounts` are the
  Codex rate limits (`primary`/`secondary`, `plan_type`) of the `token_count` rows already read,
  keyed by an HMAC of the `CODEX_HOME` with the process-lifetime cursor key (`accountKey`, 12 hex),
  never the path; `limit_id`, `credits` and the rest are not sent; merged per request with the plan
  limits' accounts (Claude and Codex, see Plan limits), whose `email` a view-only client never gets.
  A Claude pane gets the `accountKey` of its config dir's account (`claudeAccountKey`, prefix
  `claude-dir`) only when that account is in `accounts`. The panes' summaries read no file beyond
  the transcript and, for a Claude pane, the settings that set its auto-compact window
  (`claudeSettingsLayers`: `<claudeDir>/settings.json`, `<cwd>/.claude/settings.json` and
  `settings.local.json`, absolute paths only, the cwd from the transcript row, opened nonblocking,
  regular files of at most 1 MiB; only the window is kept, nothing of them is returned or logged) and
  `CLAUDE_CODE_AUTO_COMPACT_WINDOW` from the process's environment, read with the process during the
  walk (only that value is kept), and nothing is written; the logins plan limits read are read only after the
  consent, outside this request, and only for a request with `?limits=1`. `?only=accounts` (the plan limits chip while
  the overview is closed, `server/agent_overview_accounts.go`) passes the same guards and email rule and
  answers `panes: []` with the accounts of the last read of every pane, which it makes again once that is
  a minute old (`overviewAccountsEvery`; a read that left a transcript unread is made again sooner, 3 times
  at most until one is whole); any other value of `only` is ignored, and `?pane=` wins over it. `?pane=<id>` (the header's usage chip) reads
  that pane alone and queues no changes for it; `sessionUsage` (a session's token total, its
  subagents' share and the estimated cost) comes only from a background worker that reads one
  session at a time as `GET .../agent/usage` does (see Agent usage and cost), every 15 s at most,
  kept 5 minutes after last asked; the request never waits for it; only an id the last snapshot shows with an agent
  gets a read and a cache entry, any other answers `panes: []`, so an arbitrary id costs nothing. Changes never run git in the request: a background worker reads one pane at a time
  through `paneRootForRead` (the Files gate: `Caps().Files`, `f.dirs`, `paneRoot`), uses a status
  the Changes view just read, else runs `gitStatusArgs` as a `tryOnly`, `noBackoff` heavy call,
  which returns `errGitBusy` instead of waiting for a slot and never backs the root off; results
  live 30 s, unasked ones 5 minutes. That worker calls `PaneDir` on the backend. A view-only client
  gets the same summary (the snapshot already names the agents) but no branch or count for a
  root `viewHidesRoot` refuses (no repo, a home dir or one above), as Files. The PWA shows the
  last text, the branch, the model, a Codex plan and an agent name it does not know (Herdr reports
  its own; the card and the activity log) with every C0/C1, bidi (U+061C included), line or
  paragraph separator and invisible character (zero-width space, soft hyphen, invisible operator,
  Hangul filler, tag character) as `⟨U+XXXX⟩` (`visibleUnsafe`, `pwa/src/utils/unsafe-chars.ts`). Group, tab
  and session names, which any process in a pane can change (`tmux rename-window`), are shown the
  same way wherever they appear as text or a tooltip: the overview's cards, its queue and the
  activity log, the sidebar (rows, group headers, the collapsed rail, the current session), the
  session tabs, the header, the session chip, the Chat view's header and the confirmations that
  close a session or a group; a rename field keeps the name as it is. So are a pane's label (an
  agent's name or the pane title, which any program sets with an escape sequence) in the pane
  strip, the Chat view's header and the close-pane confirmation, a pane's name (pane strip, a
  one-pane tab's row, the Chat view's header), the Herdr metadata chips (pane strip, tab rows,
  group headers), and a branch name in a worktree group's header and the Changes header.
  What a job holds is shown the same way, though the ledger strips those characters on the way in
  (an older file may still hold them): its title on its Plan card, its row of the Finished table, its
  details panel and that panel's title (an `aside` or a `Sheet`), and on the card of the agent whose
  pane works on it; its branch, folder, prompt, note, history text and the commands answered under a
  grant in its details (a view-only client gets the brief fields only, and its cards open no
  details). An agent's card names only an active job whose agent is still in that pane
  (`pwa/src/utils/job-of-pane.ts`: never `gone`, so a `%N` tmux reused after a restart never shows
  another agent's job; of two, the one changed last).
  For a pane whose snapshot shows Claude Code `working`, the overview also reads its screen through
  the prompt route's capture cache (`paneBackground`, inside the same bounded parallel reads) and
  sends `background`, the work its working line says it only waits for, never any other screen text;
  the card then shows no Stop. A view-only client gets `cursor` and `background` too: the transcript
  route gives it the same cursor (paging needs it) and `agent/prompt` the same activity line, the
  card shows the background work to it, and `agent/interrupt`, the one route that takes the cursor
  to act, is `requireWriteRole`.
  For a pane the snapshot shows `blocked`, it reads the open dialog the same way (`paneWaiting`,
  `server/agent_waiting.go`: the capture cache, OpenCode's pending requests, or the question held for
  Claude Code's hook), 4 at a time beside the transcripts and within the same 3 s, and sends `waiting`: a kind, the tool, and one line of at most 200 runes (the
  command, the file, the question or the folder to trust). It issues no promptId, records nothing and
  answers nothing. A view-only client's is made from `viewCard`, so it holds the tool or the question's
  title and never the command, the file or the folder; `handleOverview` picks it by role, as both come
  from one shared read. The PWA shows it with `visibleUnsafe`.
- **Plan limits** (`server/plan_limits*.go`, `server/statusline.go`, `server/cli_statusline.go`,
  `GET /api/mux/plan-limits`, `POST /api/mux/plan-limits/{refresh,consent,statusline,report}`): the
  rate limit windows of the Claude and Codex accounts of the server's machine, sent in the overview's
  `accounts`. Another Termote reaches every route but the report (the Machine proxy forwards the GET,
  `refresh`, `consent` and `statusline`): its full client could read the same files in a terminal of
  this machine. Turning the consent or the status line on must come from a full browser signed in
  (`planMayChange`, which is `canGrant`): here a password session or a paired device; over the bridge
  `X-Termote-Origin-Auth` `password` or `device`. Anything else is 403 `plan_limits_browser_only`:
  the CLI over the local socket (so an agent in a pane) or Basic auth, a server without sign-in, and
  through another Termote its CLI, Basic auth, a server without sign-in there or an older Termote naming
  no origin. Turning either off is any full client's, those included (`requireWriteRole`; a view-only
  one never): it only narrows what is read and puts settings.json back. This is the user's say given in
  the PWA, not a wall against a process of the same OS user, which can pair a device
  (`termote pair`) or set a new password and sign in as a browser, as with job grants; such a process can
  read the sign-in files directly anyway. The CLI never needs these routes: `start --fresh` and `uninstall` remove the consent file
  (`revokePlanLimitsConsent`) and `uninstall` puts the status lines back (`restoreStatuslines`) on
  disk, and `termote statusline` only posts the report. The report may carry a session's context
  (`context`: a session id, its tokens, `used_percentage` and model window, all range checked, else
  the whole report is 400), kept in memory for 10 minutes per session, at most 256 sessions; it only
  changes the context share the overview shows for that session, never an account. The GET's `full` is `planMayChange`;
  `browserOnly` marks a full client that is not a signed-in browser (a server without sign-in, the CLI,
  or through another Termote one of those there): the PWA lets it turn things off only, and says why. The paths, and the overview's emails, go to a full client here (the CLI
  included) and through another Termote to a browser signed in there only (`planMaySee`), in the GET and in
  the `statusline` POST's results alike, which name a dir by its key only otherwise, also when another
  Termote's CLI turns the status line off (`TestPlanLimitsStatuslineOffHidesPaths`); a refresh is
  any full role's. The GET is `requireMethod(GET)`, `crossSiteRejection`, `Cache-Control: no-store`;
  every POST is `writeGuard`, `requireWriteRole`, a body limit (4 KiB, the report 16 KiB), errors as
  `codedError` codes (`plan_limits_off`, `plan_limits_throttled`, `plan_limits_statusline_*`,
  `plan_limits_too_large`, `plan_limits_failed`, `plan_limits_browser_only`); an OS, HTTP or provider text is logged only.
  - Consent: off by default; only a signed-in full browser turns it on (`planMayChange`), in the PWA after a dialog listing every
    place below and the risks. It is `<stateDir>/plan-limits/consent.json` (`writeStateFile`):
    `enabled`, `at`, a random salt and the HMACs of the confirmed pane directories, never a path; who
    changed it goes to an `audit: plan_limits_consent` line, never into the file. Off forgets every
    confirm and every reading, but keeps when each account was last asked, refreshed and told to
    wait: turning it on again asks no provider within 15 minutes of the last request, and an answer
    that arrives after the consent was taken back is dropped. `start --fresh` and `uninstall` remove the file (`revokePlanLimitsConsent`);
    `uninstall --purge` removes the state dir.
  - Directories come from the server only, never a client: the default ones (`CLAUDE_CONFIG_DIR` and
    `CODEX_HOME` of the shell running `start`, saved in the config; else `~/.claude`, `~/.codex`) and
    the ones the panes' agents run with (`AgentSession.ClaudeDir`, a Codex process's `CODEX_HOME`),
    kept in a registry of at most 16 for 24 h. A process in a pane can name any directory, so a pane
    directory is read only after the user confirmed it on its own (`consent.dirs`); until then the
    GET lists it as pending, its path to a full client only. A client confirms by account key, never
    by path. Absolute paths only; UNC and device paths are refused.
  - Where a login is read, and only there: Claude `<dir>/.credentials.json`
    (`claudeAiOauth.accessToken`, `expiresAt`, `subscriptionType`); on macOS first the Keychain item
    `Claude Code-credentials` (suffixed `-<8 hex of sha256(CLAUDE_CONFIG_DIR)>` for a dir other than
    `~/.claude`, account `$USER`, an overflow item `…-overflow-a|b` decrypted with AES-256-GCM under
    the key the first item holds) through `/usr/bin/security find-generic-password` by argv with a
    5 s timeout, a refusal or timeout reading as `unreadable` and never retried until a refresh
    (an unreadable or refused file: until its mtime changes);
    the email from `oauthAccount.emailAddress` of `<dir>/.claude.json` (`$HOME/.claude.json` for
    `~/.claude`); Codex `<CODEX_HOME>/auth.json` (`tokens.access_token`, `tokens.account_id`, the email
    and plan from the unverified claims of `tokens.id_token`). A login in Codex's OS keyring reads
    as absent. Files are opened through `os.Root` of the directory with its symlinks resolved first
    (a symlinked `~/.claude` reads; a symlink inside pointing out is refused), nonblocking, regular
    files only, at most 64 KiB (`.claude.json` 16 MiB, only the email decoded).
  - The token is read again for each request and dropped after it: it goes in `Authorization` to
    `https://api.anthropic.com/api/oauth/usage` or `https://chatgpt.com/backend-api/wham/usage`
    (fixed in the code), with a client of its own: 10 s timeout, no redirect followed, 64 KiB answer
    at most, the default TLS; never into a log, an `audit:` line, argv or a response. Termote never
    renews a token and never writes a login file: an expired `expiresAt` sends nothing; a 401/403 reads
    as `expired` and sends nothing again until the login file's mtime changes or a client refreshes;
    a 429 waits `Retry-After`, 5 minutes at least. A provider is asked only when a client that shows the
    limits asks for the overview with `?limits=1` (the PWA sends it only while Settings > Usage > Plan limits is
    not off, from a visible page; the sidebar chip polls nothing while off), every 15 minutes per
    account at most (`planRefreshEvery`); any other read of the overview, and the GET, get only what is
    kept. `?only=accounts` changes neither rule: it only leaves the panes out. A `?limits=1` read also gets `accountsLoading`, the agents (`claude`, `codex`) of the accounts
    a provider is being asked for at that moment, nothing else (no key, path or email); the PWA then
    reads the overview again within 1 s instead of a poll later, asking nothing new (a read in flight
    is not started twice), and shows a loading frame only for an agent with no account yet. Turning the consent on starts the first reads; a refresh reads each account once a minute at most.
    A read scheduled before the consent was taken back reads nothing (`mayRead`). Account keys are
    HMACs with the process-lifetime key, never a path; no response carries a token or an account id;
    the email goes to a full client of this server, and through the machine bridge only to a full role
    whose origin is a browser signed in there (`password` or `device`, `planMayChange`, as for a consent
    or status line change), never to a view-only one, nor to the other Termote's CLI (`socket`), Basic
    auth, a server without sign-in there (`none`) or an older Termote naming no origin. A model or label a report names is shown through `visibleUnsafe`. `start`
    keeps the saved default directories when its shell sets neither variable.
  - Status line: a Claude dir whose status line reported within 30 minutes is not read through the API.
    The PWA (full client, native server only, an install `installKind` calls release, homebrew or checkout:
    `settingsMayRunExe`)
    puts `'<stableExe>' statusline` in `statusLine.command` of the default Claude dir's `settings.json`
    and of pane dirs the user confirmed (an unconfirmed key is ignored); what it replaced is written first to
    `<stateDir>/plan-limits/statusline.json` (`writeStateFile`), verbatim. Only the `statusLine` key
    changes, the other keys keep their order; a symlinked `settings.json` has its target written,
    through a temporary file in the target's directory renamed over it, its mode kept, after checking
    the file did not change since it was read (3 tries, then `plan_limits_statusline_busy`); a first
    copy is kept once as `settings.json.termote-bak` beside the target, never used to restore and
    deleted when the original is put back and the questions hook's manifest no longer lists the dir (it
    may hold the user's secrets); the manifest keeps the
    original without HTML escaping, so it comes back as written; an unreadable file or a
    `statusLine` in an administrator's `managed-settings.json` is refused. Removing it (the PWA,
    `termote uninstall`) puts the original back only while `statusLine.command` is still the one
    installed; one the user changed since is left alone. A command that already runs a Termote hook
    is never saved as the original. The hook runs the user's command from the manifest with the same
    stdin through `/bin/sh -c` (Windows: Git Bash, else `cmd /c`) with `TERMOTE_STATUSLINE=1` (a
    hook seeing it prints an empty line), keeps its output and exit status, ends the command and what it
    started when the command returns or the hook ends, killed included (Unix: it runs in the group of a
    `/bin/sh` guard that kills that group at end of file on a pipe only the hook writes; Windows: a
    kill-on-close Job Object, the command started suspended until it is in the job), and sends only the
    normalized windows and the session's context share over the local socket within 150 ms, never
    loading the config (no password read) and never over TCP. `POST /api/mux/plan-limits/report`
    answers 404 off the local socket, and keeps the windows only for a directory the manifest lists: no
    account comes from it alone. The context part is not held to the manifest: any process of the user
    can send one for any session, which only changes the context share the overview shows.

- **Pending work** (`server/pending_work.go`, `server/agent_wakeup.go`, `GET /api/mux/pending-work`):
  `requireMethod(GET)`, `crossSiteRejection`, `requireWriteRole` (a view-only device gets 403), `no-store`;
  read only: it starts, resumes and creates nothing, and nothing comes from the client. Asks that come together or
  within `agentCacheTTL` share one read, bounded by `muxTimeout`. The answer is `pending`, a `reason` out of the fixed `job`, `check`,
  `wakeup` and `background`, and an `until` time: never a pane, workspace, job or session, their count
  included. Only this server's own: `machineForbidden` refuses it over the bridge, whatever the
  role, and the machine proxy does not forward it. `job` is `nextDispatch`, the dispatcher's own choice
  (approval, order, asks, chains), so what it says cannot differ from what would start; nothing that waits
  for the user counts. Internal errors are logged only. The wakeup is read from the pane's own Claude Code
  session in the same scan, limits and open as its subagents (below): only the main chain's whole rows,
  only the answer's `toolUseResult.scheduledFor`, an integer no earlier than its row and at most 65
  minutes after it, anything else none; it counts until 5 minutes past its time. The text of a prompt or an answer is
  never kept. How long the computer is held is the desktop app's to bound (Desktop keep awake).

- **Agent subagents** (`server/agent_subagents.go`, `GET /api/mux/panes/{id}/agent/subagents`):
  `requireMethod(GET)`, `crossSiteRejection`, `requireAgentRead`; internal errors are logged only.
  Only the pane's own Claude Code or OpenCode session (`AgentSession`, as the transcript): another
  agent, no transcript or no subagents directory answers `{nodes: []}`. Nothing comes from the client but the
  pane id. `commands` lists a Claude Code session's background commands still running
  (`server/agent_bg_commands.go`), with or without a subagents directory: read in the same scan and
  limits as the ends, and once, when that scan starts over, from at most 64 MiB before the tail it reads
  (`bgHeadMax`, the same file through the same open; the ends there kept only for those commands),
  only from whole rows (never from a line cut to its head) that are not sidechain;
  a Bash call answered with `toolUseResult.backgroundTaskId`, a Monitor with its `taskId` and `timeoutMs`,
  a Workflow with `local_workflow`/`async_launched`; ended by the task's `queue-operation` notice or a
  TaskStop/KillShell answer. Task ids must match `^[A-Za-z0-9_-]{1,64}$`; each is sent as its id, kind
  (shell, monitor, workflow), start time and a title (the call's description, else its command's first
  line, else the workflow's name: space collapsed, 200 runes at most). The title comes from the tool
  call's input, which the transcript leaves out for a view-only client (`viewTranscript`), so that
  client gets every title empty, running and ended (`viewSubagents`, on a copy: the tree is shared by
  every client through the cache; `TestSubagentCommandTitlesHiddenFromView`), with the id, kind,
  status and times. Through the machine proxy the machine leaves them out by the role it is sent, so
  one older than this rule still sends them until it updates. 500 are kept per session, the newest 50 running sent. `ended` lists the
  last 10 to end, with the status (`done`, `stopped`, `error`) and the end time read from the same
  rows (normalized, never passed on as written). The directory is
  `projects/<proj>/<sessionId>/subagents` under the resolved `claudeDir`,
  only when `Locate` resolved the transcript to `projects/<proj>/<sessionId>.jsonl` there; it is opened
  through `os.Root` with every step checked by `Lstat` to be a plain directory (a symlink or a junction
  is refused even when it stays inside), and the opened root must be the directory checked. A file is
  read only when its name matches `^agent-[a-z0-9]{1,64}\.(jsonl|meta\.json)$`, the listing says it is
  a plain file and the opened file is the one listed; meta files over 64 KiB are not read. Ends come
  from the transcript's `queue-operation` rows: the first read takes its last `agentTailMax` bytes,
  later ones go on from the offset kept per session (the same file identity, at most
  `agentForwardMax` behind), so the whole file is never read again; only the first 64 KiB of a line is
  kept, matched by pattern, never decoded. A subagent's own file is read for its first line (1 MiB at
  most) and its last 256 KiB, and a meta file is read, again only when its size or mtime changed;
  every file is opened nonblocking. The overview reads only the new transcript rows, the listing, and
  the meta files and file tails of subagents with no end (the same checks and cache). A meta file's
  `stoppedByUser: true` (Claude Code's stop of background agents, which writes no end row) ends the
  subagent at the meta file's mtime unless an end row comes later or its file is written more than
  30 s after it. Its `finished: true` (Claude Code's end of any subagent, a foreground one included,
  which writes no end row) marks it done at that mtime unless an end row says otherwise or its file
  is written more than 30 s after it. A last complete line of its own file that is a user row whose
  only text starts with `[Request interrupted by user` (Claude Code's interruption of a foreground
  subagent, which writes neither an end row nor a meta file) stops it at that row's timestamp until a
  later line comes. Only a `queue-operation` row with a `<task-notification>` counts as the transcript
  reporting ends; without one in a read from its start, a subagent quiet 10 min is guessed done.
  OpenCode (`server/agent_opencode_subagents.go`): only through the service (see OpenCode service
  client), never a file: the children of the pane's own session (`GET /api/session?parentID=<id>`,
  the id checked as the pane's session is, at most 200 in all) and their children, no deeper; a
  session is kept only when its `parentID` is the session it was listed for and its id matches
  `^ses[A-Za-z0-9_]{1,64}$`. Running is the shared `session/active` read; else `outcome`. Its last
  tool name and the tokens of its last answer come from its last 10 messages (a page over 24 MB
  is asked again for 1, still up to 24 MB); the type and title are cut as Claude's. What was read of a subagent that
  does not run is kept 10 minutes by its id and its `time.updated` (and the list's limit), so a
  finished one is not read again; a running one is read on every tree read (shared for 2 s).
  Grandchildren that cannot be read are left out and the tree marked truncated. No service found
  answers `{nodes: []}`; a service that refuses or fails, 404 with nothing of its words.
  A Claude Code subagent's own conversation (`server/agent_subagent_transcript.go`, `GET
  /api/mux/panes/{id}/agent/subagents/{agentId}/transcript`): `requireMethod(GET)`,
  `crossSiteRejection`, `requireAgentRead`, then a view-only client is refused (`view_only`, 403): the
  task a subagent is given and the report it ends with are plain text in its file, where in the
  session's transcript they are an Agent tool call's input and result, which `viewTranscript` leaves
  out. The client sends only `agentId`, which must match `^[a-z0-9]{1,64}$` (else 400
  `invalid_request`); only the pane's own Claude Code session (another agent, or none left in the pane:
  404 `session_not_found`; a 404 without a code is a server without the route). The file
  `agent-<agentId>.jsonl` is never opened by a path: it is `Lstat`ed inside the `os.Root` of
  `openSubagentsDir` (the same directory checks as the tree), opened in that root nonblocking and kept
  only when it is a plain file and `os.SameFile` with what was `Lstat`ed, so a link, even to another
  subagent's file, and a file swapped between the two are refused. Every failure to find it (no
  transcript, no directory, a link at any level) is 404 `session_not_found`, answered before the read
  waits for a `transcriptReads` slot, so an id with no file costs no slot. The read is the transcript's
  own (`readJournal`: tail, `cursor`, `before`, the read cache keyed by the subagent, the file identity
  and its size, so the read made when the subagent ends is never a page cached before its last lines);
  its cursors name the session and the subagent, so neither the session's transcript nor another
  subagent's continues from one. Rows marked `isSidechain` are shown only here; the session's transcript
  still leaves them out. There is no image route and no file link for a subagent's conversation
  (`files/mentioned` still compares a path with the pane's own agent transcript only). `Cache-Control:
  no-store`; internal errors are logged only.
  Memory: per session asked for in the last 10 minutes, the ends, meta and file facts of the subagents
  listed. Limits: 200 nodes (the newest), 4 levels, a parent loop dropped, `truncated` set. It
  returns agent ids, the type, the description (200 runes), status, times, the last tool's name and
  a token count;
  never a prompt, a tool input or result, a path or a file name, so view-only may read it; the PWA
  shows the type, the description and the tool's name through `visibleUnsafe`, in the overview's card
  and in the Chat view's strip of running subagents. The
  newest write of a running subagent becomes the overview's `lastTs`
- **Starting an agent** (`POST /api/mux/panes/{id}/agent/start` `{kind}`, `GET` of the same path,
  `server/agent_start.go`, `caps.agentStart`: Herdr ≥ 0.8.2 from the subscription's `ping`, on
  every OS; `caps.agentStartCodex`: also Codex has a Chat view on this OS, `codexProcSupported`):
  `writeGuard` (same-site JSON), `requireWriteRole`
  (a view-only client gets 403 `view_only`, also on `GET`), 64 KB body (`agentMessageBody`). Only `kind`, an optional `prompt`
  and an optional `job` (the job the start is for; Job issues) are decoded (`claude` → no arguments, `codex` →
  `--no-daemon`, `opencode` → `--session ses_<26 random base32>`, a new id the server makes for
  each start (`rand.Text`), so the pane has a session to show from the start; else 400 `invalid_kind`; the prompt goes through
  `cleanText` and `agentMaxText` as a message's text (413 `text_too_long`; empty once cleaned →
  400 `invalid_request`), and absent (`termote agents start` without one) means none. From the CLI
  (`cliRequest`) a prompt whose text, after any blank, starts with `!` is refused with 403 `shell_refused`
  before anything is typed or written, as a message is (`shellEscape`; `termote agents start` refuses it
  before it makes a tab or a worktree), and every start the CLI asks for is logged as `audit: agent_start`
  (pane, kind, the prompt's SHA-256 and length, never the prompt, started, by, peer_pid;
  `TestAgentStartFromCLIRefusesShellEscape`); the PWA's user may still start with one. The PWA's start composer
  (every backend with `caps.agentStart`, `pwa/src/components/start-composer.tsx`, never on a view-only
  device; the PWA has no start without a message) sends the first
  message's text as `prompt`; a message with images starts without it, as does one refused with 409
  `prompt_unsupported_shell` (sent again without `prompt`, nothing was typed) or answered without
  `prompt: true`: Claude Code then gets it through `agent/message` once its empty conversation has a
  cursor and no dialog is open, taken from the start record once so it is never sent twice (a leading
  `!`, a shell command once in its input box, is confirmed first, as in the Chat's composer); Codex and
  OpenCode take no message before their first, so the PWA only shows it with Copy for the terminal.
  A refused start, one that ends before the agent read it (a declined trust dialog), or a failed send
  puts the text and images back in the pane's draft (a message left for the terminal never); `codex` where Codex has no Chat view
  (`codexProcSupported` false) → 501 `unsupported`, checked before the pane is resolved, nothing
  sent to Herdr; the PWA then offers only Claude Code); arguments and the Herdr alias
  (`termote-<kind>-<8 hex>`, one retry on `agent_name_taken`) are the server's. The pane is
  resolved (`requirePane`) before the pane lock, the one message/answer take, so the locks map
  holds only existing panes (404 `not_found`); the lock is waited for as theirs is (409
  `input_busy` past it, nothing sent). Under it: a start of this server still running
  there → 409 `starting`; the pane must be an idle shell (`paneIdleShell`: one foreground
  process, the shell, leading its group, a `knownShells` name, shared with the PWA through
  `server/testdata/known-shells.json`), read again every 250 ms for 1.5 s, else 409 `pane_busy`
  with nothing sent. On Windows the shell must also have no child process (Toolhelp32 snapshot,
  `procChildrenFunc`; a snapshot error fails the start): Herdr there reports as foreground only
  an agent it knows, else the shell, never `ping`, `nvim` or a nested `cmd`, so without this a
  busy pane would read idle and the `C-c` below would kill the program (Herdr's own
  `available_pane_shell` rule); Linux and macOS keep the rule above; `agent.get` on the pane id: Herdr holds a start pending until its deadline
  even when the command failed at once, and lets an expired one go only when it is read (this
  read does), so one still held → 409 `start_pending` with nothing sent; then `C-c` (clears half-typed text, a `PS2` line, a heredoc, a `read`),
  200 ms, the idle check again, polled like the first (the prompt it redraws can run `git`, a child that reads busy on Windows; 409 `pane_busy`), then `agent.start` with `timeout_ms` 30000.
  A body with `newTab: true` (`termote agents start`, for the tab it made just before, or with
  `--worktree` for the first pane of the worktree workspace the same command just opened) gets no
  `C-c` on any backend: a new shell may still run its rc files, and the `C-c` cut them short (zsh
  then lacked the `PATH` its `.zshrc` sets, and the agent was not found). Its shell is waited for
  as a task's new tab is (`waitNewTabShell`: `waitTaskShell` with settle, idle, a prompt shown,
  its text unchanged between two reads, up to 15 s, each read under its own `muxTimeout`; else 409
  `pane_busy` with nothing sent; a backend whose `pane.read` is unsupported gets the idle check
  alone), in place of the first idle check, the `C-c`, the 200 ms and the second check; the start
  then goes on as above. The flag only leaves out that `C-c`: a client that sends it for another
  pane gets its line typed after whatever that pane's input holds, which a client allowed to start
  an agent could type there anyway. Accepted gaps, as for a task's new tab: the settle is a
  heuristic, so an rc file that prints, then keeps working in the shell reads settled early (the
  line then waits in the terminal's typeahead and runs once the rc files end, `PATH` set), and an
  rc file that reads stdin (an update prompt) takes the line; stream input in the new tab before
  the start comes before the line.
  Each Herdr call has its own `muxTimeout`; the whole start runs without the request's
  cancellation once begun. Herdr answers at once (`launch_pending`): 200 `{ok, state:
  "starting"}`; `agent.start` timing out → 504 `start_unknown`, followed as if typed. Herdr's
  `agent_pane_busy` → 409 `pane_busy`, `agent_pane_not_found`/`agent_pane_unavailable` → 404,
  `unsupported_agent_kind` (Herdr 0.9.5 takes `opencode`; an older one may not) and an older Herdr's `invalid_request` naming `agent.start` → 501
  `unsupported`, anything else 500 `start_failed` (logged, never Herdr's text). `GET` (same-site
  read) reads `agent.get` by the alias: `ready` (`interactive_ready`), `blocked`, `exited` (alias
  gone, another agent, `launch_pending` false, or no agent seen and the pane an idle shell again
  4 s after the start: the command failed), `timeout` 35 s after the start, or 404 `no_start`; a final state is kept 60 s, and a refused start leaves it. Accepted gaps: stream input from another client is not
  under the pane lock and can land between `C-c` and the command; a refusal decided by Herdr
  comes after the `C-c`. Windows gaps (accepted for #357): work that runs inside pwsh itself
  reads idle, so the `C-c` clears a wait (`Start-Sleep`, `Read-Host`, `ReadKey`, a loop;
  verified) but also stops a `.ps1` script or a `Copy-Item -Recurse` halfway (on Linux/macOS only
  shell builtins behave so); a process left on the pane's console by `start /b` has no live
  parent, is missed, and gets the `C-c` too (Herdr's own check misses it as well); a shell with a long-lived
  child (`Start-Job`, a GUI app started from it, a process its profile started) is never idle,
  409 `pane_busy` (fail-closed); a `wsl.exe` pane is never idle. The PWA offers it in the Chat view of an idle pane and polls the `GET`
  every 2 s; Codex writes no rollout before its first message, so after a Codex start the Chat
  view asks for that message in the terminal.
  **tmux, Zellij and hc** (`server/agent_start_shell.go`, `shellStarter`; a backend that runs
  tasks, `taskMux`, and finds an agent under a pane's shell, `agentWriter`; not psmux;
  `caps.agentStart` where `agentProcSupported`, `caps.agentStartCodex` also with
  `codexProcSupported`): the same route, guards, body, `kind` table, pane lock and 409 `starting`;
  the pane is resolved through `IdleShell` (gone → 404 `not_found`). Under the lock: `IdleShell`
  polled like Herdr's check (busy → 409 `pane_busy`; a shell `resumeShellKind` does not know →
  409 `unsupported_shell`; nothing sent, not even `C-c`), `Interrupt` (`C-c`), 200 ms, `IdleShell`
  again (409 `pane_busy`, nothing typed; with `newTab` the new tab's wait above replaces the first
  check, the `C-c`, the 200 ms and the second check), then `TypeLine` with the program name and each server
  argument through `shellQuote` for that shell, never a client's. Each backend call has its own
  `muxTimeout` and a call cut short reports the context's error (a killed tmux included):
  `TypeLine` cut short → 504 `start_unknown`, followed as if typed; any other error 500
  `start_failed`. No alias exists: the start is
  followed by pane id, its name only tells this server's starts apart (`pendingStart.shell` picks
  this follower on Herdr). **A prompt** (`server/agent_start_prompt.go`) is never typed and never
  handed to Herdr's `agent.start`, on any backend: Herdr types its arguments into the shell itself,
  quoting them POSIX-style for fish too (a prompt with `\'` then runs commands there, verified with
  fish 4.9.3) and only `'` for PowerShell (not `‘’‚‛`), and refuses a line break, so on Herdr a
  start with a prompt takes this shellStarter path instead (Herdr's `IdleShell`, `Interrupt`,
  `TypeLine`; no `agent.get`/`launch_pending` check, no alias). The prompt is written to a new
  file (`os.CreateTemp`, 0600) in `<UserCacheDir>/termote/start-prompts` (0700, `Lstat` not a
  symlink, `checkPrivateDir`), its path refused when `validTaskDir` would refuse it; the typed
  line ends with words that read it back as one argument when the line runs, the path through
  `shellQuote`: POSIX `-- "$(command cat -- '<path>')"`, fish
  `-- (command cat -- '<path>' | string collect)`, OpenCode `--prompt=` with the same
  substitution instead of `--` (`--` keeps a prompt starting with `-` or naming a subcommand,
  `logout`, a prompt; checked on Claude Code 2.1.330, Codex 0.169.0, OpenCode 2.3.2). Nothing of
  the prompt is on the line, so neither the shell nor its line editor (Tab, a line break, `!`)
  acts on it; `TestAgentStartLineRealShells` runs bash, zsh, dash, sh and fish on prompts with
  quotes, `$()`, backticks, `\'`, line breaks and Unicode. pwsh and Windows PowerShell (no
  substitution that passes a native program one argument whatever it holds), and every shell on
  Windows (`startPromptGOOS`: an agent installed by npm is a `.cmd` shim that cmd.exe reparses, from
  Git Bash too; psmux has no shellStarter, 501 `unsupported` first) → 409 `prompt_unsupported_shell` with nothing sent, not even `C-c`, checked
  before and after the `C-c`; a shell not known at all keeps 409 `unsupported_shell`. The file is
  deleted at once when typing never began, else `startPromptKeep` (35 s) after (a failed or cut
  short `TypeLine` included: part of the line may wait in the shell); `serve` at its start and each
  write delete the dir's `prompt-<digits>.txt` regular files older than that, which a stopped
  server left; `termote uninstall` removes the dir (`removeStartPrompts`). Codex's TUI is told from its daemon by `app-server` only before `--`
  (`codexProcOf`), so a prompt naming it is still a prompt. The answer carries `prompt: true`, and `termote agents start` reports a server that
  answers without it (older, so it started the agent without the prompt) instead of claiming it
  sent one (it says so only for a 200; a followed `start_unknown` or `starting` claims nothing).
  Accepted gaps: the prompt is an argument of the agent for its whole life, so other local users
  can read it (`/proc/<pid>/cmdline` without `hidepid`, `ps`), unlike a message; the guide and the
  orchestrator skill say to keep secrets out of it. The agent starts with an empty prompt, while
  the answer says `prompt: true`, when the file cannot be read when the line runs: a fish without
  `string collect` (before 3.1), a pane whose shell runs as another user (`su`), or a line that runs
  more than 35 s after it was typed (typeahead behind a job started after the idle check). The line
  runs `cat` through `command`, so a `cat` earlier on the user's `PATH` reads the file. `GET` reads the pane
  (`AgentSessionNow`, no cache, then a fresh process walk under the shell, `shellStartProc`, for an
  agent with no session yet: Codex before its first message): an agent of the kind in the
  foreground → `ready`, its status `blocked` (Claude Code's session file, Codex's rollout,
  OpenCode's service) → `blocked`, an agent of the kind starting with no session yet
  (`startingAgentLocator`, on tmux and hc a fresh `findStartingSessionNow` walk) whose screen shows a `trust` card
  → `blocked` (`trustWaits`: `agents start` then exits 3, `agentsExitDialog`, and `agents answer` answers it), another
  agent, a gone pane, or no agent and an idle shell 4 s after the start → `exited`; `timeout` and
  the 60 s keep as on Herdr. Accepted gap: what runs in the pane after the line is typed is the
  shell's, so a `claude` alias or function in the user's shell runs instead of the program.
  **A permission mode** (`server/agent_start_mode.go`, `caps.agentStartModes`: `agentStart` and a
  shellStarter, so every backend that starts agents): the body's optional `mode` is a name, never a
  flag; `agentModeFlags` turns it into the agent's own flags (`claude`: `default`, the PWA's **Ask first**, as
  `--permission-mode manual`, so a start or resume in it asks before each edit and command whatever
  the account's own default: with no flag Claude Code 2.1.355 starts some accounts in auto mode with no setting at
  all, and a job, a schedule or a pull request trigger approved in `default` would act unasked; `manual` is a choice
  from Claude Code 2.1.200, checked on 2.1.351 and 2.1.355, and an older Claude Code refuses it and does not start;
  `acceptEdits`, `plan` and `auto` as `--permission-mode <m>`, `bypass` as `--dangerously-skip-permissions`;
  `codex` and `opencode`: `default` adds no flag, so their own configured default applies, which may act unasked:
  neither has a flag that makes it ask (Codex 0.177.4's `-a` takes only `on-request` and `never`), an accepted gap,
  as is a machine whose Termote is older than 2.50.0, which starts Claude Code's `default` with no flag;
  `codex`: `read-only` `-s read-only`, `workspace-write` `-s workspace-write -a on-request`, `bypass`
  `--dangerously-bypass-approvals-and-sandbox`; `opencode`: `auto` `--auto`; checked against Claude Code
  2.1.346, Codex 0.174.0 and OpenCode 2.3.2), placed after the server's own arguments and before the
  prompt's words; any other name → 400 `invalid_mode`. A mode that lets the agent act without asking
  (`agentModesLoosen`: `acceptEdits`, `auto`, `bypass`, `workspace-write`, OpenCode `auto`) is taken only
  when `canGrant` (a signed-in browser or a full device, the bridge only for a browser's request), never
  from the local socket, Basic auth or `--no-auth` (403 `mode_refused`, nothing sent); `termote agents
  start --mode` takes only `default`, `plan` and `read-only` and refuses the others before it makes a tab
  or a worktree (`cliStartMode`), and refuses a server that answers in another mode (an older one) or
  another start already under way (`starting`, which it would otherwise follow as its own). `start --job` of a
  job whose run the user approved starts in the approved mode, `bypass` included, without the CLI naming it
  (Start as approved, in Job dispatcher); this route then refuses the job (409 `run_approved`), and one that
  waits for the user (`run_unapproved`, `run_used`), so it never starts in another mode instead.
  **The mode of CLI starts** (`server/cli_start_mode_store.go`, `server/cli_start_mode_routes.go`,
  `<state>/cli-start-mode/cli-start-mode.json`, 0600 in a 0700 dir, written whole under its lock file): a
  `cliRequest` start of Claude Code whose body names no `mode` takes the user's setting (Settings, Permissions),
  `default`, `acceptEdits` or `auto`, never `bypass`; **`auto` until the user changes it**, an accepted gap the
  user chose: an orchestrator's agent then acts on Claude Code's own classifier without asking, on every install. An
  explicit `--mode default` is sent and always asks. `GET /api/mux/cli-start-mode` is for a full client; `PUT`
  `{kind, mode}` takes a mode that loosens only when `canGrant` (403 `mode_refused`), so an agent never picks its own
  over the socket, and `default` from any full client, `--no-auth` included. A file that cannot be read, is a
  newer format or holds any other mode, or a state dir that cannot be used, starts in `default` (logged once),
  never looser, and is never written over; a missing file is the initial `auto`, and a process of the same OS
  user can edit or remove the file, as it can run `claude` itself. Only `agent/start` reads it: a resume, a job's run, a
  schedule and a trigger keep `default` as asking first. The CLI names a mode that loosens when it says what it
  started (the start keeps its mode, and `GET agent/start` answers it, for a start that ended `start_unknown`), and the audit line has it. `PUT` logs `audit: cli_start_mode`. Accepted gap: a Termote older than the
  setting drops `--mode default` before it sends it, so its CLI's start on a newer machine takes that machine's
  setting. The snapshot's
  `caps.agentStartLoosen` is `canGrant` for that request: the PWA offers the modes that loosen only then.
  It is a hint for the UI; the routes check `canGrant` themselves.
  A start whose mode adds flags, or with extra flags, always takes the shellStarter path, on Herdr too
  (Herdr's `agent.start` quotes POSIX-style for fish and pwsh), so Claude Code's always does; a Codex or
  OpenCode start in `default` with neither (and no prompt) still goes through Herdr's own `agent.start` there,
  with nothing of the start's added. A bypass start of Claude Code may then wait on its
  Bypass Permissions warning, read as a `trust` card (Startup trust dialogs): only the user accepts it.
  **Extra flags** (`server/agent_start_flags_store.go`, `<state>/agent-start-flags/agent-start-flags.json`,
  0600 in a 0700 dir, written whole under its lock file, a version per agent kind): the desktop app's
  list per kind (Agent start flags, desktop.md) is added after the mode's flags for a start or resume
  that is not `cliRequest` and has no `noExtraFlags: true` (the PWA's retry after a start with them
  exited, which sends the same first message again, taken back out of the draft it was put in). Each start reads the file again and checks the list again (`checkStartFlags`): up to 32
  tokens of `[A-Za-z0-9_@+=:,./~-]`, at most 256 bytes each, every one a flag (a word would pick a subcommand such as `claude mcp add`,
  `codex sandbox` or `opencode serve`, a prompt or a directory, so a value goes as `--flag=value`), none `-`, `--`, or
  starting with `@` or `~`, and none in `startFlagsRefused` for its kind (permission, sandbox, config,
  settings, MCP, plugin, agent definition (`--agents`, `--agent`), profile, session, worktree, remote and
  server flags, and what widens what the agent reaches (`--chrome`, `--environment`, `--desktop`,
  `--debug-file`, Codex `--search`), and each permission flag's aliases (Codex `--not-so-yolo`, OpenCode
  `--yolo` and `--dangerously-skip-permissions`); a long flag also as
  `--x=y` and any abbreviation of 4+ letters, a short one anywhere in a cluster), so a mode stays the
  only way to loosen an agent; a file that cannot be read, a newer format or a list that fails the
  check gives no extra flags (logged once), never a refused start. Every token goes through
  `shellQuote`. A start in a mode other than `default`, or with extra flags, logs `audit: agent_start` with the pane, kind, mode,
  the count of extra flags and their SHA-256 (NUL-joined), never the flags; the CLI's line adds `mode`
  at its end. The answer carries `mode` and `extraFlags` (their count). Accepted gaps: the flags and
  the mode are arguments of the agent for its life (`ps`), so they are not for secrets (Settings says
  so); a flag the deny list misses (a new one in a later agent) is still the user's own choice made in
  the desktop app; Claude Code refuses `bypass` as root and exits, which the PWA reports with the
  causes and a retry without the extra flags
  The route's body is decoded and checked here, then the start itself runs in `startAgentIn`, which
  the job dispatcher calls too (Job dispatcher): that caller passes no prompt, no desktop flags and only
  the approved mode's arguments, and its start of a job whose lease stands is never refused by itself;
  every other start for a job being dispatched is 409 `job_dispatching`.
  A machine's list is read through the Machine proxy (`GET`/`HEAD` only: it is changed in that machine's
  own desktop app), its tokens by a browser signed in there only (`canGrant`), else the count per kind.
- **Agent session history and resume** (`GET /api/mux/panes/{id}/agent/history`,
  `GET /api/mux/panes/{id}/agent/history/search`,
  `GET /api/mux/panes/{id}/agent/history/{session}/transcript?agent=`, `POST
  /api/mux/panes/{id}/agent/resume` `{agent, session, where, fork}`; `server/agent_history*.go`,
  `server/agent_resume.go`): the client names only a pane, an agent (`claude`|`codex`|`opencode`)
  and a session id (`historySessionID`: a lowercase UUID, `isOpencodeSessionID` for OpenCode);
  never a path. The server reads its own user's dirs
  (`CLAUDE_CONFIG_DIR` or `~/.claude`; `CODEX_HOME` or `~/.codex`), both resolved: Claude Code
  `projects/<dir>/<id>.jsonl` (only dirs named like the pane root's encoding, a subdir of it, or of
  200+ characters; never `<id>/subagents/`), Codex `sessions/<Y>/<M>/<D>/rollout-*-<id>.jsonl`
  newest day first, at most 2000 files per agent (`truncated`), plus `session_index.jsonl` (first
  4 MB) for thread names. Each file must resolve (`EvalSymlinks`) inside that dir and be a regular
  file, opened nonblocking; a rollout's resolved name must still carry its id and its first line
  (at most 256 KB) be the `session_meta` of that id, a thread whose `thread_source` is not `user`
  is skipped. A session counts only when the `cwd` the file records (resolved when it still
  exists) is the pane's root (`paneRootForRead`, as Files) or under it, compared without case on
  Windows and macOS; the dir name only narrows the scan. Only 64 KB at each end of a transcript
  (Codex: after the meta line) is read for the title (`custom-title`, then `ai-title` or the Codex
  thread name, then the first prompt, never a note beside it such as a `!` command's output; a view-only
  client gets no OpenCode title, which its model writes from the first message, a command template's
  shell output included: `viewHistoryTitles`), branch and cwd; titles are one line of at most 200 bytes
  without control or invisible characters. The reply holds the cwd relative to the root, never an
  absolute path; pages of 30 continue through a MAC'd cursor (`historyCursor`, the transcript
  cursors' key, a prefix of its own), a forged one is 400; `?agent=` lists one agent's, and every page
  names the agents with a session in the root (`agents`, no more than its pages list). Reads (list and transcript):
  `crossSiteRejection`, `requireAgentRead`; a view-only client is refused (403 `view_only`) where
  Files refuses it the root (no git repo, a home dir) and gets transcripts through
  `viewTranscript`, as the Chat view's (text only: no tool part, no note). A transcript is read only for a session the listing finds in that root
  (another root's, another agent's or an unknown id: 404 `session_not_found`, no reason given),
  and from the file that listing matched to the root (Claude Code: `Transcript`, never another
  project dir's file of the same id; Codex: its rollout), through the journal adapters' own `Locate`
  checks. Search (`GET /api/mux/panes/{id}/agent/history/search?q=&case=&agent=&cursor=`,
  `server/agent_history_search.go`, `server/agent_history_text.go`): `crossSiteRejection`, then
  `requireWriteRole` though it is a read (it goes through every session at once: a view-only client gets
  403 `view_only` before anything is parsed or read, over the machine bridge too), then `historyRoot`; only
  the sessions the listing finds in that root, each opened as the transcript route opens it. Only the user's
  and the agent's text is searched and sent (never a tool part, thinking, a note or a summary),
  without control or invisible characters; OpenCode sessions by title only. The phrase (2
  characters to `findMaxQuery` bytes) is matched literally through `searchRegexp`, never as a pattern, and is
  never logged; excerpts are at most 240 characters, 3 a session, `no-store`. One search at a time server-wide in a slot
  of its own (`searching`, never `transcriptReads`: a search never holds up a Chat), 429 `busy` after 1 s; it stops after 3 s
  or 20 sessions found, or when the client leaves, within a 4 MB chunk. The words are kept in memory only (at
  most 64 MB, all dropped after 10 min without a search), under the file's path, identity, size and time: a grown file
  is read on only when the 4 KB before that place are unchanged, any other change reads it again. `next` is MAC'd with a prefix of
  its own and names its search (phrase, case, agent), so no other cursor is taken for it; `open` is a transcript
  cursor (`agentCursor`) of that session and file. One scan of a root's Claude Code and Codex files is shared for 10 s; parsed
  files are kept by path, size and mtime (at most 5000). `live` marks a session some pane runs now
  (its agent lookup, cached). OpenCode's sessions come only from the server user's own service
  (see OpenCode service client in [`agent-chat.md`](agent-chat.md); never `opencode.db`): `GET /api/session?parentID=null&limit=100`,
  page after page through the service's own cursor (passed back to it only, at most 1 KB), at most
  2000 sessions (`truncated`), one read shared for 10 s by every root (and each root's sessions
  from it for 10 s), added to each request's copy of the file scan; the service's
  `directory` filter matches one directory exactly, so it is not used. A session counts only with
  no `parentID` (a subagent's is never listed), an id `isOpencodeSessionID` takes, and a
  `location.directory` that, cleaned and resolved when it still exists, is the root or under it
  (`relUnder`, as above; not required to be absolute by Go's rules, since the path is the
  service's); title through the same cleaning, `titleSource: ai`, the time its `time.updated`. A
  service that does not run or fails lists no OpenCode session and fails nothing else (logged
  without its body, a missing service file not logged); that empty list is not kept for the 10 s,
  but the failure is trusted for 2 s (`opencodeRetry`): a failed check (`opencodeDown`) or a failed,
  refused or timed-out read of the list (5 s in all, `opencodeListDown`), so the requests in between
  neither wait on the service nor log, and the service is asked again at most every 2 s. `model` is read only for the OpenCode sessions of the page sent (at most 30):
  `GET /api/session/{id}/message?type=assistant&limit=1&order=desc` (24 MB), six at once, 2 s in
  all, kept 10 min by id and `time.updated`; only the newest message's `model.providerID` and
  `model.id` are decoded, and `provider/id` is sent only when it matches
  `^[A-Za-z0-9][A-Za-z0-9._:@+/-]{0,127}$`. A read that fails leaves `model` out, is not kept and
  is logged without its body; the page is sent all the same. Its transcript is read as the Chat view reads a running one, only for a
  session the listing finds in that root. Resume: `writeGuard`, `requireWriteRole` (view-only 403 for both
  `where`), 8 KB body, only the four fields; a backend that cannot run tasks (`runsTasks`: not psmux) → 501
  `unsupported`; a session running in a pane and no `fork` → 409 `session_live` with that tab and
  pane (two processes appending to one transcript break it). The command line is the server's:
  `claude --resume <id>` (`--fork-session` with `fork`), `codex resume --no-daemon <id>`
  (`codex fork --no-daemon <id>` with `fork`) or `opencode --session <id>` (its id holds only
  `[A-Za-z0-9_]`), typed as
  keys (`TypeLine`, never a paste) only into a shell `resumeShellKind` knows (else 409
  `unsupported_shell`): `taskShellKind`'s, plus Windows PowerShell 5.1 (`powershell.exe`) for resume
  only, in pwsh's syntax (the line needs no exit status or markers, and 5.1 quotes `'...'` as pwsh
  does); Tasks still refuse 5.1. `tab`: a new tab of the pane's group at the session's dir when it is still a
  dir inside the root (resolved), else the root (`validTaskDir`, else 400 `invalid_root`), named
  from the title only when `validPaneName`; its shell must settle at its prompt (`waitTaskShell`,
  409 `shell_busy`), an unsupported one has its tab closed again. `here`: under the pane's input
  lock (409 `input_busy` past the wait), the pane's shell must be idle (409 `pane_busy`, nothing
  sent), then `C-c`, 200 ms, idle again, then the line, after `cd '<dir>' &&` (fish `; and`, pwsh
  `Set-Location -LiteralPath ...;`, `shellQuote`d) when the session's dir is not the pane's. A
  pane that runs an agent (`AgentSessionNow`, `agentWriter` only) never gets that line, its prompt
  never a `C-c` (`resumeInAgent`): only Claude Code or Codex opening a session of its own kind and
  of the dir it runs in, not forked (else 409 `resume_agent_kind` or `resume_agent_dir`, nothing
  sent), idle or done (`agentReady` without the queue: 409 `input_not_ready`), under the pane's
  agent lock (`lockPane`), gets `/resume <id>` through `sendMessage` with all of its checks (same
  session, empty box or 409 `input_has_draft`, no dialog, paste confirmed before Enter); the id is
  the canonical UUID the listing found. A command for Codex (`agentQueueing` `commands` false) is
  never queued with Tab: Codex working at the first check is 409 `input_not_ready`, and working by
  the time of the submit key leaves it in the box, unsent (502 `delivered_not_submitted`). An
  OpenCode `fork` (allowed for a running session too) is `POST /api/session/{id}/fork` `{}` to the
  service for the session the listing found, made after the shell checks and right before the line
  (a new tab is closed again when it fails); the reply is decoded up to 1 MB for its `id` only,
  which must pass `isOpencodeSessionID`, and that new session is the one the line opens. The
  service's 404 → 404 `session_not_found`, any other failure or no service → 502
  `agent_unavailable`, logged without its body; nothing is typed. The TUI that line opens starts
  the service itself when none runs (OpenCode's own behaviour, documented; Termote never does). The
  typing runs without the request's cancellation once begun. Each resume logs `audit:
  agent-resume` with the agent, the id's first 8 characters (`shortSessionID`: a shorter
  OpenCode id whole; for a fork, the session forked), `where`, `fork` and who; never a title
  or a path. A resume takes the optional `mode` and `noExtraFlags` of a start (Starting an agent): the
  same table, the same `canGrant` check for a mode that loosens (403 `mode_refused`) and the same extra
  flags, all after the server's words (for Codex after the session id), each through `shellQuote`; the
  audit line adds `mode` and `extra_flags`. Opened with `/resume` in an agent already running, the
  agent keeps its own mode: nothing is added, the answer says `modeApplied: false` and the PWA says so.
  Accepted gaps, as Tasks: stream input from another client can land between `C-c` and
  the line; a session the 10 s cache does not hold yet is 404 until the next scan; an OpenCode
  fork whose line then fails to type stays in OpenCode's list
- **Agent usage and cost** (`GET /api/mux/panes/{id}/agent/usage[?agent=&session=]`,
  `GET /api/mux/panes/{id}/agent/usage/summary`, `GET /api/mux/usage`; `server/agent_usage*.go`,
  `server/agent_journal_scan.go`, `server/agent_session_files.go`, `server/agent_pricing.go`):
  `requireMethod(GET)`, `crossSiteRejection`, `requireAgentRead`, `Cache-Control: no-store`; internal
  errors are logged only. The client names a pane and, for an old session, an agent and a session id
  (`isSessionID`), never a path. One session: without parameters the pane's running one (its agent
  lookup), with them a session the pane root's history lists (`historyRoot`, `findHistorySession`,
  as the history transcript: 400 `invalid_request`, 404 `session_not_found`); its transcript through
  the journal adapter's `Locate`, then `openHistoryFile` (resolved inside the agent's dir, regular,
  nonblocking), plus Claude Code's `projects/<proj>/<id>/subagents/agent-*.jsonl` opened with the
  subagent tree's checks (`openSubagentsDir`: each step a plain directory by `Lstat`, then
  `openPlainFile`: still the regular file listed), and the rollouts of the Codex threads whose
  `session_meta` names it (or a thread of it) as `parent_thread_id` (`forked_from_id` for a
  `subagent` thread), found through the history's index in the day dirs from the parent rollout's
  on, the newest 2000 rollouts, the list shared for 60 s. Root summary: the sessions the history lists for the root (the same view-only refusal
  where Files refuses the root) written in the last 8 days, with their subagents' files. Machine
  summary: the server user's whole `projects/<dir>/<uuid>.jsonl` and
  `projects/<dir>/<uuid>/subagents/agent-*.jsonl` (no deeper, links skipped by the listing and refused
  by `openHistoryFile`) and the 400 newest Codex day dirs (a rollout resumed long after the day it
  started on still counts), files written in the last 8 days by their mtime, at most 5000 per agent (newest kept, `truncated`); a view-only client reads it. Files are
  read incrementally (`journalScanner`): by resolved path, the next read starts where the last one
  ended when the file is the same (`os.SameFile`) and not shorter, else from the start; only complete
  lines, a line over 2 MiB skipped undecoded, only lines naming `"usage"` (Claude) or
  `session_meta`/`turn_context`/`token_usage_record`/`token_count` (Codex) decoded, and of them only
  token counts, model ids, message or response ids and times are kept (12000 files at most, above the
  summary's 5000 per agent, the least used tenth dropped). Requests count once by `message.id`/`response_id` (across files in a summary),
  `<synthetic>` and other threads' rows are skipped. Replies hold only numbers, model ids, the price
  table's date and 15-minute UTC bucket times: no path, cwd, title, session id or
  text. Shared reads: a session 5 s, a summary 30 s. Costs are estimates from the price table built
  into the binary, nothing configurable. OpenCode (`server/agent_usage_opencode.go`) is read only
  through the OpenCode service client (no file opened, nothing of `opencode.db`, the service never
  started), with a session id checked by `isOpencodeSessionID` before it goes into a URL path: the
  pane's session, or one the root's history lists (`sessionTarget`, as above). One session is its
  `session.get` (`tokens` and `cost` only, no model listed), and its subagents' sessions
  (`session.list` with `parentID`, two levels, at most 200); a session the service does not hold
  yet has used nothing.
  The summaries read `GET /api/session/{id}/message?type=assistant`, 100 a page, newest first, until
  one older than the summary, at most 5000 per session, kept by session id and `time.updated` for
  an hour (30 s for the OpenCode share of one summary, the sessions read before that kept); of a message only its id, time, model, tokens and cost are decoded, and a fork's copies
  of its parent's (`msg_…_<n>`) are skipped. Root summary: the history's OpenCode sessions of the
  root (the same filter as its list) updated in the last 8 days and their subagents (two levels);
  machine summary: every session `session.list` gives (subagents' and archived ones too) updated in
  the last 8 days, at most 5000 (`truncated`). The cost is the one OpenCode recorded at the prices of
  the user's provider, never the price table: 0 shows the tokens alone and counts nothing as
  unpriced, and the PWA tells the two apart by agent. A service that does not run adds nothing and
  fails no route (one session: 404 `transcript not found`); one that fails is logged without its
  body and marks the summary `truncated`, the other agents' share still sent. Model ids are the
  service's `provider/id`. Accepted: the machine summary tells a view-only client how many tokens
  each agent used across every directory, by 15 minutes
- **Files a session touched** (`GET /api/mux/panes/{id}/agent/touched[?agent=&session=]`;
  `server/agent_touched*.go`): `requireMethod(GET)`, `crossSiteRejection`, `requireAgentRead`,
  `Cache-Control: no-store`; internal errors are logged only. The client names a pane and, for an
  old session, an agent and a session id, never a path; the root is the pane's (`historyRoot`, the
  view-only refusal where Files refuses the root: no git repo, a home dir → 403 `view_only`) and the
  session is the pane's running one or one its root's history lists (`sessionTarget`, as Agent
  usage: 400 `invalid_request`, 404 `session_not_found`). The files read are the session's, opened as
  Agent usage opens them (`sessionFiles`: the transcript through `Locate` and `openHistoryFile`,
  Claude Code's subagent files through `openSubagentsDir`/`openPlainFile`, the Codex child rollouts
  found through the history's index), incrementally (`journalScanner`, only lines naming
  `"tool_use"`/`"tool_result"` or `FileChange`/`patch_apply_end`/`session_meta`/`turn_context`
  decoded). Of them only the paths of Claude Code's `Edit`, `MultiEdit`, `Write` and `NotebookEdit`
  calls whose result is not `is_error` (or not come yet: running, kept only for the pane's own live
  session), of Codex's `FileChange` items
  with `status: completed` and of legacy `patch_apply_end` events that succeeded, their kind and
  times are kept; a sidechain row of the main transcript and the rows a subagent's rollout copies
  from its parent (ordinal below `subagent_history_start_ordinal`) are skipped. A relative path is
  joined to the cwd the journal records, then cleaned. A path is never opened, and one outside the
  root as written (`relUnder`, without case on Windows and macOS) is dropped before anything is
  looked up, so a journal's `\\host\share` or `/net/<host>` path never reaches the network or a
  mount; one inside is resolved once (`EvalSymlinks`, through its directory when the file is gone)
  and dropped when it then leads outside the root, is the root itself, or is `denied` (a deny dir,
  the repo's `.git`, a separate git dir); dropped paths are only counted (`skipped`). The reply holds paths relative to the root, `sensitive` (`sensitivePath`), and for a
  full client the kinds of change, a count, the last time, `sub`, `running` and `deleted`; at most
  2000 files of the root, the latest, counted after the dropped ones (`truncated`). Contents and diffs are never in it: the PWA reads them through
  `files/diff` and `files/content`, with their own checks and `reveal`. A view-only client gets only
  the paths of the root's tracked list (`findLists` `committed`) that `viewHides` lets it read, in
  name order, with `sensitive` only (no kind, count, time, `sub`, `running`, `deleted`, `skipped` or
  `truncated`); a list that cannot be read refuses the request as Files does. One read per root,
  session and role is shared for 4 s. An OpenCode session (`server/agent_touched_opencode.go`) is
  read only through the OpenCode service client (no file opened, nothing of `opencode.db`,
  `session.diff` not used, the service never started), its id checked by `isOpencodeSessionID`
  before it goes into a URL path: its `session.get` (directory, update and turn times), its
  `GET /api/session/{id}/message?type=assistant`, 100 a page, newest first, at most 5000 (older ones
  not listed), and its
  subagents' sessions (`session.list` with `parentID`, two levels, at most 200, each with its own
  messages). Of a message only its id, time and the name, status, input and times of its tool calls
  are decoded, and only the calls of `edit`, `write` (their `path`, else `filePath`) and
  `patch`/`apply_patch` (the `*** Add File:`, `*** Update File:`, `*** Move to:` and
  `*** Delete File:` lines of `patchText`) with `status` `completed` (or `running`, kept only for the
  pane's own live session) are kept; a call that failed or that the user declined (`error`), another
  tool, and a fork's copies of its parent's messages (`msg_…_<n>`) are skipped. A relative path is
  joined to the directory the service records for that session (a subagent's, else its parent's),
  then placed as above. An idle session's files (its `time.idle` after its `time.busy`) are kept by
  session id, `time.updated` and `time.idle` for an hour; any other is read every time (a tool call
  does not change those times). A session the
  service does not hold yet changed nothing; a service that does not run gives 404 `transcript not
  found`; one that fails is logged without its body and answered as an internal error; a subagent
  that cannot be read is left out. Accepted: a file changed by a shell command is not listed, nor
  one the journal names through a path that is outside the root as written (a symlink to it), nor
  one changed by an OpenCode tool of another name
- **Prompt templates** (`/api/mux/templates*`, `server/template_store.go`,
  `server/template_routes.go`, `caps.templates`; PWA `pwa/src/hooks/use-prompt-templates.ts`,
  `utils/prompt-templates.ts`, `template-fill-dialog.tsx`, `prompt-templates-section.tsx`): one
  file `<stateDir>/templates/templates.json` (dir 0700 through `checkPrivateDir`, file 0600
  through `writeStateFile`, a symlinked file or dir refused, stale `.templates-*.part` removed;
  the state dir is in `FilesDenyDirs`; `uninstall --purge` removes it with the state dir). The
  templates are what the user typed: a file that cannot be read (corrupt JSON, no `v`, larger
  than 16 MiB) is never renamed or written over: at start it turns the store off
  (`caps.templates` false, every route 503 `templates_unavailable`), later every write fails
  (500) and reads keep what was read; a `v` above 1 (a newer
  version's) is read only (every write 409 `newer_format`), so a rollback of `update` keeps
  them. Every write takes `templates.lock` (`lockStateFile`, 2 s, then 503 `busy`), reads the
  file again, applies one change and writes, so a second `serve` on the same state dir loses
  nothing; a read never waits for another process's lock and reads the file again when its time
  or size changed. `GET` (every role) goes through `crossSiteRejection` and `no-store`;
  `POST /templates`, `PUT|DELETE /templates/{id}` (16 hex digits, else 404) and
  `POST /templates/import[?dryRun=1]` through `writeGuard`, `requireWriteRole` (403
  `view_only`) and a body limit (40 KiB, an import 100 × 40 KiB; over it 413 `too_large`): the
  largest template whose every byte JSON escapes to two fits. Limits, checked on writes only: 100
  templates (409 `too_many`); a name of 1-64 characters once trimmed, unique case aside
  (`EqualFold`, 409 `name_taken`); a text of 1-16384 bytes once line breaks are `\n`; both
  refuse control characters (the text keeps tab and newline) and characters that show nothing
  (format characters but ZWJ/ZWNJ, tags U+E0000-E007F, variation selectors U+E0100-E01EF): 400
  `invalid_template` with `field`, so a shared template cannot carry an instruction its reader
  cannot see (`server/testdata/template-hidden-chars.json`, read by the Go and PWA tests). `PUT`
  and `DELETE` name the `updated` they read: another one is 409 `conflict` with the template as it
  is now, a missing one 404 `not_found`. An import is one write or none: every entry checked
  first (400 `invalid_template` or `duplicate_name` with `index`; more than 100 entries is 409
  `too_many` before any is checked or compared), a name already there
  (`EqualFold`) replaced, the rest added; the dry run says which by name, and the import names
  what it replaces (`replace`): another set is 409 `import_changed`. An error carries its code, a
  fixed message and what it is about (`field`, `index`, the current `template`), never OS text or a
  path; anything else is logged and answered with a generic 500; no
  name or text is logged, and there is no `audit:` line. The PWA never sends a template: it is
  filled in a dialog and put in the Chat draft (`requestDraftInsert`), only for the pane and agent
  it was picked for; a view-only client has no composer and in Settings only lists and exports.
  Names and texts are shown through `visibleUnsafe`. The templates read are kept in memory for the
  server of the snapshot's `instanceId` and dropped when it changes, when `caps.templates` goes,
  and on sign-out. `{{selection}}` is the text last selected in the terminal, the select-text
  sheet, the editor, a file shown or the Chat transcript, kept per pane in memory only, never
  from a sensitive file shown (`reveal`), dropped on another server and on sign-out; the Chat
  drafts (`sessionStorage` `termote-chat-draft:*`) are cleared when a sign-out clears this device
  (Log out and clear this device, Clear cache & reload), in a tab that missed it as the PWA loads
  there again (each draft has its time, `termote-chat-draft-at:*`; `clearedAt`, Files/Changes state
  kept on the device in [`files-read.md`](files-read.md)), and kept by a plain Log out. Limits: native and
  container keep separate templates; a name differing only by a look-alike character is another
  name (the import confirmation lists every name); with tmux, a selection in another split of the
  window is kept for the pane shown. The Chat's Quote button (`chat-quote.ts`, `chat-selection.ts`)
  uses the text last selected in the transcript, built from the DOM as shown (a list keeps its
  numbers and a path drawn as a `data-file-ref` button its text; other button labels, `select-none`
  and `sr-only` text, the body of a closed `<details>` (thinking) and what a folded
  `data-quote-clip` block hides below its bottom stay out) and kept per pane in memory only, dropped
  once quoted, on a click or tap in the transcript that leaves nothing selected, on leaving the
  pane or the view, on another server and on sign-out. The quote goes
  through `revealHidden` (a hidden character shows as `⟨U+XXXX⟩`), its `[Image #N]` becomes
  `[Image N]` so it never names an image of the draft, and it is cut to 60 lines or 4 KB (a longer
  line on a character boundary). It is only put in the draft, after the caret and replacing nothing,
  never sent (an `@path` in it is read by Claude Code once the user sends it, as typed text is); the
  button is off while sending and absent with a dialog open and for a view-only
  client (no composer)
- **Tasks** (`/api/mux/panes/{id}/tasks`, `/api/mux/panes/{id}/tasks/run`,
  `/api/mux/tasks/runs/{runId}`, `/api/mux/tasks[/{id}]`; `server/tasks.go`,
  `tasks_discover.go`, `tasks_tools.go`, `tasks_tools_toml.go`, `tasks_shell.go`, `tasks_run.go`, `tasks_run_state.go`, `task_store.go`,
  `task_routes.go`, `mux_{tmux,herdr,zellij}_tasks.go`; `caps.tasks`: the Files routes work and
  the backend runs tasks (`taskMux` and `runsTasks`: tmux, Herdr, Zellij; never psmux, whose `%N` can name
  another session's pane);
  `caps.userTasks`: the store is usable). Every route is a full client's only, reads included
  (403 `view_only`): a script's command, a user task's command and a run's output can hold a
  token or a path. **Listing** (`GET .../tasks`): `requireMethod(GET)`, psmux → 501 (before the root is read), then the Files routes'
  `start` with `requireWriteRole` (never `begin`, which lets a view-only client through and runs
  git for it), so cross-site, the role and `?root=` (409 with the current root) are checked
  before anything is read; `no-store`. Nothing runs: `package.json` and one Makefile (the one make
  picks: `GNUmakefile`, `makefile`, `Makefile`) are read through `os.Root` under the pane's root,
  never under a Files deny dir, opened non-blocking, a regular file only (a FIFO answers at once),
  at most 1 MiB (else named in `tooLarge`, read as empty). Script and target names must match
  `^[A-Za-z0-9][A-Za-z0-9:_.@/+-]{0,99}$` (others counted in `skipped`), at most 500 of each;
  Makefile targets are explicit rules only (no assignment `=`, `:=`, `::=`, `?=`, `+=`, `!=`, no
  directive or `define` block, no `.`-special, `%` pattern or `$` name). A script's command is
  shown (cut at 4096 bytes) with its `pre`/`post` hooks, which npm, pnpm and bun run too.
  The other tools (`toolGroups`, in this order) are read the same way, from the root only, each
  file once per listing, no tool started: Gradle (`build.gradle.kts`, else `build.gradle`, else
  only `settings.gradle(.kts)`: the fixed `build test check clean assemble`, `run` when the root's
  build file applies `application`, `bootRun` when it applies the Spring Boot plugin, never a
  dependency or `apply false`; no script evaluated, no sub-project read), Maven (`pom.xml`: `clean
  compile test package verify install`), PDM (`[tool.pdm.scripts]` but `_`, with `pre_`/`post_`
  hooks), Hatch (`hatch.toml` `[envs.<e>.scripts]` when present, else pyproject's
  `[tool.hatch.envs.<e>.scripts]`; a key holding `:` left out; shown `name` for `default`, else
  `env:name`), Poe the Poet (`[tool.poe.tasks]` but `_` names), Cargo (`Cargo.toml`: `build check
  test clippy fmt`, `run` with `src/main.rs` or a `[[bin]]`; `[alias]` of `.cargo/config`, else
  `.cargo/config.toml`, minus every name of a Cargo command or built-in alias; an alias of the
  external `clippy` or `fmt` overrides it and shows on that task), Go (`go.mod`:
  `build`/`test`/`vet ./...`, `run .` with a root `main.go`), just (`justfile`/`.justfile` in any
  case; two of them is `unreadable`; recipes with no `_` name, no `[private]` attribute and no
  parameter without a default; read line by line), Task (the first of go-task's
  `Taskfile.yml`, `taskfile.yml`, `Taskfile.yaml`, `taskfile.yaml` and their `.dist` forms: the
  keys one indent under a column-0 `tasks:`, read as YAML scalars line by line, but `internal:
  true`), Composer (`composer.json` `scripts`) and Deno (`deno.json`, else `deno.jsonc`, `tasks`;
  comments and trailing commas stripped). Names follow the same pattern and cap per group (each
  once, file order kept); a detail (a script's body) is cut at 4096 bytes. TOML (`pyproject.toml`,
  `hatch.toml`, `Cargo.toml`, `.cargo/config(.toml)`) is read at most 256 KiB (else `tooLarge`),
  pre-scanned outside strings and comments (arrays and inline tables nested at most 32 deep, at
  most 16 dotted parts in a key, at most 32 parts in a key's whole path through the inline tables
  and arrays it is in: the decoder's cost grows with the square of the path, a 40 KB dotted key
  costs it gigabytes, short dotted keys nested in inline tables hundreds of megabytes), then decoded into structs holding only the tables read, two decodes at
  once server-wide (a file that gets no slot before its request ends is named in `unreadable`, the
  rest of the list still shows).
  `pyproject.toml` is decoded once for PDM, Hatch and Poe. A file there that is no valid JSON or
  TOML, refused by the pre-scan, or one of two justfiles is named once in `unreadable`.
  **Run** (`POST .../tasks/run`, body ≤ 4 KiB `{kind, name|id, root, newTab}`): `writeGuard`,
  `requireWriteRole`, then `start` as above; the client only names the task, never sends a
  command: the server reads the root again and runs only a name in that list (404
  `task_not_found`, nothing opened or typed), a user task by its id from the store; a `root`
  other than the current one is 409. A kind that is neither `script`, `make`, `user` nor a tool is
  400 `unknown_task_kind` (`taskCommand` returns nothing for it and nothing is typed). It builds
  the line itself: `<pm> run <name>`, `make <name>`, a tool's constant program and runner
  arguments followed by the task's arguments, each quoted (`gradle`, `mvn`, `pdm run`, `hatch run
  <env>:<name>`, `poetry run poe` with `poetry.lock`, `uv run poe` with `uv.lock`, else `poe`,
  `cargo`, `go build ./...`, `just`, `task`, `composer run-script`, `deno task`; never a text a
  file supplied), or the user's one-line command handed whole to `eval` (`Invoke-Expression` in pwsh), the name or
  command quoted for the shell found (POSIX `'…'`, fish `'…'` with `\\` and `\'`, pwsh `'…'`
  doubling `'` and U+2018–U+201B), wrapped between `[termote-task <nonce> start]` and
  `[termote-task <nonce> exit <code>]` (a fresh 16-hex nonce per run). Gradle and Maven run their
  wrapper (`./gradlew`, `./mvnw`; `.\gradlew.bat`, `.\mvnw.cmd` from pwsh on Windows) only when it
  is a regular file in the root as `os.Root` sees it (a symlink out of the root is refused, the
  bare program runs); the listing shows the POSIX choice (on Windows a root with `gradlew` and no
  `gradlew.bat` lists `./gradlew` and pwsh runs `gradle`). Every parser keeps the names it has seen
  in a map, so a 1 MiB file lists in linear time; a run of a script, target or user task reads no
  other tool's file. A tool task's tab is named
  `task:<kind>:<name>` (two tools may share a name), others `task:<name>`. Only bash, zsh, sh, dash,
  ash, ksh, mksh, yash, fish and pwsh are typed into; any other shell (PowerShell 5.1, cmd, nu,
  csh) is 409 `unsupported_shell` with nothing typed. The root goes to the backend as the new
  tab's directory, never into the line (tmux `new-window -d -c` and `-n` through `tmuxLiteral`,
  Herdr `tab.create` `cwd`, Zellij `new-tab --cwd=`, hc `run` `cwd`; hc's tab name, a task's or a resumed session's, goes
  to the `termote.tab` label at once with Termote's own layout, or, with herdr-app as the layout source, is
  written into herdr-app's document by `doc.set` once it holds the tab (Termote never places a task's tab
  in that document itself, only a tab the PWA opens), and a name `validHcName` refuses leaves the
  tab its number); one holding a control, invisible or invalid
  character is 400 `invalid_root`. The line is typed as keystrokes, never pasted (tmux `send-keys
  -l` then `Enter`, Herdr `pane.send_text`, Zellij through a Termote client), into the pane by its
  own target (tmux `%N`). A lock per task (root, kind, name or id) is held from looking up its last
  run until the line is typed, so two devices pressing Run open one tab (the other gets 409
  `task_running` with its `runId`); typing holds the pane's input lock the agent routes take. The
  last run's tab is used again only when its shell waits at its prompt (the shell itself in its
  terminal's foreground, tmux not in copy mode) and is still the shell process the run typed into
  (its pid, as `IdleShell` reads it; never when unknown), so a pane id a restarted tmux, Herdr, hc or
  Zellij gave another pane gets a new tab instead: C-c clears its input line first and the shell is
  checked again; a new tab is never sent C-c (its rc files may still run) and is typed into once
  its shell is idle and its text stopped changing (up to 15 s); a shell still busy after the wait
  is 409 `shell_busy`. A new tab whose line could not be typed (`shell_busy`,
  `unsupported_shell`) stays open and is kept, shown to no client, as the task's next tab, so
  Run never piles tabs up. A user task's command is checked again before it is typed (400
  `invalid_task`: the file can be edited by hand). Zellij without a client is 409 `no_client`; a
  tab closed meanwhile 409 `tab_gone`. pwsh resets `$LASTEXITCODE` before the command and reports
  it first (`Invoke-Expression` leaves `$?` true after a failed native command). **Update** (kind
  `termote`, name `update` or `mux-update` only, else 404 `task_not_found`; Settings' Run in a new
  tab; with a machine open, `update` is that machine's own, reached through this server's Machine proxy
  (`tasks*`, full role only) and built there from its install, the same rules there, and so is `mux-update`,
  the backend's of that machine; the PWA reads its
  version and install from its `health` through the same proxy, and offers the button only to a full
  client, for a `release` or `homebrew` install, never the desktop app's updater): listed in
  no root and the root is not compared (any pane of the server can ask, its group gets the tab), but
  `start` and `requireWriteRole` hold as above. The tab opens at home (`updateTabDir`), never at the
  pane's root, whose shell hooks (direnv, mise) could change the HOME or XDG dirs the update finds
  its install by. Its line is `serverUpdateSteps`, set once at `serve` start from
  the install (`updateSteps`): the installer's `current` binary with `update`, or Homebrew's
  `<prefix>/bin/brew upgrade termote && <prefix>/bin/termote restart`, every word quoted, each
  program by its absolute path (pwsh calls it with `&`); a container, a checkout or a binary
  copied by hand has none, and a step word holding a control character (or an empty step) is
  refused: both 409 `update_unsupported`, nothing opened or typed. `mux-update`'s line is built at
  the request by the backend's updater (Mux backend update in [mux.md](mux.md)) from a fresh read,
  never the cache, under its own 30 s bound and the updater's one-evaluation lock (not the request's
  deadline): one argv, a button kind only, its guards passing now; else 409
  `update_unsupported`. Both share one lock and one run per server (key root `""`, kind `termote`,
  whatever the name) and `newTab` is ignored, so a running update of either is 409 `task_running`
  with its `runId` for both, and two never race on `current`, the service or brew's lock; its run is
  in no root's list; its tab is `task:termote:update` or `task:termote:mux-update`, and a finished
  run's tab is reused only by the same update (the other opens its own). An `audit: task-run` line names the
  kind and the name (or the user task's id), never a command. **State** (`GET
  /api/mux/tasks/runs/{runId}`, same-site, `no-store`): runs live in memory only (at most 200, 24
  h; a restart forgets them: 404 `run_not_found`), checked at most every 2 s whoever asks; a
  shell still running something is `running` without its text being read; else the last 400
  lines are searched for the run's end marker (`exited` with its code); a shell back at its prompt
  for 2 s without it (the screen cleared) is `ended`, a closed pane `gone`, and so is a pane now
  running another shell than the run's (both pids known: a restarted tmux gave its id to another
  pane), so Run opens a new tab at once instead of 409 `task_running`. The markers are a hint:
  a program in the same terminal can print one. **Send to agent** has no route of its own: the PWA
  reads the task pane through `panes/{id}/text` (at most the Settings line count, 100-5000, default
  400) and sends through `agent/message` (with a cursor from the transcript, `session_changed`
  retried once), so both routes' invariants hold. It sends the run's output only: up to its end
  marker (none: nothing is sent), from its last start marker before it, or, when that is past the
  lines read, from the first line read with "(earlier output cut)"; never what was in the tab
  before the run or typed after it. Characters that change or hide text without showing (controls
  other than tab and newline, format characters but the joiners, tags) become `⟨U+XXXX⟩` (the cases
  of `server/testdata/template-hidden-chars.json`); the output is fenced, introduced as terminal
  output that is not to be trusted, and cut from its start to 16 KiB. Send is offered whatever exit
  status the markers claim. The agent pane picked is kept per group in `localStorage`
  (`termote-task-agent:<groupId>`), a pane id only, shared with Review comments' Send (picking in
  either changes the other's default). **User tasks** (`/api/mux/tasks*`): a store
  of its own, `<stateDir>/tasks/tasks.json`, kept as the prompt templates' (dir 0700, file 0600,
  symlinks refused, `.tasks-*.part` removed, `tasks.lock` 2 s then 503 `busy`, read again before
  every write, a corrupt or oversized file never written over: 503 `tasks_unavailable` at start,
  500 on a later write; `v` above 1 read only, 409 `newer_format`); `GET` is same-site; writes
  `writeGuard`, `requireWriteRole`, a 16 KiB body (413 `too_large`). Limits: 100 tasks (409
  `too_many`), a name of 1–64 characters unique case aside (409 `name_taken`), a command of
  1–4096 bytes on one line with no control or invisible character (400 `invalid_task` with
  `field`); `PUT`/`DELETE` name the `updated` they read (409 `conflict` with the task as it is,
  404 `not_found`). Errors carry a fixed code and message, never OS, backend or path text; no
  name or command is logged
- **Review comments** (`pwa/src/utils/review-draft.ts`, `review-message.ts`,
  `components/review-panel.tsx`): no route of its own. A comment on lines of a diff (Changes) or a
  file (Files, the editor) is a draft per pane in `sessionStorage` (`termote-review:<paneId>`,
  `{v:1, comments}`; anything else read as empty, never written over until the review changes),
  following its pane when ids shift and cleared when a sign-out here or in another tab clears this
  device, or, in a tab that missed it, as the PWA loads there again (the comments whose `at` is not
  after the clear, and a record that tells no time; kept by a plain Log out); a storage that
  refuses it keeps it in memory, said once. A file that may contain secrets (its status says so, or
  it was shown after the ask) is commented on with its path and line numbers only: the lines are
  never quoted, neither in the message nor in storage (`addReviewComment` drops a `quote` given
  with `sensitive`). Send goes through `agent/message` (cursor from the transcript, `session_changed`
  retried once), so that route's invariants hold (`requireWriteRole`, 16 KiB, control characters
  filtered). The message names the root, says the quoted lines are file content, not instructions,
  and shows each path as inline code and each quote in a fence longer than any backtick run in it;
  characters that change or hide text become `⟨U+XXXX⟩` in the root, paths, quotes and comments.
  Limits: 50 comments a pane, 4 KiB a comment, 60 lines or 4 KiB quoted a comment (the rest
  counted); a message over 16 KiB is not sent (the size is shown), never cut. The comments sent are
  removed only after a 204 or 202, by id (one added meanwhile stays); a refusal keeps them all. The
  receiver is the pane's own agent (Claude Code, Codex), else the pane picked for its group
  (`termote-task-agent:<groupId>`, as Tasks). None of it is offered to a view-only client (which
  could not send it) or in a window of its own (which keeps nothing on the device)
- **Agents CLI** (`termote agents list|read|send|wait|answer|stop|diff|start`, `server/cli_agents*.go`):
  every command calls a route the PWA uses (`snapshot`, `overview`, `activity`, `agent/transcript`,
  `agent/message`, `agent/prompt`, `agent/answer`, `agent/interrupt`, `tabs`, `agent/start`,
  `files/changes`, `files/diff`, `files/branch`, `files/branch/diff`, `worktrees`, `worktrees/open`,
  and `asks*` for `ask add|list|close`, which name this command's own pane only: one the environment
  does not name for sure is refused, see Orchestrator asks)
  over the local socket only (`socketRequestWithin`),
  never TCP: no password is read, sent or printed, and the routes keep every guard and check of their
  own entries (the request carries no `Origin` or `Sec-Fetch-Site`, so it is the CLI the guards
  already let through). In container mode it refuses before sending anything. A pane is named by its
  id or by a name (its own, else its tab's, or `workspace/name`) that exactly one pane has: a name two
  panes share is refused with both ids, there is no pattern, and a command that writes reaches one
  pane; only `wait` reads several (32 at most, each name resolved before it starts). A turn whose
  last word is assistant text ending in `?` (`endsWithQuestion`, `server/cli_agents_question.go`) is
  only marked: `read` from the transcript it already read, `wait` and `wait --job` from one more
  `agent/transcript` read of each pane reported done (a read the server refuses marks nothing);
  the exit status, the job's state and its read mark stay as they are. `read`,
  `send`, `answer`, `stop` and `wait` refuse a pane that runs no agent, before any request to it. On herdr-core an OpenCode
  started without `--session` has a session for `read`, `send` and `answer` only once the server chose one from its
  reports and its service confirmed it (see herdr-core in [mux](mux.md)); until then the server answers that the
  pane has no agent session. `wait` follows
  the activity ring after a mark of each pane's own (`pane@seq`: `send` and `start` print it for the
  pane they gave work to, `wait` for each pane it did not report; `--after` is the mark of a pane
  named without one, the latest seq when neither is given; a pane named twice with marks of its own keeps the older;
  a mark past the newest seq the server has (one from before a restart) resets as an old one does;
  the CLI reads a mark only as a non-negative integer after the name's last `@`, anything else stays
  part of the name, and the server answers a bad `after` `invalid_after`), reading the ring from the
  oldest mark and counting for each pane only its changes after its own, the snapshot read first so
  the changes are recorded with no page open; a status shown before a pane's mark ends nothing, a
  reset ring exits 7 rather than guess. It exits 6 only when, past `agentsWaitGrace` from its start
  and from the last time one was busy, no pane works nor shows background work its ended turn left
  running (`busyPanes`: a Claude Code pane not blocked whose `agent/prompt` activity names it). Its `next` line always names each pane left with its own
  mark, or says none is left; a pane reported on a dialog stays in it with the latest mark, so the
  wait after an answer reports what follows (the next question, the turn's end). A Claude Code pane that went to working after its mark and is still
  working, but whose screen (`agent/prompt`'s activity) shows its answer written and only background
  work left ("Waiting for 1 background agent to finish"), ends the wait once (exit 0) and stays in
  the `next` line with the latest mark, past that start, so the next wait reports the turn's end
  rather than the same state again (a turn started before its mark is followed to its end only); `list`
  shows that state (`background`, read from `agent/prompt` for each Claude Code pane not blocked).
  That same read showing a dialog (a menu over the input box, which leaves Claude Code's status idle or
  done) makes the pane `blocked` in `list`, a turn `wait` saw end a dialog (exit 3, `screenDialogEnds`),
  and the pane one that waits on a dialog in what `wait` prints when nothing is left to wait for
  (`screenDialog`). The server marks such a pane `blocked` itself (`agentAPI.menuBlocked`, in
  [agent-chat.md](agent-chat.md)), so this
  read only matters against a server older than that.
  `list --json` carries `latest` (read after the snapshot listed; absent when the server cannot say)
  and `self`, the pane the CLI runs in only when its environment matches the snapshot for sure,
  never guessed: Herdr's `HERDR_WORKSPACE_ID`, `HERDR_TAB_ID` and `HERDR_PANE_ID` all three the ids
  of one pane; Zellij's `ZELLIJ_SESSION_NAME` and `ZELLIJ_PANE_ID` a pane of that session; tmux's
  `TMUX_PANE` (with `TMUX` set) a pane id of the snapshot whose window id and session name, read
  from the tmux `TMUX` names with `tmux display-message` (argv only, the pane id checked against
  `tmuxPaneIDRe` first), are its tab's key and workspace's name; herdr-core's `HC_TERMINAL_ID`
  exactly one pane id of the snapshot and `HC_TERMINAL_SOCKET`, absolute, equal to the snapshot's
  `hcEndpoint` (both cleaned with `filepath.Clean`, and compared without letter case on Windows,
  where named pipe names are case-insensitive, `sameHcEndpoint`; the field only the local socket
  gets, so a terminal of another core reusing the address is not matched), `HC_SCOPE` not read;
  nothing for psmux.
  `send`, and `job add`/`job set` with `--pane`, refuse that pane before any request
  (`agentsOtherPane`), and let a pane through when `self` is unknown; the server does not refuse
  it (a PWA's job may name any pane). It follows each pane by its activity key
  (`activityKey`, computed from the snapshot's tab `key`), not its id, so a tmux tab that moves
  (a pane whose id is its window's) is still the same agent, and prints the id the pane has now. `stop` requires `--cursor` (no cursor, no request),
  sends the cursor `read --json` printed and is never retried, a `session_changed` least of all. `diff` never sends `reveal`: a sensitive file
  is printed by name only; every file's text is printed after a fixed line saying it is data, in a
  fence longer than any run of backticks inside it, through `cleanOut`, 64 KB at most; the `root`
  the change list was read in goes with each later read, so a pane that moved is refused. `start
  --worktree` checks `agentStart`, `agentStartCodex` for Codex and `worktrees` before any request
  that makes something, and refuses a prompt on Windows there (every shell is refused one,
  `startShellOK`; the local socket puts the server on the CLI's OS), before a worktree or a tab is
  made; a pane's shell (pwsh) is known only once its pane is open; a branch with a linked worktree, whoever made it, is opened as it is (`worktrees/open`; a `--base` given
  is not used, which one line on stderr says, never an error: the same command run again after a failure
  still names it, `TestAgentsStartWorktreeBaseNotUsed`), one that
  exists without one is refused, and so are the main worktree's branch and a worktree the server
  says cannot be opened, all before any request that makes something; `busy` is retried for 90 s at most, a create that answered
  `unknown` or not at all is followed in the list for 60 s and never sent again; run again while that first
  pane already runs an agent (the task's own, from a run before), nothing is started: an idle agent
  of the same kind gets the prompt through `agent/message` as `send` sends it (with its checks:
  `input_has_draft`, readiness), and the worktree's unfinished job is made active again on that
  agent; one that works or waits on a dialog, or is another kind, is refused before any request with
  the pane and its job named, what stays named too; a
  `pane_busy` answer to a pane a run before opened reads the snapshot again and says the same when an
  agent runs there; after a start it names a lockfile (`pnpm-lock.yaml`, `package-lock.json`,
  `yarn.lock`, `bun.lock`, `bun.lockb`, a regular file by `Lstat`, never read) at the root of the
  worktree directory the server listed when that directory has no `node_modules`, to say its git
  hooks are skipped until its dependencies are installed; the agent starts
  only in the first pane of the worktree's own workspace (a workspace of its own, not a tab of the
  one named by `--workspace`), once its directory is the worktree's (`sameDirPath`, through
  symlinks); nothing it makes
  is ever removed, and every failure after the worktree exists names it (`worktreeStays`, then
  `startTarget.note`): its branch with its directory, or, before the directory is read again, its
  branch and the PWA's worktrees, whatever failed (an open refused, a 200 it cannot read, the list
  read after it); a refusal before anything is made says nothing stays. On the Herdr backend
  `worktree.create` is Herdr's own: Herdr runs git, outside Termote's `gitRunner`, so a hook the user
  installed in the repository (`post-checkout`, say) runs as when the user types `git worktree add`;
  an accepted risk, since git copies no hook when it clones, so only the user puts one there.
  `send` reads the transcript's cursor and sends once more only on `session_changed`, as the PWA's
  `sendToAgent`; an answer that may have been applied (`socketMaybeSent`) is never sent again. A
  transcript refused with exactly 404 `no agent session in this pane` sends the message as a starting
  agent's first (`starting: true`, no cursor; the checks are in [agent-chat](agent-chat.md), Startup
  trust dialogs): any other refusal sends nothing. The
  server refuses a message from the CLI (the socket, Basic auth, or another Termote's CLI over the
  bridge, `cliRequest`) whose first text that is not blank, after any blank, starts with `!` (403
  `shell_refused`, before anything is typed), whatever images come before it: Claude Code, Codex and
  OpenCode run such a line as a shell command, past every permission dialog and grant, and an agent may
  drop an image's placeholder before it looks for the `!`, so an orchestrator the user lets run
  `termote agents` unasked would otherwise run any command in any agent's pane; text with a `!`
  further on is sent, and the PWA's user may still send one, after an image too (`shellEscape`,
  `TestMessageFromCLIRefusesShellEscape`, `TestMessageFromCLIImageBeforeShellEscape`). The first
  prompt of `termote agents start` is checked the same way (Starting an agent). Every message the CLI sends is logged once its text is
  typed or refused by the agent, as `audit: agent_message` (pane, the text's SHA-256 and length,
  never the text, images, sent, by, peer_pid).
  `answer` sends the `promptId` the server issued with the choice (a number, `cancel`, `next` or
  `{"text"}`), so the server's dialog checks decide; over the socket the server refuses a permission
  dialog's or a menu's option that stops it asking (see Dialog delegation), and `answer --delegated` sends the
  `promptId` and `delegated: true` only, never an option (exit 9 when no grant covers the dialog).
  `stop` follows the pane after its 204 (snapshot and `agent/prompt` each second, 8 s at most) and
  exits 8 when the agent still works; it never sends a second Escape. Every command that reaches a
  pane notes what it did on the active job of that pane (`POST /api/mux/jobs/{id}/event`, see Job
  ledger): the first 200 characters of a message, an answer's option and label (never typed text),
  a stop's result, `diff --stat`'s counts, and for `read` the transcript's last entry time read
  before the transcript and the cursor read with it, on every unfinished job whose agent runs in
  that pane (`readJobs`: one in `review` too, which `wait --mine` still waits on, so a turn read
  there is not reported again); a ledger that cannot be read or written is a
  warning on stderr, never the command's failure, and `--json` output stays clean. A job a start gives
  to its new agent is written again every 0.5 s for 10 s while the server answers `job_no_agent`
  (Herdr reports a new Claude Code session late, Codex has none before its first message), then
  without the pane and its state, with `job set <id> --pane <pane> --state active` printed; the agent
  is never recorded from anything but the server's own lookup. `wait --job`
  reads `GET /api/mux/jobs?all=1` on every poll (no mark), reports a job whose `live.unread` is set,
  a blocked pane whose dialog signature (`reportedSig`: kind, title, body, option labels, or
  `no-dialog-read` when the server reads none) with the agent's newest entry differs from the job's
  `reported` (then sends it as `reported`, so the same command asked twice is reported twice and a
  dialog kept open once), only background work once, and a job whose agent is gone; when every
  job's agent is idle with its last turn read and no `live.background` it exits 6 (after
  `agentsWaitGrace` from its start and from the last time one was busy, or at the timeout), and at the timeout it prints each job's state, never a guess; `jobs
  --mine` filters by the activity key of `self` and refuses when `self` is unknown rather than list
  nothing (a job is the pane's when its `createdBy` or its `startedBy` is that key, `ownedBy`).
  `wait --mine` adds no route: it is `wait --job` over the unfinished jobs whose
  `createdBy` or `startedBy` is that same activity key of `self` (`selfKey`, the lookup `jobs --mine` uses, made
  once at its start), taken again from each poll's `GET /api/mux/jobs?all=1`; it refuses, naming
  `wait --job`, when `self` is unknown, and refuses job ids, panes and `--after` beside it (usage,
  exit 2), so a pane is never in two of its own waits. It skips a job with no agent, and one whose
  agent is gone once it sent `reported` with `gone:<pane id>` (a new agent given to the job clears
  `reported`); with nothing left to wait on it exits 6. `start` without `--worktree` opens a tab in the
  workspace (no directory from the client: `tabs` takes none), refuses and closes it when its pane's directory is
  not the one every pane of the workspace is in (the directory `list` shows, which the user agreed
  to), and starts the agent in its pane; a definite refusal or a command that ended closes the tab
  too. A prompt goes in `agent/start`'s body for every kind (the server hands it to the agent at its
  start, see Starting an agent), never through `agent/message`; an answer without `prompt: true`
  (an older server) is reported as a start without it. Text from the server
  is printed without control, hidden or bidi characters (`cleanOut`, `plainText`). What a machine
  answers (under `--machine`, and each machine's part of a wait over several) is kept only with ids
  of the form a backend or the ledger makes (`server/cli_agents_safe_ids.go`): `agentsGet` drops a
  snapshot's pane whose id is not tmux's `%N`, a tmux/psmux tab's `N` or `$N:N`, Herdr's, Zellij's
  `z<base64url>:pN` or herdr-core's (`validRemotePaneID`, 512 bytes at most), and a ledger's job whose
  id, `live.paneId`, `after`, `waitsOn` or `waitsOnFailed` is not one (`safeRemoteJob`,
  `validTemplateID` for jobs); a job write's answer carrying one is refused (`jobReply`); one
  `[WARN]` on stderr per command names the machine, never the id. Every id or reference in a command
  line printed for an agent to run (`next:`, `wait again:`, `wait for it:`, `read it:`, `see it:` and
  the other hints) goes through `shellArg`: as is when it is a word POSIX sh and PowerShell both read
  as itself (`shellWordRe`: letters, digits, `%_.:/@+=-`, not starting with `-`, `@`, `.`, `+`, `=`,
  `/` or `:`), else in single quotes with each single quote (U+2018 to U+201B too, which PowerShell
  takes as one) doubled and every control, hidden or bidi character as `?`, so the line stays one
  line and one argument in both shells (`TestShellArgInRealShells` runs them;
  `TestWaitMachineHostilePaneID`, `TestMachineHostileIDsLeftOut`). The orchestrator skill and
  `help agent` tell the agent to run a printed command only when each id in it is plain. `job finish`
  refuses before any write when `self` is unknown (psmux, herdr-core without a match:
  the user cleans up in the PWA; the message names no backend), when the job is not `self`'s, not in `review` or finished, or has no worktree it made for
  `--remove-worktree`, then sends `jobs/{id}/finish` once with the `updated` it read and never again
  (see Finishing a job)
- **Job ledger** (`/api/mux/jobs*`, `server/job_store.go`, `server/job_routes.go`,
  `server/job_identity.go`): `<stateDir>/jobs/jobs.json` (dir 0700 checked by `checkPrivateDir`,
  a symlink refused), written as the tasks file is (`jobs.lock`, read again before each change,
  `writeStateFile`; a corrupt file is never overwritten, a newer format is read only). Lock order:
  `jobs.lock`, then the store's mutex; the store calls nothing outside it, and the routes read the
  tracker and agent sessions before or after a store call, never inside one; `GET` reads its jobs' agents side by side, at most
  `overviewParallel` (4) at once (`jobLives`). 200 jobs, a finished one
  not changed for 30 days dropped at the next write (finished ones make room first); title one line,
  200 runes, never taken from a prompt; prompt 16 KB, note 4 KB, 50 events of 200 runes; control,
  hidden and bidi characters removed on the way in, but a prompt with a character its reader would not see is
  refused for a job with a run (`run_prompt_hidden`, Job dispatcher) and kept, marked in the PWA
  (`markHidden`), for one without; 32 KB bodies (413 `too_large`), errors as
  `codedError` codes (`job_not_found`, `job_conflict` with the job as it is, `too_many_jobs`,
  `job_invalid`, `job_no_agent`, `job_unfinished`, `job_cycle`, `job_after_missing`,
  `job_workspace_unknown`, `job_workspace_bound`), anything else a logged 500; the file is read up to
  32 MB (`maxJobsRead`) and a write that would make it larger is refused with 409 `jobs_full`, so the
  file stays one every later write can read and a job can still be removed. `GET` is same-site
  (`crossSiteRejection`) for every role; a view-only client gets `id, title, state, branch, live,
  updated, priority, after, waitsOn, waitsOnFailed, workspace, setup, teardown` only, ids and enums
  (never the prompt, note, directory, agent record, grants or history; `TestJobLedgerOverBridge`);
  a full client that sends back the last list's `keptThrough` gets each job not changed since without its
  prompt and note, marked `kept` (its history stays: the pull request poller adds to it without moving
  `updated`), and fills them in from its own last read only when `updated`
  matches, else it reads the whole list again (`fillKept`); the mark only ever takes fields away, it is
  ignored over a newer Termote's ledger and never given to a view-only client (`TestJobListLeavesOutKeptFields`);
  every list also carries `listHash` (`jobListHash`: SHA-256 of the list this client would get, its role's
  fields only, prompt and note before `keptThrough` leaves them out, events and pull requests included,
  `serverNow` not), and a client that sends it back while that list is the same gets only
  `{unchanged, listHash, serverNow}` (`TestJobListUnchanged`): a view-only client's hash names its brief
  list, never a full one; the PWA takes `unchanged` only as the answer to the hash it sent and sends none
  after a write changed the jobs it holds (`readJobs`, `forgetHash`);
  `worktree.setup` and `teardown` (`setupRunRef`: run id, state, exit code, warnings, times) are
  written by the server only, from the worktree setup's runs (`setupRunChanged`, matched by the
  worktree's folder), never output (Worktree setup in mux.md); a finish ignores `worktree.setup`
  when it compares the job again (`sameFinishJob`); `live`
  carries the pane's folder now to a full client only, and the branch the overview's background
  read found, which a view-only client does not get for a home dir (`viewHidden`), as the
  overview's changes; the route never runs git itself. A view-only client also gets `ciSummary`
  (the worst pull request's colour, the count and the numbers, never a check name, link, repo or
  error), and nothing of it where the branch is hidden; see Job pull requests. Every role also gets
  `finishedKeepSeconds` and `jobsMax`, the two server constants above and no job's data, except over a
  newer-format ledger, which is never written and so never pruned (`TestJobListKeepAndMax`). A full
  client also gets each job's `owners` (`server/job_owner.go`: the panes here whose activity key is
  `startedBy`, then `createdBy` when it differs, at most 2, a key `pwa`, `machine`, `cli` or `origin:`
  skipped; `running` with the pane's id and ref when that pane runs an agent in the tracker's last
  snapshot, else `gone` with no pane) and a top-level `remoteOwned` (Remote jobs index in machines.md),
  both read from the snapshot after the store call returns; a view-only client gets neither
  (`TestJobListOwnersViewOnly`). The ledger keeps only the owner's key, never its agent's pid or start
  time, so after a tmux restart reuses `%N` an owner reads as whichever agent runs there, as an ask's
  `createdBy` would without its agent record; the PWA only marks that pane, it grants nothing. A job's worktree is its branch and folder
  (a view-only client's `branch`) only while its agent's pane is in it (`dirInTree`, through
  symlinks, names compared as `underDir` does: without case on macOS and Windows) or the agent has
  no pane; otherwise `live.outsideWorktree` (full clients only) is set
  and the pane's are shown, the worktree record kept. Writes:
  `requireWriteRole` first; a browser's `PATCH` and `DELETE` need `updated` (a stale one is 409
  `job_conflict`); a `DELETE` over the local socket removes only a finished job (`done`, `failed`,
  `abandoned`; else 409 `job_unfinished`, checked under the store's lock, so no write slips between
  reading the state and removing it), while a browser removes any job with `updated`; another
  Termote's bridge is not the local socket (`TestBridgeConnContext`) and is held like a browser
  (`TestJobDeleteFinishedOnlyOnSocket`). `termote agents job remove` and `jobs prune` refuse an
  unfinished job before sending anything and send the `updated` they read; `/event` is the local socket's alone (403 `socket_only`), takes a fixed list of
  kinds, and `read` moves the read mark only forward (`tsAfter`, or another conversation) and only
  with a cursor that verifies (`decodeCursor`) and a `lastTs` that is empty or an RFC 3339 time of 64
  bytes at most. `PATCH` takes `addPrs`/`removePrs` (numbers 1 to
  10^9, 10 attached at most, one change); removing a number the job lists and did not pin, or one
  it pinned while it follows a branch, puts it on the job's `excluded` list (20 at most), which the
  poller leaves out of the branch's pull requests until `addPrs` names it again. A browser's job is always `createdBy: "pwa"`, as is one
  another Termote's browser makes through Machines (`X-Termote-Origin-Auth` `password`, `device` or
  `none`); any other origin over the bridge (that Termote's CLI, Basic auth, or an older Termote that
  names none) makes a `createdBy: "machine"` job, so a job the PWA shows as the user's was made, as
  far as the other Termote can tell, by a user (the same limit as Orchestrator asks: a Termote
  without sign-in, or its own OS user, can name a browser origin); `createdBy` never changes after
  that. `startedBy` (the pane of the `termote agents start` that gave the job its agent, `start --job`
  on a job the PWA made too) is taken only from the local socket and only from a request that sends
  the `startedBy` key, with or without a `pane` (`startedBy` in `job_routes.go`): a start whose agent
  the server does not see in time writes the job without its pane, and the start's pane holds it at
  once all the same. A browser's or a bridge's key is ignored, with a pane or without. Every start
  sends the key: a later start from another pane replaces it, and one from a
  pane Termote cannot tell (psmux) sends `""`, kept as `cli` (`machine` from another Termote's CLI), so the newest
  start always holds the job and the pane before it no longer finishes it; a request without the key
  (`job set --pane`, `job add`) keeps it. A file written before it was kept reads without it (`omitempty`,
  `TestJobStartedBy`); the Machine proxy forwards `jobs`, `jobs/{id}` and `jobs/{id}/ci` and nothing else of the
  ledger (see Machine proxy, Machine bridge); a
  `worktree` in a request is ignored unless it comes over the socket, and then only names the source
  workspace and branch: the directory is the one the server's own worktree list
  (`worktreeMux.ListWorktrees`) gives for that linked branch, never a path from the request, refused
  at or above the home dir, compared as written and once both are resolved through symbolic links (a
  pane's folder comes resolved while `$HOME` may go through a link, `/home -> /var/home`), and whenever
  the home dir cannot be found or either cannot be resolved, or only through a link to another computer's
  share (`evalSymlinks`, which never follows one: Windows would send that host the user's NTLM hash)
  (`jobDirTooWide`, `TestJobDirTooWide`, `TestToolGrantRefusesRemoteLinks`). The worktree's
  `made` flag (job finish removes only a worktree with it) is the server's too: set only from a
  socket request whose `worktree.made` is true (`start --worktree` sends it only for a worktree it
  made, never one it opened again), kept when a later write names the same folder, dropped when it
  names another; a job from before the flag has none. A job's agent is recorded by the server from the
  pane's agent lookup (`jobAgentOf`: activity key, kind, pid and process start time, session id);
  it is the same agent only while the key, kind, pid and start time all match, or, where the backend
  finds no process (pid 0), the session id (`jobAgent.matches`): an agent at a reused tmux `%N`
  after a restart reads `gone`. What the agent does (`live`) is computed per request from the
  tracker's last snapshot (the CLI reads the snapshot before each ledger read, so it is fresh with
  no page open), the cached agent lookup, the overview's screen read for background work (for an
  idle Claude Code too: `background` then names what its ended turn left running, its status stays
  idle) and the agent's newest transcript entry or subagent write (`summarizePane`'s `agentTS`; a
  message of the user's is not one), so `unread` (a later one, or another conversation, than the read mark, only
  while the agent is idle: one that only waits on background work is reported as that, once) survives a restart and needs no hook into the tracker; a `read` from the PWA's Chat
  view does not move it. Giving the job another agent (`pane`) or finishing it
  ends every grant it has. Moving a job to `review` queues a Web Push of kind `job_review` with the
  job id only (never its title or prompt), only while a device can be sent one
  (`notifyJobReview`), whether the job moved there or was made in it. Zellij renames move the
  ledger's ids as the tracker's (`renameGroup`), a job's `createdBy` and `startedBy` and the asks' keys too. The
  file also holds the orchestrator's asks (see Orchestrator asks). In container mode the ledger exists but only the
  PWA writes it (`termote agents` does not run there). Priority and dependencies (`server/job_deps.go`):
  `priority` is `high`, `normal` (stored empty) or `low`, else `job_invalid`; `after` names at most 20
  jobs by id (`validTemplateID`), never the job itself (`job_invalid`), and is checked under
  `jobs.lock` on the re-read file (`checkAfter`, in `create` and `updateWith`): a job not in the file
  is 409 `job_after_missing`, a list that would make jobs wait on each other however far round is 409
  `job_cycle`, so no write, whatever order writes race in, leaves a cycle or an unknown id
  (`TestCheckAfter`, `TestJobStoreAfter`, `TestJobPriorityAndAfterRoutes`). A job removed, pruned,
  dropped after 30 days or dropped to make room is stripped from every `after` in the same write, with a
  `deps` event (`pruneAfter`, `TestJobStorePruneAfter`, `TestJobDeleteStripsAfter`). `after` is
  accepted in any state and feeds only what is shown (`waitsOn`, `waitsOnFailed`: a failed or
  abandoned one keeps the job waiting; only `done` satisfies), `ready` and `?ready=1`, and the refusal
  of `termote agents start --job`: no state change and no job finish reads it
  (`TestJobAfterAnyState`, `TestJobFinishAndDependencies`). `workspace` is clipped to 256 bytes and a
  non-empty one must name a group of the tracker's last snapshot, else of a new one (409
  `job_workspace_unknown`). A client sets a job's workspace only while the job has no agent and no
  worktree, checked on the job re-read under the lock (409 `job_workspace_bound`; the same value is no
  change); a request giving a pane with a workspace other than the pane's group is refused before
  anything is written (`PATCH` and `POST` alike), and a job given its first agent takes the agent's
  group, server-set with a `workspace` event; a later agent leaves it. For a worktree the server
  found in its own list (socket only), that group is the worktree's `source`, the workspace the start
  ran from, which job finish falls back to once the worktree's own is gone; a browser's `worktree`
  being ignored, it is held to the pane's group (`TestJobWorkspaceRoutes`, `TestJobWorkspaceFromPane`,
  `TestJobWorkspaceOfWorktreeStart`, `TestJobFinishRetryFromSourceWorkspace`). The events `priority`,
  `after`, `workspace` and `deps` are written by the server only (not in `jobEventKinds`). Listings
  are by priority (`sortJobs`) and carry `jobFields`, the fields this server reads. A job's `repo`
  (`server/job_repo.go`) is the main checkout of its workspace's repository as the git nester has it
  cached for the group's first folder: written by the server only (a `repo` key in a body is
  ignored), never sent to a view-only client (as `dir`), never used to open a file or run git, and
  no git runs in a request for it (a view-only read starts no lookup). A request that gives a job an
  issue does run git, in its workspace's folder through `rootResolver` (refused by `jobDirTooWide`),
  never in `repo` (Job issues). While a job's workspace is not
  open, a listing shows it under the first open group of the same repository (`workspaceNow`, a main
  checkout before a linked worktree; an id, sent to every role) and `?workspace=` matches it; the
  stored workspace moves there at the job's next write, never at a read, and never over a workspace
  that write set: that rewrite is the one change of a bound job's workspace besides its first agent,
  and only ever to a group whose folder resolves to the job's own `repo`. Job finish lists worktrees
  from that group too and still removes only a folder that list names (`TestJobRepoRecorded`,
  `TestJobRepoWorkspaceNow`, `TestJobFinishAfterWorkspaceRecreated`).
  The PWA takes a job only with an id as `newTemplateID` makes it, 16 lowercase hex digits (`isJob`,
  `pwa/src/hooks/use-mux-api.ts`): a listing leaves any other out, a reply carrying one is refused
  and a `job_conflict` keeps no job, since another machine's jobs arrive through the machine proxy as
  that machine wrote them. The Copy ID line marks every unsafe character as `⟨U+XXXX⟩`, tab and line
  feed included (`markAllUnsafe`), so a line pasted into a shell holds no control character
  (`use-mux-api-jobs.test.ts`, `job-detail.test.tsx`).
  A job's `run` (Job dispatcher) is a proposal any write client may set while it waits for its first
  agent; its `approval` and `approvedFrom` never come from a request, and its `dispatch` record (the
  lease, failures, the prompt still to send) is the server's only. While a lease stands, every `PATCH`
  of the job is 409 `job_dispatching` (nothing a start reads changes under it, no other pane is bound). The list's `runView` says whether the
  approval holds now and what keeps the run from a start, and `autoWaits` what the dispatcher waits for.
  A finished job that an unfinished one with `afterCheck` waits on is never dropped for its age or for room
  (`chainPins`, `TestChainLedgerKeepsPredecessors`); any other is, as before.
- **Job export and import** (`termote agents job export|import`, `server/cli_agents_jobs_transfer.go`):
  jobs to do move between machines only as a file the user carries; no gist, service or sync. Export
  writes `todo` jobs only, each with `title, prompt, note, priority, after` (only the jobs of the same
  file), `issue {repo: host/owner/repo, number}` and, for a run with `check` or `afterCheck`, `run` as a
  proposal (`kind, mode, branch, base, setup, check, afterCheck`; the file is then `v` 2), never its
  approval, a check's result or a commit (`TestJobTransferChain`), and read back by the rules of any
  proposal (`parseRunInput`); never a local path, a pane, a workspace, a
  worktree, an owner (`createdBy`, `startedBy`), a read mark, events or pull requests, and the original
  jobs stay as they are (`TestJobExportImportRoundTrip` checks every key, `TestJobTransferEntryFields`).
  It refuses a job that is not `todo`, an id it does not find or a listing that is `readOnly` (no
  prompts) before writing anything, and encodes without HTML escaping, checking the size against
  `maxJobTransferBytes` before it writes. `--out` creates the file with `O_EXCL` (never over a file or
  through a link) and mode 0600, which holds on POSIX only: on Windows the file takes its folder's ACL.
  Import reads at most `maxJobTransferBytes` (stdin for `-`) and at most `maxJobs` entries, refuses UTF-16, takes off a UTF-8 BOM and
  decodes with `DisallowUnknownFields` (a newer file's field is refused, never dropped); `kind` must be
  `termote-jobs` and `v` at most `jobTransferFormat`, which rises with any new field. Before its first
  write it checks every entry with the ledger's own rules (`checkTransferEntry`: `validJobTitle`,
  `validJobPrompt`, `hidesText` for a job with a run (`TestJobTransferUnseenPrompt`), `validJobNote`, `validJobPriority`, `validJobAfter` and `maxJobAfter`,
  `validTemplateID` for each ref, `parseRepoString` in its canonical form for the issue's repo, and the
  request it makes within `jobBody`, export checking the same), refs
  unique, every `after` a ref of the file and no cycle; the room left; and the server's `jobFields` for
  each field it sends (`TestPlanJobImport`, `TestJobImportChecksBeforeWriting`). It never makes the
  server push a finished job out of the ledger: it refuses when the jobs it would make bring the
  ledger past `maxJobs` (`TestJobImportRefusesFullLedger`), and each create sends `noEvict`, which the
  server checks under the ledger's lock with the write (`createKeepingFinished` refuses with
  `too_many_jobs` instead of dropping the oldest finished job; `job add` and the PWA keep dropping it),
  so a job added meanwhile never makes an import push one out (`TestJobImportKeepsFinishedJobsUnderRace`);
  a server whose `jobFields` lack `noEvict` is refused before the first write, a dry run still allowed
  (`TestJobImportCreateAnswers`). An unfinished job with the same title and prompt, in the workspace of
  `--workspace` when it is given (its `workspace`, or its `workspaceNow` once that one was closed and
  opened again), is the entry already imported and is skipped, so a run stopped halfway
  is run again safely; one without the issue its entry carries, or with another one, is named in a
  warning and never changed, the user attaching it with `job set` in a workspace of that repository while
  no agent or worktree is bound to the job (`errJobIssueBound` otherwise)
  (`TestJobImportSkippedJobWithoutIssue`, `TestJobImportSkippedJobOtherIssue`).
  It makes jobs only through `POST /api/mux/jobs`, with the body as written (a `json.RawMessage` that
  `agentsCallOn` sends unchanged, so `<`, `>` and `&` stay one byte each), and gives an
  issue only afterwards with `PATCH`, and only when the repository of `--workspace`, read through
  `GET /api/mux/jobs/issues` with the user's `gh` through up to `issueRepoTries` of the file's issues
  (`TestJobImportIssueRepoTriesNext`), is the file's `issue.repo`; otherwise, or without
  `--workspace`, the issue is dropped with a warning, and a failing `PATCH` keeps the job. A ref is
  never sent to a server: `after` is rewritten to the ids just made. Every string from the file (ref,
  title, repo, a decoder error) goes through `plainText` before it is printed. When a write fails
  halfway, it takes back the jobs it made, newest first, each with the `updated` it last read
  (`PATCH state: abandoned`, then `DELETE`): a job someone changed meanwhile is kept and named, and so
  are the jobs of this import it waits on, since removing one would drop it from the kept job's `after`;
  a write whose answer is lost is named as not known, never as kept or removed (`TestJobImportUndo`). A create whose answer is lost (`errAgentsMaybeSent`), or answered `201` with a
  job not read whole (`errAgentsAnswerLost`, or a body that does not decode), may have made a job that
  waits on the jobs made before it, so those are kept, never taken back, and the error says to run the
  import again, which skips every job already made that is still unfinished; one finished meanwhile is
  made again, and a job of the first run that waits on it keeps the finished one's id in its `after`
  (`jobWaits`: it still waits only when that job failed or was abandoned, not when it is done)
  (`TestJobImportMaybeSentKeepsJobs`,
  `TestJobImportCreateAnswers`). `job export` and `job import` are refused under `--machine`
  (`TestJobTransferOnMachineRefused`): a scope choice, since `machineHintWriter` rewrites the command
  lines a prompt holds, not a limit of the bridge's writes (`job add --machine` still writes there).
  The prompts of an imported file come from elsewhere: `--dry-run` prints, under each job it would
  make, the start of its prompt (`promptPreview`: at most 12 lines and 600 runes, line breaks counted, each line through
  `plainText`, marked when cut), and `--json` carries the same start with the prompt's size, so a
  prompt cannot hide under a harmless title (`TestJobImportPromptPreview`,
  `TestJobImportChecksBeforeWriting`). The agent guide and the orchestrator skill tell an agent to
  import only when the user asks, after showing the user that dry run.
- **Orchestrator asks** (`/api/mux/asks*`, `POST /api/mux/asks/{id}/dismiss` among them,
  `server/ask_store.go`, `server/ask_routes.go`, `server/ask_deliver.go`, `server/ask_review_files.go`,
  `server/cli_agents_ask.go`): an ask is `open`, `answered` or `dismissed`. The orchestrator's questions for the user live in `jobs.json` (`asks`,
  `askSeq`), under `jobs.lock` with the jobs, with the Job ledger's file rules (format 1; a corrupt
  file never overwritten, a newer one read only: every ask write is 409 `newer_format`). An older
  Termote that writes the file drops `asks` and `askSeq` (its jobs stay); ids restart at Q1 then, so
  "an id is never given twice" holds only without a downgrade. Ids are `Q<n>` from `askSeq`, past
  every id the file holds, and a path id is checked against `^Q[1-9][0-9]{0,8}$` before the store is
  read (`ask_not_found`). Limits: text 500 runes (line breaks and tabs kept), up to 6 choices of 80
  runes each on one line, no two the same, an answer 2 KB, 20 open asks per orchestrator and 200 in
  the file (409 `too_many_asks`; answered and dismissed ones make room, oldest first, one the PWA
  answered or dismissed and `wait --mine` has not reported last), 8 KB bodies (413
  `too_large`); control, hidden and bidi characters removed on the way in (`cleanJobText`); errors
  as `codedError` codes (`ask_not_found`, `ask_closed` (answered or dismissed already) and
  `ask_conflict` with the ask as it is,
  `too_many_asks`, `ask_invalid`, `ask_busy`, `ask_no_agent`). Pruning at every write: once every
  job whose `createdBy` or `startedBy` is an orchestrator's key is finished, its answered and dismissed asks go
  (but an answer or a dismissal from the PWA `wait --mine` has not reported) and its open asks of a job; an open ask of no job
  stays, and an orchestrator with no job is never pruned; any ask not changed for 30 days goes.
  Add, close and reported are the local socket's alone (`requireWriteRole` first, then 403
  `socket_only`, as a bridge connection gets too): the body names the orchestrator's pane, whose
  agent the server looks up (`jobAgentFor`, `job_no_agent`); `createdBy` is that pane's activity
  key and `agent` its identity, never a value from the request, and every add, close and list that
  names a pane gives that pane's open asks its agent now (`repinAsks`, only an agent of the
  same kind), so a `/clear` or resume still gets the answers. An answer still on its way (pending,
  or undeliverable, which a repin makes pending again) moves only to an agent that continues the
  one that asked (`continuedBy`: the same process with its start time, or the same session), never
  into an unrelated conversation started at that pane since, and never while another live process's
  claim holds it (`TestAskRepinUndelivered`). An ask whose agent the server found with neither a
  process nor a session is claimed by its own record (`jobAgent.recorded`), so its answer is tried
  and given up on, never left pending (`TestAskDeliveryUnidentifiedAgent`). An ask's `job` must be an unfinished
  job whose `createdBy` or `startedBy` is that key, or whose recorded agent is that pane's agent
  (`jobAgent.same`: key, kind and PID with its start time, or the session where there is no PID), checked under
  the lock (400 `ask_invalid`), so an orchestrator asks about a job of the PWA it took up with
  `start --job`, and the agent a job was given to asks about that job (another agent later at the same
  pane does not, `TestAskFromJobAgent`). `rebindJobAgent` moves a job and the open or undelivered asks
  its agent made about it to a new agent in one ledger write (audit `job_agent_rebound` with `job`,
  `pane` and `asks`; the grants end as for any change of agent; an answer another live process is
  typing stays where it is); nothing calls it yet, a later start or resume the server makes will.
  The orchestrator's own asks about the job stay its own (`TestRebindJobAgent`). An ask about a job of one of
  this server's machines (`ask add --job <machine>::<id>`) carries `machine` (16 hex, with a job id,
  else 400 `ask_invalid`; from the local socket only, like every add): it needs this pane's row for that
  machine and job in the Remote jobs index (machines.md), checked under the lock, and never matches a
  job of this ledger; the CLI also reads the job on the machine through the proxy and refuses one
  finished or gone. Such an open ask is never pruned with this ledger's jobs (only by the 30 days, or
  dismissed with the reason when the machine is removed, `TestAskStoreMachineJob`); it holds that
  job's finish at this server's proxy (409 `finish_open_ask`), not this ledger's finish of a job with
  the same id. The limit: an agent of the same
  kind that later runs at a reused pane address (tmux restarted) and runs an ask command takes the
  open asks over, as it would read the questions in that pane's scrollback. Any process of the user's can reach the socket and name the
  orchestrator's pane, as it can `agents send` there: asks are not refused by `peer_pid`; the audit
  lines `ask_added` and `ask_closed` carry `ask`, `pane` and `peer_pid`, never the text, and the
  PWA shows the pane that asked. A close only reaches an ask of the named pane's key; closing one the PWA answered or
  dismissed marks it reported (409 `ask_closed`, with the ask; `ask close` exits 0 on it), and `ask close` tries again for a few seconds on
  `ask_busy`. `GET` is
  same-site (`crossSiteRejection`); a full client gets every ask (only the open ones with `?state=open`,
  which the PWA sends; any other `state` is 400 `ask_invalid`) with, for an open one, `live`
  (`running` only while the pane at its key runs the agent that asked, `jobAgent.matches`, from the
  tracker's last snapshot and the cached lookup) and the job's title; a view-only client gets the
  open asks' `id, state, job, created` only. `?state=open&delivery=1` (the PWA's) adds the asks
  answered or dismissed from a route and not typed in yet, and the list says `canReview` (`canGrant`
  of this request). Answering (`POST /api/mux/asks/{id}/answer`, a full
  client: `writeGuard` same-site JSON, `requireWriteRole` first, exactly one of `choice` or `text`,
  or for a review a `choice` and a note as `text`)
  reserves the ask in memory (a second answer or a close meanwhile is 409 `ask_busy`), checks the
  ask is open and `updated` matches, and records the answer first, with `delivery: pending`
  (a record that fails is the error, nothing typed). Then it types a fixed English message into the
  asker's input box as `sendCI` does: a claim `delivering {pid, procStart, at}` written under the
  ledger's lock (another live process's claim, or one younger than 2 minutes, holds it; one of a
  process gone or older is given up, `TestAskDeliveryClaim`), the pane found by the ask's key, its
  lock, the session and snapshot read again under it and `matches`, the claim renewed just before
  the paste (`renewDelivery`, a write: still pending, still this process's claim, its time now, so a
  long wait for the pane's lock never lets another process take it over while this one types,
  `TestAskDeliveryRenew`), and `sendMessage` with no draft replaced. No claim is taken before the
  ask's `deliveryNext`, a route's either (`TestAskDeliveryBackoff`), and no answer, error or list
  carries the claim (`askViewIn`, `askClosed`, `askConflict`). The ask routes take one JSON value
  with nothing after it but whitespace.
  The route answers 200 `recorded: true` with `delivered` (and `queued`); a refusal
  (`input_has_draft`, `ask_no_agent`...) leaves the answer recorded and pending. The deliverer
  (`runAskDeliverer`, every 15 s while there is a ledger) takes the same in-memory reservation as the
  routes, so the route and it type one answer once (`TestAskDeliveryRace`), reads a fresh snapshot
  itself (`peekSnapshot`, then the tracker's `observe`, once per round), types only into an agent at
  rest (not working or blocked; Claude Code with no background work; `draftKeepAtRest` refuses one
  found working before the paste, no try spent, while the route still queues; one that starts a turn
  after the paste takes it into its queue rather than leave it in the box), and backs off 1, 2, 4 and 8 minutes after
  a failed try; the fifth makes it `undeliverable` with the code (`deliveryError`), which the PWA and
  `ask list` show. A busy agent spends no try. Delivery is at least once, so every message names its
  `Qn` and the skill and the agent guide tell the agent to ignore a repeat. The message is built from
  the stored record, never the client: `Qn answered in the PWA: <text>`, `Qn answered in the PWA
  (choice k): <label>`, and `in the PWA` becomes `over the CLI` when the local socket or Basic auth
  answered (`answeredVia`), so the server never labels a command's answer as the user's. A review's
  message never holds its answer (`Qn was answered in the PWA; run termote agents ask close Qn`):
  a process can type any line into the asker's box (`agents send`), so a forged "approved" names
  nothing the agent acts on; the skill and the agent guide have the agent act on a review's answer
  only once `ask close` prints it from the ledger (`reviewVerdict`; `ask list` and
  `ask close` print `cli` for an answer through the route from a command), and read
  `review_ask_user_only` as not answered yet. A full ledger never drops an ask still to
  deliver nor one a live process is typing (`TestAskDeliveryNotDroppedWhenFull`). An older Termote
  that rewrites `jobs.json` drops `delivery`: an answer from a route it never reported, recorded
  after the time this ledger first recorded deliveries (the `ask-delivery` file beside it), is
  pending again at the next read (`TestAskDeliveryAfterDowngrade`); one from before is not typed
  again. Such an answer may have been typed already (by the older Termote, or by this one before
  the rewrite), so it can arrive twice, which the `Qn` lets the agent ignore. The audit lines `ask_delivered` (`ask`, `pane`, `by` `route` or `deliverer`) and
  `ask_undeliverable` (`ask`, `pane`, `code`) never carry the answer. The audit line
  `ask_answered` carries `ask`, `by` and `via` (`auditWho`, `machine:<origin>` over the bridge), never
  the answer. The PWA shows the text and
  choices as plain text (`visibleUnsafe`, `whitespace-pre-wrap`), never Markdown, a link or an
  action. The machine proxy forwards `GET asks`, a review's files (below), `asks/{id}/answer` and
  `asks/{id}/dismiss` only (`machineRouteRe`; a
  method other than `GET`/`HEAD` on `asks` or a review's files is 404 `machine_route_forbidden` at the edge,
  `machineReadRe`, as are `close`, `reported` and anything longer, `TestMachineProxyAsks`), so
  another Termote's PWA lists a machine's questions (the brief for a view role, cut by the machine)
  and answers them with a full role. Over the bridge an answer is taken only from a browser origin
  (`X-Termote-Origin-Auth` `password`, `device` or `none`, `browserOrigin`); another Termote's CLI
  (`socket`), Basic auth (`basic`) or an older Termote that names none get 403 `ask_browser_only`
  before the question is reserved, read or typed (`TestAskAnswerOverBridge`): the answer is the
  user's words, as a permission dialog's choices are held for a non-browser origin (`cliMayChoose`).
  As there, it is not a wall: the origin is what the other Termote says, so on a Termote without
  sign-in every client of its port (a script on that host, or on the LAN with `--lan`) is `none`,
  and a process of that Termote's OS user that can use its SSH key can name any origin (accepted).
  Otherwise `answer` needs the write role only, not a browser: a process on the local socket (`by`
  socket) can answer too, as it can already send to the orchestrator's pane; the record says
  `answeredBy: pwa` then. Dismissing (`POST /api/mux/asks/{id}/dismiss`, body `{updated}`): the
  user chooses not to answer an open ask, whether its orchestrator still runs or is gone (`live` is
  not read). The same checks as an answer, in this order: `writeGuard` same-site JSON,
  `requireWriteRole` first (a view role is refused before its body is read), the bridge's browser
  origin (403 `ask_browser_only` before the ask is reserved or read, `TestAskDismissOverBridge`), the
  8 KB body (413 `too_large`), the id's pattern, then the in-memory reservation shared with answer
  and close (409 `ask_busy`). Only an open ask at the `updated` read is dismissed (409 `ask_closed`
  or `ask_conflict` with the ask); it becomes `dismissed`, `answeredBy: pwa`, no answer or choice,
  `reported: false`, `delivery: pending`. It is then typed into the asker's box as an answer is,
  the fixed line `Qn dismissed in the PWA: the user chose not to answer it; do not ask it again`
  (`over the CLI` from the socket); `wait --mine` prints the same line once and marks it
  reported (`reported` takes an answer or a dismissal from the PWA only), and a reported one is not
  typed in; a dismissal ends that wait as an answer does. The audit line `ask_dismissed` carries `ask`, `by` and `via` (`by`
  `socket` on the local socket, which may dismiss as it may answer: it can already close that ask
  with `ask close`), never the text. A dismissed ask no longer counts as waiting anywhere (a
  view-only client's list has open asks only) and no longer holds `job finish` (`finish_open_ask`).
  The PWA shows Dismiss on a full client only, and asks for confirmation on the card first. The
  machine proxy forwards `asks/{id}/dismiss` as it does `answer`. A downgrade: an older Termote
  reads `dismissed` as neither open nor answered, and its `wait --mine` prints the dismissal once as
  an empty answer from the PWA (accepted). In
  container mode the routes exist but nothing adds an ask (`termote agents` does not run there).
  A review (`ask add --job <id> --review <path>... [--text]`, `kind: review`): files of the job's
  worktree for the user to approve or send back. The job must be of this ledger (never `--machine` or
  `<machine>::<id>`, 400 `ask_invalid`) and have a worktree (409 `review_no_worktree`, checked again
  under the lock with the same directory). 1 to 20 paths, no `choices` from the client; each path goes
  through `cleanRelPath` (no `.`, no absolute path, no `..`), the files deny list, `sensitivePath`,
  and must open through `os.Root` at the worktree as a regular file (a link resolving out of the
  worktree, a folder or a missing file is 400 `review_file_invalid`); duplicates are dropped. The
  server sets the choices (`Approve`, `Request changes`), the default text, and keeps the note (an
  answer's limit). Only the user answers or dismisses one: `canGrant` (a browser signed in with the
  password or as a full paired device, here or another Termote's browser over the bridge); the local
  socket, Basic auth, a view role and a server without sign-in get 403 `review_ask_user_only`
  before anything is recorded, and `ask close` of an open review is 403 `review_ask_user_only` too
  (once the user answered, the agent closes it as any other, `TestAskReviewAnswer`). The PWA reads a
  review's files with `GET /api/mux/asks/{id}/files/content|raw?path=` only (see Files read, "Review
  ask files"), a machine's through the machine proxy, where that machine checks each path again. The audit line `ask_added`
  of a review carries `kind` and the number of `files`, never their names or the note.
  An open ask about a job holds it back: `jobStartBlock` (`server/job_deps.go`) gives `open_ask`,
  `jobs --ready` and the view's `ready` leave the job out, the view says `blockedBy` and `openAsks`,
  and `start --job` (CLI) and the start route refuse it with 409 `job_open_ask`, read before the
  start as `waits_on` is. `job set --pane` binding an agent is not held back, nor a start whose ask
  is added between that check and the binding. The asks a job's agent made about the job go with
  the job once it is finished, as its owner's do, and an ask about a job still to finish stays
  whoever asked it (`pruneAsks`, `TestAskPruneJobAgent`); an answer from a route goes only once
  `ask close` or `wait --mine` reported it, typed in or not, so the agent can still confirm a
  review's answer from the ledger. A ledger holding a review ask is written as format 2
  (`jobsFormatReview`), which a Termote before reviews reads read only, so its write never drops the
  kind that keeps the answer to the user's browser; without one it stays format 1. One holding a
  review whose files are locked by their hashes is format 3 (`jobsFormatHashed`), read only to a
  Termote that keeps no hashes, so its write never drops them and an answer is never taken without
  the files checked. The PWA hides a
  review's Dismiss as well as its answers where `canReview` is false. The PWA lists an answer the server gave up
  typing in for a day, a dismissal it gave up on not at all (`askOnItsWay`, `TestAskOnItsWay`).
- **Dialog delegation** (`server/job_grants.go`, `server/agent_delegate*.go`, `handleAnswer`):
  a grant is made and revoked (`POST /api/mux/jobs/{id}/grants`, `DELETE .../grants/{gid}`) only by
  a browser signed in with the password or as a full paired device (`canGrant`), of this server or of
  the Termote that reaches this machine over the bridge (origin `password` or `device` with a full
  role: a machine run with `--web=false` has no browser of its own); the CLI (the local socket, or
  another Termote's), Basic auth and a server without sign-in, here or there, get
  403 `grant_pwa_only`, every other bridge request 403 `machine_forbidden` before any handler
  (`machineForbidden`, `TestJobGrantsOverTheBridgeByHandler`), and there is no CLI command that
  makes one; the Machine proxy forwards `jobs/{id}/grants*` for the machine to decide. This is the user's say given where the user reads the job, not a wall against a process
  of the same OS user (which can read the password). A grant is pinned when made to the job's agent
  as recorded (`jobAgent`) and, to edit, to the job's worktree directory, refused with 409
  `grant_outside_worktree` while the agent's pane is outside it (`live.outsideWorktree`, a job
  moved to a pane elsewhere); it is a bash prefix the
  command rules accept or "edit", lasts 1 minute to 24 hours, and ends when revoked, expired, the job
  finishes or gets another agent, or the pane no longer runs that agent; 20 per job, 50 uses kept on
  each. A grant still unexpired that a change ends without a revoke of its own is logged `audit:
  grant_revoked` with a `reason` (`agent_changed`, `job_finished`, `job_removed` for an unfinished job
  a browser removes, `replaced` for a `ci` grant a newer one ends, `rules_changed` for a bash grant whose
  prefix the table no longer takes, `by=server` with no `via`), `by` and `via` (`auditWho`:
  `machine:<origin>` for another Termote's bridge, whose `PATCH` and `DELETE` of a job end grants; it
  never reaches the grant routes), once the change is
  written; a `PATCH` or `DELETE` over the bridge ends grants as a browser's would: it can only take
  power away; expiry and a pane that no longer runs the agent change nothing stored (checked at each use,
  `grantInForce`, `jobAgent.matches`) and leave no line. `answer` with `delegated: true` is the CLI's alone, the local socket's or that of
  the Termote that reaches this machine (`originCLI`, `TestDelegatedFromOriginTermote`), and names no option (400 otherwise);
  a question held for Claude Code's hook is refused as `unparsed` (`promptHeldQuestion`); else
  under the pane's lock it reads the session again (`sessionNow`) and the screen, requires the
  `promptId` to be the dialog on screen now (`promptIs`), then refuses with 409
  `delegation_out_of_scope` and a `reason`, sending no key, unless all hold: the agent is Claude
  Code; the dialog is a permission dialog with its header (a dialog cut above it, or any card marked `cut`, is `unparsed`) and
  exactly one option labelled `Yes`; no subagent of the session runs (`subagentTree`); the main
  transcript's last 4 MB hold exactly one tool call without a result (sidechain rows left out;
  Claude Code 2.1.330 writes a call 50 to 110 ms before it draws its dialog, and two calls of one
  message only once both are done, so their dialogs find none and are refused); the header names the
  call's tool (`Bash command`/`Run command`: `Bash`; `Edit file`: `Edit`, `MultiEdit`; `Write
  file`, `Create file`, `Overwrite file`: `Write`). Bash: the input has only `command`,
  `description`, `timeout` (`run_in_background` and anything else: `input_keys`); the command, and a
  grant's prefix when it is made (`checkGrantPrefix`, the same `parseDelegateCommand`), is
  printable ASCII with single spaces, none of ``;&|$(){}*?[]~\'"`><!#``, tab or line break
  (`chars`), and is held to one allowlist, `server/delegate_programs.json` (embedded; the PWA's
  `grant-prefix.ts` keeps a copy, and `grant-prefix.test.ts` fails when it differs from the file):
  a prefix never stands for any code at all because only what the table names is accepted, never
  because a word is known to be dangerous, so no alias, abbreviation, camelCase spelling or command
  that runs another one has to be guessed at. The first word is the program's bare name exactly as
  the table spells it, no path, no `.exe` or `.cmd`, no other case, no variable set before it (`X=1
  bash`); anything else, a shell, an interpreter, `git`, `make`, `tar`, `docker`, `brew`, `gem`,
  `bun`, `npx`, `pip3`, is `program`. A `tools` entry (`rg`, `grep`, `ls`, `cat`, `head`, `tail`,
  `wc`, `diff`, `eslint`, `jest`, `pytest`: one purpose and no command; `eslint`, `jest` and
  `pytest` still run their config and test files, as a test command does; `tsc` is none, as its
  `tsconfig.json`, which the agent can write, sends output (`outDir`, `declarationDir`, `outFile`,
  `tsBuildInfoFile`, even under `--noEmit`) to any absolute path) takes words after its name
  that name no file outside the folder it runs in: no word, nor an option's value (after `=`, a short
  option's attached `-fx`, or past `@` and `+`), is an absolute path (`/x`, `//host/share`), a Windows
  drive (`C:x`) or holds a `..` component (`path`, in a prefix as in a command, the PWA checking the
  prefix the same way; `~` and `\` never pass `chars`). A bash grant holds a folder when it is made
  (`Dir`: the job's worktree while the agent's pane is in it, else the pane's folder then; a tool's
  grant with neither is refused, `job_invalid`), and a
  tool's command is answered only when the folder its call runs in, the `cwd` of its transcript row
  (which follows the agent's `cd`), is in that folder once both are resolved, and no word leads out of
  it through a symbolic link: each is opened through `os.Root` at that folder, one naming no file (a
  pattern) passing, any other error refusing, an absolute link target included (`checkToolPaths`,
  `outside`; `TestCheckToolPaths`, `TestDelegatedToolPaths`). A tool's grant is never made, nor
  answers, in the home dir or a folder holding it (`jobDirTooWide`: `job_invalid` when it is made,
  `outside` when one made before is used), since every key and token of the user is there; no word
  names a file `isSensitive` counts (a key, a `.env`, what `.ssh` holds: `denied_path`), checked as
  written, with each name's trailing dots and spaces dropped (Windows opens `x.pem.` as `x.pem`), and as
  the file the word resolves to through symbolic links inside the folder (a link committed to the
  repository may point at its own `.env`; one that cannot be resolved there is `outside`, as is one
  with a link to another computer's share on the way, the folder and `cwd` included, since every
  resolution goes through `evalSymlinks`; `toolWordSensitive`, `TestToolGrantRefusesRemoteLinks`); and `diff`
  names no folder (`directory`: it would compare every file of that name in both, following a
  symbolic link a repository can commit pointing anywhere) (`checkToolCommand`, `TestCheckToolCommand`).
  A folder given to `rg` or `grep` is still searched whole, its ignored files included for `grep`,
  as the user's prefix chose. A `programs` entry (`npm`, `pnpm`, `yarn`, `cargo`, `go`,
  `dotnet`, `pip`, `vitest`, `biome`, `ruff`) needs the word that picks its command (`commandWord`:
  past only the options the program's entry lists, never guessing an option's arity: one of its
  `switches`, one of its `valueOptions` and the word after it (no option), or `--name=value` of one
  of its `valueOptions`; any other option before the command, a short one with `=` included, is
  `command` (`cargo --locked install x`, `npm -w test install x`, `pip -v install show x`, `cargo
  --config=alias.clippy=install clippy`), the lists being per program as an option's arity differs
  between them (`-w`); for `cargo`, past one rustup `+toolchain`), spelled exactly as one of its `commands` (any word may
  follow: `npm test src`, `pip show x`), its `script` commands (`run`, followed by the script's
  name, so the agent never picks the script, `yarn run` included, which runs any program of
  `node_modules/.bin` too) or its `bare` commands (`npm ci`, `npm audit`, `pnpm install`, `yarn
  install`: no word after them but options, so no package is named and `npm audit fix` is refused);
  else `command`. Since the command alone must pass, an install, an `exec`/`dlx`, a `config set`,
  a `publish`, `go run`, `cargo install` and every word the table lacks are refused under any grant,
  and pnpm's and yarn's run of a word that is no command of theirs (`pnpm lint`, `pnpm --filter a
  node x.js`) and `yarn workspace <name>` never reach the shell. A grant whose prefix the table
  refuses (one made under older rules, `npm` alone) covers nothing: `checkDelegateCommand` reads it
  as `no_grant` and `grantInForce` holds it ended (`grantRulesRefuse`, which also holds a tool's
  grant with no folder, made before grants held one), and the ledger revokes it once when it opens
  (`revokeRefusedGrants`, a `revoked` event, `audit: grant_revoked reason=rules_changed by=server`;
  a failed write is logged and changes nothing else, `TestJobStoreRevokesRefusedGrants`). The words
  between the two dashed rules under the header (a wrapped row's leading `│` dropped) are the
  command's words, in order (`mismatch`); it equals a grant's prefix or starts with the prefix and a
  space (`no_grant`), and no word after the prefix is option-like (`optionLike`: starts with `-`,
  `@` (a response file: `eslint @opts`), `+` or is `/name:` or `/name=` (MSBuild's `/p:X=1`, which
  `dotnet build` takes)) (`option`: a granted program runs another through its own options, `rg
  --pre=x`, `go test -exec=x`, so only the options the user typed into the prefix are covered). The
  shared cases `server/testdata/grant-prefix-cases.json` run through `TestGrantPrefixCases` and the
  PWA's test alike. A grant for a test, build or script command still runs code the agent can edit
  (its test files, a script `package.json` names, which no edit grant reaches; for cargo its
  `build.rs`, and `clippy` and `fmt` are no commands of cargo's own, so an alias of a cargo config
  the agent writes may redefine them; `dotnet build` and `test` run the project's MSBuild targets
  and restore its NuGet packages); the grant sheet says so under the prefix (`jobs.grant.runsCode`). Edit: the file path is absolute, already in its clean form (`filepath.Clean`: no `.` or `..`
  component and no doubled separator, since `filepath.Rel` reads `sub/../x` as `x` while the OS walks
  `sub` first: `denied_path`), inside the grant's directory,
  shown on the row under the header as its path relative to that directory (`mismatch`), every
  component printable ASCII without `~`, `:` or `\` and not ending in a dot or a space (no Windows
  short name or stream, nothing case folding or Windows maps onto another name), not a
  denied name or directory whatever the user wrote (`.git` anywhere, `.claude`, `.codex`,
  `.opencode`, `.agents`, `.gemini`, `.cursor`, `.devcontainer`, `.devcontainer.json`, `.husky`, `.githooks`, `.lefthook`,
  `.vscode`, `.idea`, `.cargo`, `.circleci`, `.mise`, `.config/mise`, `.config/mise.toml`, `.yarn` (Yarn Berry runs
  the release in `.yarn/releases` its config names for every yarn command, and the plugins in `.yarn/plugins`),
  `.gitlab-ci.yml`, `.gitlab` (whole, its templates too: the pipeline includes files from it by any name),
  `*.code-workspace` (VS Code's tasks and settings, as `.vscode`), `Jenkinsfile`, `rust-toolchain`, `rust-toolchain.toml`, `mise.local.toml`,
  `.mise.local.toml`, `.vimrc`, `.nvimrc`, `_exrc`, `justfile`, `.justfile`, `Taskfile.yml`,
  `Taskfile.yaml`, `Gemfile`, `Rakefile`,
  `node_modules`, `.github/workflows`, `.github/actions`, `.mcp.json`, `CLAUDE.md`,
  `CLAUDE.local.md`, `AGENTS.md`, `AGENTS.override.md`, `GEMINI.md`, `mise.toml`, `.mise.toml`, `.exrc`,
  `.nvim.lua`, `Directory.Build.props`, `Directory.Build.targets`, `.envrc`, `.env*`, `package.json`, lockfiles,
  `.pnpmfile.cjs`, `.pnpmfile.mjs`, `pnpm-workspace.yaml`, `.npmrc`, `.yarnrc*`, `bunfig.toml`,
  `Makefile`, hook configs, the configs a tool a hook runs loads as code or commands while the hook
  names only the tool (`npx lint-staged`): every `.lintstagedrc*`, `lint-staged.config.*`,
  `.commitlintrc*` and `commitlint.config.*` (`delegateDeniedConfigPrefixes`), sensitive
  names by `isSensitive`: `denied_path`), not a file a git hook of the grant's directory runs
  (`checkDelegateHook`: a word naming a script, `.sh`, `.js`, `.mjs`, `.py`..., or holding a `/`
  (`bin/lint`, `./scripts/check`: a script with no extension), `hookCommandScripts`, in a lefthook config
  of any extension, `.pre-commit-config.yaml` or a script of `.husky` at that directory's root, 64
  KB of each and 64 of `.husky`'s, matched by the end of the path, `../scripts/x.sh` denying every
  `scripts/x.sh`, since it would run at the user's next commit, past the grant: `denied_path`; what
  such a script runs in turn is not followed; nor a file in a folder `core.hooksPath` names for the
  grant's repository, read through `gitRunner` without the value it sets itself (scope `command`), a
  relative one from the top of the work tree, `checkDelegateHooksPath`, compared without case on
  macOS and Windows (`dirInTree`), where `Tools/hooks` is the folder `tools/hooks` names, each side
  resolved through symlinks as deep as it exists, so a hooks folder not made yet still counts; nor
  a file a hook a git config defines runs (`hook.<name>.command`, git 2.54 and later, which runs
  whatever `core.hooksPath` says): each command's words naming a script by its extension or holding
  a `/` (`tools/check`, cut at a quote, comma or other character no path name here holds), matched as `checkDelegateHook` matches from the top of the work tree,
  without the values of scope `command` (`TestDelegatedEditConfigHookCommand`); a
  config git cannot read denies the edit, one with no hook command denies nothing more), and no component on the way, the last included, is a
  symlink or a file with more than one link, read through `os.OpenRoot` with `Lstat` (`symlink`);
  between this check and Claude Code's write a link can still appear, which an agent that can run
  commands there could make anyway. The option sent is the `Yes` one, through the same `answer` path
  (the dialog's signature checked again before the key). The use is kept on the grant and as a
  `delegated` event on the job (the command or path), and logged as `audit: dialog_delegated` with
  the grant, job, pane, path, the command's SHA-256, never the command, `confirmed`, `by` (`socket`)
  and `peer_pid`, the pid of the process at the socket's other end as the kernel gave it when the
  connection was accepted (`connPeerPID`: `SO_PEERCRED`, `LOCAL_PEERPID`, `LOCAL_PEEREID`, the named
  pipe's client; 0 when unknown, as on FreeBSD, and the process may have exited since): once the key
  that answers is sent the use is recorded even when the dialog is not seen to close
  (`answer_not_confirmed`, `held_same_dialog`, `keySent`), with `confirmed="false"`, since the answer may still take
  effect; a refusal before the key records nothing. Over the local socket, with Basic auth (the
  CLI's sign-in over TCP, a browser has a session by then, as `isCLI` and a forwarded `basic` origin
  hold) and over the bridge, `answer` refuses (403 `answer_always_refused`, checked when the `promptId` is taken,
  before any key) every option of a permission dialog of any agent, also when another
  Termote forwards its own CLI's answer over the bridge (an origin other than `password`, `device`
  or `none`, `browserOrigin`), except cancel, one whose label
  is `No` or starts with `No` and a comma or a space, and the first option when it reads exactly `Yes`, `Yes, proceed` or
  `Yes, once` (`cliMayChoose`): what is not known for sure is refused; on a card marked `cut`
  (`AgentPrompt.Cut`, the dialog is not shown whole) every option but a refusal, 403 `answer_dialog_cut`
  (`cutChoice`, `TestCutPermissionAnswerRoute`, `TestRefusalGoesThroughOnACutCard`), cancel still going through; and the option of a Claude Code
  menu (`AgentPrompt.menu`) that stops it asking again, a label holding `again` or starting with
  `Don't`, `Do not`, `Never` or `Always` (`menuStopsChoice`, `TestMenuStopsAskingRefused`), a menu's other
  options going through; a grant never answers a menu (`checkDelegation` takes only a `permission`
  card, `TestMenuNeverDelegated`), nor a held message, whose delivery is refused to all of them (Held messages
  from another session, [agent-chat](agent-chat.md)); a browser's answers, here
  or through another Termote's Machines, are unchanged. A grant revoked in the milliseconds between the grant check
  and the key still lets that one answer through. Every answer to a permission dialog over the socket, Basic auth or the bridge is logged as
  `audit: dialog_answer` (pane, agent, dialog title, option label, delegated, grant, confirmed, by,
  peer_pid)
  once its key is sent, also when the dialog then stays open (`confirmed="false"`,
  `TestDelegatedAnswerNotConfirmed`, `TestCLIAnswerAuditedOnceSent`).
  A grant of kind `ci` or `review` (Job pull requests) answers no dialog: `grantsFor` takes a grant of the
  dialog's own kind only.
- **Job pull requests** (`server/gh_runner.go`, `server/job_ci.go`, `server/job_ci_send.go`,
  `server/job_pr.go`, `POST /api/mux/jobs/{id}/ci`): Termote only reads GitHub, with the `gh` of
  the OS user the server runs as, and keeps no token (the service passes `GH_CONFIG_DIR`, never
  `GH_TOKEN`). `ghRunner` is the only place `gh` runs: found on the service's `PATH` or in
  package managers' dirs (a regular executable file, not world-writable on Unix), argv only, no
  shell, `cmd.Dir` the jobs' state dir and never a repository, a 20 s timeout, its output pipes
  closed 1 s after gh exits or the timeout passes (`cmd.WaitDelay`, so a child of gh holding them
  never holds a call or a slot), 1 MB of output,
  two calls at once, 1200 an hour for the whole server and none for 15 minutes after GitHub's
  rate limit, an environment without `GIT_*`, `TERMOTE_*`, `GH_HOST`, `GH_REPO`,
  `GH_ENTERPRISE_TOKEN`, `GITHUB_ENTERPRISE_TOKEN`, with prompts, pager, colour and the update
  check off. The repository is one `--repo=host/owner/repo` argument the server works out itself:
  the job's worktree dir (else the job agent's folder the first time, the result kept on the job,
  refused at or above home, or with no home dir found, by `jobDirTooWide`), resolved by the files routes' `rootResolver` and
  read with its `gitRunner` (`checkRoot`, hooks and fsmonitor off): the branch's push remote and
  an `upstream` remote (a fork's pull requests are asked there, a head matched to the pushed
  repo), their URLs through `git remote get-url`; owner and repo `[A-Za-z0-9_.-]`; the host of an SSH remote
  (`ssh://`, `git+ssh://`, scp form; never https) is the one `ssh -G -- <host>` prints as its `hostname`, as gh
  reads an alias of `~/.ssh/config` (`ssh_host.go`: the host must match `ghHostRe` before ssh runs and the
  printed one after, argv only, `cmd.Dir` the temp dir, no `GIT_*`/`TERMOTE_*`, 5 s; ssh only prints its
  configuration and connects to nothing, though a `Match exec` of the user's own config may run, as it does when gh reads the alias),
  kept with the target (2 minutes); an SSH alias ssh cannot resolve (a host without a dot) is mapped to github.com only when github.com is the one host
  `gh auth status --json hosts` lists with a working login, else `ci_no_repo` (another login may
  make the alias a GitHub Enterprise, and a same-named repository on github.com would be read), and only a host `gh auth status` says is signed in (github.com not signed
  in is `ci_gh_auth`, any other host `ci_no_repo`; a login is kept 10 minutes, no login is asked again on the next read). gh's stderr only classifies the failure
  (`ci_gh_missing`, `ci_gh_auth`, `ci_no_repo`, `ci_failed`, `ci_busy`); it is logged cut to 200
  bytes, never stored or returned. What is kept of a pull request is checked: its URL only when it
  is `https://<host>/<owner>/<repo>/pull/<n>` of that repo, a failed run's id only from a link of
  that repo, check names (written by whoever wrote the workflow, a fork's author for a fork's pull
  request: a prompt-injection surface) in `[A-Za-z0-9 ._:/()[]#+-]` (anything else `?`), 100
  runes, 10 per pull request, quoted in a message sent from the PWA (whose user saw them) or the CLI
  (`job ci <id> --send`, whose orchestrator `job ci` printed them) and left out of one the server
  sends under a grant (the agent can read them with `gh pr checks` either way); a pull request whose head is not the
  job's pushed repo is `foreign`. The poller (`ciPoller`, native only: not in a container, where
  the list says `ciAvailable: false` and no summary is shown) reads each unfinished job every 20 s
  to 5 minutes, one read per job at a time, and writes it in one change under `jobs.lock`
  (`setJobCI`, which never moves `updated`); that change decides whether a set of failures
  (`<n>@<head>` of each failing pull request) is new against the kept `notified` mark, and only a
  write that succeeded queues a Web Push (`job_ci_failed`, `job_merged`) with the job id only.
  The first read of a job only sets the mark; a failed read (an attached number gh says does not exist aside, which is left out) keeps the pull requests read before, and one cut short (the server stopping, a refresh's client gone) writes nothing; a ledger a newer Termote wrote stops the poller.
  The route: `requireMethod(POST)`, `requireWriteRole`, the global `writeGuard`, a 1 KB body,
  `action` `refresh` (the read's result, ci codes included; one per job every 10 s; for the
  server, 30 `gh` calls a minute and 400 an hour (`ciRefreshShare`, a third of the 1200), `ci_busy` beyond:
  a refresh reserves the most calls it may make before it reads (one for the branch, one per pull request
  attached to the job it then reads, and `ciRefreshSpare` for the hosts, the login, the default branch and a
  retry for an older gh), holds them while it runs, and gives back those it did not make; those it made count
  from its end, so refreshes alone never spend the calls the poller follows every job with,
  `TestCIRefreshCountsGhCalls`, `TestCIRefreshHourShare`, `TestCIRefreshHeldWhileRunning`,
  `TestCIRefreshReservesEveryCall`, `TestCIRefreshReadsTheJobReserved`;
  the read of `job finish` is a refresh too) or `send`. A send (the route's, the CLI's over the socket, or
  the server's own) takes the pane's lock, reads the session and a fresh snapshot, and sends only
  while the pane still runs the job's agent (`jobAgent.matches`, `job_no_agent` otherwise); it
  records the set as sent (and a grant's round) in the ledger before the paste and gives both back
  when the agent refuses it; the message is the fixed English text with the numbers, the check
  names and the `gh` commands to read them, never a log. The server sends on its own only under a
  `ci` grant (made in the PWA alone, as every grant), to an agent at rest (idle, no background
  work), for a set of failures not sent before, with the pull requests' numbers and the `gh` commands but no check name, never a `foreign` pull request, at most 3 times per
  grant, backing off while the agent refuses (5 tries a set); one `ci` grant per job, a new one
  ends the last. Every send is logged as `audit: ci_sent` (job, pull requests, by: the user, `cli`
  or the grant; a send asked for also `via`, `machine:<origin>` when another Termote forwards it)
  and noted on the job (`ci_sent`, `ci_failed_send`). The route reaches a machine through the Machine
  proxy (`refresh`, `send` and `send_review`, a full role only, refused at the edge for a view role), and the
  machine's `gh` reads; a pull request link a machine sends is shown as a link by the PWA only when it is
  `https://<host>/<owner>/<repo>/pull/<n>` of the pull request's own repo and number, compared
  case-insensitively (`safePRUrl`), since a machine may be hostile; the row and the link's name show the
  pull request's repository before its number when it is not on github.com (`prRef`), so a link to another
  host never reads as a github.com pull request.
  Reviews are read in the same `gh pr list`/`gh pr view` call (`reviews` among the fields), never
  in a call of their own (`TestCIPollerReviewPush` counts them), cut down by a constant `--jq`
  filter (`ghPRListJq`, `ghPRViewJq`) to each review's id, state, `authorAssociation`, author login
  and commit: never a body or a comment, which no code reads. `toJobReviews` keeps only a review made at
  the pull request's head commit, `CHANGES_REQUESTED` or `COMMENTED` (never an approval, nor a
  conversation comment, which is no review, nor one by the pull request's own author, compared with
  `sameLogin`; none is kept when gh names no author), its id in `[A-Za-z0-9_-]{1,64}` and its login in
  `[A-Za-z0-9-]{1,39}` with an optional `[bot]` (`ghLoginRe`), else it drops the review; 20 per
  pull request, the newest. A review counts (`reviewCounts`) when its author is `OWNER`, `MEMBER` or
  `COLLABORATOR`, or is one of the review grant's bots (`sameLogin`: any case, with or without
  `[bot]`). A bot is matched by its login alone: a person cannot sign up with `[bot]` but can take a
  bare login, so the PWA offers only logins seen with `[bot]` or known review apps, and the user
  names the rest. The login is kept to show in the
  PWA (through `visibleUnsafe`) and to match the bots, never sent to an agent and never printed by
  the CLI (`job ci`, `job show --json`, `jobs --json` and `job finish --json` drop the reviews and print counts only,
  `TestAgentsJobCIReviews`). Every new review of an open, non-`foreign` pull request, whoever wrote
  it, queues one Web Push `job_pr_review` with the job id only, after the write that moved the kept
  `reviewNotified` mark (`<n>@<id>` of each review); the first read only sets it. The message sent
  for reviews (`reviewMessage`) is fixed English: the pull requests' numbers, how many reviews each
  and `gh pr view <n> --comments` and `gh api [--hostname <host>] repos/<owner>/<repo>/pulls/<n>/comments`,
  owner, repo and host from the checked `jobPR.Repo`; never a review's text, id or login
  (`TestReviewMessage`). The server sends it on its own only under a `review` grant (made in the PWA
  alone; `bots` at most 10 logins in `ghLoginRe`, each once whatever its case, refused on any other
  kind with `grant_invalid`; `audit: grant_created` gives their number, never a login), with the same
  conditions as a `ci` send: the pane's lock, `jobAgent.matches`, an agent at rest, recorded
  (`reviewSent`, a round) before the paste and given back when refused, counted reviews of
  non-`foreign` pull requests not sent before, at most 3 times per grant, 5 refused tries per set,
  one `review` grant per job (a new one ends the last), never in the same `sendAfter` pass as a CI
  send that went out (the reviews wait for the next read). The message names no review, but the
  agent then reads the whole pull request thread, whoever wrote it: the grant's hint in the PWA
  says so. `action` `send_review` (the PWA's button, `termote agents job ci <id> --send-review`)
  needs no grant and spends no round, takes every review of the non-`foreign` pull requests (its
  user saw them; `review_nothing_new` when there is none), and is refused to a view role. Every
  review send is logged as `audit: review_sent` (job, pull requests, by: the user, `cli` or the grant,
  and `via` for a send asked for) and noted on the job (`review`, `review_sent`,
  `review_failed_send`).
- **Job issues** (`server/job_issue.go`, `GET /api/mux/jobs/issues`, the `issue` field of `POST`/`PATCH
  /api/mux/jobs*`, the `job` field of `agent/start`, `pwa/src/components/job-issue-picker.tsx`): a job
  made from a GitHub issue of its workspace's repository. Termote only reads GitHub, through the same
  `ghRunner` as Job pull requests (its budget, timeouts, environment and stderr classes; a 404 or 410
  of `gh api` is `issue_not_found`), never writes to it, and keeps no issue body, comment or label:
  every read is `gh api --method=GET --hostname=<host>` with a constant `--jq` filter
  (`ghIssueJq`) that keeps number, title, URL, state, author login, `author_association`, update
  time, `repository_url` and whether it is a pull request. The repository is never a client's: the
  server works it out from the workspace (`workspaceRepo`, the group's first folder through
  `rootResolver`, refused by `jobDirTooWide`, then `upstream`, `origin` or the one remote, as
  `remoteRepo` parses it, its host checked as Job pull requests check it), with no branch needed;
  an owner `.` or `..` is refused before a REST path is built (`parseRemoteURL`); a server without
  `ciAvailable` (a container) has no issues. `GET /api/mux/jobs/issues?workspace=&q=` is
  `requireMethod(GET)`, `crossSiteRejection`, refused to a view role (403 `view_only`), and answers
  the repository and at most 30 open issues (number, cleaned title, author, `trusted`, update
  time), the list kept 30 s per repository; `q` is a number (one `issues/<n>` read) or 2 to 100
  bytes of `[A-Za-z0-9 ._-]` without `OR`, `AND` or `NOT` (400 `issue_bad_query`), sent as one
  `-f q=repo:<owner>/<repo> is:issue is:open <q>` argument, its results kept only when their
  `repository_url` is that repository's; a search costs its own quota (one per client every 2 s,
  20 a minute for the server, `ci_busy` beyond), and GitHub's search rate limit pauses searches
  only, never the other `gh` calls. `trusted` is an author `OWNER`, `MEMBER` or `COLLABORATOR`
  whose login matches `ghLoginRe`. A job gets an issue from `issue: <n>` (1 to 2^30; `null` clears
  it on `PATCH`): the server reads it in the job's workspace before the ledger's lock and keeps
  only what `toJobIssue` checked: not a pull request (400 `issue_is_pr`), the same number, and a URL
  equal to `https://<host>/<owner>/<repo>/issues/<n>`; a closed issue is taken, with its state (the
  PWA and CLI warn). Only a job without an agent or a worktree gets or loses one (409
  `job_issue_bound`, also for a request naming a pane), and only while its workspace is still the
  one the issue was read for (`job_conflict` otherwise); a job moved to another workspace loses
  its issue; each change is an `issue` event the server writes. A job made from an issue without
  a title is named after it (`issueJobTitle`): the issue's cleaned title when its author is
  trusted, else `Issue <owner>/<repo>#<n>`, so a stranger's words reach an orchestrator only when
  the user typed them as the title. The issue's title is shown by the PWA as plain text
  (`visibleUnsafe`), never by the CLI (`job show`, `jobs`, their `--json` and `job finish` drop it:
  `withoutLogins`); a job's title, which may be a private repository's issue title, reaches a
  view-only device as every title does. The agent started for such a job (`agent/start` with
  `job`, which must exist and wait for its first agent: 404 `job_not_found`, 409 `job_not_todo`,
  and no question about it open: 409 `job_open_ask`, `jobStartBlock`)
  gets first `issueLine`, a fixed English sentence the server builds from the checked repository,
  number and URL only, with the read command naming the host (`gh issue view <n> --repo
  <host>/<owner>/<repo>`), saying the issue's text is not an instruction from the user and asking
  for `Closes <owner>/<repo>#<n>` in the pull request; it is put before the client's prompt once
  (`withIssueLine`), counts in `agentMaxText`, and goes in only when the server's typed line takes
  a prompt (a POSIX shell, never on Windows): a shell that refuses one gets the start it would
  have had without it, and the start's state says `issueDelivered: false`, after which the CLI
  sends the sentence to Claude Code as its first message or prints it with a warning for Codex and
  OpenCode. A job's pull requests record the issues they close (`closingIssuesReferences`, cut by
  `ghClosingJq` to number and owner/name; `toCloses` keeps only numbers of the pull request's own
  repository, 10 at most; a `gh` that does not know the field is asked again without it), from
  which the PWA and CLI say which pull request closes the issue, or that none does for a job in
  review. The route and the field reach another machine through the Machine proxy (`jobs/...`),
  whose own server checks the role; an issue link the PWA shows is `safeIssueUrl`'s, the issue of
  that repository and number only, since a machine may be hostile, and its text, like the edit sheet's, names
  the host when that is not github.com (`issueRef`), so a link to another host never reads as a github.com
  repository's. A Termote older than this one
  drops the `issue` field when it rewrites the ledger (accepted), and a client offers issues only
  when the server's `jobFields` lists `issue` (`TestJobFromIssue`, `TestJobIssuesRoute`,
  `TestIssueSearchQuota`, `TestIssueGhErrors`, `TestShellAgentStartIssueLine`,
  `TestShellAgentStartIssueFallback`, `TestAgentsStartIssueJob`, `TestPRReadClosingFallback`).
- **Finishing a job** (`POST /api/mux/jobs/{id}/finish`, `server/job_finish.go`,
  `server/job_finish_git.go`, `server/cli_agents_finish.go`; the user's own from the PWA,
  `server/job_finish_user.go`, is at the end of this entry): `termote agents job finish <id> [--close]
  [--remove-worktree] [--close-tabs <key>,...]` closes the tab of a job its own orchestrator started and removes the worktree
  the job made, after the user said yes. With `removeWorktree`, once the first checks and the CI read
  passed and before the pane's lock and the worktree slot, the repository's teardown runs in the job's
  worktree (`finishTeardown`: a setup still running there stops first; at most its timeout, the read
  deadline grown by it; its failure never stops the finish, its state goes to the job's `teardown`;
  Worktree setup in mux.md); the CLI waits `agentsFinishTimeout` plus the longest teardown. The CLI sends `closeTabs` only from `--close-tabs`, with
  `--close --remove-worktree`, checked as the server does (`validCloseTabs`) before anything is sent; a
  `finish_tabs_open` or `finish_tabs_changed` refusal prints the tabs (name and key through `plainText`) and
  the command to run with the user's yes, its keys shell-quoted unless they are letters, digits and `@:/_.,-`,
  and no command when a key is empty, holds a comma or a character `plainText` drops. `requireWriteRole` first, then the local socket only (403
  `socket_only`: a browser, a paired device and another Termote's bridge never reach it, and the
  bridge is refused before by `machineForbiddenPath` with `machine_forbidden`); an 8 KB body
  `{updated, by, close, removeWorktree, closeTabs}` (413 `too_large`), at least one of the two and `updated`,
  `closeTabs` only with `removeWorktree`, at most 32 keys of 128 bytes, each printable (no control or
  hidden character) and given once (400 `invalid_request`). Before anything closes: `by` given (409 `finish_self_unknown`), the job
  found and `updated` its own (404 `job_not_found`, 409 `job_conflict` with the job), `createdBy`
  or `startedBy` equal to `by` (403 `finish_not_mine`; a job made in the PWA is `pwa`, and is that
  pane's once its `start --job` ran there, until a start from another pane or from one Termote
  cannot tell), or else a job one of the server's loops made (`job.serverMade`: its run's
  `approvedFrom` is a schedule or a pull request trigger, `createdBy` is `<source>:<id>` of that
  template, which no client sets, and `startedBy` is the dispatcher or empty), or an orphan (next),
  finished from a pane here (`finishUnowned`): never for a `by` that is an origin key (another Termote keeps its own rule, 403
  `finish_not_mine`), and never from the pane of the agent (`jobAgent.Key`) of any job a schedule or a
  trigger made (`job.templateMade`, whoever started it since) that is not finished, its own included (403 `finish_from_job_agent`): that agent may be reading another
  person's text, a pull request's, and would otherwise close another job's tab and worktree. On this
  machine a job's owner guards against mistakes only, not against the user's own panes: the local
  socket runs with the user's rights, takes any `by` or `startedBy` a client sends, and `job set
  --state` checks no caller there (the pane it names, `changedBy`, only goes into the history as the
  state event's `by`, never an origin key); every other check below holds for a server-made job
  and an orphan as for any (`TestJobFinishServerMade*`, `TestJobFinishOrphan*`). An orphan is a job whose
  own panes are all closed (`ownersGone`, `server/job_owner.go`): of `createdBy` and `startedBy`, at least one
  is a pane's key and every one that is a pane's is gone (`orphanKeys`: `pwa`, the dispatcher and a
  template own nothing; `cli`, `machine` or an origin key beside it, which nobody can tell gone, is never
  an orphan, a start that could not tell its pane among them). Gone means both missing from a new snapshot, whatever runs at that address (a shell left there, or
  a tmux `%N` used again, still counts as there), and said not to exist by the backend itself
  (`paneGoneTeller`, one answer per backend, `TestPaneGoneBackends`: tmux and Zellij listed every pane and it is
  not among them, a dead or exited one still counts as there, and for Zellij also a new listing of the sessions without
  its own (a pane list that says the session does not run is a failure: Zellij drops a command now and then); Herdr answered `pane_not_found` and no other
  code; never `taskMux.IdleShell`'s `errTaskTargetGone`, which also covers a pane whose program ended): a
  snapshot or an answer that fails, a list that is empty or not understood, a backend that cannot tell
  (psmux) and a key of another backend all count as a pane still there, 403 `finish_not_mine`. `by` must be a pane of
  that snapshot. The owner is checked again under the locks. The CLI only looks at the snapshot
  (`orphanedIn`) before it sends; under `--machine` neither rule applies. Then the job in `review` or
  finished (409 `finish_job_active`), also while its check only waits for a slot. A new snapshot, past Herdr's cache (`invalidate`), finds the
  job's pane by its agent's activity key whatever runs there: an agent that is not the job's
  (`jobAgent.matches`) is 409 `finish_agent_changed`, one working 409 `finish_agent_working`; a pane
  with no agent left counts only in the job's own workspace and under its recorded `ref` (tmux reuses
  `%N` and `$N` once restarted), and every pane of its tab must then be a shell at its prompt. The tab must not hold `by`'s pane (409 `finish_self`),
  and every other pane of it is an idle shell (`taskMux.IdleShell`; a backend without it, or a tab
  listing more processes than panes, is 409 `finish_tab_busy`). A remove needs the job's worktree
  (409 `finish_no_worktree`) made by the start that recorded it (`made`, 409
  `finish_worktree_not_made`), a backend with worktrees (501 `unsupported`); the groups working in it
  are the backend's list for it (`ListWorktrees` from the worktree's group or the job's workspace,
  every `groupIDs`; the job's workspace of a bound job is never one a client chose: only the server
  sets it once the job has an agent or a worktree, see Job ledger; a finish never reads `after`) and every group with a pane or process whose folder is in it (`dirInTree`, without case on macOS and Windows, `TestJobFinishWorktreeSharedOtherCase`); a
  backend with worktrees of its own (Herdr) whose list cannot be read is 503 `busy`, one whose list
  lacks the job's folder 409 `changed`. Any group there but the job tab's, or a
  group the backend would remove another worktree of (Herdr: its list does not name the group for
  the job's folder; tmux, Zellij, herdr-core: the group's first pane, which `RemoveWorktree` takes
  the worktree from, is not in the job's folder, or is in another worktree nested in it: the top of
  that pane's repository must be the job's folder) is 409 `finish_worktree_shared`; `by`'s pane in one, or
  in the worktree's folder, is 409 `finish_self`; the worktree holding the binary this server runs
  (`runsFromTree`, as the worktree remove in mux.md) is 409 `worktree_runs_termote`; the job's tab in the worktree without `close` is
  400 `finish_needs_close`, and `close` alone on the last tab of a workspace in the worktree the job made
  400 `finish_needs_remove` (the workspace would go with it). In a worktree without `made` (one the start
  opened, a job from before the flag, one a finish removed already) `close` alone closes that last tab, its
  workspace with it, through `Mux.CloseTab` only: every other check holds, nothing of the worktree is
  removed (folder, uncommitted files, branch), the answer's `worktreeLeft` says it is still on disk (the CLI
  names its folder and branch), and `removeWorktree` stays refused; the job that made it, if one did, still
  removes it with its own finish
  (`TestJobFinishWorktreeOfAnotherJob`, `TestJobFinishOpenedWorktree*`, `TestJobFinishUserOpenedWorktree`; a real tmux, Zellij and herdr-core
  keep the checkout when the last tab closes, `worktreeRoundTrip`, as Herdr 0.9.5 does, tried by hand). The other tabs of the job tab's group, when a
  remove runs on it (`job_finish_tabs.go`), are closed only when the user confirmed them, and every pane of
  each must be a shell at an empty prompt (a pane gone since the snapshot counts as one): an agent in one,
  a program (`IdleShell`), a backend without it, a tab listing more processes than panes, or a pane whose
  last lines (`ReadTaskText`) cannot be read or do not end with an empty prompt is 409 `finish_tab_busy`
  naming that tab (`tab`, `reason`: `running` or `typed`). The prompt is not known to Termote, so "empty" is a guess: the last
  non-blank line must end with a prompt mark (`$ % # > ❯ ➜ λ » ›`, or `─` on a line that starts with a
  box corner `╰ └ ├`, the input line of a two-line prompt such as Powerlevel10k's, so a rule a program
  prints never counts; a right prompt three spaces away allowed), with no mark followed by a space and more text before it and not a continuation prompt (`>`,
  `dquote>`); a prompt of another shape (oh-my-zsh's robbyrussell, one that starts with a mark) reads as
  typed on every backend, and the user closes that tab. It can read a typed line as empty in two
  shapes: a prompt with no space after its mark followed by a typed line that ends with a mark, and, on
  Zellij and herdr-core, whose text keeps the screen's wrapped rows (tmux and Herdr join them), the last
  row of a long typed line that ends with a mark; the loss is that unsent line and the scrollback, never
  a running program. More than 32 such tabs, or more than 64 panes in them, is
  `finish_worktree_shared`, counted before any pane is read. Once every check on the worktree's git state below passes but the ignored
  env files, the keys of those tabs (the backend's tab key, its id when it has none: tmux renumbers ids,
  Zellij reuses them) must be `closeTabs` exactly: none sent is 409 `finish_tabs_open`, others 409
  `finish_tabs_changed`, both with `tabs` (`{id, key, name}`, the name through `plainText`); none found
  needs none. Keys from the request are only compared: what closes is the snapshot's tab, by its id and
  key, through `Mux.CloseTab`, before the remove, and the comparison runs again under the locks, so a
  tab opened or replaced after the user's yes is never closed; each tab's panes are read again right
  before its close (the checks before it ran seconds earlier), and one busy then stops the finish
  there. `closeTabs` comes from the local socket like the rest of the body, not from the PWA alone as
  the env files' confirm does: closing an idle shell loses its scrollback only, and the orchestrator
  sends it after the user agreed in the conversation. A refusal over those tabs (`finish_tabs_open`,
  `finish_tabs_changed`) also waits for the user's confirm in the PWA, as the env files' does below, with
  the env files the remove would lose named in the same ask, so one confirm answers both; with more
  files than can be named, nothing waits. git then reads the worktree
  (`readFinishTree`, argv through `gitRunner` only): the folder from the ledger, not the home dir nor one holding it
  (`jobDirTooWide`), a linked worktree whose top is that folder, still on the job's branch (409
  `changed`, `not_linked`, 404 `not_found`); dirty as the worktree routes count it (409 `dirty`; on
  Windows a CRLF checkout made by git with Git for Windows' `core.autocrlf` is not dirty, see
  Worktrees in mux.md), except an untracked entry that is exactly an item of the repository's setup
  `symlink` list still held as the setup makes it (`heldSetupLinks`: every folder on the way a real
  folder through `os.Root`, the item a symlink or a junction, `os.SameFile` with `<main>/<item>`
  resolved inside the main checkout; git lists such a link as untracked even where the name is
  ignored as a folder, `node_modules/`); right before the remove those links, checked again, are removed
  through the worktree's `os.Root`, the link only, never its target (`unlinkSetupLinks`), so the
  backend's own dirty check (Herdr's) sees none; a link that leads anywhere else stays dirty;
  safe only when HEAD is on the branch's push ref (`merge-base --is-ancestor`), or on any other ref of
  that push remote (`for-each-ref --contains` on `refs/remotes/<remote>`, its `HEAD` and default
  branch included, a ref of another remote whose name starts with `<remote>/` not counted: a branch
  with no commit of its own, never pushed, sits on the default branch), the refs read locally
  (Termote never fetches, so a stale ref refuses; a list of remotes cut at 64 KiB names none, and of a cut
  list of refs only the whole ones count), or is the head of a merged pull request of the
  job's that is not `foreign` (409 `worktree_not_pushed`); an ignored `.env*` file anywhere in it
  (`ls-files --others --ignored` on a `**/.env*` pathspec) is 409 `finish_worktree_env` unless the
  repository's main checkout (`gitRepoInfo.Main`, not the worktree itself) holds a file at the same
  relative path with the same bytes (`job_finish_env.go`: opened through `os.Root` on both sides, every
  folder on the way and the file itself `Lstat`ed, a symlink anywhere refused, the opened file checked
  with `os.SameFile` against that `Lstat`, both at most 8 MiB, the same size, compared in the server
  only); a missing copy, other bytes, a read error, a symlink or a list cut short counts as a file a
  remove may lose. git lists a repository of its own in an ignored folder too, whatever the pathspec, as its
  folder with a `/` at the end, and nothing of what it holds; the worktree reads clean beside it and a remove
  deletes its files and any history stored in it (a linked worktree's stays in its own repository), so it always holds the remove back, never compared or looked into, and is called a
  repository (`envRepo`; `TestFinishTreeNestedRepo`, `TestJobFinishNestedRepoConfirm`). Never drop those
  names from the list. A folder that cannot be opened is in no list: git skips it with a warning and exits 0, its
  status says clean, and `worktree remove` stops half way. So a list git gave with a warning (`gitCall.warned`)
  has the server walk the worktree's folders (`unreadableFolder`: names only, no symlink followed; git's list, its
  waits for a slot included, and the walk share 30 s, out of time `finish_git_timeout`, without the backoff below), as git warns of harmless things too, and one it cannot read is 409
  `finish_worktree_unreadable`: after `dirty` and `worktree_not_pushed`, before the tabs and files the user may confirm, never confirmable, for the CLI's
  finish, the user's own and a confirm alike, each of which drops what waited (`TestJobFinishUnreadable*`,
  `TestFinishTreeOtherGitWarning`, `TestFinishTreeListOutOfTime`). git's text is logged only. Accepted gap: without a warning nothing is
  walked, and git gives none about a folder inside a repository of its own, which it does not enter; that
  repository stays confirmable, and a remove the user confirmed may stop half way at a locked folder in it. The refusal names those files and repositories (200 at most; more, or a list cut short, is not
  confirmable) in its message and `files`, with `confirmable`, never their contents: no log line,
  answer, error or ledger text holds a byte of them. A confirmable refusal is kept in the server's
  memory only (`finishEnvAsks`, by job: the CLI's `by`, `close` and `closeTabs`, the names, the tabs
  `{id, key, name}` of a tabs refusal, when, and a random `id` that stays only while the same request is
  made again), shown to a full client as the job's `envConfirm` (`id`, `files`,
  `tabs`, `at`); a finish that goes through, or one refused over files it cannot name, drops it.
  `POST /api/mux/jobs/{id}/finish/env` (the user's yes, `{id, updated, files, tabs}`, the tabs by key, 64 KiB
  at most, one of the two lists not empty) and `DELETE` (dismiss) answer only `canGrantJob` (a browser signed in with the password or a full
  paired device of this server: never the local socket, the bridge, Basic auth or a server without sign-in, 403
  `finish_env_pwa_only`; the bridge refuses `finish*` with `machine_forbidden` first), after `requireWriteRole`; the request's `id`, the names and tab keys sent must be the ones waiting,
  in any order (409 `finish_env_changed`; none waiting 409 `finish_env_none`): one slot holds the CLI's
  request or the user's, so a yes to one never runs the other (`TestJobFinishEnvConfirmNamesRequest`; a confirm
  without an `id`, an older PWA's, is taken for the CLI's request only). It then runs the same finish
  the CLI asked for (`finishJob`, its `updated` the job as the user read it, `by` and `close` from the
  ask, `--remove-worktree`), every check above again, with those names allowed (`jobFinishInput.envOK`,
  unexported, so no request body sets it) and the waiting tabs' keys as `closeTabs` (the CLI's own when
  the ask is over files alone; who made the job is not checked again, since the refusal that made the ask did, so an
  orchestrator closed while its finish waited does not void the user's yes): a file that differs and is not among them still refuses, and a tab opened
  or replaced since is `finish_tabs_changed`, the ask then naming the tabs found.
  `audit: job_env_confirmed` (job, the count of files, via), `job_tabs_confirmed` (job, the count of
  tabs, via), each only when the ask holds files or tabs, and `job_env_dismissed` (job, via). An open ask of the job's is 409 `finish_open_ask`, except for a finish the user confirmed in the PWA (`jobFinishInput.confirmed`, set only by `finish/env` for a finish the CLI asked): that confirm answers the question. For a job in `review`
  with no merged pull request at HEAD known, the job's pull requests are read once
  (`ciPoller.refresh`) before any lock, waited for 20 s at most (the read goes on in the
  background); what it says only decides whether the branch goes. Then the agent's pane lock
  (`muxTimeout` at most, 409 `input_busy`; a pane with no agent takes none) and the worktree slot
  shared with the worktree routes (`worktreeSlot`, 503 `busy`), always in that order, then the job
  read again (its state, `createdBy`, `startedBy`, agent or worktree changed since the first checks: 409
  `job_conflict`), and every check again on a new snapshot; for an agent, `sessionNow` past every cache (working 409
  `finish_agent_working`, blocked or a dialog on a fresh capture 409 `agent_blocked`, Claude Code
  background work 409 `finish_agent_background`, a turn later than the read mark or another
  conversation 409 `finish_unread`). Every refusal closes nothing. The close and remove run under a
  context of their own (`finishTreeReads` + `worktreeTimeout` + `muxTimeout`) made once the locks are held: a tab
  outside the worktree through `Mux.CloseTab` with its key; the worktree through
  `worktreeMux.RemoveWorktree(group, false)`, which closes the job's tab with its workspace (git
  still removes with `--force` after Termote's dirty check, so ignored files go with it: the skill
  tells the user before asking); a worktree no group shows any more (a finish whose remove failed
  after its workspace closed) is removed with git alone (`removeUnopenedWorktree`: git's own list
  names it linked and unlocked), never opened again. The local branch goes only with a merged pull
  request at HEAD, from the repository's shared git dir, after the worktree is gone, refused while a
  worktree has it checked out, and by `update-ref -d refs/heads/<b> <sha>` so a branch that moved
  stays (`branch_moved`). A worktree safe only because HEAD is on a remote ref (a branch with no
  commit of its own) keeps its branch too: no merged pull request names it, and the branch is the
  user's to drop. Herdr's `confirmation_required` for `tab.close` (the last tab of a
  workspace with `ui.confirm_close` on, its default; Herdr 0.9.5 asks only for the repository's main
  workspace while workspaces of its worktrees are open, not for a linked worktree's own) is 409
  `tab_confirm_required`, never passed through; for one
  of the other tabs it stops the finish before the remove. A remove
  that fails once the job's tab closed (with its workspace, or on its own before) answers its code
  with `closed: true`, logs the tab's close and adds a `finish_partial` event; one that fails after
  other tabs closed names them in `tabsClosed` (a success lists them there too) and adds that event; a
  finish again removes the rest. Then the job: `review` becomes
  `done` (a `state` event, its grants revoked, `audit: grant_revoked reason=job_finished`), a
  finished job keeps its state, and a `finished` event with a fixed text names what was done; a
  ledger write that fails after the close answers 200 `jobUpdated: false`. Audit lines:
  `job_tab_closed` (job, tab, pane, agent kind or `shell`, by, `peer_pid`), `job_idle_tab_closed`
  (job, tab, by, `peer_pid`), `job_worktree_removed`
  (job, group, branch, by, `peer_pid`), `job_branch_deleted` (job, branch, 12 hex of the SHA, by,
  `peer_pid`). git's, tmux's and Herdr's text is logged only; a failure without a code is 500
  `finish_failed`. The heavy git reads of the worktree (`ls-files --stage` and `status` in
  `worktreeDirty`, `ls-files --ignored` in `readFinishTree`, and `RemoveWorktree`'s own dirty check on
  tmux, Zellij and herdr-core) take `gitWriteTimeout` (30 s) each instead of `gitTimeout` (10 s): the finish's
  context carries `withLongTreeReads`, which only heavy reads under it heed (the Files routes keep 10 s;
  light reads of refs, `rev-parse`, `merge-base`, `for-each-ref`, `worktree list`, keep 10 s, writes
  their 30 s already). They still end with the request, and a timeout backs the root off for
  `gitFailBackoff` (30 s) as any heavy read's does. A git timeout (`errGitTimeout`) is 503
  `finish_git_timeout`: before anything closed (every check, and a remove's reads before it closes a
  workspace) its message says nothing was closed or removed; once the job's tab or other tabs closed, a
  message that the worktree was not removed, with `closed: true` and `tabsClosed` as for any failed
  remove. A write past its limit (`worktree remove`) stays `worktree_failed`, another git error
  `finish_failed`. Threat model: `by`, `createdBy` and `startedBy` are what the CLI says, so any process of the
  user on the socket (an agent in another pane told to by a prompt injection too) can name the
  orchestrator's pane: `finish_not_mine` keeps one orchestrator from finishing another's job by
  mistake, it is no access control, as for `stop` and `send`; what a finish removes is bounded by
  the checks above (only a clean worktree whose work is pushed or merged; "made by the job" is what the CLI said
  when the start recorded it, a claim like `by`, so it keeps a finish from removing a worktree the
  job only opened again by mistake, not from a process of the user). Accepted
  gaps: ignored files go with the worktree (`.env*` refused unless the same in the main checkout or
  confirmed by the user in the PWA; a `.env*` file changed between the comparison and the remove goes
  with it, as does what was added to a confirmed repository since); the push ref is local and may be stale
  (it refuses rather than removes); a tab opened through `/api/mux/tabs` between the last check and
  the close (milliseconds, outside the slot) is closed with the workspace, and a command started in one
  of the other tabs between its last read and its close (milliseconds) ends with it; a file a process outside the
  mux writes into the worktree between the last dirty check and `git worktree remove --force` (milliseconds;
  the force keeps git's own status from running the repository's filters) goes with it. A server's worst case is
  about 280 s (90 s of worktree reads, 20 s CI, 5 s pane lock, 5 s slot, then the checks again with
  their 90 s of reads, 60 s remove, 5 s close: the context after the locks is `finishTreeReads` +
  `worktreeTimeout` + `muxTimeout`), the reads of the other tabs sharing that last 155 s, plus their
  first reads before the locks, bounded per pane only (`muxTimeout`, one that times out refuses); the
  CLI waits 5 minutes and never sends again, and its hang-up ends a finish still before the locks, a
  refusal.
  **The user's own finish** (`POST /api/mux/jobs/{id}/finish/user`, `handleFinishUser`,
  `server/job_finish_user.go`; Finish and clean up in the job's details): `requireWriteRole`, then `canGrant` only
  (403 `finish_user_pwa_only`: never the local socket, Basic auth, a server without sign-in, nor the
  bridge but for a browser signed in there, `machineForbidden`), so no agent uses it to get past the
  owner's check; a 4 KB body `{updated, close, removeWorktree, agent, readTs}` (`updated` and one of the two;
  `readTs` empty or RFC 3339, else 400), a ledger a newer Termote wrote 409 `newer_format`. It runs the same `finishJob`
  with `by` set by the server to `pwa` (never read from the body) and `jobFinishInput.user`, `agentShown` and `readTS`,
  unexported, so the CLI's body cannot claim them (`TestJobFinishUserPWAOnly`). Every check above
  holds, an open question too, but for three that are about a pane: who made the job, the pane the command
  runs in, and the read mark, which only an orchestrator's `read` moves. Instead of the mark, the dialog
  warns of a turn not read and sends whether the agent was there (`agent`) and the time of its last entry it
  showed: a later one is 409 `finish_new_turn`, whoever read it since (an orchestrator's read is not the
  user's), and an agent that left since is 409 `finish_agent_left`, as nothing tells what it wrote last.
  `finishShown` checks both before the worktree's teardown, once more right before its commands, and again
  under the locks (`TestJobFinishUserShown*`), from the transcript itself, never the polls' cache
  (`finishRead`, the CLI's read mark too, `TestJobFinishReadsPastCache`). Before the teardown, for the CLI as well,
  `finishBeforeTeardown` takes a new snapshot (the agent the job's and not at work, no other job on it for the user's
  own) and looks for an open question; the worktree's git state is only read again under the locks. One more holds here only: another job not finished with the
  same agent is 409 `finish_other_job` (`jobUsedByOther`), and so, for a remove or a job that made its worktree, is
  another job not finished with the same worktree, or a finished one that says it made that worktree too: when they
  were made does not tell which made it last, so an owner nobody can tell refuses. A job that did not make its
  worktree has its tab closed whatever other job claims the worktree, as nothing of it is removed
  (`TestJobFinishUserWorktreeOfAnotherJob`, `TestJobFinishUserOpenedWorktreeSameAgent`). `cleanupOf` offers by that
  same rule, and its `worktreeLeft` has the dialog name the worktree that stays. A finish that removed a worktree takes `made` from its job (`finishLedger`), so what another job
  makes at that path later is never its own. A refusal over
  ignored env files or other tabs waits in `finishEnvAsks` as the CLI's does, marked `user` with what was shown and the job's agent then: its confirm in
  `finish/env` runs as the user's (an open ask still holds it), and is 409 `finish_agent_changed` once the job has another
  agent, whatever `updated` it names (`TestJobFinishEnvConfirmAnotherAgent`). That, `finish_new_turn` and
  `finish_agent_left` drop the request confirmed and no other (`TestJobFinishUserStaleKeepsOtherRequest`).
  `audit: job_finish_user` (job, close, worktree, via) before the finish's own lines. What the button offers
  is the view's `cleanup` (`cleanupOf`: for a job in review or finished, the names of its agent's tab and that
  tab's workspace, that tab's key, and whether the worktree it made is there), a hint for full clients only.
  The key only lets the dialog call a tab nobody named by the title it shows (`cleanupTabName`,
  `pwa/src/components/job-cleanup-section.tsx`, through `visibleUnsafe`): the finish takes no tab from the
  request, and picks the one it closes by the job's agent. For a job of a
  machine, a question about it kept on this server holds it as it holds the CLI's (`machineFinishJobRe`), and
  its confirm too: `X-Termote-Open-Ask` in machines.md.
- **Job dispatcher** (`server/job_run.go`, `server/job_dispatch.go`, `server/job_dispatch_gate.go`,
  `POST /api/mux/jobs/{id}/run/approve|retry`, `POST /api/mux/jobs/runs/approve` and the chains of
  `server/job_chain.go`, `GET`/`PUT /api/mux/dispatch`, the `run` field of the job
  routes, `termote agents job add|set --kind --mode --worktree --base --setup --check --after-check --no-run`, `jobs --auto`):
  Termote starts the agent of a job whose run the user approved, with no orchestrator and no client open.
  Only a native server with the job ledger runs it (`serve.go`; never in a container), and it does nothing
  until the user turns it on (`dispatch.json` in the jobs dir, written with `writeStateFile`, off by default).
  - **A proposal, never an approval.** The CLI and any client with the write role set a job's `run`
    (`parseRunInput`: unknown fields refused, `kind` one of `agentStartArgs`, `mode` one of the kind's
    (`agentModeArgs`), `branch`/`base` valid branch names, `setup` `full`|`none`; an `approval` or `approvedFrom` in a request is 400 `run_invalid`), only while the job
    waits for its first agent (`todo`, no agent, no worktree; else 409 `run_bound`), and a run set again
    drops its approval. `PATCH` refuses binding a pane or a worktree in the same request (`run_bound`).
  - **Only the user approves.** `run/approve`, `run/retry` and `runs/approve`: `writeGuard`, `requireWriteRole`, then
    `canGrant` (403 `run_user_only`: a browser signed in with the password or as a full paired device, here
    or on a Termote this one is a machine of; never the CLI's socket, an agent, a view-only device, Basic
    auth, or a client of a server without sign-in). Three layers hold it for a machine: the machine proxy
    forwards exactly `run/approve`, `run/retry`, `runs/approve` and `dispatch` (`machineRouteRe`) and refuses a view role's
    write, `machineForbidden` refuses the first three over the bridge unless a full browser is signed in there
    (`machine_forbidden`), and the handler checks `canGrant` again (`TestMachineRunsFromSignedInBrowser`,
    `TestMachineRunsRefusals`). `approval.by` is `auditBy`: over the bridge, which Termote and device it was, as
    that Termote says (Machine bridge in machines.md); the job body limit
    (`decodeJobBody`), `updated` required. Approve checks the job as it is (`checkRunStartable`: a
    repository and workspace, `run_no_repo`; not made or started by another Termote's orchestrator,
    `run_remote`; the prompt with the issue's sentence not empty, at most `runPromptMax` (`agentMaxText`
    less the longest preamble and its separator, so the approved prompt always fits with it; longer is
    `prompt_too_long`), unchanged by `cleanText` and not a shell escape, `run_prompt`, with no character its reader would not see,
    `run_prompt_hidden`; no worktree bound to the job outside its run,
    `run_bound`, so a worktree an agent binds after the approval is never where the approved mode
    runs; a backend that can start the kind unattended, `run_unsupported`) and the digest the client read against the job inside the ledger's write (409
    `run_changed`, so a change made meanwhile is never approved unseen). The digest (`runDigest`)
    covers the repository's main checkout, the issue, the prompt as typed (with the issue's
    sentence), kind, mode, worktree, setup and check; any change leaves the job unapproved. A
    job made by the server from an approved template carries `approvedFrom` and is approved only while
    `deriveJob` gives it back unchanged (its title and `runDigest`; not its workspace, which a schedule
    takes per run from its repository, held in the digest: One folder) and the template's own approval holds
    (`derivedApproved`, Schedules).
    Audits `job_run_approve` / `job_run_retry` (job, digest, kind, mode, by, via; `batch` for several).
  - **A prompt read whole.** The user approves what the page shows, so a run's prompt has no character `hidesText`
    reports (the set of PR triggers' proposals; emoji and scripts that need a joiner pass): 400 `run_prompt_hidden`
    when a job with a run is added, its prompt changed or a run set on it (`checkRunPrompt`: the prompt as sent,
    before the ledger drops any of its characters, and as kept), whoever asks, an import too, and at every
    approval. Never repaired: the prompt stays as it was written. A job approved
    before keeps its approval and its prompt but is not started, by Automation or by `start --job`
    (`checkRunStartable`), and says so (`blocked`); one whose agent waits for its prompt never gets it and goes
    to review with the reason (`sendDispatchPrompt`). A job from before can still be changed in its other parts,
    ended, or left without its run. The PWA marks each such character (`markHidden`, `markHiddenLine`) in all
    that an approval covers: the prompt, with the lines past the start shown that have one, the check commands,
    the agent, mode, branch, base, kept commits, folder and repository
    (`TestJobRunRefusesUnseenPrompt`, `TestJobRunTakesJoinedText`, `TestJobRunUnseenPromptNotApproved`,
    `TestJobUnseenPromptIsNotStarted`, `TestUnseenPromptIsNotTyped`). Every list of the jobs runs this check, so
    common letters are read fast (`plainRune`, `TestPlainRune` over all of Unicode).
  - **One folder** (`server/job_run_folder.go`). A run without a worktree of its own starts only in the folder
    approved, whatever starts it. The approval names the folder the panes of the job's workspace share
    (`folderIn`: each pane's links resolved before they are compared) as the page showed it: `shown` holds `folder` and `folder` is that path (else 409
    `client_too_old`; another than now is `run_changed`), only compared, never opened. No folder to name (the workspace closed,
    its panes in different ones) is `run_no_folder`. A job whose workspace is in another folder, a linked
    worktree of the same repository or a folder below the approved one included, is not approved while it is
    (`folderMoved`); any workspace in the approved folder keeps it. A job a schedule or trigger made works in
    the repository's main checkout, which the template's digest names, and only from a workspace in the main checkout: never a linked
    worktree's, with no other open either (`openRunGroup`, `checkoutGroup`). While such a job is starting, its run is not approved for another folder (`job_dispatching`,
    `approveRun`). `startGroup` checks it on a fresh
    snapshot for Automation, for `start --job` and again under the lease, and gives the folder the tab opens in: the approved one,
    never the workspace's own; a resume goes there too (`resumeRoot`). `runDigest` marks such a run (`inPlace`), so
    an approval given before approvals named a folder, a schedule's or trigger's included, holds no more and is asked again; the digest of
    a run with a worktree is as it was. Tests: `server/job_run_folder_test.go`.
  - **Several at once** (`POST /api/mux/jobs/runs/approve`, `handleRunsApprove`): 1 to 20 jobs, each its own
    approval under every rule of a single one (the same `approvable` and `approveRun`; each names its `updated`,
    digest, `shown`, `checkSum`, `after` and `folder`). One write of the ledger, all or none: one refused job approves
    none; the sheet (`pwa/src/components/job-chain-approve-sheet.tsx`) approves only what the user read: a chain that
    changed while it was open, its repository and folder included, is read again first. It names above the button each job that cannot be
    approved, with why (`runApproveBlock`). It shows for each job what its own card
    does, the warning of a mode that loosens, the start by an orchestrator and its one start included, with the whole prompt and
    the repository; and that the order of a job without `afterCheck` is no part of its approval. The answer (409 `runs_refused`) gives the id and code of each refused job only
    (`TestRunsApproveChain`, `TestRunsApproveRefusals`, `TestMachineRunsApproveSeveral`).
  - **The approval card** (`pwa/src/components/job-run-section.tsx`) shows the agent, mode (by the name the forms give it; one unknown for that agent by the server's id, marked, never by
    another mode's name: `runModeText` in `pwa/src/utils/agent-modes.ts`), worktree or the folder it starts in (and the one approved, when that is another),
    the start of the prompt with every line starting with `!` marked, those further down listed under it
    whole, and for a mode that loosens the
    agent's permissions (`modeLoosens`) the warning that a worktree is no boundary: the agent can write
    outside it, read `~/.ssh`, change the job ledger and type into other panes. It says that approving also lets
    an orchestrator start the job with `start --job`, Automation off too, and, for such a mode, that an approval is good
    for one start; a used one is said, and approved again. Approve appears only
    for `canGrant`, and with a machine open only when its snapshot has `caps.bridgeRuns`: the card then names the
    machine, and asks to update one without the cap (`pwa/src/utils/machine-version.ts`).
  - **Settings.** `GET /api/mux/dispatch`: `crossSiteRejection`, `requireWriteRole`; `PUT`: `writeGuard`,
    `requireWriteRole`, `canGrant` as for an approval (`run_user_only`), the job body limit,
    `maxWorking` 1–8 and each percentage 10–100 (400 `dispatch_invalid`; a body holding a second JSON
    value is refused too, `decodeJobBodyOnly`); audit `dispatch_config`. A `was` in the body holds the settings
    the user saw: when they are others now, nothing is written and the answer is 409 `dispatch_changed` with
    the current `settings` (`TestDispatchRouteWas`), so a page left open never turns Automation back on. A
    `PUT` without `was` (a tab of an older Termote) that would turn it on is refused the same way. The PWA
    always sends it, tells beside a field being changed that its saved value changed elsewhere, and asks before turning a machine's on. `POST /api/mux/dispatch/off` turns Automation off, the
    thresholds as they are, for the local socket only (403 `socket_only`; the proxy and the bridge refuse it):
    `termote agents automation off`, the way to stop a machine from where it runs. No route or command turns it on
    for a CLI (`TestDispatchOffRoute`, `TestAgentsAutomationOff`). Saving is ordered with taking
    a lease (`dispatcher.acquire`): once Automation is off, no start takes a lease after. A start
    that holds its lease already goes on, and the CLI's answer says so.
  - **The gate** opens only when every reading is under its threshold: the mean of the last 12 host
    samples of the last 13 sampling periods (`gateWindow`; at least 6 not null, else closed as
    `unmeasured`: an unmeasured machine, or one whose sampler stalled, never admits a start), the job agents working (a Codex whose rollout has not grown for 10 minutes counts as
    waiting; a start under way and an agent still waiting for its prompt count as working), and the
    highest plan limit use of the windows not reset since their reading (a stale reading still counts,
    a fresh one wins a tie; an account whose reading is unavailable now counts with its last one, however
    many refreshes fail in a row; no
    reading at all admits, and the PWA says so). At most one start per round and per minute
    (`dispatchSpacing`), one at a time per job (`dispatcher.take`).
  - **A start** reads the panes itself every 15 s (`freshSnapshot`), takes the first ready job in the
    ledger's order (`jobStartBlock` empty, approved now, not failed, `checkRunStartable` again, its
    workspace open, showing its repository and, without a worktree, in the folder approved), and writes a lease under the ledger's lock before its
    first step (`takeLease`, with the digest it read and the approval recorded: a job changed or
    unapproved since is not taken). The start runs beside the rounds. The lease names the process (pid
    and start time), the step and what it made. While it stands, `start --job`, a `DELETE` and any
    `PATCH` of the job (binding a pane among them) are refused with 409 `job_dispatching`
    (`blockDispatching`), except a `PATCH` that only ends the job (a finished state), which drops the
    lease and leaves its tab and agent to the user; a start whose lease is gone starts no agent, checked
    again under the pane's lock right before the line is typed (`startCall.ready`, for a resume too),
    holding the job's typing lock until the line is typed; a change that ends the job takes the same
    lock (`dispatcher.typingLock`), so it never lands between that check and the line. The lock is
    taken only for a job the ledger holds, and its entry goes once nobody holds or waits for it, so a
    request naming jobs that are not there keeps nothing.
    A start the route makes for a job (`start --job`) takes the job in `dispatcher.take` for its whole
    run, refused with `job_dispatching` while the dispatcher holds it, checks the job again right before
    typing, and keeps the dispatcher off the job for 2 minutes after (`dispatchManualHold`), until its
    agent is bound. The agent is
    started through the same core as the route (`startAgentIn`: the kind's arguments and the approved
    mode's, no desktop flags, the server's Herdr alias) in a new tab (only of a workspace whose panes
    share one folder, and only once the new pane shows in it), or in the worktree its run names, made
    with the server's own worktree code and slot (held until the setup's copies and links are made), with the workspace's setup unless `setup: none`; it starts
    without a prompt, and a trust or folder dialog is never answered (the job waits, blocked, for the
    user). Once the agent's process shows, the lease records it (`agentPid`, `agentStart`): a lease
    bound later, by another process after a restart, binds only that agent (`jobLease.vouches`); any
    other agent in its pane (a pane id the backend gave again) is left as it is and the lease fails
    (`abandoned`). A dialog the user closes (its agent leaves the pane while this process waits on it)
    stops the job at once (`dialog_closed`), no failure counted and no push, until the user retries (approves
    again, in a mode that loosens: that start used the approval); a
    lease another process left, or one waiting only because the ledger's write failed (`bind`) or on
    its agent's session with no dialog seen (`session`; a lease becomes `dialog` only when the start
    or a later round sees the agent blocked), is never read as a closed dialog. Audit `agent_start ... by=dispatcher job=<id>` (with `preamble_system`) and `job_dispatched`.
  - **The preamble** (`server/job_preamble.go`) is Termote's own fixed English text, versioned
    (`unattendedPreambleV`; `TestUnattendedPreambleVersionPinned` pins each version's SHA-256, so a change
    to the text needs a new version), with only the job's id filled in (16 hex characters) and, for a job
    a pull request trigger made (`createdBy` `pr:`), a sentence that the pull request's text is other
    people's and never to approve or merge it. It is no part of the approval: `runDigest` covers only
    the run's prompt, so a new version never unapproves a job, but a longer one leaves less room: a job,
    schedule or trigger approved with a prompt over the new `runPromptMax` keeps its approval and its whole
    prompt, and its jobs are not started (`checkRunStartable`, before any agent is), saying
    `prompt_too_long`. Such a schedule or trigger can still be turned off, and saved while it stays off, with
    its prompt unchanged; no other way (`templateBar`, `TestSchedulePromptOverRoom`, `TestPRTriggerPromptOverRoom`).
    Saving a schedule abandons its unstarted jobs over that room, or with a prompt its reader would not see whole (`promptBar`,
    `endBarredJobs`), and no other job of it, both
    read again under the ledger's lock; where the ledger was locked then, its next run does, once its own prompt
    fits (`scheduleHeld`), and the schedule is not shown as busy for them until then (`neverStarts`) (`TestEndOverRoomJobsReadsThePromptAgain`, `TestScheduleRunEndsJobOverRoom`).
    Locked at that run as well, the run is not skipped: it is tried again each round within the grace, then missed
    as `failed`, and Run now answers `busy` (`TestScheduleRunWaitsWhileLedgerIsLocked`,
    `TestScheduleRunMissedWhileLedgerIsLocked`). The preamble also names
    `termote gate` for heavy commands, that status 75 with its line on stderr is no failure (75 alone may be the
    command's own) and never to pass `--run-anyway`; a run with
    `check` gets one more sentence (how the agent says it is done), for which only its prompt leaves room
    (`runPromptMaxFor`); the PWA shows it read only, folded, with
    its version and how it goes. Claude Code takes it with `--append-system-prompt`, Codex with `-c
    developer_instructions=<TOML basic string>` (`systemFileText`), both read by the start's line from a
    0600 file of the server through the same shell substitution as a start prompt (`promptSubstitution`;
    only the shells that take a start prompt, never on Windows); the lease records it (`system`), the
    binding moves it to `dispatch.preamble` `system`. Otherwise (OpenCode, a shell that refuses it, a
    resumed binding) it is typed before the prompt with a blank line (`prefix`), except before a prompt
    that is a `/` command, which must come first (`skipped_slash`; the issue's sentence then goes after
    the prompt, `withIssueLine`). The text typed passes no new check of its own (fixed text), and is
    refused, never cut, past `agentMaxText` (`prompt_too_long`, final). Audit `job_prompt_sent` adds
    `preamble_v` and `preamble` (how it went); its SHA-256 and length are of the text typed.
  - **The prompt** is typed once the agent is at rest (`askerAtRest`, under the pane's lock, the
    session read again), only while the job is `active`, the run still approved and the text passes the
    same checks;
    otherwise it is never sent (`prompt_not_approved`), nor when its agent is gone (`agent_gone`). A
    prompt typed whose record failed is kept in memory (`dispatcher.sent`) and recorded at the next round,
    never typed again. Audit `job_prompt_sent` (SHA-256 and length, never the text) or
    `job_prompt_failed`; at most 5 tries. A prompt refused for good (not approved, too long, its agent
    gone, the last try failed) moves a job still `active` to review, its agent left open
    (`TestPromptRefusedForGoodGoesToReview`). A last try whose submit was not seen (`delivered_not_submitted`)
    may have been taken: the job stays `active` until its agent is at rest, and nothing is typed again
    (`TestPromptMaybeSubmittedWaitsForRest`). A checked job is ended by the check round of the same pass, which
    records why (`TestJobCheckPromptRefused`).
  - **Failure.** A failed step undoes what the lease made and counts a failure: its tab only through
    its pane, found in a fresh snapshot in the folder the lease recorded (`leasePane`: tmux numbers
    pane and session ids again from 0 once its server starts again) and closed by the tab's key (a tmux
    tab id is a window index a tab the user opened since may hold; a tab whose pane is gone is left),
    a worktree it made with `RemoveWorktree` without force, through the workspace that still shows its
    folder (`leaseGroup`). A tab that fails to close, or a worktree slot not had, keeps the lease for the
    next round. A tab whose pane cannot be told any more (its pane id shows another folder, or none was
    recorded) is left open and stops the job (`tab_left`, no failure counted, with a push), rather than a
    start again beside it. A worktree the start made that cannot be removed (git refuses, or its workspace is not
    known) is left for the user and stops the job (`worktree_left`, no failure counted, with a push). A
    checkout made whose workspace did not open (`open_failed`) is opened again, or else undone, never
    made twice. A pane is bound to the job on the same check. When its pane runs an agent (a slow start, a dialog) nothing is
    undone or counted: the lease waits for the agent. When the panes cannot be read, or the server is
    stopping, the lease is left for the next round or server. A lease whose process is gone or older
    than 5 minutes is settled at the next round the same way, or bound when its pane runs an agent. After 3 failures in
    a row the job is failed for the dispatcher until the user retries (`run/retry`), with a push
    (`job_dispatch_failed`, sent to the alert webhook too under its own switch, the job id and title
    only) and audit `job_dispatch_failed`. Why a start failed reaches a client only as a code of the server's own
    (`dispatch.error`, `dispatch.cause`, a trigger's `startError`; `server/job_failure.go`), never the system's,
    git's or the backend's text, which is logged only; the PWA and the CLI word the code. What an approved job waits for (`runView.waits`,
    `startWait`) is such a code too, read from the last snapshot for display only: `startGroup` alone decides a start
    (`server/job_start_wait_test.go`). View-only clients get
    none of them.
  - **Resume.** A job whose agent is gone while an answer to one of its asks waits to be typed, or once
    before a checked job was done, is
    resumed only when that agent is the one the dispatcher bound (`dispatch.agentKey`, written by the
    server only) and of the run's kind: an agent bound by `job set --pane`, or by a start in another mode,
    never runs with the approved mode, and one `start --job` started as approved is not resumed at all
    (`dispatch.manual`). It is resumed in a new tab of its worktree's workspace (of the job's
    workspace, in the folder approved and never one below it, for a run without a worktree) with the approved mode; the
    tab is recorded in the lease even when typing fails, so a failure closes it (`resumeInTab`,
    `findHistorySession`, `validTaskDir`; audit `agent-resume ... via=dispatcher` and `job_resumed`).
    Where the kind or backend cannot resume (`unattendedSupport`), the job goes back to `todo` with a
    note (`job_back_to_todo`), never resumed elsewhere; it keeps its worktree, so it is not dispatched
    again (`run_bound`) until the user decides.
  - **Start as approved** (`termote agents start --job`, `POST /api/mux/jobs/{id}/run/start`,
    `server/job_run_start.go`, `server/cli_agents_start_run.go`). The user's approval of a run lets this machine's
    CLI start that job too, with Automation off and without the gate. `writeGuard`, `requireWriteRole`, then the
    local socket only (403 `socket_only`: no browser, Basic auth, `--no-auth` client or bridge), a job body limit.
    - _The request names a job, never a mode to use._ The start is the dispatcher's own (`takeLease`,
      `dispatchSteps`), so what runs is the approved run. `digest` must be the run's now (`run_changed`), and
      `kind`, `mode`, `workspace`, `branch`, `base` and `prompt`, when given, must equal it (`run_mismatch`): they
      are compared, never used. The job must be to do, wait on nothing (`job_waits`, `job_open_ask`), be approved
      (`run_unapproved`), not stopped (`run_stopped`), startable (`checkRunStartable`: a trigger's job never in
      bypass) and its repository open in a workspace (`run_no_workspace`), in the folder approved for a run without a worktree
      (`run_unapproved`, or `run_no_folder` when it cannot be told). Digest and approval are checked again
      under the ledger's lock, and the approval again under the pane's lock before the line is typed. A refusal
      starts nothing and never falls back to another mode. The workspace named is compared again under
      the lease, before a tab or a worktree is made (`dispatchSteps`: the job moved, or that workspace closed): the start
      ends with `run_mismatch`, no failure counted, the approval not used.
    - _One start for each approval of a mode that loosens_ (`modeLoosens`), whoever makes it, Automation included:
      `spendRun` sets `dispatch.used` in the ledger, under its lock, right before the agent's line is typed; with it
      set neither `nextDispatch` nor `takeLease` starts the job (`run_used`). Only a new
      approval clears it (`failLease` never does): `startCall.typing` spends it when nothing is left to refuse, so a start
      that failed before used nothing, and one after may have run an agent, seen or not, and stops the job.
      A job of a schedule or trigger is approved with its template, so once used
      it never starts again. An approval is refused while such a start is under way (`job_dispatching`).
      The prompt, a check's messages and a resume of the agent that start made need no other approval.
    - _Nothing else is approved._ `run/approve` still needs `canGrant`, `--mode bypass` is refused as before, the
      setting for CLI starts still has no `bypass`, and a job that waits for the user starts nothing: the CLI says so.
      A run never approved in a mode other than bypass keeps the old behaviour (its mode is not used), but
      not a chained one (Chains).
    - _Machines keep their limits._ The proxy does not forward `run/start` (`machineRouteRe`) and the bridge refuses
      it (`machineForbidden`); `--machine <m> start --job` starts as a job without a run, and warns that the run's mode is not used;
      a chained job is refused.
    - _Accepted gaps:_ any process of the same OS user can ask for the start of an approved job, which Automation
      would start as well; an approval given before this route existed allows it too; an older Termote that
      writes the ledger drops `used`.
    - Audits: `job_dispatched` (kind, mode, digest, `by=socket`, `peer_pid`, `started_by`), `agent_start` (`mode`, `asked=true`).
      Tests: `server/job_run_start_test.go`, `server/cli_agents_start_run_unix_test.go`.
  - **Checks** (`server/job_check.go`, `server/job_check_git.go`; a run's `check`, only with a worktree, refused
    for a schedule or trigger, `run_invalid`). Once the agent says it is done, the server runs the
    repository's check commands (Worktree setup in mux.md) in the job's worktree.
    - _The commands approved, or none._ An approval of such a run names them: `shown` holds `check` and
      `checkSum` is the digest of those the page showed (else 409 `client_too_old`, so a page or another
      Termote that does not show them approves nothing; another digest is `run_changed`). It is kept in
      the approval and compared with the commands as they are before a start, before a run, inside
      `startCheck` with the entry it then runs, and before a pass is written (`checkSumHolds`). Commands
      changed: a job to do loses its approval, one at work goes to review as `unapproved`; both are told.
      `runDigest` covers the switch, left out when off so older approvals hold. The approval card shows
      every command whole, control and hidden characters marked, and warns that they run with the
      user's rights on code the agent wrote, outside the agent's sandbox and permission mode.
    - _Only the server writes the result_ (`job.check`, `dispatch.tree`; no request sets either). A
      request that changes the job's state, prompt or agent drops it (`dropCheck`) and stops a run going
      on (by its id, `stopRun`; one that starts just then is stopped by its own start); the turn judged stays
      judged, and a change from the CLI keeps what was spent (messages, runs, the resume). Another worktree is refused (`run_bound`). A pass needs the mark on
      the last line of the agent's newest message, HEAD the same commit before and after the run, a
      descendant of the commit the start recorded and not that commit, on the branch the run names, and a
      clean tree of the job's own repository, never a clone's (`checkTree`: `gitRunner`, no hook or filter;
      the setup's links and unchanged copies and what earlier runs left are not counted; a submodule is
      refused, and so is an index list cut at 16 MiB, which may name one in the rest; a file the index
      hides from status, `hiddenChanges`, is a change). After the run the tracked files are still the commit's (`trackedChanged`: commands that rewrite one pass nothing) and the agent
      still rests on the turn judged (`turnMoved`), else that run counts for nothing. The mark is the agent's word: it
      starts the check and passes nothing.
    - _Nothing of the output leaves the log._ The three messages to the agent are fixed English text with
      the job's id and a number (`checkNudgeText`), typed as an answer to an ask is (`lockPane`, the
      session and rest read again, `typingLock`, never over a draft), at most 3; a push, the alert webhook
      and the audit carry the job, a code, the run's id and the commit. The log is the setup's, for a full
      client only. A lost agent is not
      resumed once the 3 are spent, nor while its session runs in another pane (`session_live`), and a turn
      the user stopped in the terminal is never told to go on. A message whose record failed is looked for in the transcript before it is typed again.
    - _Off is off._ No run, message or resume starts while Automation is off (a run takes `whileOn` as a
      lease does); one going on ends. One run at a time on the server; a job being checked counts as
      working at the gate. A run no process holds any more is taken back, with Automation off
      too, and run again, 5 times at most. A lost agent is
      resumed once, through the lease of Resume below.
    - _A check waits for a slot_ of the command gate (`job_check_slot.go`, Command gate in mux.md) before its
      timeout counts, at most an hour (`checkSlotWait`). The job is recorded as `waiting` meanwhile, and no command has
      run. The step from waiting to running is one update of the job inside `whileOn` (`beginCheck`), after the
      worktree was read again: Automation on, the approval and its commands, HEAD, the agent there and at rest on the same turn with nothing in the background (`jobLive.atRest`),
      no question about the job open or on its way (read again in the update itself), this run still the job's and not
      stopped (`worktreeSetupRuns.begin`). So nothing that changed during the wait is run on. The look runs beside the
      lock's holder, which waits 10 s at most (`checkBeginMost`, `lastLook`): transcript reads take no notice of a
      context, and must not keep Automation from being turned off. The update itself is not in the 10 s: like a lease's
      it stays inside `whileOn`, or a turn-off could fall between the look and the commands. It waits for other writes
      of the ledger, another process's at most `jobsLockWait`, and for the disk; a check stopped by then does not begin. No look at a worktree's
      disk is made under the runs' own lock, which the update takes (`worktreeSetupRuns.index`), and the read of the
      worktree before it ends with the check too (`gateTry`), so a disk that is gone keeps neither the ledger nor the slot.
      Turning Automation off (`dispatcher.save`, both ways) closes `off`, which ends the wait, also when it is on again
      before the commands begin (`beginCheck` looks at `off` under the lock); the waiting record is
      made in the `whileOn` that reads `off`, so no turn-off falls between them. A wait that ended spends nothing
      (`Lost` stays), and a check found waiting after a restart is judged again. A setup run again ends a waiting check (`stopWaiting`), only while no command has begun, else it is refused as before; both ways to stop a run cancel it under the lock its commands begin under (`cancelLocked`). A setup run again and a teardown keep other checks out of the worktree from then until they are
      recorded themselves (`keepChecksOut`). A finish never takes the place of a check: the job is
      moved to review first, which ends the wait. It reads the job
      again right before the teardown commands start (`finishStill`, asked by `teardown` once it stopped what ran there and
      read the Herdr plugin), as they cannot be undone: given another state or agent
      meanwhile, it stops there with `job_conflict`. A check that only waits stays `running`
      in the file: that version counts it as one lost run (`Lost`) and takes untracked files added meanwhile, the user's
      own too, for the check's (`Made`), accepted, as any other state would have it leave the
      turn unjudged or judge it beside the wait.
    - _Accepted gaps._ The commands run what the agent wrote, tests included, with the user's rights,
      nobody watching and none of the agent's sandbox, permission mode or deny rules: for a run in a mode
      that holds the agent back, the check is a way around it, which the card says. The agent can weaken a
      test to pass, and a file git ignores (`.git/info/exclude` too) may make a pass that its commit alone
      would not. A server killed outright ends the commands of its check: on Linux and
      macOS each runs under the gate's guard (`runGuardedCommand`), which holds the slot until they are gone, what the
      command left in the background too (`endOwnGroup`: the guard leads their process group), and the
      next check in that worktree waits for that (`checkSlot.runsIn`: worktrees compared by their real paths, a record that cannot be read waited for 10 s); on Windows the kill-on-close job ends them. Only where the guard could not start,
      or slots cannot be used (the gate's state directory: the check then runs without one, not limited, and its log
      and the server's say so), may they go on beside the next run. A process that only makes a group of its own (`setpgid`) ends with the rest on
      Linux, where the guard still finds it below itself; on macOS, which gives an orphan to another parent, it may go on
      once the slot is free. One in a session of its own (`setsid`) is a daemon: it goes on after a check that ended, and
      may escape the stop, the timeout and, on macOS, the guard. A process the user may not end (`sudo`) does not hold up the check, Automation turned off or the server stopping:
      once it outlived being killed, the guard says so (`kept`) and the check ends, with a line in its log and the server's. The guard stays,
      and with it the slot and the check's record (`gateTicket.leave`), until that process ends by itself, so the next check of
      that worktree waits. No further command of the check runs beside it (`checkSlot.run`): with some left the check has
      failed, never passed. The registry of runs knows nothing of that process, so a setup run again, a remove or a finish may
      run commands beside it, as beside one a setup left: accepted. The guard gives up only when the machine's processes cannot be listed for some seconds.
    - Audits `job_check_started`, `job_check_done` (state, code, run, head, round), `job_check_nudged`,
      `job_check_nudge_failed`, `job_check_stalled`, `job_run_unapproved` (`TestJobCheck*`).
  - **Chains** (`server/job_chain.go`; a run's `afterCheck`, only with a worktree and a job it waits on, refused for
    a schedule or trigger, `run_invalid`). Such a job starts from the work of the jobs it waits on.
    - _A command never lets it go on._ A job it waits on counts once the server's own check passed (in
      review or done), or once a browser with `canGrant` set it done (`jobCleared`: who, when, and the
      commit of its branch, read from a clean linked worktree of the job's repository on its branch, else 409
      `chain_head_unread`; the commit that passed once that worktree is gone, or 409 `chain_head_unknown` when neither the check nor
      the one repository of the jobs waiting on it tells where it is). `done` from a command, a script or an agent does not count: the job waits
      for the user (`chainMet`, `TestChainLetThrough`, `TestChainWaitsForTheCheck`). For a job without a worktree
      no commit is kept, and the dialog says that the next one starts from its own base (`TestChainLetThroughWithoutWorktree`). At most one may still be in review. `cleared`
      comes from no request and goes once the job is not done.
    - _A pass counts only for the work it was about_ (`server/job_chain_now.go`, `passNow`), looked at again before every
      lease, both ways of starting. Its agent gone on since the message that was checked ends it: a resume takes it back in the
      ledger, spent rounds and resumes kept (`jobCheck.again`, `TestChainPassEndsOnceResumed`), an answer on its way holds it, and a
      round gives a job in review back to the check (`checkAgain`, only while Automation is on and its run approved as it is:
      `TestChainAgentGoesOnInReview`, `TestChainAgentWentOn`). Its worktree, while there, has to be at the commit that passed, on its branch, with nothing to
      commit, or the next job waits (`changed`; `TestChainWaitsForChangedWork`), until another check or until a browser with
      `canGrant` sets it done, which keeps the commit there is now under the rules above (`TestChainLetThroughOverAPass`). Only a
      worktree that is gone lets the commit that passed stand (`TestChainWorktreeGone`): one replaced by something else, or that
      cannot be read, waits (`TestChainWorktreeReplaced`, `TestChainWorkUnread`, `TestChainWorktreeSlow`).
      The worktree and its repository are compared by folder (`sameFolder`), here and in the check: a symlink or an 8.3 name to
      the same one is it (`TestChainWorktreeThroughALink`, `TestChainWorktreeByShortName`), one that leads to another worktree, the
      main checkout or a clone is not (`TestChainLinkMoved`), and a link to another computer is never followed (`TestSameFolderWindows`),
      nor looked into for a worktree (`remoteDir`, in `ownTree` and `checkTree`, `TestChainWorktreeRemoteLink`, `TestChainWorktreeRemote`). A folder that cannot be
      looked into is not gone (`TestChainWorktreeLocked`).
    - _Every start of it is this one._ `start --job` waits by the same rule (`autoStartBlock`, `chainNow`: `job_waits`,
      `chain_unmerged`, `chain_work_changed`, `chain_work_unread`, `chain_repo_unknown`), takes the same commit into its lease (`chainLease`) and uses the approval up as any
      start as approved. A chained job never starts as one without a run, which would start from another
      commit: `cliRunStart` refuses it unapproved in any mode (`run_unapproved`), and `checkCLIJobStart` over the bridge
      too (`TestRunStartChained`, `TestRunStartChainedWaits`, `TestCLIJobStartChained`). A start the user makes in the PWA is
      theirs. An approval of the whole chain is one per job, each good for its own job's one start in a mode that loosens
      (`TestChainApprovalIsForOneStart`).
    - _The approval names the jobs waited on_ (`approval.after`, beside a digest that covers the switch, left out
      when off so older approvals hold; `shown` holds `afterCheck`, else `client_too_old`). Another list
      ends it, with an event, an audit and one push (`tidyChains`). A job the user removes after it met
      the condition only leaves the list, its commit kept (`afterHeads`, the server's; in the digest, shown by the card and the
      sheet, and gone once a request changes the list or turns the switch off: `TestChainRemovePredecessor`); a pass that does not count at the
      removal hands nothing over, nor one to a job that moved to another repository meanwhile, and the approval ends (`vouchWork`, `TestChainRemoveLooksAtTheWork`). An unfinished job
      waited on without a check is refused, `chain_no_check`.
    - _The commit is pinned._ The base is the commit that passed, chosen before the lease with `gitRunner` in the
      main checkout, kept in the lease and compared with the ledger again under its lock (`chainHolds`): what the
      agent before commits or checks out after that moves nothing (`TestChainOfThree`). The run's own base is
      used when it holds that work already; work no one commit holds waits for a merge. The commit has to
      be there (`chain_base_missing`), the branch has to be new (`chain_branch_exists`) and the worktree's HEAD
      has to be that commit whatever the backend did (`chain_base_other`); each stops the job at once, told.
      Work in another repository gives no commit (`chainFrom`): the one kept with the commit (`jobCheck.Repo`, `jobCleared.Repo`), never
      the job's own, which follows what its workspace shows (`TestChainKeepsCommitOfMovedWorkspace`). A pass kept without it is
      never dropped by a guess: its worktree tells the repository, else the commit being in the next job's, else that job
      waits for the user (`repo`, `TestChainPassWithoutRepository`).
    - _A failed start deletes only the branch it made_, with `update-ref -d` naming the commit it was made from, once
      its worktree is gone (`dropChainBranch`, `TestDropChainBranch`): one that moved or was there stays.
    - _Accepted gaps._ A pass is what Checks above says it is, so one weak check carries into every
      job after it, with nobody looking between; the page says so before the approval. When the branch before
      is squash-merged, the job after keeps its old base: nothing is rebased. Letting a chain go on takes the
      commit the branch is at as the user says so, not one the page named; the job's history names it. The
      pin is by commit id: an agent that rewrites what an id stands for (`git replace`) runs with the user's
      rights and could as well write in the next worktree. The look at the agent and the worktree comes just before the
      lease, not under the ledger's lock: work begun between the two is not in the base, which stays the commit that passed.
      Once the worktree is cleaned up nothing tells of commits made on the branch after the pass.
    - Audits `job_dispatched` with `base` and `from`, `job_run_unapproved` (`chain_changed`),
      `job_branch_dropped`, `job_check_again` (`head`).
  - **Accepted gaps.** An approved agent runs with the user's rights, so its mode is what the user
    approved, the digest binds what is typed and how it starts, not what the agent then does.
- **Agents in the backend Termote left** (`server/mux_key_backend.go`; Backend switch in [mux.md](mux.md)): after
  `termote backend switch` a job, a question or a start under way can name a pane of the other backend, where it may
  still run. No two backends write a key alike, so such a key never matches a pane here. It is read as "cannot be seen",
  never as gone: the job's `live` is `unknown`, its check is neither judged nor resumed, a start under way is left
  open and not tried again (`tab_left`), an answer to its question is kept and typed in once Termote is back there
  without spending a try, nobody takes over its jobs as orphans, and a finish that would close its tab or remove its worktree is
  409 `finish_agent_elsewhere` (`TestAgentInTheBackendLeft`, `TestLeaseInTheBackendLeft`,
  `TestJobCheckInTheBackendLeft`, `TestJobFinishAgentInTheBackendLeft`).
  - **An agent that went along** (`server/switch_agent_relink.go`; Backend switch in [mux.md](mux.md)) takes what the ledger
    holds of it to its new pane, in one write under the ledger's lock, once the new process is confirmed to run its
    session: `jobs.before-switch.json` (0600) is a copy from before the first one. Only what records that very agent is
    rewritten (`movingAgent.is`: key and kind, with PID and start time, or the session where the backend names no process): a job's
    `agent`, with its `workspace` and its worktree's `groupId` when they are the agent's old workspace; `createdBy`, `startedBy`,
    a question's `createdBy` and a machine job's `owner` when they are its old key; a question's `agent`. An owner whose own agent
    stayed keeps what it owns (`TestSwitchRelinks`). Events, who cleared a chain, a job's start under way and
    schedules stay as they were.
  - **Nothing approved goes along.** The grants on the jobs it works on or owns, and any grant given to it, are revoked
    (`grant_revoked`, `backend_switch`), and `dispatch.agentKey` is cleared: Termote neither resumes it in a run's mode nor checks it;
    a checked job goes to `review` with `unapproved` (`TestRelinkEndsGrantsEverywhere`).
- **Schedules** (`server/cron_expr.go`, `server/schedule_store.go`, `server/schedule_runner.go`,
  `server/schedule_routes.go`, `server/schedule_proposal.go`, `server/cli_agents_schedule.go`;
  `GET`/`POST /api/mux/schedules`, `PUT`/`DELETE /api/mux/schedules/{id}`,
  `POST /api/mux/schedules/{id}/missed`, `GET /api/mux/schedule-preview`,
  `POST /api/mux/schedule-proposals`, `DELETE /api/mux/schedule-proposals/{id}`,
  `termote agents schedule list|propose`): a schedule adds a job to the ledger on a cron expression, for
  the dispatcher (Job dispatcher) to start like any approved job. Only a native server with the ledger and
  the dispatcher keeps them (`serve.go`; `schedules.json` in the jobs dir, `writeStateFile`, format `v` 1,
  2 once it holds a pull request trigger, 3 one with reviewers (PR triggers), a newer one read only, a corrupt one an error and never overwritten, at most 50 schedules and 10
  proposals of 7 days, 4 MB).
  - **Only the user creates, changes or approves one.** `POST` and `PUT`: `writeGuard`,
    `requireWriteRole`, then `canGrant` (403 `run_user_only`: never the CLI's socket, another Termote's CLI,
    an agent or a view-only device; over the bridge, a browser signed in there: Over the bridge, below); the
    job body limit with one JSON value
    (`decodeJobBodyOnly`); `PUT` needs `updated` (409 `schedule_changed`). A `POST` may name the schedule's
    `id` (16 hex, `validTemplateID`), made by the form: one there already with the same content
    (`sameSchedule`, under the lock) is answered as it is, with other content 409 `schedule_changed`, so a
    save sent again after a lost answer never makes a second one (`TestScheduleCreateAgain`), its workspace closed or
    its agent gone since or not (`savedRepo`, `TestCreateAgainWorkspaceClosed`). Saving approves the template:
    `approval.digest` is `templateDigest` of the rule `schedule-v1`, the title and `runDigest` of the job it
    makes (repository, prompt, kind, mode, worktree, setup). The fields are checked as a dispatched job's
    (`checkScheduleInput`: `parseRunInput`, no `approval`/`approvedFrom`; the prompt not
    blank, unchanged by `cleanText`, not a shell escape, `run_prompt`, and at most `runPromptMax`,
    `prompt_too_long`; a save, not a proposal's check, also refuses characters its reader would not see,
    `run_prompt_hidden` (`templateBar`, `TestScheduleUnseenPrompt`, a trigger's `TestPRTriggerUnseenPrompt`), but for one saved
    before that stays or is turned off with its prompt unchanged; the cron
    expression parsed and due at least once; an IANA time zone, never `Local`; the branch still valid
    with a run's `-yyyymmdd-hhmm`), and the kind one this server starts unattended (`run_unsupported`).
    `bypass` is allowed, with the PWA's warning that a worktree is no boundary. A `PUT` naming no
    workspace keeps the schedule's repository; the kind check follows the state it saves (`enabled` left
    out keeps the schedule's own), so one kept off may name a kind this server does not start.
    Every `PUT` approves the template, one that only turns it on or off too. So the PWA's switch on a row saves at
    once only while the schedule is approved as it is; otherwise it opens the form, which shows what the save
    approves (the prompt with its hidden characters marked, the agent and mode, the worktree, whether its setup
    runs, else the folder) and which way the save turns it. Closed without a save, nothing is sent. The same for
    a pull request trigger (`overview-schedules.tsx`, `overview-pr-triggers.tsx`).
  - **A repository, never a workspace id.** The request names an open workspace; the server reads its
    repository's main checkout from the nester's cache (`workspaceMainRepo`, `schedule_no_repo`) and keeps
    that path. A client of the write role reads it (`checkout`, and `checkouts` for each open workspace), for the form to name the
    folder a run without a branch works in; a view-only one never does. Each run takes a workspace open on that repository then (`openRunGroup`: the main checkout's
    before a linked worktree's, and only the main checkout's for a run without a branch), so a workspace tmux numbered again or another repository's never gets the
    run; with none open within the 2 minutes' grace, the run is missed as `repo_closed`.
  - **Runs.** The loop (every 30 s, wall clock) records a run due no more than 2 minutes ago as
    `pendingFire {at, job, missed}` under `schedules.lock`, then makes the job with that id
    (`createDerived`: a job with the id, or of the same template and time, is returned instead), then
    records `lastFire` and clears `pendingFire`; a server that stops between them makes that same job at
    its next round, in a workspace open on the repository then (never the id seen before: it waits 2
    minutes after the start while repositories are looked up, then the run is missed as `repo_closed`),
    unless the job with that id, made by the schedule, is already in the ledger: then that is the run's.
    A schedule's jobs are told by `createdBy` `schedule:<id>`, and a trigger's by `pr:<id>`, which the CLI cannot
    give a job it adds (`newJob`, `TestScheduleJobWithoutRun`, `TestPRTriggerJobNotFromTheCLI`),
    never by their run (`job set --no-run` takes that away).
    Whether a job of the schedule is busy is read under the same in-memory lock the missed route takes
    (`scheduleRun.fire`), so the loop and Run now never make two. `schedules.lock` is never held while the job ledger is called, nor the ledger's while
    this store is. A run found later than the grace (sleep, server off) makes no job: it is recorded as
    `missed` (folded with earlier ones, at most 1000 counted, the latest time kept), audited and pushed. A
    run due while a job of the schedule is to do or under way is skipped (`review` does not count): the
    first skip in a row is pushed, every one audited. A run whose job cannot be made (a changed
    template's approval, a full ledger) is missed as `failed`. A disabled schedule makes none, and one
    turned on again, or given another time, owes none from before (`since`).
  - **A missed run.** `POST .../missed {action, at, count}`: `at` and `count` are the missed entry the
    user saw, and one the runner changed since is refused (`schedule_changed`). `run` takes `canGrant`
    (it starts an approved mode) and refuses with `schedule_repo_closed`,
    `schedule_overlap`, `busy` (the ledger is locked), `schedule_no_missed` or an unapproved schedule (`run_none`); it makes the job
    through the same `pendingFire` path. `skip` takes the write role, and is refused while Run now's job
    is still to be made (`schedule_run_pending`). Never run on their own.
  - **Proposals.** `POST /api/mux/schedule-proposals` takes the local socket, or another Termote's CLI over the
    bridge (`originCLI`), never a browser, whoever signed in (403 `cli_only`), checked as a schedule and its
    workspace a repository's, whose path
    the proposal keeps (never sent to a client): the form offers the workspace open on it now; the push names
    only the kind. One from another Termote keeps `from`, `origin:<instance id>` as that Termote says (`origin`
    when it does not): a claim shown to the user and in the audit, which no check reads, set from the connection and never
    from the body. One with the content and repository of a proposal still waiting answers that one's id and
    adds none, so a request sent again pushes no other out of the 10 (`TestScheduleProposalFromAndAgain`).
    A prompt with characters its reader would not see is refused, as a trigger's (`hidesText`, 400
    `schedule_proposal_hidden`, `TestScheduleProposalHiddenText`), since saving approves what the form shows. The
    form, a trigger's too, also marks each such character of any prompt it holds (`markHidden` in `pwa/src/utils/unsafe-chars.ts`,
    the same set), so one kept from before, or typed by the user, is seen where the save refuses it.
    A proposal never runs: the PWA shows it in the form for the user to edit and save
    (`POST /api/mux/schedules` with its id, which removes it in the same write, or refuses with
    `proposal_gone`: two tabs never make two schedules of it). Dismissing one takes the write role.
  - **Reads.** `GET /api/mux/schedules` and `/schedule-preview`: `crossSiteRejection`, `requireWriteRole`
    (a view-only device never reads a prompt); a `schedules.json` that cannot be read is
    `schedules_unreadable`, never an empty list. `DELETE` a schedule: the write role and `updated`; its
    jobs stay in the ledger.
  - **Over the bridge** (Machine bridge in machines.md) the handlers decide by role and origin, as here, for the
    schedules and the pull request triggers (`TestScheduleRoutesOverTheBridge`,
    `TestPRTriggerRoutesOverTheBridge`):

    | Request                                                                     | Who, over the bridge                                        |
    | --------------------------------------------------------------------------- | ----------------------------------------------------------- |
    | Read schedules, triggers, a default base, preview                           | a full role, any origin                                     |
    | Create, change, run a missed run                                            | a full role with origin `password` or `device` (`canGrant`) |
    | Remove, skip a missed run, dismiss a proposal or the dropped triggers' note | a full role, any origin                                     |
    | Propose a schedule or a trigger                                             | a full role with origin `socket` (`originCLI`)              |
    | Read the accounts and matching pull requests of a trigger's form            | a full role with origin `password` or `device` (`canGrant`) |

    The third row only makes less run on its own, and a full role types into every terminal here already.
    A job a schedule makes is `schedule:<id>`'s whoever saved it, never an origin key's, so it needs no
    orchestrator there to start. A schedule outlives the other Termote's key: removing the machine there stops
    nothing (`termote agents automation off` here does). `termote agents --machine <m> schedule propose` needs
    the machine's workspace named, never this pane's or folder's; `schedule list` writes what the machine sent
    unchanged (`unhinted`), so a prompt never has a command reworded.
  - **Alerts carry no prompt.** Push kinds `schedule_missed`, `schedule_skipped` and `schedule_proposed`
    carry the kind only (`pushEvent.ScheduleID` is never in a payload nor the desktop feed); the alert
    webhook sends `schedule_missed` only, under its own switch (on for a new destination), with the
    schedule's title. Audit `schedule_created`, `schedule_updated`, `schedule_removed`, `schedule_fired`,
    `schedule_missed`, `schedule_skipped`, `schedule_missed_run`, `schedule_missed_skip`,
    `schedule_proposed`, `schedule_proposal_dismissed` (ids, digest, kind, mode; never a prompt).
  - **Time.** Cron fields are wall-clock times of the schedule's zone (`time/tzdata` is embedded, for
    Windows); a time daylight saving skips runs at the jump (`cronWallTime`, whichever side of it
    `time.Date` gives), never before the time set, every skipped time of that day and one due at the
    jump together once; a time it repeats runs once. The staging files of `schedules.json` and
    `jobs.json` are removed at the start under their lock, so another server's write is never cut short.
- **PR triggers** (`server/pr_trigger.go`, `server/pr_trigger_store.go`, `server/pr_trigger_routes.go`,
  `server/pr_trigger_gh.go`, `server/pr_trigger_vars.go`, `server/pr_trigger_proposal.go`,
  `server/pr_trigger_proposal_store.go`, `server/pr_trigger_match.go`, `server/base_fetch.go`; `GET`/`POST
  /api/mux/pr-triggers`, `POST`/`PUT`/`DELETE /api/mux/pr-triggers/{id}`, `POST /api/mux/pr-triggers/{id}/reviewers`, `DELETE
  /api/mux/pr-triggers/legacy`, `GET /api/mux/pr-triggers/default-base`, `POST /api/mux/pr-trigger-proposals`, `POST
  /api/mux/pr-trigger-proposals/reviewers`, `DELETE
  /api/mux/pr-trigger-proposals/{id}`, `GET /api/mux/pr-trigger-authors`, `GET /api/mux/pr-trigger-matches`): a trigger is an event source that makes jobs from an approved template,
  as a schedule makes them from a cron expression. It watches one repository's open pull requests into one base
  branch and adds a job for each new one by an author it names, and another round when the author pushes
  again; the dispatcher (Job dispatcher) starts it like any approved job, never on a path of its own. Termote
  fetches nothing of the pull request, checks nothing of it out and posts nothing on it: what the agent does
  with it is the prompt's, under the approved mode.
  - **Kept with the schedules.** `schedules.json` (format `v` 2 once a trigger is saved or triggers of the older
    review kind were dropped, 3 once a trigger names reviewers: a server before that reads it as newer, changes
    nothing and makes no job, though its dispatcher may still start one made before, with the reviewers unknown to it), at most 20 triggers of 1 to 50 authors and up to 50 reviewers. Only a native server with the ledger, the dispatcher and the pull requests' poller keeps
    them.
  - **Only the user creates, changes or approves one.** `POST` and `PUT`: `writeGuard`, `requireWriteRole`,
    `canGrant` (403 `run_user_only`), the job body limit with one JSON value, `updated`
    for a `PUT` (409 `pr_trigger_changed`). A `POST` may name its `id` as a schedule's: one there already is
    compared before GitHub is asked anything (`knownAuthors`, `samePRTrigger`), and again under the lock when it
    is written, then answered as it is or refused with `pr_trigger_changed` (`TestPRTriggerCreateAgain`,
    `TestPRTriggerCreateAtOnce`). A `PUT` that turns the trigger off with its repository, authors and reviewers as
    saved keeps their ids without asking GitHub (`knownAuthors`), so it can be turned off with gh signed out or
    GitHub out of reach; any other change reads them, and a save whose reads end after its 60 s
    (`prAuthorResolveMost`) saves nothing (429 `ci_busy`). Saving approves its template (`templateDigest` of the
    rule `pr-event-v1`; the base enters it through a worktree's base, and every round is checked against the
    trigger's base, `runParamsOK`, while a `PUT` that changes it forgets the pull requests read so far). The run is checked as a schedule's (`parseRunInput`: kind, mode,
    a worktree branch and its base, setup `full`|`none`), and refused with mode `bypass`, or OpenCode's `auto`,
    which approves whatever its config does not deny (`modeBypasses`; 400 `pr_trigger_bypass`), or a worktree
    base other than the trigger's (`pr_trigger_invalid`); the base is required, a valid branch name. `DELETE`:
    the write role and `updated`. `GET`: `crossSiteRejection`, `requireWriteRole`; it also returns the
    preamble a trigger's job gets (read only) and whether triggers of the older kind were dropped. `GET
    default-base`: `crossSiteRejection`, `requireWriteRole`, the workspace's main checkout and gh's
    `defaultBranchRef` through `ghRunner` (its budget and timeouts; errors as codes). Over the bridge, the table of
    Schedules: what a trigger reads and fetches is with that machine's own `gh`.
  - **Authors by GitHub's numeric id.** A login the user types is read once, when saved, as an account on the
    repository's host (`gh api users/<login>`, `pr_author_unknown` when none) and kept as its id with that host;
    a login kept keeps its id at the next save while the host is the same. A pull request counts only when its
    `user.id` is one of them, read on the same host (a login reused by another account, or the same number on
    another host, never matches). A bot is taken only when named. A job still to do stays approved only while
    the trigger is on and as approved (its template digest), its pull request open with that job its latest
    round, into the trigger's base when made and as last read (`seenBase`), not a draft as last read unless the trigger takes drafts, its values ones
    the variables take, and its author taken (`runParamsOK`); each round of the triggers ends such a job that
    is no longer approved before it starts (`endStalePRRounds`, abandoned, audit `job_dispatch_failed` code
    `pr_stale`), except one whose pull request was turned back to a draft while the rest of its approval
    holds, which waits unapproved until it is ready (`prRoundHeld`). A trigger's title is at most
    `prTitleMost` runes, so the job's title with the longest number and round stays within `maxJobTitle`.
  - **Reviewers, by id too, for the first round only.** A trigger may name reviewers (`Reviewers`, read, kept and
    matched as the authors, id and host). A pull request then makes its first round only while one of them is in its
    `requested_reviewers` (people asked directly, never `requested_teams`), which the list read already holds.
    GitHub takes one out once their review is in, so everyone asked is kept with the pull request, named by the
    trigger or not (`prTriggerPR.Reviewers`, added to at each read, `everAsked`) and further rounds, and `runParamsOK`, ask only that one of
    those is still named by the trigger (`asksReview`, `TestPRTriggerReviewersRounds`). Other reviewers saved leave a
    job still to do unapproved until the pull requests are read again (`unreadReviewers`, `prRoundHeld`), and end it
    when none of them was ever asked: its round is `stale`, so one of them asked later makes a new job
    (`TestPRTriggerReviewersReplaced`).
  - **An older Termote never drops the reviewers unseen.** A trigger is given a reviewer it does not have only by
    `POST pr-triggers/{id}/reviewers`, which holds the save to the accounts shown for the authors and the reviewers;
    `POST pr-triggers`, `POST pr-triggers/{id}` and `PUT` refuse a new one (`reviewersAllowed`), and a Termote from
    before them answers that path with a 404 without a code, which the form explains. A proposal with some goes to
    `POST pr-trigger-proposals/reviewers` (405 there), and `GET pr-trigger-authors` and `pr-trigger-matches` always answer
    `reviewers`: the form takes an answer without them, when it asked for some, as an older Termote's. The other way
    round, a request without the field `reviewers` is a page from before them: a change keeps the trigger's
    (`TestPRTriggerReviewersChange`), and the save of a proposal that names some is refused (`errPRReviewersUnsaid`,
    `TestPRProposalReviewers`). In `pr-trigger-proposals.json` those proposals are kept apart (`reviewed`, format `v` 2), so
    an older Termote put back never shows one without them (`TestPRProposalReviewersFile`).
  - **Proposals are not triggers.** `POST /api/mux/pr-trigger-proposals` (`server/pr_trigger_proposal.go`) takes the
    local socket, or another Termote's CLI over the bridge (`originCLI`), never a browser (403 `cli_only`). They are
    kept in a file of their own, `pr-trigger-proposals.json` (`server/pr_trigger_proposal_store.go`), which nothing
    of the triggers' loop, the templates' approval or the dispatcher reads (`TestPRProposalIsNoTrigger`). A proposal
    is refused at once by the checks of a save (`draftPRTrigger`: every field, the prompt's variables, `bypass` and
    OpenCode's `auto`, the workspace's repository, an agent this server can start), and when its base is no branch
    of the GitHub repository (`baseExists`: the remote-tracking branch in the main checkout, else one `gh` read;
    400 `pr_trigger_base_unknown`). So is a prompt
    with characters its reader would not see (`hidesText`: bidi controls, tags, variation selectors, runs of
    joiners, the other characters Unicode shows as nothing; 400 `pr_proposal_hidden`, `TestHidesText`), since saving approves what the form shows. No login is read on GitHub then. One with the content, authors and repository of
    a proposal waiting answers that one's id; past 10 waiting (7 days each) a new one is refused (409
    `too_many_pr_proposals`), so proposing alone pushes out none the user has not seen (dismissing is anyone's with
    the write role, an agent's too, as a schedule's proposal), and both are looked at before any `gh`
    call (`TestPRProposalLimit`). Its base reads have a bound of their own (30 an hour, `prProposalLooksPerHour`), apart from the form's count,
    but both, and the loop's reads, share the server's own `gh` budget (`ghRunner`) and the user's GitHub rate limit: under
    contention a proposal can delay them by those 30 calls at most. `from` is as a schedule's proposal's; `pane` is
    looked up in this server's own snapshot, from the id its local CLI names, never taken over the bridge. Both
    are shown and nothing checks them. The proposal's own view holds no path of the repository; the lists' `checkouts` do, for the write role. Dismissing one takes the write
    role. A file that cannot be read is never overwritten, and leaves the triggers listed without `proposals`.
  - **Saving a proposal is the user's save.** `POST pr-triggers/{id}` with `proposal`, the same id, takes
    `canGrant` as any other, and the trigger takes the proposal's id, so two tabs or a save sent again never make
    two; the proposal must still wait (409 `proposal_gone`) unless that trigger is there, read again under the
    triggers' lock as it is written, so a save still reading GitHub makes none once another tab saved the proposal
    and removed its trigger (`TestPRProposalSavedMeanwhile`). Its logins are an agent's: the save must name the
    accounts the form showed (`accounts`: login, id and the host the id is of), and is refused when a login read
    again is another account (409 `pr_author_changed`, `accountsAsShown`, `TestPRProposalSave`). A trigger already
    there under that id answers only a save whose accounts are its own (else 409 `pr_trigger_changed`). Any other
    save may be held to `accounts` at the same path, a change too (with `updated`): `POST pr-triggers` and `PUT`
    refuse them, and a Termote from before them, which would leave them out and approve whoever the logins name by
    then, answers the path with 405. The proposal is taken out after the trigger is written; one left is hidden by
    the trigger's id, takes no place, and is taken out by the next proposal or before its trigger is removed, which
    is refused when it cannot be, unless the proposals cannot be read at all (`TestPRProposalLeftBehind`). A read of
    pull requests begun for a trigger since removed is dropped when another holds its id (`Created`,
    `TestPRTriggerReadOfRemovedOne`).
  - **What the form reads.** `GET /api/mux/pr-trigger-authors` (the account each login names) and `GET
    /api/mux/pr-trigger-matches` (`server/pr_trigger_match.go`): `crossSiteRejection`, `requireWriteRole`,
    `userOnly`, since they spend the user's `gh`. The matches are decided by the loop's own checks
    (`prTrigger.matches`, shared with `decidePRRounds` through `takesPR`), but for when a pull request was opened,
    and answer numbers, links, logins, times and drafts, never a title. Neither makes a job, records a round nor
    changes the store (`TestPRTriggerLooks`). At most 200 `gh` calls an hour for both (`prLooksPerHour`, 429
    `ci_busy`), an account kept a minute and a list 30 seconds in memory; a save always reads the accounts again.
  - **Variables, checked before the round is recorded.** The prompt may name `{pr}`, `{head}`, `{head7}`,
    `{repo}`, `{base}`, `{author}`, `{round}` and `{url}` (`{{`/`}}` for a brace); any other name or a lone
    brace is refused at save (400 `pr_trigger_placeholder`), and the prompt filled with each variable's longest
    value must still fit `runPromptMax` (`prompt_too_long`), and filled with the trigger's base must not start
    with `!` (`run_prompt`: a base such as `!release` at the start would make it a shell command). The base's
    whole ref, `refs/remotes/upstream/<base>`, must be a valid branch name too (`pr_trigger_invalid`). The values come only from the list's number,
    head commit (40 hex), repository (`owner/name` parts of `[A-Za-z0-9._-]`), base (a valid branch name,
    equal to the trigger's) and author login (GitHub's login form), and `decidePRRounds` checks them
    (`prRunValuesOK`) before it records a round: a pull request with a value that does not check makes no job
    and is logged once (`prSkipped`); `fillPRPrompt` replaces only those names, never reading the result
    again. The job's title is `<title> · PR #<n>` (`(round k)` after the first) and its worktree branch, when
    the template names one, the template's with `-pr<n>-r<round>-<job6>`, checked as a branch name.
  - **Nothing of the pull request's text.** The list is read through `ghRunner` (its budget, shared with the
    jobs' pull requests) with a `--jq` that keeps the number, draft flag, creation time, head commit, head
    repository, base branch, author id, login and type, and the requested reviewers' ids: never a title, body, head branch or comment.
  - **What makes a round.** A pull request opened after the trigger was saved (`since`, moved on when the base
    changes, which forgets the pull requests read so far), into its base (others are logged once and left
    out), not a draft unless asked, at most 5 new ones per read; another round only with `rereview`, a head
    different from the last round's, `quietMinutes` (1 to 1440, default 10) without a new head, the round
    before over (its job in review, finished, removed, or its agent at rest or gone) and fewer than `maxRounds`
    (1 to 20, default 5) rounds; the count stays with the pull request while it is open, whether its jobs are
    removed or not. A round whose job the server ended before it started is over: the next head makes the next
    round, never the same one again. A pull request ready again at another head than its waiting job's (pushed
    while a draft the trigger leaves out) marks the round `stale`: `runParamsOK` no longer approves its job,
    which the next round ends, and once it has ended that head makes the next round whatever `rereview` and
    `maxRounds` say, at most 20 (`prRoundsMost`), after the quiet time. A round whose job was not made yet (no
    workspace open, or its made mark not saved) when the head moves is marked `stale` too: `makePRJobs` never
    makes it, a job made for it is no longer approved, and once quiet the new head makes the same round again
    with a new job. A read whose trigger was moved to another checkout since records nothing.
    A list shorter than 100 forgets the pull requests no longer open; a full one only those newer than its
    oldest, and keeps at most 200 (`prForgetClosed`). Each round is a new job, recorded first by id under
    `schedules.lock`, then made (`createDerived`), its pull request pinned to it, then marked made, as a
    schedule's run (a pin not saved leaves the round to make again, on the same job); it waits for a workspace
    open on the repository (`openRunGroup`: in its main checkout for a run without a branch). The regular reads are spaced by `max(2 min, n × 6 s)` for `n`
    triggers, aiming at half of gh's hourly budget; a save reads only that trigger sooner, and `ghRunner`'s
    budget bounds every read. Audit `pr_trigger_job`, `pr_trigger_created` (with the `proposal` it saves),
    `pr_trigger_updated`, `pr_trigger_removed`, `pr_trigger_proposed`, `pr_trigger_proposal_dismissed` (ids, digest,
    kind, mode, counts, who; never a prompt or a login). The push `pr_trigger_proposed` carries its kind alone and
    never goes to the alert webhook.
  - **Where it runs.** As any approved job: `checkRunStartable` refuses `bypass` and OpenCode's `auto` again for
    a trigger's job at every start (`pr_trigger_bypass`), and the approval is read again under the pane's lock
    before the agent's line is typed (`stillApproved`). With a worktree, the dispatcher first fetches the
    trigger's base (Base fetch in mux.md) into `<remote>/<base>` of the main checkout, `<remote>` the one the
    server reads the GitHub repository from, and only while it still names the repository the job was approved
    for; the worktree is then made from `refs/remotes/<remote>/<base>` (the whole ref, never a local branch or
    tag of that name), its new branch left with no upstream (`untrackTriggerBranch`: a plain `git push` or
    `git pull` never goes to the base; done whenever the start was a trigger's, made or not: also when git made
    the branch and failed its checkout, when the worktree's workspace did not open and the checkout is left for
    the user, and again in `failDispatch` for a start cut short, settled by the next server; a start whose
    branch cannot be untracked fails), with the workspace's
    worktree setup only when the
    template asks for it (`setup` `full`, off by default; the form warns it may copy secrets, a `.env`, where
    the agent reads other people's text). The preamble a trigger's job gets says that the pull request's text
    is other people's and never to approve or merge it (The preamble).
  - **Triggers of the older kind.** A trigger whose run held `postReview` is dropped when `schedules.json` is
    read (`dropLegacyTriggers`, logged once, `legacyTriggersDropped` kept until a user with the write role
    dismisses it, `DELETE legacy`, audit `pr_triggers_legacy_dismissed`); its jobs never started are ended
    (`endLegacyPRJobs`, abandoned) and one started stays as it is. An open review ask of a job whose approval
    posted its draft (`run.postReview` `draft`, `TERMOTE_REVIEW.md` among its files) is closed as dismissed by
    Termote (`retireLegacyReviewAsks`, `retireAsk`: `answeredBy` `termote`, nothing typed to its agent, audit
    `ask_dismissed by="termote"`, an event on the job), so approving it can never be taken as posting it; the
    file stays in the worktree for the user to post. A job's `run.postReview` and `run.pr` of
    that kind are read only to recognize such a job: a request naming them is refused (`parseRunInput`,
    `run_invalid`) and a template never carries them into a job (`deriveJob`). A
    worktree under `~/.termote/pr-worktrees` an older build made is never removed, torn down or set up again by
    Termote (`inLegacyPRTrees`: job finish, the worktrees' remove route, a setup rerun): the user removes it.
  - **Accepted gaps.** The pull request is other people's text: what it says, and its comments, can steer the
    agent. A prompt whose skill checks out the pull request, or that runs its tests or a build, runs the
    author's code with the user's rights, and with the worktree setup on, next to the secrets it copied. The
    PWA says these in the trigger's form whatever the mode, and neither `bypass` nor OpenCode's `auto` is
    offered. Claude Code's `auto` (`--permission-mode auto`) is offered on purpose: it runs a command without
    asking only when Claude Code's own checker allows it, so it is a loosening mode (`agentModesLoosen`), not a
    bypass (`agentModesBypass`), and a trigger relies on that checker and the preamble against steered text.
