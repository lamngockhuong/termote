---
title: "Orchestrator asks"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Orchestrator asks

An orchestrator agent (a coding agent in a pane that runs other agents through `termote agents`) records
each question it has for the user with `termote agents ask add`. Termote keeps the question with an id
(`Q3`) that never changes, so the list of what waits on the user outlives a compacted conversation. The
user answers a question in the PWA, from the overview's Plan tab or from the orchestrator's own chat, or
dismisses it. Termote types the answer into the orchestrator's input box as a fixed English line, and
the orchestrator closes the question. This spec covers the questions only; the job ledger they sit in
is [orchestrator-jobs](orchestrator-jobs.md), and the rest of the CLI is
[orchestrator-agents-cli](orchestrator-agents-cli.md).

## Where it is reached

| Entry point                                                            | Who                                           | Note                                                                                |
| ---------------------------------------------------------------------- | --------------------------------------------- | ----------------------------------------------------------------------------------- |
| `termote agents ask add / list / close`                                | The orchestrator agent, over the local socket | `server/cli_agents_ask.go:22-26`                                                    |
| `termote agents wait --mine`                                           | The orchestrator                              | Reports answers and dismissals from the PWA, `server/cli_agents_jobs.go:1262-1278`  |
| Overview, Plan tab, "Waiting on you" section                           | A full or view-only device                    | `pwa/src/components/overview-jobs.tsx:477`; see [agent-overview](agent-overview.md) |
| The orchestrator's chat, above the message box                         | A full device                                 | `pwa/src/components/chat-asks.tsx:25-32`; see [chat-view](chat-view.md)             |
| Count on the overview button (sidebar; a dot on the phone's view menu) | Any device                                    | `pwa/src/components/overview-button.tsx:47`                                         |
| A machine's questions, through Machines                                | A browser signed in on the other Termote      | `server/ask_routes.go:25-27`; see [machines](machines.md)                           |
| Removing a machine                                                     | Nobody                                        | Dismisses its open questions, `server/remote_jobs.go:136-142`                       |

## Behaviour

### Adding a question

- When the command's own pane cannot be told for sure from its environment (psmux, or another pane's
  variables), `ask add`, `list` and `close` refuse and tell the agent to ask in the conversation instead
  (`server/cli_agents_ask.go:36`, `server/cli_agents_ask.go:59-73`).
- The body names the orchestrator's pane; the server looks up the agent that runs there and records that
  pane's activity key and agent as the asker, never a value from the request
  (`server/ask_routes.go:161-170`, `server/ask_routes.go:191-196`).
- `--text` is required (`-` reads it from stdin); up to 6 `--choice` values may be given
  (`server/cli_agents_ask.go:75-96`, `server/ask_store.go:394-412`).
- `--job <id>` ties the question to a job: it must be an unfinished job this same pane made or started,
  checked under the ledger lock (`server/ask_store.go:209-212`). `--job <machine>::<id>` names a job of
  one of this server's machines: the CLI checks that this pane made or started it there and that it is
  still unfinished on the machine (`server/cli_agents_ask.go:130-155`), and the server checks its own
  index again (`server/ask_store.go:202-208`).
- The new question gets the next id `Q<n>`, past every id the file already holds, so an id is never given
  twice (`server/ask_store.go:226-232`). `ask add` prints only the id, or the whole question with
  `--json` (`server/cli_agents_ask.go:120-124`). Each add is audited with the question id, pane and
  caller pid, never the text (`server/ask_routes.go:201-203`).
- After a `/clear` or a resume in the same pane, every add, close and list that names the pane hands
  that pane's open questions to the agent now running there, but only an agent of the same kind
  (`server/ask_store.go:350-373`).

### Listing

- `ask list` shows this pane's open questions; `--all` adds answered and dismissed ones, with who answered
  (`server/cli_agents_ask.go:168-230`). With none it prints "No open questions." or "No questions."
  (`server/cli_agents_ask.go:197-203`).
- The PWA reads only open questions (`?state=open`); any other `state` value is refused
  (`server/ask_routes.go:213-222`). It polls every 5 s while a page is shown, every 60 s from a server that
  keeps no questions (`pwa/src/hooks/use-jobs.ts:267-274`).
- For each open question a full client also learns whether the asking agent still runs in its pane
  (`running` or `gone`), the job's title, and the machine's label (`server/ask_routes.go:258-276`).

### Answering in the PWA

- When questions wait, the overview opens on the Plan tab unless the address or a card asked for another
  tab (`pwa/src/components/overview-screen.tsx:175-186`).
- A card shows the id, the pane that asked (a link to open it while it runs), its age, its job, a button
  per choice and a text box (`pwa/src/components/overview-asks.tsx:318-460`). What the agent wrote is shown
  as plain text with unsafe characters marked (`pwa/src/components/overview-asks.tsx:64-69`).
- An answer carries exactly one of a choice number or text (`server/ask_routes.go:372-375`). A choice's
  label is taken from the stored question, never from the client (`server/ask_routes.go:394-400`).
- Termote types `Answer to Qn: <text>` or `Answer to Qn (choice k): <label>` into the orchestrator's input
  box (`server/ask_routes.go:339-346`), after checking under the pane's lock that the same agent still
  runs there (`server/ask_routes.go:490-528`). Only then is the answer recorded
  (`server/ask_routes.go:421-428`).
- When the box holds a draft or the agent shows a dialog, the send is refused and the question stays open
  (`server/ask_routes.go:348-351`, `server/ask_routes.go:521-525`). The card shows the server's message
  (`pwa/src/components/overview-asks.tsx:281-286`).
- When the asking agent is gone, the card says so and offers no answer box, only Dismiss
  (`pwa/src/components/overview-asks.tsx:419-420`); a forced answer is refused as `ask_no_agent`
  (`server/ask_routes.go:544-552`).
- In the chat, only questions whose agent still runs in this pane show, the oldest first with the others
  folded, and none while the agent has its own dialog open (`pwa/src/components/chat-asks.tsx:46-54`).
  The Plan still lists them.

### Dismissing

- Dismiss asks for a confirmation on the card itself (`pwa/src/components/overview-asks.tsx:375-415`). It
  works whether the agent runs or not and types nothing (`server/ask_routes.go:452-488`).
- The next `wait --mine` prints `Qn dismissed in the PWA: the user chose not to answer it; do not ask it
  again`, once (`server/cli_agents_ask.go:302-317`).

### The orchestrator closing a question

- `ask close Qn [--answer ...]` records that the user answered somewhere else
  (`server/ask_store.go:277-298`). Closing one already answered or dismissed is not an error: the command
  prints the answer it has and exits 0 (`server/cli_agents_ask.go:264-273`).
- While an answer from the PWA is being typed, a close is refused as busy; the command retries 10 times,
  500 ms apart (`server/cli_agents_ask.go:28-33`, `server/cli_agents_ask.go:248-259`).
- `wait --mine` ends on an answer or a dismissal from the PWA, prints `Qn answered in the PWA: <answer>`,
  and marks it reported so the next wait does not print it again (`server/cli_agents_ask.go:278-317`).
  A wait that ends without one names the questions still open as `open: Q1 Q2`
  (`server/cli_agents_ask.go:321-325`).

### Two people at once

- One answer, dismissal or close of a question at a time: a second one meanwhile is `ask_busy`
  (`server/ask_routes.go:35-58`, `server/ask_routes.go:376-381`).
- An answer or a dismissal carries the question's `updated` time; a question changed since is
  `ask_conflict`, one already closed is `ask_closed`, both with the question as it is now
  (`server/ask_store.go:300-329`).

### Effect on jobs

- A finish of a job with an open question about it is refused with `finish_open_ask`
  (`server/job_finish.go:406-408`). The only exception is a finish that was waiting over `.env` files or
  other tabs and that the user confirms in the PWA (`server/job_finish_env.go:363-364`); a refusal over
  an open question does not itself wait for a confirm (`server/job_finish.go:184-200`). A machine's job
  is refused outright by this server's proxy while such a question is open
  (`server/machine_proxy.go:250-256`). See [orchestrator-jobs](orchestrator-jobs.md).

## States

`open` moves to `answered` (from the PWA, or closed by the orchestrator) or to `dismissed` (from the PWA, or
by the server when the machine is removed) (`server/ask_store.go:28-32`, `server/remote_jobs.go:140`). An
answer or dismissal from the PWA is also unreported until `wait --mine` prints it
(`server/ask_store.go:331-348`). Neither closed state goes back to `open`.

## Permissions

| Role                                          | May                                                                                    | May not                                                                                                                                                                                                             |
| --------------------------------------------- | -------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Orchestrator (CLI, local socket)              | Add, list, close, mark reported                                                        | Act on another pane's question (`server/ask_store.go:257-263`). No CLI command answers or dismisses, but the routes do not refuse the local socket (`server/ask_routes.go:352-358`, `server/ask_routes.go:455-457`) |
| Any process of the user over the local socket | The same as the orchestrator, naming its pane                                          | Not refused by process id (`server/ask_routes.go:201-202`)                                                                                                                                                          |
| Full device in the PWA                        | Read every question, answer, dismiss                                                   | Add or close (`server/ask_routes.go:140-150`, 403 `socket_only`)                                                                                                                                                    |
| View-only device                              | See how many wait, their ids, job ids and created times (`server/ask_routes.go:80-85`) | See text, choices, answers or who asked (`server/ask_routes.go:78-85`, `server/ask_routes.go:230-238`)                                                                                                              |
| Another Termote, from a signed-in browser     | List, answer, dismiss its machine's questions                                          | Answer or dismiss from its CLI (`server/ask_routes.go:431-441`, 403 `ask_browser_only`)                                                                                                                             |

## Validation and messages

| Rule                                                                                                                       | Code                                       |
| -------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------ |
| Text 1 to 500 characters, line breaks kept; control and bidi characters removed (`server/ask_store.go:375-385`)            | `ask_invalid`                              |
| Up to 6 choices, each one line of 1 to 80 characters, no two the same (`server/ask_store.go:392-412`)                      | `ask_invalid`                              |
| Answer at most 2 KB, not empty (`server/ask_store.go:414-422`, `server/ask_routes.go:407-410`)                             | `ask_invalid`                              |
| 20 open questions per orchestrator, 200 in the file; answered ones make room, oldest first (`server/ask_store.go:190-225`) | `too_many_asks`                            |
| Body at most 8 KB (`server/ask_store.go:43-44`, `server/ask_routes.go:554-566`)                                            | `too_large`                                |
| Id must match `Q<n>` (`server/ask_store.go:47`)                                                                            | `ask_not_found`                            |
| Asking agent no longer in its pane (`server/ask_routes.go:29-33`)                                                          | `ask_no_agent`                             |
| Answered or dismissed already / changed since read / send in flight                                                        | `ask_closed` / `ask_conflict` / `ask_busy` |

## Data touched

- The job ledger file `jobs.json`, fields `asks` and `askSeq`, under the same lock as the jobs
  (`server/job_store.go:203-210`).
- Pruning on every write: questions unchanged for 30 days go; once every job of an orchestrator is
  finished, its answered and dismissed questions go (except an unreported answer from the PWA) and its open
  questions about a job; an open question about no job, or about a machine's job, stays
  (`server/ask_store.go:125-164`, `server/job_store.go:49`, `server/job_store.go:472-475`).
- Audit lines `ask_added`, `ask_closed`, `ask_answered`, `ask_dismissed`, never the text
  (`server/ask_routes.go:203`, `server/ask_routes.go:312`, `server/ask_routes.go:420`,
  `server/ask_routes.go:486`).

## Known limits

- An agent of the same kind that later runs at a reused pane address takes over the open questions
  (`server/ask_store.go:350-353`).
- An answer that is typed but fails to be recorded is answered `recorded: false`; the orchestrator closes
  the question itself from the message (`server/ask_routes.go:421-428`).
- Questions are not refused by caller process: any program of the user can name the orchestrator's pane,
  which is why the card shows the pane that asked (`server/ask_routes.go:201-202`).
- The CLI's `ask list` reads only this server's questions; a machine's part of `wait --mine` reports none
  (`server/cli_agents_jobs.go:1263-1270`).

## Open questions

- An older Termote that writes `jobs.json` drops `asks` and `askSeq`, so ids restart at Q1 after a
  downgrade (`server/job_store.go:203-205`); the user doc says ids "stay the same after ... the server
  restarts" (`website/src/content/docs/usage/orchestrator.mdx:241-242`) without that limit. Should it say
  so? Who answers: Lam Ngoc Khuong.
- A question dismissed because its machine was removed records `answeredBy: server`
  (`server/remote_jobs.go:140`), which `wait --mine` never reports (it reports only `pwa`,
  `server/cli_agents_ask.go:291`; `markAskReported` refuses any other, `server/ask_store.go:333-336`).
  Yet `ask list --all` labels it "dismissed in the PWA" (`server/cli_agents_ask.go:225-226`), `ask close`
  prints "was dismissed in the PWA: the user chose not to answer it" (`server/cli_agents_ask.go:265-268`),
  and once its orchestrator's jobs are all finished it is pruned (`server/ask_store.go:157-160`). Is the
  orchestrator meant to learn of it, and should those messages name the server? Who answers: Lam Ngoc Khuong.
