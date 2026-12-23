# Feature specs

One spec per Termote feature, describing what the code does today: who it is for, what the user sees,
the rules the server and the PWA apply, the permissions, the data it touches and its known limits. Every
behaviour line cites the code it comes from (see [Code references](#code-references)), so a reader can
check it.

These are `atk:spec` feature specs (the format of the repository's `.atk` profile). They are updated in
place when behaviour changes, in the same pull request as the change. Each one ends with Open questions for
the maintainer, often where the user guides and the code disagree. Status: IN REVIEW; approver: Lam Ngoc
Khuong. They are written in English only; `docs/vi` is not a full mirror of `docs/`.

For how Termote is built, see [system-architecture.md](../system-architecture.md); for where each feature
lives in the code, [key-files.md](../key-files.md); for the security rules, the
[security invariants](../security-invariants/README.md).

## Code references

A reference names a file and what it declares, never a line number: a line moves with every edit above it.

- `path#name`, the path from the repository's root: `server/stream.go#handleStream`. A Go method or field is
  `Type.name` (`server/job_store.go#jobStore.remove`), a heading of a document its anchor.
- A key of a YAML, JSON or TOML file is its whole path: `lefthook.yml#pre-commit.commands.biome`. A list is
  cited by its own key (`herdr-plugin/herdr-plugin.toml#actions`), never by a key of its items.
  A key with a dot in it is cited by the key that holds it, or by the path alone.
- `#name` right after another reference, with a comma between them, is a name of the same file.
- The path alone is for a file's header comment, or code inside no declaration.
- A run of declarations is cited by its first one, code in a large function by the function. For one part of a
  component, cite the handler or the child component it renders.

`node scripts/check-spec-refs.mjs` (`make check-spec-refs`, and CI on every pull request) fails on a line
number, a missing file and a name its file no longer declares. It cannot tell that a declaration kept its name
and changed what it does: a pull request that changes behaviour still updates the spec.

## Sessions & terminal

| Spec                                          | Summary                                                                                                                           |
| --------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| [Terminal backends (mux)](mux-backends.md)    | The four backends (tmux or psmux, Herdr, Zellij, herdr-core), one per server, and the capability flags that say what each allows. |
| [Session tabs](session-tabs.md)               | Workspaces, tabs and panes from the PWA: open, switch, rename, move and close tabs and panes, and tab groups.                     |
| [Workspaces and the sidebar](workspaces.md)   | Workspaces (groups) per backend: create in a folder, rename, close, move, hide; and the sidebar's search, filter and sections.    |
| [Terminal stream](terminal-stream.md)         | One pane live in the browser over a WebSocket from a PTY or ConPTY, with a single-use token, resize and reconnect.                |
| [Host stats](host-stats.md)                   | The Host chip and sheet: CPU, memory, disk and battery of the server's machine, sampled every 5 seconds.                          |
| [Command gate](command-gate.md)               | `termote gate -- <cmd>`: heavy commands wait for a slot and for the machine, then run unchanged.                                  |
| [Connection and sync](connection-and-sync.md) | How the PWA shows whether the stream and the session poll work, notices a drop, reconnects and catches up.                        |
| [Deep links](deep-links.md)                   | The address of every workspace, tab, pane and view, copied, shared or printed by `termote url`.                                   |
| [Session history](session-history.md)         | The Claude Code, Codex and OpenCode sessions of a pane's folder: read, resume, fork or jump to one.                               |
| [Worktrees](worktrees.md)                     | Git worktrees of a group's repository as groups of their own, and a repository's worktree setup.                                  |
| [Tasks](tasks.md)                             | The scripts, targets and saved commands of a pane's folder, run in a tab of their own and sent to an agent.                       |

## Chat

| Spec                                              | Summary                                                                                                        |
| ------------------------------------------------- | -------------------------------------------------------------------------------------------------------------- |
| [Chat view](chat-view.md)                         | The conversation of Claude Code, Codex or OpenCode as messages, answered from a message box.                   |
| [Claude Code questions](claude-code-questions.md) | Claude Code's `AskUserQuestion` received through its hook, shown as a card and answered from the PWA.          |
| [Agent overview](agent-overview.md)               | Every pane running an agent on one screen: dialogs to answer, messages to several agents, stop, history.       |
| [Tokens and cost](tokens-and-cost.md)             | Tokens used and an estimated cost per session, per folder and for the whole machine.                           |
| [Plan limits](plan-limits.md)                     | How much of the Claude and Codex subscription windows the server's accounts have used.                         |
| [Prompt templates](prompt-templates.md)           | Named texts kept on the server, with variables filled in a dialog and inserted into a Chat draft.              |
| [Notifications and alerts](notifications.md)      | Web Push, the in-app banner, the app badge, the page title and the alert webhook when an agent needs the user. |

## Files

| Spec                                      | Summary                                                                                                                            |
| ----------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| [Files and Changes](files-and-changes.md) | Browse, preview and edit the pane's files, and review, stage or discard what git reports as changed.                               |
| [File previews](file-previews.md)         | Markdown with Mermaid, CSV tables, images and compare, PDF, Excel, Word, HTML pages and drawings, with the server's sandbox rules. |
| [Uploads](uploads.md)                     | The three kinds of upload from the device to the server's computer, each with its limits and place.                                |
| [Open in Windows](open-in-windows.md)     | Under WSL, a file's Windows path, and opening a file or showing it in Explorer on the Windows side.                                |

## Auth, machines, update & desktop

| Spec                                | Summary                                                                                                          |
| ----------------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| [Authentication](authentication.md) | One username and password per server, the sign-in cookie, rate limits and the request guards before them.        |
| [Device pairing](device-pairing.md) | One-time codes that sign a device in without the password, with a name, a role, a time limit and revoke.         |
| [Machines](machines.md)             | Other computers' Termote reached over SSH through `termote bridge`, picked under Machines in the sidebar.        |
| [Self-update](self-update.md)       | `termote update`: the signed release, the switch of `current`, the health wait and the rollback.                 |
| [Installation](installation.md)     | `install.sh` and `install.ps1`: download, mandatory checksum, release signature, versioned layout; and Homebrew. |
| [Desktop app](desktop-app.md)       | The Wails desktop app, reaching the server through `termote desktop-link` with no web port.                      |

## Orchestrator

| Spec                                                  | Summary                                                                                                                           |
| ----------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| [Orchestrator agents CLI](orchestrator-agents-cli.md) | `termote agents`: one agent lists, reads, sends to, waits for and starts the agents in other panes.                               |
| [Orchestrator jobs](orchestrator-jobs.md)             | The job ledger the server keeps for an orchestrator: priority, order, issues, pull requests, finish.                              |
| [Orchestrator asks](orchestrator-asks.md)             | An orchestrator's questions for the user, kept with stable ids and answered or dismissed in the PWA.                              |
| [Job automation](job-automation.md)                   | Termote starting approved jobs' agents on its own, one at a time, while the machine has room, on schedules and for pull requests. |
| [Job grants](job-grants.md)                           | The user's leave, given in the PWA, for the orchestrator to answer one kind of a job agent's permission dialog.                   |

## Input

| Spec                                                                | Summary                                                                                                              |
| ------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| [Virtual keyboard (key toolbar)](virtual-keyboard.md)               | The keys a phone keyboard lacks, combinations, and a text input for IME languages.                                   |
| [Quick actions (Actions row)](quick-actions.md)                     | Four labelled buttons for Clear, Cancel, Clear line and Exit.                                                        |
| [Touch gestures on the terminal](gestures.md)                       | Swipes for Ctrl+C and Tab, drag to scroll, long press to paste, pinch for the font size.                             |
| [Paste into the terminal](paste.md)                                 | Text from the clipboard or the tmux buffer, an image uploaded, and why a paste is refused.                           |
| [Command history](command-history.md)                               | The texts sent from the IME input, kept in the browser to search and send again.                                     |
| [Android keyboard input in the terminal](android-keyboard-input.md) | The phone's own keyboard on Android reaching the pane character for character.                                       |
| [Command palette and shortcuts](command-palette-and-shortcuts.md)   | The desktop palette for files, lines, tabs and commands, keyboard shortcuts and their rebinding, and the Help modal. |

## Settings & appearance

| Spec                                                                            | Summary                                                                                                 |
| ------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| [Settings](settings.md)                                                         | The Settings screen as a whole, and where each browser keeps its values.                                |
| [Settings export, import and agent proposals](settings-export-and-proposals.md) | Settings carried between browsers by a file, and suggested by an agent with `termote settings propose`. |
| [Appearance](appearance.md)                                                     | Colour mode, interface style and accent, terminal font and size, notch and iOS fit.                     |
| [Interface language](interface-language.md)                                     | English or Vietnamese, picked or following the browser, and the message catalogs.                       |
| [Welcome screen and tour](welcome-tour.md)                                      | What a first visit shows, the next steps it suggests, and the short tour.                               |

## Server & network

| Spec                                    | Summary                                                                                                   |
| --------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| [Server lifecycle](server-lifecycle.md) | `start`, `stop`, `restart`, `status`, `logs`, `panel`, `link` and `uninstall` for the native server.      |
| [Container mode](container-mode.md)     | `termote container up`, `down`, `logs` and `status`: the server in a podman or docker container.          |
| [Network access](network-access.md)     | `--lan`, `--tailscale`, `--cloudflare`, `--proxy-client-header`, `--allow-host` and `--allow-local-user`. |
