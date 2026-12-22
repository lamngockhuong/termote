---
title: "Tokens and cost"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Tokens and cost

Termote shows how many tokens Claude Code, Codex and OpenCode sessions used, and an estimated cost
in US dollars. It shows them for one session, for a folder's sessions today and over 7 days, and for
every session on the machine today. The point is to see what agent work costs without opening each
provider's console. The cost is an estimate. For Claude Code and Codex it comes from list prices
built into Termote. For OpenCode it is the cost OpenCode recorded itself. A subscription is not
billed by the token, so for most users the figure is only a guide (`server/agent_pricing.go`).

## Where it is reached

| Entry point                                   | Who        | Note                                                                                                                                  |
| --------------------------------------------- | ---------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| Overview header button                        | Any device | Today's tokens of every agent, opens a Today / 7 days panel (`pwa/src/components/overview-screen.tsx#OverviewUsageButton`)            |
| Session history sheet, totals strip           | Any device | The pane folder's sessions (`pwa/src/components/agent-history-sheet.tsx#UsageTotalsStrip`)                                            |
| An old session in the history                 | Any device | That session's line (`pwa/src/components/agent-history-sheet.tsx#SessionUsageLine`)                                                   |
| Overview agent card, "Session"                | Any device | The running session's line (`pwa/src/components/agent-card.tsx#SessionUsageLine`)                                                     |
| `GET /api/mux/panes/{id}/agent/usage`         | Any role   | One session, subagents apart (`server/agent_usage_routes.go#agentAPI.registerUsageRoutes`)                                            |
| `GET /api/mux/panes/{id}/agent/usage/summary` | Any role   | The pane root's sessions in 15-minute buckets (`server/agent_usage_routes.go#agentAPI.registerUsageRoutes`)                           |
| `GET /api/mux/usage`                          | Any role   | Every session of the server's user in 15-minute buckets (`server/agent_usage_routes.go#agentAPI.registerUsageRoutes`)                 |
| Background worker                             | Nobody     | Refreshes the overview cards' totals, one session at a time (`server/agent_overview_usage.go#overviewUsageTTL`, `#overviewUsageKeep`) |

Related: [session-history](session-history.md), [agent-overview](agent-overview.md),
[plan-limits](plan-limits.md) (plan limits and the header chip, not covered here),
[settings](settings.md), [machines](machines.md) (the machine route is passed on to an open machine,
`server/machine_proxy.go#machineRouteRe`).

## Behaviour

### What is returned

The routes return numbers, model ids and times only: no path, title or text
(`server/agent_usage_routes.go`). Tokens are split into input, cache read, cache write, output and
reasoning, plus a total (`server/agent_usage_routes.go#usageTokens`, `#usageTokensOf`). Input does
not count cached input, and output includes reasoning. Reasoning is shown on its own but is never
priced apart (`server/agent_usage.go#usageRecord`, `#tokenCounts.total`).

### Counting Claude Code tokens

- Only assistant rows with a `usage` block count. Rows of the `<synthetic>` model, rows with no
  model, and rows with an unreadable time are skipped (`server/agent_usage.go#stepClaudeUsage`).
- Claude Code repeats a message's usage on every row of that message, so rows are counted once per
  message id. The last row seen for an id replaces the earlier ones
  (`server/agent_usage.go#usageRecords.put`, `#stepClaudeUsage`).
- Cache writes are split into 5-minute and 1-hour writes where the file splits them, and otherwise
  count as 5-minute writes (`server/agent_usage.go#stepClaudeUsage`).

### Counting Codex tokens

- A `token_usage_record` counts once per response, and only for the rollout's own thread. Rows a
  subagent thread copied from its parent are left out (`server/agent_usage.go#stepCodexUsage`).
- Older rollouts have only cumulative `token_count` events. For those, each count is the difference
  from the previous total. A total that drops starts a new baseline, and a total that has not
  changed is skipped (`server/agent_usage.go#stepCodexUsage`).
- Codex counts cached input inside its input, so Termote subtracts it
  (`server/agent_usage.go#codexRecord`).

### Counting OpenCode tokens

- Tokens and cost come from the user's running OpenCode service only, never from its database file
  (`server/agent_usage_opencode.go`).
- One session's total is the service's own total, plus its child sessions down to depth 2 and at
  most 200 of them (`server/agent_usage_opencode.go#opencodeSessionUsage`).
- The summaries page through each session's assistant messages, at most 5000 per session, and skip
  the messages a fork copied (`server/agent_usage_opencode.go#opencodeUsageMaxMessages`,
  `#opencodeUsageRecord`).
- With no service running (or none answering its check), OpenCode adds nothing, no route fails, and
  the summary is not marked (`server/agent_usage_opencode.go#opencodeRootUsage`,
  `#opencodeMachineUsage`). A service that was reached and then failed a list or messages read marks
  the summary truncated (`server/agent_usage_opencode.go#opencodeSessionRecords`,
  `#opencodeMachineUsage`). The one-session route answers 404 instead
  (`server/agent_usage_opencode.go#opencodeSessionUsage`).

### One session, and its subagents' share

- A session's records and its subagents' records are kept apart. The total includes both, and the
  subagents' part is returned only when there is one (`server/agent_usage.go#usageTotals.main`,
  `server/agent_usage_routes.go#summaryOf`). The line shows it as "incl. subagents …"
  (`pwa/src/i18n/messages/en/tasks.ts#tasks.card.tokens`, `#tasks.card.sub`).
- The one-session total adds every file of the session as it is. It does not remove copies across
  files, so a forked session counts the messages it copied
  (`server/agent_usage_routes.go#agentAPI.sessionUsage`). The history line says so in its tooltip
  (`pwa/src/components/session-usage-line.tsx#SessionUsageLine`).
- An old session is read once, when it is opened, with no polling
  (`pwa/src/hooks/use-session-usage.ts#useSessionUsage`).

### Daily totals

- The summaries count records in 15-minute buckets per agent, keyed in UTC
  (`server/agent_usage.go#usageBucket`, `#usageTotals.add`). They cover the last 8 days, so that
  today and the 7 days before are covered in any time zone
  (`server/agent_usage_routes.go#usageDays`, `#usageAPI.usageSince`).
- In the summaries, a request is counted once even when a fork copied it into another file
  (`server/agent_usage_routes.go#usageDedup`, `#usageDedup.add`). Subagents are not split out
  (`server/agent_usage_routes.go#usageDedup.add`).
- The PWA folds the buckets into the device's local days, in the device's time zone. "7 days" is
  today and the 6 days before; older buckets are dropped (`pwa/src/utils/usage-cost.ts#dayOf`,
  `#foldBuckets`). The overview first corrects for the server's clock
  (`pwa/src/components/overview-usage-button.tsx#deviceNow`).
- The PWA reads a summary every 60 seconds while the page is visible, again when it becomes visible,
  and keeps the last one when a read fails (`pwa/src/hooks/use-usage-summary.ts#USAGE_POLL`,
  `#useUsageSummary`).
- **The machine summary** reads Claude Code's session files and their subagents' files, no deeper.
  It reads Codex rollouts in the newest 400 day folders, each file kept by its own modification time
  (`server/agent_usage_routes.go#agentAPI.machineClaudeUsage`, `#agentAPI.machineCodexUsage`).
- **The folder summary** takes the same sessions the history lists for the pane's root
  (`server/agent_usage_routes.go#agentAPI.handleRootUsage`).
- The machine summary reads each agent's newest 5000 files (OpenCode: sessions); the folder summary
  takes the history's list, capped at 2000 files per agent. Past either cap the summary is marked
  truncated (`server/agent_usage_routes.go#usageMaxFiles`, `#newestFiles`,
  `#agentAPI.machineClaudeUsage`, `#agentAPI.machineCodexUsage`, `#agentAPI.handleRootUsage`,
  `server/agent_history.go#historyMaxScan`).

### Where prices come from

- The price table is built into the binary. Nothing is fetched or configured
  (`server/agent_pricing.go#modelPrices`). Its sources are Anthropic's and OpenAI's public price
  pages (OpenAI's standard tier), read on the date in `pricesUpdated`, which is `2026-11-15` on this
  checkout. The date goes out in every reply (`server/agent_pricing.go#pricesUpdated`).
- The table lists Claude models from Opus 4 and Sonnet 4 to the 5.5 family, and the Fable and Mythos
  models, and OpenAI models from `gpt-5` to `gpt-6-astra` (`server/agent_pricing.go#modelPrices`).
- Anthropic cache writes cost 1.25 times input for 5 minutes and 2 times input for 1 hour. An OpenAI
  write price of 0 means the write is billed as input (`server/agent_pricing.go#claude`, `#openai`).
- **Matching a model id.** The id is lowercased, a `[1m]` suffix is removed, and a provider prefix
  before `claude-` is cut. An exact match wins; otherwise the longest prefix followed by a date or
  `@`/`:` (`server/agent_pricing.go#priceOf`, `#priceSuffixOK`). Another version or variant gets no
  price (`server/agent_pricing_test.go#TestPriceOf`).
- **Long context.** Haiku 5.5 when the whole input, cached input included, is above 100k tokens, and
  some OpenAI models above 272k, bill the whole request at the long price. Each record is priced at
  its own size (`server/agent_pricing.go#openaiLong`, `#modelPrices`, `#modelPrice`, `#costOf`,
  `server/agent_usage.go#usageTotals.add`).
- **Cost** = sum of each token kind × its price ÷ 1,000,000, rounded to a hundredth of a cent
  (`server/agent_pricing.go#costOf`, `server/agent_usage_routes.go#usd`).
- **A model with no price** shows its tokens only. Its tokens and its id are returned as unpriced,
  and a total has a cost only when at least one model in it is priced (`server/agent_pricing.go`,
  `server/agent_usage_routes.go#usagePartOf`, `#summaryOf`).
- **OpenCode's cost** is the cost OpenCode recorded, at the prices of the user's provider. Termote's
  table is not used. A recorded cost of 0 shows no cost and does not count as unpriced
  (`server/agent_usage.go#pricing`, `#usageTotals.add`,
  `pwa/src/chat-agents.ts#REPORTED_COST_AGENTS`, `#reportedCostAgent`).

### How numbers are shown

- **Tokens.** Under 1000 as is, then `k` with one decimal below 9950, then rounded `k`, then `M`
  with one decimal, in the device's locale (`pwa/src/utils/usage-cost.ts#formatTokenCount`).
- **Cost.** In USD with 2 decimals, as `~$1.23`. Under one cent it shows as `<$0.01`. A total that
  leaves out unpriced models ends in `+` (`pwa/src/utils/usage-cost.ts#formatCost`).
- Tokens with no priced model show "no price". The tooltip gives the price date and says a
  subscription is not billed by the token (`pwa/src/i18n/messages/en/tasks.ts#usage.noPrice`).
- **The overview button** shows today's tokens of all agents together, never a cost. It is hidden
  when no agent has tokens in the 7 days and there is no Codex account. Its panel shows Today and 7
  days per agent, with the cost over the tokens when there is a cost
  (`pwa/src/components/overview-usage-button.tsx#OverviewUsageButton`).
- **The history strip** shows nothing before its first read or with no agents, and says when the
  summary was truncated (`pwa/src/components/usage-totals-strip.tsx#UsageTotalsStrip`).
- **The subagent tree and the Chat view's working row** show other numbers. The tree shows the size
  of a subagent's last request (`server/agent_subagents.go#subagentNode`). The working row shows the
  tokens the terminal's working line reports (`pwa/src/components/chat-activity-row.tsx#parts`).
  Neither comes from these routes, and Chat shows no cost.

## States

N/A: the feature only reads and adds up; nothing it shows has a state.

## Permissions

| Role             | May                                                                                                                                   | May not                                                                                                                                                                                                                   |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full device      | Read all three routes                                                                                                                 | –                                                                                                                                                                                                                         |
| View-only device | Read the running session's usage and the machine summary; a history session and the folder summary only where Files shows it the root | Read a history session or a folder summary where Files hides the root from it (not a git repo, or a home folder) (`server/agent_session_files.go#agentAPI.sessionTarget`, `server/agent_history.go#agentAPI.historyRoot`) |
| Cross-site page  | –                                                                                                                                     | Any route (403) (`server/agent_usage_routes.go#agentAPI.usageRead`)                                                                                                                                                       |

All three routes are GET only, are not cached by the browser (`Cache-Control: no-store`), and let
every signed-in role through (`server/agent_usage_routes.go#agentAPI.usageRead`,
`server/auth_role.go#requireAgentRead`). Rules: `docs/security-invariants/agents.md`, "Agent usage
and cost".

## Validation and messages

- A bad `agent`/`session` pair answers `invalid_request` (400). An unknown session answers
  `session_not_found` (`server/agent_session_files.go#agentAPI.sessionTarget`).
- No agent session answers 404 (`server/agent.go#agentAPI.agentError`). A transcript not written yet
  answers zeros (`server/agent_usage_routes.go#agentAPI.sessionUsage`).
- The two summary routes always answer 200 and ignore read errors
  (`server/agent_usage_routes.go#agentAPI.handleRootUsage`, `#agentAPI.handleMachineUsage`). A
  backend without Files answers `unsupported` (501) for the folder summary
  (`server/agent_history.go#agentAPI.historyRoot`).
- Messages: `usage.noPrice`, `usage.estimate`, `usage.unpriced`, `usage.unpricedSome`,
  `usage.reported`, `usage.forked`, `usage.truncated`
  (`pwa/src/i18n/messages/en/tasks.ts#usage.noPrice`).

## Data touched

Nothing is written. The routes read Claude Code session files, Codex rollouts and OpenCode's
service. The results are cached in memory: 30 seconds for summaries and 5 seconds for one session
(`server/agent_usage_routes.go#usageTTL`, `#usageSessionTTL`). Up to 12,000 files are remembered for
reading only what was added (`server/agent_journal_scan.go#journalScanMax`). OpenCode's per-session
records are kept for an hour (`server/agent_usage_opencode.go#opencodeUsageKeep`). The PWA setting
`showCost` is on by default (`pwa/src/hooks/use-settings.ts#Settings.showCost`, `#showCost`).

## Known limits

- The cost is an estimate. Priority, regional, batch and fast modes are not counted
  (`server/agent_pricing.go`).
- Settings → Usage → **Estimated cost** hides costs and their tooltips only. No setting hides the
  tokens (`pwa/src/components/settings-modal.tsx#SettingsModal`,
  `pwa/src/components/usage-totals-strip.tsx#title`).
- The server reads the agents' folders of the user it runs as, so a container server reads the
  container user's folders (`server/agent_history.go#serverHistoryDirs`).

## Open questions

1. The truncated notice and the overview guide name only the "5000 files per agent" cap
   (`pwa/src/i18n/messages/en/tasks.ts#usage.truncated`,
   `website/src/content/docs/usage/overview.mdx#tokens-and-cost`). The code also marks a summary
   truncated in other cases: the history scan's cap, an OpenCode session over 5000 messages, and any
   OpenCode service error (`server/agent_usage_routes.go#agentAPI.handleRootUsage`,
   `server/agent_usage_opencode.go#opencodeUsageMaxMessages`, `#opencodeSessionRecords`). The
   400-day-folder cap on Codex never marks it (`server/agent_usage_routes.go#usageCodexDayDirs`).
   Should the message say more, or the code mark less? Who answers: Lam Ngoc Khuong.
2. The overview guide says "Each request counts once, subagents included"
   (`website/src/content/docs/usage/overview.mdx#tokens-and-cost`). That holds for the summaries.
   One session's total counts a fork's copied messages again
   (`server/agent_usage_routes.go#agentAPI.sessionUsage`); the guide says so only for
   `--fork-session` (`website/src/content/docs/usage/overview.mdx#tokens-and-cost`). Is a fork the
   only case where the two numbers differ? Who answers: Lam Ngoc Khuong.
3. The overview guide describes the panel as one line per agent with its cost. The code shows a cost
   row with a tokens row under it
   (`pwa/src/components/overview-usage-button.tsx#OverviewUsageButton`). Should the guide follow the
   code? Who answers: Lam Ngoc Khuong.
4. Who updates the built-in price table, and how often? The only trace is the `pricesUpdated` date
   (`server/agent_pricing.go#pricesUpdated`). Who answers: Lam Ngoc Khuong.
