---
title: "Session history"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Session history

Session history lists the Claude Code, Codex and OpenCode sessions that ran in a pane's folder, newest first.
From the list the user can read an old conversation (read only), resume it in the pane or in a new tab, fork
it into a new session, or jump to the tab where it already runs. It is for picking up work an agent did
earlier without remembering session ids or typing `claude --resume` by hand. Termote keeps no history of its
own: it reads what the agents already wrote to disk, or asks OpenCode's service.

## Where it is reached

| Entry point                                                  | Who                                        | Note                                                                                                                                                                                                                                                                              |
| ------------------------------------------------------------ | ------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| History button in the Chat view's header                     | Any device                                 | Needs the Files feature on the backend (`pwa/src/components/chat-view.tsx#AgentChat`)                                                                                                                                                                                             |
| Command palette, `agent.history`                             | Any device                                 | Disabled without Files; no default key, can be bound (`pwa/src/utils/app-commands.ts#allCommands`, `pwa/src/utils/shortcuts.ts#agent.history`)                                                                                                                                    |
| Sidebar group menu                                           | Full device, backend with groups and Files | Opens the sheet without "Resume here" (`pwa/src/components/session-sidebar.tsx#groupMenuItems`, `pwa/src/App.tsx#groupActions`)                                                                                                                                                   |
| Recent sessions in the Chat view of a pane with no agent     | Full device (needs Files)                  | The 3 newest sessions not running now; the no-agent Chat view is offered only to a full device (`pwa/src/components/recent-sessions.tsx#RECENT_SESSIONS`, `#RecentSessions`, `pwa/src/app-views.ts#shellChatOffered`, `#startOffered`, `pwa/src/components/chat-view.tsx#Recent`) |
| `GET /api/mux/panes/{id}/agent/history`                      | Any role                                   | The list (`server/agent_history.go#agentAPI.registerHistoryRoutes`)                                                                                                                                                                                                               |
| `GET /api/mux/panes/{id}/agent/history/search`               | Full role                                  | Search in the sessions' words (`server/agent_history.go#agentAPI.registerHistoryRoutes`)                                                                                                                                                                                          |
| `GET /api/mux/panes/{id}/agent/history/{session}/transcript` | Any role                                   | One old conversation (`server/agent_resume.go#agentAPI.registerResumeRoutes`)                                                                                                                                                                                                     |
| `POST /api/mux/panes/{id}/agent/resume`                      | Full role, CLI                             | Resume, fork (`server/agent_resume.go#agentAPI.registerResumeRoutes`)                                                                                                                                                                                                             |

Related: [chat-view](chat-view.md), [tokens-and-cost](tokens-and-cost.md) (the totals strip and each session's
line), [files-and-changes](files-and-changes.md) (the pane root, files a session changed),
[orchestrator-agents-cli](orchestrator-agents-cli.md).

## Behaviour

### Which sessions are listed

- The folder is the pane's root as Files finds it: the git toplevel, or the folder itself outside a
  repo (`server/agent_history.go#agentAPI.historyRoot`,
  `server/files_root.go#rootResolver.resolve`).
- A session is listed when the working directory it recorded is the root or a folder under it, after
  symlinks are resolved. The folder the file was found in does not decide this. No absolute path is
  ever returned (`server/agent_history.go#inHistoryRoot`, `#relUnder`).
- On Windows and macOS, paths are compared without regard to case
  (`server/agent_history.go#pathsFold`).
- The agents' folders are those of the user Termote runs as: `CLAUDE_CONFIG_DIR` or `~/.claude`, and
  `CODEX_HOME` or `~/.codex` (`server/agent_history.go#serverHistoryDirs`).
- **Claude Code.** Sessions are read from `<claudeDir>/projects/<dir>/<id>.jsonl`. A file without a
  recorded folder is dropped, and so is one no larger than the 64 KB head that has no title or first
  prompt; a longer file without a prompt is kept
  (`server/agent_history_claude.go#parseClaudeHistory`).
- **Codex.** Rollouts under `sessions/<Y>/<M>/<D>/` are walked newest day first. Subagent and tool
  threads are hidden (`server/agent_history_codex.go#historyAPI.codexSession`,
  `#parseCodexHistory`).
- **OpenCode.** Root sessions come from its running service only, never from its database file. With
  no service running, there are no OpenCode rows and nothing else fails
  (`server/agent_history_opencode.go#opencodeClient.rootSessions`, `#historyAPI.scanOpencode`).
- Files are opened only when they resolve inside the agent's folder, and only regular files
  (`server/agent_history.go#openHistoryFile`).
- One scan is shared for 10 seconds, so a session created in that window may be missing until the
  next scan (`server/agent_history.go#historyTTL`).

### Order, pages and limits

- Sessions are sorted newest first by last update, then by agent, then by id. Claude Code and Codex
  use the file's modification time, OpenCode its own update time
  (`server/agent_history.go#historyOrder`, `#historyEntry`,
  `server/agent_history_opencode.go#opencodeHistoryEntry`).
- A page holds 30 rows, and the next page comes from a signed cursor
  (`server/agent_history.go#historyPage`, `#encodeHistoryCursor`, `#historyPageOf`).
- At most 2000 files (OpenCode: sessions) are scanned per agent. Past that, the reply is marked
  `truncated` (`server/agent_history.go#historyMaxScan`, `#historyAPI.scan`,
  `server/agent_history_claude.go#historyAPI.scanClaude`,
  `server/agent_history_codex.go#historyAPI.scanCodex`,
  `server/agent_history_opencode.go#historyAPI.opencodeList`). Only Codex is scanned newest first;
  Claude Code files are counted in directory-listing order, so past the cap which of its sessions
  are missing is arbitrary (`server/agent_history_codex.go#historyAPI.scanCodex`,
  `server/agent_history_claude.go#historyAPI.scanClaude`).
- The reply says which agents have sessions in the root, whatever the filter
  (`server/agent_history.go#historyResponse`, `#historyAgents`). The agent filter asks the server
  again. Search filters the rows already loaded, by title and branch only. The filter menu shows
  only when more than one agent has sessions (`pwa/src/components/agent-history-sheet.tsx#agent`,
  `#history`, `#shown`, `#HistoryContent`).

### Searching what was said

The server can look for a phrase in the sessions themselves
(`server/agent_history_search.go#agentAPI.handleHistorySearch`). It is for a full device only.

- **What is searched.** The user's messages and the agent's answers of the Claude Code and Codex
  sessions the list would show, and every session's title and branch. A tool's input and output, thinking,
  notes and compaction summaries are not (`server/agent_history_text.go#historyText.add`). An OpenCode
  session is found by its title only, and the reply then says so in `titlesOnly`
  (`server/agent_history_search.go#agentAPI.searchHistory`).
- **How.** The phrase as typed, 2 characters to 256 bytes, without case unless `case=1`; accents count, and a run of blanks is one.
  In an answer, several words are found across Markdown marks and link addresses, as they read once drawn
  (`server/agent_history_search.go#parseHistoryQuery`, `#historyQuery.find`).
- **What comes back.** For each session, newest first, its row of the list, how many messages match and
  excerpts of the newest 3, of at most 240 characters each. An excerpt's `open` is a place to read the
  transcript up to, some entries after the match; without it, the end of the transcript shows the match
  (`server/agent_history_search.go#historyText.search`, `#historyText.openAt`).
- **In parts.** A reply covers what 3 seconds reach, or 20 sessions found, and `next` goes on with the
  older ones; a long session is gone on with where the reply before stopped
  (`server/agent_history_search.go#historySearchTime`, `#historySearchSessions`).
- **Kept in memory.** The words are read once and then only what was appended. At most 64 MB of them is
  kept, and all of it goes 10 minutes after the last search; nothing is written to disk
  (`server/agent_history_text.go#historyTexts`, `#historyTextMax`, `#historyTextIdle`).
- **On screen.** Typing only filters the list by title and branch. The words are searched when asked for:
  **Find “…” in what was said** under the box, Ctrl/Cmd+Enter, or Enter when no title matches. A view-only
  device is not offered it (`pwa/src/components/agent-history-sheet.tsx#HistoryContent`). The results take
  the list's place until the words change; another agent in the filter searches again.
- One press goes on by itself until 20 sessions are found or none are left, with **Stop** meanwhile and
  **Search older sessions** after. `busy` is asked again once
  (`pwa/src/hooks/use-history-search.ts#useHistorySearch`). A machine whose Termote has no such route says
  that it has to be updated (`pwa/src/components/history-search-results.tsx#HistorySearchResults`).
- A message found opens its session there: read from `open`, with find open on that message (the excerpt's `id`) and its box
  without focus, so a phone raises no keyboard. A line says that only part of the conversation shows, with
  **Go to the end** (`pwa/src/components/history-transcript-view.tsx#HistoryTranscriptView`). Where `open` is
  no longer good, the end is read and find goes on to older messages
  (`pwa/src/hooks/use-history-transcript.ts#useHistoryTranscript`). Back shows the results where they were.
- One search runs at a time on the whole server. Another waits a second, then gets `busy`
  (`server/agent_history_search.go#historySearchWait`).

### What a row shows

- Each row shows the agent, the title, the age, the branch, the folder relative to the root, the
  model (OpenCode only) and a **Running** badge when the session runs in a tab now
  (`server/agent_history.go#historySession`,
  `pwa/src/components/agent-history-row.tsx#AgentHistoryRow`).
- **Title.** For Claude Code: the custom title, else the AI title, else the first prompt, never a
  command's output (`server/agent_history_claude.go#parseClaudeHistory`). For Codex: the thread name
  from `session_index.jsonl`, else the first prompt; a fork with no prompt of its own takes its
  parent's (`server/agent_history_codex.go#forkTitles`, `#historyAPI.codexSession`). For OpenCode:
  the service's title (`server/agent_history_opencode.go#opencodeHistoryEntry`). Titles are one line
  of at most 200 bytes, cut with "…" (`server/agent_history.go#historyTitle`). A title taken from
  the first prompt shows in italics (`pwa/src/components/agent-history-row.tsx#HistoryTitle`).
- **Branch.** Claude Code's recorded branch other than `HEAD`, or Codex's recorded branch
  (`server/agent_history_claude.go#parseClaudeHistory`,
  `server/agent_history_codex.go#parseCodexHistory`).
- **Age.** Whole days from one day on, otherwise "… ago"
  (`pwa/src/utils/session-age.ts#sessionAge`).

### Reading an old conversation

- Only a session the list would show for this pane can be read. Any other session, or a transcript
  that is gone, answers `session_not_found` (`server/agent_resume.go#agentAPI.findHistorySession`,
  `#agentAPI.handleHistoryTranscript`).
- The file read is the one the scan matched (`server/agent_resume.go#agentAPI.historyAgentSession`).
  The first read is the end of the conversation, and **Show earlier** loads older entries
  (`server/agent_resume.go#agentAPI.handleHistoryTranscript`). The PWA reads it once and does not
  poll (`pwa/src/hooks/use-history-transcript.ts`). It can be searched as in Chat (see
  [chat-view.md](chat-view.md)).
- The size limits are those of the Chat view: 200 entries per read, at most 8 MB read from a file's
  end, and 4 reads at once across the server (`server/agent.go#agentMaxEntries`,
  `#transcriptReads`).
- A view-only device gets the words only, without tool calls or notes, as in Chat
  (`server/agent_resume.go#agentAPI.handleHistoryTranscript`).

### Resuming

The server builds the command line itself; the client names only the agent, the session, where,
fork, a mode and whether to skip extra flags (`server/agent_resume.go#resumeRequest`). The request
body is at most 8 KB (`server/agent_resume.go#agentAPI.handleResume`).

| Agent       | Resume                          | Fork                                          |
| ----------- | ------------------------------- | --------------------------------------------- |
| Claude Code | `claude --resume <id>`          | `claude --resume <id> --fork-session`         |
| Codex       | `codex resume --no-daemon <id>` | `codex fork --no-daemon <id>`                 |
| OpenCode    | `opencode --session <id>`       | The service forks it, then the fork is opened |

Sources: `server/agent_resume.go#resumeCommand`, `#resumeSession`,
`server/agent_history_opencode.go#opencodeClient.fork`.

- **The folder.** The command runs in the folder the session ran in, while that folder still exists
  inside the root, otherwise in the root (`server/agent_resume.go#resumeDir`). A new tab opens in
  that folder itself, with no `cd` typed (`server/agent_resume.go#agentAPI.resumeInTab`). "Here"
  puts a `cd` in front, in the shell's own syntax (fish, PowerShell, others), only when the pane is
  in another folder (`server/agent_resume.go#resumeCommand`, `#agentAPI.resumeHere`).
- **In a new tab.** A tab opens in the pane's group at that folder, named after the title cut to 32
  characters (else `agent:<first 8 of id>`). Once its shell is ready, the line is typed. An
  unsupported shell closes the tab again (`server/agent_resume.go#resumeTabName`,
  `#agentAPI.resumeInTab`).
- **Here, in a shell at its prompt.** The shell must be idle. Termote sends Ctrl+C, waits 200 ms,
  checks again, then types the line; a busy pane answers `pane_busy`
  (`server/agent_resume.go#agentAPI.resumeHere`).
- **Here, in a running agent.** Only Claude Code and Codex, idle, of the same kind and in the same
  folder, take `/resume <id>` as a chat message. Another kind, or a fork, answers
  `resume_agent_kind`; another folder answers `resume_agent_dir`
  (`server/agent_resume.go#agentAPI.handleResume`, `#agentAPI.resumeInAgent`, `#resumesInAgent`).
- **A session that already runs** is never opened a second time. The server answers `session_live`
  with that tab and pane, and the PWA marks the row as running. A fork is still allowed
  (`server/agent_resume.go#agentAPI.handleResume`, `pwa/src/hooks/use-resume-session.ts#resume`).
- Once text starts to be typed, it is finished even if the client goes away
  (`server/agent_resume.go#agentAPI.handleResume`). The PWA waits up to 45 seconds
  (`pwa/src/hooks/use-mux-api.ts#RESUME_REQUEST_TIMEOUT_MS`).
- A start mode applies only to a typed line, and the reply says whether it was applied. Extra flags
  never apply to a request from the CLI (`server/agent_resume.go#agentAPI.handleResume`). A mode
  that loosens the agent's permissions is refused with 403 `mode_refused` to a request that may not
  give a grant (the CLI, for one); an unknown mode answers `invalid_mode`
  (`server/agent_resume.go#agentAPI.handleResume`, `server/agent_start_mode.go#errInvalidAgentMode`,
  `#errModeRefused`, `#checkAgentMode`).
- After a resume, "here" switches to the Chat view. "Tab" opens the new tab's Chat view once the
  session list shows it (`pwa/src/App.tsx#onSessionResumed`).
- Each resume writes an audit line naming the agent, the first 8 characters of the id, where and
  fork (`server/agent_resume.go#agentAPI.handleResume`).

### Which buttons show

- A running session shows **Fork** (always into a new tab) and **Open the running tab**. Any other
  session shows **Resume here**, when allowed, and **Resume in a new tab**
  (`pwa/src/components/agent-history-sheet.tsx#ResumeBar`).
- **Resume here** is offered only in these cases (`pwa/src/utils/agent-start.ts#canResumeHere`,
  `#resumeHereAgent`, `pwa/src/App.tsx#here`,
  `pwa/src/components/agent-history-sheet.tsx#ResumeBar`):
  - The pane is the one on screen, on a full device, and the backend runs Tasks.
  - The pane shows a shell, or it runs Claude Code or Codex idle or done. For a pane running an agent, only
    that agent's own sessions.

## States

N/A: a session listed here has no state Termote changes. Only "running in a tab now" is shown, read
from the session list at each request (`server/agent_resume.go#agentAPI.liveSessions`,
`#agentAPI.markLive`).

## Permissions

| Role             | May                                                                     | May not                                                                                                                                                                                                                                            |
| ---------------- | ----------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full device      | List, read, resume, fork, open the running tab                          | –                                                                                                                                                                                                                                                  |
| View-only device | List and read in a git repository that is not a home folder; words only | List outside such a repository (`view_only`); see OpenCode titles; resume or fork (`server/agent_history.go#agentAPI.historyRoot`, `#viewHistoryTitles`, `server/files.go#filesAPI.viewHidesRoot`, `server/agent_resume.go#agentAPI.handleResume`) |
| Local CLI        | The same routes; resume without the desktop app's extra flags           | Pick a mode that loosens permissions (`mode_refused`, `server/agent_start_mode.go#checkAgentMode`)                                                                                                                                                 |

Searching what was said is for a full device and the local CLI: a view-only device gets `view_only`
(`server/agent_history_search.go#agentAPI.handleHistorySearch`).

The list, the search and the transcript refuse a cross-site page
(`server/agent_history.go#agentAPI.handleHistory`,
`server/agent_resume.go#agentAPI.handleHistoryTranscript`). Resume passes the server-wide write
guard (`server/serve.go#buildServerWith`). Rules: `docs/security-invariants/agents.md`, "Agent
session history and resume".

## Validation and messages

| Case                                                                           | Code                                                   | Where                                                                                                                                 |
| ------------------------------------------------------------------------------ | ------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------- |
| Unknown agent, bad cursor, bad id, bad where                                   | `invalid_request`                                      | `server/agent_history.go#agentAPI.handleHistory`, `server/agent_resume.go#agentAPI.handleHistoryTranscript`, `#agentAPI.handleResume` |
| Search for under 2 characters or over 256 bytes, or a cursor of another search | `invalid_request`                                      | `server/agent_history_search.go#parseHistoryQuery`                                                                                    |
| Search while another runs                                                      | `busy` (429)                                           | `server/agent_history_search.go#agentAPI.handleHistorySearch`                                                                         |
| Search from a view-only device                                                 | `view_only`                                            | `server/agent_history_search.go#agentAPI.handleHistorySearch`                                                                         |
| Body over 8 KB                                                                 | `too_large`                                            | `server/agent_resume.go#agentAPI.handleResume`                                                                                        |
| Backend without Files, or without Tasks (psmux)                                | `unsupported` (501)                                    | `server/agent_history.go#agentAPI.historyRoot`, `server/agent_resume.go#agentAPI.handleResume`, `server/mux_tmux_tasks.go#runsTasks`  |
| Session not in this folder                                                     | `session_not_found`                                    | `server/agent_resume.go#errSessionNotFound`                                                                                           |
| Session runs in another tab                                                    | `session_live`                                         | `server/agent_resume.go#errSessionLive`                                                                                               |
| Agent in the pane cannot take it                                               | `resume_agent_kind`, `resume_agent_dir`                | `server/agent_resume.go#errResumeAgentKind`, `#errResumeAgentDir`                                                                     |
| Pane not at an idle prompt                                                     | `pane_busy`                                            | `server/agent_start.go#errStartPaneBusy`                                                                                              |
| Shell not supported                                                            | `unsupported_shell`                                    | `server/tasks_run.go#errTaskShell`                                                                                                    |
| Mode that loosens, without a grant                                             | `mode_refused` (403)                                   | `server/agent_start_mode.go#errInvalidAgentMode`, `#checkAgentMode`                                                                   |
| Unknown mode                                                                   | `invalid_mode`                                         | `server/agent_start_mode.go`, `server/agent_resume.go#agentAPI.handleResume`                                                          |
| Pane gone from the snapshot                                                    | `unknown_pane`                                         | `server/agent_resume.go#agentAPI.handleResume`                                                                                        |
| Session folder not usable                                                      | `invalid_root`                                         | `server/agent_resume.go#agentAPI.handleResume`                                                                                        |
| OpenCode service does not answer a fork                                        | `agent_unavailable`                                    | `server/agent_opencode_input.go#errOpencodeNoReply`                                                                                   |
| View-only device where Files hides the root                                    | `view_only`                                            | `server/agent_history.go#agentAPI.historyRoot`                                                                                        |
| "Here" in a running agent that is not idle, or has a draft                     | `input_not_ready`, `input_has_draft`, other send codes | `server/agent_resume.go#agentAPI.resumeInAgent`                                                                                       |

The PWA shows `errors.<code>` for each (`pwa/src/i18n/messages/en/errors.ts`, for example
`pwa/src/i18n/messages/en/errors.ts#errors.pane_busy`, `#errors.resume_agent_kind`,
`#errors.unsupported_shell`). The sheet's own states are `chat.history.loading`, `empty`, `noMatch`,
`failed`, `viewOnly` and `truncated` (`pwa/src/i18n/messages/en/chat.ts#chat.history.search`).

## Data touched

Nothing is written by the list or the reader. The agents' own files are read, and OpenCode's service
is asked over HTTP. Resume types into a pane or opens a tab, and writes an audit line
(`server/agent_resume.go#agentAPI.handleResume`). An OpenCode fork creates a session in OpenCode's
service (`server/agent_history_opencode.go#opencodeClient.fork`).

## Known limits

- Termote does not handle worktrees specially. A linked worktree is its own root, so its pane lists
  only the sessions that ran inside it (`server/agent_history.go#agentAPI.historyRoot`,
  `#inHistoryRoot`).
- A search does not look in OpenCode's conversations, in tool output, nor past the first 32 KB of one
  message, the part the Chat view shows (`server/agent_claude.go#claudeMaxText`).
- psmux cannot resume (`server/mux_tmux_tasks.go#runsTasks`). On Zellij, a session with no client
  attached cannot open the new tab (`server/mux_zellij_tasks.go#zellijMux.NewTaskTab`).
- Windows PowerShell 5.1 is accepted for resume, with PowerShell syntax
  (`server/tasks_shell.go#resumeShellKind`).

## Open questions

1. The `truncated` notice says only "the latest 2000 Codex runs"
   (`pwa/src/i18n/messages/en/chat.ts#chat.history.truncated`), and the user guide covers Codex and
   OpenCode only (`website/src/content/docs/usage/agent-chat.mdx#resuming-an-old-session`). The
   2000-file cap also applies to Claude Code
   (`server/agent_history_claude.go#historyAPI.scanClaude`). Should the message and the guide name
   every agent? Who answers: Lam Ngoc Khuong.
2. The user guide says a pane with no agent shows "its three latest sessions with a **Resume**
   button each" (`website/src/content/docs/usage/agent-chat.mdx#resuming-an-old-session`). The code
   leaves out running sessions, and hides Resume on a view-only device or a backend without Tasks
   (`pwa/src/components/recent-sessions.tsx#recent`, `#RecentSessions`,
   `pwa/src/components/chat-view.tsx#where`). Should the guide say so? Who answers: Lam Ngoc Khuong.
3. The user guide says Resume in a new tab opens "in the folder the session ran in"
   (`website/src/content/docs/usage/agent-chat.mdx#resuming-an-old-session`). The code falls back to
   the root when that folder is gone (`server/agent_resume.go#resumeDir`). Should the guide mention
   the fallback? Who answers: Lam Ngoc Khuong.
4. `docs/security-invariants/agents.md#security-invariants-agents` says resume takes "only the four
   fields". The request has six, with `mode` and `noExtraFlags`
   (`server/agent_resume.go#resumeRequest`). Should the invariant entry be corrected? Who answers:
   Lam Ngoc Khuong.
5. Is it intended that a linked worktree's pane does not list the sessions of its main checkout, and the
   other way round? Who answers: Lam Ngoc Khuong.
