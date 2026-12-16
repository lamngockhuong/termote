---
title: "Claude Code questions"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Claude Code questions

When Claude Code asks the user a question with its `AskUserQuestion` tool, Termote can receive that
question as data from Claude Code's own hook, instead of reading it off the terminal screen. Termote
then shows it as a card in the PWA and sends the answer back through the hook. It is for a user who
answers Claude Code from a phone or from the agent overview, where a card read from the screen can
lose options, previews or extra questions. The user turns it on in Settings on a native server, and
can turn it off at any time. `termote uninstall` takes it back out. Claude Code's own dialog stays in
the terminal the whole time, so the question can be answered on either side.

## Where it is reached

| Entry point                                                 | Who                                                                                                                                                                 | Note                                                                                                                                         |
| ----------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| **Settings > Claude Code questions**                        | A full device; only a signed-in browser or paired device turns it on (or, through Machines, a browser signed in on the other Termote, `server/job_grants.go:81-82`) | `pwa/src/components/claude-hook-section.tsx:15`; see [settings](settings.md)                                                                 |
| `GET /api/mux/claude-hook/state`                            | The PWA                                                                                                                                                             | Whether it is on, and in which Claude config folders (`server/claude_hook_routes.go:15`, `server/claude_hook_routes.go:153`)                 |
| `POST /api/mux/claude-hook/settings` `{enabled, dirs?}`     | The PWA                                                                                                                                                             | Turns it on or off (`server/claude_hook_routes.go:17`, `server/claude_hook_routes.go:235`)                                                   |
| `termote claude-hook`                                       | Claude Code, never a person                                                                                                                                         | What each hook entry runs (`server/cli_claude_hook.go:17`, `server/cli.go:285`)                                                              |
| `POST /api/mux/claude-hook`                                 | `termote claude-hook`, over the local socket only                                                                                                                   | 404 on any other listener (`server/claude_hook_routes.go:11`, `server/claude_hook_routes.go:40`)                                             |
| The question card in the Chat view and the overview's queue | Any device that may answer                                                                                                                                          | See [chat-view](chat-view.md) and [agent-overview](agent-overview.md)                                                                        |
| `termote agents answer <pane> <n>`                          | An orchestrator agent                                                                                                                                               | Works the same for a single held question (`server/agent_claude_hook_card.go:15`); see [orchestrator-agents-cli](orchestrator-agents-cli.md) |
| `termote uninstall`                                         | The user                                                                                                                                                            | Removes Termote's hook entries (`server/cli_start.go:1774`)                                                                                  |

## Behaviour

### Turning it on

- Turning it on adds three entries to the `hooks` key of Claude Code's `settings.json`: a
  `PermissionRequest` and a `PostToolUse`, both matching `^AskUserQuestion$`, and a `Stop`
  (`server/claude_hook_install.go:20`, `server/claude_hook_install.go:97`). The `PermissionRequest`
  entry has a timeout of 24 hours. The other two have 10 seconds (`server/claude_hook_install.go:97`).
- Each entry runs the stable Termote executable with the single argument `claude-hook`, in exec form
  with no shell (`server/claude_hook_install.go:162`). On Windows it runs a PowerShell command instead
  (`server/claude_hook_install.go:166`).
- What was added is written to a manifest under the state directory before `settings.json` is touched
  (`server/claude_hook_install.go:24`). The first time `settings.json` is changed, a copy of it is kept
  as `settings.json.termote-bak`, and an existing copy is never overwritten
  (`server/statusline.go:488`, `server/statusline.go:523`).
- An event that already runs Termote's hook is not added again (`server/claude_hook_install.go:345`).
- The hook is always installed in the default Claude config folder. A pane's own config folder gets
  it only when the user picks that folder in the request (`server/claude_hook_routes.go:262`).
- The setting is refused when:
  - the request does not come from a browser signed in with the password, a paired device with full
    access, or (through Machines) a browser signed in on the other Termote: `claude_hook_browser_only`
    (`server/claude_hook_routes.go:247`, `server/job_grants.go:70-84`);
  - the server is not native: `claude_hook_native_only` (`server/claude_hook_routes.go:252`);
  - the Claude Code on the server's `PATH` is older than 2.1.330, is not found there, or its version
    cannot be read: `claude_hook_old_claude` (`server/claude_hook_install.go:54`,
    `server/claude_hook_install.go:61-87`, `server/claude_hook_routes.go:258`);
  - Termote is not installed where an update keeps it (a release install, Homebrew or a checkout):
    `claude_hook_unstable_install` (`server/claude_hook_install.go:348`, `server/install_layout.go:148`);
  - an administrator's policy sets hooks: `claude_hook_managed` (`server/claude_hook_install.go:351`).
- If the first folder fails, the whole request fails. A later folder that fails is reported in that
  folder's result row, and the other folders stay installed (`server/claude_hook_routes.go:268`).

### A question asked

- Claude Code runs `termote claude-hook`, which sends its stdin to the server over the local socket
  and prints the server's answer, if there is one (`server/cli_claude_hook.go:17`).
- The server keeps a question only when all of these hold (`server/claude_hook_routes.go:51`,
  `server/claude_hook_routes.go:76`):
  - the session belongs to a Claude config folder the hook was turned on for;
  - the event is a `PermissionRequest` of `AskUserQuestion`;
  - the input passes validation: 1 to 4 questions, 2 to 4 options each, every text within its limit
    (`server/claude_hook.go:75`);
  - exactly one Claude pane runs that session (`server/claude_hook_routes.go:110`).

  Otherwise the server answers with no decision.
- At most 8 questions are held per pane (`server/claude_hook.go:38`). A question is held for at most
  24 hours (`server/claude_hook.go:35`, `server/claude_hook_routes.go:91`).
- The card is built only from the question's JSON, never from the screen
  (`server/agent_claude_hook_card.go:13`). It is shown while the pane still runs the question's session
  and its status says a dialog is open (`server/agent_claude_hook_card.go:70`,
  `server/agent_input.go:1313`). No hook card shows while the screen shows a permission or trust dialog,
  which the card would hide (`server/agent_input.go:1308-1312`).
- A single question gives the usual select or multi-select card. Several questions give one form in
  which every question must be answered (`server/agent_claude_hook_card.go:104`,
  `server/agent_claude_hook_card.go:181`).

### Answered, or let go

- **Answered from the card**: the answer becomes the hook's output, keyed by each question's words, as
  Claude Code's terminal dialog sends it (`server/claude_hook.go:422`). Claude Code's `PostToolUse` that
  follows confirms the answer came from Termote (`server/agent_claude_hook_card.go:227`).
- **Answered in the terminal first**: the `PostToolUse` releases the held question. Its answer is kept
  for 30 seconds, so a card answered after it is refused with `prompt_answered_elsewhere`
  (`server/claude_hook.go:338`, `server/claude_hook.go:40`, `server/agent_claude_hook_card.go:23`).
- **"Answer in the terminal"** on the card sends `cancel`. The question is released and left to the
  terminal (`server/agent_claude_hook_card.go:106`).
- **Released with no decision**: the hook prints nothing, and Claude Code's own dialog stays as it is.
  This happens when the hook's connection closes (Esc, a timeout), on a `Stop` of the session, when
  the pane's session changes, or after 24 hours (`server/claude_hook.go:24`,
  `server/claude_hook.go:374`).
- A card answered after its question expired is refused with `prompt_expired`
  (`server/agent_claude_hook_card.go:25`).
- Whatever goes wrong in `termote claude-hook` (no server, no socket, a socket held by another user, a
  request too large, an answer that is not a decision), it prints nothing and exits 0. Claude Code then
  asks in its own dialog (`server/cli_claude_hook.go:21`). It never loads the config and never falls
  back to TCP (`server/cli_claude_hook.go:24`). If Claude Code exits while a question is held, the
  hook notices within a second and ends (`server/cli_claude_hook.go:34`, `server/cli_claude_hook.go:87`).
- Permission dialogs never go through the hook. They are still read from the screen
  (`docs/security-invariants/agent-chat.md:676`).

### Turning it off, and uninstall

- Any full device may turn it off (`server/claude_hook_routes.go:19`). Off removes, from each folder
  the manifest lists (or only the folders the request names in `dirs`, `server/claude_hook_routes.go:280-283`),
  only the entries equal to what was added. An entry the user changed since stays,
  and every other hook and key stays as it was (`server/claude_hook_install.go:26`).
- `termote uninstall` does the same for every folder, unless it runs from a checkout or Homebrew while
  another install remains (`server/cli_start.go:1765-1774`, `server/claude_hook_install.go:531`). It reports which folders it removed the hook from, which it
  left alone because the entries were changed, and which it could not change
  (`server/claude_hook_install.go:539`).
- The `settings.json.termote-bak` copy is deleted only once neither this hook nor the plan-limits
  status line is still in that folder (`server/claude_hook_install.go:477`, `server/statusline.go:275`).
  See [plan-limits](plan-limits.md).

## States

Each held question is in one of three states:

- held, until it is answered from the card;
- released with no decision;
- answered elsewhere, kept as a 30-second record.

The transitions are listed under Behaviour. The setting itself is on or off for each Claude config
folder (`server/claude_hook_routes.go:148`).

## Permissions

| Role                                                                                                                                  | May                                                            | May not                                                                                                                                                         |
| ------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Browser signed in with the password, a paired device with full access, or (through Machines) a browser signed in on the other Termote | Turn it on, confirm a pane's folder, turn it off, answer cards | —                                                                                                                                                               |
| Full client through Basic auth or the CLI on the local socket                                                                         | Turn it off, answer cards                                      | Turn it on: `claude_hook_browser_only` (`server/job_grants.go:71`, `server/claude_hook_routes.go:247`)                                                          |
| View-only device                                                                                                                      | See the card as read-only                                      | Change the setting or answer (`server/claude_hook_routes.go:236`, `server/agent_claude_hook_card.go:72`); see folder paths (`server/claude_hook_routes.go:165`) |
| Anything outside the local socket                                                                                                     | —                                                              | Relay a hook event: 404 (`server/claude_hook_routes.go:40`)                                                                                                     |
| A server started with `--no-auth`                                                                                                     | Turn it off                                                    | Turn it on, because no request is signed in (`server/job_grants.go:64`)                                                                                         |

## Validation and messages

| Rule                                                                | Code                                                                   |
| ------------------------------------------------------------------- | ---------------------------------------------------------------------- |
| `enabled` missing, or more than 16 folders                          | 400, plain message (`server/claude_hook_routes.go:243`)                |
| Turn on from anything but a signed-in browser                       | `claude_hook_browser_only` (`server/claude_hook_routes.go:24`)         |
| Not a native server                                                 | `claude_hook_native_only` (`server/claude_hook_install.go:37`)         |
| `settings.json` unreadable                                          | `claude_hook_settings_unreadable` (`server/claude_hook_install.go:39`) |
| Hooks set by policy                                                 | `claude_hook_managed` (`server/claude_hook_install.go:41`)             |
| `settings.json` kept changing while it was written                  | `claude_hook_busy` (`server/claude_hook_install.go:43`)                |
| Install not stable                                                  | `claude_hook_unstable_install` (`server/claude_hook_install.go:45`)    |
| Claude Code too old                                                 | `claude_hook_old_claude` (`server/claude_hook_install.go:47`)          |
| Typed answer blank or containing a control character                | `invalid_text` (`server/claude_hook.go:413`)                           |
| Choice not among the options, nothing ticked, a question unanswered | `invalid_choice` (`server/agent_claude_hook_card.go:102`)              |
| Answered in the terminal first                                      | `prompt_answered_elsewhere` (`server/agent_claude_hook_card.go:23`)    |
| Expired                                                             | `prompt_expired` (`server/agent_claude_hook_card.go:25`)               |

## Data touched

No database. Files:

- `settings.json` in each Claude config folder: only its `hooks` key changes
  (`server/claude_hook_install.go:358`);
- `settings.json.termote-bak` beside it (`server/statusline.go:523`);
- `<stateDir>/claude-hook/manifest.json` (`server/claude_hook_install.go:25`, `server/main.go:96`).

Held questions live in memory only and are all released when the server shuts down
(`server/serve.go:1006`). Every held question writes a `claude_hook_question` audit line, and every
change to the setting writes a `claude_hook` audit line (`server/claude_hook_routes.go:87`,
`server/claude_hook_routes.go:293`).

## Known limits

- Native server only (`server/claude_hook_routes.go:252`).
- A session run by two Claude panes at once gets no card (`server/claude_hook_routes.go:110`).
- A view-only device sees only that the agent waits and on what kind of question: the card loses its
  prompt id, body, options and free text, and each form field keeps only its key, type and title
  (`server/agent_input.go:1409-1430`). A single question's title is its header, or the question when it
  has no header (`server/agent_claude_hook_card.go:32-35`).
- `brew uninstall` does not run `termote uninstall`, so it leaves the entries in place. This is stated
  for plan limits in the user doc (`website/src/content/docs/usage/overview.mdx`) and not verified for
  the hook in the code.

## Open questions

- Lam Ngoc Khuong: should the user be told, before running `brew uninstall`, to turn Claude Code
  questions off, as the doc tells them for the status line? Today no doc says so for the hook.
- Lam Ngoc Khuong: a view-only device sees a question's header (or its words, when there is no header)
  but never its options, descriptions or previews (see Known limits). Is that the intended split?
