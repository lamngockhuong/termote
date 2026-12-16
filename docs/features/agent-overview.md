---
title: "Agent overview"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Agent overview

The agent overview is one screen that shows every pane running a coding agent, in every session. It
is for a user who runs several agents at once and needs to see which one waits on them, which is
still working and which has finished. From it the user answers the dialogs agents are waiting on, one
at a time, sends one message to several agents, stops a working agent, and reads each agent's recent
history, its subagents and a log of every status change.

## Where it is reached

| Entry point                                                                       | Who                                                                              | Note                                                                                                                                                                                                       |
| --------------------------------------------------------------------------------- | -------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `#/overview` in the address                                                       | Any signed-in device                                                             | A deep link the PWA recognises (`pwa/src/utils/deep-link.ts:147`, `pwa/src/utils/deep-link.ts:157`); see [deep-links](deep-links.md)                                                                       |
| The overview button in the sidebar, or the Overview entry of the mobile view menu | Any signed-in device                                                             | `pwa/src/components/overview-button.tsx:37`, `pwa/src/components/session-sidebar.tsx:1451`; the menu entry `pwa/src/components/overview-button.tsx:85`                                                     |
| `GET /api/mux/overview`                                                           | The PWA: the overview, the sidebar's plan-limits chip and the header status menu | `server/agent.go:623`, `server/agent_overview.go:134`; readers `pwa/src/components/overview-screen.tsx:144`, `pwa/src/components/plan-limits-chip.tsx:104`, `pwa/src/components/header-status-menu.tsx:54` |
| `GET /api/mux/overview?pane=<id>`                                                 | The header's usage chip for one pane                                             | `server/agent_overview.go:150`                                                                                                                                                                             |
| `GET /api/mux/activity`                                                           | The activity log and the History strip                                           | `server/mux.go:777`                                                                                                                                                                                        |
| `termote agents list`                                                             | An orchestrator agent                                                            | Reads the same overview route (`server/cli_agents.go:523`); see [orchestrator-agents-cli](orchestrator-agents-cli.md)                                                                                      |

The overview has two tabs, **Agents** and **Plan**. This document covers Agents. The Plan tab is the
job ledger ([orchestrator-jobs](orchestrator-jobs.md)) and the orchestrators' questions
([orchestrator-asks](orchestrator-asks.md)). Without a job ledger there is no Plan and no tabs
(`pwa/src/components/overview-screen.tsx:166`). The tab looked at last is kept on the device, in
`localStorage` under `termote-overview-tab` (`pwa/src/components/overview-tabs.tsx:28`,
`pwa/src/components/overview-tabs.tsx:40`).

## Behaviour

### Which agents get a card

- Every pane the PWA's session snapshot shows running an agent gets a card
  (`pwa/src/utils/agent-cards.ts:18-29`, `pwa/src/components/overview-screen.tsx:245`). Agents, events
  and jobs of workspaces hidden on this browser are left out
  (`pwa/src/components/overview-screen.tsx:71-73`, `pwa/src/components/overview-screen.tsx:135-142`).
- The server summarizes (last text, context, changes) at most 64 of those panes, in snapshot order,
  taken from the activity tracker's last snapshot; a card past that has no summary
  (`server/agent_overview.go:26-27`, `server/agent_overview.go:223`). The server never reads the panes
  itself. The tracker only learns of panes through snapshot reads that already run, so with
  no page open, no push subscription and no agent followed, nothing is recorded
  (`server/agent_activity.go:11`).
- With tmux and psmux only the active pane of each window is tracked, and the overview says so
  (`pwa/src/components/overview-screen.tsx:82`, `pwa/src/components/overview-screen.tsx:806`).
- One read is shared by every client for 2 seconds (`server/agent_overview.go:25`). Transcripts are
  read 4 at a time (`server/agent_overview.go:29`). A pane not read within 3 seconds answers
  `unavailable: ["transcript"]`, and the card shows that part as pending (`server/agent_overview.go:41`).
- The PWA polls at the session list's refresh period from Settings (5 seconds by default) while the
  overview shows, and every 1 second while plan limits are shown and an account is still loading
  (`pwa/src/hooks/use-agent-overview.ts:12-18`, `pwa/src/hooks/use-agent-overview.ts:59-61`,
  `pwa/src/hooks/use-agent-overview.ts:142`). A hidden
  page reads nothing (`pwa/src/hooks/use-agent-overview.ts:66`).

### What a card shows

- The last assistant message, cut to 280 characters (`server/agent_overview.go:31`), the time of the
  last row, and how full the context is (`server/agent_overview.go:45`). Token totals and cost per
  session belong to [tokens-and-cost](tokens-and-cost.md). Account limits belong to
  [plan-limits](plan-limits.md).
- The branch and the number of changed files of the pane's directory. These come from a background
  cache that runs one git status at a time and reads a directory again after 30 seconds
  (`server/agent_overview.go:20`, `server/agent_overview.go:33`). A view-only client never sees the
  changes of a directory hidden from it (`server/agent_overview.go:183`).
- How long the agent has been in its status. The age is prefixed `≥` when the server first saw the
  agent already in that status, not a change, and at least a minute has passed
  (`pwa/src/components/agent-card.tsx:91`, `pwa/src/components/agent-card.tsx:104`,
  `server/agent_activity.go:57`).
- The job the agent works on, when an orchestrator gave it one (`pwa/src/components/overview-screen.tsx:287`).

### Order, sections, filter and search

- Cards are ordered by status: blocked, then working, done and idle. A blocked agent that has waited
  longest comes first. In every other status, the agent that entered it most recently comes first.
  Within a status, a card without a time goes last (`pwa/src/utils/overview-order.ts:14-34`).
- Each section after the blocked one gets a heading row before its first card. The blocked cards sit
  under the dialogs (`pwa/src/components/overview-screen.tsx:272`).
- The filter (All, Needs you, Working) belongs to the overview alone, not the sidebar
  (`pwa/src/components/overview-screen.tsx:113`, `pwa/src/components/overview-screen.tsx:212`).
- The search box filters only the cards, never the queue or the activity log
  (`pwa/src/components/overview-screen.tsx:213`, `pwa/src/components/overview-screen.tsx:252`).

### Needs you: the dialog queue

- Dialogs waiting on the user are shown at the top one at a time, whatever the filter or the search
  hides (`pwa/src/components/overview-screen.tsx:651`).
- The dialog on top is pinned. An agent that becomes blocked later goes to the end, never in front of
  it (`pwa/src/utils/needs-me-queue.ts:1`).
- After an answer, the card stays marked as answered until the user presses **Next**. Nothing moves
  on by itself, so a second tap cannot land on another agent's dialog (`pwa/src/utils/needs-me-queue.ts:3`,
  `pwa/src/utils/needs-me-queue.ts:121`). **Next** is disabled for 400 ms after the answered mark
  shows (`pwa/src/components/needs-me-queue.tsx:24-26`).
- A skipped dialog stays out while it lasts. **Show again** puts the skipped ones back at the end
  (`pwa/src/utils/needs-me-queue.ts:5`, `pwa/src/utils/needs-me-queue.ts:152`).
- If a pane is still blocked 10 seconds after it was answered, it is waiting on a new dialog and comes
  back into the queue (`pwa/src/utils/needs-me-queue.ts:6`, `pwa/src/utils/needs-me-queue.ts:13`).
- A view-only device sees the dialogs with a read-only bar and no answer buttons
  (`pwa/src/components/needs-me-queue.tsx:277`).
- A Claude Code question relayed by its hook is answered here the same way. See
  [claude-code-questions](claude-code-questions.md).

### One message to several agents

- Only agents that take a message from Termote can be picked. Those are agents with a Chat composer
  on a server that has agent chat (`pwa/src/App.tsx:2426`, `pwa/src/components/overview-screen.tsx:354`).
  A view-only device can pick none (`pwa/src/components/overview-screen.tsx:354`).
- Each picked agent gets its own send. The bar shows each one's outcome. The text stays until every
  agent took it, and the agents that took it are unpicked, so sending again reaches only those that
  failed (`pwa/src/components/overview-dispatch.tsx:30`). A second press before the first one's state
  is drawn sends nothing (`pwa/src/components/overview-dispatch.tsx:44`).

### Stopping an agent

- A card shows **Stop** only when the device may stop the agent, the overview read the conversation's
  cursor, and the agent is working (or a stop is under way) (`pwa/src/components/agent-card.tsx:235-238`). The Stop names the signed cursor of the conversation the
  card sums up, so it never reaches another session (`server/agent_overview.go:103`).
- A Claude Code agent whose turn is done and only waits on background work has no Stop. Its card
  names what it waits for instead (`server/agent_overview.go:107`, `pwa/src/components/agent-card.tsx:233`).
- A refused Stop shows one toast for the whole overview (`pwa/src/components/overview-screen.tsx:454`).

### History and subagents

- **History** on a card draws the last hour as a strip of statuses. Before the first event the server
  kept for that pane, the strip is blank, not idle (`pwa/src/utils/timeline-segments.ts:3`,
  `pwa/src/utils/timeline-segments.ts:8`).
- For Claude Code and OpenCode the History also lists the session's subagents
  (`pwa/src/components/agent-card.tsx:214`). When the transcript cannot tell whether a subagent ended,
  one whose file has not changed for 10 minutes is taken as done (`server/agent_subagents.go:61`).
  A subagent's conversation opens only for Claude Code, and never on a view-only device
  (`pwa/src/components/overview-screen.tsx:751-757`).

### Activity log

- The server keeps the last 500 status changes since it started (`server/agent_activity.go:20`).
- The log lists them newest first and filters by the status changed to
  (`pwa/src/components/activity-log.tsx:81`, `pwa/src/components/activity-log.tsx:125`). Events of a
  workspace hidden on this browser are left out (`pwa/src/components/activity-log.tsx:109`).
- A row opens its pane under the pane's current id, found by key. A row whose pane has gone is plain
  text (`pwa/src/components/activity-log.tsx:81`).
- When the client's cursor is older than the oldest kept event, the server answers with `reset` and
  starts again from the oldest (`server/agent_activity.go:41`). A non-numeric `after` is refused with
  400 `invalid_after` (`server/mux.go:790`).

### Stuck agents

- A working agent that has written nothing for the chosen number of minutes gets a "may be stuck"
  line. The choices are 3, 5, 10, 15, 20, 30, 45 and 60 minutes, 10 by default. Writes by its running
  subagents count as activity (`pwa/src/utils/agent-stuck.ts:6`, `pwa/src/utils/agent-stuck.ts:18`).
  It is only a hint, never a notification (`pwa/src/utils/agent-stuck.ts:3`).

## States

An agent's status is one of blocked, working, done and idle (`pwa/src/utils/overview-order.ts:24`).
The overview does not change these statuses: they come from the agent tracker described in
[session-tabs](session-tabs.md) and [mux-backends](mux-backends.md). A status change moves the card
to its new section without redrawing it (`pwa/src/components/overview-screen.tsx:274`).

## Permissions

| Role               | May                                                                   | May not                                                                                                                                                                                                                                                      |
| ------------------ | --------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Full device        | Read every card, answer dialogs, pick and message agents, stop agents | Read another server's data without going through [machines](machines.md)                                                                                                                                                                                     |
| View-only device   | Read the cards, the queue and the activity log                        | Answer dialogs, pick agents, stop agents (`pwa/src/components/overview-screen.tsx:354`, `pwa/src/components/overview-screen.tsx:748`); see a hidden directory's changes or an account email (`server/agent_overview.go:171`, `server/agent_overview.go:183`) |
| Cross-site request | Nothing                                                               | `GET /api/mux/overview` and `/api/mux/activity` refuse it with 403 (`server/agent_overview.go:140`, `server/mux.go:781`)                                                                                                                                     |

The read guard itself lets every signed-in role read the overview (`server/auth_role.go:106`).

## Validation and messages

- `GET` only (`server/agent_overview.go:135`, `server/mux.go:778`).
- `after` on the activity route must be a non-negative integer: `invalid_after` (`server/mux.go:790`).
- A refused Stop shows `tasks.card.notStopped` (`pwa/src/components/agent-card.tsx:252`). A stuck card
  shows `tasks.card.stuck` (`pwa/src/components/agent-card.tsx:345`).

## Data touched

No database. The overview reads, without writing:

- the activity tracker's in-memory snapshot and its 500-event ring (`server/agent_activity.go:20`);
- each agent's transcript tail and session files (`server/agent_overview.go:394`);
- a background git status of each pane's directory, kept 5 minutes after it was last asked for
  (`server/agent_overview.go:35`).

The browser keeps the last tab in `localStorage` (`pwa/src/components/overview-tabs.tsx:28`).

## Known limits

- At most 64 agent panes get the server's summary; later ones get a card without it
  (`server/agent_overview.go:27`, `server/agent_overview.go:223`).
- Times start when the server first sees an agent. They are recorded only while something reads
  snapshots (`server/agent_activity.go:11`).
- tmux and psmux show only the active pane of each window (`pwa/src/components/overview-screen.tsx:82`).

## Open questions

- Lam Ngoc Khuong: `website/src/content/docs/usage/overview.mdx` gives `≥ 5 min ago` as the example of
  a first-seen age. The code adds `≥` from one minute (`pwa/src/components/agent-card.tsx:104`). Is the
  doc's example meant only as an illustration?
- Lam Ngoc Khuong: is the 64-pane summary cap (`server/agent_overview.go:27`) a product limit the user
  should be told about? Today no doc mentions it.
