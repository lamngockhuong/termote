---
title: "Chat view"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-24
---

# Chat view

When a pane runs Claude Code, Codex or OpenCode, the Chat view shows that agent's conversation as messages
and lets the user answer it from a message box. It works on a phone, where reading long replies in a
terminal and typing a prompt into one is hard. It is a second view of the same session, not a separate
session. What the user sends goes into the pane the agent runs in; OpenCode is the exception, and gets it
through its own background service. Whatever the agent writes shows in the terminal and in Chat alike.
Optional settings, all off by default, let a plain shell pane start an agent or run shell commands from
Chat.

## Where it is reached

| Entry point                                                                  | Who                  | Note                                                                                                                                                                                                |
| ---------------------------------------------------------------------------- | -------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Header view switcher, **Chat**                                               | Any signed-in device | Offered per pane, see "When Chat is offered"                                                                                                                                                        |
| A new tab, with Settings → Sidebar & tabs → **New tabs open on** set to Chat | Any device           | See "New tabs opening on Chat"                                                                                                                                                                      |
| `GET /api/mux/panes/{id}/agent/transcript`                                   | Any role             | The conversation, read page by page (`server/agent.go#registerAgentRoutes`)                                                                                                                         |
| `POST /api/mux/panes/{id}/agent/message`                                     | Full role, CLI       | Sends a message (`server/agent_input.go#agentAPI.registerInputRoutes`)                                                                                                                              |
| `POST /api/mux/panes/{id}/agent/interrupt`                                   | Full role            | **Stop** (`server/agent_input.go#agentAPI.registerInputRoutes`, `server/agent_interrupt.go#agentAPI.handleInterrupt`)                                                                               |
| `GET /api/mux/panes/{id}/agent/prompt`                                       | Any role             | Dialog, suggestion, working line, queue, reply being written (`server/agent_input.go#agentAPI.registerInputRoutes`)                                                                                 |
| `POST /api/mux/panes/{id}/agent/start`                                       | Full role            | Starts an agent in a shell pane (`server/agent_input.go#agentAPI.registerInputRoutes`, `server/agent_start.go#agentAPI.handleStart`)                                                                |
| `GET /api/mux/panes/{id}/agent/start`                                        | Any role             | Follows a start this page made (`server/agent_start.go#agentAPI.handleStart`)                                                                                                                       |
| `POST /api/mux/panes/{id}/agent/submit-draft`                                | Full role            | Sends the terminal's own draft as it is, offered by the composer when the box holds one (`server/agent_input.go#agentAPI.registerInputRoutes`, `pwa/src/components/chat-composer.tsx#Notice.draft`) |
| `GET /api/mux/panes/{id}/agent/commands`                                     | Any role             | The agent's custom slash commands and skills, see "Slash commands" (`server/agent_commands.go#agentAPI.registerCommandsRoute`)                                                                      |
| `termote agents send` / `read`                                               | Local CLI            | Same routes, see [orchestrator-agents-cli](orchestrator-agents-cli.md)                                                                                                                              |

Related: [session-history](session-history.md) (old sessions), [claude-code-questions](claude-code-questions.md)
(dialogs as data), [uploads](uploads.md) (images), [tokens-and-cost](tokens-and-cost.md),
[mux-backends](mux-backends.md), [settings](settings.md).

## Behaviour

### When Chat is offered

The header offers Chat for a pane in any of these three cases (`pwa/src/app-views.ts#APP_VIEWS`,
`#chatAvailable`):

- The backend can tell which agent a pane runs, the pane has an agent, and that agent is Claude
  Code, Codex or OpenCode (`pwa/src/chat-agents.ts#CHAT_AGENTS`).
- A full device could start an agent in that pane (`pwa/src/app-views.ts#startOffered`).
- Settings → Chat → **Run commands from Chat** is on and the pane qualifies
  (`pwa/src/app-views.ts#shellChatOffered`).

tmux, Herdr, herdr-core and Zellij all report that they can read a pane's agent. tmux, herdr-core
and Zellij need a host where Termote can walk processes (Linux, macOS, Windows), and Herdr always
reports it (`server/mux_tmux.go#tmuxMux.Caps`, `server/mux_herdr.go#herdrMux.Caps`,
`server/mux_hc_ops.go#hcMux.Caps`, `server/mux_zellij.go#zellijMux.Caps`,
`server/agent_proc_other.go#agentProcSupported`). Chat stays offered for a moment after its
condition drops, while the session list catches up with an agent that is starting or exiting
(`pwa/src/app-views.ts#ViewContext.chatHeld`, `#APP_VIEWS`).

### How the pane's agent and its transcript are found

- **tmux, psmux, Zellij, herdr-core.** Termote walks the process tree under the pane's shell,
  breadth first, at most 6 levels and 256 processes. The first Claude Code, Codex or OpenCode
  process it meets is the pane's agent (`server/agent_proc.go#agentProcMaxDepth`,
  `#agentProcMaxNodes`, `#walkForClaude`). On tmux the pane is the window's active pane
  (`server/mux_tmux.go#tmuxMux.AgentSession`). The walk is cached for 3 seconds. The session file is
  read again on every lookup, because `/clear` or a resume changes the session while the process
  stays the same (`server/agent_proc.go#agentTreeTTL`).
- **Claude Code.** A process counts only when its session file in its own config dir has a start
  time that matches the process, and the process is in the pane's foreground: a Claude Code
  suspended with Ctrl+Z does not count (`server/agent_proc.go#findClaudeSessionNow`,
  `#sessionOfProc`). Its transcript is `<claudeDir>/projects/*/<sessionId>.jsonl`, and the resolved
  path must stay inside that dir (`server/agent_claude.go#claudeJournal.Locate`). A session forked
  with `--fork-session` reads the parent's transcript until it writes its own
  (`server/agent_claude.go#claudeJournal.Locate`).
- **Codex.** The process must be a Codex TUI that holds open for writing a rollout of a user thread
  inside its own `CODEX_HOME/sessions`. The file read is always that open file and is never looked
  up by name (`server/agent_proc_codex.go`, `server/agent_codex.go#codexJournal.Locate`). Only a
  Codex run with `--no-daemon` writes its own rollout; a Codex started without it, whose rollouts a
  shared `app-server` daemon writes, gets no Chat view. A start from Chat adds `--no-daemon`
  (`server/agent_proc_codex.go`, `server/agent_start.go#agentStartArgs`). On tmux its status is the
  rollout's latest turn. A turn begun before the Codex process started was cut short by an earlier
  Codex, so a session resumed after that is idle, not working (`server/agent_codex.go#codexStatus`).
  This needs a server that was running before that Codex started: with an older Codex, the turn shows
  as working until the next one ends (`server/agent_proc_clock.go#bootClock`).
- **OpenCode.** The session comes from the TUI's `--session` argument, or on Herdr from what Herdr's
  OpenCode integration reports. Its messages are read from OpenCode's background service. A TUI
  started without `--session`, or one whose service is not running, shows only the agent's logo
  (`server/agent_opencode.go`, `server/agent.go#agentAPI.agentError`).
- **Herdr.** The agent and session come from Herdr's `pane.get`
  (`server/mux_herdr.go#herdrMux.AgentSession`), or from one `agent.list` when the overview looks up
  several panes (`server/mux_herdr.go#herdrMux.ListAgentSessions`) or select menus are checked for
  (`server/mux_herdr.go#herdrMux.ListAgentStates`).
  Never from the cached snapshot: Herdr sends no event when only the session changes. The checks
  before a write always use `pane.get` (`server/mux_herdr.go#herdrMux.AgentSessionNow`).
- A pane with no agent session answers 404 (`server/agent.go#agentAPI.agentError`).

### Reading the conversation

- The first read takes the end of the transcript, later reads take what follows the server-issued
  cursor, and the user can page back to older entries with `before`
  (`server/agent.go#agentAPI.handleTranscript`, `#readTranscript`). A read with `head=1` returns
  only the session and a cursor naming it, and reads no entry; that is what a reply needs
  (`server/agent.go#agentAPI.handleTranscript`).
- The PWA reads it again every 1.5 seconds while Chat is visible, and backs off after failures
  (`pwa/src/hooks/use-agent-transcript.ts#POLL_INTERVAL`, `#delay`).
- A session with no transcript yet reads as an empty conversation whose cursor already names the
  session, so the first message can be sent (`server/agent.go#readTranscript`).
- Clients asking for the same read within a short time share one read, and at most 4 reads run at
  once across the server (`server/agent.go#agentAPI.readCached`, `#transcriptReads`).
- A view-only device gets the user's and the agent's words and pasted images only. It gets no tool
  calls or their output, no notes such as `!` command output or hook output, and a compaction
  summary reads "Context compacted" (`server/agent.go#viewTranscript`).
- An agent's text is drawn as Markdown, and a line it ended stays a line, as in the terminal
  (`pwa/src/utils/markdown-breaks.ts#keepLineBreaks`). A Markdown file in Files joins such lines, as CommonMark
  does.

### Finding in the conversation

- Ctrl+F (Cmd+F on Apple platforms) in Chat or its message box, or the header's magnifier, opens a find
  bar. The same bar is in an old session's and a subagent's conversation
  (`pwa/src/hooks/use-chat-find.ts#useChatFind`, `#forList`,
  `pwa/src/components/chat-find-bar.tsx#ChatFindBar`,
  `pwa/src/components/history-transcript-view.tsx#TranscriptReader`). Every role has it: it reads only
  what the device may already read.
- What matches is a message: the user's and the agent's text, as written and without Markdown's marks.
  Notes, summaries and thinking are not searched, nor a correction the bubbles layout leaves
  out (`pwa/src/utils/chat-find.ts#chatFindMatches`, `#withoutMarks`).
- The wrench in the bar, off at first, searches tool calls too: what their cards show (description, command
  or file, changed lines, questions and answers, output), not the tool's name
  (`pwa/src/utils/tool-part.ts#toolTexts`). It shows only where the conversation held has tool calls, so never on
  a view-only device, whose server leaves them out.
- Going to a tool call opens its run, its card and the whole block with the words, and folds them again
  when find goes elsewhere. What the reader pressed meanwhile stays as they left it, and closing find folds
  nothing (`pwa/src/components/chat-tool-run.tsx#useFoundRun`,
  `pwa/src/components/chat-found-tool.ts#useFoundOpen`).
- It starts at the newest match, and Enter goes to an older one. The current message is kept by its id as
  others come in. A message not drawn is drawn first; one whose match does not show, such as a link's
  address, is boxed (`pwa/src/hooks/use-chat-find.ts#useChatFind`).
- Older entries are read one page at a time while there are words to find, without moving the page, up to
  2,000 entries held (`pwa/src/hooks/use-chat-find.ts#CHAT_FIND_MAX`). Past that, or after a read that
  failed, **Search older messages** goes on.

### Sending a message

- Messages are refused in these cases:
  - A view-only device (`server/agent_input.go#agentAPI.handleMessage`).
  - More than 16 KB of text, or a request body over 64 KB, both `text_too_long`
    (`server/agent_input.go#agentMaxText`, `#agentAPI.handleMessage`).
  - An empty message with no images (`server/agent_input.go#agentAPI.handleMessage`).
  - Any cursor-less message that is not a start, with `invalid_request` "cursor is required"
    (`server/agent_input.go#agentAPI.handleMessage`).
  - More than 5 images (`invalid_request`), an image id no longer on the server (`invalid_request`,
    with the ids), or a server without an upload store (503 `uploads_unavailable`)
    (`server/agent_input.go#agentMaxImages`, `#agentAPI.imagePaths`).
- A reply from a desktop notification (`via: "notification"`) is text alone: no images, no
  `replaceDraft`, no `starting`, and it is never typed over a draft
  (`server/agent_input.go#agentAPI.handleMessage`).
- `starting: true` sends the first message to a Codex that has no session yet: text alone, with no
  cursor (`server/agent_input.go#agentAPI.handleMessage`).
- A message from the CLI or a desktop notification that starts with `!` (a shell escape) is refused.
  The PWA's user may still send one (`server/agent_input.go#agentAPI.handleMessage`).
- The message must carry the cursor of the session the user was reading. If the pane now runs
  another session, the server answers `session_changed` and the PWA reloads the conversation
  (`server/agent_input.go#agentAPI.handleMessage`, `#agentAPI.sendMessage`).
- While the agent works, the message goes into the agent's own queue and the route answers 202. A
  slash command is refused while the agent works, for agents that do not queue commands
  (`server/agent_input.go#agentAPI.sendMessage`, `#agentAPI.handleMessage`). Queued messages, read
  off the terminal screen, show at the end of the conversation (Claude Code and Codex only)
  (`pwa/src/components/chat-queued.tsx`, `pwa/src/chat-agents.ts#queueShownAgent`).
- An open dialog or a pane in tmux copy mode (`input_not_ready`), or text already typed in the
  terminal's input box (`input_has_draft`) refuse the message, and no key is sent
  (`server/agent_input.go#agentReady`, `#agentAPI.sendMessage`). The user may choose to clear the
  terminal's draft and send (`replaceDraft`), or send the draft as it is (`submit-draft`)
  (`server/agent_input.go#errDialogOpen`, `pwa/src/components/chat-composer.tsx#Notice.replace`,
  `#Notice.draft`).
- Writes to one pane are serialized. One that waits too long behind earlier writes is refused with
  `input_busy`, and nothing is typed (`server/agent_input.go#errInputBusy`,
  `#agentAPI.handleMessage`).
- Once text is pasted, Enter is sent even if the client goes away
  (`server/agent_input.go#agentAPI.handleMessage`).
- OpenCode messages go through its service, not as keys
  (`server/agent_input.go#agentAPI.sendMessage`).
- A message just sent shows at once, with "Sending…" under it, until the transcript's own copy
  replaces it (`pwa/src/components/chat-outgoing.tsx#ChatOutgoing`).

### The composer

- Ctrl/Cmd+Enter sends by default. Settings → Chat → **Send messages and comments with** can make
  Enter alone send (`pwa/src/hooks/use-settings.ts#ChatSendKey`, `#PasteSource`,
  `pwa/src/components/chat-composer.tsx#onKeyDown`). An Enter that confirms an input method's
  candidate neither sends nor picks from the "/" list, also in Safari, where it arrives after the
  composition ended (`pwa/src/utils/send-key.ts#isSendKey`,
  `pwa/src/utils/ime-composing.ts#imeComposing`).
- Tab in an empty box takes the agent's suggested next message
  (`pwa/src/components/chat-composer.tsx#onKeyDown`).
- The composer counts the server's 16 KB limit in UTF-8 bytes
  (`pwa/src/components/chat-composer.tsx#MAX_MESSAGE_BYTES`).
- Each refusal code from the server maps to a message the user sees
  (`pwa/src/components/chat-composer.tsx#noticeFor`).
- **Stop** ends the agent's turn and is refused for a view-only device
  (`server/agent_interrupt.go#agentAPI.handleInterrupt`).

### Slash commands

- The composer lists the pane agent's built-in commands (Claude Code, Codex, OpenCode) and the
  custom ones the server reads, each after the agent's trigger
  (`pwa/src/hooks/use-chat-commands.ts#useChatCommands`,
  `pwa/src/utils/slash-commands.ts#BUILTIN_COMMANDS`).
- Claude Code: the project's `.claude/commands` and `.claude/skills` under the pane root, then the
  user's in its config dir, then enabled plugins'. A name met twice keeps the first (project, user,
  plugin). The project's are left out where the files routes deny `.claude`
  (`server/agent_commands.go#agentAPI.handleCommands`, `#listAgentCommands`).
- Codex: its skills. OpenCode: the service's own lists, opening no file. Any other agent gets an
  empty list (`server/agent_commands.go#agentAPI.handleCommands`).
- Only a file's start (8 KB) is read, and only a name, a one-line description (at most 200 runes)
  and Claude Code's `argument-hint` (at most 300) leave the server; commands dirs are walked at most 4 levels deep
  (`server/agent_commands.go#commandsCacheTTL`).
- While a message is only `/name` and a space, the command's argument hint
  shows in grey after it, as in Claude Code's own input box; it is never part of the message
  (`pwa/src/utils/slash-commands.ts#awaitsArguments`, `pwa/src/components/chat-composer.tsx#ChatComposer`).
- A view-only client gets no project commands where Files hides the root, and otherwise only files
  git tracks (`server/agent_commands.go#agentAPI.projectView`).
- The route is a same-site GET, cached 5 s on the server; the PWA reuses a pane's list for 30 s and
  treats a failed read as an empty list, so the built-ins still show
  (`server/agent_commands.go#agentAPI.handleCommands`, `#commandsCacheTTL`,
  `pwa/src/hooks/use-agent-commands.ts#COMMANDS_TTL`, `#load`).

### Layouts

Settings → Chat → **Chat layout** has three values. The default, classic, is a timeline of dots.
Cards puts each reply on a card, with tool runs as quiet rows and the user's messages as bubbles.
Bubbles makes each agent step a titled message of its own
(`pwa/src/utils/chat-layout.ts#CHAT_LAYOUTS`, `#ChatLayout`, `#DEFAULT_CHAT_LAYOUT`). An unknown
stored value falls back to classic (`pwa/src/utils/chat-layout.ts#resolveChatLayout`). The layout is
set on the conversation as an attribute (`pwa/src/components/chat-view.tsx#AgentChat`).

### The reply being written

Claude Code writes a reply block to its transcript only once the block is complete. With Settings →
Chat → **Show the reply being written** on (off by default), the PWA asks for the reply as the
terminal draws it (`pwa/src/hooks/use-settings.ts#Settings.chatWritingPreview`,
`pwa/src/hooks/use-agent-prompt.ts#poll`). The server reads it off the same screen capture as the
working line, and only when the client asks with `writing=1`. Tool calls, background-agent notices
and the user's own message are never taken for a reply
(`server/agent_claude_writing.go#withWriting`). The text kept is at most the last 4000 bytes and 80
rows (`server/agent_claude_writing.go#claudeWritingMaxBytes`, `#claudeWritingMaxRows`). It shows in
a dashed box under the conversation until the transcript has it
(`pwa/src/components/chat-writing.tsx#ChatWriting`).

### The working row and what still runs

- While a turn runs, a row under the conversation shows the terminal's working line: the agent's
  word, its phase, the elapsed time and the tokens. Without a readable line it still says that the
  agent works and for how long (`pwa/src/components/chat-activity-row.tsx`).
- After a turn ends, background commands it left running (shells, monitors) and running subagents
  show as one chip among the composer's buttons, such as "● 1 shell · 2 subagents". The chip opens a
  card that lists them, then the last ones to end. Once only ended ones are left, the chip stays,
  dimmed (`pwa/src/components/chat-running.tsx#CHAT_RUNNING_CARD_ID`, `#Where`, `#ChatRunningCard`).
  A view-only device sees each command's kind and times but not its description or command
  (`server/agent_subagents.go#viewSubagents`).
- With Settings → Chat → **Running work in the composer** off (it is on by default), the
  conversation's last row says what still runs instead, and a strip lists the subagents
  (`pwa/src/hooks/use-settings.ts#Settings.chatRunningChip`, `#chatRunningChip`,
  `pwa/src/components/chat-activity-row.tsx#ChatBackground`).

### New tabs opening on Chat

Settings → Sidebar & tabs → **New tabs open on** is Terminal by default, and can be set to Chat
(`pwa/src/utils/new-tab-view.ts#NEW_TAB_VIEWS`, `#NewTabView`, `#DEFAULT_NEW_TAB_VIEW`,
`pwa/src/components/settings-modal.tsx#SettingsModal`,
`pwa/src/i18n/messages/en/settings.ts#settings.group.layout`). With Chat set, a pane this device has
never shown opens on Chat only under two conditions: it is in another tab than the one shown before,
and Chat is offered there at that moment. A pane split or picked inside the same tab stays on the
terminal. A pane comes back on the view it was left on (`pwa/src/App.tsx#App`).

### Starting an agent from a shell pane

A full device, on a backend that can start agents, sees a start composer in a pane that shows only
its shell. The agent to start is a chip inside the composer, and the first message starts it with
that message (`pwa/src/components/start-composer.tsx#StartComposer`,
`pwa/src/app-views.ts#startOffered`). tmux backs this on every OS except Windows (psmux)
(`server/mux_tmux.go#tmuxMux.Caps`). The prompt is never typed into the shell. It is written to a
file the server owns, and the typed command line reads it back as one argument. The arguments come
from the server's own table (`server/agent_start_prompt.go`,
`server/agent_start.go#agentStartArgs`).

### Shell commands from Chat (off by default)

With Settings → Chat → **Run commands from Chat** on, a pane with no agent that shows its shell
offers **Terminal** in the start composer. A command sent there is typed into that pane through the
keys route, and its output is read back from the pane's text. Nothing goes to an agent
(`pwa/src/hooks/use-settings.ts#Settings.shellChat`, `pwa/src/utils/shell-chat.ts`). It needs a full
device and a backend that serves pane text (`pwa/src/app-views.ts#shellChatOffered`). There are two
modes (`pwa/src/utils/shell-chat.ts#exactPane`, `#ShellChatMode`, `#shellChatMode`):

- **Strict, tmux panes named by `%N`.** Chat types a command only at a prompt line the user has
  confirmed empty, and follows each command to its end
  (`pwa/src/components/shell-chat.tsx#runShellCommand`).
- **Simple, Herdr and herdr-core.** Chat types a line the way a keyboard does. It refuses only a
  password prompt it recognises, a line break, or a command the keys route would not take, and shows
  the pane's last 200 lines, read every second
  (`pwa/src/components/shell-chat-simple.tsx#SIMPLE_TEXT_LINES`, `#POLL_MS`).
- Zellij and other tmux targets get no Terminal option
  (`pwa/src/utils/shell-chat.ts#ShellChatMode`).

The commands are kept in the browser tab's `sessionStorage`, per machine: up to 50 runs per pane,
and the last 64 K characters (UTF-16 units, not bytes) of each run's output
(`pwa/src/utils/shell-chat.ts#KEY`, `#MAX_RUNS`, `#MAX_OUTPUT_CHARS`, `#addShellRun`,
`#updateShellRun`).

## States

The agent's status as the server reports it: `working`, `idle`, `blocked`, `done` or `unknown`
(`server/agent.go#AgentSession.Status`). It decides how a message is handled:

| Status      | A message sent from Chat                                          |
| ----------- | ----------------------------------------------------------------- |
| idle / done | Typed into an empty input box, 204                                |
| working     | Goes into the agent's queue, 202; a slash command may be refused  |
| blocked     | Refused, `input_not_ready` ("the agent is waiting for an answer") |
| unknown     | Refused, `input_not_ready`                                        |

Sources: `server/agent_input.go#agentReady`, `#agentAPI.sendMessage`, `#agentAPI.handleMessage`.
OpenCode is not in this table: its messages go to its service before this check
(`server/agent_input.go#agentAPI.sendMessage`).

### A permission dialog the card may not show whole

The server marks a permission dialog it may not have read whole (`server/agent_claude_prompt.go#AgentPrompt.Cut`).

- The card then warns that it may not show everything and to check the terminal before accepting, with **Open
  terminal** in the warning instead of at the card's foot
  (`pwa/src/components/prompt-card.tsx#mayBePartial`, `#PromptCard`).
- The warning adds no step: the options work as on any permission card.
- It stays above the part of the card that scrolls; on a low screen (a phone on its side) it scrolls with it
  (`pwa/src/components/prompt-card.tsx#PARTS`, `#SCROLLED`).
- A screen reader hears it with the card, with each option that accepts, and when the dialog is announced
  (`pwa/src/components/chat-composer.tsx#ChatComposer`).
- A held message has words of its own (below), and a view-only device, which cannot accept, gets no warning.

### A held message from another session

Claude Code can hold a message another session sent instead of delivering it, and asks in a dialog
its own status does not report.

- Chat shows a card with the sender (as it names itself), why the message is held, the message, and
  two answers: refuse it, which tells the sender, or deliver it
  (`server/agent_claude_held.go#findHeldDialog`, `pwa/src/components/prompt-card.tsx#PromptCard`).
  The card says when Claude Code shows only a part of the message, since all of it is delivered
  (`server/agent_claude_held.go#HeldMessage`).
- The pane counts as waiting for the user: Needs you, alerts, `termote agents list` and `wait`
  (`server/agent_menu_checks.go#agentAPI.menuBlocked`, `server/agent_claude_held.go#AgentPrompt.screenOnly`).
- Only a signed-in browser delivers. The CLI, Basic auth and a server without sign-in may only
  refuse; on such a server the card sends the user to the terminal
  (`server/agent_claude_held.go#mayDeliver`). The CLI is not shown the message
  (`server/agent_claude_held.go#heldFor`).
- When the same message was sent twice, a second dialog that reads the same opens at once. Termote
  cannot tell it from the first still open, so the card says the answer was sent and to check before
  answering again; its buttons come back after 3 seconds
  (`server/agent_claude_held.go#errHeldSameDialog`, `server/agent_input.go#agentAnsweredHold`).
- "Always deliver" is never offered (`server/agent_claude_held.go#notAlwaysDeliver`).
- A dialog that does not fit on the pane's screen is answered in the terminal
  (`server/agent_claude_held.go#findHeldDialog`).

## Permissions

| Role             | May                                                                | May not                                                                                                                                  |
| ---------------- | ------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------- |
| Full device      | Read, send, stop, answer dialogs, start agents, run shell commands | –                                                                                                                                        |
| View-only device | Read words and pasted images; see dialogs without buttons          | Send, stop, start, run commands; see tool calls or notes (`server/agent.go#viewTranscript`, `pwa/src/components/chat-view.tsx#viewCard`) |
| Local CLI        | Read and send through `termote agents`                             | Send a `!` shell escape (`server/agent_input.go#agentAPI.handleMessage`); deliver or read a held message                                 |

Every state-changing route also passes the server-wide same-site write guard
(`server/serve.go#buildServerWith`). The transcript read refuses a cross-site page
(`server/agent.go#agentAPI.handleTranscript`). The full rule list is in
`docs/security-invariants/agent-chat.md`.

## Validation and messages

Each refusal is a coded error. The PWA shows its own text per code. Codes: `text_too_long`,
`invalid_request`, `session_changed`, `input_not_ready`, `input_has_draft`, `paste_not_confirmed`,
`delivered_not_submitted`, `partial_paste`, `input_busy`, `target_changed`, `shell_refused`,
`view_only`, `uploads_unavailable`, and `agent_unavailable` for OpenCode
(`server/agent_input.go#errTextTooLong`, `#agentAPI.sendMessage`, `#errDialogOpen`,
`#errShellFromCLI`, `#agentAPI.imagePaths`, `server/auth_role.go#errViewOnly`,
`server/agent_opencode_input.go#errOpencodeNoReply`).

## Data touched

The server keeps no conversation data. It writes a start's prompt to a file of its own
(`server/agent_start_prompt.go`) and an audit line, with a hash and size but never the text, for
each message sent from the CLI or a notification (`server/agent_input.go#agentAPI.handleMessage`).
It reads the agents' own files (Claude Code's `projects/*/<id>.jsonl`, Codex rollouts) or OpenCode's
service, as above. On the device, Chat drafts are kept per pane in `sessionStorage`
(`pwa/src/utils/chat-draft.ts`), and so are shell runs (`pwa/src/utils/shell-chat.ts#KEY`). **Log out**
keeps them; **Log out and clear this device** forgets them in every tab, one left on the sign-in page
once the app loads there again (`pwa/src/utils/files-persist.ts#clearedAt`). The
settings are stored with the device's other settings in localStorage `termote-settings`
(`pwa/src/hooks/use-settings.ts#STORAGE_KEY`, `#getSnapshot`, `#writeSettings`).

## Known limits

- Only Claude Code, Codex and OpenCode have a Chat view (`pwa/src/chat-agents.ts#CHAT_AGENTS`).
- A host where Termote cannot walk processes offers no Chat on tmux, Zellij or herdr-core
  (`server/agent_proc_other.go#agentProcSupported`).
- Starting an agent from Chat is not offered on psmux (`server/mux_tmux.go#tmuxMux.Caps`).
- The reply being written is read for Claude Code only, from the screen alone
  (`server/agent_claude_writing.go`).
- Find does not ignore accents: "tim" does not find "tìm" (`pwa/src/utils/chat-find.ts#compileChatFind`).
- Find in tool calls does not see what the server cut from a long command, edit or output, nor the lines of
  a sensitive file, which it never sends (`server/agent.go#TranscriptPart`).

## Open questions

1. The description of Settings → Chat → **Run commands from Chat** says it "Needs tmux, the default
   terminal backend: Chat offers no Terminal on another"
   (`pwa/src/i18n/messages/en/settings.ts#settings.shellChat`, `#settings.shellChatDesc`). The code
   offers a simple mode on Herdr and herdr-core (`pwa/src/utils/shell-chat.ts#shellChatMode`), and
   the user guide describes that mode
   (`website/src/content/docs/usage/agent-chat.mdx#on-herdr-and-herdr-core`). Which is intended? Who
   answers: Lam Ngoc Khuong.
2. The user guide's Requirements list only tmux, psmux and Herdr for the Chat view
   (`website/src/content/docs/usage/agent-chat.mdx#requirements`). Zellij and herdr-core also report
   that they can read a pane's agent (`server/mux_zellij.go#zellijMux.Caps`,
   `server/mux_hc_ops.go#hcMux.Caps`). Should the guide list them? Who answers: Lam Ngoc Khuong.
3. The user guide says "Container mode is not supported"
   (`website/src/content/docs/usage/agent-chat.mdx#limitations`). Nothing in the Chat code refuses a
   container; the container image simply ships no Claude Code. Is this a product rule, or only a
   note that the agent is missing? Who answers: Lam Ngoc Khuong.
4. A code comment places **Running work in the composer** under Settings → Appearance
   (`pwa/src/components/chat-running.tsx`). The settings screen shows it in the Chat group
   (`pwa/src/components/settings-modal.tsx#SettingsModal`). The comment in
   `pwa/src/utils/new-tab-view.ts#NEW_TAB_VIEWS` likewise says Appearance, while **New tabs open
   on** is in Sidebar & tabs. Should both comments be corrected? Who answers: Lam Ngoc Khuong.
