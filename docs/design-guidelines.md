# Design Guidelines

The logo, its colours and where each asset goes: [brand-identity.md](brand-identity.md).

## Interface Styles and Tokens

Three interface styles (Neutral, the default; Terminal; Native) are chosen in Settings →
Appearance and applied at once. The style is independent of the color mode (light, dark, system),
which is set in the same place.

Why tokens: every component takes its colours, radii, fonts and motion from one semantic set, so
a new style or theme is a new token block, not a component change.

- Owner: `pwa/src/index.css`. One `--tm-*` block per style, each with a light and a dark set;
  `@theme inline` maps them to the Tailwind names (`bg-surface`, `text-fg-muted`,
  `rounded-control`, ...). Components use those names, never raw `--tm-*` values or hard-coded
  colours.
- Selection: `data-ui-style` on `<html>` plus the `dark` class. Neutral applies when the
  attribute is missing or unknown. The style list and the fallback live in `pwa/src/ui-style.ts`.
- No flash: an inline script in `pwa/index.html` sets `data-ui-style` before the app runs. It
  duplicates `resolveUiStyle`; `pwa/src/theme-tokens.test.ts` keeps the two in step.
- Where the styles differ structurally, use the `ui-terminal:`, `ui-native:` and `ui-neutral:`
  variants, and keep them to a few classes per component.
- The terminal background (`bg-term`), `<body>`, the `theme-color` meta tag and the manifest
  follow the tokens (`syncThemeColor` in `ui-style.ts`).

### Accent color

The accent color (Settings → Appearance → Accent color, setting `uiAccent`) is a second axis,
independent of the style the way the color mode is. "Follow style" (`auto`, the default) sets nothing
and keeps the accent of the mode's color theme, or the style's own where the mode has no theme; each
of the seven colors has one light and one dark pair shared by every style.

- `data-accent` on `<html>` selects a `:root[data-accent="<id>"]` block (and its `.dark` one) that
  overrides only `--tm-accent`, `--tm-accent-fg`, `--tm-accent-text` and `--tm-accent-soft`. These blocks come after
  every style block: at equal specificity only that order makes them win.
- The tint is `rgb(<accent> / var(--tm-accent-soft-alpha))`; each style sets
  `--tm-accent-soft-alpha` so the tint keeps that style's weight.
- Text of a selected item on the tint uses `text-accent-text` (`--tm-accent-text`), never
  `text-accent`: the accent itself misses 4.5:1 on the tint in several styles, so this token is a
  darker accent in light and a lighter one in dark where needed. Every style and every color sets
  it.
- `UI_ACCENTS` in `pwa/src/ui-style.ts` holds the values; the inline script in `pwa/index.html`
  applies the attribute before paint, like the style.
- With a color chosen, the terminal cursor and selection take it (`terminalTheme` in
  `terminal-view.tsx`); with `auto` the terminal is unchanged.
- Settings draws each style's own accent (`UI_STYLES[].accent`) for "Follow style" and the style
  previews, never `bg-accent`, which is the chosen color. Each half of the "Follow style" dot is the
  accent of that mode's color theme where one is chosen, and the choice is called "Follow theme"
  while the mode on screen has one.
- A new color must pass `theme-tokens.test.ts` and `terminal-view.test.tsx` on every style and
  mode: 4.5:1 for buttons, accent text, selected terminal text and `--tm-accent-text` on the tint.
  The same test fails a component class that pairs `bg-accent-soft` with `text-accent`.

### Color themes

A color theme (settings `lightTheme` and `darkTheme`, one per mode) replaces the style's colors and
nothing else: radii, fonts and spacing stay the style's. `pwa/src/themes/` holds the palettes and
derives every token from them.

- A preview is drawn in the theme's own colors (`themeOptions`), never with the tokens on screen. The
  "Follow style" card takes them from `UI_STYLES[].ground` and `accent`; `theme-tokens.test.ts` holds
  those to `index.css`.
- `previewTheme` gives the few colors a preview needs. Do not call `deriveTheme` for every theme on
  one screen: it is far slower.
- The theme of the mode on screen comes first. On a phone the other one is folded to its name.

### Markdown style

Settings → Chat → Markdown (setting `markdownStyle`, `pwa/src/markdown-style.ts`) picks how
rendered Markdown reads: `plain` (default), `editorial`, `tinted` or `colorful`.

- `data-markdown-style` on `<html>` selects the rules in `index.css`; only a body with the
  `md-styled` class takes them: an agent's reply in Chat (`MarkdownText`) and the Files previews
  (`PROSE`). `plain` has no rules, so the body's own classes stay.
- The rules sit outside any layer so they win over the body's Tailwind classes. Inline code inside a
  link or a file chip (`:not(pre, a, button) > code`) and bold or italic inside a heading or a link
  keep their color.
- `editorial` uses only the accent tokens. `tinted` and `colorful` use the `--tm-md-*` tokens
  (`heading`, `subheading`, `strong`, `emphasis`, `code`) that every style sets in light and dark;
  `tinted` mixes each one 45% toward `--tm-fg`. `theme-tokens.test.ts` checks 4.5:1 for both the
  color and the mix on `bg`, `surface` and `surface-raised`.

### Chat width

Settings → Chat → Chat width (setting `chatWidth`, `pwa/src/chat-width.ts`) caps the Chat
view's column: `narrow` 640px, `default` 768px, `wide` 960px (default) or `full` (no cap).

- Every part that holds the column takes `useChatColumn()`'s classes (`mx-auto w-full max-w-[…]`, none
  at `full`) on an element inside its full-width strip: the transcript's content, the first message
  of a start, the subagents row, the orchestrator's questions, the composer and the prompt card or
  waiting card in its place. Borders and backgrounds stay full width; only the content is centered.
- The transcript's list reserves its scrollbar's room on both sides (`scrollbar-gutter: stable
  both-edges`) while the column is capped, so its column stays in line with the composer's.
- Wide content scrolls inside its own block (a Markdown table's `overflow-x-auto` wrapper); a diff
  wraps its lines.

### Token groups

| Group    | Tokens                                                               |
| -------- | -------------------------------------------------------------------- |
| Surfaces | `bg`, `surface`, `surface-raised`, `overlay`, `term-bg`              |
| Text     | `fg`, `fg-muted`, `fg-subtle`                                        |
| Lines    | `border`, `border-strong`                                            |
| Accent   | `accent`, `accent-fg`, `accent-text`, `accent-soft`                  |
| Status   | `success`, `warning`, `danger`, `info`                               |
| Markdown | `md-heading`, `md-subheading`, `md-strong`, `md-emphasis`, `md-code` |
| Shape    | `radius-control`, `radius-panel`, `radius-sheet` (differ per style)  |
| Type     | `font-ui`, `font-label` (Terminal labels are monospace)              |
| Motion   | `ease-standard`, `ease-emphasized`, `duration-fast`, `duration-base` |

Values per style and theme are in `pwa/src/index.css`; do not copy them here.

### Contrast

- Text tokens and the ANSI colours are chosen for WCAG AA (4.5:1) on each style's terminal
  background. In light themes the bright ANSI colours are darker than the normal ones so they
  stay distinct.
- Interactive elements have visible focus states.

### Color mode

- Theme context provides `theme`, `setTheme`, `resolvedTheme`; options `light`, `dark`, `system`.
- Tailwind v4 reads its configuration from `index.css`; there is no `tailwind.config.js`.

## Typography

- UI: system font stack (`--tm-font-sans`). Terminal: monospace (`--tm-font-mono`), with a
  bundled Symbols Nerd Font for icon glyphs.
- Terminal font size: 6px to 24px, default 14px. Pinch gesture, or the font buttons in the header
  (desktop) or the "More" menu (mobile). The buttons show only in the terminal view: Chat, Files
  and Changes use fixed sizes.

## UI Primitives

Shared building blocks live in `pwa/src/components/ui/`; screens compose them instead of
restyling raw elements. Each is written against the tokens, so it is correct in every style.

| Primitive                    | Note                                                                                                                             |
| ---------------------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| `Button` / `IconButton`      | `IconButton` requires `aria-label`                                                                                               |
| `Sheet`                      | Bottom sheet on phones, centred dialog on desktop; Escape, close button or scrim press closes it and focus returns to the opener |
| `Menu`                       | Arrow keys, Home and End move over items; closes on Escape, focus leaving, outside press                                         |
| `Switch`, `SegmentedControl` | `SegmentedControl` uses a roving tabindex                                                                                        |
| `ViewSwitcher`               | Desktop header tabs with labels; vertical and icons only on the right bar; renders nothing while only one view exists            |
| `ViewMenu`                   | Mobile header: one button with the current view's icon (`View: <name>`) opening a menu of views; nothing below two views         |
| `Banner`                     | Inline status message                                                                                                            |

## Layout

### Breakpoints

| Breakpoint | Width   | Layout                                                                  |
| ---------- | ------- | ----------------------------------------------------------------------- |
| Mobile     | < 768px | Header with session chip, sessions bottom sheet, keyboard toolbar       |
| Desktop    | ≥ 768px | Session tabs in the header row, collapsible sidebar, optional right bar |

There is no bottom navigation: the terminal takes that height.

### Mobile

```text
┌──────────────────────────────────────────┐
│ Header: session chip · More (⋯)          │
├──────────────────────────────────────────┤
│ Terminal                                 │
├──────────────────────────────────────────┤
│ Keyboard Toolbar                         │
└──────────────────────────────────────────┘
```

- The session chip (name, agent badge, connection dot; "Open sessions menu") opens the sessions
  list as a bottom sheet with "New session", scrolled to the current session. Pinned under the title while the list scrolls: the
  current session on one line (Edit, Move up/down and Delete in its ⋯ menu) and the agent filter
  (All, Needs you, Working, Agents); the other rows keep swipe.
  Creating a session closes the sheet.
- The "More" menu holds font size, Settings, Help (Help & gestures on a phone, the only
  layout with touch gestures), About, Copy link and Clear cache & reload.

### Desktop

```text
┌──────────┬───────────────────────────────────────────┐
│ Sidebar  │ Session tabs · views · font · More        │
│(collapse)├─────────────────────────────┬─────────────┤
│          │ Terminal / view             │ Side panel  │
│          │                             │ (Files,     │
│          ├─────────────────────────────┤  Changes)   │
│          │ Input area (toolbar, Chat)  │             │
└──────────┴─────────────────────────────┴─────────────┘
```

- The header's view and panel buttons drop their labels (icon and tooltip only) below 60rem, and
  while the session tabs overflow (`hooks/use-compact-labels.ts`). They come back only once the tabs
  have room for the labels plus 24px, so a width near the edge does not flip them.
- The command palette and fullscreen are items of the More menu (with their keys), not header
  buttons; the tour's palette step lights that menu.
- Settings → Sidebar & tabs → "Toolbar position" → Right bar (desktop only, the default) moves the view switcher, the
  side panel toggles and the Pane menu (top), fullscreen and the palette (foot) to a 40px bar
  (`ToolbarRail`, `<nav>` "Toolbar") down the right edge; the header keeps the tabs, the chips, font
  size, the connection and More. The bar sits beside the views' isolated row, not in it: a maximized
  side panel leaves it in reach (its "Hide sidebar and tabs" button also sets `hidden` on the sidebar
  and the header and drops the pane strip, kept mounted so they come back as they were), the overview covers the views only, and the Pane menu opens to its
  left (`Menu side="left"`). Its views move with Up and Down (`aria-orientation="vertical"`).
- The input area (key toolbar, Chat composer, view-only bar) sits under the view's column only, so
  the sidebar and the side panel run the full height; a maximized side panel covers it too.
- The Chat conversation and composer take the view's whole width; the reader's own messages sit on
  the right, as wide as their text up to 85%.
- Where the system's scrollbars take room beside the content (Windows, Linux, macOS set to always
  show them) they become 8px with a clear track and no arrows; overlay scrollbars (macOS by
  default, phones) stay as the system draws them (`utils/classic-scrollbars.ts` measures which and
  sets `data-classic-scrollbars` on `<html>`). The sidebar's lists and the Overview's columns show
  their scrollbar only while the pointer is over them or keyboard focus (`:focus-visible`) is in
  them, not after a mouse click (`.scrollbar-hover`); with a mouse and no touchscreen the area has
  no scrollbar until then, in a gutter kept for it, since Chrome on Windows does not repaint a
  thumb restyled on hover. Tab rows hide theirs (`.scrollbar-hide`) and a vertical wheel scrolls
  them sideways.
- An open menu sits in the top layer (Popover API), so a scrolling list such as the sidebar never
  cuts it; near the bottom of the screen it opens upward, and scrolling the list under it closes it.
- A tab is a `role="tab"` button with a sibling close button; Delete closes the focused tab.
- Settings uses a two-column dialog with a group rail; on a phone it is a full-screen sheet. Its pages
  come in four runs (`cluster` in `settings-modal.tsx`): the first and the last have no heading,
  Agents and Connections have a small uppercase one (`aria-hidden`, never focused). On a phone each
  run is a card of its own under its heading; a run with no page left shows no heading, and a
  search hides the headings, since its results name their pages.

### Views

Views of a pane are listed in `pwa/src/app-views.ts`: Terminal, Chat (Claude Code in the pane),
Files and Changes (when the server reports the pane's directory). Below two available views the
switcher stays hidden. Another view covers the terminal (invisible, inert) instead of unmounting
it, so the stream and the multiplexer window size are kept. Each pane comes back on the view and
desktop side panel it was left on, maximized or not (`pwa/src/utils/pane-view.ts`, sessionStorage,
following a tmux id shift); a pane never shown opens on the terminal without a panel.

The agent overview (`#/overview`) is a screen of its own, not a view of a pane: it covers the panes
(left mounted and inert, as a view covers the terminal) and hides the bottom bar. It opens from the
sidebar's button (desktop) or the view menu (mobile), closes with its button, `Esc`, Back or by
picking a session (it opens again when the pane it was left on comes back, kept in memory until it
opens or closes otherwise), and survives a reload. Cards are sorted blocked, working, done, idle, the longest
in its state first; a card opens its pane on the Chat view (an agent with one) or the terminal. Its
filter is its own and counts agents, not sessions. Times are server time (`clockOffset`), shown
coarse and refreshed every 30 s; "≥" marks a state the server found the agent already in.

Above the cards, "Needs you" shows one waiting dialog at a time, answered with the Chat view's
dialog card. The card on top is pinned: a newcomer joins the end. An answer never moves on by
itself: once the dialog has closed the card says "Answered", Next stays disabled for a moment, and
Next (or Skip) shows the next one with its title focused, so a repeated tap never answers another
agent's dialog. A wait is known by its pane and `since`: a skipped one stays out while it lasts
(and can be shown again), an answered one for 10 s, the time the snapshot may lag the answer; a pane
still blocked after that waits on a new dialog and comes back in. Only that card's dialog is polled. A view-only
device sees it without buttons; an agent the server cannot answer gets only Open terminal; Zellij's
`busy` keeps the card to try again. A working agent quiet for the "Stuck agent" setting (default 10
minutes, its running subagents' writes count) is marked with an hourglass and a line, never colour
alone, and never notified.

A card shows how full the agent's context is as a thin bar (`UsageMeter`, `role="meter"`), the share
and the tokens of the window (`72% 144k/200k`); `~` marks a window assumed (Claude Code whose
transcript, argv and request rows show no model with a window of its own), explained in its title. Bars and their numbers stay neutral below 70%, turn `warning`
from 70% and `danger` from 90%. Above "Needs you", a strip lists each Codex account the agents use:
a bar per rate limit window (`5h`, `7d`), its share, when it resets ("resets 14:30", "resets Mon
09:00", "resets 28/10") and how old the numbers are; numbers older than 30 minutes are dimmed. It
wraps instead of scrolling sideways and is absent without a Codex account.

The header shows a small chip for the open pane's agent: `ctx 72% · 7d 95%` (the limit only for
Codex, the fullest window), its border and text coloured by the fuller part (the text only in the native
style, which draws no border), framed and sized like the view switcher beside it; on a phone only the fuller part. It opens the overview with focus on its pane's card, bordered in accent until focus leaves
the card, and reads only its own pane (`/api/mux/overview?pane=`, never
while it is off or the pane has no agent). Limits older than 30 minutes, or of a window past its
reset, are left out. It is turned off in Settings → Usage → "Agent usage in the header".

A card's **History** button (`aria-expanded`) opens its last hour as a strip of statuses, cut from the
activity log by the pane's key so a moved tmux window or a renamed Zellij session keeps its own; the
time before the first event, or after the agent went, stays blank. Blocked is striped and idle hollow,
and the legend names each with its status icon. A Claude card also lists its subagents (read every 3 s,
only while open): an icon per status, a running one glowing by opacity in steps under `motion-safe:` only, a
guess marked "(guessed)", 20 at most; closed, the button keeps the count. The Chat view shows the
running ones of the same tree in a strip above the composer (a toggle with the count, the list under it
at most 30vh high), drawn only while one runs. The header's **Activity**
button opens every status change, newest first, filtered by the status changed to: a column beside the
cards from 1280 px, a sheet below. A row opens its pane under its current id, found by key; a pane that
has gone is plain text.

## Gestures (Mobile)

| Gesture     | Action           | Terminal Command |
| ----------- | ---------------- | ---------------- |
| Swipe left  | Cancel/interrupt | Ctrl+C           |
| Swipe right | Tab completion   | Tab              |
| Swipe up    | Scroll down      | PageDown         |
| Swipe down  | Scroll up        | PageUp           |
| Long press  | Paste clipboard  | Paste            |
| Pinch in    | Decrease font    | -                |
| Pinch out   | Increase font    | -                |

### Gesture Zone

- Covers terminal area only
- Uses Hammer.js for recognition
- Disabled on desktop (mouse interactions)

## Keyboard Toolbar

### Button Groups

1. **Bottom row**: keyboard, text input (IME), Esc, Ctrl, ↑, ↓, Enter, Tab, in a sideways
   scroller whose edge fades (`mask-image`) while it hides keys; the **Extra keys** button (⋯) is
   pinned at the right, outside the scroller, so it is always on screen
2. **Expanded rows** (⋯), at most three, labelled: **Actions** (mobile: Clear, Cancel, Clear
   line, Exit); **Text · Scroll** (command history, paste, attach image, select text, tmux copy
   mode, scroll up/down); **Navigate** (Shift, ⇧Tab, ←/→, Home/End, PgUp/PgDn, Del/Bksp, Ins).
   They close when the on-screen keyboard opens and when the command history opens, so neither
   stacks with them over the whole terminal
3. **Ctrl and Ctrl+Shift combos**: float above the toolbar while the modifier is on, in both
   modes, so pressing Ctrl does not resize the terminal and make a running TUI redraw

There is no Quick actions sheet and no floating button.

### Button Style

- Every key is one Keycap; pressed state is exposed through `aria-pressed`
- Touch-friendly: 44px tap target on touch screens
- Haptic feedback on tap (if supported)

## Accessibility

### Touch Targets

- Minimum 44x44px on touch screens (`pointer-coarse:` variants, `--spacing-touch`); smaller
  with a mouse
- Spacing: 8px between interactive elements

### Names and focus

- Icon-only controls carry an `aria-label`; radios, switches and selects have accessible names
- Sheets and menus close on Escape and return focus to the control that opened them

### Motion

- A global `prefers-reduced-motion: reduce` rule in `index.css` finishes animations and
  transitions at once; an element that closes or leaves a list then goes in the same render, and
  presses do not shrink (`motion-safe:`)
- Haptic feedback opt-in

## Icons

- Lucide React icons; emoji for session icons (user-selectable); a session with none picked that runs an agent shows
  the agent's logo (`agent-logo.tsx`, from lobe-icons, MIT)
- Sizes are set per component (toolbar keys 18px, header 20px)

## Animation

- Durations and easing come from the motion tokens (`duration-fast`, `duration-base`,
  `ease-standard`, `ease-emphasized`); Terminal is the fastest style and Native the slowest
- Animate opacity, transform and colours
- An icon that keeps moving while something runs (an agent working, a subagent running, a setup
  run) goes in `IconMotion` (`ui/icon-motion.tsx`), never `animate-spin` or `animate-pulse` on the
  icon itself: Chromium animates an `<svg>` on the main thread and paints the page every frame, which
  kept half a CPU core busy in a desktop window left open. The span around the icon moves instead, in
  8 steps a cycle (`animate-icon-spin`, `animate-icon-pulse`), so the compositor draws 8 frames a
  second instead of 60. A short spinner on a button while it waits keeps `animate-spin`
- Closing animates too: a sheet, dialog, menu, the command history and the image viewer stay in the
  page for a `duration-fast` fade out (shorter than their way in), then leave. `useExitTransition`
  keeps them; meanwhile they are `inert` and `aria-hidden`, take no clicks (`pointer-events-none`),
  and focus is back on the opener already. Opened again while fading, a sheet or dropdown starts
  afresh (its focus on open, an empty search). A dialog stops being modal as its fade starts (`dialog.close()`), and the
  `exit-discrete` utility (`transition-behavior: allow-discrete` on `display` and `overlay`) keeps
  it in the top layer until the fade ends; a browser without it hides the dialog at once
- Views fade in over the terminal and out back to it; only the view layer animates, never the
  terminal, which is uncovered (and sized, and focusable) at once. No View Transitions API: it
  snapshots the terminal's canvas and blocks input while it runs
- Lists animate only what changes after they first show: a new chat message, agent card, session
  row or tab, or file tree row fades in (`useNewKeys`); a list's first load and older messages
  loaded above do not. A closed session row, tab or agent card fades out where it was, inert, then
  the rest close up (`usePresenceList`); one a filter or search hides just goes
- A press shrinks a button or toolbar key (`active:scale-[0.97]`, keys `0.95`) and a session row
  or tab a little less (`0.98`), in every style
- Content still loading shows grey lines in its shape (`SkeletonLines`) instead of a Loading line,
  after 150 ms so a quick answer flashes nothing; the loading text stays as a `role="status"` line
  for screen readers
- No animation library: CSS transitions and `@starting-style` (`starting:`) only
- Toasts appear near the top, with status colours, so they never cover the toolbar; a swipe up or
  sideways dismisses one, and holding it pauses its timer
- Sidebar: collapsible on desktop (icon-only when collapsed)
- Sidebar groups: the header (workspace or tmux session) is `text-fg font-semibold`, above its rows;
  on desktop the rows start under the header's name (`pl-4.5`), a phone's swipe rows keep the full
  width. A thin `border-t border-border` and a gap set top-level groups apart (none above the first
  shown); a linked worktree is indented under its checkout with a `border-l` instead
- Fullscreen: desktop only (Fullscreen API), in the More menu or on the right bar, syncs with F11/Esc
