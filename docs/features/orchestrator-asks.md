---
title: "Orchestrator asks"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-18
---

# Orchestrator asks

An orchestrator agent (a coding agent in a pane that runs other agents through `termote agents`), or the
agent a job was given to, records each question it has for the user with `termote agents ask add`.
Termote keeps the question with an id (`Q3`) that never changes, so the list of what waits on the user
outlives a compacted conversation. The user answers a question in the PWA, from the overview's Plan tab
or from the orchestrator's own chat, or dismisses it. Termote records the answer first, then types it
into the asker's input box as a fixed English line, at once or once that agent is at rest, and the
asker closes the question. A review asks the user to approve files of a job's worktree, or to send
them back with a note. This spec covers the questions only; the job ledger they sit in
is [orchestrator-jobs](orchestrator-jobs.md), and the rest of the CLI is
[orchestrator-agents-cli](orchestrator-agents-cli.md).

## Where it is reached

| Entry point                                                            | Who                                           | Note                                                                                         |
| ---------------------------------------------------------------------- | --------------------------------------------- | -------------------------------------------------------------------------------------------- |
| `termote agents ask add / list / close`                                | The orchestrator agent, over the local socket | `server/cli_agents_ask.go#askAddUsage`, `#askListUsage`, `#askCloseUsage`                    |
| `termote agents ask add --job <id> --review <path>...`                 | The orchestrator or the job's agent           | `server/cli_agents_ask.go`, `server/ask_review_files.go` (`checkReviewFiles`)                |
| `GET /api/mux/asks/{id}/files/content\|raw?path=`                      | A full device, here or through Machines       | A review's files, read only, `server/ask_review_files.go` (`askFileRead`)                    |
| The deliverer, every 15 s                                              | The server                                    | Types the answers still on their way, `server/ask_deliver.go` (`runAskDeliverer`)            |
| `termote agents wait --mine`                                           | The orchestrator                              | Reports answers and dismissals from the PWA, `server/cli_agents_jobs.go#cli.waitJobs`        |
| Overview, Plan tab, "Waiting on you" section                           | A full or view-only device                    | `pwa/src/components/overview-jobs.tsx#OverviewAsks`; see [agent-overview](agent-overview.md) |
| The orchestrator's chat, above the message box                         | A full device                                 | `pwa/src/components/chat-asks.tsx#ChatAsks`; see [chat-view](chat-view.md)                   |
| Count on the overview button (sidebar; a dot on the phone's view menu) | Any device                                    | `pwa/src/components/overview-button.tsx#count`                                               |
| A machine's questions, through Machines                                | A browser signed in on the other Termote      | `server/ask_routes.go`; see [machines](machines.md)                                          |
| Removing a machine                                                     | Nobody                                        | Dismisses its open questions, `server/remote_jobs.go#jobStore.forgetMachines`                |

## Behaviour

### Adding a question

- When the command's own pane cannot be told for sure from its environment (psmux, or another pane's
  variables), `ask add`, `list` and `close` refuse and tell the agent to ask in the conversation
  instead (`server/cli_agents_ask.go#askNoSelf`, `#cli.askSelf`).
- The body names the orchestrator's pane; the server looks up the agent that runs there and records
  that pane's activity key and agent as the asker, never a value from the request
  (`server/ask_routes.go#agentAPI.askOrchestrator`, `#agentAPI.addAskRoute`).
- `--text` is required (`-` reads it from stdin); up to 6 `--choice` values may be given
  (`server/cli_agents_ask.go#cli.agentsAskAdd`, `server/ask_store.go#validAskText`,
  `#validAskChoices`).
- `--job <id>` ties the question to a job: it must be an unfinished job this same pane made or
  started, or one whose recorded agent is the agent running in this pane (`jobAgent.same`), checked
  under the ledger lock (`server/ask_store.go`, `addAsk`). `--job <machine>::<id>` names a job of
  one of this server's machines: the CLI checks that this pane made or started it there and that it
  is still unfinished on the machine (`server/cli_agents_ask.go#cli.askMachineJob`), and the server
  checks its own index again (`server/ask_store.go#jobStore.addAsk`).
- The new question gets the next id `Q<n>`, past every id the file already holds, so an id is never
  given twice (`server/ask_store.go#jobStore.addAsk`). `ask add` prints only the id, or the whole
  question with `--json` (`server/cli_agents_ask.go#cli.agentsAskAdd`). Each add is audited with the
  question id, pane and caller pid, never the text (`server/ask_routes.go#agentAPI.addAskRoute`).
- After a `/clear` or a resume in the same pane, every add, close and list that names the pane hands
  that pane's open questions to the agent now running there, but only an agent of the same kind
  (`server/ask_store.go`, `repinAsks`). Answers still on their way move only to an agent that carries
  on the same process or the same session, never into an unrelated conversation started in that pane
  since. `rebindJobAgent` moves a job and the questions its agent asked about it to a new agent in one
  write (`server/ask_store.go`, audit `job_agent_rebound`); nothing calls it yet.
- `--review <path>` (up to 20, with `--job` of this server and no `--choice`) asks the user to review
  files of the job's worktree. Each path must be a regular file inside the worktree, not in a git dir,
  not on the deny list and not a secret's name (`server/ask_review_files.go`, `reviewFileOK`), else
  `review_file_invalid`; a job without a worktree is `review_no_worktree`. The server sets the choices,
  `Approve` and `Request changes`, and the text defaults to "Review these files."
  (`server/ask_routes.go`, `addAskRoute`).

### Listing

- `ask list` shows this pane's open questions; `--all` adds answered and dismissed ones, with who
  answered (`server/cli_agents_ask.go#cli.agentsAskList`). With none it prints "No open questions."
  or "No questions." (`server/cli_agents_ask.go#cli.agentsAskList`).
- The PWA reads only open questions, and those answered from the PWA still on their way to the asker
  (`?state=open&delivery=1`); any other `state` value is refused (`server/ask_routes.go`,
  `listAsks`). The list also says whether this client may answer a review (`canReview`). It polls
  every 5 s while a page is shown, every 60 s from a server that keeps no questions
  (`pwa/src/hooks/use-jobs.ts#ASKS_MISSING_POLL`, `#askTimer`, `#askPeriod`). While the overview is open
  and refreshes at least that often, its own poll reads them instead; the other takes over when it has not
  for 10 s (`pwa/src/hooks/use-jobs.ts#readWithOverview`).
- For each open question a full client also learns whether the asking agent still runs in its pane
  (`running` or `gone`), the job's title, and the machine's label
  (`server/ask_routes.go#agentAPI.askViewIn`).

### Answering in the PWA

- When questions wait, the overview opens on the Plan tab unless the address or a card asked for
  another tab (`pwa/src/components/overview-screen.tsx#tab`).
- A card shows the id, the pane that asked (a link to open it while it runs), its age, its job, a
  button per choice and a text box (`pwa/src/components/overview-asks.tsx#AskCard`). What the agent
  wrote is shown as plain text with unsafe characters marked
  (`pwa/src/components/overview-asks.tsx#OverviewAsks`).
- An answer carries exactly one of a choice number or text; a review's carries a choice and an optional
  note (`server/ask_routes.go`, `handleAskAnswer`). A choice's label is taken from the stored question,
  never from the client.
- Termote records the answer first (`delivery: pending`), then types it into the asker's input box after
  checking under the pane's lock that the same agent still runs there (`server/ask_deliver.go`,
  `typeAskDelivery`). The line names the question and where the answer came from: `Qn answered in the PWA:
  <text>`, `Qn answered in the PWA (choice k): <label>`; `over the CLI` instead of `in the PWA` when a
  command answered (`server/ask_deliver.go`, `askDeliveryMessage`). A review's line never holds the answer:
  `Qn was answered in the PWA; run termote agents ask close Qn`, and `ask close` prints it from the ledger
  (`Qn was already answered (pwa): approved` or `... changes requested: <note>`), so a line another process
  types into the box cannot pass for an approval (`reviewVerdict`).
- A review approves the files as they were asked: `ask add --review` keeps the SHA-256 of each, and an answer
  is refused with `409 review_files_changed` and the changed files when one changed, went or cannot be read
  since (`server/ask_review_files.go`, `changedReviewFiles`). The card names them and reads the open file
  again (`pwa/src/components/overview-asks.tsx`). The refusal reaches only the browser: the user
  dismisses the card, which `wait --mine` reports to the agent, and tells it to ask again about the new
  version.
- When the box holds a draft, the agent shows a dialog or is gone, the answer stays recorded and the card
  says it is kept (`pwa/src/components/overview-asks.tsx`); the deliverer types it once the agent is at
  rest, backing off 1, 2, 4 and 8 minutes after a failure and giving up after 5
  (`server/ask_deliver.go`, `deliverDue`). Until then the Plan lists it under the questions as on its
  way, or as not delivered.
- An answer may reach the agent more than once (a server stopped mid-send types it again); the skill
  and the agent guide tell the agent to handle each `Qn` once.
- In the chat, only questions whose agent still runs in this pane show, the oldest first with the
  others folded, and none while the agent has its own dialog open
  (`pwa/src/components/chat-asks.tsx#ChatAsks`). The Plan still lists them.

### Dismissing

- Dismiss asks for a confirmation on the card itself (`pwa/src/components/overview-asks.tsx`). It works
  whether the agent runs or not; it is recorded, then typed in as an answer is: `Qn dismissed in the PWA:
  the user chose not to answer it; do not ask it again` (`server/ask_routes.go`, `handleAskDismiss`).
- The next `wait --mine` prints the same line, once (`server/cli_agents_ask.go`).

### Reviews

- A review card lists its files; each opens below the list read only, Markdown rendered, an image as
  itself, other text as it is (`pwa/src/components/review-ask-files.tsx`). The server reads each file
  again at each opening, only the paths the question holds.
- Approve, or Request changes with a note, answers it. Only a browser signed in to Termote answers or
  dismisses a review; elsewhere (a server without sign-in, Basic auth, a command) the card says so and the
  server refuses with `review_ask_user_only` (`server/ask_routes.go`). The agent cannot close an open
  review with `ask close` either.
- Another Termote's browser reads a machine's review files and answers it through Machines; that
  machine checks each file itself. When its Termote is too old to send them, the card says to update it
  (`pwa/src/components/review-ask-files.tsx`).

### The orchestrator closing a question

- `ask close Qn [--answer ...]` records that the user answered somewhere else
  (`server/ask_store.go`, `closeAsk`); an open review is refused (`review_ask_user_only`). Closing
  one already answered or dismissed is not an error: the command prints the answer it has and exits
  0 (`server/cli_agents_ask.go#cli.agentsAskClose`).
- While an answer from the PWA is being typed, a close is refused as busy; the command retries 10
  times, 500 ms apart (`server/cli_agents_ask.go#askBusyTries`, `#askBusyEvery`,
  `#cli.agentsAskClose`).
- `wait --mine` ends on an answer or a dismissal from the PWA, prints
  `Qn answered in the PWA: <answer>`, and marks it reported so the next wait does not print it again
  (`server/cli_agents_ask.go#cli.reportAskReplies`). A wait that ends without one names the
  questions still open as `open: Q1 Q2` (`server/cli_agents_ask.go#cli.openAsksLine`).

### Two people at once

- One answer, dismissal or close of a question at a time: a second one meanwhile is `ask_busy`
  (`server/ask_routes.go#askReservations`, `#askReservations.take`, `#agentAPI.handleAskAnswer`).
- An answer or a dismissal carries the question's `updated` time; a question changed since is
  `ask_conflict`, one already closed is `ask_closed`, both with the question as it is now
  (`server/ask_store.go#jobStore.changeAsk`, `#askClosed`).

### Effect on jobs

- A job with an open question about it is not ready: `jobs --ready` leaves it out, the view says
  `blockedBy: open_ask` and lists `openAsks`, and `start --job` and the start route refuse it with
  `job_open_ask` (`server/job_deps.go`, `jobStartBlock`). The PWA marks it "Waits on you"
  (`pwa/src/components/job-card.tsx`, `JobAsksChip`).

- A finish of a job with an open question about it is refused with `finish_open_ask`
  (`server/job_finish.go#agentAPI.finishCheck`). The only exception is a finish that was waiting
  over `.env` files or other tabs and that the user confirms in the PWA
  (`server/job_finish_env.go#agentAPI.handleFinishEnv`); a refusal over an open question does not
  itself wait for a confirm (`server/job_finish.go#agentAPI.finishJob`). A machine's job is refused
  outright by this server's proxy while such a question is open
  (`server/machine_proxy.go#registerMachineProxy`). See [orchestrator-jobs](orchestrator-jobs.md).

## States

`open` moves to `answered` (from the PWA, or closed by the orchestrator) or to `dismissed` (from the
PWA, or by the server when the machine is removed) (`server/ask_store.go#askOpen`, `#askAnswered`,
`#askDismissed`, `server/remote_jobs.go#jobStore.forgetMachines`). An answer or dismissal from the
PWA is also unreported until `wait --mine` prints it (`server/ask_store.go`, `markAskReported`).
Neither closed state goes back to `open`. An answer or dismissal from a route is also `pending`
until typed in, then `delivered`, or `undeliverable` after 5 tries; a repin to a new agent makes it
`pending` again (`server/ask_store.go`, `finishDelivery`, `repinAsks`).

## Permissions

| Role                                          | May                                                                                       | May not                                                                                                                                                                                                                           |
| --------------------------------------------- | ----------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Orchestrator (CLI, local socket)              | Add, list, close, mark reported                                                           | Act on another pane's question (`server/ask_store.go#jobStore.changeAsk`). No CLI command answers or dismisses, but the routes do not refuse the local socket for a question that is not a review; its answer says `over the CLI` |
| The agent a job was given to (local socket)   | Add questions and reviews about that job                                                  | Ask about another job; answer, dismiss or close an open review (`review_ask_user_only`)                                                                                                                                           |
| Any process of the user over the local socket | The same as the orchestrator, naming its pane                                             | Not refused by process id (`server/ask_routes.go#agentAPI.addAskRoute`)                                                                                                                                                           |
| Full device in the PWA                        | Read every question, answer, dismiss; read a review's files                               | Add or close (`server/ask_routes.go#agentAPI.askSocketWrite`, 403 `socket_only`); answer a review without being signed in (`review_ask_user_only`)                                                                                |
| View-only device                              | See how many wait, their ids, job ids and created times (`server/ask_routes.go#askBrief`) | See text, choices, answers or who asked (`server/ask_routes.go#askBrief`, `#agentAPI.listAsks`)                                                                                                                                   |
| Another Termote, from a signed-in browser     | List, answer, dismiss its machine's questions, read a review's files                      | Answer or dismiss from its CLI (`server/ask_routes.go#askFromBrowser`, 403 `ask_browser_only`)                                                                                                                                    |

## Validation and messages

| Rule                                                                                                                                                  | Code                                       |
| ----------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------ |
| Text 1 to 500 characters, line breaks kept; control and bidi characters removed (`server/ask_store.go#validAskText`)                                  | `ask_invalid`                              |
| Up to 6 choices, each one line of 1 to 80 characters, no two the same (`server/ask_store.go#validAskChoices`)                                         | `ask_invalid`                              |
| Answer at most 2 KB, not empty (`server/ask_store.go#validAskAnswer`, `server/ask_routes.go#agentAPI.handleAskAnswer`)                                | `ask_invalid`                              |
| 20 open questions per orchestrator, 200 in the file; answered ones make room, oldest first (`server/ask_store.go#jobStore.addAsk`, `#oldestAnswered`) | `too_many_asks`                            |
| Body at most 8 KB (`server/ask_store.go#askBody`, `server/ask_routes.go#decodeAskBody`)                                                               | `too_large`                                |
| Id must match `Q<n>` (`server/ask_store.go#askIDRe`)                                                                                                  | `ask_not_found`                            |
| Asking agent no longer in its pane (`server/ask_routes.go#errAskBusy`, `#errAskNoAgent`, `#errAskBrowserOnly`)                                        | `ask_no_agent`                             |
| Answered or dismissed already / changed since read / send in flight                                                                                   | `ask_closed` / `ask_conflict` / `ask_busy` |
| A review: 1 to 20 regular files of the job's worktree, no secret, no git dir (`server/ask_review_files.go`)                                           | `review_file_invalid`                      |
| A review's job has no worktree                                                                                                                        | `review_no_worktree`                       |
| A review answered or dismissed by anything but a signed-in browser, or closed by the agent while open                                                 | `review_ask_user_only`                     |
| Starting a job with an open question about it                                                                                                         | `job_open_ask`                             |

## Data touched

- The job ledger file `jobs.json`, fields `asks` and `askSeq`, under the same lock as the jobs
  (`server/job_store.go#jobFile`); an ask's `kind`, `files`, `note`, `answeredVia`, `delivery`,
  `delivering`, `deliveryTries`, `deliveryNext` and `deliveryError`. The file `ask-delivery` beside
  it records when this ledger first recorded deliveries, so an answer an older Termote's rewrite
  stripped of `delivery` is typed in again (`server/ask_store.go`, `recoverDeliveries`).
- A full file never drops an answer still to deliver, nor one being typed.
- Pruning on every write: questions unchanged for 30 days go; once every job of an orchestrator is
  finished, its answered and dismissed questions go (except an unreported answer from the PWA) and
  its open questions about a job; an open question about no job, or about a machine's job, stays
  (`server/ask_store.go#pruneAsks`, `server/job_store.go#jobsDoneKeep`, `#jobStore.changeFile`).
- Audit lines `ask_added` (with `kind` and the number of `files` for a review), `ask_closed`,
  `ask_answered`, `ask_dismissed`, `ask_delivered`, `ask_undeliverable`, `job_agent_rebound`, never
  the text (`server/ask_routes.go#agentAPI.addAskRoute`, `#agentAPI.handleAskClose`,
  `#agentAPI.handleAskAnswer`, `#agentAPI.handleAskDismiss`).

## Known limits

- An agent of the same kind that later runs at a reused pane address takes over the open questions
  (`server/ask_store.go#jobStore.changeAsk`).
- Delivery is at least once: a server that stops between the paste and its record types the answer
  again; the agent is told to ignore a repeat of the same `Qn`.
- Questions are not refused by caller process: any program of the user can name the orchestrator's
  pane, which is why the card shows the pane that asked
  (`server/ask_routes.go#agentAPI.addAskRoute`).
- The CLI's `ask list` reads only this server's questions; a machine's part of `wait --mine` reports
  none (`server/cli_agents_jobs.go#cli.waitJobs`).

## Open questions

- An older Termote that writes `jobs.json` drops `asks` and `askSeq`, so ids restart at Q1 after a
  downgrade (`server/job_store.go#jobFile`); the user doc says ids "stay the same after ... the
  server restarts" (`website/src/content/docs/usage/orchestrator.mdx#questions-waiting-on-you`)
  without that limit. Should it say so? Who answers: Lam Ngoc Khuong.
- A question dismissed because its machine was removed records `answeredBy: server`
  (`server/remote_jobs.go#jobStore.forgetMachines`), which `wait --mine` never reports (it reports
  only `pwa`, `server/cli_agents_ask.go#cli.mineAsks`; `markAskReported` refuses any other,
  `server/ask_store.go#jobStore.markAskReported`). `ask list --all` labels it
  "dismissed by Termote" (`server/cli_agents_ask.go#cli.agentsAskList`), `ask close` prints "was
  dismissed by Termote: the user chose not to answer it"
  (`server/cli_agents_ask.go#cli.agentsAskClose`), and once its orchestrator's jobs are all finished
  it is pruned (`server/ask_store.go#pruneAsks`). Is the orchestrator meant to learn of it, and
  should `ask close` still say the user chose not to answer? Who answers: Lam Ngoc Khuong.
