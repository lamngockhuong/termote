---
title: "Chat view"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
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

| Entry point                                                                  | Who                  | Note                                                                                                                                                                  |
| ---------------------------------------------------------------------------- | -------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Header view switcher, **Chat**                                               | Any signed-in device | Offered per pane, see "When Chat is offered"                                                                                                                          |
| A new tab, with Settings → Sidebar & tabs → **New tabs open on** set to Chat | Any device           | See "New tabs opening on Chat"                                                                                                                                        |
| `GET /api/mux/panes/{id}/agent/transcript`                                   | Any role             | The conversation, read page by page (`server/agent.go:620`)                                                                                                           |
| `POST /api/mux/panes/{id}/agent/message`                                     | Full role, CLI       | Sends a message (`server/agent_input.go:427`)                                                                                                                         |
| `POST /api/mux/panes/{id}/agent/interrupt`                                   | Full role            | **Stop** (`server/agent_input.go:428`, `server/agent_interrupt.go:70`)                                                                                                |
| `GET /api/mux/panes/{id}/agent/prompt`                                       | Any role             | Dialog, suggestion, working line, queue, reply being written (`server/agent_input.go:430`)                                                                            |
| `POST /api/mux/panes/{id}/agent/start`                                       | Full role            | Starts an agent in a shell pane (`server/agent_input.go:432`, `server/agent_start.go:222`)                                                                            |
| `GET /api/mux/panes/{id}/agent/start`                                        | Any role             | Follows a start this page made (`server/agent_start.go:222-227`)                                                                                                      |
| `POST /api/mux/panes/{id}/agent/submit-draft`                                | Full role            | Sends the terminal's own draft as it is, offered by the composer when the box holds one (`server/agent_input.go:429`, `pwa/src/components/chat-composer.tsx:144-145`) |
| `GET /api/mux/panes/{id}/agent/commands`                                     | Any role             | The agent's custom slash commands and skills, see "Slash commands" (`server/agent_commands.go:63`)                                                                    |
| `termote agents send` / `read`                                               | Local CLI            | Same routes, see [orchestrator-agents-cli](orchestrator-agents-cli.md)                                                                                                |

Related: [session-history](session-history.md) (old sessions), [claude-code-questions](claude-code-questions.md)
(dialogs as data), [uploads](uploads.md) (images), [tokens-and-cost](tokens-and-cost.md),
[mux-backends](mux-backends.md), [settings](settings.md).

## Behaviour

### When Chat is offered

The header offers Chat for a pane in any of these three cases (`pwa/src/app-views.ts:171`, `pwa/src/app-views.ts:210-218`):

- The backend can tell which agent a pane runs, the pane has an agent, and that agent is Claude Code,
  Codex or OpenCode (`pwa/src/chat-agents.ts:5`).
- A full device could start an agent in that pane (`pwa/src/app-views.ts:244-253`).
- Settings → Chat → **Run commands from Chat** is on and the pane qualifies (`pwa/src/app-views.ts:224-239`).

tmux, Herdr, herdr-core and Zellij all report that they can read a pane's agent. tmux, herdr-core and Zellij
need a host where Termote can walk processes (Linux, macOS, Windows), and Herdr always reports it
(`server/mux_tmux.go:328`, `server/mux_herdr.go:167`, `server/mux_hc_ops.go:58`, `server/mux_zellij.go:153`,
`server/agent_proc_other.go:11`). Chat stays offered for a moment after its condition drops, while the
session list catches up with an agent that is starting or exiting (`pwa/src/app-views.ts:49-51`, `pwa/src/app-views.ts:171`).

### How the pane's agent and its transcript are found

- **tmux, psmux, Zellij, herdr-core.** Termote walks the process tree under the pane's shell, breadth
  first, at most 6 levels and 256 processes. The first Claude Code, Codex or OpenCode process it meets is
  the pane's agent (`server/agent_proc.go:9-18`, `server/agent_proc.go:215-239`). On tmux the pane is the
  window's active pane (`server/mux_tmux.go:1964-1971`). The walk is cached for 3 seconds. The session file
  is read again on every lookup, because `/clear` or a resume changes the session while the process stays
  the same (`server/agent_proc.go:19-22`).
- **Claude Code.** A process counts only when its session file in its own config dir has a start time that
  matches the process, and the process is in the pane's foreground: a Claude Code suspended with Ctrl+Z
  does not count (`server/agent_proc.go:178-182`, `server/agent_proc.go:200-203`). Its transcript is
  `<claudeDir>/projects/*/<sessionId>.jsonl`, and the resolved path must stay inside that dir
  (`server/agent_claude.go:78-99`). A session forked with `--fork-session` reads the parent's transcript
  until it writes its own (`server/agent_claude.go:93-97`).
- **Codex.** The process must be a Codex TUI that holds open for writing a rollout of a user thread inside
  its own `CODEX_HOME/sessions`. The file read is always that open file and is never looked up by name
  (`server/agent_proc_codex.go:15-24`, `server/agent_codex.go:41-60`). Only a Codex run with `--no-daemon`
  writes its own rollout; a Codex started without it, whose rollouts a shared `app-server` daemon writes, gets
  no Chat view. A start from Chat adds `--no-daemon` (`server/agent_proc_codex.go:15-21`,
  `server/agent_start.go:39`).
- **OpenCode.** The session comes from the TUI's `--session` argument, or on Herdr from what Herdr's
  OpenCode integration reports. Its messages are read from OpenCode's background service. A TUI started
  without `--session`, or one whose service is not running, shows only the agent's logo
  (`server/agent_opencode.go:12-18`, `server/agent.go:771-772`).
- **Herdr.** The agent and session come from Herdr's `pane.get` (`server/mux_herdr.go:222-240`).
- A pane with no agent session answers 404 (`server/agent.go:757-766`).

### Reading the conversation

- The first read takes the end of the transcript, later reads take what follows the server-issued cursor,
  and the user can page back to older entries with `before` (`server/agent.go:679-698`, `server/agent.go:768-771`).
  A read with `head=1` returns only the session and a cursor naming it, and reads no entry; that is what a
  reply needs (`server/agent.go:671-678`).
- The PWA reads it again every 1.5 seconds while Chat is visible, and backs off after failures
  (`pwa/src/hooks/use-agent-transcript.ts:14`, `pwa/src/hooks/use-agent-transcript.ts:210`).
- A session with no transcript yet reads as an empty conversation whose cursor already names the session,
  so the first message can be sent (`server/agent.go:779-788`).
- Clients asking for the same read within a short time share one read, and at most 4 reads run at once
  across the server (`server/agent.go:705-717`).
- A view-only device gets the user's and the agent's words and pasted images only. It gets no tool calls
  or their output, no notes such as `!` command output or hook output, and a compaction summary reads
  "Context compacted" (`server/agent.go:719-746`).

### Sending a message

- Messages are refused in these cases:
  - A view-only device (`server/agent_input.go:534`).
  - More than 16 KB of text, or a request body over 64 KB, both `text_too_long`
    (`server/agent_input.go:32-33`, `server/agent_input.go:559-565`, `server/agent_input.go:601-604`).
  - An empty message with no images (`server/agent_input.go:605-608`).
  - Any cursor-less message that is not a start, with `invalid_request` "cursor is required"
    (`server/agent_input.go:621-623`).
  - More than 5 images (`invalid_request`), an image id no longer on the server (`invalid_request`, with the
    ids), or a server without an upload store (503 `uploads_unavailable`) (`server/agent_input.go:34-35`,
    `server/agent_input.go:748-753`, `server/agent_input.go:763-765`).
- A reply from a desktop notification (`via: "notification"`) is text alone: no images, no `replaceDraft`,
  no `starting`, and it is never typed over a draft (`server/agent_input.go:575-580`,
  `server/agent_input.go:663-668`).
- `starting: true` sends the first message to a Codex that has no session yet: text alone, with no cursor
  (`server/agent_input.go:616-620`, `server/agent_input.go:659-660`).
- A message from the CLI or a desktop notification that starts with `!` (a shell escape) is refused. The
  PWA's user may still send one (`server/agent_input.go:586-599`).
- The message must carry the cursor of the session the user was reading. If the pane now runs another
  session, the server answers `session_changed` and the PWA reloads the conversation
  (`server/agent_input.go:621-631`, `server/agent_input.go:788-795`).
- While the agent works, the message goes into the agent's own queue and the route answers 202. A slash
  command is refused while the agent works, for agents that do not queue commands
  (`server/agent_input.go:800-832`, `server/agent_input.go:685-688`). Queued messages, read off the
  terminal screen, show at the end of the conversation (Claude Code and Codex only)
  (`pwa/src/components/chat-queued.tsx:13-16`, `pwa/src/chat-agents.ts:46-50`).
- An open dialog or a pane in tmux copy mode (`input_not_ready`), or text already typed in the terminal's
  input box (`input_has_draft`) refuse the message, and no key is sent (`server/agent_input.go:1181-1189`,
  `server/agent_input.go:836-858`). The user may choose to clear the terminal's draft and send
  (`replaceDraft`), or send the draft as it is (`submit-draft`) (`server/agent_input.go:1564`,
  `pwa/src/components/chat-composer.tsx:142-145`).
- Writes to one pane are serialized. One that waits too long behind earlier writes is refused with
  `input_busy`, and nothing is typed (`server/agent_input.go:191-193`, `server/agent_input.go:647-653`).
- Once text is pasted, Enter is sent even if the client goes away (`server/agent_input.go:654-657`).
- OpenCode messages go through its service, not as keys (`server/agent_input.go:797-799`).
- A message just sent shows at once, with "Sending…" under it, until the transcript's own copy replaces it
  (`pwa/src/components/chat-outgoing.tsx:8-11`).

### The composer

- Ctrl/Cmd+Enter sends by default. Settings → Chat → **Send messages and comments with** can make Enter
  alone send (`pwa/src/hooks/use-settings.ts:229-236`, `pwa/src/components/chat-composer.tsx:1005-1008`).
- Tab in an empty box takes the agent's suggested next message (`pwa/src/components/chat-composer.tsx:987-998`).
- The composer counts the server's 16 KB limit in UTF-8 bytes (`pwa/src/components/chat-composer.tsx:127-128`).
- Each refusal code from the server maps to a message the user sees (`pwa/src/components/chat-composer.tsx:164-165`).
- **Stop** ends the agent's turn and is refused for a view-only device (`server/agent_interrupt.go:70-73`).

### Slash commands

- The composer lists the pane agent's built-in commands (Claude Code, Codex, OpenCode) and the custom ones
  the server reads, each after the agent's trigger (`pwa/src/hooks/use-chat-commands.ts:13-34`,
  `pwa/src/utils/slash-commands.ts:176-201`).
- Claude Code: the project's `.claude/commands` and `.claude/skills` under the pane root, then the user's in
  its config dir, then enabled plugins'. A name met twice keeps the first (project, user, plugin). The
  project's are left out where the files routes deny `.claude` (`server/agent_commands.go:87-95`,
  `server/agent_commands.go:179-184`).
- Codex: its skills. OpenCode: the service's own lists, opening no file. Any other agent gets an empty list
  (`server/agent_commands.go:96-107`).
- Only a file's start (8 KB) is read, and only a name and a one-line description (at most 200 runes) leave
  the server; commands dirs are walked at most 4 levels deep (`server/agent_commands.go:21-31`).
- A view-only client gets no project commands where Files hides the root, and otherwise only files git
  tracks (`server/agent_commands.go:130-136`).
- The route is a same-site GET, cached 5 s on the server; the PWA reuses a pane's list for 30 s and treats a
  failed read as an empty list, so the built-ins still show (`server/agent_commands.go:66-77`,
  `server/agent_commands.go:24`, `pwa/src/hooks/use-agent-commands.ts:5-6`,
  `pwa/src/hooks/use-agent-commands.ts:25-27`).

### Layouts

Settings → Chat → **Chat layout** has three values. The default, classic, is a timeline of dots. Cards puts
each reply on a card, with tool runs as quiet rows and the user's messages as bubbles. Bubbles makes each
agent step a titled message of its own (`pwa/src/utils/chat-layout.ts:1-12`). An unknown stored value falls
back to classic (`pwa/src/utils/chat-layout.ts:14-17`). The layout is set on the conversation as an
attribute (`pwa/src/components/chat-view.tsx:930`).

### The reply being written

Claude Code writes a reply block to its transcript only once the block is complete. With Settings → Chat →
**Show the reply being written** on (off by default), the PWA asks for the reply as the terminal draws it
(`pwa/src/hooks/use-settings.ts:258`, `pwa/src/hooks/use-agent-prompt.ts:117-120`). The server reads it off
the same screen capture as the working line, and only when the client asks with `writing=1`. Tool calls,
background-agent notices and the user's own message are never taken for a reply
(`server/agent_claude_writing.go:11-28`, `server/agent_claude_writing.go:63-74`). The text kept is at most
the last 4000 bytes and 80 rows (`server/agent_claude_writing.go:36-39`). It shows in a dashed box under
the conversation until the transcript has it (`pwa/src/components/chat-writing.tsx:16-18`).

### The working row and what still runs

- While a turn runs, a row under the conversation shows the terminal's working line: the agent's word,
  its phase, the elapsed time and the tokens. Without a readable line it still says that the agent works
  and for how long (`pwa/src/components/chat-activity-row.tsx:10-13`).
- After a turn ends, background commands it left running (shells, monitors) and running subagents show as
  one chip among the composer's buttons, such as "● 1 shell · 2 subagents". The chip opens a card that
  lists them, then the last ones to end. Once only ended ones are left, the chip stays, dimmed
  (`pwa/src/components/chat-running.tsx:25-42`, `pwa/src/components/chat-running.tsx:105-109`).
- With Settings → Chat → **Running work in the composer** off (it is on by default), the conversation's
  last row says what still runs instead, and a strip lists the subagents
  (`pwa/src/hooks/use-settings.ts:291-295`, `pwa/src/hooks/use-settings.ts:369`,
  `pwa/src/components/chat-activity-row.tsx:48-50`).

### New tabs opening on Chat

Settings → Sidebar & tabs → **New tabs open on** is Terminal by default, and can be set to Chat
(`pwa/src/utils/new-tab-view.ts:1-8`, `pwa/src/components/settings-modal.tsx:1516-1519`,
`pwa/src/components/settings-modal.tsx:1626-1638`, `pwa/src/i18n/messages/en/settings.ts:59`). With Chat set, a pane this device has never shown opens on Chat only
under two conditions: it is in another tab than the one shown before, and Chat is offered there at that
moment. A pane split or picked inside the same tab stays on the terminal. A pane comes back on the view it
was left on (`pwa/src/App.tsx:1050-1064`).

### Starting an agent from a shell pane

A full device, on a backend that can start agents, sees a start composer in a pane that shows only its
shell. The agent to start is a chip inside the composer, and the first message starts it with that message
(`pwa/src/components/start-composer.tsx:137-140`, `pwa/src/app-views.ts:244-253`). tmux backs this on
every OS except Windows (psmux) (`server/mux_tmux.go:328`). The prompt is never typed into the shell.
It is written to a file the server owns, and the typed command line reads it back as one argument. The
arguments come from the server's own table (`server/agent_start_prompt.go:15-20`, `server/agent_start.go:28-41`).

### Shell commands from Chat (off by default)

With Settings → Chat → **Run commands from Chat** on, a pane with no agent that shows its shell offers
**Terminal** in the start composer. A command sent there is typed into that pane through the keys route,
and its output is read back from the pane's text. Nothing goes to an agent
(`pwa/src/hooks/use-settings.ts:296`, `pwa/src/utils/shell-chat.ts:1-5`). It needs a full device and a
backend that serves pane text (`pwa/src/app-views.ts:224-239`). There are two modes
(`pwa/src/utils/shell-chat.ts:173-196`):

- **Strict, tmux panes named by `%N`.** Chat types a command only at a prompt line the user has confirmed
  empty, and follows each command to its end (`pwa/src/components/shell-chat.tsx:123`).
- **Simple, Herdr and herdr-core.** Chat types a line the way a keyboard does. It refuses only a password
  prompt it recognises, a line break, or a command the keys route would not take, and shows the pane's
  last 200 lines, read every second (`pwa/src/components/shell-chat-simple.tsx:27-37`).
- Zellij and other tmux targets get no Terminal option (`pwa/src/utils/shell-chat.ts:183-186`).

The commands are kept in the browser tab's `sessionStorage`, per machine: up to 50 runs per pane, and the
last 64 K characters (UTF-16 units, not bytes) of each run's output (`pwa/src/utils/shell-chat.ts:212-219`,
`pwa/src/utils/shell-chat.ts:411`, `pwa/src/utils/shell-chat.ts:446-447`).

## States

The agent's status as the server reports it: `working`, `idle`, `blocked`, `done` or `unknown`
(`server/agent.go:48`). It decides how a message is handled:

| Status      | A message sent from Chat                                          |
| ----------- | ----------------------------------------------------------------- |
| idle / done | Typed into an empty input box, 204                                |
| working     | Goes into the agent's queue, 202; a slash command may be refused  |
| blocked     | Refused, `input_not_ready` ("the agent is waiting for an answer") |
| unknown     | Refused, `input_not_ready`                                        |

Sources: `server/agent_input.go:1181-1189`, `server/agent_input.go:800-858`, `server/agent_input.go:685-692`.
OpenCode is not in this table: its messages go to its service before this check
(`server/agent_input.go:797-799`).

## Permissions

| Role             | May                                                                | May not                                                                                                                          |
| ---------------- | ------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------- |
| Full device      | Read, send, stop, answer dialogs, start agents, run shell commands | –                                                                                                                                |
| View-only device | Read words and pasted images; see dialogs without buttons          | Send, stop, start, run commands; see tool calls or notes (`server/agent.go:719-746`, `pwa/src/components/chat-view.tsx:779-790`) |
| Local CLI        | Read and send through `termote agents`                             | Send a `!` shell escape (`server/agent_input.go:592-595`)                                                                        |

Every state-changing route also passes the server-wide same-site write guard (`server/serve.go:824`). The
transcript read refuses a cross-site page (`server/agent.go:655-658`). The full rule list is in
`docs/security-invariants/agent-chat.md`.

## Validation and messages

Each refusal is a coded error. The PWA shows its own text per code. Codes: `text_too_long`,
`invalid_request`, `session_changed`, `input_not_ready`, `input_has_draft`, `paste_not_confirmed`,
`delivered_not_submitted`, `partial_paste`, `input_busy`, `target_changed`, `shell_refused`, `view_only`,
`uploads_unavailable`, and `agent_unavailable` for OpenCode (`server/agent_input.go:182-193`,
`server/agent_input.go:831-1019`, `server/agent_input.go:1564`, `server/agent_input.go:1356`,
`server/agent_input.go:752`, `server/auth_role.go:85`, `server/agent_opencode_input.go:54`).

## Data touched

The server keeps no conversation data. It writes a start's prompt to a file of its own
(`server/agent_start_prompt.go:15-20`) and an audit line, with a hash and size but never the text, for each
message sent from the CLI or a notification (`server/agent_input.go:671-683`). It reads the agents' own files (Claude Code's
`projects/*/<id>.jsonl`, Codex rollouts) or OpenCode's service, as above. On the device, Chat drafts are kept
per pane in `sessionStorage` (`pwa/src/utils/chat-draft.ts`), and so are shell runs
(`pwa/src/utils/shell-chat.ts:212-216`). The settings are stored with the device's other settings
in localStorage `termote-settings` (`pwa/src/hooks/use-settings.ts:83`,
`pwa/src/hooks/use-settings.ts:574`, `pwa/src/hooks/use-settings.ts:603`).

## Known limits

- Only Claude Code, Codex and OpenCode have a Chat view (`pwa/src/chat-agents.ts:5`).
- A host where Termote cannot walk processes offers no Chat on tmux, Zellij or herdr-core
  (`server/agent_proc_other.go:11`).
- Starting an agent from Chat is not offered on psmux (`server/mux_tmux.go:328`).
- The reply being written is read for Claude Code only, from the screen alone
  (`server/agent_claude_writing.go:11-15`).

## Open questions

1. The description of Settings → Chat → **Run commands from Chat** says it "Needs tmux, the default terminal
   backend: Chat offers no Terminal on another" (`pwa/src/i18n/messages/en/settings.ts:249-251`). The code
   offers a simple mode on Herdr and herdr-core (`pwa/src/utils/shell-chat.ts:194`), and the user guide
   describes that mode (`website/src/content/docs/usage/agent-chat.mdx:661-677`). Which is intended? Who
   answers: Lam Ngoc Khuong.
2. The user guide's Requirements list only tmux, psmux and Herdr for the Chat view
   (`website/src/content/docs/usage/agent-chat.mdx:23-30`). Zellij and herdr-core also report that they can
   read a pane's agent (`server/mux_zellij.go:153`, `server/mux_hc_ops.go:58`). Should the guide list them?
   Who answers: Lam Ngoc Khuong.
3. The user guide says "Container mode is not supported" (`website/src/content/docs/usage/agent-chat.mdx:761`).
   Nothing in the Chat code refuses a container; the container image simply ships no Claude Code. Is this
   a product rule, or only a note that the agent is missing? Who answers: Lam Ngoc Khuong.
4. A code comment places **Running work in the composer** under Settings → Appearance
   (`pwa/src/components/chat-running.tsx:25`). The settings screen shows it in the Chat group
   (`pwa/src/components/settings-modal.tsx:1679`, `pwa/src/components/settings-modal.tsx:1744`). The comment in
   `pwa/src/utils/new-tab-view.ts:1-2` likewise says Appearance, while **New tabs open on** is in Sidebar &
   tabs. Should both comments be corrected? Who answers: Lam Ngoc Khuong.
