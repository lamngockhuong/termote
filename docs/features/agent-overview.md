---
title: "Agent overview"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-23
---

# Agent overview

The agent overview is one screen that shows every pane running a coding agent, in every session. It
is for a user who runs several agents at once and needs to see which one waits on them, which is
still working and which has finished. From it the user answers the dialogs agents are waiting on, one
at a time, sends one message to several agents, stops a working agent, and reads each agent's recent
history, its subagents and a log of every status change.

## Where it is reached

| Entry point                                                                       | Who                                                                              | Note                                                                                                                                                                                                                                                           |
| --------------------------------------------------------------------------------- | -------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `#/overview` in the address                                                       | Any signed-in device                                                             | A deep link the PWA recognises (`pwa/src/utils/deep-link.ts#OVERVIEW_HASH`, `#parseScreenLink`); see [deep-links](deep-links.md)                                                                                                                               |
| The overview button in the sidebar, or the Overview entry of the mobile view menu | Any signed-in device                                                             | `pwa/src/components/overview-button.tsx#OverviewButton`, `pwa/src/components/session-sidebar.tsx#overviewButton`; the menu entry `pwa/src/components/overview-button.tsx#OverviewMenuLabel`                                                                    |
| `GET /api/mux/overview`                                                           | The PWA: the overview, the sidebar's plan-limits chip and the header status menu | `server/agent.go#registerAgentRoutes`, `server/agent_overview.go#agentAPI.handleOverview`; readers `pwa/src/components/overview-screen.tsx#overview`, `pwa/src/components/plan-limits-chip.tsx#accounts`, `pwa/src/components/header-status-menu.tsx#accounts` |
| `GET /api/mux/overview?pane=<id>`                                                 | The header's usage chip for one pane                                             | `server/agent_overview.go#agentAPI.handleOverview`                                                                                                                                                                                                             |
| `GET /api/mux/activity`                                                           | The activity log and the History strip                                           | `server/mux.go#registerMuxRoutes`                                                                                                                                                                                                                              |
| `termote agents list`                                                             | An orchestrator agent                                                            | Reads the same overview route (`server/cli_agents.go#cli.agentsList`); see [orchestrator-agents-cli](orchestrator-agents-cli.md)                                                                                                                               |

The overview has two tabs, **Agents** and **Plan**. This document covers Agents. The Plan tab is the
job ledger ([orchestrator-jobs](orchestrator-jobs.md)) and the orchestrators' questions
([orchestrator-asks](orchestrator-asks.md)). Without a job ledger there is no Plan and no tabs
(`pwa/src/components/overview-screen.tsx#jobs`). The tab looked at last is kept on the device, in
`localStorage` under `termote-overview-tab` (`pwa/src/components/overview-tabs.tsx#TAB_KEY`,
`#writeOverviewTab`).

## Behaviour

### Which agents get a card

- Every pane the PWA's session snapshot shows running an agent gets a card
  (`pwa/src/utils/agent-cards.ts#agentCards`, `pwa/src/components/overview-screen.tsx#cards`).
  Agents, events and jobs of workspaces hidden on this browser are left out
  (`pwa/src/components/overview-screen.tsx#Props.hiddenGroupIds`, `#sessions`, `#groups`).
- The server summarizes (last text, context, changes) at most 64 of those panes, in snapshot order,
  taken from the activity tracker's last snapshot; a card past that has no summary
  (`server/agent_overview.go#overviewMaxPanes`, `#agentAPI.readOverview`). The server never reads
  the panes itself. The tracker only learns of panes through snapshot reads that already run, so
  with no page open, no push subscription and no agent followed, nothing is recorded
  (`server/agent_activity.go`).
- With tmux and psmux only the active pane of each window is tracked, and the overview says so
  (`pwa/src/components/overview-screen.tsx#Props.activePaneOnly`, `#OverviewScreen`).
- One read is shared by every client for 2 seconds (`server/agent_overview.go#overviewTTL`).
  Transcripts are read 4 at a time (`server/agent_overview.go#overviewParallel`). A pane not read
  within 3 seconds answers `unavailable: ["transcript"]`, and the card shows that part as pending
  (`server/agent_overview.go#overviewBudget`).
- On Herdr one pass reads every pane's session with one `agent.list`, made during that pass, not one
  `pane.get` per pane (`server/agent.go#agentAPI.sharedSessions`,
  `server/mux_herdr.go#herdrMux.ListAgentSessions`). A pane the list lacks, every pane when the list
  fails, and a pane reached more than 500 ms after the list was asked for are read on their own
  (`server/agent.go#agentCacheTTL`). A session changed by `/clear` or a resume shows on the next pass.
- The PWA polls at the session list's refresh period from Settings (5 seconds by default) while the
  overview shows, and every 1 second while plan limits are shown and an account is still loading
  (`pwa/src/hooks/use-agent-overview.ts#OVERVIEW_POLL`, `#OVERVIEW_LOADING_POLL`, `#period`,
  `#schedule`, `#useAgentOverview`). A hidden page reads nothing
  (`pwa/src/hooks/use-agent-overview.ts#read`).
- While the overview is closed, the plan limits chip polls at the same period with `?only=accounts`,
  which answers `accounts` and `accountsLoading` with `panes: []`
  (`pwa/src/hooks/use-agent-overview.ts#useOverviewAccounts`,
  `server/agent_overview_accounts.go#agentAPI.overviewAccounts`). Opening the overview reads
  everything at once, and the chip shares those reads until it closes
  (`pwa/src/hooks/use-agent-overview.ts#subscribePanes`). The cards last read are kept meanwhile, also
  when an older server ignores the parameter and sends every pane
  (`pwa/src/hooks/use-agent-overview.ts#read`). How often the server then reads the panes is in
  [plan-limits](plan-limits.md).

### What a card shows

- The last assistant message, cut to 280 characters (`server/agent_overview.go#overviewTextMax`),
  the time of the last row, and how full the context is (`server/agent_overview.go#overviewUsage`).
  Token totals and cost per session belong to [tokens-and-cost](tokens-and-cost.md). Account limits
  belong to [plan-limits](plan-limits.md).
- The branch and the number of changed files of the pane's directory. These come from a background
  cache that runs one git status at a time and reads a directory again after 30 seconds
  (`server/agent_overview.go#overviewChangesTTL`). A view-only client never sees the changes of a
  directory hidden from it (`server/agent_overview.go#agentAPI.handleOverview`).
- How long the agent has been in its status. The age is prefixed `≥` when the server first saw the
  agent already in that status, not a change, and at least a minute has passed
  (`pwa/src/components/agent-card.tsx#statusAge`,
  `server/agent_activity.go#activityState.firstSeen`).
- What a blocked agent waits for: the kind of dialog, then the tool and its command or file
  ("Needs approval: Bash git push"), the question, or the folder to trust
  (`server/agent_waiting.go#waitingOf`, `pwa/src/components/agent-card.tsx#WaitingFor`). It is read as
  the dialog's own card is, only for a pane the snapshot shows blocked, cut to 200 characters
  (`server/agent_waiting.go#waitingTextMax`). The command or file is left out when the dialog may not
  show the whole of it. A screen slow to read never holds up the transcripts
  (`server/agent_overview.go#agentAPI.readOverview`). When no dialog can be read in time, the card shows the kind the agent reported, if any
  (`pwa/src/components/agent-report.tsx#AgentReport`).
- The job the agent works on, when an orchestrator gave it one
  (`pwa/src/components/overview-screen.tsx#jobByPane`).

### Order, sections, filter and search

- Cards are ordered by status: blocked, then working, done and idle. A blocked agent that has waited
  longest comes first. In every other status, the agent that entered it most recently comes first.
  Within a status, a card without a time goes last (`pwa/src/utils/overview-order.ts#withinStatus`,
  `#overviewOrder`).
- Each section after the blocked one gets a heading row before its first card. The blocked cards sit
  under the dialogs (`pwa/src/components/overview-screen.tsx#rows`).
- The filter (All, Needs you, Working) belongs to the overview alone, not the sidebar
  (`pwa/src/components/overview-screen.tsx#OverviewScreen`, `#filter`).
- The search box filters only the cards, never the queue or the activity log
  (`pwa/src/components/overview-screen.tsx#searchOpen`, `#shown`).

### Needs you: the dialog queue

- Dialogs waiting on the user are shown at the top one at a time, whatever the filter or the search
  hides (`pwa/src/components/overview-screen.tsx#OverviewScreen`).
- The dialog on top is pinned. An agent that becomes blocked later goes to the end, never in front
  of it (`pwa/src/utils/needs-me-queue.ts`).
- After an answer, the card stays marked as answered until the user presses **Next**. Nothing moves
  on by itself, so a second tap cannot land on another agent's dialog
  (`pwa/src/utils/needs-me-queue.ts#markAnswered`). **Next** is disabled for 400 ms after the
  answered mark shows (`pwa/src/components/needs-me-queue.tsx#NEXT_DELAY`).
- A skipped dialog stays out while it lasts. **Show again** puts the skipped ones back at the end
  (`pwa/src/utils/needs-me-queue.ts#unskip`).
- If a pane is still blocked 10 seconds after it was answered, it is waiting on a new dialog and
  comes back into the queue (`pwa/src/utils/needs-me-queue.ts#ANSWER_GRACE`).
- A permission dialog the card may not show whole has the same warning as in
  [Chat](chat-view.md#a-permission-dialog-the-card-may-not-show-whole); its **Open terminal** goes to
  that agent's pane (`pwa/src/components/needs-me-queue.tsx#QueueDialog`).
- A view-only device sees the dialogs with a read-only bar and no answer buttons
  (`pwa/src/components/needs-me-queue.tsx#QueueDialog`).
- A Claude Code question relayed by its hook is answered here the same way. See
  [claude-code-questions](claude-code-questions.md).

### One message to several agents

- Only agents that take a message from Termote can be picked. Those are agents with a Chat composer
  on a server that has agent chat (`pwa/src/App.tsx#overviewCanAnswer`,
  `pwa/src/components/overview-screen.tsx#pickable`). A view-only device can pick none
  (`pwa/src/components/overview-screen.tsx#pickable`).
- Each picked agent gets its own send. The bar shows each one's outcome. The text stays until every
  agent took it, and the agents that took it are unpicked, so sending again reaches only those that
  failed (`pwa/src/components/overview-dispatch.tsx#OverviewDispatch`). A second press before the
  first one's state is drawn sends nothing (`pwa/src/components/overview-dispatch.tsx#busy`).

### Stopping an agent

- A card shows **Stop** only when the device may stop the agent, the overview read the
  conversation's cursor, and the agent is working (or a stop is under way)
  (`pwa/src/components/agent-card.tsx#stopShown`). The Stop names the signed cursor of the
  conversation the card sums up, so it never reaches another session
  (`server/agent_overview.go#overviewPane.Cursor`).
- A Claude Code agent whose turn is done and only waits on background work has no Stop. Its card
  names what it waits for instead (`server/agent_overview.go#overviewPane.Background`,
  `pwa/src/components/agent-card.tsx#background`).
- A refused Stop shows one toast for the whole overview
  (`pwa/src/components/overview-screen.tsx#stopError`).

### History and subagents

- **History** on a card draws the last hour as a strip of statuses. Before the first event the
  server kept for that pane, the strip is blank, not idle
  (`pwa/src/utils/timeline-segments.ts#TIMELINE_WINDOW`).
- For Claude Code and OpenCode the History also lists the session's subagents
  (`pwa/src/components/agent-card.tsx#hasSubagents`). When the transcript cannot tell whether a
  subagent ended, one whose file has not changed for 10 minutes is taken as done
  (`server/agent_subagents.go#subagentGuessIdle`). A subagent's conversation opens only for Claude
  Code, and never on a view-only device (`pwa/src/components/overview-screen.tsx#AgentCard`).

### Activity log

- The server keeps the last 500 status changes since it started
  (`server/agent_activity.go#activityRingLen`).
- The log lists them newest first and filters by the status changed to
  (`pwa/src/components/activity-log.tsx#ActivityLog`, `#rows`). Events of a workspace hidden on this
  browser are left out (`pwa/src/components/activity-log.tsx#listed`).
- A row opens its pane under the pane's current id, found by key. A row whose pane has gone is plain
  text (`pwa/src/components/activity-log.tsx#ActivityLog`).
- When the client's cursor is older than the oldest kept event, the server answers with `reset` and
  starts again from the oldest (`server/agent_activity.go#activityPage`). A non-numeric `after` is
  refused with 400 `invalid_after` (`server/mux.go#registerMuxRoutes`).

### Stuck agents

- A working agent that has written nothing for the chosen number of minutes gets a "may be stuck"
  line. The choices are 3, 5, 10, 15, 20, 30, 45 and 60 minutes, 10 by default. Writes by its
  running subagents count as activity (`pwa/src/utils/agent-stuck.ts#STUCK_MINUTES_OPTIONS`,
  `#stuckFor`). It is only a hint, never a notification (`pwa/src/utils/agent-stuck.ts`).

## States

An agent's status is one of blocked, working, done and idle
(`pwa/src/utils/overview-order.ts#overviewOrder`). The overview does not change these statuses: they
come from the agent tracker described in [session-tabs](session-tabs.md) and
[mux-backends](mux-backends.md). A status change moves the card to its new section without redrawing
it (`pwa/src/components/overview-screen.tsx#rows`).

## Permissions

| Role               | May                                                                   | May not                                                                                                                                                                                                                                                                |
| ------------------ | --------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full device        | Read every card, answer dialogs, pick and message agents, stop agents | Read another server's data without going through [machines](machines.md)                                                                                                                                                                                               |
| View-only device   | Read the cards, the queue and the activity log                        | Answer dialogs, pick agents, stop agents (`pwa/src/components/overview-screen.tsx#pickable`, `#AgentCard`); see a hidden directory's changes, an account email or the command, file or folder a dialog asks about (`server/agent_overview.go#agentAPI.handleOverview`) |
| Cross-site request | Nothing                                                               | `GET /api/mux/overview` and `/api/mux/activity` refuse it with 403 (`server/agent_overview.go#agentAPI.handleOverview`, `server/mux.go#registerMuxRoutes`)                                                                                                             |

The read guard itself lets every signed-in role read the overview
(`server/auth_role.go#requireAgentRead`).

## Validation and messages

- `GET` only (`server/agent_overview.go#agentAPI.handleOverview`,
  `server/mux.go#registerMuxRoutes`).
- `after` on the activity route must be a non-negative integer: `invalid_after`
  (`server/mux.go#registerMuxRoutes`).
- A refused Stop shows `tasks.card.notStopped` (`pwa/src/components/agent-card.tsx#stop`). A stuck
  card shows `tasks.card.stuck` (`pwa/src/components/agent-card.tsx#AgentCard`).

## Data touched

No database. The overview reads, without writing:

- the activity tracker's in-memory snapshot and its 500-event ring
  (`server/agent_activity.go#activityRingLen`);
- each agent's transcript tail and session files
  (`server/agent_overview.go#agentAPI.summarizePane`);
- a background git status of each pane's directory, kept 5 minutes after it was last asked for
  (`server/agent_overview.go#overviewChangesKeep`).

The browser keeps the last tab in `localStorage` (`pwa/src/components/overview-tabs.tsx#TAB_KEY`).

## Known limits

- At most 64 agent panes get the server's summary; later ones get a card without it
  (`server/agent_overview.go#overviewMaxPanes`, `#agentAPI.readOverview`).
- Times start when the server first sees an agent. They are recorded only while something reads
  snapshots (`server/agent_activity.go`).
- tmux and psmux show only the active pane of each window
  (`pwa/src/components/overview-screen.tsx#Props.activePaneOnly`).

## Open questions

- Lam Ngoc Khuong: `website/src/content/docs/usage/overview.mdx` gives `≥ 5 min ago` as the example
  of a first-seen age. The code adds `≥` from one minute
  (`pwa/src/components/agent-card.tsx#statusAge`). Is the doc's example meant only as an
  illustration?
- Lam Ngoc Khuong: is the 64-pane summary cap (`server/agent_overview.go#overviewMaxPanes`) a
  product limit the user should be told about? Today no doc mentions it.
