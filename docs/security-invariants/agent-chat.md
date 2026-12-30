# Security invariants: Agent chat

Part of the [security invariants](README.md): the Chat view of Claude Code, Codex and OpenCode.

- **Agent chat** (`/api/mux/panes/{id}/agent/*`): for Claude Code on tmux the server reads only
  the transcript in the Claude config dir of the process found in the pane (`CLAUDE_CONFIG_DIR`,
  else `~/.claude`; Windows: `CLAUDE_CONFIG_DIR` from the process's PEB environment block, read with
  `PROCESS_QUERY_INFORMATION | PROCESS_VM_READ` and at most 1 MiB, a value only on a drive letter
  (no UNC or device path), else the server user's `%USERPROFILE%\.claude` when the block cannot be
  read), and only for a process whose start time
  matches its session file's `procStart`; Herdr reports the session id itself, read from the
  config dir of the Claude Code found under the pane's `shell_pid` (`pane.process_info`, Herdr
  0.9.3+, same checks, `paneClaude`) only when its session file names that id, else the server
  user's config dir (`defaultClaudeDir`; also while a Herdr without `pane.process_info` is left
  alone, `herdrProcRetry`). The session id must be a UUID (OpenCode: see OpenCode chat). Every write (Claude Code, Codex
  or OpenCode, whose writes go through its service: see OpenCode chat)
  takes a lock on the pane, waiting for it at most `agentRequestMost` (7.5 min) less the write's own
  bound and only while the client is there, else 409 `input_busy` with nothing sent (so a write
  over a machine ends before its hub's `machineResponseHeaderWait` and is never delivered after
  the hub answered 502; a test checks both bounds); it re-checks the process, session and screen, and sends nothing unless
  the screen shows the expected state (an empty input box, the dialog the client saw with a
  single-use `promptId`). The dialog card shows every text it reads off the screen (title, body,
  option labels and details, tab labels) with its hidden characters as `⟨U+XXXX⟩` (`visibleUnsafe`,
  the body keeping its line breaks), so a bidi override in a proposed command cannot make it read as
  another one before the user approves it. A Claude Code permission dialog's options, and a menu's, are only the
  block that ends the dialog (`optionBlock`): right above the footer, numbered from 1 with no gap, every number at the
  column of the one under the only `❯`, each other row deeper than that, no blank row or rule between them; a
  permission dialog's question ends in `?` right above it, less deep (`asksAbove`). Rows above that block that read as
  options, a pointer, a question, a rule or a tab row are what the dialog asks about and are shown in the body
  (`TestPermissionOptionsAreTheLastBlock`). When the block is not that, the card is `unsupported` with no option,
  never a guess (`TestPermissionOptionsNotKnownForSure`), and a question
  needs both a question's first row (`isQuestionDialog`) and a question's footer (`footerHints`: hints to select, move
  or tick, no "Tab to amend"), since the top edge may be a rule the text draws at column 0 but the footer is never
  text: a permission dialog is never a question, which the CLI's and a notification's rules hold less tightly
  (`TestPermissionIsNeverAQuestion`); a first row and footer that settle neither make the card `unsupported`. A
  question's options are its last block too (`questionBlock`: one `❯` two columns left of the numbers, "Chat about
  this" last under a rule of its own), a numbered list in the question being its text
  (`TestQuestionOptionsAreTheLastBlock`). The input box is looked for only on a
  screen that ends in no dialog footer (`dialogFooter`, a row of hints alone: `isHintsRow`), and its borders and `❯` start at column 0 (`boxAbove`), so a
  box or a menu that a dialog's text draws is no card and hides none (`TestDialogTextIsNoInputBox`). Of the rows drawn, only the dialog's own `╌` rules and Claude Code's countdown to refusing
  the dialog by itself are left out (`withoutBlockCountdown`: its exact wording, followed by a blank row, the
  dialog's own question and that block), whose time would make every poll another dialog: the card states it without the time
  (`autoBlock`); the same words inside a command are kept and shown. A Claude Code dialog taller than the pane, its top
  edge off the screen, is answerable only as a `permission` dialog (`findCutDialog`: no rule at
  column 0 above the footer, which is not a question's), its body opening with a `…` row so the card never passes a command's
  visible tail for the whole of it. A permission dialog's top edge is the topmost rule at column 0 over a known
  header (`dialogEdge`, `claudeDialogHeaders`), not the nearest rule: Claude Code before 2.1.235 counts some
  characters narrower than the terminal draws them, so the end of a long row goes on at column 0 of the next
  (`TestPermissionCardStartsAtTheDialogsEdge`). Over any row that is no known header the nearest rule stays the edge,
  and the card is `cut` with no header (`TestPermissionIsNeverAQuestion`). The edge is known for sure only with a blank row on the screen right
  above it and no text at column 0 between it and the footer; otherwise the card shows every row that may be the
  dialog's (`dialogStretch`) after a `…` row and is marked `cut` with no header
  (`TestPermissionCardIsCutWithoutTheDialogsEdge`). A Claude Code menu drawn over its input box (`menuAbove`: 2.1.352's
  onboarding nudge, `server/testdata/claude/screens/2.1.352-menu-above-box-draft.txt`) is read only from
  its shape: its footer the last row with text above the box's top border, made of the hints to move, to
  pick with Enter and `esc to cancel` alone, that last (`isMenuFooter`; a picker's other keys make it no
  menu), the nearest rule at column 0 above it as its top edge, every row between indented, and options
  numbered in order with one under `❯` (`optionBlock`). A reply, a tool's output or a message draws no rule at column 0,
  so rows the model printed to look like one are no card (`TestReadClaudeScreenMenuLookalike`). The same
  footer under a dialog with no box reads it the same way, after the permission and question shapes. It
  is a `select` card (`AgentPrompt.menu`) answered with the arrows, each move seen on the screen, then
  Enter (`arrowSelect`), whatever its digits do. Claude Code's status stays idle or done while it shows,
  so its shape makes it answerable while that status says the turn is over (`statusAllows`,
  `claudeAtRest`); a working agent's gets no id. While it shows, the box's faint text is the user's draft,
  which Claude Code dims while the menu has the keys, never a suggestion. The server's own status of
  such an agent is `blocked` (`agentAPI.menuBlocked`, the activity tracker's `screens`, run outside its
  lock before each snapshot is observed): only a Claude Code agent whose snapshot status is idle or done
  and whose session says so too has its screen read, through the capture cache the prompt read shares,
  at most `overviewParallel` at once, and only a `menu` prompt or a held message (`screenOnly`) marks it, never
  another dialog shape on an idle screen; the snapshot given is copied, never written. What a check found is kept for 5 s
  (`menuChecks`, `menuCheckKeep`, `server/agent_menu_checks.go`), counted from before the screen was asked
  for, and shared by every reader, so a menu that opens or closes with no other change shows that much
  later at most, plus the age of a shared capture (500 ms and the time it took). It is kept under the pane, its status, its
  session id and its target, and dropped when a snapshot shows the pane gone, not at rest or in
  another state (entering a state drops the captures too, so it is never judged by an earlier screen). Snapshot
  reads may end in any order: an older one never sets a pane's state nor keeps a check (`activityTracker.gen`,
  `menuChecks.enter`, `leave`, `keepOnly`). It is dropped as well
  once keys may have gone to its dialog (`handleAnswer`, sent or refused by `answer`), with the pane's captures, before the
  reply (`screenAnswered`, captures first; a check under way then is not used again); a
  capture or a session lookup that failed, or that found another session than the snapshot's, is never kept. Only the yes or no and a SHA-256 of the pane's last
  screen (one that did not change is not parsed again) are held, in memory, never the screen's text.
  **A kept check only sets the status a snapshot shows: it never decides a key sent, a message or a
  dialog's card**, which read the screen themselves (`handlePrompt`, `answer`, `noDialog`, `openDialog`;
  `TestMenuCheckNeverDecidesAWrite`, `TestMenuCheckAgainAfterAnswer`). A job's status (`jobLiveRead`, what
  `wait --job` ends on) and an automatic send (`askerAtRest`) read the screen too (`menuNow`), so neither goes by
  a menu that closed or misses one that opened, and a kept check that says otherwise, or is
  still under way, is dropped, as `handlePrompt` does, which `agents wait` asks before it reports a dialog
  (`dialogClosed`; a failed read is tried again) or that there is nothing to wait for; when
  that screen cannot be read, a menu the snapshot tells of leaves the job `unknown` and the agent busy.
  That status reaches every reader of the
  snapshot (sidebar, push alerts, `wait`, job lives). Answering it (`leftDialog`) leaves the pane idle,
  not working, so no finished turn follows (`TestSnapshotMenuBlocked`). A box that already holds this very message as text (an earlier send
  refused `paste_not_confirmed` whose paste showed later) gets no second paste: it is submitted
  as it is. Any other draft, a long-paste token (it carries a count, not the text) or a message
  with images is refused 409 `input_has_draft` with no key sent, its `draft` the box's text as the
  screen shows it (trimmed, at most 200 runes, `draftPreview`: text the user typed in a pane this
  client may already write to and read), unless the body asks
  `replaceDraft` (the user's button on that refusal): then one C-c clears the box, sent only to the
  same agent, idle (C-c interrupts a working one: 409 `input_not_ready`) and with the box still
  holding a draft (on an empty box C-c arms the exit), and the paste waits for the box to show
  empty (else 409 `input_has_draft`). A message also goes while the agent works (status `working`): the
  agent takes it into its own queue (Claude Code: Enter; Codex: Tab, since its Enter steers the
  running turn), and the route answers 202 instead of 204; an agent waiting on a dialog gets nothing,
  checked before its box: its status `blocked`, or its screen showing any card (a menu over the box
  too), is 409 `agent_blocked` carrying the dialog as `viewCard` makes it (kind and title; no body,
  option or id), so the CLI names it (`errBlockedOn`, `TestMessageRefusedOnMenu`); one of unknown status
  still gets nothing, and so does a `/` command to a working
  Codex (Tab would take the popup's pick). Claude Code's `/` popup under its box runs the command under
  its pointer on Enter, not the box's text: the box takes the message only while that pointer is on the
  very command typed (`findCommandPopup`, `TestReadClaudeScreenCommandPopup`); a popup that marks its
  pick by colour alone is no box. A Claude Code box taller than the pane (a long line wrapped into more
  rows than the screen has) scrolls its top border, maybe its first rows, off the screen: only its bottom
  border and the rows above it up to the top row, each indented or blank (or its `❯` row as the top
  row), make one (`overflowBox`), which no other reader takes as a box (`input` stays unknown). The
  message route counts it as a draft (`shownDraft`): its paste is confirmed when it shows the whole text,
  or the text's end when its start is off the screen (`overflowShows`, only for a text pasted into an
  empty box), Enter is seen taken only once it is gone, it is resent as it is only when its `❯` row
  shows, and otherwise refused `input_has_draft` with what shows, `…` before it (#1437,
  `TestMessageConfirmsOverflowingBox`). The list of background agents Claude Code draws under its statusline
  (one row per agent, past the statusline's 9-row allowance) is set aside only when it is exactly a blank
  row, a `● main` row and `◯` agent rows, each indented two columns, down to the last row (`agentsPanelTop`,
  `TestAgentsPanelTop`); the box must still have both borders right above the statusline, so a
  screen whose grid kept rows of earlier frames is no box. After Enter the box must stop holding the message; one that still
  does counts as taken only once the agent has left the pane (gone, the pane gone or another agent
  there, read fresh within `agentConfirmWait`: `agentLeft`), since `/exit` leaves its last frame on
  the screen, else 502 `delivered_not_submitted`; no key goes again either way. Under the pane's lock the screen is read again right
  before each paste (`noDialog`): a dialog that opened since the last read (its status not yet
  `blocked`) gets no paste, 409 `agent_blocked` (`partial_paste` after an earlier part landed), so
  text such as `2` never answers a permission dialog past `cliMayChoose`
  (`TestMessageRechecksDialogBeforePaste`); a dialog opening in the milliseconds between that read
  and the paste is not caught. Clearing a failed paste (C-c) still needs the agent
  idle, since C-c interrupts a working one: a working agent's box is left as `partial_paste`. A
  transcript read the read cache (`readCached`) does not answer waits for one of 4 slots
  (`transcriptReads`): each holds a file's tail, and every signed cursor a client paged through is a
  read of its own, from any role. Claude Code writes its transcript only with the first message: until
  then `transcript` answers an empty conversation whose cursor names the session, so the Chat
  view can send it. A Claude Code started with `--resume <id> --fork-session` (read from its own argv
  with the process, `claudeForkOfArgs`; on Herdr only from the process whose session file names
  Herdr's id) is until then the conversation of `<id>`: `Locate` looks it up in the same config dir
  with the same checks, never from a name the client gives, and the fork's own file replaces it
  (another file identity, so the read starts over). A Codex thread a user forked (session_meta
  `thread_source` `user` with `forked_from_id`; `server/agent_codex_fork.go`) holds only what is
  said after the fork: its transcript (and its images) read the parent's rollout up to the fork,
  then its own, as one stream. The parent's id comes from the fork's own rollout, never from the
  client; it is looked up only in the same `CODEX_HOME/sessions` (day dirs from the fork's back, at
  most 2000 rollouts), opened as the history opens a file (resolved inside it, regular), and taken
  only when its name and its session_meta name that id; it is cut at its first row written after
  the fork's session_meta, so what the parent says later is not shown. Up to 8 ancestors, no id
  twice. The cursor's file identity names every part with its cut: a part replaced since (another
  identity, or shorter than its cut) reads the fork as itself and starts over.
  `GET agent/prompt` also returns `activity`, the agent's working line read off the same capture
  (`server/agent_activity_line.go`: Claude Code's spinner row just over the input box, blank rows
  passed over (at most `claudeBlankRows`, a screen not yet filled) and the nearest row at column 0
  deciding, so an earlier turn's line is never read; Codex's
  `esc to interrupt)` row over the composer; once a Claude Code turn is done, its end line only
  while it names what still runs, read into `background`; with neither line in view, the mode row
  under the input box's bottom border, only the item after its last `·` or the whole row, and only when that
  is a count and a kind of background work (`claudeFooterWorkRe`: "1 shell", "1 shell, 1 monitor"),
  read into `background` alone), `null` when there is none. It adds no capture and
  no write, takes nothing from the client, and holds only that line's own words (each field
  stripped of control characters and cut to 80 runes): a status line, no file content or
  command output, and less than the transcript and dialog card title a view-only client already
  reads for every pane, so both roles get it.
  Only for `GET agent/prompt?writing=1` (the PWA asks for it only with Settings → Chat → Show the
  reply being written on, off by default; any other value or none reads nothing of it, `withWriting`), while
  a Claude Code turn works (a working line without `background`), `activity.writing` is the reply
  block drawn right over that line (`server/agent_claude_writing.go`: messages queued under the block are
  read over as `claudeQueued` reads them (`claudeQueueOver`, from the queue's hint row right over the line),
  but nothing is read when one of those `❯` rows is the reader's message just sent (`sentAmong`: its text drawn
  in another colour than its marker, where a queued message's is drawn in the marker's);
  the nearest row at column 0 above must start with `●`/`⏺`, never a tool call's head (its name and
  arguments closed on the row), a described command (ending in `· 5s`), a folded group of calls, a
  background agent's notice (`Agent "…" finished`, `N background agents launched`) or a block with a `⎿`
  row or such a head two columns in after a blank row (its marker blinking off), nor the reader's `❯` row;
  its indented rows under it. With no row at column 0 (a reply longer than the pane, its head scrolled
  off) the rows are read from the top, the text starting with `…`, only when the top one is two columns in
  and no row is on a background, the reader's message, or under a `⎿`, a tool's result drawn from column 5),
  control characters stripped, at most 80 rows and its last 4000 bytes. Claude Code 2.1.353 draws no working
  line under a reply it streams: with no `activity` read at all (no working line, no end line naming background
  work, no such mode row) and the pane's session status `working`, the block right over the input box's top
  border is read by the same rules (`claudeWritingLineless`: the nearest row at column 0 must be its `●`/`⏺`
  head, so the line that ended the turn, a tool call or the reader's `❯` row reads nothing), and `activity` is
  then that text alone, with an empty `label`; any other status reads nothing of it. It is text the screen already shows
  and the transcript gets once the block is complete, from the same capture: no extra capture, no write,
  and the only thing from the client is that flag, so both roles get it.
  The PWA shows it as plain text in a box of its own until the transcript holds the block, or until a text
  that opens as it does reaches the transcript while the screen still shows that same block.
  `GET agent/prompt` also returns `suggestion`, the message Claude Code proposes in its empty input
  box, read off the same capture (`readInputBox`: the box's text when every character of it is
  faint, or under a light theme of Claude Code 2.1.355 in the grey it draws instead (`claudeDimFg`:
  256-colour 240, or bright black for light-ansi; `screenLine.lit`), never a fresh session's `Try "…"`
  example, a known placeholder or text while a working line shows). Text the user typed is in the
  default colour and a command's name in a colour of its own, so a box holding either stays a draft
  (`server/testdata/claude/screens/2.1.355-*-light*.txt`, `TestMessageOverLightThemeSuggestion`). It adds no capture and no write and takes nothing from the client; the PWA only
  shows it as the box's placeholder and puts it in the draft on Tab or its **Use the suggestion**
  button, never sends it by itself. `suggestionCut` marks one Claude Code cut to its box's one row in a
  narrow pane (`suggestionCut`: the row ends in `…` at the bottom border's width, in columns): the
  PWA still shows it but neither Tab nor the button takes it, since its `…` would be sent.
  View-only clients get it as they get the screen's other text; their composer ignores it.
  `GET agent/prompt` also returns `queued`, the messages waiting in the agent's queue, read off the
  same capture (`server/agent_queued.go`: Claude Code's `❯` blocks drawn on a background between
  the turn's output and the row ending "to send now", a cut one ending in `…`; Codex's faint rows
  under "Queued follow-up inputs", up to its key hint). It adds no capture and no write and takes
  nothing from the client. The PWA only shows them, through `visibleUnsafe`, at the end of the
  conversation until the transcript's last user messages hold them, and never sends them. Both roles
  get it: the text is what the user typed, which a view-only client reads in the transcript once
  the agent takes it, and on the terminal screen before.
  `agent/message` may carry `images`: at most 5 upload ids, each resolved through the upload
  store (a path is never taken from the client; unknown ids → 400 with the bad ids, no store →
  503 `uploads_unavailable`). Each path is pasted alone and the draft must show that many
  `[Image #N]` tokens (11s wait each) before the next; `at` (byte offsets, checked: one per
  image, in order, on a character boundary) puts parts of the text between them, each pasted
  and confirmed on its own, then Enter, with the process and session re-checked between
  pastes and before text pasted first. Text starting with `!` always goes after every image,
  which does not keep it from being a shell escape: an agent may drop the images' placeholders
  from the line before it looks for the `!`, so a message from the CLI whose first text that is not
  blank starts with `!` is refused whatever images come before it (see Agents CLI in [`agents.md`](agents.md)), and the
  PWA's user may still send one; a `/` command keeps its images in its arguments, and is refused
  while Codex works as a command without images is (an image before it makes it text, queued). If a step fails after the first paste, the box is cleared with one `C-c` only when
  the same idle agent shows nothing but one of the states this request pasted; otherwise 409
  `partial_paste` and nothing is touched.
  `GET agent/image?src=` (`server/agent_image.go`) serves an image the user pasted into a Claude
  Code or Codex message, shown again small in its message in the Chat view, and full screen on a
  click (numbered by the
  message's `[Image #N]` tokens when there is one per image, else by order when there are several;
  its `[image]` chip when it cannot be read). The PWA reads those thumbnails one at a time
  (`pwa/src/utils/image-load-queue.ts`), only once one nears the screen and none while the viewer
  is open, so the viewer keeps the other slot; a 429 is tried again after a pause, never shown.
  Each read becomes a `blob:` URL only for raster bytes (`imageSource`; never one of an SVG),
  revoked when the thumbnail goes. The viewer shows such a `blob:` URL too (`loadImage`: the
  thumbnail's kept read, else one read at once outside the queue), never an `<img>` on the route:
  the desktop app's proxy refuses a request without its per-launch token, which `fetch` carries
  and an `<img>` cannot. There its download saves those bytes through `saveMadeFile` and it
  offers no tab. `src` is a reference
  the transcript read gave the part, HMAC-signed with the cursor key under its own `image\x00`
  domain (a cursor never passes for one): session id, file identity, row offset and the image's
  place in the row; nothing else is taken from the client. The server re-locates the pane's own
  session (`Locate`, as `transcript`), needs the same file identity, an offset at a line start and
  a whole row within 32 MiB. Claude Code: only a `source.type: base64` block of that row (never a
  URL source or a tool result's image), and only of a user row holding text the user typed (not a
  notice): the read lists no image of another row, so a tool's image set at the top of a row (beside
  its result, a notice or nothing) never gets a reference; an image pasted with no words at all is
  not listed either. A message the user sent while Claude Code worked is written only as an
  `attachment` row (`queued_command`): the read shows it as the user's, and serves its images from
  its `attachment.prompt`, only when its `commandMode` is `prompt` and its `origin.kind` is `human`
  (`claudeQueuedPrompt`), so a queued task notification or a subagent's hand-back (`peer`) is never
  shown as the user's words nor gets an image reference. A slash command's images are in the `isMeta` row that
  expands it: the read lists them on the command only from the row right after it whose
  `parentUuid` is the command's, and the reference names that row's offset. Codex: the row must be a `UserMessage` item, and the bytes
  come only from the row right before it, which must be the model's user input (`response_item`
  `message`, role `user`) holding exactly as many `input_image`s as the item has images (so a file
  Codex could not read moves no image onto another's chip), each a base64 `data:` URL; the file a
  `local_image` names by path is never opened, nor any other URL. Either way the bytes must sniff
  (`http.DetectContentType`) as PNG, JPEG, GIF or WebP and as the declared type (never SVG);
  anything else is 404 `not_found`. At most 2 reads at once (else 429 `busy`); a slot covers the
  read and decode only and is given back before the answer is written, under a 2-minute write
  deadline, so a client that stops reading holds none. Same-site only
  (`crossSiteRejection`), GET only, both roles (the view-only client already reads the
  conversation's text); the reply has `nosniff`, a `sandbox; default-src 'none'` CSP and
  `Cache-Control: private`. OpenCode (`server/agent_opencode_image.go`): the reference names the
  session, the message (`ocm:<id>`, the id checked as `msg_…`) and the file's place in it, and is
  given only to a file whose `source.type` is `inline` (another kind keeps its chip, no
  reference). The image is read again through the service (`GET
  /api/session/{id}/message/{msg}`, 72 MB at most, two such reads at once, the slot given back
  before the answer is written as above; the service answers 404 for a message of
  another session), never from a file, and only for the pane's own session or a session the
  history of the pane's directory lists (`findHistorySession`, after `historyRoot`, so a
  view-only client is refused a root Files refuses it); any other session is never asked for.
  The file must be that message's, `inline`, of an `image/*` type, its base64 at most 10 MB
  decoded, and its bytes sniff as an accepted type and as that type; anything else, and every
  service error, is 404 `not_found`.
  Markdown images in the Chat view never load (shown as links), and raw HTML is not rendered;
  its code blocks and Mermaid diagrams use the preview's (see Mermaid diagrams in [`files-read.md`](files-read.md)). A file path in
  it (a file tool card's input, inline code naming a file, a relative link) opens on a click
  only in the pane's Files view, through the files routes like any other open; a path outside
  the pane's root, or one whose `..` leaves it, is never requested, and none is a link
  without `caps.files`. A relative path starts from the pane's directory: `files/tree` names it
  (`dir`, relative to the root, only when under it), and a view-only client gets `dir` only when
  its tracked list holds that directory. A name alone (no directory, a code/docs/config
  extension, `isFileName`) found in neither place is looked up with `files/find` under that
  root (the same guards, deny lists and view-only tracked list as Quick Open; no other route),
  and only a result whose last part is that name is opened; several are shown in Files' file
  search, never opened without the user's pick.
  A tool call carries `detail` for its card: the model's description (a Claude Code Skill call's
  `args`, one line of 200 bytes), a Bash/Codex command whole
  (8 KiB) and an Edit/MultiEdit/Write's old and new text (16 KiB per call); the edits of a file
  `isSensitive` names are left out (`hidden`), as its diff is in Changes. A Claude Code
  AskUserQuestion call carries its `questions` (`claudeAskQuestions`: at most 8 questions of 8
  options, each text 1 KiB, 16 KiB per call), and its result the user's `answers` only from its
  row's `toolUseResult` record (`claudeAskAnswers`: a record with `questions`, in a row of one
  successful result, at most 8 answers of 1 KiB each); the card renders all of it as text. A
  result the user declined in Claude Code's dialog is `declined`, not `isError`
  (`claudeDeclined`: the row's `toolDenialKind` `user-rejected` or record `User rejected tool use`
  when the row holds that one result, else the result's fixed opening sentence); a refusal by a
  permission rule, a hook or auto mode stays an error. A Claude Code tool result
  carries `artifact` (`claudeArtifactRef`, `server/agent_claude.go`) only from its row's
  `toolUseResult` publish record (`updated` or `created_from_type`), in a row of one successful
  result, and only for a `url` matching `https://claude.ai/[code/]artifact/<id>` whole; the card
  draws it as a link (new tab, `noopener noreferrer`) only on an `Artifact` call and only for
  `https:` host `claude.ai`, so a forged record links nowhere else. A view-only client reads
  the transcript as text only (`viewTranscript`, `server/agent.go`, on a copy of the cached read
  every client shares): the user's and the agent's `text` and `thinking` parts and the `image`
  parts of images the user pasted, and of a compaction summary (Claude Code's quotes what tools
  read, which the terminal never shows) only `Context compacted`, as Codex writes it; never a `tool` part, so no tool's name,
  input, result or `detail`, whatever file, command or argument shape (an object, a JSON string, an
  array of paths, a symlink under an innocent name) it involves, and no result read apart from its
  call; no note either (the output of a command the user ran with `!`, of a slash command,
  a hook's text, an envelope Claude Code wraps whole in a tag Termote does not know yet, and a
  Codex user message or block wrapped whole in a tag, as Codex writes a `!` command's output:
  `wholeEnvelope`; the command line the user typed is their words and stays), neither a `note` entry
  nor a text part classified as one beside the user's words in a row of several blocks (the part's
  `note` flag, never sent); an entry left with no
  part is dropped. Nothing is decided per file, so a new tool of an agent is covered as it appears.
  What the agent itself writes in its reply or its thinking about a file it read is its words, and
  a view client reads it (accepted, as the terminal), as it reads an open dialog's card
  (`agent/prompt`, read off the screen) and a running subagent's description and last tool name.
  A full client's transcript is unchanged. Over a machine (`/api/machines/<id>/mux/*`) the role
  goes with the request and the machine applies its own rule: a machine running a release from
  before this rule still gives a view client the tool results it did not mark sensitive (not
  covered).
  `agent/commands` (the composer's `/` suggestions; Codex: its skills, see Codex chat; OpenCode:
  its service's lists, see OpenCode chat) returns
  only names, descriptions, argument hints (Claude Code's only, one line of at most 300 characters,
  drawn with unsafe characters marked), sources and kinds of `.claude/commands`/`.claude/skills` under the
  pane root and `commands`/`skills`
  in that config dir (for a view-only client the pane root's as Files shows them: nothing under a
  root with no repo or holding home, else only what git tracks; the narrowed list is cached apart),
  read through `os.Root` (first 8 KB per file; a file that is a symlink, under
  a denied dir or with a sensitive name is never read; every file and every dir listed is opened
  nonblocking, so a FIFO in its place never holds the cached walk), with the same
  `Sec-Fetch-Site`/`Origin` check as the files routes. A symlinked skill dir is followed only
  into that config dir, the pane root or `~/.agents/skills`. A plugin bundle in the config dir's
  `skills` (`server/agent_commands_bundles.go`: an entry, dir or link, holding
  `.claude-plugin/plugin.json` and no `SKILL.md`, as some kit installers lay it out)
  lists its `commands`/`skills` as `<manifest name>:<name>` (source `plugin`); the bundle, those two
  dirs and each skill dir in `skills` may be links into the dirs above or into a hidden dir right
  under the user's home (`~/.<kit>`, where a kit keeps its store; never `~/Documents` or another
  visible dir, whose `.md` first lines would otherwise reach a view-only client; none when home
  is a filesystem root), each opened as an `os.Root` of its own with the skip check made from
  every allowed dir and home. Only the manifest's `name` is read (a regular file of at most 1 MB,
  the `SameFile` check; a name with `:` or not a valid command name: no bundle). All bundles share
  one visit budget (5000 entries) and one cap (500 entries), at most 50 bundles; they come before
  the enabled plugins, so a bundle named like one shadows its entries (names only). Never in the
  pane root: a cloned repo cannot widen where links lead. Accepted gap, as for linked skill dirs: a
  path component swapped for a link between the containment check and `os.OpenRoot`. On Windows a directory junction
  (mount-point reparse point) there is followed like a symlinked skill dir, and every containment
  check here (allowed dirs, linked skill dirs, plugin base, `installPath`, `projectPath`) compares
  real paths from `GetFinalPathNameByHandle` (`resolveLinkedDir`; `filepath.EvalSymlinks` no longer
  resolves junctions since Go 1.23); other reparse tags are never followed, and a junction's own
  target must be a drive-letter path (not UNC, `\\?\`, `\\.\`, a volume GUID) before anything follows it.
  A resolved path not on a drive letter is refused, so an allowed dir on a UNC share or a mapped
  network drive (it resolves to UNC) no longer follows links into it. Accepted gap: a chain
  through a real symlink to a UNC path is opened by Windows before that refusal (an SMB
  connection, as the symlink path already did); creating such a symlink needs symlink privilege
  or Developer Mode. Plugin commands come from the
  plugins `installed_plugins.json` lists and `enabledPlugins` (user, project, local settings)
  turns on; an `installPath` is read only when it resolves inside `<config dir>/plugins/`
  (at most 50 plugins, JSON files capped at 1 MB)
  **`via: notification`**: `agent/answer` and `agent/message` take an optional `"via": "notification"`, which the
  desktop app sends for an answer or a reply picked in a system notification (the app reaches the server as a
  paired device with role full, never as the CLI, so `cliRequest` is false for it). Any other value is 400
  `invalid_request` (`viaOf`). The field only narrows what the request may do, so it is taken on every transport
  without a check of who sent it: a client that leaves it out has no more than the PWA has. On `agent/answer`
  it is refused with `delegated` (400), and when the `promptId` is taken (in `consumePrompt`'s check, before
  the branch of a question held for Claude Code's hook, so a refused answer keeps the id) only one option by
  its number goes (`notificationMayChoose`): of a `permission` card or a `select` with no tab row or only its own
  tab and Submit with the question's tab open (`oneQuestion`: never the Submit tab, which sends answers picked in
  the terminal), no `fields`; and of those only what the CLI may choose (`cliMayChoose`,
  `grantsChoice`, `menuStopsChoice`: 403 `answer_always_refused`). Everything else is 403 `answer_not_allowed`: a `trust`, `held`, `form`,
  `multiselect` or `unsupported` card, a wizard, `cancel`, a tab, typed text, the free-text option, "Chat about
  this", and on a card marked `cut` any option but a refusal (`noLabel`). It is a flag of its own beside
  `cli`, not folded into it: the CLI's `dialog_answer` audit line names the dialog and the option, while an
  answer from a notification writes only `notification_answer` (pane, agent, kind, the option's number,
  confirmed, by, `origin=notification`; the key is `origin` since `via` names the transport in other audit
  lines). On `agent/message` it is text alone: `replaceDraft`, `starting`, `images` or `at` with it are 400, a
  draft in the box stays 409 `input_has_draft`, one that reads as the reply too
  (`draftNever`: never taken for an earlier paste and submitted), and a first text starting with `!` after `messageParts` and
  `cleanText` is 403 `shell_refused` (`shellEscape`, as for the CLI); the audit line `notification_message` holds
  pane, chars, sent, queued, by and `origin`, never the text nor a hash of it. A server without this keeps
  ignoring the field (`decodeJSONMax` refuses no unknown field), so the app applies the same rules itself
  before it shows a button and before it sends. The card's `cut` (`AgentPrompt.Cut`) says the card may not hold
  the dialog's start or the whole command or file it asks about: a Claude Code dialog taller than the pane
  (`findCutDialog`), one whose title is not a known header (`textTitle`: its top edge may be a rule its own text
  draws) or whose edge is not known for sure (`dialogEdge`), an OpenCode body clamped to `opencodeMaxCardText`, a
  Codex approval with rows of its command left out; a Codex dialog whose top may be off the screen is
  already `unsupported`. The PWA's `permission` card with `cut` warns that it may not show everything and to check the
  terminal before accepting (`mayBePartial`, `pwa/src/components/prompt-card.tsx`), in Chat and in the overview's queue
  alike: it warns only, so the options stay as on any card and no step is added, and the text is said with the card, with each
  option that accepts and in Chat's live region. The flag is not part of what tells one dialog from another (`promptSig`),
  so an update that sets it keeps the card. `viewCard` keeps it, which says nothing of the dialog's text. `GET agent/transcript?head=1`
  answers `{agent, sessionId, cursor}` only, behind the same guards and role as the transcript: the cursor names
  the session alone, what `agent/message` checks, no entry is read (no word of the conversation sent, no
  `transcriptReads` slot taken), and a read with that cursor starts at the tail
- **Agent interrupt** (`POST /api/mux/panes/{id}/agent/interrupt` `{cursor}`,
  `server/agent_interrupt.go`): `requireMethod(POST)`, `requireWriteRole` before anything is read,
  a 1 KB body, refusals through `fail()`/`writeFailure` only (no OS or service text). The cursor
  must verify (`decodeCursor`, else `session_changed`), and its session must be the pane's, read
  again bypassing every cache (`sessionNow`); under the pane's lock (`lockPane`), Claude Code and
  Codex get exactly one `Escape`, and only when the pane is not in copy mode, the screen shows no
  dialog (`agent_blocked`: Escape is a dialog's cancel) and the agent works by its status or its
  screen (`agentWorking`, else 409 `agent_not_working`); Claude Code only while its screen also
  shows the working line (`claudeActivity` without `Background`), else 409 `agent_no_turn`: with its
  answer written and only background agents left ("Waiting for 1 background agent to finish",
  Claude Code 2.1.330) its session file stays busy and Escape stops nothing, so nothing is sent and
  the route never answers 204 for it. With no activity read at all (Claude Code 2.1.353 draws no
  line under a reply it streams, and an idle screen after a short turn draws none either), it sends
  the key only while the status says `working` and the reply right over the input box
  (`claudeReplyLineless`, the same block without the Chat view's byte cap) grows between that capture
  and a second one `agentStreamWait` (800 ms) later, or the second shows the working line
  (`claudeReplyGrowing`). Growing is text added (`replyGrew`, on the text without whitespace, box
  drawing or the `…` of a cut head): the second starts with all of the first and is longer, or the
  last 64 characters of the first are no longer the end of the second, unless both end in a table
  redrawn at another width (only a resized pane lays one out again) with no character added and
  after text that ends the same. Never a change of rows: a reply rewrapped by a resized pane,
  scrolled, cut shorter under a taller input box, or a table redrawn with its cells wrapped otherwise,
  its top rows scrolled off or not, sends nothing; a table streamed at the same width is growth.
  A reply standing still or only moved, a dialog on the second capture (`agent_blocked`) or anything else sends nothing, so a status that
  has not caught up with a turn's end never makes it answer 204; the session is read once more right before
  the key (`sameAgent`: same process, start time and session, else `session_changed`). A pane takes
  no second interrupt for 3 s (409 `interrupt_pending`, nothing sent: a second Escape opens Claude
  Code's rewind or Codex's backtrack); a key that failed does not count. OpenCode gets no key: the
  route calls its service's `POST /api/session/{id}/interrupt` (OpenCode 2.3.2), whose
  `interrupted: false` answers `agent_not_working`. It answers 204 once the key is sent, never
  waiting for the status; `agent_no_turn`'s message says the agent may only wait for background work
  or that this Claude Code version draws its working line differently, and the newest recorded
  screen of each state must parse (`TestClaudeActivityNewestScreens`), so a version that draws it
  otherwise fails a test rather than every Stop. The overview card and the Chat composer hide Stop
  while the pane only waits for background work (`background`), and `termote agents stop` follows
  the pane afterwards (exit 8 when it still works). Under `panes*`, it goes through the Machines proxy as every pane route.
- **Agent draft submit** (`POST /api/mux/panes/{id}/agent/submit-draft` `{cursor, draft}`,
  `server/agent_submit_draft.go`): the Chat composer's **Send it** on an `input_has_draft` refusal,
  which submits the user's own draft from the terminal's box as it is. `requireMethod(POST)`,
  `requireWriteRole` before anything is read, a CLI request (`cliRequest`: the local socket, Basic
  auth or another Termote's CLI) refused 403 `draft_cli_refused` (an orchestrator agent never
  submits what the user typed), a 4 KB body, refusals through `fail()`/`writeFailure` only. The
  cursor must verify (`decodeCursor`, else `session_changed`) and name the pane's session, read
  bypassing every cache (`sessionNow`); under the pane's lock (`lockPane`) exactly one `Enter` goes,
  only to Claude Code or Codex (OpenCode has no box: `input_not_ready`), idle and not in copy mode
  (`agentReady` without the queue), its screen showing no dialog (Enter is a dialog's confirm:
  `input_not_ready`) and no working line, and its box still holding the very draft the refusal showed
  (`draftPreview` of it equal to the body's `draft`, else 409 `draft_changed`, nothing sent; a box
  taller than the screen as `shownDraft` reads it, as the refusal showed it). The
  session is read once more right before the key (`sameAgent`, `agentReady`). It answers 204 once the
  box shows empty or the agent works, else 502 `draft_not_submitted`. The composer keeps the user's
  own message in its box. Under `panes*`, it goes through the Machines proxy as every pane route.
- **Codex chat**: a rollout is read only when a process whose executable is named
  `codex`, without `app-server` in its argv, holds it open for writing as a regular
  `rollout-*-<uuid>.jsonl` inside its own `CODEX_HOME/sessions` (resolved), of a user thread;
  its dev:inode (Windows: volume serial and file index) is checked again after opening. When the
  process holds several (after `/new` or `/resume`), the one read is picked among those only
  (`pickCodexRollout`: the one file on a new fd or handle, then the latest write since the last
  lookup of that process, then the previous pick; no previous lookup, several new opens or a pick
  no longer held are refused until Codex writes again, never guessed, since a message sent from
  the view goes to the file picked). Herdr's session id is trusted only when such a process holds that rollout, and
  the rollout shown is then that same process's pick (the reported id when it refuses). A pane
  Herdr says runs Codex with no such id (none before the first message after `codex resume`) is
  looked up only through the process tree under that pane's own `shell_pid`, with the same checks,
  never among all processes (`paneCodexSession`). So only
  `codex --no-daemon` has a Chat view (the shared daemon writes every pane's rollout; on Windows
  0.162.0 runs it as a child of the first TUI, refused by its `app-server` argv). On Windows (#295; psmux, Herdr) the holder comes from the system handle table
  (`NtQuerySystemInformation`, one query cached 1 s, `server/agent_proc_handles_windows.go`):
  only File handles with write or append access (Codex opens its rollout append-only) of a
  `codex` process the server's user can open with `PROCESS_DUP_HANDLE` and whose token's user SID
  is the server's own (`isServerUser`, checked before any `DuplicateHandle`, as Linux relies on
  `/proc`'s owner check; another user's process under the pane is skipped even where an
  administrator's server could open it) are duplicated, with
  `FILE_READ_ATTRIBUTES` only, never read or written and always closed; only a disk file on a
  drive letter with an identity counts (no UNC path is ever stat'ed), never `NtQueryObject`; one
  kept must still allow writing in a table read after the duplicate (the cached one can be 1 s
  old; the kernel hides the object addresses that would tie the two), and a listing past 2 s
  gives nothing (logged once; no other starts while one is stuck). The argv comes from
  `NtQueryInformationProcess` (command line class) and `CODEX_HOME` from its PEB environment block
  under the same rules as `CLAUDE_CONFIG_DIR` above (else the server user's `%USERPROFILE%\.codex`),
  so another user's Codex has no Chat view, nor (expected, not checked live) an elevated one. On tmux
  and psmux a turn the rollout left open reads as idle only when it started more than 5 s before the holding
  process did (`codexStatus`), never on a start time that cannot be told (a Codex older than the server
  among them), nor because the wall clock was set while Codex ran (`bootClock`): a running turn shown as idle is
  worse than an ended one shown as working. Accepted gap: a clock set and set again between two
  lookups of the pane is not seen. `message` and `answer` write under the Claude Code rules: the
  pane lock (keyed by the pane address alone), then the process, session, rollout (path and
  dev:inode) and screen read again right before each write. A message is pasted (bracketed)
  only onto an empty composer with status idle/done/working (status working, or a working line
  above it right before the key, looked for above the queued messages, submits with Tab: queued
  for after the turn), and must show in the
  composer (`[Pasted Content N chars]` over 1000 characters) before Enter. psmux sends Chat
  messages: its `paste-buffer -b` finds no buffer (3.3.8), so `Paste` there types the bracketed
  paste (`ESC[200~` … `ESC[201~`, LF sent as CR) as hex bytes through `send-keys -H -t <exact
  target>`, in chunks of at most 4096 bytes cut at rune starts (`send-keys -l` turns a line break
  into the text `\n`); a chunk failing after the first, or the first cut short by the deadline,
  is followed by a best-effort end marker, never split across chunks. Accepted gap: unlike tmux's
  single paste-buffer write, psmux types the paste in up to 5 `send-keys` calls (about 0.2 s
  each), so stream input from another device can land inside it, and an agent exiting between
  chunks leaves the rest typed into the shell.
  The wait for the text to show after its paste is 2 s + 6 ms a character, at most 30 s, for
  Codex and for every agent on psmux (Claude Code on tmux and Herdr: 2 s), still polling. Past
  it, the poll goes on only while the box's draft changed within the last 2 s, up to 2 s + 20 ms
  a character (16 KB: about 330 s): a paste still arriving is waited for, the pane lock held, and a
  stalled one is refused 409 `paste_not_confirmed` as before (#410). The message route's budget
  and read deadline grow with that limit. An approval dialog
  (run a command, make edits) is answerable only on Herdr, where Herdr reports the agent
  blocked: the option goes as its digit, Cancel as Escape. On tmux the rollout records no
  approval request, so `prompt` answers `unsupported` with no options or `promptId`
  (`AgentSession.DialogsReadOnly`), as it does for any other Codex dialog. The screen reader
  (`server/agent_codex_prompt.go`) takes an approval's options only from the rows right above its
  footer, up to the first blank one, numbered from 1 with no gap (`codexOptions`,
  `TestCodexApprovalNumberedCommand`), never takes text the model printed above the composer for a
  dialog, and reads a card as read only when another approval title is anywhere above its own
  (`codexDialogTopShown`), one quoted in an earlier history cell aside, or when rows of text, or more blank rows
  than Codex draws, lead from its title to the screen's top. Codex before 0.148.0 leaves characters of its last
  drawing in the first column and between words when the pane shrinks: such a row starts no history cell
  (`codexLeftover`), and a title wrapped or with anything in its blanks still counts (`codexTitleRow`,
  `TestCodexApprovalWithTwoTitlesIsReadOnly`): Codex draws every letter of it, so only a row with another letter in a
  letter's place is other text (`TestCodexTitleRow`, `TestCodexApprovalUnderAnEarlierQuestion`). A card whose command Codex shortened (`[… N lines]`, up to 0.155.1) is
  marked `cut` (`TestCodexApprovalWithRowsLeftOutIsCut`). A list,
  picker or other dialog screen (`/model` and its effort step, a rate-limit or new-model prompt: a
  selected numbered `› N.` row, the options after it numbered on, and a footer of key hints like
  `enter select · esc back` or `enter/esc confirm · ^c quit` as the last row or two; herdr draws
  the row in colours, not reverse video) reads as a read-only dialog, never as a composer draft,
  so `/model` is confirmed submitted and a message onto an open dialog gets 409
  `input_not_ready`. A typed draft such as `1. foo` has the composer's hint rows under it, never
  such a footer, and stays a draft.
  `commands` (`server/agent_commands_codex.go`) lists skills only, suggested after `$` at the
  start of any word (`/` offers Codex 0.162.0's built-ins from the PWA's static list, `/exit` and
  `/logout` confirmed; a message ending with `$name` is sent with a trailing space, else Codex's
  own list takes the Enter), as Codex 0.164.0 loads them. The roots: `.codex/skills` and
  `.agents/skills` of the pane root and, when the root is a repo holding the pane's directory
  (`filesRoot.Dir`, settled with the root), of each dir down to it, at most 32, none at or below
  a `.git` or inside the repo's git dir, each opened through an `os.Root` of the root and refused
  when it resolves outside it (`project`; Codex's trust is not looked at, it does not gate
  skills); `CODEX_HOME/skills` and `~/.agents/skills` (`user`); `CODEX_HOME/skills/.system`
  (unless `[skills.bundled] enabled = false`) and `/etc/codex/skills` (`system`). A project dir
  that resolves to a user one is read once, as the user's. Each root is walked breadth first
  (`walkCodexSkills`, `server/agent_commands_codex_walk.go`): a `SKILL.md` regular file at most
  6 dirs down (the root's own too), hidden dirs and anything the files routes' skip refuses left
  out, a dir of more than 4096 entries skipped whole; at most 2000 dirs and 20000 entries per
  root (every project root sharing one budget, every plugin a budget of its own), 64 followed
  links per walk, 2000 skills per reply, and 2 s for the whole listing, which then returns what
  it read. A symlinked dir (a Windows junction too, with the Windows rules above) is followed,
  through an `os.Root` of its target, only into the dirs of its own scope (the pane root; the two
  user dirs; `/etc/codex/skills`; a plugin's dir), never into `CODEX_HOME/plugins` or
  `CODEX_HOME/skills/.system` nor to a target behind a hidden dir, never twice; the system root
  follows none. Only the first 8 KB of a `SKILL.md` is read (no file symlink, the `SameFile`
  check); a skill without Codex's front matter (`---` lines, a description) is left out. A plugin
  manifest above a skill (`.codex-plugin`/`.claude-plugin`/`.cursor-plugin/plugin.json`, a real
  dir and a regular file of at most 1 MB, through the same `os.Root`) names it `<plugin>:<skill>`;
  above the root, it is looked for no higher than the dir the root belongs to (the pane root,
  home, `CODEX_HOME`, `/etc/codex`). Plugin skills (`plugin`,
  `server/agent_commands_codex_plugins.go`): only the plugins `CODEX_HOME/config.toml` enables,
  every `openai-*` marketplace left out. `config.toml` is opened nonblocking, a regular file of
  at most 1 MB, a symlink allowed, decoded with `BurntSushi/toml` into plain values whose keys
  are matched exactly, as serde does (`Enabled` is not `enabled`); a file that does not decode,
  `[features] plugins = false` or a plugin entry of the wrong type → no plugin. Keys are checked
  as `validate_plugin_segment`; the install is a version dir under the resolved
  `CODEX_HOME/plugins/cache/<marketplace>/<name>` that is a real directory (no symlink, no
  junction), resolves inside the cache, and whose listing did not fill the 5000-entry visit
  budget shared by every plugin's listing; its manifest is read through an `os.Root` of it, never
  through a symlink (a symlinked manifest or manifest dir ends the search: no skill), with the
  skip, a 1 MB cap and the `SameFile` check, its keys matched exactly (a Legacy manifest naming a
  key twice is refused); manifest `skills` paths start with `./`, have no `..`, are not absolute
  and stay inside the plugin (sorted, deduplicated, at most 8); a Legacy plugin's are walked 6
  dirs down without nested manifests, an Agent Plugin's one level; at most 50 plugins. Names must
  be `[A-Za-z0-9_:-]`, at most 64 runes before the namespace and 129 with it. `[[skills.config]]`
  (at most 1000 entries, else none applies; any value of the wrong type → none applies) turns
  skills off by name or by `SKILL.md` path, before names are deduplicated; a rule's path is
  expanded (`~`, relative to `config.toml`'s dir), cleaned, and its links resolved only when it
  lies in a dir listed here, never opened. A skill named as a plugin's is left out. Nothing from
  `config.toml` or a manifest but these names and the skills' descriptions leaves the server,
  and their errors are not returned. Custom prompts (gone from Codex), the project's
  `.codex/config.toml`, profiles, `-c`, `project_root_markers` and `agents/openai.yaml` are not
  read
- **Startup trust dialogs** (`POST /api/mux/panes/{id}/agent/answer` on a `trust` card): three dialogs
  an agent opens as it starts are answerable: Claude Code's folder trust (`claudeTrustDialog`, header
  one of `claudeTrustTitles`: `Accessing workspace:` up to 2.1.341, from 2.1.355 `Trust this folder?` or, in a
  folder of a repository below its root, `Trust this repository?`; its two unnumbered options `No, exit` and
  `Yes, I trust this folder` (in a folder of a repository, 2.1.341: `Yes, I trust this folder and its repository`,
  2.1.355: `Yes, I trust this repository`; `server/testdata/claude/screens/2.1.355-trust-*.txt`) as the last rows before the
  `Enter to confirm · Esc to cancel` footer, from 2.1.341 in lower case (`isLowerFooter`: hints alone joined by
  middle dots, the last `esc to cancel`), one under
  `❯`), and two of Codex 0.172.0 (`findCodexTrustDialog`, `codexTrustForms`; the title first of the indented rows
  above the options, the options numbered in order right above the footer as the last row with text, one under
  `›`): its hooks review (title `Hooks need review`, options
  `Review hooks`, `Trust all and continue`, `Continue without trusting (hooks won't run)`, footer
  `enter confirm · esc skip`, the second trusting) and its folder access (title `Folder access`, options
  `Trust and continue`, `Back to Agent Command Center`, footer `enter continue · esc back`, the first trusting),
  and Claude Code's Bypass Permissions warning (`claudeBypassDialog`, 2.1.346: the title
  `WARNING: Claude Code running in Bypass Permissions mode`, its wrapped rows joined up to the first blank row,
  the two unnumbered options `No, exit` and `Yes, I accept` as the last rows before the same footer, the second
  granting; `server/testdata/claude/screens/2.1.346-bypass-*.txt`, `TestClaudeBypassDialogGrants`), which a start
  in the `bypass` mode opens unless the user's settings skip it (Starting an agent).
  Only these exact titles, labels, order and footers read as `trust`; anything else under those footers stays a
  read-only card. The agent's status says nothing of them (Claude Code has written no session file
  yet; Codex on tmux never reports a dialog, `DialogsReadOnly`), so for a `trust` card alone the
  screen decides (`statusAllows`, for a proven agent too, such as a resumed Codex on tmux): its
  footer is the last row, so no composer is under it and text the model printed cannot pass for one. They open before the agent has a session, so the pane's
  agent is then a starting one (`AgentSession.Starting`, empty ID), returned only by
  `startingAgentLocator` (`StartingAgent`, `StartingAgentNow`) and never by `AgentSession`: the ID
  gate of `agentAPI.session` stays for the transcript, usage, overview, jobs and every write. On tmux
  a starting Claude Code is a process whose argv[0] is `claude` (`isClaudeArgv0`), whose config dir
  is readable and holds no session file for it, with a known start time (`claudeStartingOf`; a
  session file of its own but unproven, another start time or pid namespace, makes it neither), in
  the foreground (`startingForeground`: a background `claude -p` or `claude mcp serve` shows no
  dialog), kept by the walk only when it meets no proven agent, and never turned into a session
  (`sessionOfProc` refuses it: the next walk proves the process, pid namespace and argv included); a starting Codex is a proven Codex process
  (`codexProcOf`) holding no rollout of its CODEX_HOME open at all, even only to read it
  (`codexHoldsRollout`, `procOpenFiles`; on Windows only handles open for writing are seen); on Herdr it is the Claude Code or Codex Herdr names in a pane
  where `AgentSession` finds no session; on herdr-core it is found as on tmux, by `findStartingSession(Now)` under
  the terminal's own pid only, and only when `AgentSession` finds no session there (Codex reports no 7501 status,
  so the process walk is the signal, never the terminal's report). The tmux snapshot reports it (status `unknown`) so the Chat
  is offered. For it `prompt` reads the screen and answers only a `trust` card, else no dialog,
  with no activity, suggestion or queue (`startingPrompt`); `answer` alone takes it under the pane's
  lock (`lockPaneFor`) and re-reads it fresh (`sessionNowFor`, a `findStartingSessionNow` walk with the
  process in the foreground) only for a `trust` record, the same process (`sameAgent`: PID and start
  time) as when the card was read. `interrupt`, `submit-draft` and the rest call `sessionNow`, which
  never returns a starting agent, so nothing else is sent to it, but for one message: `message` with
  `starting: true` (`startingSend`, `server/agent_input_starting.go`), the first message of a Codex,
  which has no session until it takes one. That body carries no cursor, image or `replaceDraft` (400
  `invalid_request`); the pane's lock is taken as `answer` takes it, and the agent is read fresh
  (`sessionNowFor`) at the screen check, right before the one paste and right before Enter: a session
  found then is 409 `session_changed` (the client sends again with its cursor), a starting agent that is
  not Codex, or a pane in copy mode, is 409 `input_not_ready`, and another process (`sameAgent`, PID and
  start time) before the paste is `session_changed`, before Enter `delivered_not_submitted` (the text
  stays in the box). Only an empty composer takes the text: a dialog on the screen (a `trust` card,
  hooks to review, an update to take, any card) is `input_not_ready`, read again right before the paste,
  and a draft is `input_has_draft`, never cleared. The CLI's `!` refusal (`shell_refused`) and its audit
  line (with `starting`) apply as to any message. A start from the
  Chat (`agent/start`) reads such an agent showing its trust dialog as `blocked` (`trustWaits`: the
  starting agent of that kind and a `trust` card on its screen; Herdr reports its own `blocked`), and
  the PWA then stays in the Chat when the prompt route returns a `trust` card, else opens the terminal. The option is reached with Up or Down one row at a time,
  each seen on the screen with the pointer there on the same dialog before the next key
  (`arrowSelect`, `movePointer`), then Enter: Claude Code takes no digit there, and Codex picks some
  options at once on their digit and only moves to others. The option that trusts (`grants`: the
  folder, every listed hook, which then run outside Codex's sandbox) is asked again in the PWA
  before it is sent (`chat.prompt.trustConfirm`); the CLI, Basic auth and the bridge never choose it
  (403 `answer_always_refused`, `grantsChoice`, checked when the `promptId` is taken), and a
  delegation grant never answers a `trust` card (only `permission`). The view-only role gets no
  `promptId` and is refused by `requireWriteRole`. Every answer to a `trust` card, from any client,
  writes an `audit: dialog_answer` line with the option chosen
- **Held messages from another session** (`server/agent_claude_held.go`, `GET .../agent/prompt`,
  `POST .../agent/answer` on a `held` card): the dialog Claude Code (2.1.358) opens for a message another session
  sent and it does not deliver by itself. The sender's name and the message are **another agent's words**: nothing in
  them may pass for an option, an edge, the footer or an input box. So the dialog is read before the input box and
  every other dialog (`findHeldDialog` first in `readClaudeScreen`: a message can draw `───`, `❯`, `───` close
  enough to the bottom to read as an empty box), and from its edges in: its footer as the last rows (its own hint
  `to always deliver ›`, wrapped or not, or any dialog footer over its two options), then the two unnumbered options
  by their exact words as the last rows above it, exactly one under `❯`, then the nearest rule at column 0 as its
  top, its exact title, and the row `Message body (this is what will be delivered):` right above the message, which
  lies between the only two rows of the dialog at column 0, both dashed. Claude Code indents every row of text, so
  any other row at column 0, or another count of dashed ones, makes it not whole. One not read whole (its top above
  the screen, a count of rows scrolled, other words) is an `unsupported` card with the title alone, never handed to
  the other parsers, which would take a `Do you want …? 1. Yes` in the message for a permission dialog
  (`TestReadHeldMessageForged`, `TestReadHeldMessageNotWhole`; `server/testdata/claude/screens/2.1.358-held-message-*.txt`).
  The reason it is held is shown as Claude Code's only when it is one of `heldReasons`; any other paragraph stays with
  the sender's words. The PWA shows sender and message as plain text (`visibleUnsafe`), each under its own label,
  and says when Claude Code shows only a part of a message it delivers whole (`truncated`, `cut`); delivering waits
  until the body was read whole, as a permission's options do.
  **Only the user delivers.** Option 2 carries `grants` and is refused, when the `promptId` is taken and before any
  key, to every client but a browser signed in with the password or as a full paired device, here or on the Termote
  that forwards it (`mayDeliver`, the rule of `canGrant`; 403 `answer_always_refused`): so not the CLI, Basic auth,
  another Termote's CLI, nor a server without sign-in, which cannot tell its user from an agent
  (`TestHeldMessageDeliverIsTheUsers`); the PWA then offers only the refusal (`held.deliver`). A process of the same
  OS user can still type in the pane itself: an accepted gap, as for `canGrant`. Refusing and `cancel` are taken from any
  full client. A grant (`--delegated`) and a notification never answer it, the refusal included
  (`TestHeldMessageOtherAnswers`). The CLI gets neither the message nor its sender (`heldFor`), also in the
  dialog a refusal carries (`heldFailure`, `TestDelegatedAnswerHidesHeld`), since an agent that reads them there has
  had the message delivered; a view-only device gets the title alone (`viewCard`), and the overview's summary, an
  alert and an `audit:` line never hold them. Always delivering is offered nowhere: not the footer's shortcut, and a
  dialog titled `Always deliver …`, which that shortcut opens, is `unsupported` whatever its options
  (`notAlwaysDeliver`, `TestAlwaysDeliverNeverAnswered`). The options are reached with the arrows, as a trust
  dialog's (`arrowSelect`). Claude Code's status stays idle or done, so the screen decides: the card is answerable
  whatever the status (`statusAllows`: its footer is the last row, with no composer under it), and the agent is
  `blocked` as for a menu (`screenOnly`, `menuBlocked`, read whole or not, `TestSnapshotHeldBlocked`). Every answer, from any client,
  is an `audit: dialog_answer` line with the option's fixed label.
  **The same message sent twice** opens a second dialog that reads the same as soon as the first is answered, and
  Claude Code writes nothing when one is refused, so the second is not told from the first still open. An answer after
  which the same dialog shows is never called confirmed, delivered ones included (the pointer back on the first option
  is no proof: anyone can move it in the terminal): 502 `held_same_dialog`, which says both, and `confirmed="false"` in
  the audit. No tap answers both: the `promptId` is single use, and the dialog on screen gets a new one only
  `agentAnsweredHold` after the first answer (`TestHeldMessageSameAgain`, `TestHeldMessageSameAgainAnswered`)
- **OpenCode service client** (`server/agent_opencode_client.go`): Termote reads OpenCode 2.x
  only through the user's own background service, never `opencode.db`, the TUI's screen or the
  `opencode` CLI (`opencode api` and the TUI start the service when none runs; Termote never
  starts one). Where it listens is read from `$XDG_STATE_HOME/opencode/service.json` of the server
  user (else `~/.local/state/opencode/service.json`), at most 64 KB; its `url` must be
  `http://<loopback IP>:<port>` with no user, path, query or fragment (a name such as `localhost`
  is refused, never resolved), else no request is made. The password goes only into the
  `Authorization: Basic opencode:<password>` header of requests to that address: never into argv,
  a log, an `audit:` line, an error or a reply. Before a byte is sent on a new connection, the
  socket at the other end must belong to the server's own user (`peerOwner`, the tables the
  local-user check reads; waits up to 100 ms for the service to accept), so a port another user
  took after the service died never gets the password; macOS cannot tell a socket's owner and
  skips this (accepted gap). The HTTP client follows no redirect and uses no proxy. The service
  counts only when `/api/info` answers with the pid and version the file names and a version of
  at least 2.0.0 (kept 30 s; a 401 or 403, or a connection to it that fails (refused, timed out
  dialing, or its port now another user's), drops it at once so a restarted service's new port and
  password are read; another HTTP error (a 404, a 5xx, a reply over its limit) keeps it; a failed
  check is repeated at most every 2 s). Every reply is read up to a limit (1 MB, a page of
  messages 24 MB, one message read alone for its images, or the Chat view's page of one message
  after a larger page was over 24 MB, 72 MB (five images of 10 MB as base64; at most two such
  page reads at once), the list of models 8 MB; every reply allowed over 1 MB, whatever asks for it,
  is read and decoded at most four at once, `opencodeLargeReads`, a read waiting for a slot giving up
  with its context before it sends anything) and decoded into the fields used (of
  `/api/model` only `providerID`, `id` and `limit.context`); the service's own text (its error bodies,
  `/api/info`'s hostname, `/api/model`'s provider settings with their API keys) never reaches a
  client or a log. The usage reads (see Agent usage and cost in [`agents.md`](agents.md)) and the files a session touched (see
  Files a session touched in [`agents.md`](agents.md)) go the same way. Writes (a message, a command, a permission or form reply, a form's cancel, a fork) go the same
  way, with the same header and checks, a JSON body Termote builds itself and at most 15 s; their
  reply is drained up to 64 KB, never decoded or logged, except a fork's, read up to 1 MB for the
  new session's `id` only. Errors reach the client as `transcript not
  found`, `no agent session`, or for a write a code only (`agent_unavailable` 502,
  `input_not_ready`, `prompt_expired`, `invalid_choice`); the service's error is logged without
  its body.
- **OpenCode chat**: the session of a pane is the `--session`/`-s` id of the OpenCode TUI process
  found under the pane's shell (executable named `opencode`, argv not a subcommand, not
  `--standalone` or `--server`), or on Herdr the id Herdr's OpenCode integration reported for the
  pane, else that TUI's `--session` found under the pane's shell through `pane.process_info` (as
  for Codex; a TUI Termote starts or resumes always has one), or on herdr-core, for a TUI without
  `--session`, the session its 7501 records reported (untrusted: bound to that TUI process and confirmed by the
  service to exist in the pane's folder before anything is read; see herdr-core in [mux](mux.md)); never one a
  client names. The id must match `^ses[A-Za-z0-9_]{1,64}$` and goes into a
  service URL path only after that check; message, permission and form ids are kept only when
  they match `msg_`/`per_`/`frm_` plus up to 64 alphanumerics (a message id `_` too: a fork's copies end in `_<n>`), and a pending request only when its
  `sessionID` is the pane's session. A TUI without such an id, or with no usable service, is
  shown as OpenCode with status `unknown` and every `agent/*` route answers 404. The status comes
  from one shared `/api/session/active` read and the session's pending permissions and forms
  (500 ms caches); on Herdr it is Herdr's, the service only checking a `blocked`
  (`herdrOpencodeStatus`: kept while the session or a subagent of it waits, or when the service
  cannot tell). Only settled messages are sent (an open answer, compaction or `!` command is
  held until an `idle` message follows it), since the client appends rows; a page over 24 MB is
  asked again with fewer messages, down to one message, read up to 72 MB; a cursor read then asks
  the older pages with as few, at most 175 messages in 16 requests, and for 30 s starts that
  session's next cursor reads with one message. A read has 4 s in all. A turn that did not succeed is a note (`Interrupted`, or `Turn
  failed` with the error's `message` on one line, at most 200 bytes); the provider's raw response
  body in that error is never read. Cursors are the signed `agentCursor`: a forward one names the last message sent
  (`oc:`), a before one carries the service's own page cursor (`ocb:`, at most 1 KB), so a client
  never makes the server pass its own words to the service; a cursor of another session starts
  over. A view-only client gets `viewTranscript` as for Claude Code (no tool call, no note,
  compaction summaries as `Context compacted`, and no text of a user message: OpenCode stores a
  custom command's expanded template, with the output of every `` !`cmd` `` it ran, as the user's
  text and marks nothing, so a view-only client sees only a user message's images). Writes never send a key to the pane: `message` is
  `POST /api/session/{id}/prompt` with `delivery: "queue"` (OpenCode's default `steer` would put it
  into the running turn; 202 while the session works or waits on a dialog), to the session read
  again right before the write (`sessionNow`, no cache), and only when it is the session of the
  client's signed cursor (else 409 `session_changed`); a session not yet made (a `--session` id
  before the TUI's first message) is 409 `input_not_ready`. Its images are only the server's own
  uploads (`imagePaths`, an id, never a path), read up to 10 MB each and sent inline as `data:`
  URIs of the type their extension names; the text goes without them, the white space where each
  was made one space (a line break or a blank line when it held them), and a `/name` before the
  first image is read from that same text (a message of images only, with empty text, is taken by
  OpenCode 2.3.0). A message whose text before any image starts with `/name` reads the session's
  directory (`GET /api/session/{id}`) and `command.list` for it again right before the write (no
  cache), and is `POST /api/session/{id}/command` (`name`, the rest of the message as `text`,
  `delivery: "queue"`, its images) only when that list holds the name; any other `/name`, and a
  listed one the service then answers 404 for, is a prompt with the message as its text. Each
  `@name` word (at the start or after a space) whose id is in `skill.list`, read the same way,
  attaches that skill by id (`skills: [{id, mention}]`, each once, at most 16); OpenCode reads the
  skill's file itself. A command list that cannot be read (a 404 included) is 502
  `agent_unavailable` with nothing sent; a skill list that cannot be read attaches no skill and the
  message still goes (`@` also names people, files and addresses). Spaces around `/name` and
  `@name` include Unicode ones, as the PWA reads them.
  `agent/commands` for an OpenCode pane is those two lists for the session's directory (500 each at
  most, 5 s cache per session, no file opened): names checked as Claude Code's, descriptions on one
  line cut to 200 runes, and for a skill a source from its `path` (`system` for `skill://`,
  `project` under the session's directory, else `user`). `skill.list` carries each skill's whole
  file (`content`, up to 16 MB in all): it is not a decoded field, and neither it nor a `path`
  reaches a client or a log. A view-only client gets an empty list without the service being asked;
  a session not made yet, or a list that fails, is an empty list too. The `prompt` card is the first pending permission
  (title `Allow <action>?`, its resources as the body, cut to 4 KB, the options once, always (with
  the patterns it saves) and reject; `action`, the permission's action cut to 1 KB, lets the PWA
  word the title and options in its language and is shown with `visibleUnsafe`) or else the first form; a view-only client gets it as `viewCard`
  makes it (no `promptId`, body or options; a form's fields by title only). A form's card carries its fields (string, number, integer, boolean, multiselect; a
  hidden one is left out, OpenCode fills it); one with a link to open (`external`), a field of
  another kind, a key with a control character or `__proto__`, an option value no answer could
  send back (over 1 KB or with a control character), a condition (`when`) on a field the card
  leaves out, over 32 fields or 64 options is `unsupported` (answered in the terminal); a default
  no answer could send back is dropped. `question` (the form's `metadata.kind` is `question`, OpenCode's
  question tool) only sets how the PWA lays the card out; its answer is checked as any form's. Every title, label and description on the card is cut to
  1 KB and shown with `visibleUnsafe`. `answer` takes the single-use `promptId` as for Claude Code, re-reads the pane's
  session (another one: 409 `target_changed`), then the session's own pending list: a request no
  longer in it (answered in the terminal, or of another session) is 409 `prompt_expired` with no
  reply sent. A permission takes an option's number (`"cancel"` rejects it); a form takes
  `{"answer": {...}}` (`"cancel"` deletes it), each value checked against its field before
  anything is sent: a field of the card (none other, no hidden one), of its type (never `null`; an integer
  whole, numbers finite and within the field's bounds, a multiselect a list within its item
  bounds), an option unless the field takes other text, and every string at most 1 KB with no
  control character (`invalid_text`, `text_too_long`); a required field without its conditions
  (`when`) must be there. The answer's body is at most 64 KB. An answer OpenCode refuses (400) is 400
  `invalid_choice`, and its `promptId` is made usable again (nothing was taken) unless a poll
  meanwhile issued another id for the same request; OpenCode's 404 or 409 is `prompt_expired`. A
  message OpenCode refuses (400) is 400 `invalid_request`. While a turn runs the working line is the time since the session's
  `time.busy`, `thinking` when the open answer ends in reasoning, and the provider error OpenCode
  retries after: the attempt and the error's `message` on one line, at most 80 bytes, never its
  response body.
- **Claude Code questions through its hook** (`POST /api/mux/claude-hook`, `GET /api/mux/claude-hook/state`,
  `POST /api/mux/claude-hook/settings` `{enabled, dirs?}`, `termote claude-hook`; `server/claude_hook*.go`,
  `server/agent_claude_hook_card.go`, `server/cli_claude_hook.go`): the hook route answers 404 anywhere but the local
  socket (so never over TCP, the bridge or the desktop socket, and the machine proxy never forwards it: only
  `claude-hook/state` and `claude-hook/settings` are on `machineRouteRe`), takes POST only (`requireWriteRole`,
  `writeGuard` as every write) and a body of at most 64 KiB. It answers `{}`, no decision, at once unless the event's
  `session_id` is a UUID and its `transcript_path` lies inside a Claude config dir the hook is installed in (as given
  or with symlinks resolved, `installedFor`). A `PermissionRequest` is held only for `AskUserQuestion` with 1-4
  questions, each with its words (unique among them, at most 4 KiB, valid UTF-8, header likewise) and 2-4 options
  with unique non-empty labels (label and description at most 4 KiB, preview 16 KiB), and no `answers` already in
  its input (`claudeQuestionsOf`); and only when exactly one pane of the snapshot whose agent is Claude Code runs that
  session (`claudeHookPane`, every such pane, no cap; the pane's own `AgentSession.ID`; no pane or two: no decision; the pane's environment
  variables are never read), at most 8 per pane. A held request is released, answering `{}`, when the hook's
  connection closes (Claude Code killed it: Esc, its timeout), a `PostToolUse` of `AskUserQuestion` comes with the
  same session and questions (answered in the terminal: its answers are kept 30 s), a `Stop` of the session comes,
  the pane runs another session when the card is read, `claudeHookMaxAge` (24 h, the hook's timeout) passes, or the
  server shuts down; the read deadline of a held request is that age plus a minute. An audit line
  `claude_hook_question` names the pane, the number of questions and the peer pid, never their text. The command
  never loads the config (the port is read with `lightSavedPort`, the password hash is never parsed), reaches only the
  local socket within 200 ms through `dialLocalServer` (which checks the server end's owner) and never falls back to
  TCP; it reads at most 64 KiB of stdin, prints only an object whose `hookSpecificOutput.hookEventName` is
  `PermissionRequest` with a `decision` of `behavior` `allow` (`claudeHookDecisionOK`), and otherwise prints nothing
  and exits 0, as it does on SIGTERM, SIGHUP, SIGINT or once its parent (Claude Code) is gone: its parent pid
  changes (Unix), or the handle to the parent it opened at start with `SYNCHRONIZE` is signalled (Windows, where the
  parent pid never changes; a parent it cannot open, or created after the hook, a reused pid, counts as gone). While a request is held for a pane
  whose session is the request's and whose status says a dialog is open (`dialogStatus`), `GET agent/prompt` gives a
  card built only from the request's JSON, never from the screen (`claudeHookCard`: one question a `select` or
  `multiselect` card with the typed row, several a `form` with `custom` and `notes`), unless the screen shows a
  tool's permission or the folder's trust dialog, which keeps its own card; for `agentAnsweredHold` after an answer
  through the hook the screen's question is no card (`justDecided`); its texts shown with
  `visibleUnsafe`; a view-only client gets it as `viewCard` makes it. The answer goes through `agent/answer`
  (`requireWriteRole`, a single-use `promptId` whose signature holds the request's id and its ticks; a tick drops every
  other id for the ticks before); no key is sent to the pane. The pane's session is read again first (another: the request is released, 409 `target_changed`); a
  request already released is 409 `prompt_answered_elsewhere` when a `PostToolUse` reported its answers, else
  `prompt_expired`. A delegated answer to the card is refused as `unparsed` before the screen is read
  (`promptHeldQuestion`). A choice is an option's number within the question, `"next"`, typed text or a form answer whose
  values are the request's own labels or at most one typed text per question; typed text and notes are not blank,
  at most 1 KB and without a control character but a newline; every question of a form is answered and its notes
  name only its questions. The decision's `updatedInput` is the request's `tool_input` verbatim plus `answers` keyed
  by each question's exact words (a multiSelect one: the labels picked in option order, then the typed text, joined
  by `,`) and `annotations` only for a note or a picked option's preview. A `PostToolUse` whose answers differ from
  the ones sent, within `agentConfirmWait`, is 409 `prompt_answered_elsewhere`. Cancel releases the request; the
  terminal keeps its dialog. Permission dialogs never go through the hook. `claude-hook/state` (GET, same-site,
  `no-store`) names dirs by path only to a client `planMaySee` allows; `claude-hook/settings` (4 KiB) turns the hook
  on, in the default Claude config dir and in the pane dirs the request names by key (never by path), only from a
  browser signed in here or through another Termote (`planMayChange`, else 403 `claude_hook_browser_only`), and off
  from any full client; an audit line `claude_hook` names whether it was turned on, the number of dirs, who and how,
  never a path or the command. Installing needs a native server (`claude_hook_native_only`), a release,
  Homebrew or checkout install (`settingsMayRunExe`: not a container's or a binary copied by hand, whose path may move;
  `claude_hook_unstable_install`) and, to turn it on, `claude --version` of the `claude` on the
  server's PATH saying 2.1.330 or later (`claude_hook_old_claude`, `claudeHookMinVersion`: an older one may run the
  command without its args), and is refused when an administrator's `managed-settings.json`
  sets `hooks`, `disableAllHooks` or `allowManagedHooksOnly` (`claude_hook_managed`); it changes only the `hooks` key
  of `settings.json` through `editClaudeSettingsKey` (the other keys and their order kept, a symlink's target
  written, a racing writer retried 3 times, `claude_hook_busy`, the first file kept once as
  `settings.json.termote-bak`), adding in exec form (`command` the stable executable, `args` `["claude-hook"]`, no
  shell; on Windows, whose launcher is a `.cmd` that exec form cannot spawn, `shell` `powershell` running
  `& '<exe>' claude-hook; exit $LASTEXITCODE` with the path single-quoted by `psQuote`) one entry to each of `PermissionRequest` and `PostToolUse` (matcher `^AskUserQuestion$`) and `Stop`, and
  skips an event that already runs this install's hook (`runsHook`: `command` the stable executable or the same
  file, `args` `["claude-hook"]`; on Windows exactly that PowerShell command; another program called termote is not taken for it; an entry the manifest lists for an event it adds again, such as an older Windows exec-form one, is replaced). `<stateDir>/claude-hook/manifest.json` records each entry added,
  and whether `hooks` existed, before `settings.json` is written, and is put back when that write fails. Turning it off and `termote uninstall` remove only
  the entries equal to those the manifest lists (an entry the user changed stays), drop an event's array left empty,
  and drop `hooks` only when it did not exist before. The copy `settings.json.termote-bak` goes with the last of
  Termote's changes there: removing the hook's entries deletes it once the status line's manifest no longer lists the
  dir, and putting the status line back deletes it once the hook's manifest does not (`statuslineLists`,
  `claudeHookLists`).
