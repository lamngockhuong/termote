---
title: "Appearance"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Appearance

Appearance covers how Termote looks on one browser: the colour mode (light, dark or following the
system), the interface style (Neutral, Terminal or Native) and its accent colour, the terminal's font
and font size, the icon font Termote ships for prompt themes, and how the page fits a phone with a
notch or a home-screen app on iOS. Each choice applies at once and stays with that browser.

Related: [settings.md](settings.md), [interface-language.md](interface-language.md),
[gestures.md](gestures.md), [terminal-stream.md](terminal-stream.md),
[settings-export-and-proposals.md](settings-export-and-proposals.md),
[virtual-keyboard.md](virtual-keyboard.md).

## Where it is reached

| Entry point                                                           | Who                    | Note                                                                                                                                                         |
| --------------------------------------------------------------------- | ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Settings → Appearance: Interface style, Accent color, Theme, Language | Any user               | `pwa/src/components/settings-modal.tsx:1433-1511`; Language is in [interface-language.md](interface-language.md)                                             |
| Command palette: Theme light, dark, system                            | Keyboard users         | `pwa/src/utils/app-commands.ts:159-160`, `:496-498`                                                                                                          |
| Settings → Terminal → Terminal font                                   | Any user               | `pwa/src/components/settings-modal.tsx:1830-1833`                                                                                                            |
| A− / A+ in the header (desktop) or the More menu (phone)              | Any user               | Shown only on the Terminal view, not while the pane layout view shows (`pwa/src/App.tsx:3086-3090`, `pwa/src/components/app-header.tsx:202-214`, `:352-376`) |
| Pinch on the terminal; palette font larger/smaller                    | Phone; keyboard        | `pwa/src/App.tsx:1684-1685`, `pwa/src/utils/app-commands.ts:440-451`; see [gestures.md](gestures.md)                                                         |
| Agent proposal or settings import                                     | Any user, after review | Theme, style, accent, font and font size can arrive this way; see [settings-export-and-proposals.md](settings-export-and-proposals.md)                       |

## Behaviour

### Colour mode (theme)

- Three choices, in this order: Light, Dark, System, picked in Settings right below the accent
  (`pwa/src/components/settings-modal.tsx:833-860`, `:1493`). The default is System
  (`pwa/src/contexts/theme-context.tsx:21-38`).
- System follows the device's `prefers-color-scheme` and changes as soon as the device switches,
  without a reload (`pwa/src/contexts/theme-context.tsx:81-85`, `:107-115`).
- The chosen mode is set as a class on the page root before effects run, so the terminal reads the
  right colours (`pwa/src/contexts/theme-context.tsx:98-105`). An inline script in the page sets the
  same class before the app loads, so the page never flashes the other mode (`pwa/index.html:16-22`).
- A change made in another tab of the same browser shows at once (`pwa/src/contexts/theme-context.tsx:40-69`).
- The terminal gets the resolved mode (`pwa/src/App.tsx:3386`).

### Interface style and accent colour

- Three styles: Neutral (default), Terminal and Native. Each has its own design tokens and its own
  accent colour for light and dark (`pwa/src/ui-style.ts:1-24`). Any style works with any mode.
- Accent colour: **auto** (the default, "follow style") keeps the style's own accent; seven others
  (indigo, blue, teal, green, orange, pink, violet) replace it on every style
  (`pwa/src/ui-style.ts:30-84`). Below the swatches, Settings writes the chosen colour's name, for
  someone who cannot tell the dots apart (`pwa/src/components/settings-modal.tsx:1471-1492`).
- The style and accent are applied before paint (`pwa/src/App.tsx:1407`, `:1412`,
  `pwa/src/ui-style.ts:26-28`, `:95-102`), and also by the page's inline script before the app loads,
  with the same rules (`pwa/index.html:23-35`).
- After a change of style or mode, the browser's own bar colour (`theme-color`) takes the app's
  background (`pwa/src/App.tsx:1413-1414`, `pwa/src/ui-style.ts:113-120`).

### Terminal font

- A text field. The name is saved when the field loses focus or on Enter, with spaces around it
  trimmed; an unchanged name saves nothing (`pwa/src/components/settings-modal.tsx:532-569`).
- Several names may be given, separated by commas. Each name is quoted for CSS unless it is already
  quoted or is a generic family such as `monospace` (`pwa/src/utils/terminal-font.ts:17-30`).
- The terminal tries, in order: the names given, then common system monospace fonts, then the
  bundled icon font, then `monospace` (`pwa/src/utils/terminal-font.ts:5-7`, `:32-42`). A name that is
  not installed on the device is skipped by the browser.
- A font change redraws the terminal in the new font (`pwa/src/components/terminal-view.tsx:959-966`).
- Empty is the default (`pwa/src/hooks/use-settings.ts:363`). The saved value is kept as written;
  a proposed or imported font has stricter checks (see Validation).

### Bundled Nerd Font icons

- Termote ships `Symbols Nerd Font Mono`, a font holding only the Nerd Font icons, limited by
  `unicode-range` to their code points; every other character keeps the monospace font
  (`pwa/src/index.css:31-37`, `pwa/src/utils/terminal-font.ts:1-3`).
- The font loads only when the first icon shows. When it, or any web font, finishes loading after
  glyphs were drawn, the terminal redraws them (`pwa/src/components/terminal-view.tsx:968-977`).

### Terminal font size

- Any whole number from 6 to 24 px; the default is 14. A−/A+, pinch and the palette change it by 2, and a
  proposal or import may set an odd size (`pwa/src/hooks/use-font-size.ts:3-18`, `:68-74`,
  `server/pwa_settings_schema.json:89-96`). A stored value outside the range, or not a whole number, reads as 14 (`:9-18`).
- On a phone the size appears in the More menu with A− and A+ that keep the menu open
  (`pwa/src/components/settings-menu.tsx:181-199`); on desktop A−, the size and A+ sit in the header
  (`pwa/src/components/app-header.tsx:352-376`).
- The size is not in the Settings screen. It is shared by every terminal of the browser and follows a
  change made in another tab (`pwa/src/hooks/use-font-size.ts:20-58`).

### Phones with a notch and iOS home-screen apps

- The page reaches under the status bar and home indicator (`viewport-fit=cover`), and page zoom is
  off on purpose because the terminal uses pinch for its font size (`pwa/index.html:7-8`). An iOS
  home-screen app uses a translucent status bar (`pwa/index.html:12-13`).
- The header is padded by the top safe-area inset (`pwa/src/components/app-header.tsx:169-170`,
  `:279`), the key toolbar by the bottom inset (`pwa/src/components/keyboard-toolbar.tsx:548`, `:652`),
  and full-screen Settings on a phone by the top inset (`pwa/src/components/settings-modal.tsx:2572`).
- An installed app takes the whole screen height (`100lvh`), because an iOS home-screen app otherwise
  leaves a bare band under the bottom bars; the page does not scroll or bounce
  (`pwa/src/index.css:470-527`).

## Permissions

| Role               | May                                            | May not |
| ------------------ | ---------------------------------------------- | ------- |
| Full-rights device | Change every appearance choice for its browser | —       |
| View-only device   | Same: these are this browser's own choices     | —       |

## Validation and messages

| Value                                | Rule                                                            | Source                                                                                |
| ------------------------------------ | --------------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| Theme                                | Only `light`, `dark`, `system`; anything else reads as `system` | `pwa/src/contexts/theme-context.tsx:33-38`                                            |
| Style, accent                        | Only the listed ids; anything else reads as `neutral` / `auto`  | `pwa/src/ui-style.ts:19-24`, `:82-86`                                                 |
| Font size                            | Whole number 6–24, else 14                                      | `pwa/src/hooks/use-font-size.ts:9-18`                                                 |
| Terminal font (proposed or imported) | No spaces around it, at most 200 bytes, no hidden characters    | `pwa/src/hooks/use-settings.ts:189-207`, `pwa/src/utils/settings-registry.ts:157-159` |

Labels: `settings.style`, `settings.style.neutral|terminal|native`, `settings.accent`,
`shell.menu.theme|light|dark|system`, `settings.font`, `settings.fontDesc`, `shell.menu.fontSize`
(`pwa/src/i18n/messages/en/settings.ts:211-216`, `:295-296`, `pwa/src/i18n/messages/en/shell.ts:289-293`).

## Data touched

`localStorage` of the browser: `termote-theme` for the mode, `terminal-font-size` for the size,
and `uiStyle`, `uiAccent` and `terminalFont` inside `termote-settings` (`pwa/src/contexts/theme-context.tsx:31`,
`pwa/src/hooks/use-font-size.ts:7`, `pwa/src/hooks/use-settings.ts:283-285`). Nothing on the server.

## Known limits

- A terminal font must be installed on the device the browser runs on; a phone usually has none,
  which is why the icon font is bundled (`pwa/src/utils/terminal-font.ts:32-34`).
- Font size has no row in Settings; it changes only from the header, the More menu, pinch or the palette.
- Where storage refuses the write, a new mode or size is not kept and does not show; nothing says so. Both
  writes swallow the error and re-read storage (`pwa/src/contexts/theme-context.tsx:72-79`, `:44-50`,
  `pwa/src/hooks/use-font-size.ts:51-58`, `:24-30`).
- Where storage is blocked, the inline script stops at its first, unguarded read (`pwa/index.html:18`), so
  the class, `data-ui-style` and `data-accent` are not set before the first frame. The module script still
  runs: the theme read falls back to system mode inside a try, and the class and style are set before paint
  (`pwa/index.html:41`, `pwa/src/contexts/theme-context.tsx:44-50`, `:98-105`). The page loads in system mode
  and the Neutral style; only the no-flash protection is lost. Read from the code, not tried in a browser.

## Open questions

1. The user doc's style table describes Terminal as "monospace labels, small corner radius" and Native
   as "large corner radius" (`website/src/content/docs/usage/settings.mdx:74-78`); the token values
   behind those words are in `pwa/src/index.css` and were not checked one by one here. Should this spec
   state them? — Lam Ngoc Khuong
